package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"image"
	"image/color"
	"math"
)

// Canvas is a view over the raw ARGB8888 shm buffer bytes.
type Canvas struct {
	Pix    []byte
	W, H   int32
	Stride int32

	// The menu morphs a card inside a fixed surface, so every fill, image and
	// glyph must stay inside the growing card rectangle.
	clip    image.Rectangle
	hasClip bool
}

// SetClip restricts subsequent drawing to the given logical rectangle,
// intersected with any existing clip and the canvas bounds.
func (c *Canvas) SetClip(x, y, w, h int32) {
	clip := image.Rect(int(x), int(y), int(x+w), int(y+h)).
		Intersect(image.Rect(0, 0, int(c.W), int(c.H)))
	if c.hasClip {
		clip = clip.Intersect(c.clip)
	}
	c.clip, c.hasClip = clip, true
}

// ClearClip removes a previous SetClip.
func (c *Canvas) ClearClip() {
	c.hasClip = false
	c.clip = image.Rectangle{}
}

func (c *Canvas) clipRect(x0, y0, x1, y1 int32) (int32, int32, int32, int32) {
	if !c.hasClip {
		return x0, y0, x1, y1
	}
	if int(x0) < c.clip.Min.X {
		x0 = int32(c.clip.Min.X)
	}
	if int(y0) < c.clip.Min.Y {
		y0 = int32(c.clip.Min.Y)
	}
	if int(x1) > c.clip.Max.X {
		x1 = int32(c.clip.Max.X)
	}
	if int(y1) > c.clip.Max.Y {
		y1 = int32(c.clip.Max.Y)
	}
	return x0, y0, x1, y1
}

// Clear zeroes every byte of the canvas, making all pixels fully transparent
// without alpha-compositing over the previous frame. It allocates nothing.
func (c *Canvas) Clear() {
	clear(c.Pix)
}

// ClearRect zeroes a clamped rectangle of the canvas without
// alpha-compositing over the existing pixels. It respects SetClip and
// allocates nothing.
func (c *Canvas) ClearRect(x, y, w, h int32) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt64ToInt32(int64(x)+int64(w), 0, c.W)
	y1 := clampInt64ToInt32(int64(y)+int64(h), 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := int(c.Stride)
	start := int(x0) * 4
	end := int(x1) * 4
	for yy := int(y0); yy < int(y1); yy++ {
		row := c.Pix[yy*stride:]
		clear(row[start:end])
	}
}

// Fill paints the whole canvas with a solid colour without allocating.
func (c *Canvas) Fill(col color.RGBA) {
	if col.A == 0 {
		clear(c.Pix)
		return
	}
	pix := packARGB(col)
	b0 := byte(pix)
	b1 := byte(pix >> 8)
	b2 := byte(pix >> 16)
	b3 := byte(pix >> 24)
	stride := int(c.Stride)
	for y := 0; y < int(c.H); y++ {
		base := y * stride
		for x := 0; x < int(c.W); x++ {
			off := base + x*4
			c.Pix[off+0] = b0
			c.Pix[off+1] = b1
			c.Pix[off+2] = b2
			c.Pix[off+3] = b3
		}
	}
}

