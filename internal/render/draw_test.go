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

// maxAlpha returns the largest alpha anywhere on the canvas.
func maxAlpha(canvas *Canvas) byte {
	largest := byte(0)
	for offset := 3; offset < len(canvas.Pix); offset += 4 {
		if canvas.Pix[offset] > largest {
			largest = canvas.Pix[offset]
		}
	}
	return largest
}

// TestFillRoundRectTranslucentNeverDoubleBlends pins the corner band: the solid
// middle, the left sample band and the right sample band must not share a pixel,
// or a 0.85 capsule would stack its own alpha at the curved rows.
func TestFillRoundRectTranslucentNeverDoubleBlends(t *testing.T) {
	width, height := int32(240), int32(48)
	canvas := &Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	const alpha = 217
	canvas.FillRoundRect(0, 0, width, height, 6, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: alpha})
	if got := maxAlpha(canvas); got > alpha {
		t.Fatalf("max alpha = %d, want at most the source alpha %d", got, alpha)
	}
}

// TestFillCapsuleTranslucentNeverDoubleBlends pins the ends: the stadium is one
// rounded rectangle now, so the middle rect and the two circles cannot stack.
func TestFillCapsuleTranslucentNeverDoubleBlends(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 40*20*4), W: 40, H: 20, Stride: 160}
	const alpha = 217
	canvas.FillCapsule(0, 0, 36, 20, color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: alpha})
	if got := maxAlpha(canvas); got > alpha {
		t.Fatalf("max alpha = %d, want at most the source alpha %d", got, alpha)
	}
	if got := canvas.Pix[10*canvas.Stride+18*4+3]; got != alpha {
		t.Fatalf("capsule centre alpha = %d, want %d", got, alpha)
	}
}

// TestFillRectTranslucentKeepsTheCarry pins the combined-divide blend: 0.4 of
// #d0d0d0 over #121212 is #5e5e5e, not the #5d5d5d a split floor produces.
func TestFillRectTranslucentKeepsTheCarry(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 4), W: 1, H: 1, Stride: 4}
	canvas.Fill(color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff})
	canvas.FillRect(0, 0, 1, 1, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66})
	got := color.RGBA{R: canvas.Pix[2], G: canvas.Pix[1], B: canvas.Pix[0], A: canvas.Pix[3]}
	want := color.RGBA{R: 0x5e, G: 0x5e, B: 0x5e, A: 0xff}
	if got != want {
		t.Fatalf("translucent rect = %v, want %v", got, want)
	}
}

func TestStrokeRoundRectCornersKeepsTheOutsideAndTheInteriorEmpty(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	stroke := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	canvas.StrokeRoundRectCorners(10, 10, 80, 80, 18, 18, 18, 18, 2, stroke)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }

	for _, corner := range [][2]int32{{0, 0}, {99, 0}, {0, 99}, {99, 99}, {10, 10}, {89, 10}} {
		if got := alphaAt(corner[0], corner[1]); got != 0 {
			t.Errorf("outside (%d, %d) alpha = %d, want 0", corner[0], corner[1], got)
		}
	}
	// The interior of the ring stays clear: the hole's first pixel is at 12,12.
	for _, point := range [][2]int32{{50, 50}, {20, 20}, {12, 50}, {50, 12}} {
		if got := alphaAt(point[0], point[1]); got != 0 {
			t.Errorf("interior (%d, %d) alpha = %d, want 0", point[0], point[1], got)
		}
	}
}

