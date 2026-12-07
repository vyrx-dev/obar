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

func TestMediaModesUseTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	const full = "kensuke ushio • in the pool"
	const title = "in the pool"

	if mediaIcon != '\uF025' {
		t.Fatalf("mediaIcon = %U, want the headphones U+F025", mediaIcon)
	}
	if !faces.HasIcon(mediaIcon) {
		t.Fatalf("the 13 px icon face has no %U headphones glyph", mediaIcon)
	}
	if mediaIconOnlyLabel != string(mediaIcon) {
		t.Fatalf("mediaIconOnlyLabel = %q, want the headphones glyph", mediaIconOnlyLabel)
	}

	// Normal mode is `headphones title`.
	if got := MediaLabel(faces, 1920, 50, 1400, 1, full, title, false); got != title {
		t.Fatalf("normal MediaLabel() = %q, want the title", got)
	}
	// Compact mode is the headphones alone.
	label := MediaLabel(faces, 1920, 50, 1400, 1, full, title, true)
	if label != mediaIconOnlyLabel {
		t.Fatalf("compact MediaLabel() = %q, want the icon-only label", label)
	}

	ink := iconInkWidth(t, faces, mediaIcon)
	wantNormal := ink + iconValueGap + int32(faces.MeasureStringBold(title))
	if got := MediaTextWidth(faces, 1, title); got != wantNormal {
		t.Fatalf("normal MediaTextWidth() = %d, want %d", got, wantNormal)
	}
	if got := MediaTextWidth(faces, 1, label); got != ink {
		t.Fatalf("compact MediaTextWidth() = %d, want the icon ink %d", got, ink)
	}

	// Drawing normal mode puts the headphones first and the title after them.
	normal := newIconCanvas()
	const x = int32(700)
	if got := DrawMediaText(normal, faces, 1, x, title, false); got != wantNormal {
		t.Fatalf("normal DrawMediaText() = %d, want %d", got, wantNormal)
	}
	iconMinX, _, iconMaxX, _, ok := inkBounds(normal, x, x+ink)
	if !ok {
		t.Fatal("the normal label drew no headphones")
	}
	if iconMinX != x {
		t.Fatalf("headphones ink starts at %d, want %d", iconMinX, x)
	}
	titleMinX, _, _, _, ok := inkBounds(normal, x+ink+iconValueGap, x+wantNormal)
	if !ok {
		t.Fatal("the normal label drew no title")
	}
	if gap := titleMinX - iconMaxX - 1; gap < iconValueGap || gap > iconValueGap+2 {
		t.Fatalf("headphones to title ink gap = %d px, want %d", gap, iconValueGap)
	}

	// Drawing compact mode draws the headphones and nothing after them.
	compact := newIconCanvas()
	if got := DrawMediaText(compact, faces, 1, x, label, false); got != ink {
		t.Fatalf("compact DrawMediaText() = %d, want %d", got, ink)
	}
	if _, _, _, _, ok := inkBounds(compact, x, x+ink); !ok {
		t.Fatal("the compact label drew no headphones")
	}
	if _, _, _, _, ok := inkBounds(compact, x+ink, x+ink+80); ok {
		t.Fatal("the compact label drew ink after the headphones")
	}
}

func TestMediaTitleCapsAt32Runes(t *testing.T) {
	faces := iconFaces(t)
	// A wide bar leaves the width ellipsis out of the way, so only the 32-rune
	// cap can shorten the title.
	const barWidth, workspaceRight, rightChainLeft = 4000, 50, 3900

	exact := strings.Repeat("a", mediaTitleRunes)
	if got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, "artist • "+exact, exact, false); got != exact {
		t.Fatalf("label at the cap = %q, want it unchanged", got)
	}

	long := strings.Repeat("b", mediaTitleRunes+1)
	got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, "artist • "+long, long, false)
	if runes := []rune(got); len(runes) != mediaTitleRunes {
		t.Fatalf("label length = %d runes, want %d", len(runes), mediaTitleRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("label = %q, want an ellipsis", got)
	}
	if got != strings.Repeat("b", mediaTitleRunes-1)+"…" {
		t.Fatalf("label = %q, want the first 31 runes and an ellipsis", got)
	}

	// Compact mode ignores the title entirely, however long it is.
	if got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, "artist • "+long, long, true); got != mediaIconOnlyLabel {
		t.Fatalf("compact label = %q, want the icon-only label", got)
	}

	// The full label fallback keeps its own 55-rune cap and is not rune-capped
	// here, so a player without a title still reads naturally.
	full := strings.Repeat("c", 55)
	if got := MediaLabel(faces, barWidth, workspaceRight, rightChainLeft, 1, full, "", false); got != full {
		t.Fatalf("normal 55-rune label = %q, want it unchanged", got)
	}
}

func TestMediaEllipsisReservesTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	title := strings.Repeat("wide ", 40)
	const half = int32(426) // (1920/2) - (50 + 14)

	label := MediaLabel(faces, 1920, 50, 1400, 1, "artist • "+title, title, false)
	if !strings.HasSuffix(label, "…") {
		t.Fatalf("MediaLabel() = %q, want an ellipsis", label)
	}
	if width, budget := MediaTextWidth(faces, 1, label), 2*half; width > budget {
		t.Fatalf("label width = %d, want at most %d", width, budget)
	}
	if width := int32(faces.MeasureStringBold(title)); width <= 2*half {
		t.Fatalf("the test title (%d px) fits the %d px budget without an ellipsis", width, 2*half)
	}

	// Compact mode fits as long as the headphones themselves have room.
	compact := MediaLabel(faces, 1920, 50, 1400, 1, "artist • "+title, title, true)
	if compact != mediaIconOnlyLabel {
		t.Fatalf("compact label = %q, want the icon-only label", compact)
	}
	if MediaTextWidth(faces, 1, compact) > 2*half {
		t.Fatal("the compact icon is wider than the free centre")
	}
}

func TestMediaKeepsThePausedTint(t *testing.T) {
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

	for _, compact := range []bool{false, true} {
		caseName := "normal"
		label := "in the pool"
		if compact {
			caseName = "compact"
			label = mediaIconOnlyLabel
		}

		paused := newIconCanvas()
		width := DrawMediaText(paused, faces, 1, 700, label, true)
		if !hasInkColor(paused, 700, 700+width, pausedComposite) {
			t.Fatalf("%s paused label did not draw the paused tone", caseName)
		}

		playing := newIconCanvas()
		DrawMediaText(playing, faces, 1, 700, label, false)
		if !hasInkColor(playing, 700, 700+width, theme.MediaForeground) {
			t.Fatalf("%s playing label did not draw the normal tone", caseName)
		}
	}
}

func TestMediaFallsBackToTextWithoutTheHeadphones(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	const full = "kensuke ushio • in the pool"

	for _, compact := range []bool{false, true} {
		label := MediaLabel(textFaces, 1920, 50, 1400, 1, full, "in the pool", compact)
		if label != full {
			t.Fatalf("compact=%v MediaLabel() = %q, want the full text label", compact, label)
		}
		want := int32(faces.MeasureStringBold(full))
		if got := MediaTextWidth(textFaces, 1, label); got != want {
			t.Fatalf("compact=%v MediaTextWidth() = %d, want %d", compact, got, want)
		}
		canvas := newIconCanvas()
		if got := DrawMediaText(canvas, textFaces, 1, 700, label, false); got != want {
			t.Fatalf("compact=%v DrawMediaText() = %d, want %d", compact, got, want)
		}
	}
}

func TestMediaWithoutATitleKeepsTheFullLabel(t *testing.T) {
	faces := iconFaces(t)
	const full = "artist only"
	if got := MediaLabel(faces, 1920, 50, 1400, 1, full, "", false); got != full {
		t.Fatalf("MediaLabel() = %q, want %q", got, full)
	}
	if got := MediaLabel(faces, 1920, 50, 1400, 1, full, "", true); got != mediaIconOnlyLabel {
		t.Fatalf("compact MediaLabel() = %q, want the icon-only label", got)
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
