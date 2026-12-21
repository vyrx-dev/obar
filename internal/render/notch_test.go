package render

import (
	"image/color"
	"testing"
)

func TestFillAndStrokeAttachedNotchGeometryAndSymmetry(t *testing.T) {
	const (
		w, h   = int32(200), int32(48)
		bodyX  = int32(40)
		bodyW  = int32(120)
		bodyH  = int32(34)
		earR   = int32(12)
		botR   = int32(16)
		stroke = int32(1)
	)
	pix := make([]byte, int(w*h*4))
	c := &Canvas{Pix: pix, W: w, H: h, Stride: w * 4}
	fill := color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	border := color.RGBA{R: 0x80, G: 0xa0, B: 0x80, A: 0xff}

	c.FillAndStrokeAttachedNotch(bodyX, 0, bodyW, bodyH, earR, botR, stroke, fill, border)

	at := func(px, py int32) color.RGBA {
		off := int(py)*int(c.Stride) + int(px)*4
		return color.RGBA{B: pix[off+0], G: pix[off+1], R: pix[off+2], A: pix[off+3]}
	}

	// Top edge inside the body has fill (NO top border).
	if got := at(bodyX+bodyW/2, 0); got != fill {
		t.Fatalf("top center pixel = %+v, want pure fill %+v (no top border)", got, fill)
	}
	// Concave ear corner right beside top edge is filled.
	if got := at(bodyX-2, 0); got != fill {
		t.Fatalf("top ear interior pixel = %+v, want fill %+v", got, fill)
	}
	// Pixel deep inside the concave cutout outside the ear stays fully transparent.
	if got := at(bodyX-earR, earR-1); got.A != 0 {
		t.Fatalf("concave cutout pixel = %+v, want transparent", got)
	}
	// Straight left vertical wall has stroke on outer pixel and fill immediately inside.
	midY := earR + 2
	if got := at(bodyX, midY); got != border {
		t.Fatalf("left vertical wall pixel = %+v, want border %+v", got, border)
	}
	if got := at(bodyX+1, midY); got != fill {
		t.Fatalf("left interior pixel = %+v, want fill %+v", got, fill)
	}
	// Bottom center edge has border; pixel below body is transparent.
	if got := at(bodyX+bodyW/2, bodyH-1); got != border {
		t.Fatalf("bottom center pixel = %+v, want border %+v", got, border)
	}
	if got := at(bodyX+bodyW/2, bodyH); got.A != 0 {
		t.Fatalf("below notch pixel = %+v, want transparent", got)
	}
	// Horizontal symmetry across the entire canvas.
	for py := int32(0); py < h; py++ {
		for px := int32(0); px < w/2; px++ {
			left := at(px, py)
			right := at(w-1-px, py)
			if left != right {
				t.Fatalf("asymmetry at (%d,%d) vs (%d,%d): %+v != %+v", px, py, w-1-px, py, left, right)
			}
		}
	}
}

func TestFillAndStrokeAttachedNotchTranslucentNoDoubleBlend(t *testing.T) {
	const (
		w, h  = int32(200), int32(48)
		bodyX = int32(40)
		bodyW = int32(120)
		bodyH = int32(34)
	)
	pix := make([]byte, int(w*h*4))
	c := &Canvas{Pix: pix, W: w, H: h, Stride: w * 4}
	fill := color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 0xcc}

	// Translucent fill with no stroke must have uniform alpha across the ear-body seam.
	c.FillAndStrokeAttachedNotch(bodyX, 0, bodyW, bodyH, 12, 16, 0, fill, color.RGBA{})

	atAlpha := func(px, py int32) uint8 {
		return pix[int(py)*int(c.Stride)+int(px)*4+3]
	}
	want := fill.A
	for px := bodyX - 3; px <= bodyX+3; px++ {
		if got := atAlpha(px, 0); got != want {
			t.Fatalf("seam alpha at (%d,0) = %d, want %d (double-blend seam detected)", px, got, want)
		}
	}
}

func TestFillAndStrokeAttachedNotchEdgeClamping(t *testing.T) {
	pix := make([]byte, 64*64*4)
	c := &Canvas{Pix: pix, W: 64, H: 64, Stride: 64 * 4}
	fill := color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	stroke := color.RGBA{R: 0x60, G: 0x60, B: 0x60, A: 0xff}

	// Oversized radii, oversized stroke, and zero dimensions must not panic.
	c.FillAndStrokeAttachedNotch(10, 0, 20, 12, 99, 99, 1, fill, stroke)
	c.FillAndStrokeAttachedNotch(10, 0, 4, 4, 8, 8, 10, fill, stroke)
	c.FillAndStrokeAttachedNotch(10, 0, 0, 10, 4, 4, 1, fill, stroke)
	c.FillAndStrokeAttachedNotch(10, 0, 10, 0, 4, 4, 1, fill, stroke)
}