func TestStrokeRoundRectCornersHasExactStrokeWidthOnStraightEdges(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	stroke := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	canvas.StrokeRoundRectCorners(10, 10, 80, 80, 18, 18, 18, 18, 3, stroke)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }

	for _, y := range []int32{10, 11, 12} {
		if got := alphaAt(50, y); got != 0xff {
			t.Errorf("top stroke row %d alpha = %d, want 255", y, got)
		}
	}
	if got := alphaAt(50, 13); got != 0 {
		t.Errorf("first row past the top stroke alpha = %d, want 0", got)
	}
	for _, x := range []int32{10, 11, 12} {
		if got := alphaAt(x, 50); got != 0xff {
			t.Errorf("left stroke column %d alpha = %d, want 255", x, got)
		}
	}
	if got := alphaAt(13, 50); got != 0 {
		t.Errorf("first column past the left stroke alpha = %d, want 0", got)
	}
	for _, y := range []int32{87, 88, 89} {
		if got := alphaAt(50, y); got != 0xff {
			t.Errorf("bottom stroke row %d alpha = %d, want 255", y, got)
		}
	}
	if got := alphaAt(86, 50); got != 0 {
		t.Errorf("first row past the bottom stroke alpha = %d, want 0", got)
	}
	for _, x := range []int32{87, 88, 89} {
		if got := alphaAt(x, 50); got != 0xff {
			t.Errorf("right stroke column %d alpha = %d, want 255", x, got)
		}
	}
}

func TestStrokeRoundRectCornersAntialiasesTheCorners(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	stroke := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	canvas.StrokeRoundRectCorners(10, 10, 80, 80, 18, 18, 18, 18, 2, stroke)

	partial := 0
	for y := int32(10); y < 30; y++ {
		for x := int32(10); x < 30; x++ {
			alpha := canvas.Pix[y*canvas.Stride+x*4+3]
			if alpha > 0 && alpha < 0xff {
				partial++
			}
		}
	}
	if partial < 4 {
		t.Fatalf("anti-aliased corner pixels = %d, want a smooth curve", partial)
	}
}

func TestStrokeRoundRectCornersRespectsTheClip(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 100*100*4), W: 100, H: 100, Stride: 400}
	canvas.SetClip(10, 10, 40, 40)
	stroke := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	canvas.StrokeRoundRectCorners(10, 10, 80, 80, 18, 18, 18, 18, 2, stroke)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }

	if got := alphaAt(60, 10); got != 0 {
		t.Errorf("right of the clip alpha = %d, want 0", got)
	}
	if got := alphaAt(10, 50); got != 0 {
		t.Errorf("below the clip alpha = %d, want 0", got)
	}
	if got := alphaAt(10, 10); got != 0 {
		t.Errorf("clip corner outside the curve alpha = %d, want 0", got)
	}
	if got := alphaAt(49, 10); got != 0xff {
		t.Errorf("clipped top stroke alpha = %d, want 255", got)
	}
}

// TestStrokeRoundRectCornersTranslucentNeverDoubleBlends runs the degenerate
// ratios too (a stroke thicker than the radius), where the edge bands would
// otherwise overlap a corner band.
func TestStrokeRoundRectCornersTranslucentNeverDoubleBlends(t *testing.T) {
	shapes := []struct {
		name                                                     string
		w, h, topLeft, topRight, bottomRight, bottomLeft, stroke int32
	}{
		{"card", 100, 100, 18, 18, 18, 18, 2},
		{"hairline rounded corner", 80, 48, 8, 8, 8, 8, 1},
		{"stroke wider than the radius", 60, 60, 2, 2, 2, 2, 5},
		{"square corners, wide stroke", 60, 40, 0, 0, 0, 0, 6},
		{"mixed corners", 80, 50, 0, 0, 10, 10, 3},
		{"full round", 40, 40, 20, 20, 20, 20, 4},
	}
	const alpha = 217
	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			canvas := &Canvas{Pix: make([]byte, 120*120*4), W: 120, H: 120, Stride: 480}
			canvas.StrokeRoundRectCorners(6, 6, shape.w, shape.h,
				shape.topLeft, shape.topRight, shape.bottomRight, shape.bottomLeft,
				shape.stroke, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: alpha})
			if got := maxAlpha(canvas); got > alpha {
				t.Fatalf("max alpha = %d, want at most the source alpha %d", got, alpha)
			}
		})
	}
}

