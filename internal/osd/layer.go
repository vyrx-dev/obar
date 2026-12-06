package osd

import (
	"fmt"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// layer is the production Surface: one overlay layer surface on one output,
// created lazily and reused while hidden.
type layer struct {
	surface *wl.LayerSurface
	level   atomic.Int32
	muted   atomic.Bool
}

// NewLayer creates one capsule surface seeded with the first level, so a
// configure dispatched between Realize and the caller's next Show cannot paint
// a 0 % frame. It is an overlay layer with an empty input region and no
// keyboard focus, so it never takes the pointer or a key, and it reserves no
// exclusive zone.
func NewLayer(client *wl.Client, output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, level int, muted bool) (Surface, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	logicalWidth := info.Width / scale
	logicalHeight := info.Height / scale
	if logicalWidth <= 0 || logicalHeight <= 0 {
		return nil, fmt.Errorf("output %q has no geometry", info.DisplayName)
	}
	x, y := Origin(logicalWidth, logicalHeight, placement)

	// The capsule is always anchored to the bottom edge, even with a top bar,
	// so the anchor and margin follow Origin rather than the bar's own edge.
	anchor := uint32(wl.AnchorLeft | wl.AnchorBottom)
	marginBottom := logicalHeight - y - theme.OSDHeight

	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:       output,
		Namespace:    "obar-osd",
		Anchor:       anchor,
		Width:        theme.OSDWidth,
		Height:       theme.OSDHeight,
		MarginBottom: marginBottom,
		MarginLeft:   x,
		// Exclusive zone -1 keeps the bar's own reserved strip from pushing
		// the capsule a second time: the bottom margin is already measured
		// from the screen edge.
		ExclusiveZone: -1,
		Layer:         wl.LayerOverlay,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
		// Two buffers, not one: a mapped capsule keeps its single shm buffer
		// busy until the compositor releases it, so a later level would have
		// no free buffer to draw into and would only appear after a hide and
		// a fresh show. Alternating buffers updates the same capsule in place.
		SingleBuffer: false,
		InputNone:    true,
	})
	if err != nil {
		return nil, err
	}

	capsule := &layer{surface: surface}
	capsule.level.Store(int32(level))
	capsule.muted.Store(muted)
	surface.Draw = func(pixels []byte, width, height, stride, drawScale int32) {
		Draw(pixels, width, height, stride, drawScale, int(capsule.level.Load()), capsule.muted.Load())
	}
	// The surface is exactly the capsule, and the region follows the current
	// surface opacity on every commit: opaque sends an empty region (no blur
	// behind a solid pill), dimmed sends the rounded pill so the corner
	// cutouts are not blurred. Scaling each logical rect by the surface scale
	// lets logicalBlurRects recover the same rects without rounding outwards.
	surface.BlurRegion = func(width, height, scale int32) []wl.InputRect {
		return scaledBlurRects(scale)
	}
	if err := surface.Realize(); err != nil {
		surface.Destroy()
		return nil, err
	}
	return capsule, nil
}

func (l *layer) Show(level int, muted bool) {
	l.level.Store(int32(level))
	l.muted.Store(muted)
	l.surface.Show()
}

func (l *layer) Hide() { l.surface.Hide() }

func (l *layer) Destroy() { l.surface.Destroy() }

// Repaint redraws the visible capsule from its stored level and mute state.
// Invalidate keeps the surface mapped and leaves the group's timer alone.
func (l *layer) Repaint() { l.surface.Invalidate() }

// scaledBlurRects is the capsule's blur region in physical surface pixels. The
// rects stay exact multiples of the scale, so the surface's physical-to-logical
// conversion recovers the same logical region instead of growing it.
func scaledBlurRects(scale int32) []wl.InputRect {
	if scale < 1 {
		scale = 1
	}
	rects := BlurRects()
	scaled := make([]wl.InputRect, len(rects))
	for index, rect := range rects {
		scaled[index] = wl.InputRect{
			X:      rect.X * scale,
			Y:      rect.Y * scale,
			Width:  rect.Width * scale,
			Height: rect.Height * scale,
		}
	}
	return scaled
}
