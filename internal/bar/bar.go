// Package bar wires one output's layer surface to the workspace module.
package bar

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Backends are the optional clients main may start or stop as a module's
// demand changes. They are kept out of Clients so a nil pointer means "not
// running" and the draw path can hide the module without a stale snapshot.
type Backends struct {
	Battery   *battery.Client
	Updates   *lastupdate.Client
	Network   *network.Client
	Bluetooth *bluetooth.Client
	Media     *mpris.Client
}

// Clients groups the event sources a bar draws from so New's signature stays
// readable as modules are added.
type Clients struct {
	Niri      *niri.Client
	Battery   *battery.Client
	Audio     *audio.Client
	Updates   *lastupdate.Client
	System    *system.Client
	Network   *network.Client
	Bluetooth *bluetooth.Client
	// BluetoothText derives the short Bluetooth label from a snapshot, keeping
	// the kind mapping with the card in cmd/obar/bluetooth.go.
	BluetoothText func(bluetooth.Snapshot) string
	// AIUsage reads the shared AI usage label state, so every output draws the
	// auto-active account's shortest-window percentage and its long-horizon
	// zone.
	AIUsage func() (percent int, longPercent int, ok bool)
	// GitHubUnread reads the shared GitHub module state: the unread count, a
	// first-read flag and whether the module is shown at all.
	GitHubUnread func() (count int, ok bool, visible bool)
	// TimerText returns the compact countdown, its stable width-reservation
	// mask, and whether it is paused. Empty text hides the countdown, so the
	// clock draws exactly as before.
	TimerText      func() (text, reference string, paused bool)
	Media          *mpris.Client
	Tray           *tray.Client
	WorkspaceStyle modules.WorkspaceStyle
}

// traySource is the part of the tray client the bar draws. Keeping it small
// lets the bar tests provide entries without a session bus.
type traySource interface {
	VisibleCount() int
	Entries(scale int32) []tray.Entry
}

// ModuleID indexes one bar module. The order matches settings.ModuleIDs and
// therefore the layout file, so a switch on the id is a plain jump table.
type ModuleID uint8

const (
	ModuleWorkspaces ModuleID = iota
	ModuleMedia
	ModuleRecording
	ModuleTray
	ModuleUpdates
	ModuleCPU
	ModuleMemory
	ModuleDisk
	ModuleAI
	ModuleGitHub
	ModuleBluetooth
	ModuleWiFi
	ModuleVolume
	ModuleBattery
	ModuleClock
	NumModules
)

var moduleIDs = [NumModules]string{
	"workspaces", "media", "recording", "tray", "updates",
	"cpu", "memory", "disk", "ai", "github",
	"bluetooth", "wifi", "volume", "battery", "clock",
}

// String returns the layout-file id for the module.
func (id ModuleID) String() string {
	if id >= NumModules {
		return ""
	}
	return moduleIDs[id]
}

func moduleID(name string) (ModuleID, bool) {
	for id, candidate := range moduleIDs {
		if candidate == name {
			return ModuleID(id), true
		}
	}
	return 0, false
}

// Layout is one immutable per-section module order. Slices are owned by the
// layout value and copied by SetLayout, so every output can share one value.
type Layout struct {
	Left   []ModuleID
	Center []ModuleID
	Right  []ModuleID
}

// defaultLayout mirrors settings.DefaultModules for a bar built without an
// explicit SetLayout, as the tests and a missing config file do.
func defaultLayout() Layout {
	layout := Layout{}
	for _, module := range settings.DefaultModules() {
		if !module.Enabled {
			continue
		}
		id, ok := moduleID(module.ID)
		if !ok {
			continue
		}
		switch module.Section {
		case settings.SectionLeft:
			layout.Left = append(layout.Left, id)
		case settings.SectionCenter:
			layout.Center = append(layout.Center, id)
		default:
			layout.Right = append(layout.Right, id)
		}
	}
	return layout
}

var defaultBarLayout = defaultLayout()

// LayoutFromModules converts the settings rows into the bar's per-section
// order. Disabled rows keep their slot in the file but are not drawn, so the
// remaining modules close the gap.
func LayoutFromModules(modules []settings.Module) Layout {
	layout := Layout{}
	for _, module := range modules {
		if !module.Enabled {
			continue
		}
		id, ok := moduleID(module.ID)
		if !ok {
			continue
		}
		switch module.Section {
		case settings.SectionLeft:
			layout.Left = append(layout.Left, id)
		case settings.SectionCenter:
			layout.Center = append(layout.Center, id)
		default:
			layout.Right = append(layout.Right, id)
		}
	}
	return layout
}

// Bar is one output's bar surface plus the state needed to draw it.
type Bar struct {
	client        *wl.Client
	outputName    string
	output        *wl.Output
	placement     atomic.Pointer[theme.BarPlacement]
	scale         int32
	surface       *wl.LayerSurface
	faces         *render.FaceSet
	niri          *niri.Client
	battery       *battery.Client
	audio         *audio.Client
	updates       *lastupdate.Client
	system        *system.Client
	wifi          *network.Client
	bluetooth     *bluetooth.Client
	bluetoothText func(bluetooth.Snapshot) string
	aiUsage       func() (percent int, longPercent int, ok bool)
	githubUnread  func() (count int, ok bool, visible bool)
	timerText     func() (text, reference string, paused bool)
	media         *mpris.Client
	tray          traySource

	// backendMu guards the optional clients main starts and stops when module
	// demand changes. Draw runs on the dispatch goroutine while the main loop
	// applies a new backend set, so snapshot copies the pointers under the
	// read lock instead of racing.
	backendMu sync.RWMutex

	// boxes packs each module hit box's physical left and right edges by
	// ModuleID. Draw runs on the dispatch goroutine while clicks are handled
	// there too, but the main loop can repaint after an output change, so keep
	// them race-free.
	boxes [NumModules]atomic.Int64
	// moduleBox spans the drawn right chain for the drag gate; it is zero when
	// that section draws nothing. trayHits and trayGroupBox cover the tray.
	moduleBox    atomic.Int64
	trayHits     atomic.Pointer[[]tray.Hit]
	trayGroupBox atomic.Int64

	// workspaceRow is the drawn cell row and its list in draw order. A click
	// reads one whole frame through the atomic pointer, never a half update.
	// nil means no workspace row is drawn.
	workspaceRow atomic.Pointer[workspaceRowState]

	// layout is the Phase 13 per-section order. Main hands every output the
	// same value and a nil pointer means the built-in default, so a bar
	// constructed directly still draws the current bar.
	layout atomic.Pointer[Layout]

	// The session-only tray mode and hover state. Normal is the icon row;
	// drawer is the chevron plus the hover-expanded icon row. Hover is per bar
	// because each output has its own pointer. HoldOpen keeps a drawer expanded
	// while its dbusmenu card is open.
	trayDrawer   atomic.Bool
	trayHovered  atomic.Bool
	trayHoldOpen atomic.Bool
	// invalidateFn is Invalidate in production; a test bar counts hover
	// repaints with it instead of touching a Wayland surface.
	invalidateFn func()

	// hidden is the `obar --bar hide` state. An unmapped bar keeps its
	// Wayland objects but has no buffer, no exclusive zone and an empty input
	// region, and Show maps and repaints it.
	hidden atomic.Bool

	// textModules is the Phase 14 icon/text state. Every bar is given the same
	// immutable set, so all outputs draw the same labels.
	textModules atomic.Pointer[map[string]bool]

	// mediaCompact is the session-only compact media label: the headphones glyph
	// alone instead of the glyph and the song title. Every bar is given the same
	// value.
	mediaCompact atomic.Bool

	// workspaceStyle is the persisted workspace form (numbers or pills). The
	// main loop toggles it while the paint path reads it, so the store is an
	// atomic. workspaceTransition owns the pill morph; it is advanced only from
	// the paint path, which serializes on the Wayland lock, and frameStep reads
	// workspaceAnimating to request exactly the frames the morph still needs.
	workspaceStyle      atomic.Uint32
	workspaceTransition modules.WorkspaceTransition
	workspaceAnimating  atomic.Bool

	// Drag previews are created on the first drag and reused. They are 28 px
	// layer-top strips with an empty input region, so the bar keeps the pointer
	// grab and the compositor places them with the bar's own exclusive zones.
	// Hiding the bar destroys them, so a parked strip cannot keep a zone or a
	// surface around while the bar is gone.
	dragPreviews       map[theme.BarPosition]previewSurface
	previewFailureOnce sync.Once
}

// previewSurface is the part of a drag preview the bar drives. It keeps the
// previews replaceable with a fake in tests.
type previewSurface interface {
	Show()
	Hide()
	Destroy()
}

