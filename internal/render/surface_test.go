package render

import (
	"image/color"
	"math"
	"testing"
)

func alphaAt(canvas *Canvas, x, y int32) byte {
	return canvas.Pix[y*canvas.Stride+x*4+3]
}

// TestSurfaceFillKeepsOneAlpha: a row fill over the card must carry the surface
// alpha exactly once, not stack to a near-opaque patch.
func TestSurfaceFillKeepsOneAlpha(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 40*40*4), W: 40, H: 40, Stride: 160}
	canvas.SetSurfaceAlpha(0.8)
	canvas.FillSurfaceRect(0, 0, 40, 40, color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff})
	canvas.FillSurfaceRect(4, 4, 32, 32, color.RGBA{R: 0x26, G: 0x29, B: 0x2d, A: 0xff})

	if got := alphaAt(canvas, 10, 10); got != 204 {
		t.Fatalf("row fill alpha = %d, want 204 (0.8 once)", got)
	}
	if got := alphaAt(canvas, 1, 1); got != 204 {
		t.Fatalf("card alpha = %d, want 204", got)
	}
	// Premultiplied ARGB8888: blue is the lowest channel at alpha 204.
	if got, want := canvas.Pix[(10*40+10)*4+0], byte(uint32(0x2d)*204/255); got != want {
		t.Fatalf("premultiplied blue = %d, want %d", got, want)
	}
}

func TestSurfaceAlphaOpaqueIsTheOldPixel(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 4), W: 1, H: 1, Stride: 4}
	canvas.SetSurfaceAlpha(1)
	canvas.FillSurfaceRect(0, 0, 1, 1, color.RGBA{R: 0x33, G: 0x37, B: 0x3c, A: 0xff})
	want := []byte{0x3c, 0x37, 0x33, 0xff}
	for index := range want {
		if canvas.Pix[index] != want[index] {
			t.Fatalf("opaque surface pixel = %v, want %v", canvas.Pix, want)
		}
	}
}

// TestSurfaceFillKeepsTextOpaque: a glyph drawn over a translucent plate must
// stay fully opaque.
func TestSurfaceFillKeepsTextOpaque(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 20*20*4), W: 20, H: 20, Stride: 80}
	canvas.SetSurfaceAlpha(0.8)
	canvas.FillSurfaceRect(0, 0, 20, 20, color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff})
	canvas.FillRect(5, 5, 2, 2, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff})

	if got := alphaAt(canvas, 5, 5); got != 0xff {
		t.Fatalf("text alpha = %d, want 255", got)
	}
	if got := alphaAt(canvas, 1, 1); got != 204 {
		t.Fatalf("plate alpha = %d, want 204", got)
	}
}

// TestSurfaceRoundRectClipsAndStaysSoft: the card corner clips at the surface
// alpha and still carries a 4x4 antialiased arc with no hard square pixels.
func TestSurfaceRoundRectClipsAndStaysSoft(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 60*60*4), W: 60, H: 60, Stride: 240}
	canvas.SetSurfaceAlpha(0.8)
	canvas.FillSurfaceRoundRectCorners(5, 5, 50, 50, 14, 14, 0, 0,
		color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff})

	if got := alphaAt(canvas, 5, 5); got != 0 {
		t.Fatalf("outside the rounded corner alpha = %d, want 0", got)
	}
	if got := alphaAt(canvas, 30, 30); got != 204 {
		t.Fatalf("card middle alpha = %d, want 204", got)
	}
	if got := alphaAt(canvas, 30, 54); got != 204 {
		t.Fatalf("bar-side edge alpha = %d, want 204 and square", got)
	}
	soft := 0
	for y := int32(5); y < 25; y++ {
		for x := int32(5); x < 25; x++ {
			if value := alphaAt(canvas, x, y); value > 0 && value < 204 {
				soft++
			}
		}
	}
	if soft < 8 {
		t.Fatalf("antialiased corner pixels = %d, want a smooth arc", soft)
	}
	if got := alphaAt(canvas, 5, 54); got != 204 {
		t.Fatalf("square bar-side corner alpha = %d, want 204", got)
	}
}

// TestSurfaceSegmentClipsRowToTheCard keeps a hover fill inside the arc.
func TestSurfaceSegmentClipsRowToTheCard(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 60*60*4), W: 60, H: 60, Stride: 240}
	canvas.SetSurfaceAlpha(0.8)
	card := color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff}
	hover := color.RGBA{R: 0x26, G: 0x29, B: 0x2d, A: 0xff}
	canvas.FillSurfaceRoundRectCorners(5, 5, 50, 50, 14, 14, 0, 0, card)
	canvas.FillSurfaceRoundRectSegment(5, 5, 50, 50, 14, 14, 0, 0, 5, 5, 50, 16, hover)

	if got := alphaAt(canvas, 5, 5); got != 0 {
		t.Fatalf("row painted outside the corner (alpha %d)", got)
	}
	if got := alphaAt(canvas, 30, 10); got != 204 {
		t.Fatalf("hover row alpha = %d, want 204", got)
	}
	if got, want := canvas.Pix[(10*60+30)*4+2], byte(0x26*204/255); got != want {
		t.Fatalf("premultiplied hover red = %#x, want %#x", got, want)
	}
}

// TestRoundedCornersAreAccurateAndSmooth measures a radius-14 card against the
// analytic rounded-rectangle area and rejects a one-pixel staircase: every
// corner row must carry partial coverage, never a hard 0 -> 255 step.
func TestRoundedCornersAreAccurateAndSmooth(t *testing.T) {
	const size, radius = 80, 14
	canvas := &Canvas{Pix: make([]byte, size*size*4), W: size, H: size, Stride: size * 4}
	canvas.FillRoundRectCorners(0, 0, size, size, radius, radius, radius, radius,
		color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})

	ink := 0.0
	for y := int32(0); y < size; y++ {
		for x := int32(0); x < size; x++ {
			ink += float64(alphaAt(canvas, x, y)) / 255
		}
	}
	want := float64(size*size) - float64(radius*radius)*4 + math.Pi*float64(radius*radius)
	if diff := math.Abs(ink - want); diff > want*0.01 {
		t.Fatalf("corner ink = %.1f px, want %.1f (±1%%)", ink, want)
	}

	partial := 0
	for y := int32(0); y < radius; y++ {
		for x := int32(0); x < radius; x++ {
			if value := alphaAt(canvas, x, y); value > 0 && value < 255 {
				partial++
			}
		}
	}
	if partial < int(radius) {
		t.Fatalf("antialiased corner pixels = %d, want a smooth arc", partial)
	}
	// No adjacent pixels along a corner row may jump from empty to solid.
	for y := int32(0); y < radius; y++ {
		for x := int32(0); x < radius; x++ {
			left := alphaAt(canvas, x, y)
			right := alphaAt(canvas, x+1, y)
			if left == 0 && right == 255 {
				t.Fatalf("hard edge at (%d, %d): 0 -> 255", x, y)
			}
		}
	}
}