// TestFillAndStrokeRoundRectSinglePassOuterCoverage verifies that filling and
// stroking a rounded capsule resolves outer-edge coverage once (alpha 159 for
// 10/16 samples at (5,0) with radius 8, rather than double-blending to 218).
func TestClearZeroesEveryByte(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 5*4*4), W: 5, H: 4, Stride: 5 * 4}
	canvas.Fill(color.RGBA{R: 0xff, G: 0x80, B: 0x40, A: 0xff})
	canvas.Clear()
	for i, b := range canvas.Pix {
		if b != 0 {
			t.Fatalf("byte %d = %d after Clear, want 0", i, b)
		}
	}
}

func TestClearRectZeroesOnlyTheClampedRectangle(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 6*5*4), W: 6, H: 5, Stride: 6 * 4}
	canvas.Fill(color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff})
	canvas.ClearRect(1, 1, 2, 2)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for y := int32(0); y < 5; y++ {
		for x := int32(0); x < 6; x++ {
			inside := x >= 1 && x < 3 && y >= 1 && y < 3
			got := alphaAt(x, y)
			if inside && got != 0 {
				t.Errorf("inside (%d,%d) alpha = %d, want 0", x, y, got)
			}
			if !inside && got != 0xff {
				t.Errorf("outside (%d,%d) alpha = %d, want 255", x, y, got)
			}
		}
	}
}

func TestClearRectClipsToCanvasAndClip(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 8*8*4), W: 8, H: 8, Stride: 8 * 4}
	canvas.Fill(color.RGBA{A: 0xff})
	// Negative origin and oversized extent clip to the canvas without panicking.
	canvas.ClearRect(-4, -4, 6, 5)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for y := int32(0); y < 8; y++ {
		for x := int32(0); x < 8; x++ {
			inside := x < 2 && y < 1
			want := byte(0xff)
			if inside {
				want = 0
			}
			if got := alphaAt(x, y); got != want {
				t.Fatalf("clipped (%d,%d) alpha = %d, want %d", x, y, got, want)
			}
		}
	}
	canvas.Fill(color.RGBA{A: 0xff})
	canvas.SetClip(2, 2, 3, 3)
	canvas.ClearRect(0, 0, 8, 8)
	for y := int32(0); y < 8; y++ {
		for x := int32(0); x < 8; x++ {
			inside := x >= 2 && x < 5 && y >= 2 && y < 5
			want := byte(0xff)
			if inside {
				want = 0
			}
			if got := alphaAt(x, y); got != want {
				t.Fatalf("SetClip (%d,%d) alpha = %d, want %d", x, y, got, want)
			}
		}
	}
	// Degenerate and off-canvas rectangles are no-ops.
	canvas.ClearClip()
	canvas.Fill(color.RGBA{A: 0xff})
	canvas.ClearRect(0, 0, 0, 4)
	canvas.ClearRect(2, 2, -1, -1)
	canvas.ClearRect(100, 100, 4, 4)
	if got := alphaAt(0, 0); got != 0xff {
		t.Fatalf("degenerate clear changed pixel alpha = %d, want 255", got)
	}
}

func TestClearRectRespectsStride(t *testing.T) {
	// A padded stride keeps rows separate: clearing the first row must not
	// touch the padding or the next row.
	canvas := &Canvas{Pix: make([]byte, 3*12), W: 3, H: 2, Stride: 12}
	canvas.Fill(color.RGBA{A: 0xff})
	canvas.ClearRect(0, 0, 3, 1)
	for x := int32(0); x < 3; x++ {
		off := int(x) * 4
		if canvas.Pix[off+3] != 0 {
			t.Fatalf("row 0 col %d alpha = %d, want 0", x, canvas.Pix[off+3])
		}
		if canvas.Pix[int(canvas.Stride)+off+3] != 0xff {
			t.Fatalf("row 1 col %d alpha = %d, want 255", x, canvas.Pix[int(canvas.Stride)+off+3])
		}
	}
}

