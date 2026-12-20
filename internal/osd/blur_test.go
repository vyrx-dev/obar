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

// insideCapsule is the capsule's rounded rectangle at the current radius.
func insideCapsule(fx, fy float64) bool {
	radius := float64(theme.OSDCapsuleRadiusValue())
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
	rects := BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	if rects == nil {
		t.Fatal("rects = nil, want an empty non-nil region")
	}
	if len(rects) != 0 {
		t.Fatalf("rects = %+v, want none", rects)
	}
}

// TestBlurRectsFollowsTheCapsule: the default sharp capsule blurs its full
// rectangle; an explicit borderRadius still excludes exactly the rounded
// corners the draw path cuts away.
func TestBlurRectsFollowsTheDimmedCapsule(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)

	sharp := BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	if len(sharp) == 0 {
		t.Fatal("no rectangles for a dimmed sharp capsule")
	}
	for _, corner := range [][2]int32{
		{0, 0},
		{theme.OSDWidth - 1, 0},
		{0, theme.OSDHeight - 1},
		{theme.OSDWidth - 1, theme.OSDHeight - 1},
	} {
		if !coversRect(sharp, corner[0], corner[1]) {
			t.Errorf("sharp corner (%d, %d) is excluded by %+v", corner[0], corner[1], sharp)
		}
	}

	theme.SetBorderRadius(8)
	rects := BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	if len(rects) == 0 {
		t.Fatal("no rectangles for a dimmed rounded capsule")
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

// TestBlurRectsForSizeMatchesCenteredCapsule verifies exact scale recovery on a
// capsule-sized surface and centered placement on a compositor-resized surface.
func TestBlurRectsForSizeMatchesCenteredCapsule(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)
	logicalRects := BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	for _, scale := range []int32{1, 2, 3} {
		scaled := BlurRectsForSize(theme.OSDWidth*scale, theme.OSDHeight*scale, scale)
		if len(scaled) != len(logicalRects) {
			t.Fatalf("scale %d: rects = %d, want %d", scale, len(scaled), len(logicalRects))
		}
		for index, rect := range scaled {
			want := logicalRects[index]
			if rect.X != want.X*scale || rect.Y != want.Y*scale ||
				rect.Width != want.Width*scale || rect.Height != want.Height*scale {
				t.Fatalf("scale %d rect %d = %+v, want %+v scaled", scale, index, rect, want)
			}
			recovered, ok := wl.InwardLogicalRect(rect.X, rect.Y, rect.Width, rect.Height, scale)
			if !ok || recovered != want {
				t.Fatalf("scale %d rect %d recovered %+v (%v), want %+v", scale, index, recovered, ok, want)
			}
		}
	}

	// Compositor-enlarged surface: blur shifts by the same centering offset as Draw.
	const scale = int32(2)
	const padX, padY = int32(20), int32(10)
	centered := BlurRectsForSize((theme.OSDWidth+padX*2)*scale, (theme.OSDHeight+padY*2)*scale, scale)
	if len(centered) != len(logicalRects) {
		t.Fatalf("centered rects = %d, want %d", len(centered), len(logicalRects))
	}
	for index, rect := range centered {
		want := logicalRects[index]
		if rect.X != (want.X+padX)*scale || rect.Y != (want.Y+padY)*scale {
			t.Fatalf("centered rect %d = %+v, want shifted by (%d, %d)", index, rect, padX*scale, padY*scale)
		}
	}

	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	if scaled := BlurRectsForSize(theme.OSDWidth*2, theme.OSDHeight*2, 2); len(scaled) != 0 {
		t.Fatalf("opaque scaled rects = %+v, want none", scaled)
	}
}