// workspaceRowState is one frame's workspace cell run: its physical primary
// start (left on a horizontal bar, top on a vertical one), the cells in draw
// order, the scale they were drawn at and whether they run down the column.
type workspaceRowState struct {
	start      int32
	workspaces []niri.Workspace
	scale      int32
	vertical   bool
}

func packBox(left, right int32) int64 {
	return int64(uint64(uint32(left))<<32 | uint64(uint32(right)))
}

func unpackBox(packed int64) (left, right int32) {
	return int32(uint32(packed >> 32)), int32(uint32(packed))
}

// box returns the packed hit box slot for one module, so draws and tests share
// one indexed store without a named field per module.
func (b *Bar) box(id ModuleID) *atomic.Int64 {
	return &b.boxes[id]
}

func verticalAnchor(position theme.BarPosition) uint32 {
	if position == theme.BarTop {
		return wl.AnchorTop
	}
	return wl.AnchorBottom
}

// normalizePlacement keeps an explicit horizontal thickness override but drops
// the production wiring's 28 px horizontal default when the edge is vertical.
// The bar's own startup and drag paths always pass theme.BarHeight, so without
// this a left or right bar would request a 28 px column instead of the 36 px
// vertical width. A future caller that genuinely wants a different vertical
// width passes a value other than the horizontal default.
func normalizePlacement(placement theme.BarPlacement) theme.BarPlacement {
	if placement.Position.Vertical() && placement.Height == theme.BarHeight {
		placement.Height = 0
	}
	return placement
}

// barGeometry maps an edge to the layer-shell anchor and requested size. A
// horizontal bar stretches across the output with its thickness as the fixed
// height; a vertical bar stretches down the side with its thickness as the
// fixed width. The exclusive zone always reserves exactly the thickness, so
// switching orientation swaps which axis the compositor reserves.
func barGeometry(placement theme.BarPlacement) (anchor uint32, width, height int32) {
	placement = normalizePlacement(placement)
	thickness := placement.Thickness()
	if placement.Position.Vertical() {
		anchor = wl.AnchorTop | wl.AnchorBottom
		if placement.Position == theme.BarRight {
			anchor |= wl.AnchorRight
		} else {
			anchor |= wl.AnchorLeft
		}
		return anchor, thickness, 0
	}
	anchor = verticalAnchor(placement.Position) | wl.AnchorLeft | wl.AnchorRight
	return anchor, 0, thickness
}

// barBlurRegion is the bar's blur region: the whole strip only while the base
// surface is translucent, so any compositor with ext_background_effect_v1 frosts
// the see-through bar. Opaque returns nil, which the surface turns into an
// empty wl_region and no compositor blur cost.
func barBlurRegion(width, height, scale int32) []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return nil
	}
	return []wl.InputRect{{X: 0, Y: 0, Width: width, Height: height}}
}

// New creates and realizes the bar for one output. An empty connector name
// means the compositor did not advertise wl_output v4; the bar then shows every
// workspace rather than silently showing none.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, faces *render.FaceSet, clients Clients, onFirstFrame func()) (*Bar, error) {
	placement = normalizePlacement(placement)
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	marginTop, marginRight, marginBottom, marginLeft := placement.SurfaceMargins()
	anchor, surfaceWidth, surfaceHeight := barGeometry(placement)
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar",
		Anchor:        anchor,
		Width:         surfaceWidth,
		Height:        surfaceHeight,
		MarginTop:     marginTop,
		MarginRight:   marginRight,
		MarginBottom:  marginBottom,
		MarginLeft:    marginLeft,
		ExclusiveZone: placement.Thickness(),
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
	})
	if err != nil {
		return nil, err
	}

	b := &Bar{
		client:        client,
		outputName:    info.DisplayName,
		output:        output,
		scale:         scale,
		surface:       surface,
		faces:         faces,
		niri:          clients.Niri,
		battery:       clients.Battery,
		audio:         clients.Audio,
		updates:       clients.Updates,
		system:        clients.System,
		wifi:          clients.Network,
		bluetooth:     clients.Bluetooth,
		bluetoothText: clients.BluetoothText,
		aiUsage:       clients.AIUsage,
		githubUnread:  clients.GitHubUnread,
		timerText:     clients.TimerText,
		media:         clients.Media,
		tray:          clients.Tray,
	}
	b.storePlacement(placement)
	if clients.WorkspaceStyle == modules.WorkspacePills {
		b.workspaceStyle.Store(uint32(modules.WorkspacePills))
	}
	surface.Draw = b.draw
	surface.BlurRegion = barBlurRegion
	surface.OnFrame = b.frameStep
	b.invalidateFn = b.Invalidate
	surface.OnFirstFrame = onFirstFrame

	if err := surface.Realize(); err != nil {
		surface.Destroy()
		return nil, err
	}
	return b, nil
}

// Invalidate requests a repaint of this bar.
func (b *Bar) Invalidate() { b.surface.Invalidate() }

// SetBackends swaps the optional clients every existing output draws from. A
// nil client means the backend is not running, so the affected module hides
// cleanly until demand starts it again.
func (b *Bar) SetBackends(backends Backends) {
	b.backendMu.Lock()
	changed := b.battery != backends.Battery ||
		b.updates != backends.Updates ||
		b.wifi != backends.Network ||
		b.bluetooth != backends.Bluetooth ||
		b.media != backends.Media
	b.battery = backends.Battery
	b.updates = backends.Updates
	b.wifi = backends.Network
	b.bluetooth = backends.Bluetooth
	b.media = backends.Media
	b.backendMu.Unlock()
	if changed {
		b.invalidate()
	}
}

// Visible reports whether the bar is mapped. A bar starts visible.
func (b *Bar) Visible() bool { return !b.hidden.Load() }

// SetVisible maps or unmaps this bar's layer surface. Hiding frees the buffer,
// empties the input region, lowers the exclusive zone to -1 and destroys the
// drag previews, so a hidden bar reserves no space and takes no pointer input;
// showing restores the bar's 28 px zone and repaints. The hidden state is
// session-only and lives on the bar, not in layout.json.
func (b *Bar) SetVisible(visible bool) {
	if b.Visible() == visible {
		return
	}
	if visible {
		b.hidden.Store(false)
		if b.surface != nil {
			b.surface.Show()
		}
		return
	}
	b.hidden.Store(true)
	b.destroyDragPreviews()
	if b.surface != nil {
		b.surface.Hide()
	}
}

// destroyDragPreviews frees both ghost strips. A hidden bar owns no preview
// surface, so nothing is left parked on the compositor's layer list.
func (b *Bar) destroyDragPreviews() {
	for _, preview := range b.dragPreviews {
		preview.Destroy()
	}
	b.dragPreviews = nil
}

// Destroy tears the bar down.
func (b *Bar) Destroy() {
	b.destroyDragPreviews()
	b.surface.Destroy()
}

// DragAllowed reports whether a press is on empty bar background. Workspace
// labels, the media label, every drawn module box in any section and the tray
// group do not start a drag. Modules moved to the left or centre stay inside
// their section's boxes, so the 14 px gaps between them are part of the module
// group, not empty background; a gap between sections still drags. A vertical
// bar stores each lane cell's exact span, so its 8 px gaps remain draggable.
func (b *Bar) DragAllowed(x, y int32) bool {
	if b.containsBox(b.moduleBox.Load(), x, y, b.scale) {
		return false
	}
	for id := ModuleID(0); id < NumModules; id++ {
		if b.containsBox(b.box(id).Load(), x, y, b.scale) {
			return false
		}
	}
	return !b.TrayContains(x, y)
}

// BeginDrag freezes the bar so no repaint can make the compositor re-pick the
// pointer target while the drag is in flight. Exclusive keyboard focus lets
// Escape cancel without changing the bar's normal keyboard mode.
func (b *Bar) BeginDrag() {
	b.surface.Pause()
	b.surface.SetKeyboardInteractivity(wl.KeyboardExclusive)
}

// EndDrag restores the normal keyboard mode and resumes painting after a drag
// that did not change the edge.
func (b *Bar) EndDrag() {
	b.surface.SetKeyboardInteractivity(wl.KeyboardNone)
	b.surface.Resume()
}

// SetPlacement moves this bar to placement's edge with one anchor commit and
// resumes painting immediately. The margin moves with it, so the bar keeps its
// distance from the edge it lands on. Switching between a horizontal and a
// vertical edge also changes the requested surface size and the exclusive zone:
// a top/bottom bar stretches 28 px tall, a left/right bar 36 px wide. The
// previous frame's hit boxes are cleared because their primary axis no longer
// matches the new surface.
func (b *Bar) currentPlacement() theme.BarPlacement {
	if p := b.placement.Load(); p != nil {
		return *p
	}
	return theme.BarPlacement{}
}