func TestFillAndStrokeRoundRectSinglePassOuterCoverage(t *testing.T) {
	canvas := &Canvas{Pix: make([]byte, 80*48*4), W: 80, H: 48, Stride: 80 * 4}
	fill := color.RGBA{R: 0x16, G: 0x18, B: 0x1d, A: 0xff}
	stroke := color.RGBA{R: 0x26, G: 0x29, B: 0x33, A: 0xff}
	canvas.FillAndStrokeRoundRect(0, 0, 80, 48, 8, 8, 8, 8, 1, fill, stroke)

	if got := canvas.Pix[0*canvas.Stride+5*4+3]; got != 159 {
		t.Fatalf("outer curve pixel (5,0) alpha = %d, want 159 (10/16 coverage)", got)
	}
	if got := canvas.Pix[0*canvas.Stride+0*4+3]; got != 0 {
		t.Fatalf("outside pixel (0,0) alpha = %d, want 0", got)
	}
	// Interior pixel gets the fill colour.
	interior := color.RGBA{
		R: canvas.Pix[24*canvas.Stride+40*4+2],
		G: canvas.Pix[24*canvas.Stride+40*4+1],
		B: canvas.Pix[24*canvas.Stride+40*4+0],
		A: canvas.Pix[24*canvas.Stride+40*4+3],
	}
	if interior != fill {
		t.Fatalf("interior pixel = %+v, want %+v", interior, fill)
	}
}

func TestFillVerticalCapsuleFFractionalMonotonicSymmetricAndClipped(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		width := float64(2 * scale)
		radius := float64(scale)
		const canvasH = 96
		const canvasW = 32
		x := float64(8)
		centerY := 48.0
		var prevTotal uint64
		for step := 40; step <= 160; step++ {
			height := float64(step) / 10 // 4.0 .. 16.0 logical-ish
			canvas := &Canvas{Pix: make([]byte, canvasW*canvasH*4), W: canvasW, H: canvasH, Stride: canvasW * 4}
			canvas.FillVerticalCapsuleF(x, centerY-height*float64(scale)/2, centerY+height*float64(scale)/2,
				width, radius, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
			var total uint64
			for y := int32(0); y < canvasH; y++ {
				for px := int32(0); px < canvasW; px++ {
					alpha := canvas.Pix[int(y)*int(canvas.Stride)+int(px)*4+3]
					total += uint64(alpha)
					insideX := float64(px) >= x && float64(px)+1 <= x+width
					if alpha != 0 && !insideX {
						t.Fatalf("scale %d height %.1f: pixel (%d,%d) outside horizontal bounds", scale, height, px, y)
					}
					// Vertical symmetry around centerY in a 96 px canvas.
					mirror := canvas.Pix[int(canvasH-1-int(y))*int(canvas.Stride)+int(px)*4+3]
					if alpha != mirror {
						t.Fatalf("scale %d height %.1f: row %d alpha %d != mirrored row %d alpha %d", scale, height, y, alpha, canvasH-1-y, mirror)
					}
				}
			}
			if step > 40 && total < prevTotal {
				t.Fatalf("scale %d: increasing height decreased total coverage %d -> %d", scale, prevTotal, total)
			}
			prevTotal = total
		}

		// Fractional height changes alter the fractional edge alpha; two close
		// heights must not produce identical coverage masks.
		drawAt := func(height float64) *Canvas {
			c := &Canvas{Pix: make([]byte, canvasW*canvasH*4), W: canvasW, H: canvasH, Stride: canvasW * 4}
			c.FillVerticalCapsuleF(x, centerY-height*float64(scale)/2, centerY+height*float64(scale)/2,
				width, radius, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
			return c
		}
		a := drawAt(5.0)
		b := drawAt(5.1)
		diff := false
		for i := range a.Pix {
			if a.Pix[i] != b.Pix[i] {
				diff = true
				break
			}
		}
		if !diff {
			t.Fatalf("scale %d: fractional height change did not alter edge coverage", scale)
		}

		// Clip restricts coverage to the clip rectangle.
		clipped := &Canvas{Pix: make([]byte, canvasW*canvasH*4), W: canvasW, H: canvasH, Stride: canvasW * 4}
		clipped.SetClip(0, 0, 8, canvasH)
		clipped.FillVerticalCapsuleF(x, 30, 66, width, radius, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
		for y := int32(0); y < canvasH; y++ {
			for px := int32(8); px < 12; px++ {
				if alpha := clipped.Pix[int(y)*int(clipped.Stride)+int(px)*4+3]; alpha != 0 {
					t.Fatalf("scale %d: clipped pixel (%d,%d) alpha %d, want 0", scale, px, y, alpha)
				}
			}
		}

		// Translucent source never exceeds its own alpha (no double-blending).
		const alpha = 200
		translucent := &Canvas{Pix: make([]byte, canvasW*canvasH*4), W: canvasW, H: canvasH, Stride: canvasW * 4}
		translucent.FillVerticalCapsuleF(x, 30, 66, width, radius, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: alpha})
		for i := 3; i < len(translucent.Pix); i += 4 {
			if got := translucent.Pix[i]; got > alpha {
				t.Fatalf("scale %d: translucent capsule alpha %d > source %d", scale, got, alpha)
			}
		}
	}

	// Zero allocations on an already allocated canvas.
	canvas := &Canvas{Pix: make([]byte, 40*80*4), W: 40, H: 80, Stride: 40 * 4}
	allocs := testing.AllocsPerRun(100, func() {
		canvas.Clear()
		canvas.FillVerticalCapsuleF(20, 20, 60, 4, 2, color.RGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff})
	})
	if allocs != 0 {
		t.Fatalf("FillVerticalCapsuleF allocations = %v, want 0", allocs)
	}
}

