package wl

import "testing"

func TestOutwardLogicalRectRoundsOutward(t *testing.T) {
	got, ok := OutwardLogicalRect(1, -1, 9, 10, 2)
	if !ok {
		t.Fatal("expected valid outward logical rect")
	}
	// X: floor(1/2)=0, ceil(10/2)=5 -> width 5
	// Y: floor(-1/2)=-1, ceil(9/2)=5 -> height 6
	want := InputRect{X: 0, Y: -1, Width: 5, Height: 6}
	if got != want {
		t.Fatalf("OutwardLogicalRect = %+v, want %+v", got, want)
	}
	if _, ok := OutwardLogicalRect(0, 0, 0, 4, 2); ok {
		t.Fatal("zero-width rect reported valid")
	}
	if _, ok := OutwardLogicalRect(0, 0, 4, -1, 2); ok {
		t.Fatal("negative-height rect reported valid")
	}
	// Scale below one is treated as one.
	got, ok = OutwardLogicalRect(3, 4, 5, 6, 0)
	if !ok || got != (InputRect{X: 3, Y: 4, Width: 5, Height: 6}) {
		t.Fatalf("scale<1 rect = %+v ok=%v, want {3 4 5 6}", got, ok)
	}
}

func TestLogicalInputRectsClipsOutwardToSurface(t *testing.T) {
	got := logicalInputRects([]InputRect{{X: 3, Y: 5, Width: 4, Height: 4}}, 200, 100, 2)
	if len(got) != 1 {
		t.Fatalf("rects = %+v, want one rect", got)
	}
	want := InputRect{X: 1, Y: 2, Width: 3, Height: 3}
	if got[0] != want {
		t.Fatalf("rect = %+v, want %+v", got[0], want)
	}

	// A physical rect partly outside the surface is clipped first, then
	// converted outward, and never exceeds the logical surface bounds.
	got = logicalInputRects([]InputRect{{X: 195, Y: 95, Width: 20, Height: 20}}, 200, 100, 2)
	if len(got) != 1 {
		t.Fatalf("clipped rects = %+v, want one rect", got)
	}
	if got[0] != (InputRect{X: 97, Y: 47, Width: 3, Height: 3}) {
		t.Fatalf("clipped rect = %+v, want {97 47 3 3}", got[0])
	}
}

func TestLogicalInputRectsKeepsAnEmptyNonNilRegion(t *testing.T) {
	for name, rects := range map[string][]InputRect{
		"none":       nil,
		"zero-size":  []InputRect{{X: 10, Y: 10, Width: 0, Height: 10}},
		"off-screen": {{X: -40, Y: 0, Width: 20, Height: 20}},
	} {
		got := logicalInputRects(rects, 200, 100, 1)
		if got == nil {
			t.Fatalf("%s: rects = nil, want an empty non-nil region", name)
		}
		if len(got) != 0 {
			t.Fatalf("%s: rects = %+v, want an empty region", name, got)
		}
	}
}

// TestApplyInputRegionNeedsSurfaceAndCallback pins the callback-disabled path:
// without an InputRegion callback a normal surface keeps its existing
// full-surface input behaviour, and an empty region is never synthesized.
func TestApplyInputRegionNeedsSurfaceAndCallback(t *testing.T) {
	if (&LayerSurface{}).applyInputRegionLocked(10, 10) {
		t.Fatal("surface without InputRegion reported an applied region")
	}
	surface := &LayerSurface{
		InputRegion: func(width, height, scale int32) []InputRect {
			return []InputRect{{X: 0, Y: 0, Width: 10, Height: 10}}
		},
	}
	if surface.applyInputRegionLocked(10, 10) {
		t.Fatal("surface without a compositor reported an applied region")
	}
}

func TestNotchBlurRects(t *testing.T) {
	rects := NotchBlurRects(40, 0, 120, 34, 12, 16)
	if len(rects) == 0 {
		t.Fatal("expected non-empty notch blur rects")
	}
	// Topmost row extends wider than body into the concave ears.
	if rects[0].Y != 0 || rects[0].X >= 40 || rects[0].Width <= 120 {
		t.Fatalf("top ear row = %+v, want X < 40 and Width > 120", rects[0])
	}
	// Middle straight band matches body exactly and merges multiple rows.
	foundMiddle := false
	for _, r := range rects {
		if r.X == 40 && r.Width == 120 && r.Height >= 6 {
			foundMiddle = true
			break
		}
	}
	if !foundMiddle {
		t.Fatalf("expected merged straight body rect (X=40, W=120, H>=6) in %+v", rects)
	}
	// Bottom row narrows inside convex bottom corners.
	last := rects[len(rects)-1]
	if last.X <= 40 || last.Width >= 120 {
		t.Fatalf("bottom corner row = %+v, want X > 40 and Width < 120", last)
	}
	// Zero-size input returns nil.
	if got := NotchBlurRects(0, 0, 0, 10, 4, 4); got != nil {
		t.Fatalf("zero-width NotchBlurRects = %+v, want nil", got)
	}
}
