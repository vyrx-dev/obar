// Package bar wires one output's layer surface to the workspace module.
package bar

import (
	"log"
	"sync"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Clients groups the event sources a bar draws from so New's signature stays
// readable as modules are added.
type Clients struct {
	Niri      *niri.Client
	Battery   *battery.Client
	Audio     *audio.Client
	Nix       *nixupdate.Client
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
	Media   *mpris.Client
	Tray    *tray.Client
}

// traySource is the part of the tray client the bar draws. Keeping it small
// lets the bar tests provide entries without a session bus.
type traySource interface {
	VisibleCount() int
	Entries(scale int32) []tray.Entry
}

// Bar is one output's bar surface plus the state needed to draw it.
type Bar struct {
	client        *wl.Client
	outputName    string
	output        *wl.Output
	placement     theme.BarPlacement
	scale         int32
	surface       *wl.LayerSurface
	faces         *render.FaceSet
	niri          *niri.Client
	battery       *battery.Client
	audio         *audio.Client
	nix           *nixupdate.Client
	system        *system.Client
	wifi          *network.Client
	bluetooth     *bluetooth.Client
	bluetoothText func(bluetooth.Snapshot) string
	aiUsage       func() (percent int, longPercent int, ok bool)
	media         *mpris.Client
	tray          traySource

	// batteryBox and volumeBox pack each hit box's physical left and right
	// edges. Draw runs on the dispatch goroutine while clicks are handled
	// there too, but the main loop can repaint after an output change, so
	// keep them race-free.
	batteryBox   atomic.Int64
	volumeBox    atomic.Int64
	wifiBox      atomic.Int64
	bluetoothBox atomic.Int64
	cpuBox       atomic.Int64
	memoryBox    atomic.Int64
	diskBox      atomic.Int64
	aiBox        atomic.Int64
	nixBox       atomic.Int64
	recordingBox atomic.Int64
	mediaBox     atomic.Int64
	clockBox     atomic.Int64
	workspaceBox atomic.Int64
	moduleBox    atomic.Int64
	trayHits     atomic.Pointer[[]tray.Hit]
	// trayGroupBox spans the whole tray group in both modes, so a middle press
	// in the gaps between icons still toggles the mode. TrayItemAt stays per
	// icon.
	trayGroupBox atomic.Int64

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

	// textModules is the Phase 14 icon/text state. Every bar is given the same
	// immutable set, so all outputs draw the same labels.
	textModules atomic.Pointer[map[string]bool]

	// Drag previews are created on the first drag and reused. They are 28 px
	// layer-top strips with an empty input region, so the bar keeps the pointer
	// grab and the compositor places them with the bar's own exclusive zones.
	dragPreviews       map[theme.BarPosition]*wl.LayerSurface
	previewFailureOnce sync.Once
}

func packBox(left, right int32) int64 {
	return int64(uint64(uint32(left))<<32 | uint64(uint32(right)))
}

func unpackBox(packed int64) (left, right int32) {
	return int32(uint32(packed >> 32)), int32(uint32(packed))
}

func verticalAnchor(position theme.BarPosition) uint32 {
	if position == theme.BarTop {
		return wl.AnchorTop
	}
	return wl.AnchorBottom
}

// New creates and realizes the bar for one output. An empty connector name
// means the compositor did not advertise wl_output v4; the bar then shows every
// workspace rather than silently showing none.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, faces *render.FaceSet, clients Clients, onFirstFrame func()) (*Bar, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar",
		Anchor:        verticalAnchor(placement.Position) | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        placement.Height,
		ExclusiveZone: placement.Height,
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
		placement:     placement,
		scale:         scale,
		surface:       surface,
		faces:         faces,
		niri:          clients.Niri,
		battery:       clients.Battery,
		audio:         clients.Audio,
		nix:           clients.Nix,
		system:        clients.System,
		wifi:          clients.Network,
		bluetooth:     clients.Bluetooth,
		bluetoothText: clients.BluetoothText,
		aiUsage:       clients.AIUsage,
		media:         clients.Media,
		tray:          clients.Tray,
	}
	surface.Draw = b.draw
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

// Destroy tears the bar down.
func (b *Bar) Destroy() {
	for _, preview := range b.dragPreviews {
		preview.Destroy()
	}
	b.dragPreviews = nil
	b.surface.Destroy()
}

