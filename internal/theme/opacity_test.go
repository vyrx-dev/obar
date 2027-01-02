package theme

import (
	"image/color"
	"testing"
)

func TestSurfaceOpacityDefaultsToDimmed(t *testing.T) {
	previous := SurfaceOpacity.Load()
	t.Cleanup(func() { SurfaceOpacity.Store(previous) })

	if got := SurfaceOpacity.Load(); got != uint32(SurfaceOpacityDimmed) {
		t.Fatalf("initial surface opacity = %d, want %d", got, SurfaceOpacityDimmed)
	}
	if got := WithSurfaceOpacity(BarBackground).A; got != SurfaceOpacityDimmed {
		t.Fatalf("dimmed base alpha = %d, want %d", got, SurfaceOpacityDimmed)
	}
	SurfaceOpacity.Store(uint32(SurfaceOpacityOpaque))
	if got := WithSurfaceOpacity(BarBackground).A; got != SurfaceOpacityOpaque {
		t.Fatalf("opaque base alpha = %d, want %d", got, SurfaceOpacityOpaque)
	}
	if SurfaceOpacityDimmed != 217 {
		t.Fatalf("dimmed alpha = %d, want 217", SurfaceOpacityDimmed)
	}
}

func TestWithSurfaceOpacityScalesOnlyAlpha(t *testing.T) {
	previous := SurfaceOpacity.Load()
	t.Cleanup(func() { SurfaceOpacity.Store(previous) })

	SurfaceOpacity.Store(uint32(SurfaceOpacityDimmed))
	got := WithSurfaceOpacity(BarBackground)
	if got.A != SurfaceOpacityDimmed {
		t.Fatalf("dimmed base alpha = %d, want %d", got.A, SurfaceOpacityDimmed)
	}
	if got.R != BarBackground.R || got.G != BarBackground.G || got.B != BarBackground.B {
		t.Fatalf("base colour changed to %+v", got)
	}

	translucent := WithSurfaceOpacity(color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66})
	if want := uint8(uint32(0x66) * uint32(SurfaceOpacityDimmed) / 255); translucent.A != want {
		t.Fatalf("translucent base alpha = %d, want %d", translucent.A, want)
	}
}
