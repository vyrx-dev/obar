package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func drawIconButton(t *testing.T, active, hovered bool, icon rune) *render.Canvas {
	t.Helper()
	large, err := render.LoadFace(theme.NerdFontPattern, 16)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m := &Menu{faces: &render.FaceSet{Large: large}}
	const size = int32(28)
	canvas := &render.Canvas{Pix: make([]byte, size*size*4), W: size, H: size, Stride: size * 4}
	canvas.Fill(theme.MenuBackground)
	m.drawHeaderIconButton(canvas, icon, 0, 0, size, 1, false, active, hovered, false,
		func(c color.RGBA) color.RGBA { return c })
	return canvas
}

func canvasPixel(canvas *render.Canvas, x, y int32) color.RGBA {
	offset := y*canvas.Stride + x*4
	return color.RGBA{R: canvas.Pix[offset+2], G: canvas.Pix[offset+1], B: canvas.Pix[offset], A: canvas.Pix[offset+3]}
}

func canvasHasColour(canvas *render.Canvas, want color.RGBA) bool {
	for y := int32(0); y < canvas.H; y++ {
		for x := int32(0); x < canvas.W; x++ {
			if canvasPixel(canvas, x, y) == want {
				return true
			}
		}
	}
	return false
}

// TestActiveHeaderIconHasNoBackgroundBox pins the DND bell's colour-only active
// state: no opaque fill box at rest, but the glyph still turns amber.
func TestActiveHeaderIconHasNoBackgroundBox(t *testing.T) {
	const bell rune = '\U000F009A'
	canvas := drawIconButton(t, true, false, bell)
	if got := canvasPixel(canvas, 0, 0); got != theme.MenuBackground {
		t.Fatalf("active header button corner = %+v, want the card background with no fill", got)
	}
	if !canvasHasColour(canvas, theme.WarningForeground) {
		t.Fatal("active DND bell did not draw in WarningForeground")
	}
}

// TestHoveredHeaderIconStillFills keeps the hover affordance for the same
// colour-only active state.
func TestHoveredHeaderIconStillFills(t *testing.T) {
	const bell rune = '\U000F009A'
	canvas := drawIconButton(t, true, true, bell)
	if got := canvasPixel(canvas, 0, 0); got != theme.MenuHoverBackground {
		t.Fatalf("hovered header button corner = %+v, want the hover fill", got)
	}
	if !canvasHasColour(canvas, theme.WarningForeground) {
		t.Fatal("hovered active DND bell did not stay amber")
	}
}

// TestHeaderGlyphCenteringIsStable compares the ink centre of the bell and the
// bell-off glyph. They must land on the same X inside the 28 px button even
// though their advances differ.
func TestHeaderGlyphCenteringIsStable(t *testing.T) {
	centre := func(icon rune) float64 {
		canvas := drawIconButton(t, true, false, icon)
		minX, maxX := int32(-1), int32(-1)
		for y := int32(0); y < canvas.H; y++ {
			for x := int32(0); x < canvas.W; x++ {
				if canvasPixel(canvas, x, y).A == 0 || canvasPixel(canvas, x, y) == theme.MenuBackground {
					continue
				}
				if minX == -1 || x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
		if minX == -1 {
			t.Fatalf("glyph %U drew no ink", icon)
		}
		return float64(minX+maxX+1) / 2
	}
	bell := centre('\U000F009A')
	bellOff := centre('\U000F009B')
	if diff := bell - bellOff; diff < -1 || diff > 1 {
		t.Fatalf("glyph ink centres differ: bell %.1f, bell-off %.1f", bell, bellOff)
	}
	if bell < 13 || bell > 15 {
		t.Fatalf("bell ink centre = %.1f, want the 28 px button centre (14)", bell)
	}
}
