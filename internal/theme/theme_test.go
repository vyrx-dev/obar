package theme

import (
	"image/color"
	"testing"
)

// TestSurfacePalette pins the shared Graphite tokens. A card that invents its
// own surface, border or critical colour is a bug, so the values live here once.
func TestSurfacePalette(t *testing.T) {
	tests := []struct {
		name string
		got  color.RGBA
		want color.RGBA
	}{
		{"bar plate", BarBackground, color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff}},
		{"card surface", MenuBackground, BarBackground},
		{"elevated", MenuElevatedSurface, color.RGBA{R: 0x22, G: 0x24, B: 0x28, A: 0xff}},
		{"border", MenuDivider, color.RGBA{R: 0x33, G: 0x37, B: 0x3c, A: 0xff}},
		{"primary", MenuForeground, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}},
		{"secondary", MenuSecondaryForeground, color.RGBA{R: 0x9d, G: 0xa0, B: 0xa4, A: 0xff}},
		{"hover", MenuHoverBackground, color.RGBA{R: 0x26, G: 0x29, B: 0x2d, A: 0xff}},
		{"selected", MenuSelectedBackground, WorkspaceActiveBackground},
		{"menu critical", MenuCriticalForeground, color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}},
		{"cpu critical", CPUCriticalForeground, MenuCriticalForeground},
		{"nix critical", NixUpdateCriticalForeground, MenuCriticalForeground},
		{"network disconnected", NetworkDisconnectedForeground, MenuCriticalForeground},
		{"recording", RecordingForeground, MenuCriticalForeground},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("%s = %v, want %v", test.name, test.got, test.want)
			}
		})
	}
}

// TestSurfaceTokens pins one radius, padding and row rhythm for every card, so
// a per-menu one-off is a test failure instead of a style.
func TestSurfaceTokens(t *testing.T) {
	if MenuCornerRadius != 4 {
		t.Fatalf("outer radius = %d, want the shared small 4 px", MenuCornerRadius)
	}
	if MenuFieldHeight != 36 || MenuSliderTrackHeight != 6 {
		t.Fatalf("field/slider = %d/%d, want 36/6", MenuFieldHeight, MenuSliderTrackHeight)
	}
	if MenuPadding != 12 || MenuTextIndent != 12 || MenuSectionGap != 10 {
		t.Fatalf("padding = %d/%d/%d, want 12/12/10", MenuPadding, MenuTextIndent, MenuSectionGap)
	}
	if MenuRowHeight != 36 || MenuDetailRowHeight != 64 || MenuTitleHeight != 48 ||
		VolumePickerRowHeight != 40 {
		t.Fatalf("rows = %d/%d/%d/%d, want 36/64/48/40",
			MenuRowHeight, MenuDetailRowHeight, MenuTitleHeight, VolumePickerRowHeight)
	}
	if MenuIconColumn != 20 || MenuIconGap != 10 {
		t.Fatalf("icon column = %d/%d, want 20/10", MenuIconColumn, MenuIconGap)
	}
	if MenuBackRowHeight != 32 || MenuSectionHeight != 24 {
		t.Fatalf("back/section = %d/%d, want 32/24", MenuBackRowHeight, MenuSectionHeight)
	}
}

// TestSurfaceAlphaSteps pins the two tones and the gesture window.
func TestSurfaceAlphaSteps(t *testing.T) {
	if SurfaceAlphaOpaque != 1.0 || SurfaceAlphaSoft != 0.8 {
		t.Fatalf("alpha tones = %.2f/%.2f, want 1.0/0.8", SurfaceAlphaOpaque, SurfaceAlphaSoft)
	}
	if SurfaceDoubleClickWindow.Milliseconds() != 300 || SurfaceDoubleClickSlop != 6 {
		t.Fatalf("gesture = %v/%d px, want 300ms/6px", SurfaceDoubleClickWindow, SurfaceDoubleClickSlop)
	}
}
