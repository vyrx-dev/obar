package wl

import "testing"

// TestLogicalBlurRectsClipsToTheSurface: a rect that runs past the surface is
// trimmed, and the physical coordinates become logical ones at the surface
// scale, so the compositor never receives a region outside the surface.
func TestLogicalBlurRectsClipsToTheSurface(t *testing.T) {
	got := logicalBlurRects([]InputRect{{X: 10, Y: -20, Width: 300, Height: 100}}, 200, 100, 2)
	if len(got) != 1 {
		t.Fatalf("rects = %v, want one clipped rect", got)
	}
	want := InputRect{X: 5, Y: 0, Width: 95, Height: 40}
	if got[0] != want {
		t.Fatalf("rect = %+v, want %+v", got[0], want)
	}
}

// TestLogicalBlurRectsKeepsAnEmptyRegion: a card that has slid fully out of its
// surface produces an empty, non-nil region, which the surface sends as an
// empty wl_region instead of a NULL one.
func TestLogicalBlurRectsKeepsAnEmptyRegion(t *testing.T) {
	for name, rects := range map[string][]InputRect{
		"none":       nil,
		"off-screen": {{X: -40, Y: 0, Width: 20, Height: 20}},
	} {
		got := logicalBlurRects(rects, 200, 100, 1)
		if got == nil {
			t.Fatalf("%s: rects = nil, want an empty non-nil region", name)
		}
		if len(got) != 0 {
			t.Fatalf("%s: rects = %v, want an empty region", name, got)
		}
	}
}

// TestApplyBlurWithoutTheProtocolIsANoOp pins the older-compositor fallback:
// with no ext_background_effect_manager_v1 global the callback is never even
// evaluated, so the layer-rule blur keeps working as before.
func TestApplyBlurWithoutTheProtocolIsANoOp(t *testing.T) {
	called := false
	surface := &LayerSurface{
		client: &Client{},
		BlurRegion: func(width, height, scale int32) []InputRect {
			called = true
			return []InputRect{{X: 0, Y: 0, Width: 10, Height: 10}}
		},
	}
	if surface.applyBlurLocked(10, 10) {
		t.Fatal("applyBlurLocked reported an effect without the protocol")
	}
	if called {
		t.Fatal("applyBlurLocked evaluated the region without the protocol")
	}
}
