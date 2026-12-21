//go:build websitecapture

package osd

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

// WebsiteCapsule is one native 240x54 OSD capsule rendered offscreen.
type WebsiteCapsule struct {
	Surface *websitecapture.Surface
	Width   int32
	Height  int32
}

// RenderWebsiteCapsule paints one capsule through the production Draw path.
func RenderWebsiteCapsule(scale int32, faces *render.FaceSet, level Level) *WebsiteCapsule {
	if scale < 1 {
		scale = 1
	}
	surface := websitecapture.NewSurface(theme.OSDWidth, theme.OSDHeight, scale)
	Draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale, level, faces)
	return &WebsiteCapsule{
		Surface: surface,
		Width:   theme.OSDWidth,
		Height:  theme.OSDHeight,
	}
}