// FillRect paints a rectangular region, clipped to the canvas. Opaque colours
// overwrite; translucent ones are alpha-composited over what is there.
func (c *Canvas) FillRect(x, y, w, h int32, col color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt64ToInt32(int64(x)+int64(w), 0, c.W)
	y1 := clampInt64ToInt32(int64(y)+int64(h), 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := int(c.Stride)
	sa := uint32(col.A)
	if sa == 0xff {
		pix := packARGB(col)
		b0 := byte(pix)
		b1 := byte(pix >> 8)
		b2 := byte(pix >> 16)
		b3 := byte(pix >> 24)
		for yy := int(y0); yy < int(y1); yy++ {
			base := yy * stride
			for xx := int(x0); xx < int(x1); xx++ {
				off := base + xx*4
				c.Pix[off+0] = b0
				c.Pix[off+1] = b1
				c.Pix[off+2] = b2
				c.Pix[off+3] = b3
			}
		}
		return
	}
	inv := 255 - sa
	for yy := int(y0); yy < int(y1); yy++ {
		base := yy * stride
		for xx := int(x0); xx < int(x1); xx++ {
			off := base + xx*4
			// Combine the source and destination terms before dividing, like
			// blendPixel and blitGlyph: flooring each term separately loses the
			// carry and drifts the colour by a step.
			c.Pix[off+0] = byte((uint32(col.B)*sa + uint32(c.Pix[off+0])*inv) / 255)
			c.Pix[off+1] = byte((uint32(col.G)*sa + uint32(c.Pix[off+1])*inv) / 255)
			c.Pix[off+2] = byte((uint32(col.R)*sa + uint32(c.Pix[off+2])*inv) / 255)
			c.Pix[off+3] = byte(sa + uint32(c.Pix[off+3])*inv/255)
		}
	}
}

// FillRoundRect paints a rectangle with 4x4 supersampled rounded corners,
// clipped to the canvas.
func (c *Canvas) FillRoundRect(x, y, w, h, radius int32, col color.RGBA) {
	c.FillRoundRectCorners(x, y, w, h, radius, radius, radius, radius, col)
}

// FillRoundRectCorners paints a rectangle whose four corners may differ. The
// media card uses it to keep the bar-side corners square so the card meets the
// bar with no see-through notch. Edge pixels are 4x4 supersampled so the curve
// is smooth at 1x instead of stepping one integer row at a time.
func (c *Canvas) FillRoundRectCorners(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int32, col color.RGBA) {
	c.FillRoundRectSegment(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, x, y, w, h, col)
}

// FillRoundRectSegment paints the intersection of clipX/clipY/clipW/clipH with
// a per-corner rounded rectangle. Rows and highlights use it so a square row
// background can never paint over the card's rounded corner.
func (c *Canvas) FillRoundRectSegment(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, clipX, clipY, clipW, clipH int32, col color.RGBA) {
	if w <= 0 || h <= 0 || clipW <= 0 || clipH <= 0 {
		return
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	topLeft = clampRadius(topLeft, limit)
	topRight = clampRadius(topRight, limit)
	bottomRight = clampRadius(bottomRight, limit)
	bottomLeft = clampRadius(bottomLeft, limit)

	clipLeft := clampInt32(clipX, 0, c.W)
	clipRight := clampInt64ToInt32(int64(clipX)+int64(clipW), 0, c.W)
	clipTop := clampInt32(clipY, 0, c.H)
	clipBottom := clampInt64ToInt32(int64(clipY)+int64(clipH), 0, c.H)
	clipLeft, clipTop, clipRight, clipBottom = c.clipRect(clipLeft, clipTop, clipRight, clipBottom)
	if clipLeft >= clipRight || clipTop >= clipBottom {
		return
	}

	rowStart := clampInt64ToInt32(int64(clipTop)-int64(y), 0, h)
	rowEnd := clampInt64ToInt32(int64(clipBottom)-int64(y), 0, h)
	if rowStart >= rowEnd {
		return
	}

	xRight := int64(x) + int64(w)
	for row := rowStart; row < rowEnd; row++ {
		py := y + row
		leftActive := (topLeft > 0 && row < topLeft) || (bottomLeft > 0 && row >= h-bottomLeft)
		rightActive := (topRight > 0 && row < topRight) || (bottomRight > 0 && row >= h-bottomRight)
		if !leftActive && !rightActive {
			left := clampInt64ToInt32(int64(x), clipLeft, clipRight)
			right := clampInt64ToInt32(xRight, clipLeft, clipRight)
			if right > left {
				c.FillRect(left, py, right-left, 1, col)
			}
			continue
		}

		// The widest part of a corner row is at its bottom for a top corner and
		// at its top for a bottom corner, so the solid middle starts past the
		// larger (narrower) inset. One more pixel is sampled so the curved
		// boundary band is never painted twice: the middle, the left band and
		// the right band stay disjoint even when a row has two corners.
		leftSplit, rightSplit := int32(0), w
		if leftActive {
			_, largest := rowInsetRange(row, h, topLeft, bottomLeft)
			leftSplit = clampInt32(int32(math.Ceil(largest)), 0, w)
		}
		if rightActive {
			_, largest := rowInsetRange(row, h, topRight, bottomRight)
			rightSplit = clampInt32(w-int32(math.Ceil(largest)), 0, w)
		}
		if rightSplit < leftSplit {
			rightSplit = leftSplit
		}

		middleLeft := clampInt64ToInt32(int64(x)+int64(leftSplit), clipLeft, clipRight)
		middleRight := clampInt64ToInt32(int64(x)+int64(rightSplit), clipLeft, clipRight)
		if middleRight > middleLeft {
			c.FillRect(middleLeft, py, middleRight-middleLeft, 1, col)
		}
		sampleLeft := clampInt64ToInt32(int64(x), clipLeft, clipRight)
		sampleRight := clampInt64ToInt32(int64(x)+int64(leftSplit), clipLeft, clipRight)
		for px := sampleLeft; px < sampleRight; px++ {
			c.fillCornerPixel(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, col)
		}
		sampleLeft = clampInt64ToInt32(int64(x)+int64(rightSplit), clipLeft, clipRight)
		sampleRight = clampInt64ToInt32(xRight, clipLeft, clipRight)
		for px := sampleLeft; px < sampleRight; px++ {
			c.fillCornerPixel(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, col)
		}
	}
}

// fillCornerPixel blends one supersampled rounded-rect edge pixel. Pixels fully
// inside get the full colour; outside pixels are skipped.
func (c *Canvas) fillCornerPixel(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int32, col color.RGBA) {
	inside := 0
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			fx := float64(px-x) + (float64(sx)+0.5)/4
			fy := float64(py-y) + (float64(sy)+0.5)/4
			if roundRectContains(fx, fy, float64(w), float64(h),
				float64(topLeft), float64(topRight), float64(bottomRight), float64(bottomLeft)) {
				inside++
			}
		}
	}
	if inside == 0 {
		return
	}
	if inside == 16 {
		c.FillRect(px, py, 1, 1, col)
		return
	}
	coverage := color.RGBA{R: col.R, G: col.G, B: col.B, A: uint8(uint32(col.A) * uint32(inside) / 16)}
	c.blendPixel(px, py, coverage)
}

// roundRectContains reports whether the point lies inside a per-corner rounded
// rectangle. The point is relative to the rectangle's top-left corner.
func roundRectContains(px, py, w, h, topLeft, topRight, bottomRight, bottomLeft float64) bool {
	if px < 0 || py < 0 || px >= w || py >= h {
		return false
	}
	var centreX, centreY, radius float64
	switch {
	case px < topLeft && py < topLeft:
		centreX, centreY, radius = topLeft, topLeft, topLeft
	case px >= w-topRight && py < topRight:
		centreX, centreY, radius = w-topRight, topRight, topRight
	case px >= w-bottomRight && py >= h-bottomRight:
		centreX, centreY, radius = w-bottomRight, h-bottomRight, bottomRight
	case px < bottomLeft && py >= h-bottomLeft:
		centreX, centreY, radius = bottomLeft, h-bottomLeft, bottomLeft
	default:
		return true
	}
	if radius <= 0 {
		return true
	}
	dx, dy := px-centreX, py-centreY
	return dx*dx+dy*dy <= radius*radius
}

func clampRadius(radius, limit int32) int32 {
	if radius < 0 {
		return 0
	}
	if radius > limit {
		return limit
	}
	return radius
}

// FillCapsule paints a stadium: a rectangle with semicircular ends. The
// toggle track uses it so the ends are true circles, not a low-segment
// rounded rectangle. A radius of h/2 rounds all four corners concentrically,
// so two quarter arcs meet into one semicircle and a translucent colour is
// never blended twice where the arcs meet the middle.
func (c *Canvas) FillCapsule(x, y, w, h int32, col color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	radius := h / 2
	if radius <= 0 || w <= h {
		c.FillRect(x, y, w, h, col)
		return
	}
	c.FillRoundRect(x, y, w, h, radius, col)
}

// roundedRect is one per-corner rounded rectangle in canvas coordinates.
type roundedRect struct {
	x, y, w, h                                 int32
	topLeft, topRight, bottomRight, bottomLeft int32
}

// contains reports whether a canvas-space point lies inside the shape.
func (r roundedRect) contains(fx, fy float64) bool {
	return roundRectContains(fx-float64(r.x), fy-float64(r.y), float64(r.w), float64(r.h),
		float64(r.topLeft), float64(r.topRight), float64(r.bottomRight), float64(r.bottomLeft))
}

