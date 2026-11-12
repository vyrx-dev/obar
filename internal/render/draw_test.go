package render

import (
	"image"
	"image/color"
	"testing"
)

func TestSetClipRestrictsDrawing(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 8*8*4), W: 8, H: 8, Stride: 32}
	canvas.SetClip(2, 2, 3, 3)
	canvas.FillRect(0, 0, 8, 8, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(2, 2); got != 0xff {
		t.Fatalf("inside clip alpha = %d, want 255", got)
	}
	if got := alphaAt(1, 2); got != 0 {
		t.Fatalf("left of clip alpha = %d, want 0", got)
	}
	if got := alphaAt(5, 5); got != 0 {
		t.Fatalf("right of clip alpha = %d, want 0", got)
	}
	canvas.ClearClip()
	canvas.FillRect(0, 0, 8, 8, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	if got := alphaAt(5, 5); got != 0xff {
		t.Fatalf("after ClearClip alpha = %d, want 255", got)
	}
}

func TestFillCircleIsRoundAndAntiAliased(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 21*21*4), W: 21, H: 21, Stride: 84}
	canvas.FillCircle(10, 10, 7, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(10, 10); got != 0xff {
		t.Fatalf("centre alpha = %d, want 255", got)
	}
	if got := alphaAt(3, 3); got != 0 {
		t.Fatalf("outside corner alpha = %d, want 0", got)
	}
	partial := false
	for y := int32(0); y < 21 && !partial; y++ {
		for x := int32(0); x < 21; x++ {
			if value := alphaAt(x, y); value != 0 && value != 0xff {
				partial = true
				break
			}
		}
	}
	if !partial {
		t.Fatal("circle has no partially covered pixel, want anti-aliasing")
	}
	for _, point := range [][2]int32{{10, 4}, {4, 10}, {16, 10}, {10, 16}} {
		if got := alphaAt(point[0], point[1]); got == 0 {
			t.Errorf("cardinal edge (%d, %d) alpha = 0, want visible", point[0], point[1])
		}
	}
}

func TestFillCapsuleEndsAreRound(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 40*20*4), W: 40, H: 20, Stride: 160}
	canvas.FillCapsule(0, 0, 36, 20, color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff})
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(18, 10); got != 0xff {
		t.Fatalf("centre alpha = %d, want 255", got)
	}
	if got := alphaAt(0, 0); got != 0 {
		t.Fatalf("top-left corner alpha = %d, want 0 for a capsule", got)
	}
}

func TestFillRoundRectLeavesCornersTransparent(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 10*10*4), W: 10, H: 10, Stride: 40}
	fill := color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}
	canvas.FillRoundRect(0, 0, 10, 10, 4, fill)

	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for _, corner := range [][2]int32{{0, 0}, {9, 0}, {0, 9}, {9, 9}} {
		if got := alphaAt(corner[0], corner[1]); got != 0 {
			t.Errorf("corner (%d, %d) alpha = %d, want 0", corner[0], corner[1], got)
		}
	}
	if got := alphaAt(5, 5); got != 0xff {
		t.Errorf("centre alpha = %d, want 255", got)
	}
	if got := alphaAt(0, 5); got != 0xff {
		t.Errorf("left edge alpha = %d, want 255", got)
	}
}

func TestFillRoundRectFallsBackToPlainRect(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 4*4*4), W: 4, H: 4, Stride: 16}
	canvas.FillRoundRect(0, 0, 4, 4, 0, color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff})
	if got := canvas.Pix[3]; got != 0xff {
		t.Fatalf("corner alpha = %d, want 255 for zero radius", got)
	}
}

func TestFillRoundRectCornersKeepTheBarSideSquare(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	fill := color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}
	// A bottom bar: the screen-facing top corners round, the bar side square.
	canvas.FillRoundRectCorners(0, 0, 100, 100, 18, 18, 0, 0, fill)

	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for _, corner := range [][2]int32{{0, 0}, {99, 0}} {
		if got := alphaAt(corner[0], corner[1]); got != 0 {
			t.Errorf("top corner (%d, %d) alpha = %d, want 0", corner[0], corner[1], got)
		}
	}
	for _, corner := range [][2]int32{{0, 99}, {99, 99}, {0, 50}, {99, 50}} {
		if got := alphaAt(corner[0], corner[1]); got != 0xff {
			t.Errorf("bar-side (%d, %d) alpha = %d, want 255", corner[0], corner[1], got)
		}
	}
}

func TestFillRoundRectCornersCanSquareTheTop(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	fill := color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}
	// A top bar: the bar side is the top edge, so the bottom corners round.
	canvas.FillRoundRectCorners(0, 0, 100, 100, 0, 0, 18, 18, fill)

	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for _, corner := range [][2]int32{{0, 0}, {99, 0}} {
		if got := alphaAt(corner[0], corner[1]); got != 0xff {
			t.Errorf("bar-side (%d, %d) alpha = %d, want 255", corner[0], corner[1], got)
		}
	}
	for _, corner := range [][2]int32{{0, 99}, {99, 99}} {
		if got := alphaAt(corner[0], corner[1]); got != 0 {
			t.Errorf("screen corner (%d, %d) alpha = %d, want 0", corner[0], corner[1], got)
		}
	}
}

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

func TestRoundRectCornersAreAntialiased(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 40*40*4), W: 40, H: 40, Stride: 160}
	canvas.FillRoundRectCorners(0, 0, 40, 40, 18, 18, 18, 18, color.RGBA{R: 0xff, A: 0xff})
	partial := 0
	for y := int32(0); y < 40; y++ {
		for x := int32(0); x < 40; x++ {
			if alpha := canvas.Pix[y*canvas.Stride+x*4+3]; alpha > 0 && alpha < 0xff {
				partial++
			}
		}
	}
	if partial < 10 {
		t.Fatalf("antialiased edge pixels = %d, want a smooth corner", partial)
	}
}

func TestRowBackgroundIsClippedToTheRoundedCard(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	background := color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff}
	row := color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	canvas.FillRoundRectCorners(10, 10, 80, 80, 18, 18, 0, 0, background)
	canvas.FillRoundRectSegment(10, 10, 80, 80, 18, 18, 0, 0, 10, 10, 80, 18, row)

	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(10, 10); got != 0 {
		t.Fatalf("outside the rounded corner alpha = %d, want 0", got)
	}
	if got := alphaAt(30, 12); got != 0xff {
		t.Fatalf("row middle alpha = %d, want 255", got)
	}
	if got := alphaAt(12, 12); got == 0xff {
		t.Fatalf("boundary pixel was painted as a hard square (alpha %d)", got)
	}
}
