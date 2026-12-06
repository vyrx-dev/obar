package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// withSurfaceOpacity runs one test at the given global alpha and restores it.
func withSurfaceOpacity(t *testing.T, alpha uint8) {
	t.Helper()
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })
	theme.SurfaceOpacity.Store(uint32(alpha))
}

// coversRect reports whether the union of rects contains the pixel.
func coversRect(rects []wl.InputRect, px, py int32) bool {
	for _, rect := range rects {
		if px >= rect.X && px < rect.X+rect.Width && py >= rect.Y && py < rect.Y+rect.Height {
			return true
		}
	}
	return false
}

// insideCapsule is the OSD pill: a 240x48 rectangle with a 6 px corner radius.
func insideCapsule(fx, fy float64) bool {
	const radius = float64(theme.OSDCapsuleRadius)
	const width = float64(theme.OSDWidth)
	const height = float64(theme.OSDHeight)
	if fx < 0 || fy < 0 || fx > width || fy > height {
		return false
	}
	var centreX, centreY float64
	switch {
	case fx < radius && fy < radius:
		centreX, centreY = radius, radius
	case fx > width-radius && fy < radius:
		centreX, centreY = width-radius, radius
	case fx > width-radius && fy > height-radius:
		centreX, centreY = width-radius, height-radius
	case fx < radius && fy > height-radius:
		centreX, centreY = radius, height-radius
	default:
		return true
	}
	dx, dy := fx-centreX, fy-centreY
	return dx*dx+dy*dy <= radius*radius
}

// TestBlurRectsIsEmptyWhenTheCapsuleIsOpaque: a solid pill sends an empty,
// non-nil region so the compositor clears the blur instead of restoring its
// whole-surface layer rule over the transparent corner cutouts.
func TestBlurRectsIsEmptyWhenTheCapsuleIsOpaque(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	rects := BlurRects()
	if rects == nil {
		t.Fatal("rects = nil, want an empty non-nil region")
	}
	if len(rects) != 0 {
		t.Fatalf("rects = %+v, want none", rects)
	}
}

// TestBlurRectsFollowsTheDimmedCapsule: a 0.85 capsule blurs the rounded pill,
// so no rectangle may reach a corner the capsule leaves transparent.
func TestBlurRectsFollowsTheDimmedCapsule(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)
	rects := BlurRects()
	if len(rects) == 0 {
		t.Fatal("no rectangles for a dimmed capsule")
	}
	for _, corner := range [][2]int32{
		{0, 0},
		{theme.OSDWidth - 1, 0},
		{0, theme.OSDHeight - 1},
		{theme.OSDWidth - 1, theme.OSDHeight - 1},
	} {
		if coversRect(rects, corner[0], corner[1]) {
			t.Errorf("corner (%d, %d) is covered by %+v", corner[0], corner[1], rects)
		}
	}
	for _, rect := range rects {
		if rect.X >= 0 && rect.X+rect.Width > theme.OSDWidth {
			t.Errorf("rect %+v runs past the capsule width", rect)
		}
		if rect.Y < 0 || rect.Y+rect.Height > theme.OSDHeight {
			t.Errorf("rect %+v runs past the capsule height", rect)
		}
		for py := rect.Y; py < rect.Y+rect.Height; py++ {
			for px := rect.X; px < rect.X+rect.Width; px++ {
				for _, point := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					if !insideCapsule(float64(px)+point[0], float64(py)+point[1]) {
						t.Fatalf("pixel (%d, %d) corner %v is outside the capsule", px, py, point)
					}
				}
			}
		}
	}
}

// TestScaledBlurRectsRecoverTheLogicalRegion: the surface scale multiplies each
// rect exactly, so the surface's own physical-to-logical division lands on the
// same rects instead of growing them by one logical pixel.
func TestScaledBlurRectsRecoverTheLogicalRegion(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)
	logicalRects := BlurRects()
	for _, scale := range []int32{1, 2, 3} {
		scaled := scaledBlurRects(scale)
		if len(scaled) != len(logicalRects) {
			t.Fatalf("scale %d: rects = %d, want %d", scale, len(scaled), len(logicalRects))
		}
		for index, rect := range scaled {
			want := logicalRects[index]
			if rect.X != want.X*scale || rect.Y != want.Y*scale ||
				rect.Width != want.Width*scale || rect.Height != want.Height*scale {
				t.Fatalf("scale %d rect %d = %+v, want %+v scaled", scale, index, rect, want)
			}
			// This is the conversion the surface uses: exact multiples recover
			// the logical value with no outward ceiling.
			recovered := wl.InputRect{
				X:      rect.X / scale,
				Y:      rect.Y / scale,
				Width:  (rect.X+rect.Width+scale-1)/scale - rect.X/scale,
				Height: (rect.Y+rect.Height+scale-1)/scale - rect.Y/scale,
			}
			if recovered != want {
				t.Fatalf("scale %d rect %d recovered %+v, want %+v", scale, index, recovered, want)
			}
		}
	}

	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	if scaled := scaledBlurRects(2); len(scaled) != 0 {
		t.Fatalf("opaque scaled rects = %+v, want none", scaled)
	}
}
