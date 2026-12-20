package theme

import (
	"image/color"
	"testing"
)

func TestSageAccentTokensAnchorToActiveGreen(t *testing.T) {
	if AccentForeground != ActiveGreen {
		t.Fatalf("AccentForeground = %v, want ActiveGreen %v", AccentForeground, ActiveGreen)
	}
	if AccentOnStrong != BarBackground {
		t.Fatalf("AccentOnStrong = %v, want BarBackground %v", AccentOnStrong, BarBackground)
	}
	wantSurface := color.RGBA{R: 0x7d, G: 0xa6, B: 0x80, A: 0x38}
	if AccentSurface != wantSurface {
		t.Fatalf("AccentSurface = %v, want the 22%% sage tint %v", AccentSurface, wantSurface)
	}
	if CalendarTodayFill != AccentSurface {
		t.Fatalf("CalendarTodayFill = %v, want AccentSurface %v", CalendarTodayFill, AccentSurface)
	}
	if MenuSegmentActiveFill != AccentSurface {
		t.Fatalf("MenuSegmentActiveFill = %v, want AccentSurface %v", MenuSegmentActiveFill, AccentSurface)
	}
	// The neutral obsidian identity and warning/danger semantics stay untouched.
	if BarBackground != (color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}) {
		t.Fatalf("BarBackground = %v, want neutral obsidian #141414", BarBackground)
	}
	if DangerForeground != (color.RGBA{R: 0xd8, G: 0x84, B: 0x84, A: 0xff}) {
		t.Fatalf("DangerForeground = %v, want #d88484", DangerForeground)
	}
	if WarningForeground != (color.RGBA{R: 0xcc, G: 0xa8, B: 0x6e, A: 0xff}) {
		t.Fatalf("WarningForeground = %v, want #cca86e", WarningForeground)
	}
}
