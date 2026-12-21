//go:build websitecapture

package island

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/websitecapture"
	"github.com/vyrx-dev/obar/internal/wl"
)

// WebsitePill is one native opill frame rendered offscreen in its real tier
// surface. Pill is the visible pill rectangle in logical surface coordinates.
type WebsitePill struct {
	Surface *websitecapture.Surface
	Width   int32
	Height  int32
	Pill    wl.InputRect
}

// RenderWebsitePill paints one island frame through the production Draw path
// into the compact or expanded tier surface.
func RenderWebsitePill(scale int32, faces *render.FaceSet, frame Frame) *WebsitePill {
	if scale < 1 {
		scale = 1
	}
	width, height := int32(CompactWidth), int32(CompactHeight)
	if frame.Mode == ModeExpanded {
		width, height = ExpandedWidth, ExpandedHeight
	}
	surface := websitecapture.NewSurface(width, height, scale)
	hits := Draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale, frame, faces)
	return &WebsitePill{
		Surface: surface,
		Width:   width,
		Height:  height,
		Pill:    hits.Pill,
	}
}
