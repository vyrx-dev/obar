package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../wl/LICENSE.wlbar.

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

// Fill paints the whole canvas with a solid colour.
func (c *Canvas) Fill(col color.RGBA) {
	pix := packARGB(col)
	stride := int(c.Stride)
	width := int(c.W)
	row := make([]byte, width*4)
	for x := 0; x < width; x++ {
		row[x*4+0] = byte(pix)
		row[x*4+1] = byte(pix >> 8)
		row[x*4+2] = byte(pix >> 16)
		row[x*4+3] = byte(pix >> 24)
	}
	for y := 0; y < int(c.H); y++ {
		copy(c.Pix[y*stride:y*stride+width*4], row)
	}
}

// FillRect paints a rectangular region, clipped to the canvas. Opaque colours
// overwrite; translucent ones are alpha-composited over what is there.
func (c *Canvas) FillRect(x, y, w, h int32, col color.RGBA) {
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt32(x+w, 0, c.W)
	y1 := clampInt32(y+h, 0, c.H)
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
	sb := uint32(col.B) * sa / 255
	sg := uint32(col.G) * sa / 255
	sr := uint32(col.R) * sa / 255
	inv := 255 - sa
	for yy := int(y0); yy < int(y1); yy++ {
		base := yy * stride
		for xx := int(x0); xx < int(x1); xx++ {
			off := base + xx*4
			c.Pix[off+0] = byte(sb + uint32(c.Pix[off+0])*inv/255)
			c.Pix[off+1] = byte(sg + uint32(c.Pix[off+1])*inv/255)
			c.Pix[off+2] = byte(sr + uint32(c.Pix[off+2])*inv/255)
			c.Pix[off+3] = byte(sa + uint32(c.Pix[off+3])*inv/255)
		}
	}
}

// FillRoundRect paints a rectangle with rounded corners, clipped to the canvas.
// Corners are anti-aliased only by the integer row inset, which is enough for
// the 4 px menu radius and stays cheap to redraw during a fade.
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
	clipRight := clampInt32(clipX+clipW, 0, c.W)
	clipTop := clampInt32(clipY, 0, c.H)
	clipBottom := clampInt32(clipY+clipH, 0, c.H)
	if clipLeft >= clipRight || clipTop >= clipBottom {
		return
	}

	for row := int32(0); row < h; row++ {
		py := y + row
		if py < clipTop || py >= clipBottom {
			continue
		}
		leftActive := (topLeft > 0 && row < topLeft) || (bottomLeft > 0 && row >= h-bottomLeft)
		rightActive := (topRight > 0 && row < topRight) || (bottomRight > 0 && row >= h-bottomRight)
		if !leftActive && !rightActive {
			left := clampInt32(x, clipLeft, clipRight)
			right := clampInt32(x+w, clipLeft, clipRight)
			if right > left {
				c.FillRect(left, py, right-left, 1, col)
			}
			continue
		}

		// The widest part of a corner row is at its bottom for a top corner and
		// at its top for a bottom corner, so sample from the innermost edge and
		// fill the middle solid.
		leftInner, rightInner := int32(0), w
		if leftActive {
			topInset := cornerInset(row, h, topLeft, bottomLeft)
			bottomInset := cornerInset(row+1, h, topLeft, bottomLeft)
			// The row spans from the widest to the narrowest inset, so the
			// solid middle starts after the larger (narrower) inset and every
			// pixel in the boundary band is sampled.
			if bottomInset > topInset {
				leftInner = bottomInset
			} else {
				leftInner = topInset
			}
		}
		if rightActive {
			topInset := cornerInset(row, h, topRight, bottomRight)
			bottomInset := cornerInset(row+1, h, topRight, bottomRight)
			if bottomInset > topInset {
				rightInner = w - bottomInset
			} else {
				rightInner = w - topInset
			}
		}

		middleLeft := clampInt32(x+leftInner, clipLeft, clipRight)
		middleRight := clampInt32(x+rightInner, clipLeft, clipRight)
		if middleRight > middleLeft {
			c.FillRect(middleLeft, py, middleRight-middleLeft, 1, col)
		}
		if leftActive {
			sampleLeft := clampInt32(x, clipLeft, clipRight)
			sampleRight := clampInt32(x+leftInner+1, clipLeft, clipRight)
			for px := sampleLeft; px < sampleRight; px++ {
				c.fillCornerPixel(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, col)
			}
		}
		if rightActive {
			sampleLeft := clampInt32(x+rightInner-1, clipLeft, clipRight)
			sampleRight := clampInt32(x+w, clipLeft, clipRight)
			for px := sampleLeft; px < sampleRight; px++ {
				c.fillCornerPixel(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft, col)
			}
		}
	}
}