func TestFillVerticalCapsuleFCroppedReferenceParity(t *testing.T) {
	const (
		canvasW  = 48
		canvasH  = 64
		surfaceW = 96
		surfaceH = 96
		scale    = 2
	)
	col := color.RGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff}
	// Draw the capsule at fractional horizontal bounds in a large reference
	// canvas and in canvases cropped exactly at each edge. Cropped canvases
	// must reproduce the reference pixels in the overlap.
	capsuleX := 4.35
	capsuleW := 18.0
	top := 20.0
	bottom := 70.0
	reference := &Canvas{Pix: make([]byte, surfaceW*surfaceH*4), W: surfaceW, H: surfaceH, Stride: surfaceW * 4}
	reference.FillVerticalCapsuleF(capsuleX, top, bottom, capsuleW, capsuleW/2, col)

	for _, crop := range []struct {
		name          string
		offsetX, offY int32
	}{
		{"left edge", 2, 0},
		{"right edge", 16, 0},
		{"top edge", 0, 2},
		{"bottom edge", 0, 16},
	} {
		t.Run(crop.name, func(t *testing.T) {
			cropped := &Canvas{
				Pix:    make([]byte, int(canvasW-crop.offsetX)*int(canvasH-crop.offY)*4),
				W:      int32(canvasW) - crop.offsetX,
				H:      int32(canvasH) - crop.offY,
				Stride: (int32(canvasW) - crop.offsetX) * 4,
			}
			cropped.FillVerticalCapsuleF(capsuleX-float64(crop.offsetX), top-float64(crop.offY),
				bottom-float64(crop.offY), capsuleW, capsuleW/2, col)
			for y := int32(0); y < cropped.H; y++ {
				for x := int32(0); x < cropped.W; x++ {
					coff := int(y)*int(cropped.Stride) + int(x)*4
					roff := int(y+crop.offY)*int(reference.Stride) + int(x+crop.offsetX)*4
					for c := 0; c < 4; c++ {
						if cropped.Pix[coff+c] != reference.Pix[roff+c] {
							t.Fatalf("%s pixel (%d,%d) channel %d = %d, want reference %d",
								crop.name, x, y, c, cropped.Pix[coff+c], reference.Pix[roff+c])
						}
					}
				}
			}
		})
	}
}