func (b *Bar) storePlacement(placement theme.BarPlacement) {
	placement = normalizePlacement(placement)
	b.placement.Store(&placement)
}

func (b *Bar) SetPlacement(placement theme.BarPlacement) {
	placement = normalizePlacement(placement)
	marginTop, marginRight, marginBottom, marginLeft := placement.SurfaceMargins()
	anchor, width, height := barGeometry(placement)
	if b.surface != nil {
		b.surface.SetGeometryWith(anchor, width, height,
			marginTop, marginRight, marginBottom, marginLeft, placement.Thickness(),
			func() {
				b.storePlacement(placement)
				b.clearHitBoxes()
			})
		b.surface.SetKeyboardInteractivity(wl.KeyboardNone)
		return
	}
	b.storePlacement(placement)
	b.clearHitBoxes()
}

// clearHitBoxes drops every stored primary-axis bound, so a placement change
// cannot leave a click matching a box from the old orientation.
func (b *Bar) clearHitBoxes() {
	for id := ModuleID(0); id < NumModules; id++ {
		b.box(id).Store(0)
	}
	b.moduleBox.Store(0)
	b.trayGroupBox.Store(0)
	b.trayHits.Store(nil)
	b.workspaceRow.Store(nil)
}

// ShowDragPreview draws one strip at edge on this output. The strip is the
// bar's own thickness — a 28 px row at the top or bottom, a 36 px column at the
// left or right — and has an empty input region so it never takes the implicit
// pointer grab. Nothing is drawn while edge is the bar's current edge: the bar
// itself is already there, and the preview only exists to show where it would
// land. Previews share the bar's layer, so the compositor places them in the
// same exclusive-zone stack as the bar and a ghost lands exactly where the
// re-anchored bar will.
func (b *Bar) ShowDragPreview(edge theme.BarPosition) {
	if edge == b.currentPlacement().Position {
		b.HideDragPreview()
		return
	}
	preview := b.ensureDragPreview(edge)
	for position, other := range b.dragPreviews {
		if position != edge {
			other.Hide()
		}
	}
	if preview != nil {
		preview.Show()
	}
}

// HideDragPreview unmaps both preview strips and frees their buffers.
func (b *Bar) HideDragPreview() {
	for _, preview := range b.dragPreviews {
		preview.Hide()
	}
}

func (b *Bar) ensureDragPreview(edge theme.BarPosition) previewSurface {
	if b.dragPreviews == nil {
		b.dragPreviews = make(map[theme.BarPosition]previewSurface)
	}
	if preview := b.dragPreviews[edge]; preview != nil {
		return preview
	}
	// The preview reserves no space but does move with other exclusive zones
	// (0, not -1), so a ghost at the top lands below Noctalia just like the
	// re-anchored bar will instead of covering it at the raw screen edge. It
	// carries the bar's margin too, so the ghost sits exactly where the bar
	// would land.
	cur := b.currentPlacement()
	edgePlacement := theme.BarPlacement{Position: edge, Height: cur.Height, Margin: cur.Margin}
	marginTop, marginRight, marginBottom, marginLeft := edgePlacement.SurfaceMargins()
	anchor, previewWidth, previewHeight := barGeometry(edgePlacement)
	preview, err := wl.NewLayerSurface(b.client, wl.SurfaceOptions{
		Output:        b.output,
		Namespace:     "obar-drag-preview",
		Anchor:        anchor,
		Width:         previewWidth,
		Height:        previewHeight,
		MarginTop:     marginTop,
		MarginRight:   marginRight,
		MarginBottom:  marginBottom,
		MarginLeft:    marginLeft,
		ExclusiveZone: 0,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         b.scale,
		SingleBuffer:  true,
		InputNone:     true,
	})
	if err != nil {
		b.previewFailureOnce.Do(func() {
			log.Printf("obar: drag preview: %v", err)
		})
		return nil
	}
	preview.Draw = func(pixels []byte, width, height, stride int32, scale int32) {
		canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
		canvas.Fill(theme.BarBackground)
		// The marker sits on the strip's inner edge: the bottom of a top bar,
		// the top of a bottom bar, the right of a left bar and the left of a
		// right bar.
		switch edge {
		case theme.BarTop:
			canvas.FillRect(0, height-scale, width, scale, theme.WorkspaceActiveBackground)
		case theme.BarBottom:
			canvas.FillRect(0, 0, width, scale, theme.WorkspaceActiveBackground)
		case theme.BarLeft:
			canvas.FillRect(width-scale, 0, scale, height, theme.WorkspaceActiveBackground)
		case theme.BarRight:
			canvas.FillRect(0, 0, scale, height, theme.WorkspaceActiveBackground)
		}
	}
	if err := preview.Realize(); err != nil {
		preview.Destroy()
		b.previewFailureOnce.Do(func() {
			log.Printf("obar: drag preview: %v", err)
		})
		return nil
	}
	b.dragPreviews[edge] = preview
	return preview
}

// edgeAt maps a surface-local pointer position to the nearest screen edge on
// the bar's own axis. A horizontal bar only moves between top and bottom, a
// vertical bar only between left and right: a drag never crosses orientation.
// The bar keeps its anchor during a drag, so the surface origin is fixed; it
// sits Margin pixels in from its edge.
func (b *Bar) edgeAt(x, y int32) theme.BarPosition {
	info := b.output.Snapshot()
	cur := b.currentPlacement()
	if cur.Position.Vertical() {
		width := info.Width / b.scale
		if width <= 0 {
			return cur.Position
		}
		return sideEdgeFor(x, cur, width)
	}
	height := info.Height / b.scale
	if height <= 0 {
		return cur.Position
	}
	return edgeFor(y, cur, height)
}

func edgeFor(surfaceY int32, placement theme.BarPlacement, outputHeight int32) theme.BarPosition {
	origin := placement.Margin
	if placement.Position == theme.BarBottom {
		origin = outputHeight - placement.Thickness() - placement.Margin
	}
	if origin+surfaceY < outputHeight/2 {
		return theme.BarTop
	}
	return theme.BarBottom
}

// sideEdgeFor is edgeFor on the horizontal axis: a vertical bar snaps between
// the left and right screen edges by the pointer's surface X.
func sideEdgeFor(surfaceX int32, placement theme.BarPlacement, outputWidth int32) theme.BarPosition {
	origin := placement.Margin
	if placement.Position == theme.BarRight {
		origin = outputWidth - placement.Thickness() - placement.Margin
	}
	if origin+surfaceX < outputWidth/2 {
		return theme.BarLeft
	}
	return theme.BarRight
}

// LayerSurface exposes the surface for pointer registration.
func (b *Bar) LayerSurface() *wl.LayerSurface { return b.surface }

// Output is the output this bar belongs to.
func (b *Bar) Output() *wl.Output { return b.output }

// Scale is the output's integer scale.
func (b *Bar) Scale() int32 { return b.scale }

// Placement reports the edge this bar is anchored to and its gap from that
// edge so popups can open against the bar's inner edge.
func (b *Bar) Placement() theme.BarPlacement {
	return b.currentPlacement()
}

// Faces are the fonts used by this bar.
func (b *Bar) Faces() *render.FaceSet { return b.faces }

// VolumeContains reports whether a logical surface coordinate is inside the
// volume module box.
func (b *Bar) VolumeContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleVolume).Load(), x, y, b.scale)
}

func (b *Bar) BatteryContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleBattery).Load(), x, y, b.scale)
}

func (b *Bar) RecordingContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleRecording).Load(), x, y, b.scale)
}

// CPUContains reports whether a logical surface coordinate is inside the CPU
// module box.
func (b *Bar) CPUContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleCPU).Load(), x, y, b.scale)
}

// MemoryContains reports whether a logical surface coordinate is inside the
// memory module box.
func (b *Bar) MemoryContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleMemory).Load(), x, y, b.scale)
}

// DiskContains reports whether a logical surface coordinate is inside the disk
// module box.
func (b *Bar) DiskContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleDisk).Load(), x, y, b.scale)
}

// UpdatesContains reports whether a logical surface coordinate is inside the
// last-update module box.
func (b *Bar) UpdatesContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleUpdates).Load(), x, y, b.scale)
}

// AIContains reports whether a logical surface coordinate is inside the AI
// usage module box.
func (b *Bar) AIContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleAI).Load(), x, y, b.scale)
}

// GitHubContains reports whether a logical surface coordinate is inside the
// GitHub module box. The box is empty while the module is hidden.
func (b *Bar) GitHubContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleGitHub).Load(), x, y, b.scale)
}

