package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// TestTightIconProviderGlyphInkGap renders each provider mark followed by the
// account label and measures the real blank columns between the glyph's last
// ink pixel and the label's first one. The Nerd Font marks overhang their
// advance, so an advance-based gap would let the label touch them.
func TestTightIconProviderGlyphInkGap(t *testing.T) {
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m := meterTestMenu(t, nil, 460)
	m.faces = &render.FaceSet{Primary: primary, Fallback: fallback}

	glyphs := []struct {
		name  string
		glyph rune
	}{
		{"code", 0xF121},
		{"openai", 0xEC81},
		{"claude", 0xEC82},
		{"robot", 0xF16A3},
	}
	for _, tc := range glyphs {
		t.Run(tc.name, func(t *testing.T) {
			offset := m.plainIconLabelOffset(Item{TightIcon: true}, m.faces, tc.glyph, 1)
			const width, height = int32(80), int32(40)
			canvas := &render.Canvas{
				Pix:    make([]byte, width*height*4),
				W:      width,
				H:      height,
				Stride: width * 4,
			}
			ink := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
			canvas.DrawString(m.faces, 0, 24, string(tc.glyph), ink)
			canvas.DrawString(m.faces, offset, 24, "M", ink)

			glyphEnd := lastPaintedColumn(canvas, 0, offset)
			if glyphEnd < 0 {
				t.Fatalf("%U drew no ink", tc.glyph)
			}
			labelStart := firstPaintedColumn(canvas, offset, width)
			if labelStart < 0 {
				t.Fatal("the label drew no ink after the glyph")
			}
			gap := labelStart - glyphEnd - 1
			if gap < 6 {
				t.Fatalf("%U ink-to-label gap = %d px, want at least 6", tc.glyph, gap)
			}
			if gap > 20 {
				t.Fatalf("%U ink-to-label gap = %d px, want a tight gap", tc.glyph, gap)
			}
		})
	}
}

func firstPaintedColumn(canvas *render.Canvas, fromX, toX int32) int32 {
	for x := fromX; x < toX; x++ {
		for y := int32(0); y < canvas.H; y++ {
			if canvas.Pix[y*canvas.Stride+x*4+3] != 0 {
				return x
			}
		}
	}
	return -1
}

func lastPaintedColumn(canvas *render.Canvas, fromX, toX int32) int32 {
	for x := toX - 1; x >= fromX; x-- {
		for y := int32(0); y < canvas.H; y++ {
			if canvas.Pix[y*canvas.Stride+x*4+3] != 0 {
				return x
			}
		}
	}
	return -1
}
