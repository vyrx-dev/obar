package theme

import "testing"

// TestSurfaceMarginsFollowTheAnchoredEdge covers the bar's own layer-shell
// margin on all four edges: margin 0 leaves the bar on the screen edge, while
// 30 moves it in by 30 px on whichever edge it is anchored to. The other edges
// stay at zero, and the exclusive zone is unaffected.
func TestSurfaceMarginsFollowTheAnchoredEdge(t *testing.T) {
	tests := []struct {
		name                     string
		placement                BarPlacement
		top, right, bottom, left int32
	}{
		{"top bar", BarPlacement{Position: BarTop, Height: 28}, 0, 0, 0, 0},
		{"bottom bar", BarPlacement{Position: BarBottom, Height: 28}, 0, 0, 0, 0},
		{"left bar", BarPlacement{Position: BarLeft, Height: 36}, 0, 0, 0, 0},
		{"right bar", BarPlacement{Position: BarRight, Height: 36}, 0, 0, 0, 0},
		{"top bar margin 30", BarPlacement{Position: BarTop, Height: 28, Margin: 30}, 30, 0, 0, 0},
		{"bottom bar margin 30", BarPlacement{Position: BarBottom, Height: 28, Margin: 30}, 0, 0, 30, 0},
		{"left bar margin 30", BarPlacement{Position: BarLeft, Height: 36, Margin: 30}, 0, 0, 0, 30},
		{"right bar margin 30", BarPlacement{Position: BarRight, Height: 36, Margin: 30}, 0, 30, 0, 0},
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

// TestThicknessDefaultsPerAxis pins the cross-axis size: a horizontal bar is
// 28 px tall, a vertical bar 36 px wide, and an explicit Height always wins so
// existing callers keep their own measurement.
func TestThicknessDefaultsPerAxis(t *testing.T) {
	tests := []struct {
		name      string
		placement BarPlacement
		want      int32
	}{
		{"top bar", BarPlacement{Position: BarTop}, BarHeight},
		{"bottom bar", BarPlacement{Position: BarBottom}, BarHeight},
		{"left bar", BarPlacement{Position: BarLeft}, BarVerticalWidth},
		{"right bar", BarPlacement{Position: BarRight}, BarVerticalWidth},
		{"top bar height override", BarPlacement{Position: BarTop, Height: 34}, 34},
		{"right bar height override", BarPlacement{Position: BarRight, Height: 34}, 34},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.placement.Thickness(); got != test.want {
				t.Fatalf("Thickness() = %d, want %d", got, test.want)
			}
		})
	}
	if BarVerticalWidth != 36 || BarHeight != 28 {
		t.Fatalf("thickness tokens = %d/%d, want 36/28", BarVerticalWidth, BarHeight)
	}
}

// TestBarPositionVerticalAndNames covers the edge helpers: only the side edges
// are vertical, and every edge survives a name round trip.
func TestBarPositionVerticalAndNames(t *testing.T) {
	for _, position := range []BarPosition{BarTop, BarBottom} {
		if position.Vertical() {
			t.Fatalf("%v reported vertical", position)
		}
	}
	for _, position := range []BarPosition{BarLeft, BarRight} {
		if !position.Vertical() {
			t.Fatalf("%v did not report vertical", position)
		}
	}
	for _, position := range []BarPosition{BarBottom, BarTop, BarLeft, BarRight} {
		parsed, ok := ParseBarPosition(position.String())
		if !ok || parsed != position {
			t.Fatalf("ParseBarPosition(%q) = (%v, %v), want %v", position.String(), parsed, ok, position)
		}
	}
	if parsed, ok := ParseBarPosition("middle"); ok || parsed != BarBottom {
		t.Fatalf("ParseBarPosition(middle) = (%v, %v), want the bottom fallback", parsed, ok)
	}
}

// TestOverlayEdgeAndSameEdgeCoversEveryCombination pins the independent overlay
// choice: auto resolves opposite the bar (top on a vertical bar), while top and
// bottom follow the explicit choice and only then report sharing the bar's
// edge.
func TestOverlayEdgeAndSameEdgeCoversEveryCombination(t *testing.T) {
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
		{"left bar auto", BarLeft, OverlayAuto, BarTop, false},
		{"left bar top", BarLeft, OverlayTop, BarTop, false},
		{"left bar bottom", BarLeft, OverlayBottom, BarBottom, false},
		{"right bar auto", BarRight, OverlayAuto, BarTop, false},
		{"right bar top", BarRight, OverlayTop, BarTop, false},
		{"right bar bottom", BarRight, OverlayBottom, BarBottom, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			placement := OverlayPlacement{
				Bar:      BarPlacement{Position: test.bar, Height: BarHeight},
				Position: test.position,
			}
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
	if got := unknown.Resolve(BarLeft); got != BarTop {
		t.Fatalf("unknown with left bar = %v, want top", got)
	}
	if got := unknown.Resolve(BarRight); got != BarTop {
		t.Fatalf("unknown with right bar = %v, want top", got)
	}
}

// TestOffsetCountsTheMarginOnce pins the card side of the same arithmetic: the
// bar's inner edge is its thickness plus one margin, so a 30 px margin moves
// every card by 30 px rather than 60.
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
	for _, position := range []BarPosition{BarLeft, BarRight} {
		plain := BarPlacement{Position: position}
		moved := BarPlacement{Position: position, Margin: 30}
		if plain.Offset() != BarVerticalWidth {
			t.Fatalf("%v: offset = %d, want %d", position, plain.Offset(), BarVerticalWidth)
		}
		if got := moved.Offset() - plain.Offset(); got != 30 {
			t.Fatalf("%v: offset grew by %d, want 30", position, got)
		}
	}
}