// SetTrayDrawer selects the tray mode on this bar. Every output shares the
// mode; normal draws the icon row, drawer keeps the chevron at the right edge
// and shows its icons while the pointer is inside the group. Switching modes
// resets the stored hover and hold-open state so every output starts collapsed
// together: a pointer left over one monitor's tray must not keep that one
// expanded while the others close.
func (b *Bar) SetTrayDrawer(drawer bool) {
	changed := b.trayDrawer.Swap(drawer) != drawer
	resetHeld := b.trayHoldOpen.Swap(false)
	if drawer {
		resetHovered := b.trayHovered.Swap(false)
		changed = changed || resetHovered || resetHeld
	} else {
		changed = changed || resetHeld
	}
	if changed {
		b.invalidate()
	}
}

// SetTrayHovered stores this output's pointer-inside state in both modes, so a
// mode switch can read it without a fresh motion event. Only drawer mode
// changes what is drawn, so normal mode records the value without repainting.
func (b *Bar) SetTrayHovered(hovered bool) {
	if b.trayHovered.Swap(hovered) == hovered {
		return
	}
	if b.trayDrawer.Load() {
		b.invalidate()
	}
}

// SetTrayHoldOpen keeps a drawer expanded while its dbusmenu card is open.
func (b *Bar) SetTrayHoldOpen(hold bool) {
	if b.trayHoldOpen.Swap(hold) == hold {
		return
	}
	b.invalidate()
}

func (b *Bar) trayExpanded() bool {
	return b.trayDrawer.Load() && (b.trayHovered.Load() || b.trayHoldOpen.Load())
}

func (b *Bar) invalidate() {
	if b.invalidateFn != nil {
		b.invalidateFn()
		return
	}
	if b.surface != nil {
		b.Invalidate()
	}
}

// SetLayout replaces this bar's module order. The slices are copied and unknown
// ids dropped, so the caller can keep one shared Layout value for every output.
func (b *Bar) SetLayout(layout Layout) {
	copied := Layout{
		Left:   copyModules(layout.Left),
		Center: copyModules(layout.Center),
		Right:  copyModules(layout.Right),
	}
	b.layout.Store(&copied)
	enabled := enabledModules(copied)
	for id := ModuleID(0); id < NumModules; id++ {
		if enabled[id] {
			continue
		}
		if id == ModuleTray {
			b.trayGroupBox.Store(0)
			b.trayHits.Store(nil)
			continue
		}
		b.box(id).Store(0)
		if id == ModuleWorkspaces {
			b.workspaceRow.Store(nil)
		}
	}
}

func copyModules(ids []ModuleID) []ModuleID {
	if len(ids) == 0 {
		return nil
	}
	copied := make([]ModuleID, 0, len(ids))
	seen := make(map[ModuleID]bool, len(ids))
	for _, id := range ids {
		if id >= NumModules || seen[id] {
			continue
		}
		seen[id] = true
		copied = append(copied, id)
	}
	return copied
}

func (b *Bar) currentLayout() Layout {
	if layout := b.layout.Load(); layout != nil {
		return *layout
	}
	return defaultBarLayout
}

// SectionOf returns the layout section a module is drawn in, so a card opened
// from it can anchor by that section. A module the current layout does not draw
// falls back to the right section.
func (b *Bar) SectionOf(id ModuleID) settings.Section {
	layout := b.currentLayout()
	for _, candidate := range layout.Left {
		if candidate == id {
			return settings.SectionLeft
		}
	}
	for _, candidate := range layout.Center {
		if candidate == id {
			return settings.SectionCenter
		}
	}
	return settings.SectionRight
}

// SetTextModules replaces this bar's icon/text state with an immutable copy of
// ids. Unknown ids are ignored, so a stale file cannot invent a text module.
func (b *Bar) SetTextModules(ids []string) {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if settings.ValidTextModule(id) {
			set[id] = true
		}
	}
	b.textModules.Store(&set)
}

// textMode reports the drawn label mode for a module id; nil or a missing id
// keeps the icon default.
func (b *Bar) textMode(id string) modules.Mode {
	set := b.textModules.Load()
	if set != nil && (*set)[id] {
		return modules.ModeText
	}
	return modules.ModeIcon
}

// SetMediaCompact selects the compact media label on this bar. The mode is
// session-only and shared by every output; the caller repaints once.
func (b *Bar) SetMediaCompact(compact bool) {
	b.mediaCompact.Store(compact)
}

// WorkspaceStyle reports this bar's drawn workspace form.
func (b *Bar) WorkspaceStyle() modules.WorkspaceStyle {
	return modules.WorkspaceStyle(b.workspaceStyle.Load())
}

// SetWorkspaceStyle selects the numbered or pill workspace form on this bar.
// The store is atomic because the main loop toggles it while the paint path
// reads it. A style change is never animated: the transition snaps on the next
// frame and the bar repaints once when the value actually changed.
func (b *Bar) SetWorkspaceStyle(style modules.WorkspaceStyle) {
	if style != modules.WorkspacePills {
		style = modules.WorkspaceNumbers
	}
	if b.workspaceStyle.Swap(uint32(style)) == uint32(style) {
		return
	}
	b.invalidate()
}

// frameStep advances the workspace morph once per compositor frame. It runs
// after each committed frame callback, outside the Wayland lock, so it only
// reads the atomic running flag and asks for exactly one more frame while the
// morph is unsettled. A settled bar arms nothing and holds no timer.
func (b *Bar) frameStep() {
	if b.hidden.Load() || !b.workspaceAnimating.Load() {
		return
	}
	b.invalidate()
}

// WiFiContains reports whether a logical surface coordinate is inside the
// Wi-Fi module box.
func (b *Bar) WiFiContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleWiFi).Load(), x, y, b.scale)
}

// BluetoothContains reports whether a logical surface coordinate is inside the
// Bluetooth module box. The box is empty while no adapter is present.
func (b *Bar) BluetoothContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleBluetooth).Load(), x, y, b.scale)
}

// ClockContains reports whether a logical surface coordinate is inside the
// clock's hit box. The clock opens the calendar; middle and right clicks there
// do nothing.
func (b *Bar) ClockContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleClock).Load(), x, y, b.scale)
}

// MediaContains reports whether a logical surface coordinate is inside the
// centred media label's hit box.
func (b *Bar) MediaContains(x, y int32) bool {
	return b.containsBox(b.box(ModuleMedia).Load(), x, y, b.scale)
}

// WorkspaceAt returns the workspace whose cell covers a logical surface
// coordinate. Only the drawn row counts: its one-pixel lead, the space after
// the last cell and the rest of the bar are not a workspace. A vertical bar
// maps the same cells down the primary Y axis and keeps the bar's 36 px width
// as the cross-axis bound.
func (b *Bar) WorkspaceAt(x, y int32) (niri.Workspace, bool) {
	row := b.workspaceRow.Load()
	if row == nil || row.scale <= 0 {
		return niri.Workspace{}, false
	}
	if row.vertical {
		if x < 0 || x >= b.thickness() {
			return niri.Workspace{}, false
		}
		index := modules.VerticalWorkspaceCellAt(row.start, len(row.workspaces), y*row.scale, row.scale)
		if index < 0 {
			return niri.Workspace{}, false
		}
		return row.workspaces[index], true
	}
	if y < 0 || y >= theme.BarHeight {
		return niri.Workspace{}, false
	}
	index := modules.WorkspaceCellAt(row.start, len(row.workspaces), x*row.scale, row.scale)
	if index < 0 {
		return niri.Workspace{}, false
	}
	return row.workspaces[index], true
}

// Workspaces returns a copy of the workspaces currently displayed on this bar.
func (b *Bar) Workspaces() []niri.Workspace {
	row := b.workspaceRow.Load()
	if row == nil || len(row.workspaces) == 0 {
		return nil
	}
	return append([]niri.Workspace(nil), row.workspaces...)
}

// storeWorkspaceRow records the row a horizontal section just drew. The bar
// keeps its own copy because the snapshot slice is rebuilt on the next frame.
func (b *Bar) storeWorkspaceRow(left int32, workspaces []niri.Workspace, scale int32) {
	b.storeWorkspaceRun(left, workspaces, scale, false)
}

// storeWorkspaceColumn records the column a vertical bar just drew down its
// primary Y axis.
func (b *Bar) storeWorkspaceColumn(top int32, workspaces []niri.Workspace, scale int32) {
	b.storeWorkspaceRun(top, workspaces, scale, true)
}

