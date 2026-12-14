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
	if x != 420 {
		t.Fatalf("rotated OSD x = %d, want 420", x)
	}
	// Auto defaults to the bottom edge on every bar edge, and a bottom bar is
	// the same edge, so the capsule clears the bar's offset.
	sameEdgeInset := theme.BarHeight + theme.OSDBarGap
	if want := int32(1920 - sameEdgeInset - theme.OSDHeight); y != want {
		t.Fatalf("rotated OSD y = %d, want %d", y, want)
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
