package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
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
	if x != 422 {
		t.Fatalf("rotated OSD x = %d, want 422", x)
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