// FillVerticalCapsuleF paints a vertical stadium with continuous fractional
// top and bottom bounds in physical pixels. x, width and radius are physical
// horizontal pixels; top and bottom are continuous vertical coordinates. The
// two rounded caps are resolved with four horizontal subpixel samples per
// column and every affected pixel is blended at most once, so fractional
// heights move smoothly without stepping or double-blending.
func (c *Canvas) FillVerticalCapsuleF(x, top, bottom, width, radius float64, col color.RGBA) {
	if c == nil || width <= 0 || bottom <= top || col.A == 0 {
		return
	}
	half := width / 2
	capR := radius
	if capR < 0 {
		capR = 0
	}
	if capR > half {
		capR = half
	}
	straight := half - capR
	centreX := x + half

	y0 := int32(math.Floor(top))
	y1 := int32(math.Ceil(bottom))
	if y0 < 0 {
		y0 = 0
	}
	if y1 > c.H {
		y1 = c.H
	}
	if y1 <= y0 {
		return
	}
	x0 := int32(math.Floor(x))
	if x0 < 0 {
		x0 = 0
	}
	x1 := int32(math.Ceil(x + width))
	if x1 > c.W {
		x1 = c.W
	}
	if x1 <= x0 {
		return
	}
	var dSamples [4]float64
	var validSamples [4]bool
	for px := x0; px < x1; px++ {
		active := 0
		for sample := 0; sample < 4; sample++ {
			sx := float64(px) + (float64(sample)+0.5)/4
			if sx < x || sx > x+width {
				validSamples[sample] = false
				continue
			}
			d := 0.0
			if capR > 0 {
				u := math.Abs(sx-centreX) - straight
				if u > 0 {
					rem := capR*capR - u*u
					if rem < 0 {
						rem = 0
					}
					d = capR - math.Sqrt(rem)
				}
			}
			dSamples[sample] = d
			validSamples[sample] = true
			active++
		}
		if active == 0 {
			continue
		}
		for py := y0; py < y1; py++ {
			rowTop := float64(py)
			rowBottom := rowTop + 1
			sum := 0.0
			for sample := 0; sample < 4; sample++ {
				if !validSamples[sample] {
					continue
				}
				d := dSamples[sample]
				lo := rowTop
				if top+d > lo {
					lo = top + d
				}
				hi := rowBottom
				if bottom-d < hi {
					hi = bottom - d
				}
				if hi > lo {
					sum += hi - lo
				}
			}
			if sum <= 0 {
				continue
			}
			coverage := sum / 4
			if coverage > 1 {
				coverage = 1
			}
			alpha := uint8(math.Round(float64(col.A) * coverage))
			if alpha == 0 {
				continue
			}
			c.blendPixel(px, py, color.RGBA{R: col.R, G: col.G, B: col.B, A: alpha})
		}
	}
}

// premulColor stores premultiplied 8-bit BGRA channels matching Canvas.Pix.
type premulColor struct {
	b, g, r, a uint32
}

func toPremul(col color.RGBA) premulColor {
	a := uint32(col.A)
	return premulColor{
		b: uint32(col.B) * a / 255,
		g: uint32(col.G) * a / 255,
		r: uint32(col.R) * a / 255,
		a: a,
	}
}

func premulOver(dst, src premulColor) premulColor {
	inv := 255 - src.a
	return premulColor{
		b: src.b + dst.b*inv/255,
		g: src.g + dst.g*inv/255,
		r: src.r + dst.r*inv/255,
		a: src.a + dst.a*inv/255,
	}
}