func solidNRGBA(w, h int, col color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, col)
		}
	}
	return img
}

func TestDrawImageRoundRectMatchesExactFastPath(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 12; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x*15), G: uint8(30 + y*20), B: 0x80, A: 0xff})
		}
	}
	fast := &Canvas{Pix: make([]byte, 20*16*4), W: 20, H: 16, Stride: 20 * 4}
	slow := &Canvas{Pix: make([]byte, 20*16*4), W: 20, H: 16, Stride: 20 * 4}
	fast.DrawImageRoundRect(img, 3, 4, 3)
	slow.DrawImageRoundRectFractional(img, 3, 4, 12, 8, 3)
	for i := range fast.Pix {
		if fast.Pix[i] != slow.Pix[i] {
			t.Fatalf("byte %d fast=%d fractional=%d", i, fast.Pix[i], slow.Pix[i])
		}
	}
}

func TestDrawImageRoundRectFractionalMapsThroughContinuousRect(t *testing.T) {
	// A 2x2 image with distinct quadrants. At exact alignment each dest pixel
	// samples its source pixel; half-pixel rect movement shifts sampling by
	// half a source pixel instead of snapping.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, A: 255})

	exact := &Canvas{Pix: make([]byte, 4*4*4), W: 4, H: 4, Stride: 16}
	exact.DrawImageRoundRectFractional(img, 0, 0, 4, 4, 0)
	// Pixel (0,0) is centered on source pixel (0,0) red.
	if got := exact.Pix[2]; got != 255 {
		t.Fatalf("exact (0,0) red = %d, want 255", got)
	}
	if got := exact.Pix[0]; got != 0 {
		t.Fatalf("exact (0,0) blue = %d, want 0", got)
	}

	shifted := &Canvas{Pix: make([]byte, 4*4*4), W: 4, H: 4, Stride: 16}
	// Move the rectangle right by half a destination pixel. Pixel (2,0) center
	// maps to source x=0.5, a 50/50 mix of red and green. The texture moves
	// continuously instead of snapping to integer destination bounds.
	shifted.DrawImageRoundRectFractional(img, 0.5, 0, 4, 4, 0)
	offset := (0*4 + 2) * 4
	r := shifted.Pix[offset+2]
	g := shifted.Pix[offset+1]
	if r <= 0 || g <= 0 || r == 255 && g == 0 {
		t.Fatalf("shifted mix at (2,0) = r%d g%d, want blended sample", r, g)
	}
}

func TestDrawImageRoundRectFractionalRespectsClipAndCorners(t *testing.T) {
	img := solidNRGBA(12, 8, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 20*16*4), W: 20, H: 16, Stride: 20 * 4}
	canvas.SetClip(2, 2, 10, 8)
	canvas.DrawImageRoundRectFractional(img, 3, 3, 12, 8, 4)
	// Inside the clip and the rounded rect, opaque.
	offset := (5*20 + 5) * 4
	if canvas.Pix[offset+3] != 0xff {
		t.Fatalf("inside alpha = %d, want 255", canvas.Pix[offset+3])
	}
	// Outside clip remains transparent.
	if got := canvas.Pix[(5*20+13)*4+3]; got != 0 {
		t.Fatalf("right of clip alpha = %d, want 0", got)
	}
	// The rounded top-left corner at (3,3) is transparent; its AA edge has
	// partial alpha.
	if got := canvas.Pix[(3*20+3)*4+3]; got != 0 {
		t.Fatalf("corner alpha = %d, want 0", got)
	}
	partial := false
	for y := 2; y < 8 && !partial; y++ {
		for x := 2; x < 10; x++ {
			if a := canvas.Pix[(y*20+x)*4+3]; a > 0 && a < 0xff {
				partial = true
				break
			}
		}
	}
	if !partial {
		t.Fatal("rounded fractional image has no antialiased edge pixels")
	}
}

