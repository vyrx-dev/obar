package modules

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestGitHubGlyphIsVerified(t *testing.T) {
	if githubIcon != '\U0000F09B' {
		t.Fatalf("GitHub glyph = %U, want the Font Awesome mark U+F09B", githubIcon)
	}
	faces := iconFaces(t)
	if !faces.HasIcon(githubIcon) {
		t.Fatalf("the 13 px icon face has no %U glyph", githubIcon)
	}
}

func TestGitHubModuleDrawsTheGlyphAndCount(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	const nextLeft int32 = 1900
	left, right := DrawGitHub(canvas, faces, 1, nextLeft, 3, true, true)

	inkWidth := iconInkWidth(t, faces, githubIcon)
	valueWidth := int32(faces.MeasureStringBold("3"))
	wantWidth := inkWidth + iconValueGap + valueWidth
	if width := right - left; width != wantWidth {
		t.Fatalf("GitHub width = %d, want %d", right-left, wantWidth)
	}
	if right+theme.ModuleTextGap != nextLeft {
		t.Fatalf("GitHub right edge = %d, want %d", right, nextLeft-theme.ModuleTextGap)
	}
	if !hasInkColor(canvas, left, left+inkWidth, theme.ModuleForeground) {
		t.Fatal("GitHub glyph is not in the normal module colour")
	}
	if !hasInkColor(canvas, left+inkWidth+iconValueGap, right, theme.ModuleForeground) {
		t.Fatal("GitHub value is not in the normal module colour")
	}
}

func TestGitHubZeroIsDim(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawGitHub(canvas, faces, 1, 1900, 0, true, true)
	if !hasInkColor(canvas, left, right, theme.GitHubZeroForeground) {
		t.Fatal("a zero count is not dim")
	}
	if hasInkColor(canvas, left, right, theme.ModuleForeground) {
		t.Fatal("a zero count drew in the normal tone")
	}
}

func TestGitHubPlaceholderAndHiddenState(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawGitHub(canvas, faces, 1, 1900, 0, false, true)
	wantWidth := int32(faces.MeasureStringBold("gh --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("placeholder width = %d, want %d", width, wantWidth)
	}
	if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
		t.Fatal("the pre-read `gh --` placeholder is not drawn")
	}

	canvas = newIconCanvas()
	hiddenLeft, hiddenRight := DrawGitHub(canvas, faces, 1, 1900, 4, true, false)
	if hiddenLeft != 1900 || hiddenRight != 1900 {
		t.Fatalf("hidden module = %d..%d, want no ink", hiddenLeft, hiddenRight)
	}
	if minX, _, _, _, ok := inkBounds(canvas, 0, canvas.W); ok {
		t.Fatalf("hidden module drew at x=%d", minX)
	}
}
