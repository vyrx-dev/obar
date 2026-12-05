package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestOriginCentresOnARotatedOutput pins the capsule against the 1080x1920
// logical size a 1920x1080 panel reports at transform 90.
func TestOriginCentresOnARotatedOutput(t *testing.T) {
	x, y := Origin(1080, 1920, theme.BarPlacement{Position: theme.BarBottom, Height: 28})
	if x != (1080-theme.OSDWidth)/2 {
		t.Fatalf("rotated OSD x = %d, want %d", x, (1080-theme.OSDWidth)/2)
	}
	if x != 420 {
		t.Fatalf("rotated OSD x = %d, want 420", x)
	}
	if want := int32(1920 - 28 - theme.OSDBarGap - theme.OSDHeight); y != want {
		t.Fatalf("rotated OSD y = %d, want %d", y, want)
	}

	_, topY := Origin(1080, 1920, theme.BarPlacement{Position: theme.BarTop, Height: 28})
	if want := int32(1920 - theme.OSDEdgeInset - theme.OSDHeight); topY != want {
		t.Fatalf("rotated top-bar OSD y = %d, want %d", topY, want)
	}
}
