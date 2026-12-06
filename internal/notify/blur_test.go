package notify

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// translucentSurface makes the toast base see-through and restores the opaque
// default after the test, so the blur tests do not leak global opacity.
func translucentSurface(t *testing.T) {
	t.Helper()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque)) })
}

// TestBlurRegionOnlyCoversTheToasts pins the right-flushed strip: a narrow
// toast in a wide strip blurs only its own rectangle, never the transparent
// band to its left.
func TestBlurRegionOnlyCoversTheToasts(t *testing.T) {
	translucentSurface(t)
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
	if len(rects) != 2 {
		t.Fatalf("rects = %v, want one per visible toast", rects)
	}
	want := []struct{ x, y, w, h int32 }{{176, 0, 164, 100}, {100, 110, 240, 80}}
	for index, rect := range rects {
		if rect.X != want[index].x || rect.Y != want[index].y ||
			rect.Width != want[index].w || rect.Height != want[index].h {
			t.Fatalf("rect %d = %+v, want %+v", index, rect, want[index])
		}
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
	if len(rects) != 1 {
		t.Fatalf("rects = %v, want the entering toast", rects)
	}
	if rects[0].X <= 0 {
		t.Fatalf("entering rect x = %d, want it still travelling in from the right", rects[0].X)
	}
	if right := rects[0].X + rects[0].Width; right > 340 {
		t.Fatalf("rect right = %d, want it clipped to the strip width", right)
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
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque)) })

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