func (b *Bar) storeWorkspaceRun(start int32, workspaces []niri.Workspace, scale int32, vertical bool) {
	if len(workspaces) == 0 || scale <= 0 {
		b.workspaceRow.Store(nil)
		return
	}
	b.workspaceRow.Store(&workspaceRowState{
		start:      start,
		workspaces: append([]niri.Workspace(nil), workspaces...),
		scale:      scale,
		vertical:   vertical,
	})
}

// TrayIconHitAt returns the drawn tray icon under a logical surface coordinate,
// including its physical primary-axis box, so a click can anchor a card on the
// icon. On a vertical bar the hit's Left/Right fields hold its Y bounds (see
// DrawTrayVertical); the cross axis is checked against the bar width.
func (b *Bar) TrayIconHitAt(x, y int32) (tray.Hit, bool) {
	hits := b.trayHits.Load()
	if hits == nil {
		return tray.Hit{}, false
	}
	cur := b.currentPlacement()
	primary, cross := x*b.scale, y*b.scale
	if cur.Position.Vertical() {
		primary, cross = y*b.scale, x*b.scale
	}
	if cross < 0 || cross >= cur.Thickness()*b.scale {
		return tray.Hit{}, false
	}
	for _, hit := range *hits {
		if primary >= hit.Left && primary < hit.Right {
			return hit, true
		}
	}
	return tray.Hit{}, false
}

// ModuleMidpoint returns the logical primary-axis midpoint of one drawn module
// box, or (0, false) when the module is not currently drawn. The box already
// carries the horizontal hit padding; a vertical live module stores its exact
// lane span. Phase 3C anchors a popup card on this logical coordinate instead
// of assuming the horizontal X axis.
func (b *Bar) ModuleMidpoint(id ModuleID) (int32, bool) {
	if id >= NumModules || b.scale <= 0 {
		return 0, false
	}
	var packed int64
	if id == ModuleTray {
		packed = b.trayGroupBox.Load()
	} else {
		packed = b.box(id).Load()
	}
	start, end := unpackBox(packed)
	if end <= start {
		return 0, false
	}
	return int32((int64(start) + int64(end)) / (2 * int64(b.scale))), true
}

// TrayIconMidpoint returns the logical primary-axis midpoint of one drawn tray
// icon, or (0, false) when that index is not currently drawn. Phase 3C anchors
// a tray card on the icon by this value instead of assuming a horizontal row.
func (b *Bar) TrayIconMidpoint(index int) (int32, bool) {
	hits := b.trayHits.Load()
	if hits == nil || index < 0 || index >= len(*hits) || b.scale <= 0 {
		return 0, false
	}
	hit := (*hits)[index]
	if hit.Right <= hit.Left {
		return 0, false
	}
	return int32((int64(hit.Left) + int64(hit.Right)) / (2 * int64(b.scale))), true
}

// TrayItemAt returns the tray item under a logical surface coordinate.
func (b *Bar) TrayItemAt(x, y int32) (tray.Target, bool) {
	hit, ok := b.TrayIconHitAt(x, y)
	return hit.Target, ok
}

// TrayContains reports whether a logical surface coordinate is inside the tray
// group, including the gaps between icons and the padding. The bar uses it to
// route a middle press to the mode toggle and to track drawer hover; item
// actions still go through TrayItemAt.
func (b *Bar) TrayContains(x, y int32) bool {
	if b.containsBox(b.trayGroupBox.Load(), x, y, b.scale) {
		return true
	}
	// Before the first draw there is no group box yet; fall back to the
	// per-icon boxes so a press still reaches its item.
	_, ok := b.TrayItemAt(x, y)
	return ok
}

// thickness is the bar's cross-axis size for the current edge, with the
// production horizontal default normalized away on a side edge.
func (b *Bar) thickness() int32 {
	return normalizePlacement(b.currentPlacement()).Thickness()
}

// containsBox reports whether a logical surface point falls inside one packed
// primary-axis bound. A horizontal bar's primary axis is X and its cross axis
// is the bar height; a vertical bar's primary axis is Y and its cross axis is
// the bar width. The packed [start, end) pair always describes the primary
// axis, so one store serves every module in both orientations.
func (b *Bar) containsBox(packed int64, x, y, scale int32) bool {
	start, end := unpackBox(packed)
	if end <= start {
		return false
	}
	cur := b.currentPlacement()
	primary, cross := x, y
	if cur.Position.Vertical() {
		primary, cross = y, x
	}
	primary, cross = primary*scale, cross*scale
	return primary >= start && primary < end &&
		cross >= 0 && cross < cur.Thickness()*scale
}

// drawTray paints the normal icon row or the drawer chevron plus its
// clip-revealed icons, right-aligned to rightLimit, and stores the group box
// and per-icon hits. Icon hits are published only in drawer mode when the
// reveal has settled at fully open.
func (b *Bar) drawTray(canvas *render.Canvas, scale, rightLimit int32, entries []tray.Entry, present, drawer, expanded bool) (int32, bool) {
	if !present {
		b.trayHits.Store(&[]tray.Hit{})
		b.trayGroupBox.Store(0)
		return rightLimit, false
	}
	var left int32
	var hits []tray.Hit
	if drawer {
		left, hits = modules.DrawTrayDrawer(canvas, b.faces, entries, scale, rightLimit, expanded)
	} else {
		left, hits = modules.DrawTray(canvas, entries, scale, rightLimit)
	}
	b.trayHits.Store(&hits)
	b.trayGroupBox.Store(packBox(left, rightLimit))
	return left, true
}

// drawTrayVertical paints the vertical tray column: normal mode stacks the 12
// px icons down from top, drawer mode keeps a chevron at the bottom and reveals
// the icons above it. Icon hits store their Y bounds in Hit.Left/Hit.Right, so
// the bar's axis-aware hit testing reads the same packed store as a horizontal
// row.
func (b *Bar) drawTrayVertical(d *moduleDraw, top int32) (int32, bool) {
	if !d.state.trayPresent {
		b.trayHits.Store(&[]tray.Hit{})
		b.trayGroupBox.Store(0)
		return 0, false
	}
	height := modules.TrayHeight(b.faces, d.state.trayEntries, d.scale, d.state.trayDrawer, d.state.trayExpanded)
	if height <= 0 {
		b.trayHits.Store(&[]tray.Hit{})
		b.trayGroupBox.Store(0)
		return 0, false
	}
	groupTop, hits := modules.DrawTrayVertical(d.canvas, b.faces, d.state.trayEntries, d.scale, top, height,
		d.state.trayDrawer, d.state.trayExpanded)
	b.trayHits.Store(&hits)
	b.trayGroupBox.Store(packBox(groupTop, groupTop+height))
	return height, true
}

// moduleSnapshot is every module's state for one frame, sampled before both
// section drawing and measurement so the two passes see the same data.
type moduleSnapshot struct {
	workspaces []niri.Workspace

	batteryPercentage int
	batteryState      uint32
	batteryOK         bool

	trayEntries  []tray.Entry
	trayPresent  bool
	trayDrawer   bool
	trayExpanded bool

	volumePercentage int
	volumeMuted      bool
	volumeOK         bool

	system         system.Snapshot
	networkState   network.State
	bluetoothState bluetooth.Snapshot
	bluetoothLabel string
	bluetoothCount int
	aiPercent      int
	aiLongPercent  int
	aiOK           bool
	githubCount    int
	githubOK       bool
	githubVisible  bool
	updateStatus   lastupdate.Status

	timerText      string
	timerReference string
	timerPaused    bool

	mediaVisible bool
	mediaText    string
	mediaTitle   string
	mediaPaused  bool
	mediaCompact bool
}

// moduleDraw carries one frame's canvas and state through section assembly.
// measure is a zero-width canvas: every glyph is clipped away but each module
// still returns the exact geometry it would draw.
type moduleDraw struct {
	bar           *Bar
	canvas        *render.Canvas
	scale         int32
	state         moduleSnapshot
	measureCanvas render.Canvas
	// workspaceStyle and workspaceCells are one frame's workspace form and its
	// interpolated pill shapes, sampled before the sections draw.
	workspaceStyle modules.WorkspaceStyle
	workspaceCells []modules.WorkspaceCellAnim
}

const measureAnchor int32 = 1 << 20

