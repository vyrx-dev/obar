package theme

import "testing"

// TestSurfaceMarginsFollowTheAnchoredEdge covers the bar's own layer-shell
// margin: margin 0 leaves the bar on the screen edge, while 30 moves it in by
// 30 px on whichever edge it is anchored to. The other edge stays at zero, and
// the exclusive zone is unaffected.
func TestSurfaceMarginsFollowTheAnchoredEdge(t *testing.T) {
	tests := []struct {
		name                     string
		placement                BarPlacement
		top, right, bottom, left int32
	}{
		{"top bar", BarPlacement{Position: BarTop, Height: 28}, 0, 0, 0, 0},
		{"bottom bar", BarPlacement{Position: BarBottom, Height: 28}, 0, 0, 0, 0},
		{"top bar margin 30", BarPlacement{Position: BarTop, Height: 28, Margin: 30}, 30, 0, 0, 0},
		{"bottom bar margin 30", BarPlacement{Position: BarBottom, Height: 28, Margin: 30}, 0, 0, 30, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			top, right, bottom, left := test.placement.SurfaceMargins()
			if top != test.top || right != test.right || bottom != test.bottom || left != test.left {
				t.Fatalf("SurfaceMargins() = (%d, %d, %d, %d), want (%d, %d, %d, %d)",
					top, right, bottom, left, test.top, test.right, test.bottom, test.left)
			}
		})
	}
}

// TestOverlayEdgeAndSameEdgeCoversEveryCombination pins the independent overlay
// choice: auto resolves opposite the bar, while top and bottom follow the
// explicit choice and only then report sharing the bar's edge.
func TestOverlayEdgeAndSameEdgeCoversEveryCombination(t *testing.T) {
	bar := func(position BarPosition) BarPlacement {
		return BarPlacement{Position: position, Height: 28}
	}
	tests := []struct {
		name     string
		bar      BarPosition
		position OverlayPosition
		edge     BarPosition
		same     bool
	}{
		{"top bar auto", BarTop, OverlayAuto, BarBottom, false},
		{"top bar top", BarTop, OverlayTop, BarTop, true},
		{"top bar bottom", BarTop, OverlayBottom, BarBottom, false},
		{"bottom bar auto", BarBottom, OverlayAuto, BarTop, false},
		{"bottom bar top", BarBottom, OverlayTop, BarTop, false},
		{"bottom bar bottom", BarBottom, OverlayBottom, BarBottom, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			placement := OverlayPlacement{Bar: bar(test.bar), Position: test.position}
			if got := placement.Edge(); got != test.edge {
				t.Fatalf("Edge() = %v, want %v", got, test.edge)
			}
			if got := placement.SameEdgeAsBar(); got != test.same {
				t.Fatalf("SameEdgeAsBar() = %v, want %v", got, test.same)
			}
		})
	}
}

// TestOverlayResolveTreatsUnknownValuesAsAuto guards the persisted-value seam:
// a value outside the three constants still resolves opposite the bar.
func TestOverlayResolveTreatsUnknownValuesAsAuto(t *testing.T) {
	unknown := OverlayPosition(99)
	if got := unknown.Resolve(BarTop); got != BarBottom {
		t.Fatalf("unknown with top bar = %v, want bottom", got)
	}
	if got := unknown.Resolve(BarBottom); got != BarTop {
		t.Fatalf("unknown with bottom bar = %v, want top", got)
	}
}

// TestOffsetCountsTheMarginOnce pins the card side of the same arithmetic: the
// bar's inner edge is its height plus one margin, so a 30 px margin moves every
// card by 30 px rather than 60.
func TestOffsetCountsTheMarginOnce(t *testing.T) {
	for _, position := range []BarPosition{BarTop, BarBottom} {
		plain := BarPlacement{Position: position, Height: 28}
		moved := BarPlacement{Position: position, Height: 28, Margin: 30}
		if plain.Offset() != 28 {
			t.Fatalf("%v: offset = %d, want 28", position, plain.Offset())
		}
		if got := moved.Offset() - plain.Offset(); got != 30 {
			t.Fatalf("%v: offset grew by %d, want 30", position, got)
		}
	}
}
