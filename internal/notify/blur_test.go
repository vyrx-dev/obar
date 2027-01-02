package notify

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// blurBounds is the bounding box of a rounded blur region.
func blurBounds(rects []wl.InputRect) (x0, y0, x1, y1 int32, ok bool) {
	for _, rect := range rects {
		if !ok {
			x0, y0, x1, y1, ok = rect.X, rect.Y, rect.X+rect.Width, rect.Y+rect.Height, true
			continue
		}
		if rect.X < x0 {
			x0 = rect.X
		}
		if rect.Y < y0 {
			y0 = rect.Y
		}
		if rect.X+rect.Width > x1 {
			x1 = rect.X + rect.Width
		}
		if rect.Y+rect.Height > y1 {
			y1 = rect.Y + rect.Height
		}
	}
	return
}

// blurCovers reports whether any rectangle contains the pixel.
func blurCovers(rects []wl.InputRect, px, py int32) bool {
	for _, rect := range rects {
		if px >= rect.X && px < rect.X+rect.Width && py >= rect.Y && py < rect.Y+rect.Height {
			return true
		}
	}
	return false
}

// translucentSurface makes the toast base see-through and restores the
// previous opacity after the test, so the blur tests do not leak global state.
func translucentSurface(t *testing.T) {
	t.Helper()
	previous := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })
}

// TestBlurRegionOnlyCoversTheToasts pins the right-flushed strip: a narrow
// toast in a wide strip blurs only its own rectangle, never the transparent
// band to its left.
func TestBlurRegionOnlyCoversTheToasts(t *testing.T) {
	translucentSurface(t)
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	radius := theme.NotifyCornerRadiusValue()
	now := time.Now()
	state := &StripState{
		Width:  340,
		Height: 300,
		Scale:  1,
		Toasts: []ToastLayout{
			{X: 176, Y: 0, W: 164, H: 100, EnterStart: now.Add(-time.Hour)},
			{X: 100, Y: 110, W: 240, H: 80, EnterStart: now.Add(-time.Hour)},
		},
	}
	rects := toastBlurRects(state, now, 1, 340, 300)
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("rects = %v, want a region for the visible toasts", rects)
	}
	if x0 != 100 || y0 != 0 || x1 != 340 || y1 != 190 {
		t.Fatalf("bounds = %d,%d %dx%d, want the 100,0 240x190 toast stack", x0, y0, x1-x0, y1-y0)
	}
	if !blurCovers(rects, 200, 50) || !blurCovers(rects, 250, 150) {
		t.Fatalf("rects = %v, want both toasts covered", rects)
	}
	// Rounded corners are left out of the frost.
	if blurCovers(rects, 176, 0) || blurCovers(rects, 100, 110) {
		t.Fatalf("rects = %v, want the rounded toast corners excluded", rects)
	}
	// The radius row starts at the corner's inset, so the straight edge just
	// past it is inside the frost.
	if !blurCovers(rects, 176+radius, 0) {
		t.Fatalf("rects = %v, want the straight top edge covered", rects)
	}
	for _, rect := range rects {
		if rect.X < 100 {
			t.Fatalf("rect = %+v, want nothing left of the narrowest toast", rect)
		}
	}
}

// TestBlurRegionSlidesAndClips: an entering toast's region starts clipped at
// the right edge and shrinks with the toast, and a fully closed toast
// contributes nothing.
func TestBlurRegionSlidesAndClips(t *testing.T) {
	translucentSurface(t)
	now := time.Now()
	state := &StripState{
		Width:  340,
		Height: 120,
		Scale:  1,
		Toasts: []ToastLayout{{
			X: 176, Y: 0, W: 164, H: 100,
			EnterStart:   now.Add(-theme.NotifyEnterDuration / 2),
			Closing:      true,
			ClosingSince: now.Add(-theme.NotifyCloseDuration),
		}},
	}
	if rects := toastBlurRects(state, now, 1, 340, 120); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for a fully closed toast", rects)
	}

	state.Toasts[0].Closing = false
	rects := toastBlurRects(state, now, 1, 340, 120)
	if len(rects) == 0 {
		t.Fatalf("rects = %v, want the entering toast", rects)
	}
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("rects = %v, want the entering toast", rects)
	}
	if x0 <= 0 {
		t.Fatalf("entering rect x = %d, want it still travelling in from the right", x0)
	}
	if x1 > 340 || y0 < 0 || y1 > 120 {
		t.Fatalf("bounds = %d,%d %dx%d, want it clipped to the strip", x0, y0, x1-x0, y1-y0)
	}
	// Earlier in the slide (past the corner radius off the right edge), the
	// right edge is clipped mid-toast and must stay flush at the strip boundary
	// rather than carving false rounded corners into the body.
	state.Toasts[0].EnterStart = now.Add(-theme.NotifyEnterDuration / 8)
	midRects := toastBlurRects(state, now, 1, 340, 120)
	if !blurCovers(midRects, 339, 0) || !blurCovers(midRects, 339, 99) {
		t.Fatalf("mid-slide rects = %v, want the clipped right edge square", midRects)
	}

	// At scale 2, every returned strip must stay aligned to scale multiples so
	// wl's logicalBlurRects divides back without outward ceiling expansion.
	resting := &StripState{
		Width:  340,
		Height: 120,
		Scale:  2,
		Toasts: []ToastLayout{{
			X: 176, Y: 0, W: 164, H: 100,
			EnterStart: now.Add(-time.Hour),
		}},
	}
	scaled := toastBlurRects(resting, now, 2, 680, 240)
	if len(scaled) == 0 {
		t.Fatalf("scaled rects = %v, want non-empty region", scaled)
	}
	for _, r := range scaled {
		if r.X%2 != 0 || r.Y%2 != 0 || r.Width%2 != 0 || r.Height%2 != 0 {
			t.Fatalf("scaled rect %+v is not aligned to scale 2", r)
		}
	}
}

// TestBlurRegionIsEmptyForANilStrip: a closed strip owns no state, so the
// region is empty and the effect disappears with the last toast.
func TestBlurRegionIsEmptyForANilStrip(t *testing.T) {
	translucentSurface(t)
	if rects := toastBlurRects(nil, time.Now(), 1, 340, 120); len(rects) != 0 {
		t.Fatalf("rects = %v, want none without a strip state", rects)
	}
}

// TestBlurRegionIsEmptyWhenOpaque: an opaque toast has no wallpaper showing
// through, so the strip sends an empty region and pays no frost cost.
func TestBlurRegionIsEmptyWhenOpaque(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	now := time.Now()
	state := &StripState{
		Width:  340,
		Height: 120,
		Scale:  1,
		Toasts: []ToastLayout{{
			X: 176, Y: 0, W: 164, H: 100,
			EnterStart: now.Add(-time.Hour),
		}},
	}
	if rects := toastBlurRects(state, now, 1, 340, 120); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for an opaque toast", rects)
	}
}