func TestDrawImageRoundRectFastPathCornersAndClip(t *testing.T) {
	img := solidNRGBA(12, 8, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 20*16*4), W: 20, H: 16, Stride: 20 * 4}
	canvas.SetClip(4, 4, 8, 6)
	canvas.DrawImageRoundRect(img, 3, 3, 4)
	if got := canvas.Pix[(5*20+5)*4+3]; got != 0xff {
		t.Fatalf("inside alpha = %d, want 255", got)
	}
	if got := canvas.Pix[(3*20+3)*4+3]; got != 0 {
		t.Fatalf("corner alpha = %d, want 0", got)
	}
	if got := canvas.Pix[(5*20+12)*4+3]; got != 0 {
		t.Fatalf("outside clip alpha = %d, want 0", got)
	}
}

func TestDrawImageRoundRectFractionalZeroAllocations(t *testing.T) {
	img := solidNRGBA(144, 81, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 400*260*4), W: 400, H: 260, Stride: 400 * 4}
	// Warm any lazily-built state before measuring.
	canvas.DrawImageRoundRectFractional(img, 10.25, 12.5, 180.5, 101.25, 9.5)
	allocs := testing.AllocsPerRun(20, func() {
		canvas.DrawImageRoundRectFractional(img, 10.25, 12.5, 180.5, 101.25, 9.5)
	})
	if allocs != 0 {
		t.Fatalf("fractional rounded draw allocs = %v, want 0", allocs)
	}
	allocs = testing.AllocsPerRun(20, func() {
		canvas.DrawImageRoundRect(img, 10, 12, 8)
	})
	if allocs != 0 {
		t.Fatalf("exact rounded draw allocs = %v, want 0", allocs)
	}
}

func BenchmarkWallpaperFractionalRoundDraw(b *testing.B) {
	img := solidNRGBA(272, 153, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 720*235*4), W: 720, H: 235, Stride: 720 * 4}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		canvas.DrawImageRoundRectFractional(img, 224.25, 48.0, 271.5, 152.75, 10)
	}
}

func BenchmarkWallpaperSettledRoundDraw(b *testing.B) {
	img := solidNRGBA(272, 153, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 720*235*4), W: 720, H: 235, Stride: 720 * 4}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		canvas.DrawImageRoundRect(img, 224, 48, 10)
	}
}

func TestDrawImageRoundRectFractionalClampsSourceCoordinates(t *testing.T) {
	img := solidNRGBA(4, 4, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
	canvas := &Canvas{Pix: make([]byte, 4*4*4), W: 4, H: 4, Stride: 16}
	// The continuous rect ends at 2.2, so pixel (2,2) has partial 4x4
	// coverage even though its centre 2.5 maps past the last texel.
	canvas.DrawImageRoundRectFractional(img, 0.7, 0.7, 1.5, 1.5, 0)
	visible := false
	for i := 3; i < len(canvas.Pix); i += 4 {
		if canvas.Pix[i] > 0 {
			visible = true
			break
		}
	}
	if !visible {
		t.Fatal("clamped fractional draw produced no visible pixels")
	}
	// A rect whose partially-covered pixel centres fall off both sides must
	// also stay inside the source without panicking.
	canvas2 := &Canvas{Pix: make([]byte, 6*6*4), W: 6, H: 6, Stride: 24}
	canvas2.DrawImageRoundRectFractional(img, -1.7, -1.7, 4.4, 4.4, 2)
}

func TestDrawImageRoundRectFractionalPremultipliesTransparentEdge(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{})
	canvas := &Canvas{Pix: make([]byte, 2*4), W: 2, H: 1, Stride: 8}
	canvas.DrawImageRoundRectFractional(img, -0.5, 0, 2, 1, 0)
	// Pixel 0 maps to source x=0.5: halfway between opaque white and
	// transparent black. Premultiplied bilinear gives ~128 premul white, not
	// the ~64 produced by interpolating straight colour and alpha separately.
	got := color.RGBA{R: canvas.Pix[2], G: canvas.Pix[1], B: canvas.Pix[0], A: canvas.Pix[3]}
	if got.R < 126 || got.R > 130 || got.G < 126 || got.G > 130 || got.B < 126 || got.B > 130 || got.A < 126 || got.A > 130 {
		t.Fatalf("premultiplied midpoint = %+v, want ~128 white", got)
	}
}