// DragAllowed reports whether a press is on empty bar background. Workspace
// labels, the whole right-side module chain and the module hit boxes do not
// start a drag.
func (b *Bar) DragAllowed(x, y int32) bool {
	if containsBox(b.workspaceBox.Load(), x, y, b.scale) ||
		containsBox(b.moduleBox.Load(), x, y, b.scale) ||
		containsBox(b.mediaBox.Load(), x, y, b.scale) {
		return false
	}
	return !b.BatteryContains(x, y) && !b.VolumeContains(x, y) &&
		!b.RecordingContains(x, y) && !b.AIContains(x, y) &&
		!b.TrayContains(x, y) && !b.ClockContains(x, y)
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
// resumes painting immediately.
func (b *Bar) SetPlacement(placement theme.BarPlacement) {
	b.placement = placement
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

func (b *Bar) ensureDragPreview(edge theme.BarPosition) *wl.LayerSurface {
	if b.dragPreviews == nil {
		b.dragPreviews = make(map[theme.BarPosition]*wl.LayerSurface)
	}
	if preview := b.dragPreviews[edge]; preview != nil {
		return preview
	}
	// The preview reserves no space but does move with other exclusive zones
	// (0, not -1), so a ghost at the top lands below Noctalia just like the
	// re-anchored bar will instead of covering it at the raw screen edge.
	preview, err := wl.NewLayerSurface(b.client, wl.SurfaceOptions{
		Output:        b.output,
		Namespace:     "obar-drag-preview",
		Anchor:        verticalAnchor(edge) | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        b.placement.Height,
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
// keeps its anchor during a drag, so the surface origin is fixed and the
// pointer's screen Y is origin plus local Y.
func (b *Bar) edgeAt(surfaceY int32) theme.BarPosition {
	info := b.output.Snapshot()
	height := info.Height / b.scale
	if height <= 0 {
		return b.placement.Position
	}
	return edgeFor(surfaceY, b.placement, height)
}

func edgeFor(surfaceY int32, placement theme.BarPlacement, outputHeight int32) theme.BarPosition {
	origin := int32(0)
	if placement.Position == theme.BarBottom {
		origin = outputHeight - placement.Height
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
	return containsBox(b.volumeBox.Load(), x, y, b.scale)
}

func (b *Bar) BatteryContains(x, y int32) bool {
	return containsBox(b.batteryBox.Load(), x, y, b.scale)
}

func (b *Bar) RecordingContains(x, y int32) bool {
	return containsBox(b.recordingBox.Load(), x, y, b.scale)
}

// CPUContains reports whether a logical surface coordinate is inside the CPU
// module box.
func (b *Bar) CPUContains(x, y int32) bool {
	return containsBox(b.cpuBox.Load(), x, y, b.scale)
}

// MemoryContains reports whether a logical surface coordinate is inside the
// memory module box.
func (b *Bar) MemoryContains(x, y int32) bool {
	return containsBox(b.memoryBox.Load(), x, y, b.scale)
}

// DiskContains reports whether a logical surface coordinate is inside the disk
// module box.
func (b *Bar) DiskContains(x, y int32) bool {
	return containsBox(b.diskBox.Load(), x, y, b.scale)
}

// NixContains reports whether a logical surface coordinate is inside the nix
// update module box.
func (b *Bar) NixContains(x, y int32) bool {
	return containsBox(b.nixBox.Load(), x, y, b.scale)
}

// AIContains reports whether a logical surface coordinate is inside the AI
// usage module box.
func (b *Bar) AIContains(x, y int32) bool {
	return containsBox(b.aiBox.Load(), x, y, b.scale)
}

// SetTrayDrawer selects the tray mode on this bar. Every output shares the
// mode; normal draws the icon row, drawer keeps the chevron at the right edge
// and shows its icons instantly while the pointer is inside the group. The
// stored hover is kept across modes, so entering drawer with the pointer
// already in the slot opens at once instead of waiting for a motion event.
func (b *Bar) SetTrayDrawer(drawer bool) {
	if b.trayDrawer.Swap(drawer) == drawer {
		return
	}
	b.invalidate()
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

// WiFiContains reports whether a logical surface coordinate is inside the
// Wi-Fi module box.
func (b *Bar) WiFiContains(x, y int32) bool {
	return containsBox(b.wifiBox.Load(), x, y, b.scale)
}

// BluetoothContains reports whether a logical surface coordinate is inside the
// Bluetooth module box. The box is empty while no adapter is present.
func (b *Bar) BluetoothContains(x, y int32) bool {
	return containsBox(b.bluetoothBox.Load(), x, y, b.scale)
}

// ClockContains reports whether a logical surface coordinate is inside the
// clock's hit box. The clock opens the calendar; middle and right clicks there
// do nothing.
func (b *Bar) ClockContains(x, y int32) bool {
	return containsBox(b.clockBox.Load(), x, y, b.scale)
}

// MediaContains reports whether a logical surface coordinate is inside the
// centred media label's hit box.
func (b *Bar) MediaContains(x, y int32) bool {
	return containsBox(b.mediaBox.Load(), x, y, b.scale)
}

// TrayItemAt returns the tray icon under a logical surface coordinate.
func (b *Bar) TrayItemAt(x, y int32) (tray.Target, bool) {
	hits := b.trayHits.Load()
	if hits == nil {
		return tray.Target{}, false
	}
	physicalX, physicalY := x*b.scale, y*b.scale
	if physicalY < 0 || physicalY >= theme.BarHeight*b.scale {
		return tray.Target{}, false
	}
	for _, hit := range *hits {
		if physicalX >= hit.Left && physicalX < hit.Right {
			return hit.Target, true
		}
	}
	return tray.Target{}, false
}

// TrayPopupAnchor is a tray icon's logical hit box. A card opened from that
// icon aligns to it and morphs out of it.
func (b *Bar) TrayPopupAnchor(target tray.Target) (left, width int32) {
	hits := b.trayHits.Load()
	if hits == nil {
		return 0, 0
	}
	for _, hit := range *hits {
		if hit.Target.Service == target.Service && hit.Target.Path == target.Path {
			return hit.Left / b.scale, (hit.Right - hit.Left) / b.scale
		}
	}
	return 0, 0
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

// BatteryPopupAnchor is the battery module's logical hit box; the menu uses it
// both to align the card and as the rect it morphs out of.
func (b *Bar) BatteryPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.batteryBox.Load())
}

// WiFiPopupAnchor is the Wi-Fi module's logical hit box.
func (b *Bar) WiFiPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.wifiBox.Load())
}

// BluetoothPopupAnchor is the Bluetooth module's logical hit box.
func (b *Bar) BluetoothPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.bluetoothBox.Load())
}

// AIPopupAnchor is the AI usage module's logical hit box.
func (b *Bar) AIPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.aiBox.Load())
}