// FillAndStrokeRoundRect paints a rounded rectangle and its inner border in a
// single pass so curved outer-edge pixels are supersampled once instead of
// accumulating coverage from separate fill and stroke passes.
func (c *Canvas) FillAndStrokeRoundRect(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, strokeWidth int32, fill, stroke color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	if strokeWidth <= 0 || stroke.A == 0 {
		c.FillRoundRectCorners(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, fill)
		return
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	outer := roundedRect{
		x: x, y: y, w: w, h: h,
		topLeft:     clampRadius(topLeft, limit),
		topRight:    clampRadius(topRight, limit),
		bottomRight: clampRadius(bottomRight, limit),
		bottomLeft:  clampRadius(bottomLeft, limit),
	}
	fillPre := toPremul(fill)
	borderPre := premulOver(fillPre, toPremul(stroke))
	if int64(strokeWidth)*2 >= int64(w) || int64(strokeWidth)*2 >= int64(h) {
		c.fillRoundRectPremul(outer, borderPre)
		return
	}
	innerW, innerH := w-2*strokeWidth, h-2*strokeWidth
	innerLimit := innerW / 2
	if innerH/2 < innerLimit {
		innerLimit = innerH / 2
	}
	inner := roundedRect{
		x: x + strokeWidth, y: y + strokeWidth, w: innerW, h: innerH,
		topLeft:     clampRadius(outer.topLeft-strokeWidth, innerLimit),
		topRight:    clampRadius(outer.topRight-strokeWidth, innerLimit),
		bottomRight: clampRadius(outer.bottomRight-strokeWidth, innerLimit),
		bottomLeft:  clampRadius(outer.bottomLeft-strokeWidth, innerLimit),
	}

	visLeft, visTop, visRight, visBottom := c.clipRect(0, 0, c.W, c.H)
	if visLeft >= visRight || visTop >= visBottom {
		return
	}
	rowStart := clampInt64ToInt32(int64(visTop)-int64(y), 0, h)
	rowEnd := clampInt64ToInt32(int64(visBottom)-int64(y), 0, h)
	for row := rowStart; row < rowEnd; row++ {
		py := y + row
		outerLeftStart, outerLeftEnd := leftSpan(x, row, h, outer.topLeft, outer.bottomLeft)
		outerRightStart, outerRightEnd := rightSpan(x, w, row, h, outer.topRight, outer.bottomRight)

		if row < strokeWidth || row >= h-strokeWidth {
			c.fillAndStrokeSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
			rightStart := max(outerRightStart, outerLeftEnd)
			if rightStart > outerLeftEnd {
				c.fillPremulSpan(outerLeftEnd, rightStart, py, visLeft, visRight, borderPre)
			}
			c.fillAndStrokeSpan(rightStart, outerRightEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
			continue
		}

		innerRow := row - strokeWidth
		innerLeftStart, innerLeftEnd := leftSpan(inner.x, innerRow, innerH, inner.topLeft, inner.bottomLeft)
		innerRightStart, innerRightEnd := rightSpan(inner.x, innerW, innerRow, innerH, inner.topRight, inner.bottomRight)

		c.fillAndStrokeSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
		cursor := outerLeftEnd
		if innerLeftStart > cursor {
			c.fillPremulSpan(cursor, innerLeftStart, py, visLeft, visRight, borderPre)
			cursor = innerLeftStart
		}
		if innerLeftEnd > cursor {
			c.fillAndStrokeSpan(cursor, innerLeftEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
			cursor = innerLeftEnd
		}
		if innerRightStart > cursor {
			c.fillPremulSpan(cursor, innerRightStart, py, visLeft, visRight, fillPre)
			cursor = innerRightStart
		}
		if innerRightEnd > cursor {
			c.fillAndStrokeSpan(cursor, innerRightEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
			cursor = innerRightEnd
		}
		if outerRightStart > cursor {
			c.fillPremulSpan(cursor, outerRightStart, py, visLeft, visRight, borderPre)
			cursor = outerRightStart
		}
		if outerRightEnd > cursor {
			c.fillAndStrokeSpan(cursor, outerRightEnd, py, visLeft, visRight, outer, inner, fillPre, borderPre)
		}
	}
}

func (c *Canvas) fillRoundRectPremul(outer roundedRect, col premulColor) {
	visLeft, visTop, visRight, visBottom := c.clipRect(0, 0, c.W, c.H)
	if visLeft >= visRight || visTop >= visBottom {
		return
	}
	empty := roundedRect{}
	rowStart := clampInt64ToInt32(int64(visTop)-int64(outer.y), 0, outer.h)
	rowEnd := clampInt64ToInt32(int64(visBottom)-int64(outer.y), 0, outer.h)
	for row := rowStart; row < rowEnd; row++ {
		py := outer.y + row
		outerLeftStart, outerLeftEnd := leftSpan(outer.x, row, outer.h, outer.topLeft, outer.bottomLeft)
		outerRightStart, outerRightEnd := rightSpan(outer.x, outer.w, row, outer.h, outer.topRight, outer.bottomRight)
		c.fillAndStrokeSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, outer, empty, premulColor{}, col)
		rightStart := max(outerRightStart, outerLeftEnd)
		if rightStart > outerLeftEnd {
			c.fillPremulSpan(outerLeftEnd, rightStart, py, visLeft, visRight, col)
		}
		c.fillAndStrokeSpan(rightStart, outerRightEnd, py, visLeft, visRight, outer, empty, premulColor{}, col)
	}
}

func (c *Canvas) fillPremulSpan(first, last, py, visLeft, visRight int32, col premulColor) {
	if col.a == 0 {
		return
	}
	start := clampInt32(first, visLeft, visRight)
	end := clampInt32(last, visLeft, visRight)
	if start >= end {
		return
	}
	base := int(py) * int(c.Stride)
	if col.a == 255 {
		b0, b1, b2 := byte(col.b), byte(col.g), byte(col.r)
		for px := int(start); px < int(end); px++ {
			off := base + px*4
			c.Pix[off+0] = b0
			c.Pix[off+1] = b1
			c.Pix[off+2] = b2
			c.Pix[off+3] = 255
		}
		return
	}
	inv := 255 - col.a
	for px := int(start); px < int(end); px++ {
		off := base + px*4
		c.Pix[off+0] = byte(col.b + uint32(c.Pix[off+0])*inv/255)
		c.Pix[off+1] = byte(col.g + uint32(c.Pix[off+1])*inv/255)
		c.Pix[off+2] = byte(col.r + uint32(c.Pix[off+2])*inv/255)
		c.Pix[off+3] = byte(col.a + uint32(c.Pix[off+3])*inv/255)
	}
}

func (c *Canvas) fillAndStrokeSpan(first, last, py, visLeft, visRight int32, outer, inner roundedRect, fillPre, borderPre premulColor) {
	start := clampInt32(first, visLeft, visRight)
	end := clampInt32(last, visLeft, visRight)
	for px := start; px < end; px++ {
		fillCount := uint32(0)
		strokeCount := uint32(0)
		for sy := 0; sy < 4; sy++ {
			fy := float64(py) + (float64(sy)+0.5)/4
			for sx := 0; sx < 4; sx++ {
				fx := float64(px) + (float64(sx)+0.5)/4
				if !outer.contains(fx, fy) {
					continue
				}
				if inner.w > 0 && inner.h > 0 && inner.contains(fx, fy) {
					fillCount++
				} else {
					strokeCount++
				}
			}
		}
		if fillCount == 0 && strokeCount == 0 {
			continue
		}
		col := premulColor{
			b: (fillCount*fillPre.b + strokeCount*borderPre.b) / 16,
			g: (fillCount*fillPre.g + strokeCount*borderPre.g) / 16,
			r: (fillCount*fillPre.r + strokeCount*borderPre.r) / 16,
			a: (fillCount*fillPre.a + strokeCount*borderPre.a) / 16,
		}
		c.fillPremulSpan(px, px+1, py, visLeft, visRight, col)
	}
}

// StrokeRoundRectCorners paints an inner border strokeWidth pixels thick just
// inside the per-corner rounded rectangle: the pixels inside the outer shape
// and outside the inner shape (x+strokeWidth, y+strokeWidth) with the radii
// reduced by strokeWidth. Straight edges stay crisp and only the corner curves
// are 4x4 supersampled. The row spans are disjoint, so a translucent colour is
// blended exactly once per pixel even where a curve meets an edge.
func (c *Canvas) StrokeRoundRectCorners(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, strokeWidth int32, col color.RGBA) {
	if w <= 0 || h <= 0 || strokeWidth <= 0 {
		return
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	outer := roundedRect{
		x: x, y: y, w: w, h: h,
		topLeft:     clampRadius(topLeft, limit),
		topRight:    clampRadius(topRight, limit),
		bottomRight: clampRadius(bottomRight, limit),
		bottomLeft:  clampRadius(bottomLeft, limit),
	}
	if int64(strokeWidth)*2 >= int64(w) || int64(strokeWidth)*2 >= int64(h) {
		c.FillRoundRectCorners(x, y, w, h, outer.topLeft, outer.topRight, outer.bottomRight, outer.bottomLeft, col)
		return
	}
	innerW, innerH := w-2*strokeWidth, h-2*strokeWidth
	innerLimit := innerW / 2
	if innerH/2 < innerLimit {
		innerLimit = innerH / 2
	}
	inner := roundedRect{
		x: x + strokeWidth, y: y + strokeWidth, w: innerW, h: innerH,
		topLeft:     clampRadius(outer.topLeft-strokeWidth, innerLimit),
		topRight:    clampRadius(outer.topRight-strokeWidth, innerLimit),
		bottomRight: clampRadius(outer.bottomRight-strokeWidth, innerLimit),
		bottomLeft:  clampRadius(outer.bottomLeft-strokeWidth, innerLimit),
	}

	visLeft, visTop, visRight, visBottom := c.clipRect(0, 0, c.W, c.H)
	if visLeft >= visRight || visTop >= visBottom {
		return
	}
	rowStart := clampInt64ToInt32(int64(visTop)-int64(y), 0, h)
	rowEnd := clampInt64ToInt32(int64(visBottom)-int64(y), 0, h)

	for row := rowStart; row < rowEnd; row++ {
		py := y + row
		outerLeftStart, outerLeftEnd := leftSpan(x, row, h, outer.topLeft, outer.bottomLeft)
		outerRightStart, outerRightEnd := rightSpan(x, w, row, h, outer.topRight, outer.bottomRight)

		if row < strokeWidth || row >= h-strokeWidth {
			// The row is above or below the inner rectangle, so the whole span
			// between the corner curves is border.
			c.strokeSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, outer, inner, col)
			rightStart := outerRightStart
			if rightStart < outerLeftEnd {
				rightStart = outerLeftEnd
			}
			if rightStart > outerLeftEnd {
				c.FillRect(outerLeftEnd, py, rightStart-outerLeftEnd, 1, col)
			}
			c.strokeSpan(rightStart, outerRightEnd, py, visLeft, visRight, outer, inner, col)
			continue
		}

		innerRow := row - strokeWidth
		innerLeftStart, innerLeftEnd := leftSpan(inner.x, innerRow, innerH, inner.topLeft, inner.bottomLeft)
		innerRightStart, innerRightEnd := rightSpan(inner.x, innerW, innerRow, innerH, inner.topRight, inner.bottomRight)

		// Advance one monotonic cursor across the row so overlapping outer and
		// inner curve spans (for example strokeWidth=1 on a curved corner) are
		// never supersampled twice.
		c.strokeSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, outer, inner, col)
		cursor := outerLeftEnd
		if innerLeftStart > cursor {
			c.FillRect(cursor, py, innerLeftStart-cursor, 1, col)
			cursor = innerLeftStart
		}
		if innerLeftEnd > cursor {
			c.strokeSpan(cursor, innerLeftEnd, py, visLeft, visRight, outer, inner, col)
			cursor = innerLeftEnd
		}
		if innerRightStart > cursor {
			cursor = innerRightStart
		}
		if innerRightEnd > cursor {
			c.strokeSpan(cursor, innerRightEnd, py, visLeft, visRight, outer, inner, col)
			cursor = innerRightEnd
		}
		if outerRightStart > cursor {
			c.FillRect(cursor, py, outerRightStart-cursor, 1, col)
			cursor = outerRightStart
		}
		if outerRightEnd > cursor {
			c.strokeSpan(cursor, outerRightEnd, py, visLeft, visRight, outer, inner, col)
		}
	}
}

// leftSpan returns the pixel columns a left corner curve can touch on one row,
// from the leftmost outer boundary to the rightmost inner one. A zero radius
// collapses the span to the edge itself.
func leftSpan(originX, row, height, topRadius, bottomRadius int32) (start, end int32) {
	smallest, largest := rowInsetRange(row, height, topRadius, bottomRadius)
	return originX + int32(math.Floor(smallest)), originX + int32(math.Ceil(largest))
}

// rightSpan is leftSpan mirrored to the right edge of a rectangle of width.
func rightSpan(originX, width, row, height, topRadius, bottomRadius int32) (start, end int32) {
	smallest, largest := rowInsetRange(row, height, topRadius, bottomRadius)
	return originX + width - int32(math.Ceil(largest)), originX + width - int32(math.Floor(smallest))
}

// rowInsetRange is the smallest and largest horizontal cut one corner takes
// from a side across a pixel row. A top corner's inset shrinks downwards and a
// bottom corner's grows, so the row's two edges bound every boundary position.
func rowInsetRange(row, height, topRadius, bottomRadius int32) (smallest, largest float64) {
	if topRadius > 0 && row < topRadius {
		smallest = circleRowInset(topRadius, float64(topRadius-row-1))
		largest = circleRowInset(topRadius, float64(topRadius-row))
		return smallest, largest
	}
	if bottomRadius > 0 && row >= height-bottomRadius {
		smallest = circleRowInset(bottomRadius, float64(row-(height-bottomRadius)))
		largest = circleRowInset(bottomRadius, float64(row+1-(height-bottomRadius)))
		return smallest, largest
	}
	return 0, 0
}

// circleRowInset is the horizontal cut at a distance from a corner circle's
// centre: zero on the centre line and the radius at the edge.
func circleRowInset(radius int32, distance float64) float64 {
	if distance <= 0 {
		return 0
	}
	r := float64(radius)
	if distance >= r {
		return r
	}
	return r - math.Sqrt(r*r-distance*distance)
}

// strokeSpan supersamples the border pixels in [first, last) on one row.
func (c *Canvas) strokeSpan(first, last, py, visLeft, visRight int32, outer, inner roundedRect, col color.RGBA) {
	start := clampInt32(first, visLeft, visRight)
	end := clampInt32(last, visLeft, visRight)
	for px := start; px < end; px++ {
		c.strokePixel(px, py, outer, inner, col)
	}
}

// strokePixel blends the part of one pixel inside the outer shape and outside
// the inner shape. Full coverage is filled solid, so straight edges stay crisp.
func (c *Canvas) strokePixel(px, py int32, outer, inner roundedRect, col color.RGBA) {
	inside := 0
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			fx := float64(px) + (float64(sx)+0.5)/4
			fy := float64(py) + (float64(sy)+0.5)/4
			if outer.contains(fx, fy) && !inner.contains(fx, fy) {
				inside++
			}
		}
	}
	if inside == 0 {
		return
	}
	if inside == 16 {
		c.FillRect(px, py, 1, 1, col)
		return
	}
	c.blendPixel(px, py, color.RGBA{
		R: col.R, G: col.G, B: col.B,
		A: uint8(uint32(col.A) * uint32(inside) / 16),
	})
}