// snapshot reads one frame's state. enabled is the layout's module lookup, so a
// module the current layout does not draw never queries its client. That keeps
// hidden UPower, NetworkManager, BlueZ and MPRIS backends asleep instead of
// paying a D-Bus round trip on every paint.
func (b *Bar) snapshot(scale int32, enabled [NumModules]bool) moduleSnapshot {
	state := moduleSnapshot{updateStatus: lastupdate.Status{Missing: true}}

	b.backendMu.RLock()
	batteryClient := b.battery
	updateClient := b.updates
	wifiClient := b.wifi
	bluetoothClient := b.bluetooth
	mediaClient := b.media
	b.backendMu.RUnlock()

	if enabled[ModuleWorkspaces] && b.niri != nil {
		if b.outputName == "" {
			state.workspaces = b.niri.WorkspacesAll()
		} else {
			state.workspaces = b.niri.WorkspacesFor(b.outputName)
		}
	}
	if enabled[ModuleBattery] && batteryClient != nil {
		if percentage, status, ok := batteryClient.Snapshot(); ok {
			state.batteryPercentage, state.batteryState, state.batteryOK = percentage, status, true
		}
	}
	if enabled[ModuleTray] {
		state.trayDrawer = b.trayDrawer.Load()
		state.trayPresent = b.tray != nil && b.tray.VisibleCount() > 0
		state.trayExpanded = b.trayExpanded()
		if state.trayPresent && (!state.trayDrawer || state.trayExpanded) {
			state.trayEntries = b.tray.Entries(scale)
		}
	}
	if enabled[ModuleVolume] && b.audio != nil {
		state.volumePercentage, state.volumeMuted, state.volumeOK = b.audio.Snapshot()
	}
	if systemEnabled(enabled) && b.system != nil {
		state.system = b.system.Snapshot()
	}
	if enabled[ModuleWiFi] && wifiClient != nil {
		state.networkState = wifiClient.Snapshot()
	}
	if enabled[ModuleBluetooth] && bluetoothClient != nil {
		state.bluetoothState = bluetoothClient.Snapshot()
		for _, device := range state.bluetoothState.Devices {
			if device.Connected {
				state.bluetoothCount++
			}
		}
	}
	if enabled[ModuleBluetooth] && b.bluetoothText != nil {
		state.bluetoothLabel = b.bluetoothText(state.bluetoothState)
	}
	if enabled[ModuleAI] && b.aiUsage != nil {
		state.aiPercent, state.aiLongPercent, state.aiOK = b.aiUsage()
	}
	if enabled[ModuleGitHub] && b.githubUnread != nil {
		state.githubCount, state.githubOK, state.githubVisible = b.githubUnread()
	}
	if enabled[ModuleClock] && b.timerText != nil {
		state.timerText, state.timerReference, state.timerPaused = b.timerText()
	}
	if enabled[ModuleUpdates] && updateClient != nil {
		state.updateStatus = updateClient.Snapshot()
	}
	if enabled[ModuleMedia] && mediaClient != nil {
		media := mediaClient.Snapshot()
		state.mediaVisible, state.mediaText, state.mediaTitle, state.mediaPaused = media.Visible, media.Text, media.Title, media.Paused
		state.mediaCompact = b.mediaCompact.Load()
	}
	return state
}

// enabledModules turns a layout into a fixed lookup. It is a value, not a map,
// so a paint allocates nothing and every check is a bounds check.
func enabledModules(layout Layout) [NumModules]bool {
	var enabled [NumModules]bool
	for _, section := range [3][]ModuleID{layout.Left, layout.Center, layout.Right} {
		for _, id := range section {
			if id < NumModules {
				enabled[id] = true
			}
		}
	}
	return enabled
}

// systemEnabled reports whether any module reading the shared system client is
// drawn. One client feeds CPU, memory, disk and recording.
func systemEnabled(enabled [NumModules]bool) bool {
	return enabled[ModuleCPU] || enabled[ModuleMemory] || enabled[ModuleDisk] || enabled[ModuleRecording]
}

// drawAtNextLeft draws a right-aligned module to the left of nextLeft. Titles
// needing their own placement (workspaces, media, clock, tray) are handled by
// the section assembly and return nothing here.
func (d *moduleDraw) drawAtNextLeft(canvas *render.Canvas, id ModuleID, nextLeft int32) (int32, int32) {
	state := d.state
	faces := d.bar.faces
	scale := d.scale
	switch id {
	case ModuleWorkspaces:
		width := modules.WorkspacesWidth(faces, state.workspaces, scale)
		if width <= 0 {
			return 0, 0
		}
		right := nextLeft - theme.ModuleTextGap*scale
		left := right - width
		if left < 0 {
			left = 0
		}
		return left, modules.DrawWorkspacesStyledAt(canvas, faces, state.workspaces, scale, left,
			d.workspaceStyle, d.workspaceCells)
	case ModuleRecording:
		return modules.DrawRecording(canvas, faces, scale, nextLeft, state.system.Recording)
	case ModuleUpdates:
		return modules.DrawUpdate(canvas, faces, scale, nextLeft, state.updateStatus, d.bar.textMode(id.String()))
	case ModuleCPU:
		return modules.DrawCPU(canvas, faces, scale, nextLeft, state.system.CPUPercent, state.system.CPUOK, d.bar.textMode(id.String()))
	case ModuleMemory:
		return modules.DrawMemory(canvas, faces, scale, nextLeft, state.system.MemoryGiB, state.system.MemoryOK, d.bar.textMode(id.String()))
	case ModuleDisk:
		return modules.DrawDisk(canvas, faces, scale, nextLeft, state.system.DiskPercent, state.system.DiskOK, d.bar.textMode(id.String()))
	case ModuleAI:
		return modules.DrawAIUsage(canvas, faces, scale, nextLeft, state.aiPercent, state.aiLongPercent, state.aiOK, d.bar.textMode(id.String()))
	case ModuleGitHub:
		return modules.DrawGitHub(canvas, faces, scale, nextLeft, state.githubCount, state.githubOK, state.githubVisible, d.bar.textMode(id.String()))
	case ModuleBluetooth:
		return modules.DrawBluetooth(canvas, faces, scale, nextLeft,
			state.bluetoothState.Present, state.bluetoothState.Powered, state.bluetoothState.ConnectedDevice(),
			state.bluetoothLabel, d.bar.textMode(id.String()))
	case ModuleWiFi:
		return modules.DrawWiFi(canvas, faces, scale, nextLeft, state.networkState.Label(), state.networkState.Signal,
			state.networkState.HasSignal, state.networkState.Disconnected(), state.networkState.Kind != network.KindEthernet,
			state.networkState.Connectivity, d.bar.textMode(id.String()))
	case ModuleVolume:
		return modules.DrawVolume(canvas, faces, scale, nextLeft, state.volumePercentage, state.volumeMuted, state.volumeOK, d.bar.textMode(id.String()))
	case ModuleBattery:
		return modules.DrawBattery(canvas, faces, scale, nextLeft, state.batteryPercentage, state.batteryState, state.batteryOK, d.bar.textMode(id.String()))
	}
	return 0, 0
}

// measure returns the ink width a module would draw, or zero when the module
// is currently hidden.
func (d *moduleDraw) measure(id ModuleID) int32 {
	if id == ModuleTray {
		return modules.TrayWidth(d.bar.faces, d.state.trayEntries, d.scale, d.state.trayDrawer, d.state.trayExpanded)
	}
	if id == ModuleWorkspaces {
		return modules.WorkspacesWidth(d.bar.faces, d.state.workspaces, d.scale)
	}
	if id == ModuleClock {
		left, right := d.drawClock(&d.measureCanvas, measureAnchor)
		if right <= left {
			return 0
		}
		return right - left
	}
	left, right := d.drawAtNextLeft(&d.measureCanvas, id, measureAnchor)
	if right <= left {
		return 0
	}
	return right - left
}

// mediaLabel returns the ellipsised media text and width that fit between the
// left and right sections, or an empty label when no player is shown. reserved
// is the measured width of the other centre siblings plus their gaps: the group
// is centred on the bar, so each side loses half of it and media never pushes
// the siblings into the left or right sections.
func (d *moduleDraw) mediaLabel(leftBound, rightBound, reserved int32) (string, int32) {
	if !d.state.mediaVisible || d.bar.faces == nil {
		return "", 0
	}
	if reserved > 0 {
		// Round up so the limiting side always loses at least half of the
		// reservation; the other side may lose one extra pixel, which only makes
		// the media label slightly shorter.
		pad := (reserved + 1) / 2
		leftBound += pad
		rightBound -= pad
		if leftBound >= rightBound {
			return "", 0
		}
	}
	label := modules.MediaLabel(d.bar.faces, d.canvas.W, leftBound, rightBound, d.scale, d.state.mediaText, d.state.mediaTitle, d.state.mediaCompact)
	width := modules.MediaTextWidth(d.bar.faces, d.scale, label)
	if width <= 0 {
		return "", 0
	}
	return label, width
}

// drawClock renders the clock plus the shared countdown, if one is running.
// It keeps the timer text out of every section routine.
func (d *moduleDraw) drawClock(canvas *render.Canvas, rightLimit int32) (int32, int32) {
	return modules.DrawClockWithTimer(canvas, d.bar.faces, d.scale, rightLimit,
		d.state.timerText, d.state.timerReference, d.state.timerPaused)
}

