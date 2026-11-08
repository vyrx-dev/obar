// Package bar wires one output's layer surface to the workspace module.
package bar

import (
	"fmt"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Bar is one output's bar surface plus the state needed to draw it.
type Bar struct {
	outputName string
	output     *wl.Output
	scale      int32
	surface    *wl.LayerSurface
	faces      *render.FaceSet
	niri       *niri.Client
	battery    *battery.Client

	// batteryBox packs the hit box's physical left and right edges. Draw runs
	// on the dispatch goroutine while clicks are handled there too, but the
	// main loop can repaint after an output change, so keep it race-free.
	batteryBox atomic.Int64
}

func packBatteryBox(left, right int32) int64 {
	return int64(uint64(uint32(left))<<32 | uint64(uint32(right)))
}

func unpackBatteryBox(packed int64) (left, right int32) {
	return int32(uint32(packed >> 32)), int32(uint32(packed))
}

// New creates and realizes the bar for one output. An empty connector name
// means the compositor did not advertise wl_output v4; the bar then shows every
// workspace rather than silently showing none.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, faces *render.FaceSet, niriClient *niri.Client, batteryClient *battery.Client, onFirstFrame func()) (*Bar, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar",
		Anchor:        wl.AnchorBottom | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        theme.BarHeight,
		ExclusiveZone: theme.BarHeight,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
	})
	if err != nil {
		return nil, err
	}

	b := &Bar{
		outputName: info.DisplayName,
		output:     output,
		scale:      scale,
		surface:    surface,
		faces:      faces,
		niri:       niriClient,
		battery:    batteryClient,
	}
	surface.Draw = b.draw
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
func (b *Bar) Destroy() { b.surface.Destroy() }

// LayerSurface exposes the surface for pointer registration.
func (b *Bar) LayerSurface() *wl.LayerSurface { return b.surface }

// Output is the output this bar belongs to.
func (b *Bar) Output() *wl.Output { return b.output }

// Scale is the output's integer scale.
func (b *Bar) Scale() int32 { return b.scale }

// Faces are the fonts used by this bar.
func (b *Bar) Faces() *render.FaceSet { return b.faces }

// BatteryContains reports whether a logical surface coordinate is inside the
// battery module box.
func (b *Bar) BatteryContains(x, y int32) bool {
	left, right := unpackBatteryBox(b.batteryBox.Load())
	if right <= left {
		return false
	}
	x, y = x*b.scale, y*b.scale
	return x >= left && x < right &&
		y >= 0 && y < theme.BarHeight*b.scale
}

// BatteryPopupAnchor is the popup's logical left edge: align the popup's right
// edge with the battery's right edge, then clamp on the left.
func (b *Bar) BatteryPopupAnchor() int32 {
	_, right := unpackBatteryBox(b.batteryBox.Load())
	if right <= 0 {
		return 0
	}
	anchor := right/b.scale - theme.MenuWidth
	if anchor < 0 {
		return 0
	}
	return anchor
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
	modules.DrawWorkspaces(canvas, b.faces, workspaces, scale)

	label := "bat --"
	charging := false
	if b.battery != nil {
		if percentage, state, ok := b.battery.Snapshot(); ok {
			label = fmt.Sprintf("bat %d%%", percentage)
			charging = state == 1
		}
	}
	clockX := modules.DrawClock(canvas, b.faces, scale)
	left, right := modules.DrawBattery(canvas, b.faces, scale, clockX, label, charging)
	b.batteryBox.Store(packBatteryBox(left-6*scale, right+8*scale))
}