// FillCircle paints an anti-aliased circle with 4x4 coverage sampling. The
// toggle knob is the only caller; it must look round at 1x.
func (c *Canvas) FillCircle(cx, cy, radius int32, col color.RGBA) {
	if radius <= 0 {
		return
	}
	radiusSquared := float64(radius) * float64(radius)
	x0 := clampInt32(cx-radius, 0, c.W)
	x1 := clampInt32(cx+radius+1, 0, c.W)
	y0 := clampInt32(cy-radius, 0, c.H)
	y1 := clampInt32(cy+radius+1, 0, c.H)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			inside := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					px := float64(x) + (float64(sx)+0.5)/4
					py := float64(y) + (float64(sy)+0.5)/4
					dx := px - float64(cx)
					dy := py - float64(cy)
					if dx*dx+dy*dy <= radiusSquared {
						inside++
					}
				}
			}
			if inside == 0 {
				continue
			}
			coverage := color.RGBA{R: col.R, G: col.G, B: col.B, A: uint8(uint32(col.A) * uint32(inside) / 16)}
			c.blendPixel(x, y, coverage)
		}
	}
}

func (c *Canvas) blendPixel(x, y int32, col color.RGBA) {
	if col.A == 0 || x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	if c.hasClip && !image.Pt(int(x), int(y)).In(c.clip) {
		return
	}
	offset := int(y)*int(c.Stride) + int(x)*4
	sourceAlpha := uint32(col.A)
	inverse := 255 - sourceAlpha
	c.Pix[offset+0] = byte((uint32(col.B)*sourceAlpha + uint32(c.Pix[offset+0])*inverse) / 255)
	c.Pix[offset+1] = byte((uint32(col.G)*sourceAlpha + uint32(c.Pix[offset+1])*inverse) / 255)
	c.Pix[offset+2] = byte((uint32(col.R)*sourceAlpha + uint32(c.Pix[offset+2])*inverse) / 255)
	c.Pix[offset+3] = byte(sourceAlpha + uint32(c.Pix[offset+3])*inverse/255)
}

