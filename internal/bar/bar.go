// Package bar wires one output's layer surface to the workspace module.
package bar

import (
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Bar is one output's bar surface plus the state needed to draw it.
type Bar struct {
	outputName string
	surface    *wl.BarSurface
	faces      *render.FaceSet
	niri       *niri.Client
}

// New creates and realizes the bar for one output. An empty connector name
// means the compositor did not advertise wl_output v4; the bar then shows every
// workspace rather than silently showing none.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, faces *render.FaceSet, niriClient *niri.Client, onFirstFrame func()) (*Bar, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	surface, err := wl.NewBarSurface(client, output, theme.BarHeight, scale)
	if err != nil {
		return nil, err
	}

	b := &Bar{
		outputName: info.DisplayName,
		surface:    surface,
		faces:      faces,
		niri:       niriClient,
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
	modules.DrawClock(canvas, b.faces, scale)
}
