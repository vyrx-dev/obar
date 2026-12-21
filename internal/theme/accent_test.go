package theme

import (
	"image/color"
	"testing"
)

func TestMonochromeAccentTokensAndSemanticColors(t *testing.T) {
	wantFG := color.RGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff}
	if AccentForeground != wantFG {
		t.Fatalf("AccentForeground = %v, want monochrome silver %v", AccentForeground, wantFG)
	}
	if AccentOnStrong != BarBackground {
		t.Fatalf("AccentOnStrong = %v, want BarBackground %v", AccentOnStrong, BarBackground)
	}
	wantSurface := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x1a}
	if AccentSurface != wantSurface {
		t.Fatalf("AccentSurface = %v, want neutral 10%% wash %v", AccentSurface, wantSurface)
	}
	if CalendarTodayFill != AccentSurface {
		t.Fatalf("CalendarTodayFill = %v, want AccentSurface %v", CalendarTodayFill, AccentSurface)
	}
	if MenuSegmentActiveFill != AccentSurface {
		t.Fatalf("MenuSegmentActiveFill = %v, want AccentSurface %v", MenuSegmentActiveFill, AccentSurface)
	}
	// Neutral obsidian base and semantic charging/warning/danger tones stay intact.
	if BarBackground != (color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}) {
		t.Fatalf("BarBackground = %v, want neutral obsidian #141414", BarBackground)
	}
	if ActiveGreen != (color.RGBA{R: 0x7d, G: 0xa6, B: 0x80, A: 0xff}) {
		t.Fatalf("ActiveGreen = %v, want semantic green #7da680", ActiveGreen)
	}
	if DangerForeground != (color.RGBA{R: 0xd8, G: 0x84, B: 0x84, A: 0xff}) {
		t.Fatalf("DangerForeground = %v, want #d88484", DangerForeground)
	}
	if WarningForeground != (color.RGBA{R: 0xcc, G: 0xa8, B: 0x6e, A: 0xff}) {
		t.Fatalf("WarningForeground = %v, want #cca86e", WarningForeground)
	}
}
