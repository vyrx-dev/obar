package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestEllipsize(t *testing.T) {
	// Every rune, including the ellipsis, is ten pixels wide.
	measure := func(text string) int { return len([]rune(text)) * 10 }

	tests := []struct {
		name     string
		text     string
		maxWidth int
		want     string
	}{
		{"fits", "abc", 40, "abc"},
		{"fits exactly", "ab", 20, "ab"},
		{"truncates and reserves the ellipsis", "abcdef", 40, "abc…"},
		{"never splits a multi-byte rune", "aé😀z", 30, "aé…"},
		{"no room for a glyph", "abc", 15, ""},
		{"no room for the ellipsis", "abc", 10, ""},
		{"empty label", "", 100, ""},
		{"zero width", "abc", 0, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ellipsize(measure, test.text, test.maxWidth); got != test.want {
				t.Fatalf("ellipsize(%q, %d) = %q, want %q", test.text, test.maxWidth, got, test.want)
			}
		})
	}
}

func TestMediaHalfWidth(t *testing.T) {
	tests := []struct {
		name           string
		barWidth       int32
		workspaceRight int32
		rightChainLeft int32
		gap            int32
		want           int32
	}{
		{"right chain limits", 1920, 50, 1400, 14, 426},
		{"workspaces limit", 1920, 900, 1400, 14, 46},
		{"right chain close to centre", 1920, 50, 1000, 14, 26},
		{"no room", 1920, 50, 900, 14, 0},
		{"workspaces reach the centre", 1920, 960, 1400, 14, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mediaHalfWidth(test.barWidth, test.workspaceRight, test.rightChainLeft, test.gap); got != test.want {
				t.Fatalf("mediaHalfWidth() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestMediaForeground(t *testing.T) {
	playing := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	paused := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66}

	if got := mediaForeground(false); got != playing {
		t.Errorf("mediaForeground(false) = %v, want %v", got, playing)
	}
	if got := mediaForeground(true); got != paused {
		t.Errorf("mediaForeground(true) = %v, want %v", got, paused)
	}
	if theme.MediaForeground != playing {
		t.Errorf("theme.MediaForeground = %v, want %v", theme.MediaForeground, playing)
	}
	if theme.MediaPausedForeground != paused {
		t.Errorf("theme.MediaPausedForeground = %v, want %v", theme.MediaPausedForeground, paused)
	}
}