func TestDrawImageRoundRectSubimagePaddedAndOffsetRect(t *testing.T) {
	parentRect := image.Rect(3, 2, 19, 12)
	parent := &image.NRGBA{Pix: make([]byte, 76*parentRect.Dy()), Stride: 76, Rect: parentRect}
	for y := parentRect.Min.Y; y < parentRect.Max.Y; y++ {
		for x := parentRect.Min.X; x < parentRect.Max.X; x++ {
			parent.SetNRGBA(x, y, color.NRGBA{
				R: uint8(20 + (x-parentRect.Min.X)*11),
				G: uint8(30 + (y-parentRect.Min.Y)*13),
				B: uint8(40 + (x+y)&0x7f),
				A: 0xff,
			})
		}
	}
	negativeRect := image.Rect(-9, -4, 7, 6)
	negativeParent := &image.NRGBA{Pix: make([]byte, 76*negativeRect.Dy()), Stride: 76, Rect: negativeRect}
	for y := negativeRect.Min.Y; y < negativeRect.Max.Y; y++ {
		for x := negativeRect.Min.X; x < negativeRect.Max.X; x++ {
			negativeParent.SetNRGBA(x, y, color.NRGBA{
				R: uint8(25 + (x-negativeRect.Min.X)*9),
				G: uint8(35 + (y-negativeRect.Min.Y)*15),
				B: uint8(45 + (x-y)&0x7f),
				A: 0xff,
			})
		}
	}
	cases := []struct {
		name   string
		parent *image.NRGBA
		rect   image.Rectangle
	}{
		{"positive_min", parent, image.Rect(6, 5, 14, 10)},
		{"negative_min", negativeParent, image.Rect(-6, -1, 2, 4)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := tc.parent.SubImage(tc.rect).(*image.NRGBA)
			if sub.Rect != tc.rect || sub.Stride != tc.parent.Stride {
				t.Fatalf("subimage = rect %v stride %d, want %v stride %d", sub.Rect, sub.Stride, tc.rect, tc.parent.Stride)
			}
			bounds := sub.Bounds()
			for _, radius := range []int32{0, 2} {
				fractional := &Canvas{Pix: make([]byte, 20*12*4), W: 20, H: 12, Stride: 20 * 4}
				fractional.DrawImageRoundRectFractional(sub, 2, 1, float64(bounds.Dx()), float64(bounds.Dy()), float64(radius))
				fast := &Canvas{Pix: make([]byte, 20*12*4), W: 20, H: 12, Stride: 20 * 4}
				fast.DrawImageRoundRect(sub, 2, 1, radius)
				for i := range fast.Pix {
					if fast.Pix[i] != fractional.Pix[i] {
						t.Fatalf("radius %d byte %d fast=%d fractional=%d", radius, i, fast.Pix[i], fractional.Pix[i])
					}
				}
				if radius == 0 {
					for y := 0; y < bounds.Dy(); y++ {
						for x := 0; x < bounds.Dx(); x++ {
							want := sub.NRGBAAt(bounds.Min.X+x, bounds.Min.Y+y)
							off := (1+y)*int(fractional.Stride) + (2+x)*4
							got := color.NRGBA{
								R: fractional.Pix[off+2],
								G: fractional.Pix[off+1],
								B: fractional.Pix[off+0],
								A: fractional.Pix[off+3],
							}
							if got != want {
								t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
							}
						}
					}
				}
			}
		})
	}
}