// FillRoundRectLeftEdge paints a thickness-wide band that hugs the rounded
// left edge of a rounded rectangle. It follows the top and bottom corner
// curves, so the band runs the full height without poking outside the shape.
// The notification urgency accent uses it; a plain FillRect would either float
// inside the straight edge or paint over the transparent corner.
func (c *Canvas) FillRoundRectLeftEdge(x, y, w, h, radius, thickness int32, col color.RGBA) {
	if w <= 0 || h <= 0 || thickness <= 0 {
		return
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	radius = clampRadius(radius, limit)
	if thickness > w {
		thickness = w
	}
	for row := int32(0); row < h; row++ {
		py := y + row
		if py < 0 || py >= c.H {
			continue
		}
		inset := cornerInset(row, h, radius, radius)
		edge := x + inset
		if edge < 0 || edge >= c.W {
			continue
		}
		c.fillCornerPixel(edge, py, x, y, w, h, radius, radius, radius, radius, col)
		left := edge + 1
		right := edge + thickness
		if right > x+w {
			right = x + w
		}
		if right > left {
			c.FillRect(left, py, right-left, 1, col)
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

// cornerInset is the horizontal cut on one row from one side, using the top
// radius above the middle and the bottom radius below it.
func cornerInset(row, height, topRadius, bottomRadius int32) int32 {
	centre := float64(row) + 0.5
	if topRadius > 0 && centre < float64(topRadius) {
		return circleInset(topRadius, float64(topRadius)-centre)
	}
	if bottomRadius > 0 && centre > float64(height-bottomRadius) {
		return circleInset(bottomRadius, centre-float64(height-bottomRadius))
	}
	return 0
}

func circleInset(radius int32, distance float64) int32 {
	if distance <= 0 {
		return 0
	}
	inset := float64(radius) - math.Sqrt(float64(radius*radius)-distance*distance)
	if inset < 0 {
		return 0
	}
	return int32(math.Round(inset))
}

// FillCapsule paints a stadium: a rectangle with semicircular ends. The
// toggle track uses it so the ends are true circles, not a low-segment
// rounded rectangle.
func (c *Canvas) FillCapsule(x, y, w, h int32, col color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	radius := h / 2
	if radius <= 0 || w <= h {
		c.FillRect(x, y, w, h, col)
		return
	}
	c.FillRect(x+radius, y, w-2*radius, h, col)
	c.FillCircle(x+radius, y+radius, radius, col)
	c.FillCircle(x+w-radius, y+radius, radius, col)
}

// FillCircle paints an anti-aliased circle with 4x4 coverage sampling. The
// toggle knob is the only caller; it must look round at 1x.
func (c *Canvas) FillCircle(cx, cy, radius int32, col color.RGBA) {
	if radius <= 0 {
		return
	}
	radiusSquared := float64(radius * radius)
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
	srcStride := bounds.Dx() * 4
	for dy := int(y0); dy < int(y1); dy++ {
		srcRow := img.Pix[(dy-int(y))*srcStride:]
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
// rectangle at x, y with the given width and height. Notification icons are
// decoded once at 48 px and drawn at 40 px logical (80 px at 2x), so the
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
			row0 := bounds.Min.Y + y0
			row1 := bounds.Min.Y + y1
			col0 := bounds.Min.X + x0
			col1 := bounds.Min.X + x1
			p00 := img.Pix[row0*img.Stride+col0*4:]
			p10 := img.Pix[row0*img.Stride+col1*4:]
			p01 := img.Pix[row1*img.Stride+col0*4:]
			p11 := img.Pix[row1*img.Stride+col1*4:]
			red := bilinear(p00[0], p10[0], p01[0], p11[0], fx, fy)
			green := bilinear(p00[1], p10[1], p01[1], p11[1], fx, fy)
			blue := bilinear(p00[2], p10[2], p01[2], p11[2], fx, fy)
			alpha := bilinear(p00[3], p10[3], p01[3], p11[3], fx, fy)
			c.blendPixel(targetX, targetY, color.RGBA{R: red, G: green, B: blue, A: alpha})
		}
	}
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

	srcOriginX := int32(g.maskOff.X)
	srcOriginY := int32(g.maskOff.Y)

	cx0 := clampInt32(dstX0, 0, c.W)
	cy0 := clampInt32(dstY0, 0, c.H)
	cx1 := clampInt32(dstX1, 0, c.W)
	cy1 := clampInt32(dstY1, 0, c.H)
	cx0, cy0, cx1, cy1 = c.clipRect(cx0, cy0, cx1, cy1)
	if cx0 >= cx1 || cy0 >= cy1 {
		return
	}
	sx0 := srcOriginX + (cx0 - dstX0)
	sy0 := srcOriginY + (cy0 - dstY0)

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
