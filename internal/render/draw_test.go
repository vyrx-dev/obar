package render

import (
	"image"
	"image/color"
	"testing"
)

func TestGlyphCompositesPausedMediaColour(t *testing.T) {
	const barBackground = 0x12

	tests := []struct {
		name string
		fg   color.RGBA
		want uint8
	}{
		{"playing", color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}, 0xd0},
		{"paused", color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66}, 0x5e},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			canvas := &Canvas{Pix: make([]byte, 4), W: 1, H: 1, Stride: 4}
			canvas.Fill(color.RGBA{R: barBackground, G: barBackground, B: barBackground, A: 0xff})

			mask := image.NewAlpha(image.Rect(0, 0, 1, 1))
			mask.Pix[0] = 0xff
			coverage := &glyph{bounds: image.Rect(0, 0, 1, 1), mask: mask, ok: true}
			canvas.blitGlyph(coverage, 0, 0, test.fg)

			got := color.RGBA{R: canvas.Pix[2], G: canvas.Pix[1], B: canvas.Pix[0], A: canvas.Pix[3]}
			want := color.RGBA{R: test.want, G: test.want, B: test.want, A: 0xff}
			if got != want {
				t.Fatalf("composited pixel = %v, want %v", got, want)
			}
		})
	}
}