func (d *moduleDraw) storeBox(id ModuleID, left, right int32) {
	if right <= left {
		return
	}
	d.bar.box(id).Store(packBox(left-6*d.scale, right+8*d.scale))
}

// drawRightSection draws the section from the right edge leftwards, so the
// default chain keeps its current order and pixel positions.
func (b *Bar) drawRightSection(d *moduleDraw, section []ModuleID) int32 {
	nextLeft := d.canvas.W
	leftmost := int32(0)
	drawn := false

	for index := len(section) - 1; index >= 0; index-- {
		id := section[index]
		var left, right int32
		switch id {
		case ModuleMedia:
			label, width := d.mediaLabel(0, nextLeft, 0)
			if width <= 0 {
				continue
			}
			right = nextLeft - theme.ModuleTextGap*d.scale
			left = right - width
			modules.DrawMediaText(d.canvas, b.faces, d.scale, left, label, d.state.mediaPaused)
		case ModuleClock:
			if drawn {
				rightLimit := nextLeft - (theme.ModuleTextGap-theme.ClockRightInset)*d.scale
				left, right = d.drawClock(d.canvas, rightLimit)
			} else {
				left, right = d.drawClock(d.canvas, nextLeft)
			}
		case ModuleTray:
			left, right = b.drawTrayAt(d, nextLeft, false)
			if right <= left {
				continue
			}
			if !drawn || left < leftmost {
				leftmost = left
			}
			drawn = true
			nextLeft = left
			continue
		default:
			left, right = d.drawAtNextLeft(d.canvas, id, nextLeft)
			if id == ModuleWorkspaces && right > left {
				b.storeWorkspaceRow(left, d.state.workspaces, d.scale)
			}
		}
		if right <= left {
			continue
		}
		d.storeBox(id, left, right)
		if !drawn || left < leftmost {
			leftmost = left
		}
		drawn = true
		nextLeft = left
	}

	if drawn {
		b.moduleBox.Store(packBox(leftmost-6*d.scale, d.canvas.W))
	}
	return nextLeft
}

// drawTrayAt places the tray group against nextLeft with the standard ink gap
// to the module on its right. It returns the group's box, or an empty box when
// no item is visible.
func (b *Bar) drawTrayAt(d *moduleDraw, nextLeft int32, leftAligned bool) (int32, int32) {
	if !d.state.trayPresent {
		return 0, 0
	}
	var rightLimit int32
	if leftAligned {
		rightLimit = nextLeft
	} else {
		rightLimit = nextLeft - (theme.ModuleTextGap-theme.TrayPadding)*d.scale
	}
	groupLeft, drawn := b.drawTray(d.canvas, d.scale, rightLimit, d.state.trayEntries, d.state.trayPresent, d.state.trayDrawer, d.state.trayExpanded)
	if !drawn {
		return 0, 0
	}
	padding := theme.TrayPadding * d.scale
	return groupLeft + padding, rightLimit - padding
}

// drawLeftSection lays the section out left to right. A module's ink starts
// where the previous module's ink ended plus one standard gap.
func (b *Bar) drawLeftSection(d *moduleDraw, section []ModuleID, rightBound int32) int32 {
	gap := theme.ModuleTextGap * d.scale
	cursor := int32(0)
	drawn := false

	for _, id := range section {
		var left, right int32
		switch id {
		case ModuleWorkspaces:
			width := d.measure(ModuleWorkspaces)
			if width <= 0 {
				continue
			}
			left = cursor
			right = modules.DrawWorkspacesStyledAt(d.canvas, b.faces, d.state.workspaces, d.scale, cursor,
				d.workspaceStyle, d.workspaceCells)
			b.storeWorkspaceRow(cursor, d.state.workspaces, d.scale)
			if cursor == 0 {
				b.box(ModuleWorkspaces).Store(packBox(0, right))
			} else {
				d.storeBox(id, left, right)
			}
		case ModuleMedia:
			label, width := d.mediaLabel(0, rightBound, 0)
			if width <= 0 {
				continue
			}
			right = cursor + width
			modules.DrawMediaText(d.canvas, b.faces, d.scale, cursor, label, d.state.mediaPaused)
			left = cursor
			b.box(ModuleMedia).Store(packBox(left-6*d.scale, right+8*d.scale))
		case ModuleTray:
			width := d.measure(ModuleTray)
			if width <= 0 {
				continue
			}
			left, right = b.drawTrayAt(d, cursor+width, true)
			if right <= left {
				continue
			}
		case ModuleClock:
			width := d.measure(ModuleClock)
			if width <= 0 {
				continue
			}
			left, right = d.drawClock(d.canvas, cursor+width+theme.ClockRightInset*d.scale)
			d.storeBox(id, left, right)
			right = left + width
		default:
			width := d.measure(id)
			if width <= 0 {
				continue
			}
			left, right = d.drawAtNextLeft(d.canvas, id, cursor+width+gap)
			d.storeBox(id, left, right)
		}
		if right <= 0 {
			continue
		}
		cursor = right + gap
		drawn = true
	}
	if !drawn {
		return 0
	}
	return cursor - gap
}

// drawCenterSection centres one measured group between the left and right
// sections. A lone media label keeps its exact previous width and position.
func (b *Bar) drawCenterSection(d *moduleDraw, section []ModuleID, leftBound, rightBound int32) {
	gap := theme.ModuleTextGap * d.scale
	type item struct {
		id    ModuleID
		width int32
		label string
	}
	// Measure the other centre modules first: the media title has to leave
	// their widths and the group's gaps free, or a centred group would spill
	// into the left or right section.
	reserved := int32(0)
	centreModules := 0
	for _, id := range section {
		if id == ModuleMedia {
			centreModules++
			continue
		}
		if width := d.measure(id); width > 0 {
			reserved += width
			centreModules++
		}
	}
	if centreModules > 1 {
		reserved += gap * int32(centreModules-1)
	}
	items := make([]item, 0, len(section))
	total := int32(0)
	for _, id := range section {
		switch id {
		case ModuleMedia:
			label, width := d.mediaLabel(leftBound, rightBound, reserved)
			if width <= 0 {
				continue
			}
			items = append(items, item{id: id, width: width, label: label})
		default:
			width := d.measure(id)
			if width <= 0 {
				continue
			}
			items = append(items, item{id: id, width: width})
		}
		if len(items) > 1 {
			total += gap
		}
		total += items[len(items)-1].width
	}
	if len(items) == 0 {
		return
	}
	x := (d.canvas.W - total) / 2
	for _, entry := range items {
		switch entry.id {
		case ModuleWorkspaces:
			right := modules.DrawWorkspacesStyledAt(d.canvas, b.faces, d.state.workspaces, d.scale, x,
				d.workspaceStyle, d.workspaceCells)
			b.storeWorkspaceRow(x, d.state.workspaces, d.scale)
			d.storeBox(entry.id, x, right)
		case ModuleMedia:
			modules.DrawMediaText(d.canvas, b.faces, d.scale, x, entry.label, d.state.mediaPaused)
			b.box(ModuleMedia).Store(packBox(x-6*d.scale, x+entry.width+8*d.scale))
		case ModuleTray:
			_, _ = b.drawTrayAt(d, x+entry.width, true)
		case ModuleClock:
			left, right := d.drawClock(d.canvas, x+entry.width+theme.ClockRightInset*d.scale)
			d.storeBox(entry.id, left, right)
		default:
			left, right := d.drawAtNextLeft(d.canvas, entry.id, x+entry.width+gap)
			d.storeBox(entry.id, left, right)
		}
		x += entry.width + gap
	}
}

// verticalCell is one measured module in a vertical lane.
type verticalCell struct {
	id     ModuleID
	height int32
}

// fitVerticalCells keeps the leading modules that fit inside limit, leaving a
// gap between adjacent visible cells. A module that would overflow is dropped
// whole, and every later module is dropped with it so the configured order
// stays intact instead of jumping around the overflow.
func fitVerticalCells(ids []ModuleID, limit, gap int32, measure func(ModuleID) int32) []verticalCell {
	if limit <= 0 {
		return nil
	}
	cells := make([]verticalCell, 0, len(ids))
	total := int32(0)
	for _, id := range ids {
		height := measure(id)
		if height <= 0 {
			continue
		}
		cost := height
		if len(cells) > 0 {
			cost += gap
		}
		if total+cost > limit {
			break
		}
		cells = append(cells, verticalCell{id: id, height: height})
		total += cost
	}
	return cells
}

