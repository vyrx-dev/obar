//go:build websitecapture

package bar

import (
	"time"

	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

// WebsiteBarCapture is one deterministic native bar rendered offscreen with
// measured module anchors. Width and Height are logical pixels.
type WebsiteBarCapture struct {
	Surface        *websitecapture.Surface
	Width, Height  int32
	WorkspacesSpan [2]int32
	MediaSpan      [2]int32
	RightSpan      [2]int32
	Boxes          map[string][2]int32
}

// Shared fictional media metadata used by every capture.
const (
	WebsiteMediaTitle  = "Night Drive"
	WebsiteMediaArtist = "Violet Arc"
)

// WebsiteBarOptions adjusts the deterministic capture layout for narrow crops
// that cannot fit the centre media label.
type WebsiteBarOptions struct {
	// OmitCenter drops the centre media module so the remaining sections stay
	// at their production positions without an ellipsized title.
	OmitCenter bool
}

// RenderWebsiteBar renders the deterministic top bar at logical width using the
// production section drawing path. theme.SurfaceOpacity must already be set by
// the caller (the capture session uses SurfaceOpacityDimmed).
func RenderWebsiteBar(width, scale int32, faces *render.FaceSet, now time.Time) *WebsiteBarCapture {
	return RenderWebsiteBarWithOptions(width, scale, faces, now, WebsiteBarOptions{})
}

// RenderWebsiteBarWithOptions renders the deterministic top bar with explicit
// layout options.
func RenderWebsiteBarWithOptions(width, scale int32, faces *render.FaceSet, now time.Time, options WebsiteBarOptions) *WebsiteBarCapture {
	if scale < 1 {
		scale = 1
	}
	if width < 1 {
		width = 712
	}
	surface := websitecapture.NewSurface(width, theme.BarHeight, scale)
	b := &Bar{
		scale:   scale,
		faces:   faces,
		drawNow: func() time.Time { return now },
	}
	captureLayout := Layout{
		Left:  []ModuleID{ModuleWorkspaces},
		Right: []ModuleID{ModuleRecording, ModuleBluetooth, ModuleWiFi, ModuleVolume, ModuleBattery, ModuleClock},
	}
	if !options.OmitCenter {
		captureLayout.Center = []ModuleID{ModuleMedia}
	}
	b.SetLayout(captureLayout)
	canvas := &render.Canvas{Pix: surface.Pix, W: surface.Width, H: surface.Height, Stride: surface.Stride()}
	canvas.Fill(theme.WithSurfaceOpacity(theme.BarBackground))
	for id := ModuleID(0); id < NumModules; id++ {
		b.box(id).Store(0)
	}
	b.moduleBox.Store(0)
	b.trayGroupBox.Store(0)
	b.trayHits.Store(nil)
	b.workspaceRow.Store(nil)

	layout := b.currentLayout()
	state := WebsiteBarSnapshot()
	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         scale,
		state:         state,
		measureCanvas: render.Canvas{H: surface.Height},
	}
	d.workspaceStyle = b.WorkspaceStyle()
	d.workspaceCells, _ = b.workspaceTransition.Advance(state.workspaces, d.workspaceStyle, now)
	rightLeft := b.drawRightSection(d, layout.Right)
	leftRight := b.drawLeftSection(d, layout.Left, rightLeft)
	b.drawCenterSection(d, layout.Center, leftRight, rightLeft)

	capture := &WebsiteBarCapture{
		Surface: surface,
		Width:   width,
		Height:  theme.BarHeight,
		Boxes:   make(map[string][2]int32),
	}
	for id := ModuleID(0); id < NumModules; id++ {
		left, right := unpackBox(b.box(id).Load())
		if right > left {
			capture.Boxes[id.String()] = [2]int32{left / scale, right / scale}
		}
	}
	capture.WorkspacesSpan = capture.Boxes["workspaces"]
	capture.MediaSpan = capture.Boxes["media"]
	left, right := unpackBox(b.moduleBox.Load())
	capture.RightSpan = [2]int32{left / scale, right / scale}
	return capture
}

// WebsiteBarSnapshot is the deterministic bar state used by every capture.
func WebsiteBarSnapshot() moduleSnapshot {
	state := moduleSnapshot{
		batteryPercentage: 78,
		batteryState:      2,
		batteryOK:         true,
		volumePercentage:  60,
		volumeOK:          true,
		mediaVisible:      true,
		mediaText:         WebsiteMediaArtist + " • " + WebsiteMediaTitle,
		mediaTitle:        WebsiteMediaTitle,
	}
	state.workspaces = []workspaces.Workspace{
		{ID: 1, Idx: 1, IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2},
		{ID: 3, Idx: 3},
		{ID: 4, Idx: 4},
	}
	state.networkState = network.State{
		Kind:         network.KindWiFi,
		Name:         "Maple-5G",
		Signal:       82,
		HasSignal:    true,
		Connectivity: 4,
	}
	state.bluetoothState = bluetooth.Snapshot{
		Present: true,
		Powered: true,
		Devices: []bluetooth.Device{
			{Name: "Aerie Earbuds", Named: true, Paired: true, Connected: true},
		},
	}
	return state
}