// VolumePopupAnchor is the volume module's logical hit box; the slider card
// aligns to it and morphs out of it.
func (b *Bar) VolumePopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.volumeBox.Load())
}

// MediaPopupAnchor is the media label's logical hit box; the media card aligns
// to it and morphs out of it.
func (b *Bar) MediaPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.mediaBox.Load())
}

// ClockPopupAnchor is the clock's logical hit box; the calendar card aligns to
// it and morphs out of it.
func (b *Bar) ClockPopupAnchor() (left, width int32) {
	return b.popupAnchorBox(b.clockBox.Load())
}

func (b *Bar) popupAnchorBox(packed int64) (left, width int32) {
	boxLeft, boxRight := unpackBox(packed)
	if boxRight <= boxLeft {
		return 0, 0
	}
	return boxLeft / b.scale, (boxRight - boxLeft) / b.scale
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

func (b *Bar) draw(pixels []byte, width, height, stride int32, scale int32) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(theme.BarBackground)

	var workspaces []niri.Workspace
	if b.outputName == "" {
		workspaces = b.niri.WorkspacesAll()
	} else {
		workspaces = b.niri.WorkspacesFor(b.outputName)
	}
	workspaceRight := modules.DrawWorkspaces(canvas, b.faces, workspaces, scale)
	b.workspaceBox.Store(packBox(0, workspaceRight))

	batteryPercentage := 0
	batteryState := uint32(0)
	batteryOK := false
	if b.battery != nil {
		if percentage, state, ok := b.battery.Snapshot(); ok {
			batteryPercentage, batteryState, batteryOK = percentage, state, true
		}
	}
	drawer := b.trayDrawer.Load()
	trayPresent := b.tray != nil && b.tray.VisibleCount() > 0
	trayExpanded := b.trayExpanded()
	var trayEntries []tray.Entry
	if trayPresent && (!drawer || trayExpanded) {
		trayEntries = b.tray.Entries(scale)
	}
	// The clock is the rightmost module in both tray modes.
	clockLeft, clockRight := modules.DrawClock(canvas, b.faces, scale, width)
	if clockRight > clockLeft {
		b.clockBox.Store(packBox(clockLeft-6*scale, clockRight+8*scale))
	} else {
		b.clockBox.Store(0)
	}
	batteryLeft, batteryRight := modules.DrawBattery(canvas, b.faces, scale, clockLeft, batteryPercentage, batteryState, batteryOK, b.textMode("battery"))
	b.batteryBox.Store(packBox(batteryLeft-6*scale, batteryRight+8*scale))

	volumePercentage := 0
	volumeMuted := false
	volumeOK := false
	if b.audio != nil {
		volumePercentage, volumeMuted, volumeOK = b.audio.Snapshot()
	}
	volumeLeft, volumeRight := modules.DrawVolume(canvas, b.faces, scale, batteryLeft, volumePercentage, volumeMuted, volumeOK, b.textMode("volume"))
	b.volumeBox.Store(packBox(volumeLeft-6*scale, volumeRight+8*scale))

	snapshot := system.Snapshot{}
	if b.system != nil {
		snapshot = b.system.Snapshot()
	}
	networkState := network.State{Kind: network.KindDisconnected}
	if b.wifi != nil {
		networkState = b.wifi.Snapshot()
	}
	wifiLeft, wifiRight := modules.DrawWiFi(canvas, b.faces, scale, volumeLeft, networkState.Label(), networkState.Signal, networkState.HasSignal, networkState.Disconnected(), networkState.Kind != network.KindEthernet, networkState.Connectivity, b.textMode("wifi"))
	b.wifiBox.Store(packBox(wifiLeft-6*scale, wifiRight+8*scale))
	bluetoothState := bluetooth.Snapshot{}
	if b.bluetooth != nil {
		bluetoothState = b.bluetooth.Snapshot()
	}
	bluetoothText := ""
	if b.bluetoothText != nil {
		bluetoothText = b.bluetoothText(bluetoothState)
	}
	bluetoothLeft, bluetoothRight := modules.DrawBluetooth(canvas, b.faces, scale, wifiLeft,
		bluetoothState.Present, bluetoothState.Powered, bluetoothState.ConnectedDevice(),
		bluetoothText, b.textMode("bluetooth"))
	if bluetoothRight > bluetoothLeft {
		b.bluetoothBox.Store(packBox(bluetoothLeft-6*scale, bluetoothRight+8*scale))
	} else {
		b.bluetoothBox.Store(0)
	}
	aiPercent, aiLongPercent, aiOK := 0, -1, false
	if b.aiUsage != nil {
		aiPercent, aiLongPercent, aiOK = b.aiUsage()
	}
	aiLeft, aiRight := modules.DrawAIUsage(canvas, b.faces, scale, bluetoothLeft, aiPercent, aiLongPercent, aiOK, b.textMode("ai"))
	b.aiBox.Store(packBox(aiLeft-6*scale, aiRight+8*scale))
	diskLeft, diskRight := modules.DrawDisk(canvas, b.faces, scale, aiLeft, snapshot.DiskPercent, snapshot.DiskOK, b.textMode("disk"))
	b.diskBox.Store(packBox(diskLeft-6*scale, diskRight+8*scale))
	memoryLeft, memoryRight := modules.DrawMemory(canvas, b.faces, scale, diskLeft, snapshot.MemoryGiB, snapshot.MemoryOK, b.textMode("memory"))
	b.memoryBox.Store(packBox(memoryLeft-6*scale, memoryRight+8*scale))
	cpuLeft, cpuRight := modules.DrawCPU(canvas, b.faces, scale, memoryLeft, snapshot.CPUPercent, snapshot.CPUOK, b.textMode("cpu"))
	b.cpuBox.Store(packBox(cpuLeft-6*scale, cpuRight+8*scale))

	nixStatus := nixupdate.Status{Missing: true}
	if b.nix != nil {
		nixStatus = b.nix.Snapshot()
	}
	nixLeft, nixRight := modules.DrawNixUpdate(canvas, b.faces, scale, cpuLeft, nixStatus, b.textMode("nix"))
	b.nixBox.Store(packBox(nixLeft-6*scale, nixRight+8*scale))

	// The tray group is permanently immediately before nix, keeping the same
	// module gap as every other module measured ink-to-ink. The group's own
	// padding already supplies TrayPadding of that gap.
	trayRightLimit := nixLeft - (theme.ModuleTextGap-theme.TrayPadding)*scale
	trayLeft, trayDrawn := b.drawTray(canvas, scale, trayRightLimit, trayEntries, trayPresent, drawer, trayExpanded)

	recordingNext := nixLeft
	if trayDrawn {
		recordingNext = trayLeft + theme.TrayPadding*scale
	}
	recordingLeft, recordingRight := modules.DrawRecording(canvas, b.faces, scale, recordingNext, snapshot.Recording)
	if recordingRight > recordingLeft {
		b.recordingBox.Store(packBox(recordingLeft-6*scale, recordingRight+8*scale))
	} else {
		b.recordingBox.Store(0)
	}

	// The whole right chain is a no-drag area, including the gaps between
	// labels: a 14 px gap is not a reliable drag target.
	rightChainLeft := nixLeft
	if trayDrawn {
		rightChainLeft = trayLeft + theme.TrayPadding*scale
	}
	if recordingRight > recordingLeft {
		rightChainLeft = recordingLeft
	}
	b.moduleBox.Store(packBox(rightChainLeft-6*scale, width))

	mediaState := mpris.State{}
	if b.media != nil {
		mediaState = b.media.Snapshot()
	}
	var mediaLeft, mediaRight int32
	if mediaState.Visible {
		mediaLeft, mediaRight = modules.DrawMedia(canvas, b.faces, scale, workspaceRight, rightChainLeft, mediaState.Text, mediaState.Paused)
	}
	if mediaRight > mediaLeft {
		b.mediaBox.Store(packBox(mediaLeft-6*scale, mediaRight+8*scale))
	} else {
		b.mediaBox.Store(0)
	}
}
