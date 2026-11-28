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
