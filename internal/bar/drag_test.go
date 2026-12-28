package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestEdgeForPicksNearestScreenEdge(t *testing.T) {
	tests := []struct {
		name      string
		surfaceY  int32
		placement theme.BarPlacement
		want      theme.BarPosition
	}{
		{"bottom bar still on its edge", 0, theme.BarPlacement{Position: theme.BarBottom, Height: 28}, theme.BarBottom},
		{"bottom bar just above the middle", -513, theme.BarPlacement{Position: theme.BarBottom, Height: 28}, theme.BarTop},
		{"bottom bar exactly at the middle", -512, theme.BarPlacement{Position: theme.BarBottom, Height: 28}, theme.BarBottom},
		{"top bar still on its edge", 27, theme.BarPlacement{Position: theme.BarTop, Height: 28}, theme.BarTop},
		{"top bar just past the middle", 540, theme.BarPlacement{Position: theme.BarTop, Height: 28}, theme.BarBottom},
		// -margin moves the bar's surface origin, so the local midpoint shifts
		// with it: a top bar with margin 28 sits at y=28 and a bottom bar's
		// origin is at 1080-28-28.
		{"top bar with margin just above the middle", 511, theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 28}, theme.BarTop},
		{"top bar with margin at the middle", 512, theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 28}, theme.BarBottom},
		{"bottom bar with margin just above the middle", -485, theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 28}, theme.BarTop},
		{"bottom bar with margin at the middle", -484, theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 28}, theme.BarBottom},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := edgeFor(test.surfaceY, test.placement, 1080); got != test.want {
				t.Fatalf("edgeFor(%d, %+v, 1080) = %v, want %v", test.surfaceY, test.placement, got, test.want)
			}
		})
	}
}

// TestEdgeForOnARotatedOutput pins the drag edge against the 1920 px logical
// height a 1080x1920 monitor reports at transform 90.
func TestEdgeForOnARotatedOutput(t *testing.T) {
	bottom := theme.BarPlacement{Position: theme.BarBottom, Height: 28}
	top := theme.BarPlacement{Position: theme.BarTop, Height: 28}
	tests := []struct {
		name      string
		surfaceY  int32
		placement theme.BarPlacement
		want      theme.BarPosition
	}{
		{"bottom bar at home", 0, bottom, theme.BarBottom},
		{"bottom bar well above the middle", -1000, bottom, theme.BarTop},
		{"top bar at home", 0, top, theme.BarTop},
		{"top bar well below the middle", 1000, top, theme.BarBottom},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := edgeFor(test.surfaceY, test.placement, 1920); got != test.want {
				t.Fatalf("edgeFor(%d, %+v, 1920) = %v, want %v", test.surfaceY, test.placement, got, test.want)
			}
		})
	}
}

func TestReleaseWithoutThresholdIsAClick(t *testing.T) {
	drag := NewDrag(nil)
	bar := &Bar{}
	if !drag.Press(bar, 10, 10, 7) {
		t.Fatal("Press did not arm the gesture")
	}
	if drag.Motion(12, 11, 7) {
		t.Fatal("three pixels of movement must not start a drag")
	}
	released, _, changed, committed := drag.Release(13, 11, 7)
	if committed || changed || released != nil {
		t.Fatalf("click reported a commit: bar=%v changed=%v committed=%v", released, changed, committed)
	}
	if drag.Pending() || drag.Dragging() || drag.Bar() != nil {
		t.Fatal("click left the gesture armed")
	}
	if drag.Hold(1) {
		t.Fatal("a hold after the click started a drag")
	}
}

func TestStalePressIDSessionIsIgnored(t *testing.T) {
	drag := NewDrag(nil)
	bar := &Bar{}
	drag.Press(bar, 10, 10, 3)
	if drag.Motion(200, 200, 2) {
		t.Fatal("motion from an older press started a drag")
	}
	if _, _, _, committed := drag.Release(200, 200, 2); committed {
		t.Fatal("release from an older press ended the gesture")
	}
	if !drag.Pending() {
		t.Fatal("stale events ended the gesture")
	}
	drag.Release(10, 10, 3)
}

func TestFractionalDragSplit(t *testing.T) {
	for _, height := range []int32{960, 864, 1536, 1080} {
		for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
			placement := theme.BarPlacement{Position: edge, Height: 28, Margin: 30}
			split := height/2 - 30
			if edge == theme.BarBottom {
				split = height/2 - (height - 58)
			}
			if edgeFor(split-1, placement, height) != theme.BarTop || edgeFor(split, placement, height) != theme.BarBottom {
				t.Fatalf("height %d, edge %v: expected split at local y=%d", height, edge, split)
			}
			b := &Bar{output: &wl.Output{}, placement: placement, scale: 2}
			if got := b.edgeAt(split); got != edge {
				t.Fatalf("unknown output height moved %v to %v", edge, got)
			}
		}
	}
}
