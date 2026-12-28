package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// TestOriginCentresOnARotatedOutput pins the capsule against the 1080x1920
// logical size a 1920x1080 panel reports at transform 90.
func TestOriginCentresOnARotatedOutput(t *testing.T) {
	bottomBar := theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight},
		Position: theme.OverlayAuto,
	}
	x, y := Origin(1080, 1920, bottomBar)
	if x != (1080-theme.OSDWidth)/2 {
		t.Fatalf("rotated OSD x = %d, want %d", x, (1080-theme.OSDWidth)/2)
	}
	if x != 420 {
		t.Fatalf("rotated OSD x = %d, want 420", x)
	}
	// Auto sits opposite the bottom bar, so the capsule is at the top edge.
	if y != theme.OSDEdgeInset {
		t.Fatalf("rotated OSD y = %d, want %d", y, theme.OSDEdgeInset)
	}

	topBar := theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight},
		Position: theme.OverlayAuto,
	}
	_, topY := Origin(1080, 1920, topBar)
	if want := int32(1920 - theme.OSDEdgeInset - theme.OSDHeight); topY != want {
		t.Fatalf("rotated top-bar OSD y = %d, want %d", topY, want)
	}
}

func TestLayerCentresOnFractionalAndOddWidths(t *testing.T) {
	const floor = theme.OSDWidth + 2*theme.OSDEdgeInset
	for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		placement := theme.OverlayPlacement{Bar: theme.BarPlacement{Position: edge, Height: 28, Margin: 30}, Position: theme.OverlayAuto}
		for _, width := range []int32{0, 190, floor - 1, floor, floor + 1, 864, 1536, 1706, 1707, 1920} {
			want := uint32(wl.AnchorTop)
			wantTop, wantBottom := theme.OSDEdgeInset, int32(0)
			if edge == theme.BarTop {
				want = wl.AnchorBottom
				wantTop, wantBottom = 0, theme.OSDEdgeInset
			}
			wantLeft := int32(0)
			if width > 0 && width < floor {
				want |= wl.AnchorLeft
				wantLeft = theme.OSDEdgeInset
			}
			anchor, left, top, bottom := layerGeometry(width, 1536, placement)
			if anchor != want || left != wantLeft || top != wantTop || bottom != wantBottom {
				t.Fatalf("bar %v, width %d: anchor %d, margins left/top/bottom %d/%d/%d", edge, width, anchor, left, top, bottom)
			}
		}
	}
}
