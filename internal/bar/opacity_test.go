package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestBarBackgroundTakesTheGlobalOpacity pins the bar's base fill: the whole
// strip fades with the atomic and no module or panel is repainted through it.
func TestBarBackgroundTakesTheGlobalOpacity(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	b := &Bar{}
	b.SetLayout(Layout{})
	width, height := int32(80), theme.BarHeight

	for _, alpha := range []uint8{theme.SurfaceOpacityOpaque, theme.SurfaceOpacityDimmed} {
		theme.SurfaceOpacity.Store(uint32(alpha))
		pixels := make([]byte, width*height*4)
		b.draw(pixels, width, height, width*4, 1)
		got := pixels[3]
		if got != alpha {
			t.Fatalf("bar base alpha = %d, want %d", got, alpha)
		}
	}
}