func verticalCellsHeight(cells []verticalCell, gap int32) int32 {
	if len(cells) == 0 {
		return 0
	}
	total := int32(0)
	for _, cell := range cells {
		total += cell.height
	}
	return total + gap*int32(len(cells)-1)
}

// verticalCellHeight measures one module's drawn cell on the primary Y axis.
// Modules that are hidden (no player, no recording, no adapter, no tray item)
// report zero, so the lane closes the gap exactly as the horizontal chain does.
func (d *moduleDraw) verticalCellHeight(id ModuleID) int32 {
	switch id {
	case ModuleWorkspaces:
		if len(d.state.workspaces) == 0 {
			return 0
		}
		return modules.VerticalWorkspacesHeight(len(d.state.workspaces), d.scale)
	case ModuleTray:
		if !d.state.trayPresent {
			return 0
		}
		return modules.TrayHeight(d.bar.faces, d.state.trayEntries, d.scale, d.state.trayDrawer, d.state.trayExpanded)
	case ModuleClock:
		return modules.VerticalClockHeight(d.scale, d.state.timerText, d.state.timerReference)
	}
	// Text and icons are clipped away on the zero-width measure canvas, but the
	// module still returns the exact cell height it would draw.
	return d.drawVerticalCell(&d.measureCanvas, id, 0)
}

// drawVerticalCell paints one module cell whose top edge is y and returns its
// height. A hidden module returns zero and draws nothing.
func (d *moduleDraw) drawVerticalCell(canvas *render.Canvas, id ModuleID, y int32) int32 {
	state := d.state
	faces := d.bar.faces
	scale := d.scale
	mode := d.bar.textMode(id.String())
	switch id {
	case ModuleWorkspaces:
		return modules.DrawVerticalWorkspaces(canvas, faces, state.workspaces, scale, y,
			d.workspaceStyle, d.workspaceCells)
	case ModuleMedia:
		return modules.DrawVerticalMedia(canvas, faces, scale, y, state.mediaVisible, state.mediaPaused)
	case ModuleRecording:
		return modules.DrawVerticalRecording(canvas, faces, scale, y, state.system.Recording, mode)
	case ModuleUpdates:
		return modules.DrawVerticalUpdates(canvas, faces, scale, y, state.updateStatus, mode)
	case ModuleCPU:
		return modules.DrawVerticalCPU(canvas, faces, scale, y, state.system.CPUPercent, state.system.CPUOK, mode)
	case ModuleMemory:
		return modules.DrawVerticalMemory(canvas, faces, scale, y, state.system.MemoryGiB, state.system.MemoryOK, mode)
	case ModuleDisk:
		return modules.DrawVerticalDisk(canvas, faces, scale, y, state.system.DiskPercent, state.system.DiskOK, mode)
	case ModuleAI:
		return modules.DrawVerticalAIUsage(canvas, faces, scale, y, state.aiPercent, state.aiLongPercent, state.aiOK, mode)
	case ModuleGitHub:
		return modules.DrawVerticalGitHub(canvas, faces, scale, y, state.githubCount, state.githubOK, state.githubVisible, mode)
	case ModuleBluetooth:
		return modules.DrawVerticalBluetooth(canvas, faces, scale, y,
			state.bluetoothState.Present, state.bluetoothState.Powered, state.bluetoothCount, mode)
	case ModuleWiFi:
		return modules.DrawVerticalWiFi(canvas, faces, scale, y, state.networkState.Signal,
			state.networkState.HasSignal, state.networkState.Disconnected(), state.networkState.Kind != network.KindEthernet,
			state.networkState.Connectivity, mode)
	case ModuleVolume:
		return modules.DrawVerticalVolume(canvas, faces, scale, y, state.volumePercentage, state.volumeMuted, state.volumeOK, mode)
	case ModuleBattery:
		return modules.DrawVerticalBattery(canvas, faces, scale, y, state.batteryPercentage, state.batteryState, state.batteryOK, mode)
	case ModuleClock:
		return modules.DrawVerticalClock(canvas, faces, scale, y, state.timerText, state.timerReference, state.timerPaused)
	}
	return 0
}

// drawVertical lays out the same layout.json sections as lanes down the
// column: Left is the top lane, Center is the middle lane and Right is the
// bottom lane packed against the bottom edge in configured order. The bottom
// lane is reserved first, the top lane fits in what remains and the middle lane
// is clamped and centred in the leftover space, so no two cells overlap.
func (b *Bar) drawVertical(d *moduleDraw, layout Layout) {
	scale := d.scale
	height := d.canvas.H
	gap := theme.VerticalModuleGap * scale
	top := theme.VerticalEndInset * scale
	bottom := height - theme.VerticalEndInset*scale
	if bottom < top {
		bottom = top
	}

	bottomCells := fitVerticalCells(layout.Right, bottom-top, gap, d.verticalCellHeight)
	bottomHeight := verticalCellsHeight(bottomCells, gap)
	bottomStart := bottom - bottomHeight
	topLimit := bottomStart - top
	if bottomHeight > 0 {
		topLimit -= gap
	}
	if topLimit < 0 {
		topLimit = 0
	}
	topCells := fitVerticalCells(layout.Left, topLimit, gap, d.verticalCellHeight)
	topHeight := verticalCellsHeight(topCells, gap)

	topStart := top

	middleTop := topStart + topHeight
	if topHeight > 0 {
		middleTop += gap
	}
	middleBottom := bottomStart
	if bottomHeight > 0 {
		middleBottom -= gap
	}
	middleLimit := middleBottom - middleTop
	if middleLimit < 0 {
		middleLimit = 0
	}
	middleCells := fitVerticalCells(layout.Center, middleLimit, gap, d.verticalCellHeight)
	middleHeight := verticalCellsHeight(middleCells, gap)
	middleStart := middleTop + (middleLimit-middleHeight)/2

	b.drawVerticalCells(d, topCells, topStart, gap)
	b.drawVerticalCells(d, middleCells, middleStart, gap)
	b.drawVerticalCells(d, bottomCells, bottomStart, gap)
}

// drawVerticalCells paints a lane top to bottom in configured order. The
// height was measured during fitting, so the cell does not measure again.
func (b *Bar) drawVerticalCells(d *moduleDraw, cells []verticalCell, start, gap int32) {
	y := start
	for index, cell := range cells {
		if index > 0 {
			y += gap
		}
		b.drawVerticalCellSized(d, cell.id, y, cell.height)
		y += cell.height
	}
}

// drawVerticalCellSized draws one lane cell and records its primary-axis hit
// bounds for axis-aware clicks and midpoints. The tray keeps its own per-icon
// hits.
func (b *Bar) drawVerticalCellSized(d *moduleDraw, id ModuleID, top, height int32) {
	if id == ModuleTray {
		b.drawTrayVertical(d, top)
		return
	}
	if height <= 0 {
		return
	}
	if id == ModuleWorkspaces {
		modules.DrawVerticalWorkspaces(d.canvas, b.faces, d.state.workspaces, d.scale, top,
			d.workspaceStyle, d.workspaceCells)
		b.storeWorkspaceColumn(top, d.state.workspaces, d.scale)
	} else {
		d.drawVerticalCell(d.canvas, id, top)
	}
	b.box(id).Store(packBox(top, top+height))
}

func (b *Bar) draw(pixels []byte, width, height, stride int32, scale int32) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(theme.WithSurfaceOpacity(theme.BarBackground))

	b.clearHitBoxes()

	// One layout load and one fixed-size lookup feed both the snapshot gate and
	// the section assembly, so the frame cannot see two different layouts.
	layout := b.currentLayout()
	enabled := enabledModules(layout)

	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         scale,
		state:         b.snapshot(scale, enabled),
		measureCanvas: render.Canvas{H: height},
	}
	d.workspaceStyle = b.WorkspaceStyle()
	vertical := b.currentPlacement().Position.Vertical()
	settled := true
	if enabled[ModuleWorkspaces] {
		d.workspaceCells, settled = b.workspaceTransition.AdvanceOriented(d.state.workspaces,
			d.workspaceStyle, vertical, time.Now())
	} else {
		b.workspaceTransition.Reset()
	}
	if vertical {
		b.drawVertical(d, layout)
	} else {
		rightLeft := b.drawRightSection(d, layout.Right)
		leftRight := b.drawLeftSection(d, layout.Left, rightLeft)
		b.drawCenterSection(d, layout.Center, leftRight, rightLeft)
	}
	// Gate animation on actual workspace visibility so a removed or squeezed-out
	// workspace row never schedules 140 ms of invisible repaints.
	if b.workspaceRow.Load() == nil {
		b.workspaceTransition.Reset()
		b.workspaceAnimating.Store(false)
	} else {
		b.workspaceAnimating.Store(!settled)
	}
}
