package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBarBlurRegionFollowsTheSurfaceOpacity(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	if rects := barBlurRegion(1920, 28, 1); rects != nil {
		t.Fatalf("opaque bar blur rects = %v, want nil for an empty region", rects)
	}

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	rects := barBlurRegion(1920, 28, 1)
	if len(rects) != 1 {
		t.Fatalf("translucent bar blur rects = %v, want the whole strip", rects)
	}
	if got := rects[0]; got.X != 0 || got.Y != 0 || got.Width != 1920 || got.Height != 28 {
		t.Fatalf("translucent bar blur rect = %+v, want the 1920x28 strip", got)
	}
}