// DrawImage alpha-composites a straight-alpha NRGBA image at x, y, clipped to
// the canvas. Tray icons are pre-scaled and already at physical pixel size.
func (c *Canvas) DrawImage(img *image.NRGBA, x, y int32) {
	if img == nil {
		return
	}
	bounds := img.Bounds()
	width, height := int32(bounds.Dx()), int32(bounds.Dy())
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt32(x+width, 0, c.W)
	y1 := clampInt32(y+height, 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := int(c.Stride)
	for dy := int(y0); dy < int(y1); dy++ {
		srcRow := img.Pix[(dy-int(y))*img.Stride:]
		dstRow := c.Pix[dy*stride:]
		for dx := int(x0); dx < int(x1); dx++ {
			src := srcRow[(dx-int(x))*4:]
			alpha := uint32(src[3])
			if alpha == 0 {
				continue
			}
			offset := dx * 4
			inverse := 255 - alpha
			dstRow[offset+0] = byte((uint32(src[2])*alpha + uint32(dstRow[offset+0])*inverse) / 255)
			dstRow[offset+1] = byte((uint32(src[1])*alpha + uint32(dstRow[offset+1])*inverse) / 255)
			dstRow[offset+2] = byte((uint32(src[0])*alpha + uint32(dstRow[offset+2])*inverse) / 255)
			dstRow[offset+3] = byte(alpha + uint32(dstRow[offset+3])*inverse/255)
		}
	}
}

// DrawImageScaled alpha-composites a straight-alpha NRGBA image into the
// rectangle at x, y with the given width and height. Notification images are
// decoded once at 40 px per 1x (80 px at 2x) and drawn at 28 px logical, so the
// scaling happens here instead of allocating a resized copy per frame.
func (c *Canvas) DrawImageScaled(img *image.NRGBA, x, y, width, height int32) {
	if img == nil || width <= 0 || height <= 0 {
		return
	}
	bounds := img.Bounds()
	sourceWidth, sourceHeight := bounds.Dx(), bounds.Dy()
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return
	}
	for dy := int32(0); dy < height; dy++ {
		targetY := y + dy
		if targetY < 0 || targetY >= c.H {
			continue
		}
		sourceY := (float64(dy)+0.5)*float64(sourceHeight)/float64(height) - 0.5
		y0 := int(sourceY)
		fy := sourceY - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		y1 := y0 + 1
		if y1 >= sourceHeight {
			y1 = sourceHeight - 1
		}
		for dx := int32(0); dx < width; dx++ {
			targetX := x + dx
			if targetX < 0 || targetX >= c.W || (c.hasClip && !image.Pt(int(targetX), int(targetY)).In(c.clip)) {
				continue
			}
			sourceX := (float64(dx)+0.5)*float64(sourceWidth)/float64(width) - 0.5
			x0 := int(sourceX)
			fx := sourceX - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			x1 := x0 + 1
			if x1 >= sourceWidth {
				x1 = sourceWidth - 1
			}
			p00 := img.Pix[y0*img.Stride+x0*4:]
			p10 := img.Pix[y0*img.Stride+x1*4:]
			p01 := img.Pix[y1*img.Stride+x0*4:]
			p11 := img.Pix[y1*img.Stride+x1*4:]
			red := bilinear(p00[0], p10[0], p01[0], p11[0], fx, fy)
			green := bilinear(p00[1], p10[1], p01[1], p11[1], fx, fy)
			blue := bilinear(p00[2], p10[2], p01[2], p11[2], fx, fy)
			alpha := bilinear(p00[3], p10[3], p01[3], p11[3], fx, fy)
			c.blendPixel(targetX, targetY, color.RGBA{R: red, G: green, B: blue, A: alpha})
		}
	}
}

