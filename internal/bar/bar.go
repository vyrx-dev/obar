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
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
	"github.com/vyrx-dev/obar/internal/workspaces"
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
	Tray      *tray.Client
}

// BluetoothLabel is the short bar label plus the first connected named
// device and total connected count, derived with the card in cmd/obar.
type BluetoothLabel = modules.BluetoothLabel

// Clients groups the event sources a bar draws from so New's signature stays
// readable as modules are added.
type Clients struct {
	Workspaces workspaces.Source
	Battery    *battery.Client
	Audio      *audio.Client
	Updates    *lastupdate.Client
	System     *system.Client
	Network    *network.Client
	Bluetooth  *bluetooth.Client
	// BluetoothText derives the short Bluetooth label from a snapshot, keeping
	// the kind mapping with the card in cmd/obar/bluetooth.go.
	BluetoothText func(bluetooth.Snapshot) BluetoothLabel
	// AIUsage reads the shared AI usage label state, so every output draws the
	// auto-active account's shortest-window percentage and its long-horizon
	// zone.
	AIUsage func() (percent int, longPercent int, ok bool)
	// GitHubUnread reads the shared GitHub module state: the unread count, a
	// first-read flag and whether the module is shown at all.
	GitHubUnread func() (count int, ok bool, visible bool)
	// TimerLine returns the immutable countdown progress snapshot for the
	// desktop-facing edge line. The zero value hides the line.
	TimerLine      func() TimerLine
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

// traySourceFrom maps a disabled nil client to a nil interface. Assigning the
// typed pointer directly would leave a non-nil interface whose method calls
// panic.
func traySourceFrom(client *tray.Client) traySource {
	if client == nil {
		return nil
	}
	return client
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

// String returns the layout-file id for the module.
func (id ModuleID) String() string {
	if id >= NumModules {
		return ""
	}
	return settings.ModuleIDs[id]
}

func moduleID(name string) (ModuleID, bool) {
	for id, candidate := range settings.ModuleIDs {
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
	return LayoutFromModules(settings.DefaultModules())
}

// Publish the order and its mask together so each frame sees one layout.
type barLayout struct {
	Layout
	enabled [NumModules]bool
}

func newBarLayout(layout Layout) *barLayout {
	return &barLayout{Layout: layout, enabled: EnabledModules(layout)}
}

var defaultBarLayout = newBarLayout(defaultLayout())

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
	client     *wl.Client
	outputName string
	output     *wl.Output
	placement  theme.BarPlacement
	// barAtTop mirrors placement.Position for the draw thread: SetPlacement
	// updates it atomically before reanchoring, and New initializes it before
	// the first Realize.
	barAtTop        atomic.Bool
	scale           int32
	surface         *wl.LayerSurface
	faces           *render.FaceSet
	workspaceSource workspaces.Source
	battery         *battery.Client
	audio           *audio.Client
	updates         *lastupdate.Client
	system          *system.Client
	wifi            *network.Client
	bluetooth       *bluetooth.Client
	bluetoothText   func(bluetooth.Snapshot) BluetoothLabel
	aiUsage         func() (percent int, longPercent int, ok bool)
	githubUnread    func() (count int, ok bool, visible bool)
	timerLine       func() TimerLine
	media           *mpris.Client
	tray            traySource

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
	// moduleBox, leftBox and centerBox span each drawn section for the drag
	// gate so inter-module gaps and outer edge padding never start a drag;
	// each is zero when its section draws nothing.
	moduleBox    atomic.Int64
	leftBox      atomic.Int64
	centerBox    atomic.Int64
	trayHits     atomic.Pointer[[]tray.Hit]
	trayGroupBox atomic.Int64

	// workspaceRow is the drawn cell row and its list in draw order. A click
	// reads one whole frame through the atomic pointer, never a half update.
	// nil means no workspace row is drawn.
	workspaceRow atomic.Pointer[workspaceRowState]

	// physicalWidth is the last actual bar canvas width in physical pixels,
	// stored on every draw so main can schedule timer progress wakes from the
	// widest visible output without touching Wayland state.
	physicalWidth atomic.Int32

	// layout is the Phase 13 per-section order. Main hands every output the
	// same value and a nil pointer means the built-in default, so a bar
	// constructed directly still draws the current bar.
	layout atomic.Pointer[barLayout]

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

	// moduleModes is the three-state icon/icon+text/text display state. Every
	// bar is given the same immutable array, so all outputs draw the same labels.
	moduleModes atomic.Pointer[[NumModules]modules.Mode]

	// mediaCompact is the session-only compact media label: the headphones glyph
	// alone instead of the glyph and the song title. Every bar is given the same
	// value.
	mediaCompact atomic.Bool

	// workspaceStyle is the persisted workspace form (pills or numbers). The
	// main loop toggles it while the paint path reads it, so the store is an
	// atomic. workspaceTransition owns the pill morph; it is advanced only from
	// the paint path, which serializes on the Wayland lock, and frameStep reads
	// workspaceAnimating to request exactly the frames the morph still needs.
	workspaceStyle      atomic.Uint32
	workspaceTransition modules.WorkspaceTransition
	workspaceAnimating  atomic.Bool
	// trayTransition owns the drawer width morph. It is advanced only from the
	// draw path, and frameStep reads trayAnimating to request exactly the
	// compositor frames the morph still needs.
	trayTransition trayTransition
	trayAnimating  atomic.Bool

	// Drag previews are created on the first drag and reused. They are 28 px
	// layer-top strips with an empty input region, so the bar keeps the pointer
	// grab and the compositor places them with the bar's own exclusive zones.
	// Hiding the bar destroys them, so a parked strip cannot keep a zone or a
	// surface around while the bar is gone.
	dragPreviews       map[theme.BarPosition]previewSurface
	previewFailureOnce sync.Once
	// drawNow optionally pins the clock and transition sample time for
	// deterministic offscreen captures; nil keeps the live wall clock.
	drawNow func() time.Time
}

// previewSurface is the part of a drag preview the bar drives. It keeps the
// previews replaceable with a fake in tests.
type previewSurface interface {
	Show()
	Hide()
	Destroy()
}

// workspaceRowState is one frame's workspace cell row: its physical left edge,
// the cells in draw order and the scale they were drawn at.
type workspaceRowState struct {
	left       int32
	workspaces []workspaces.Workspace
	scale      int32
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
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	marginTop, marginRight, marginBottom, marginLeft := placement.SurfaceMargins()
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar",
		Anchor:        verticalAnchor(placement.Position) | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        placement.Height,
		MarginTop:     marginTop,
		MarginRight:   marginRight,
		MarginBottom:  marginBottom,
		MarginLeft:    marginLeft,
		ExclusiveZone: placement.Height,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
	})
	if err != nil {
		return nil, err
	}

	b := &Bar{
		client:          client,
		outputName:      info.DisplayName,
		output:          output,
		placement:       placement,
		scale:           scale,
		surface:         surface,
		faces:           faces,
		workspaceSource: clients.Workspaces,
		battery:         clients.Battery,
		audio:           clients.Audio,
		updates:         clients.Updates,
		system:          clients.System,
		wifi:            clients.Network,
		bluetooth:       clients.Bluetooth,
		bluetoothText:   clients.BluetoothText,
		aiUsage:         clients.AIUsage,
		githubUnread:    clients.GitHubUnread,
		timerLine:       clients.TimerLine,
		media:           clients.Media,
		tray:            traySourceFrom(clients.Tray),
	}
	style := clients.WorkspaceStyle
	if style != modules.WorkspacePills && style != modules.WorkspaceNumbers {
		style = modules.WorkspacePills
	}
	b.workspaceStyle.Store(uint32(style))
	b.barAtTop.Store(placement.Position == theme.BarTop)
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
	trayClient := traySourceFrom(backends.Tray)
	b.backendMu.Lock()
	changed := b.battery != backends.Battery ||
		b.updates != backends.Updates ||
		b.wifi != backends.Network ||
		b.bluetooth != backends.Bluetooth ||
		b.media != backends.Media ||
		b.tray != trayClient
	b.battery = backends.Battery
	b.updates = backends.Updates
	b.wifi = backends.Network
	b.bluetooth = backends.Bluetooth
	b.media = backends.Media
	b.tray = trayClient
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
// session-only and lives on the bar, not in config.toml.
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
// group, not empty background; a gap between sections still drags.
func (b *Bar) DragAllowed(x, y int32) bool {
	if containsBox(b.moduleBox.Load(), x, y, b.scale) ||
		containsBox(b.leftBox.Load(), x, y, b.scale) ||
		containsBox(b.centerBox.Load(), x, y, b.scale) {
		return false
	}
	for id := ModuleID(0); id < NumModules; id++ {
		if containsBox(b.box(id).Load(), x, y, b.scale) {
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
// distance from the edge it lands on.
func (b *Bar) SetPlacement(placement theme.BarPlacement) {
	b.barAtTop.Store(placement.Position == theme.BarTop)
	b.placement = placement
	if b.surface == nil {
		return
	}
	marginTop, marginRight, marginBottom, marginLeft := placement.SurfaceMargins()
	_ = b.surface.SetMargin(marginTop, marginRight, marginBottom, marginLeft)
	b.surface.SetKeyboardInteractivity(wl.KeyboardNone)
	b.surface.Reanchor(verticalAnchor(placement.Position) | wl.AnchorLeft | wl.AnchorRight)
}

// ShowDragPreview draws one 28 px strip at edge on this output. The strip has
// an empty input region so it never takes the implicit pointer grab. Nothing is
// drawn while edge is the bar's current edge: the bar itself is already there,
// and the preview only exists to show where it would land. Previews share the
// bar's layer, so the compositor places them in the same exclusive-zone stack
// as the bar and a ghost lands exactly where the re-anchored bar will.
func (b *Bar) ShowDragPreview(edge theme.BarPosition) {
	if edge == b.placement.Position {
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
	// (0, not -1), so a ghost at the top lands below the existing bar just like
	// the re-anchored bar will instead of covering it at the raw screen edge. It
	// carries the bar's margin too, so the ghost sits exactly where the bar
	// would land.
	edgePlacement := theme.BarPlacement{Position: edge, Height: b.placement.Height, Margin: b.placement.Margin}
	marginTop, marginRight, marginBottom, marginLeft := edgePlacement.SurfaceMargins()
	preview, err := wl.NewLayerSurface(b.client, wl.SurfaceOptions{
		Output:        b.output,
		Namespace:     "obar-drag-preview",
		Anchor:        verticalAnchor(edge) | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        b.placement.Height,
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
		lineY := int32(0)
		if edge == theme.BarTop {
			lineY = height - scale
		}
		canvas.FillRect(0, lineY, width, scale, theme.WorkspaceActiveBackground)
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

// edgeAt maps a surface-local pointer Y to the nearest screen edge. The bar
// keeps its anchor during a drag, so the surface origin is fixed; it sits
// Margin pixels in from its edge.
func (b *Bar) edgeAt(surfaceY int32) theme.BarPosition {
	height := b.output.Snapshot().LogicalHeight
	if height <= 0 {
		return b.placement.Position
	}
	return edgeFor(surfaceY, b.placement, height)
}

func edgeFor(surfaceY int32, placement theme.BarPlacement, outputHeight int32) theme.BarPosition {
	origin := placement.Margin
	if placement.Position == theme.BarBottom {
		origin = outputHeight - placement.Height - placement.Margin
	}
	if origin+surfaceY < outputHeight/2 {
		return theme.BarTop
	}
	return theme.BarBottom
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
	return b.placement
}

// Faces are the fonts used by this bar.
func (b *Bar) Faces() *render.FaceSet { return b.faces }

// VolumeContains reports whether a logical surface coordinate is inside the
// volume module box.
func (b *Bar) VolumeContains(x, y int32) bool {
	return containsBox(b.box(ModuleVolume).Load(), x, y, b.scale)
}

func (b *Bar) BatteryContains(x, y int32) bool {
	return containsBox(b.box(ModuleBattery).Load(), x, y, b.scale)
}

func (b *Bar) RecordingContains(x, y int32) bool {
	return containsBox(b.box(ModuleRecording).Load(), x, y, b.scale)
}

// CPUContains reports whether a logical surface coordinate is inside the CPU
// module box.
func (b *Bar) CPUContains(x, y int32) bool {
	return containsBox(b.box(ModuleCPU).Load(), x, y, b.scale)
}

// MemoryContains reports whether a logical surface coordinate is inside the
// memory module box.
func (b *Bar) MemoryContains(x, y int32) bool {
	return containsBox(b.box(ModuleMemory).Load(), x, y, b.scale)
}

// DiskContains reports whether a logical surface coordinate is inside the disk
// module box.
func (b *Bar) DiskContains(x, y int32) bool {
	return containsBox(b.box(ModuleDisk).Load(), x, y, b.scale)
}

// UpdatesContains reports whether a logical surface coordinate is inside the
// last-update module box.
func (b *Bar) UpdatesContains(x, y int32) bool {
	return containsBox(b.box(ModuleUpdates).Load(), x, y, b.scale)
}

// AIContains reports whether a logical surface coordinate is inside the AI
// usage module box.
func (b *Bar) AIContains(x, y int32) bool {
	return containsBox(b.box(ModuleAI).Load(), x, y, b.scale)
}

// GitHubContains reports whether a logical surface coordinate is inside the
// GitHub module box. The box is empty while the module is hidden.
func (b *Bar) GitHubContains(x, y int32) bool {
	return containsBox(b.box(ModuleGitHub).Load(), x, y, b.scale)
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
	b.layout.Store(newBarLayout(copied))
}

func copyModules(ids []ModuleID) []ModuleID {
	if len(ids) == 0 {
		return nil
	}
	copied := make([]ModuleID, 0, len(ids))
	var seen [NumModules]bool
	for _, id := range ids {
		if id >= NumModules || seen[id] {
			continue
		}
		seen[id] = true
		copied = append(copied, id)
	}
	return copied
}

func (b *Bar) currentLayout() *barLayout {
	if layout := b.layout.Load(); layout != nil {
		return layout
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

// SetModuleModes replaces this bar's display modes from canonical label and
// text module lists. Labels select icon+value and text selects text-only; text
// takes precedence when both name the same module. Unknown ids are ignored.
func (b *Bar) SetModuleModes(textIDs, labelIDs []string) {
	modes := resolveModuleModes(textIDs, labelIDs)
	b.moduleModes.Store(&modes)
}

func resolveModuleModes(textIDs, labelIDs []string) [NumModules]modules.Mode {
	var modes [NumModules]modules.Mode
	for _, id := range labelIDs {
		if !settings.ValidLabelModule(id) {
			continue
		}
		if module, ok := moduleID(id); ok {
			modes[module] = modules.ModeIconText
		}
	}
	for _, id := range textIDs {
		if !settings.ValidTextModule(id) {
			continue
		}
		if module, ok := moduleID(id); ok {
			modes[module] = modules.ModeText
		}
	}
	return modes
}

// textMode reports the drawn label mode for a module id; nil or a missing id
// keeps the icon default.
func (b *Bar) textMode(id string) modules.Mode {
	module, ok := moduleID(id)
	if !ok {
		return modules.ModeIcon
	}
	modes := b.moduleModes.Load()
	if modes == nil {
		return modules.ModeIcon
	}
	return modes[module]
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
	if style != modules.WorkspaceNumbers {
		style = modules.WorkspacePills
	}
	if b.workspaceStyle.Swap(uint32(style)) == uint32(style) {
		return
	}
	b.invalidate()
}

// frameStep asks for one more compositor frame while the workspace or tray
// morph is unsettled. It runs after each committed frame callback, outside the
// Wayland lock, so it only reads the atomic running flags. A settled or hidden
// bar arms nothing and holds no timer.
func (b *Bar) frameStep() {
	if b.hidden.Load() || (!b.workspaceAnimating.Load() && !b.trayAnimating.Load()) {
		return
	}
	b.invalidate()
}

// WiFiContains reports whether a logical surface coordinate is inside the
// Wi-Fi module box.
func (b *Bar) WiFiContains(x, y int32) bool {
	return containsBox(b.box(ModuleWiFi).Load(), x, y, b.scale)
}

// BluetoothContains reports whether a logical surface coordinate is inside the
// Bluetooth module box. The box is empty while no adapter is present.
func (b *Bar) BluetoothContains(x, y int32) bool {
	return containsBox(b.box(ModuleBluetooth).Load(), x, y, b.scale)
}

// ClockContains reports whether a logical surface coordinate is inside the
// clock's hit box. Left-click opens the calendar, middle-click opens the timer
// card, and right-click opens the Notification Center.
func (b *Bar) ClockContains(x, y int32) bool {
	return containsBox(b.box(ModuleClock).Load(), x, y, b.scale)
}

// PhysicalWidth reports the last actual bar canvas width in physical pixels.
func (b *Bar) PhysicalWidth() int32 { return b.physicalWidth.Load() }

// MediaContains reports whether a logical surface coordinate is inside the
// centred media label's hit box.
func (b *Bar) MediaContains(x, y int32) bool {
	return containsBox(b.box(ModuleMedia).Load(), x, y, b.scale)
}

// WorkspaceAt returns the workspace whose cell covers a logical surface
// coordinate. Only the drawn row counts: its one-pixel lead, the space after
// the last cell and the rest of the bar are not a workspace.
func (b *Bar) WorkspaceAt(x, y int32) (workspaces.Workspace, bool) {
	row := b.workspaceRow.Load()
	if row == nil || row.scale <= 0 || y < 0 || y >= theme.BarHeight {
		return workspaces.Workspace{}, false
	}
	index := modules.WorkspaceCellAt(row.left, len(row.workspaces), x*row.scale, row.scale)
	if index < 0 {
		return workspaces.Workspace{}, false
	}
	return row.workspaces[index], true
}

// Workspaces returns a copy of the workspaces currently displayed on this bar.
func (b *Bar) Workspaces() []workspaces.Workspace {
	row := b.workspaceRow.Load()
	if row == nil || len(row.workspaces) == 0 {
		return nil
	}
	return append([]workspaces.Workspace(nil), row.workspaces...)
}

// storeWorkspaceRow records the row a section just drew. The bar keeps its own
// copy because the snapshot slice is rebuilt on the next frame.
func (b *Bar) storeWorkspaceRow(left int32, list []workspaces.Workspace, scale int32) {
	if len(list) == 0 || scale <= 0 {
		b.workspaceRow.Store(nil)
		return
	}
	b.workspaceRow.Store(&workspaceRowState{
		left:       left,
		workspaces: append([]workspaces.Workspace(nil), list...),
		scale:      scale,
	})
}

// TrayIconHitAt returns the drawn tray icon under a logical surface coordinate,
// including its physical pixel box, so a click can anchor a card on the icon.
func (b *Bar) TrayIconHitAt(x, y int32) (tray.Hit, bool) {
	hits := b.trayHits.Load()
	if hits == nil {
		return tray.Hit{}, false
	}
	physicalX, physicalY := x*b.scale, y*b.scale
	if physicalY < 0 || physicalY >= theme.BarHeight*b.scale {
		return tray.Hit{}, false
	}
	for _, hit := range *hits {
		if physicalX >= hit.Left && physicalX < hit.Right {
			return hit, true
		}
	}
	return tray.Hit{}, false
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
	if containsBox(b.trayGroupBox.Load(), x, y, b.scale) {
		return true
	}
	// Before the first draw there is no group box yet; fall back to the
	// per-icon boxes so a press still reaches its item.
	_, ok := b.TrayItemAt(x, y)
	return ok
}

func containsBox(packed int64, x, y, scale int32) bool {
	left, right := unpackBox(packed)
	if right <= left {
		return false
	}
	x, y = x*scale, y*scale
	return x >= left && x < right &&
		y >= 0 && y < theme.BarHeight*scale
}

// drawTray paints the normal icon row or the drawer chevron plus its
// clip-revealed icons, right-aligned to rightLimit, and stores the group box
// and per-icon hits. Drawer mode uses the frame's sampled physical width; icon
// hits are published only when that width has settled fully open.
func (b *Bar) drawTray(canvas *render.Canvas, scale, rightLimit int32, entries []tray.Entry, present, drawer bool, width int32) (int32, bool) {
	if !present {
		b.trayHits.Store(&[]tray.Hit{})
		b.trayGroupBox.Store(0)
		return rightLimit, false
	}
	var left int32
	var hits []tray.Hit
	if drawer {
		left, hits = modules.DrawTrayDrawer(canvas, b.faces, entries, scale, rightLimit, width)
	} else {
		left, hits = modules.DrawTray(canvas, entries, scale, rightLimit)
	}
	if hits == nil {
		b.trayHits.Store(nil)
	} else {
		b.trayHits.Store(&hits)
	}
	b.trayGroupBox.Store(packBox(left, rightLimit))
	return left, true
}

// moduleSnapshot is every module's state for one frame, sampled before both
// section drawing and measurement so the two passes see the same data.
type moduleSnapshot struct {
	workspaces []workspaces.Workspace

	batteryPercentage int
	batteryState      uint32
	batteryOK         bool

	trayEntries   []tray.Entry
	trayPresent   bool
	trayDrawer    bool
	trayWidth     int32
	trayAnimating bool

	volumePercentage int
	volumeMuted      bool
	volumeOK         bool

	system         system.Snapshot
	networkState   network.State
	bluetoothState bluetooth.Snapshot
	bluetoothLabel BluetoothLabel
	aiPercent      int
	aiLongPercent  int
	aiOK           bool
	githubCount    int
	githubOK       bool
	githubVisible  bool
	updateStatus   lastupdate.Status

	// modes is the frame's immutable sample of the icon/icon+text/text state,
	// shared by measurement and drawing.
	modes [NumModules]modules.Mode

	timerLine TimerLine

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
	if modes := b.moduleModes.Load(); modes != nil {
		state.modes = *modes
	}

	b.backendMu.RLock()
	batteryClient := b.battery
	updateClient := b.updates
	wifiClient := b.wifi
	bluetoothClient := b.bluetooth
	mediaClient := b.media
	trayClient := b.tray
	b.backendMu.RUnlock()

	if enabled[ModuleWorkspaces] && b.workspaceSource != nil {
		if b.outputName == "" {
			state.workspaces = b.workspaceSource.WorkspacesAll()
		} else {
			state.workspaces = b.workspaceSource.WorkspacesFor(b.outputName)
		}
	}
	if enabled[ModuleBattery] && batteryClient != nil {
		if percentage, status, ok := batteryClient.Snapshot(); ok {
			state.batteryPercentage, state.batteryState, state.batteryOK = percentage, status, true
		}
	}
	state.trayPresent = enabled[ModuleTray] && trayClient != nil && trayClient.VisibleCount() > 0
	state.trayDrawer = b.trayDrawer.Load()
	switch {
	case !state.trayPresent:
		b.trayTransition.Reset()
	case !state.trayDrawer:
		b.trayTransition.Reset()
		state.trayEntries = trayClient.Entries(scale)
	default:
		now := time.Now()
		drawer := trayTransitionState{
			hovered:   b.trayHovered.Load(),
			holdOpen:  b.trayHoldOpen.Load(),
			collapsed: modules.TrayWidth(b.faces, nil, scale, true, false),
		}
		// Keep drawing icons during collapse, but skip icon lookups at rest.
		if drawer.hovered || drawer.holdOpen || b.trayTransition.sampleAt(now) > drawer.collapsed {
			state.trayEntries = trayClient.Entries(scale)
		}
		drawer.expanded = modules.TrayWidth(b.faces, state.trayEntries, scale, true, true)
		state.trayWidth, state.trayAnimating = b.trayTransition.Advance(now, drawer)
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
	if enabled[ModuleClock] && b.timerLine != nil {
		state.timerLine = b.timerLine()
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

// EnabledModules turns a layout into a fixed lookup. It is a value, not a map,
// so a paint allocates nothing and every check is a bounds check.
func EnabledModules(layout Layout) [NumModules]bool {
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
		return modules.DrawUpdate(canvas, faces, scale, nextLeft, state.updateStatus, state.modes[id])
	case ModuleCPU:
		return modules.DrawCPU(canvas, faces, scale, nextLeft, state.system.CPUPercent, state.system.CPUOK, state.modes[id])
	case ModuleMemory:
		return modules.DrawMemory(canvas, faces, scale, nextLeft, state.system.MemoryGiB, state.system.MemoryOK, state.modes[id])
	case ModuleDisk:
		return modules.DrawDisk(canvas, faces, scale, nextLeft, state.system.DiskPercent, state.system.DiskOK, state.modes[id])
	case ModuleAI:
		return modules.DrawAIUsage(canvas, faces, scale, nextLeft, state.aiPercent, state.aiLongPercent, state.aiOK, state.modes[id])
	case ModuleGitHub:
		return modules.DrawGitHub(canvas, faces, scale, nextLeft, state.githubCount, state.githubOK, state.githubVisible, state.modes[id])
	case ModuleBluetooth:
		return modules.DrawBluetooth(canvas, faces, scale, nextLeft,
			state.bluetoothState.Present, state.bluetoothState.Powered, state.bluetoothState.ConnectedDevice(),
			state.bluetoothLabel, state.modes[id])
	case ModuleWiFi:
		return modules.DrawWiFi(canvas, faces, scale, nextLeft, state.networkState.Name, state.networkState.Signal,
			state.networkState.HasSignal, state.networkState.Disconnected(), state.networkState.Kind != network.KindEthernet,
			state.networkState.Connectivity, state.modes[id])
	case ModuleVolume:
		return modules.DrawVolume(canvas, faces, scale, nextLeft, state.volumePercentage, state.volumeMuted, state.volumeOK, state.modes[id])
	case ModuleBattery:
		return modules.DrawBattery(canvas, faces, scale, nextLeft, state.batteryPercentage, state.batteryState, state.batteryOK, state.modes[id])
	}
	return 0, 0
}

// measure returns the ink width a module would draw, or zero when the module
// is currently hidden.
func (d *moduleDraw) measure(id ModuleID) int32 {
	if id == ModuleTray {
		if d.state.trayDrawer {
			return d.state.trayWidth
		}
		return modules.TrayWidth(d.bar.faces, d.state.trayEntries, d.scale, false, false)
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

// drawClock renders the plain HH:MM clock. The timer lives on the
// desktop-facing progress line instead of shifting the clock or its hit box.
func (d *moduleDraw) drawClock(canvas *render.Canvas, rightLimit int32) (int32, int32) {
	return modules.DrawClockAt(canvas, d.bar.faces, d.scale, rightLimit, d.bar.now())
}

// now returns the draw-time clock sample, or the live wall clock in production.
func (b *Bar) now() time.Time {
	if b.drawNow != nil {
		return b.drawNow()
	}
	return time.Now()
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
			if drawn {
				right = nextLeft - theme.ModuleTextGap*d.scale
			} else {
				right = nextLeft - theme.ModuleEdgeInset*d.scale
			}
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
			left, right = b.drawTrayAt(d, nextLeft, false, !drawn)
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
			rightLimit := nextLeft
			if !drawn {
				rightLimit += (theme.ModuleTextGap - theme.ModuleEdgeInset) * d.scale
			}
			left, right = d.drawAtNextLeft(d.canvas, id, rightLimit)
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
// to the module on its right, or the shared outer edge inset when it is the
// rightmost module. It returns the group's box, or an empty box when no item is
// visible.
func (b *Bar) drawTrayAt(d *moduleDraw, nextLeft int32, leftAligned, rightmost bool) (int32, int32) {
	if !d.state.trayPresent {
		return 0, 0
	}
	var rightLimit int32
	if leftAligned {
		rightLimit = nextLeft
	} else if rightmost {
		rightLimit = nextLeft - (theme.ModuleEdgeInset-theme.TrayPadding)*d.scale
	} else {
		rightLimit = nextLeft - (theme.ModuleTextGap-theme.TrayPadding)*d.scale
	}
	groupLeft, drawn := b.drawTray(d.canvas, d.scale, rightLimit, d.state.trayEntries, d.state.trayPresent, d.state.trayDrawer, d.state.trayWidth)
	if !drawn {
		return 0, 0
	}
	padding := theme.TrayPadding * d.scale
	return groupLeft + padding, rightLimit - padding
}

// drawLeftSection lays the section out left to right. Workspaces stay flush
// at the left edge; every other module starts at the shared edge inset when it
// is first, and otherwise at the standard ink gap after the previous module.
func (b *Bar) drawLeftSection(d *moduleDraw, section []ModuleID, rightBound int32) int32 {
	gap := theme.ModuleTextGap * d.scale
	cursor := int32(0)
	rightmost := int32(0)
	drawn := false

	for _, id := range section {
		var left, right, boxRight int32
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
			if !drawn {
				b.box(ModuleWorkspaces).Store(packBox(0, right))
				boxRight = right
			} else {
				d.storeBox(id, left, right)
				boxRight = right + 8*d.scale
			}
		case ModuleMedia:
			start := cursor
			if !drawn {
				start = theme.ModuleEdgeInset * d.scale
			}
			label, width := d.mediaLabel(0, rightBound, 0)
			if width <= 0 {
				continue
			}
			left = start
			right = start + width
			modules.DrawMediaText(d.canvas, b.faces, d.scale, left, label, d.state.mediaPaused)
			boxRight = right + 8*d.scale
			if !drawn {
				b.box(ModuleMedia).Store(packBox(0, boxRight))
			} else {
				d.storeBox(ModuleMedia, left, right)
			}
		case ModuleTray:
			start := cursor
			if !drawn {
				start = theme.ModuleEdgeInset * d.scale
			}
			width := d.measure(ModuleTray)
			if width <= 0 {
				continue
			}
			padding := theme.TrayPadding * d.scale
			groupLeft := start - padding
			left, right = b.drawTrayAt(d, groupLeft+width, true, false)
			if right <= left {
				continue
			}
			boxRight = right + padding
		case ModuleClock:
			start := cursor
			if !drawn {
				start = theme.ModuleEdgeInset * d.scale
			}
			width := d.measure(ModuleClock)
			if width <= 0 {
				continue
			}
			left, _ = d.drawClock(d.canvas, start+width+theme.ClockRightInset*d.scale)
			right = left + width
			boxRight = right + 8*d.scale
			if !drawn {
				b.box(ModuleClock).Store(packBox(0, boxRight))
			} else {
				d.storeBox(id, left, right)
			}
		default:
			start := cursor
			if !drawn {
				start = theme.ModuleEdgeInset * d.scale
			}
			width := d.measure(id)
			if width <= 0 {
				continue
			}
			left, right = d.drawAtNextLeft(d.canvas, id, start+width+gap)
			boxRight = right + 8*d.scale
			if !drawn {
				b.box(id).Store(packBox(0, boxRight))
			} else {
				d.storeBox(id, left, right)
			}
		}
		if right <= 0 {
			continue
		}
		if boxRight > rightmost {
			rightmost = boxRight
		}
		cursor = right + gap
		drawn = true
	}
	if !drawn {
		return 0
	}
	b.leftBox.Store(packBox(0, rightmost))
	return cursor - gap
}

// drawCenterSection centres one measured group between the left and right
// sections. A lone media label keeps its exact previous width and position.
func (b *Bar) drawCenterSection(d *moduleDraw, section []ModuleID, leftBound, rightBound int32) {
	gap := theme.ModuleTextGap * d.scale
	trayPadding := theme.TrayPadding * d.scale
	// Reserve space for visible siblings before fitting the media title.
	var widths [NumModules]int32
	var trayFullWidth int32
	var total, count int32
	hasMedia := false
	for _, id := range section {
		if id == ModuleMedia {
			hasMedia = true
			continue
		}
		if id == ModuleTray {
			full := d.measure(ModuleTray)
			ink := full - 2*trayPadding
			if ink > 0 {
				trayFullWidth = full
				widths[ModuleTray] = ink
				total += ink
				count++
			}
			continue
		}
		if width := d.measure(id); width > 0 {
			widths[id] = width
			total += width
			count++
		}
	}
	var label string
	if hasMedia {
		label, widths[ModuleMedia] = d.mediaLabel(leftBound, rightBound, total+count*gap)
		if widths[ModuleMedia] > 0 {
			total += widths[ModuleMedia]
			count++
		}
	}
	if count == 0 {
		return
	}
	total += (count - 1) * gap
	minLeft := int32(0)
	if leftBound > 0 {
		minLeft = leftBound + gap
	}
	maxRight := d.canvas.W
	if rightBound < d.canvas.W {
		maxRight = rightBound - gap
	}
	if minLeft+total > maxRight {
		return
	}
	x := (d.canvas.W - total) / 2
	if x < minLeft {
		x = minLeft
	}
	if x+total > maxRight {
		x = maxRight - total
	}

	firstLeft := int32(0)
	lastRight := int32(0)
	drawn := false
	for _, id := range section {
		width := widths[id]
		if width <= 0 {
			continue
		}
		var boxLeft, boxRight int32
		switch id {
		case ModuleWorkspaces:
			right := modules.DrawWorkspacesStyledAt(d.canvas, b.faces, d.state.workspaces, d.scale, x,
				d.workspaceStyle, d.workspaceCells)
			b.storeWorkspaceRow(x, d.state.workspaces, d.scale)
			d.storeBox(id, x, right)
			boxLeft, boxRight = x-6*d.scale, right+8*d.scale
		case ModuleMedia:
			modules.DrawMediaText(d.canvas, b.faces, d.scale, x, label, d.state.mediaPaused)
			boxLeft, boxRight = x-6*d.scale, x+width+8*d.scale
			b.box(ModuleMedia).Store(packBox(boxLeft, boxRight))
		case ModuleTray:
			groupLeft := x - trayPadding
			_, _ = b.drawTrayAt(d, groupLeft+trayFullWidth, true, false)
			boxLeft, boxRight = groupLeft, groupLeft+trayFullWidth
		case ModuleClock:
			left, right := d.drawClock(d.canvas, x+width+theme.ClockRightInset*d.scale)
			d.storeBox(id, left, right)
			boxLeft, boxRight = left-6*d.scale, right+8*d.scale
		default:
			left, right := d.drawAtNextLeft(d.canvas, id, x+width+gap)
			d.storeBox(id, left, right)
			boxLeft, boxRight = left-6*d.scale, right+8*d.scale
		}
		if !drawn {
			firstLeft = max(int32(0), boxLeft)
			drawn = true
		}
		lastRight = min(d.canvas.W, boxRight)
		x += width + gap
	}
	if drawn && lastRight > firstLeft {
		b.centerBox.Store(packBox(firstLeft, lastRight))
	}
}

func (b *Bar) draw(pixels []byte, width, height, stride int32, scale int32) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	b.physicalWidth.Store(width)
	canvas.Fill(theme.WithSurfaceOpacity(theme.BarBackground))

	for id := ModuleID(0); id < NumModules; id++ {
		b.box(id).Store(0)
	}
	b.moduleBox.Store(0)
	b.leftBox.Store(0)
	b.centerBox.Store(0)
	b.trayGroupBox.Store(0)
	b.trayHits.Store(nil)
	b.workspaceRow.Store(nil)

	// One layout load and one fixed-size lookup feed both the snapshot gate and
	// the section assembly, so the frame cannot see two different layouts.
	layout := b.currentLayout()
	enabled := layout.enabled

	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         scale,
		state:         b.snapshot(scale, enabled),
		measureCanvas: render.Canvas{H: height},
	}
	d.workspaceStyle = b.WorkspaceStyle()
	settled := true
	if enabled[ModuleWorkspaces] {
		d.workspaceCells, settled = b.workspaceTransition.Advance(d.state.workspaces, d.workspaceStyle, b.now())
	} else {
		b.workspaceTransition.Reset()
	}
	rightLeft := b.drawRightSection(d, layout.Right)
	leftRight := b.drawLeftSection(d, layout.Left, rightLeft)
	b.drawCenterSection(d, layout.Center, leftRight, rightLeft)
	if enabled[ModuleClock] {
		b.drawTimerLine(canvas, d.state.timerLine, scale, d.workspaceStyle)
	}
	// Gate animation on actual workspace visibility so a removed or squeezed-out
	// workspace row never schedules 140 ms of invisible repaints.
	if b.workspaceRow.Load() == nil {
		b.workspaceTransition.Reset()
		b.workspaceAnimating.Store(false)
	} else {
		b.workspaceAnimating.Store(!settled)
	}
	b.trayAnimating.Store(d.state.trayAnimating)
}
