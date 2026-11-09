// Package bar wires one output's layer surface to the workspace module.
package bar

import (
	"fmt"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Clients groups the event sources a bar draws from so New's signature stays
// readable as modules are added.
type Clients struct {
	Niri    *niri.Client
	Battery *battery.Client
	Audio   *audio.Client
	Nix     *nixupdate.Client
	System  *system.Client
	Network *network.Client
}

// Bar is one output's bar surface plus the state needed to draw it.
type Bar struct {
	outputName string
	output     *wl.Output
	placement  theme.BarPlacement
	scale      int32
	surface    *wl.LayerSurface
	faces      *render.FaceSet
	niri       *niri.Client
	battery    *battery.Client
	audio      *audio.Client
	nix        *nixupdate.Client
	system     *system.Client
	wifi       *network.Client

	// batteryBox and volumeBox pack each hit box's physical left and right
	// edges. Draw runs on the dispatch goroutine while clicks are handled
	// there too, but the main loop can repaint after an output change, so
	// keep them race-free.
	batteryBox   atomic.Int64
	volumeBox    atomic.Int64
	recordingBox atomic.Int64
}

func packBox(left, right int32) int64 {
	return int64(uint64(uint32(left))<<32 | uint64(uint32(right)))
}

func unpackBox(packed int64) (left, right int32) {
	return int32(uint32(packed >> 32)), int32(uint32(packed))
}

// New creates and realizes the bar for one output. An empty connector name
// means the compositor did not advertise wl_output v4; the bar then shows every
// workspace rather than silently showing none.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, faces *render.FaceSet, clients Clients, onFirstFrame func()) (*Bar, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	verticalAnchor := uint32(wl.AnchorBottom)
	if placement.Position == theme.BarTop {
		verticalAnchor = wl.AnchorTop
	}
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar",
		Anchor:        verticalAnchor | wl.AnchorLeft | wl.AnchorRight,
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
		outputName: info.DisplayName,
		output:     output,
		placement:  placement,
		scale:      scale,
		surface:    surface,
		faces:      faces,
		niri:       clients.Niri,
		battery:    clients.Battery,
		audio:      clients.Audio,
		nix:        clients.Nix,
		system:     clients.System,
		wifi:       clients.Network,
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

func containsBox(packed int64, x, y, scale int32) bool {
	left, right := unpackBox(packed)
	if right <= left {
		return false
	}
	x, y = x*scale, y*scale
	return x >= left && x < right &&
		y >= 0 && y < theme.BarHeight*scale
}

// BatteryPopupAnchor is the popup's logical left edge: align the popup's right
// edge with the battery's right edge, then clamp on the left.
func (b *Bar) BatteryPopupAnchor() int32 {
	_, right := unpackBox(b.batteryBox.Load())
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
	batteryLeft, batteryRight := modules.DrawBattery(canvas, b.faces, scale, clockX, label, charging)
	b.batteryBox.Store(packBox(batteryLeft-6*scale, batteryRight+8*scale))

	volumeLabel := "vol --"
	if b.audio != nil {
		if percentage, muted, ok := b.audio.Snapshot(); ok {
			volumeLabel = fmt.Sprintf("vol %d%%", percentage)
			if muted {
				volumeLabel = "vol muted"
			}
		}
	}
	volumeLeft, volumeRight := modules.DrawVolume(canvas, b.faces, scale, batteryLeft, volumeLabel)
	b.volumeBox.Store(packBox(volumeLeft-6*scale, volumeRight+8*scale))

	snapshot := system.Snapshot{}
	if b.system != nil {
		snapshot = b.system.Snapshot()
	}
	networkState := network.State{Kind: network.KindDisconnected}
	if b.wifi != nil {
		networkState = b.wifi.Snapshot()
	}
	wifiLeft, _ := modules.DrawWiFi(canvas, b.faces, scale, volumeLeft, networkState.Label(), networkState.Disconnected())
	diskLeft, _ := modules.DrawDisk(canvas, b.faces, scale, wifiLeft, snapshot.DiskPercent, snapshot.DiskOK)
	memoryLeft, _ := modules.DrawMemory(canvas, b.faces, scale, diskLeft, snapshot.MemoryGiB, snapshot.MemoryOK)
	cpuLeft, _ := modules.DrawCPU(canvas, b.faces, scale, memoryLeft, snapshot.CPUPercent, snapshot.CPUOK)

	nixStatus := nixupdate.Status{Missing: true}
	if b.nix != nil {
		nixStatus = b.nix.Snapshot()
	}
	nixLeft, _ := modules.DrawNixUpdate(canvas, b.faces, scale, cpuLeft, nixStatus)

	recordingLeft, recordingRight := modules.DrawRecording(canvas, b.faces, scale, nixLeft, snapshot.Recording)
	if recordingRight > recordingLeft {
		b.recordingBox.Store(packBox(recordingLeft-6*scale, recordingRight+8*scale))
	} else {
		b.recordingBox.Store(0)
	}
}
