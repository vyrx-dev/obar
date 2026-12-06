package modules

import (
	"image/color"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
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

func TestCompactMediaLabelUsesTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	const full = "kensuke ushio • in the pool"
	const title = "in the pool"

	if mediaCompactIcon != '\uF025' {
		t.Fatalf("mediaCompactIcon = %U, want the headphones U+F025", mediaCompactIcon)
	}
	if !faces.HasIcon(mediaCompactIcon) {
		t.Fatalf("the 13 px icon face has no %U headphones glyph", mediaCompactIcon)
	}

	if got := MediaLabel(faces, 1920, 50, 1400, 1, full, title, false); got != full {
		t.Fatalf("normal MediaLabel() = %q, want the full label", got)
	}
	label := MediaLabel(faces, 1920, 50, 1400, 1, full, title, true)
	if label != title {
		t.Fatalf("compact MediaLabel() = %q, want %q", label, title)
	}

	ink := iconInkWidth(t, faces, mediaCompactIcon)
	want := ink + iconValueGap + int32(faces.MeasureStringBold(title))
	if got := MediaTextWidth(faces, 1, label, true); got != want {
		t.Fatalf("compact MediaTextWidth() = %d, want %d", got, want)
	}

	canvas := newIconCanvas()
	const x = int32(700)
	if got := DrawMediaText(canvas, faces, 1, x, label, false, true); got != want {
		t.Fatalf("DrawMediaText() = %d, want %d", got, want)
	}
	iconMinX, _, iconMaxX, _, ok := inkBounds(canvas, x, x+ink)
	if !ok {
		t.Fatal("the compact label drew no headphones")
	}
	if iconMinX != x {
		t.Fatalf("headphones ink starts at %d, want %d", iconMinX, x)
	}
	titleMinX, _, _, _, ok := inkBounds(canvas, x+ink+iconValueGap, x+want)
	if !ok {
		t.Fatal("the compact label drew no title")
	}
	if gap := titleMinX - iconMaxX - 1; gap < iconValueGap || gap > iconValueGap+2 {
		t.Fatalf("headphones to title ink gap = %d px, want %d", gap, iconValueGap)
	}
}

func TestCompactMediaCapsTheTitleAt32Runes(t *testing.T) {
	faces := iconFaces(t)
	// A wide bar leaves the width ellipsis out of the way, so only the 32-rune
	// cap can shorten the title.
	const barWidth, workspaceRight, rightChainLeft = 4000, 50, 3900

	exact := strings.Repeat("a", mediaCompactTitleRunes)
	if got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, "artist • "+exact, exact, true); got != exact {
		t.Fatalf("compact label at the cap = %q, want it unchanged", got)
	}

	long := strings.Repeat("b", mediaCompactTitleRunes+1)
	got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, "artist • "+long, long, true)
	if runes := []rune(got); len(runes) != mediaCompactTitleRunes {
		t.Fatalf("compact label length = %d runes, want %d", len(runes), mediaCompactTitleRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("compact label = %q, want an ellipsis", got)
	}
	if got != strings.Repeat("b", mediaCompactTitleRunes-1)+"…" {
		t.Fatalf("compact label = %q, want the first 31 runes and an ellipsis", got)
	}

	// The full label keeps its own 55-rune cap and is not rune-capped here.
	full := strings.Repeat("c", 55)
	if got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, full, "title", false); got != full {
		t.Fatalf("normal 55-rune label = %q, want it unchanged", got)
	}
}

func TestCompactMediaEllipsisReservesTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	title := strings.Repeat("wide ", 40)
	const half = int32(426) // (1920/2) - (50 + 14)

	label := MediaLabel(faces, 1920, 50, 1400, 1, "artist • "+title, title, true)
	if !strings.HasSuffix(label, "…") {
		t.Fatalf("compact MediaLabel() = %q, want an ellipsis", label)
	}
	if width, budget := MediaTextWidth(faces, 1, label, true), 2*half; width > budget {
		t.Fatalf("compact label width = %d, want at most %d", width, budget)
	}
	if width := MediaTextWidth(faces, 1, title, true); width <= 2*half {
		t.Fatalf("the test title (%d px) fits the %d px budget without an ellipsis", width, 2*half)
	}
}

func TestCompactMediaKeepsThePausedTint(t *testing.T) {
	faces := iconFaces(t)
	// The paused tone is the media foreground at 0.4 alpha composited over the
	// bar background.
	pausedComposite := func() color.RGBA {
		foreground, background := theme.MediaPausedForeground, theme.BarBackground
		blend := func(source, base uint8) uint8 {
			return uint8((uint32(source)*uint32(foreground.A) + uint32(base)*(255-uint32(foreground.A))) / 255)
		}
		return color.RGBA{R: blend(foreground.R, background.R), G: blend(foreground.G, background.G), B: blend(foreground.B, background.B), A: 0xff}
	}()

	paused := newIconCanvas()
	width := DrawMediaText(paused, faces, 1, 700, "in the pool", true, true)
	if !hasInkColor(paused, 700, 700+width, pausedComposite) {
		t.Fatal("compact paused label did not draw the paused tone")
	}

	playing := newIconCanvas()
	DrawMediaText(playing, faces, 1, 700, "in the pool", false, true)
	if !hasInkColor(playing, 700, 700+width, theme.MediaForeground) {
		t.Fatal("compact playing label did not draw the normal tone")
	}
}

func TestCompactMediaFallsBackWithoutTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	const full = "kensuke ushio • in the pool"

	label := MediaLabel(textFaces, 1920, 50, 1400, 1, full, "in the pool", true)
	if label != full {
		t.Fatalf("compact MediaLabel() = %q, want the full text label", label)
	}
	want := int32(faces.MeasureStringBold(full))
	if got := MediaTextWidth(textFaces, 1, label, true); got != want {
		t.Fatalf("fallback MediaTextWidth() = %d, want %d", got, want)
	}
	canvas := newIconCanvas()
	if got := DrawMediaText(canvas, textFaces, 1, 700, label, false, true); got != want {
		t.Fatalf("fallback DrawMediaText() = %d, want %d", got, want)
	}
}

func TestCompactMediaWithoutATitleKeepsTheFullLabel(t *testing.T) {
	faces := iconFaces(t)
	const full = "artist only"
	if got := MediaLabel(faces, 1920, 50, 1400, 1, full, "", true); got != full {
		t.Fatalf("compact MediaLabel() = %q, want %q", got, full)
	}
}

func TestMediaForeground(t *testing.T) {
	playing := theme.MediaForeground
	paused := theme.MediaPausedForeground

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