// DrawImageRoundRectFractional alpha-composites img into the exact floating-
// point rectangle (x, y, w, h) with a rounded corner radius. Each destination
// pixel center maps through the continuous rectangle with bilinear sampling,
// so the image texture moves smoothly even when rounded integer edges step by
// one physical pixel. Corner coverage is 4x4 supersampled, consistent with
// FillRoundRect, and the draw respects the canvas clip with zero allocations.
func (c *Canvas) DrawImageRoundRectFractional(img *image.NRGBA, x, y, w, h, radius float64) {
	if c == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	bounds := img.Bounds()
	sourceWidth, sourceHeight := bounds.Dx(), bounds.Dy()
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	if limit := math.Min(w, h) / 2; radius > limit {
		radius = limit
	}
	x0 := clampInt32(int32(math.Floor(x)), 0, c.W)
	y0 := clampInt32(int32(math.Floor(y)), 0, c.H)
	x1 := clampInt64ToInt32(int64(math.Ceil(x+w)), 0, c.W)
	y1 := clampInt64ToInt32(int64(math.Ceil(y+h)), 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	invW := 1 / w
	invH := 1 / h
	srcMaxX := sourceWidth - 1
	srcMaxY := sourceHeight - 1
	maxSourceX := float64(srcMaxX)
	maxSourceY := float64(srcMaxY)
	for py := y0; py < y1; py++ {
		cy := float64(py) + 0.5
		sourceY := (cy-y)*invH*float64(sourceHeight) - 0.5
		if sourceY < 0 {
			sourceY = 0
		} else if sourceY > maxSourceY {
			sourceY = maxSourceY
		}
		y0i := int(math.Floor(sourceY))
		fy := sourceY - float64(y0i)
		y1i := y0i + 1
		if y1i > srcMaxY {
			y1i = srcMaxY
		}
		row0Base := y0i * img.Stride
		row1Base := y1i * img.Stride
		for px := x0; px < x1; px++ {
			coverage := roundRectCoverageFloat(px, py, x, y, w, h, radius)
			if coverage <= 0 {
				continue
			}
			cx := float64(px) + 0.5
			sourceX := (cx-x)*invW*float64(sourceWidth) - 0.5
			if sourceX < 0 {
				sourceX = 0
			} else if sourceX > maxSourceX {
				sourceX = maxSourceX
			}
			x0i := int(math.Floor(sourceX))
			fx := sourceX - float64(x0i)
			x1i := x0i + 1
			if x1i > srcMaxX {
				x1i = srcMaxX
			}
			p00 := img.Pix[row0Base+x0i*4:]
			p10 := img.Pix[row0Base+x1i*4:]
			p01 := img.Pix[row1Base+x0i*4:]
			p11 := img.Pix[row1Base+x1i*4:]
			a00, a10 := float64(p00[3]), float64(p10[3])
			a01, a11 := float64(p01[3]), float64(p11[3])
			alpha := bilinearFloat(a00, a10, a01, a11, fx, fy)
			if alpha <= 0 {
				continue
			}
			// Interpolate premultiplied colour so transparent texels carry no
			// colour weight, then apply rounded-rect coverage exactly once.
			red := bilinearFloat(
				float64(p00[0])*a00/255, float64(p10[0])*a10/255,
				float64(p01[0])*a01/255, float64(p11[0])*a11/255, fx, fy)
			green := bilinearFloat(
				float64(p00[1])*a00/255, float64(p10[1])*a10/255,
				float64(p01[1])*a01/255, float64(p11[1])*a11/255, fx, fy)
			blue := bilinearFloat(
				float64(p00[2])*a00/255, float64(p10[2])*a10/255,
				float64(p01[2])*a01/255, float64(p11[2])*a11/255, fx, fy)
			red *= coverage
			green *= coverage
			blue *= coverage
			alpha *= coverage
			if alpha <= 0 {
				continue
			}
			c.blendPremulPixel(px, py, red, green, blue, alpha)
		}
	}
}

// DrawImageRoundRect alpha-composites an exact-size image at x, y with rounded
// corners. It is the settled fast path for the wallpapers' native physical
// thumbnails and allocates nothing.
func (c *Canvas) DrawImageRoundRect(img *image.NRGBA, x, y, radius int32) {
	if c == nil || img == nil {
		return
	}
	bounds := img.Bounds()
	width, height := int32(bounds.Dx()), int32(bounds.Dy())
	if width <= 0 || height <= 0 {
		return
	}
	if radius <= 0 {
		c.drawImageExact(img, x, y)
		return
	}
	limit := width / 2
	if height/2 < limit {
		limit = height / 2
	}
	if radius > limit {
		radius = limit
	}
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt64ToInt32(int64(x)+int64(width), 0, c.W)
	y1 := clampInt64ToInt32(int64(y)+int64(height), 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for py := y0; py < y1; py++ {
		dy := py - y
		rowOffset := int(dy) * img.Stride
		for px := x0; px < x1; px++ {
			dx := px - x
			corner := radius > 0 && ((dx < radius || dx >= width-radius) && (dy < radius || dy >= height-radius))
			src := img.Pix[rowOffset+int(dx)*4:]
			alpha := float64(src[3])
			if alpha <= 0 {
				continue
			}
			covered := 16
			if corner {
				covered = roundedCoveredSamples(px, py, x, y, width, height, radius)
				if covered == 0 {
					continue
				}
			}
			coverage := float64(covered) / 16
			sa := alpha * coverage
			if sa <= 0 {
				continue
			}
			sr := float64(src[0]) * alpha / 255 * coverage
			sg := float64(src[1]) * alpha / 255 * coverage
			sb := float64(src[2]) * alpha / 255 * coverage
			c.blendPremulPixel(px, py, sr, sg, sb, sa)
		}
	}
}

// drawImageExact is the radius-zero exact paste used by DrawImageRoundRect.
func (c *Canvas) drawImageExact(img *image.NRGBA, x, y int32) {
	bounds := img.Bounds()
	width, height := int32(bounds.Dx()), int32(bounds.Dy())
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt64ToInt32(int64(x)+int64(width), 0, c.W)
	y1 := clampInt64ToInt32(int64(y)+int64(height), 0, c.H)
	x0, y0, x1, y1 = c.clipRect(x0, y0, x1, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for py := y0; py < y1; py++ {
		dy := int(py - y)
		srcRow := img.Pix[dy*img.Stride:]
		rowOffset := int(py) * int(c.Stride)
		for px := x0; px < x1; px++ {
			dx := int(px - x)
			src := srcRow[dx*4:]
			alpha := uint32(src[3])
			if alpha == 0 {
				continue
			}
			offset := rowOffset + int(px)*4
			if alpha == 255 {
				c.Pix[offset+0] = src[2]
				c.Pix[offset+1] = src[1]
				c.Pix[offset+2] = src[0]
				c.Pix[offset+3] = 255
				continue
			}
			inverse := 255 - alpha
			c.Pix[offset+0] = byte((uint32(src[2])*alpha + uint32(c.Pix[offset+0])*inverse) / 255)
			c.Pix[offset+1] = byte((uint32(src[1])*alpha + uint32(c.Pix[offset+1])*inverse) / 255)
			c.Pix[offset+2] = byte((uint32(src[0])*alpha + uint32(c.Pix[offset+2])*inverse) / 255)
			c.Pix[offset+3] = byte(alpha + uint32(c.Pix[offset+3])*inverse/255)
		}
	}
}

// roundRectCoverageFloat returns the 4x4 supersampled coverage of one pixel
// against a continuous rounded rectangle.
func roundRectCoverageFloat(px, py int32, x, y, w, h, radius float64) float64 {
	px0, py0 := float64(px), float64(py)
	px1, py1 := px0+1, py0+1
	if px1 <= x || px0 >= x+w || py1 <= y || py0 >= y+h {
		return 0
	}
	if px0 >= x && py0 >= y && px1 <= x+w && py1 <= y+h {
		if radius <= 0 {
			return 1
		}
		leftBand := px0 < x+radius
		rightBand := px1 > x+w-radius
		topBand := py0 < y+radius
		bottomBand := py1 > y+h-radius
		if (!leftBand && !rightBand) || (!topBand && !bottomBand) {
			return 1
		}
	}
	inside := 0
	for sy := 0; sy < 4; sy++ {
		fy := py0 + (float64(sy)+0.5)/4
		for sx := 0; sx < 4; sx++ {
			fx := px0 + (float64(sx)+0.5)/4
			if roundRectContains(fx-x, fy-y, w, h, radius, radius, radius, radius) {
				inside++
			}
		}
	}
	return float64(inside) / 16
}

func roundedCoveredSamples(px, py, x, y, w, h, radius int32) int {
	inside := 0
	for sy := 0; sy < 4; sy++ {
		fy := float64(py-y) + (float64(sy)+0.5)/4
		for sx := 0; sx < 4; sx++ {
			fx := float64(px-x) + (float64(sx)+0.5)/4
			if roundRectContains(fx, fy, float64(w), float64(h),
				float64(radius), float64(radius), float64(radius), float64(radius)) {
				inside++
			}
		}
	}
	return inside
}

func bilinearFloat(p00, p10, p01, p11, fx, fy float64) float64 {
	top := p00*(1-fx) + p10*fx
	bottom := p01*(1-fx) + p11*fx
	return top*(1-fy) + bottom*fy
}

// blendPremulPixel composites one premultiplied source sample over the
// premultiplied destination canvas, rounding once per channel.
func (c *Canvas) blendPremulPixel(px, py int32, sr, sg, sb, sa float64) {
	if sa <= 0 {
		return
	}
	offset := int(py)*int(c.Stride) + int(px)*4
	if sa >= 255 {
		c.Pix[offset+0] = premulByte(sb)
		c.Pix[offset+1] = premulByte(sg)
		c.Pix[offset+2] = premulByte(sr)
		c.Pix[offset+3] = premulByte(sa)
		return
	}
	inv := 255 - sa
	dstB := float64(c.Pix[offset+0])
	dstG := float64(c.Pix[offset+1])
	dstR := float64(c.Pix[offset+2])
	dstA := float64(c.Pix[offset+3])
	c.Pix[offset+0] = premulByte(sb + dstB*inv/255)
	c.Pix[offset+1] = premulByte(sg + dstG*inv/255)
	c.Pix[offset+2] = premulByte(sr + dstR*inv/255)
	c.Pix[offset+3] = premulByte(sa + dstA*inv/255)
}

func premulByte(v float64) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(v + 0.5)
}

func bilinear(p00, p10, p01, p11 byte, fx, fy float64) byte {
	top := float64(p00)*(1-fx) + float64(p10)*fx
	bottom := float64(p01)*(1-fx) + float64(p11)*fx
	value := top*(1-fy) + bottom*fy
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return byte(value + 0.5)
}

// DrawString rasterises s at the given baseline and returns the final pen X.
func (c *Canvas) DrawString(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	return c.drawString(set.Lookup, penX, baselineY, s, fg)
}

// DrawStringBold rasterises s with the bold face when one is loaded, falling
// back to the regular face otherwise.
func (c *Canvas) DrawStringBold(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	return c.drawString(set.LookupBold, penX, baselineY, s, fg)
}

// DrawStringIcon rasterises s with the 13 px icon face, falling back to the
// normal face order when it is unavailable.
func (c *Canvas) DrawStringIcon(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	return c.drawString(set.LookupIcon, penX, baselineY, s, fg)
}

// DrawStringChevron rasterises s with the 18 px tray chevron face.
func (c *Canvas) DrawStringChevron(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	if set.Chevron == nil {
		return penX
	}
	return c.drawString(set.Chevron.lookup, penX, baselineY, s, fg)
}

func (c *Canvas) drawString(lookup func(rune) *glyph, penX, baselineY int32, s string, fg color.RGBA) int32 {
	dotX := penX
	for _, r := range s {
		g := lookup(r)
		if g == nil {
			continue
		}
		if g.mask != nil {
			c.blitGlyph(g, dotX, baselineY, fg)
		}
		dotX += int32(g.advance.Ceil())
	}
	return dotX
}

func (c *Canvas) blitGlyph(g *glyph, penX, baselineY int32, fg color.RGBA) {
	dstX0 := penX + int32(g.bounds.Min.X)
	dstY0 := baselineY + int32(g.bounds.Min.Y)
	dstX1 := penX + int32(g.bounds.Max.X)
	dstY1 := baselineY + int32(g.bounds.Max.Y)

	cx0 := clampInt32(dstX0, 0, c.W)
	cy0 := clampInt32(dstY0, 0, c.H)
	cx1 := clampInt32(dstX1, 0, c.W)
	cy1 := clampInt32(dstY1, 0, c.H)
	cx0, cy0, cx1, cy1 = c.clipRect(cx0, cy0, cx1, cy1)
	if cx0 >= cx1 || cy0 >= cy1 {
		return
	}
	sx0 := cx0 - dstX0
	sy0 := cy0 - dstY0

	mask := g.mask
	mStride := mask.Stride

	fgR := uint32(fg.R)
	fgG := uint32(fg.G)
	fgB := uint32(fg.B)
	fgA := uint32(fg.A)

	stride := int(c.Stride)
	for dy := cy0; dy < cy1; dy++ {
		sy := sy0 + (dy - cy0)
		mRow := mask.Pix[(int(sy)-mask.Rect.Min.Y)*mStride:]
		dRow := c.Pix[int(dy)*stride:]
		for dx := cx0; dx < cx1; dx++ {
			sx := sx0 + (dx - cx0)
			cov := uint32(mRow[int(sx)-mask.Rect.Min.X])
			if cov == 0 {
				continue
			}
			off := int(dx) * 4
			sa := fgA * cov / 255
			invA := 255 - sa
			// Combine the two terms before dividing: flooring each separately
			// loses the carry and turns 0.4 x #d0d0d0 over #121212 into #5d5d5d
			// instead of the #5e5e5e the reference bar shows.
			dRow[off+0] = byte((fgB*sa + uint32(dRow[off+0])*invA) / 255)
			dRow[off+1] = byte((fgG*sa + uint32(dRow[off+1])*invA) / 255)
			dRow[off+2] = byte((fgR*sa + uint32(dRow[off+2])*invA) / 255)
			dRow[off+3] = byte(sa + uint32(dRow[off+3])*invA/255)
		}
	}
}

func packARGB(c color.RGBA) uint32 {
	a := uint32(c.A)
	r := uint32(c.R) * a / 255
	g := uint32(c.G) * a / 255
	b := uint32(c.B) * a / 255
	return a<<24 | r<<16 | g<<8 | b
}

func clampInt32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt64ToInt32(v int64, lo, hi int32) int32 {
	if v < int64(lo) {
		return lo
	}
	if v > int64(hi) {
		return hi
	}
	return int32(v)
}
