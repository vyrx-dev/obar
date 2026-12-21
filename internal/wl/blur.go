package wl

import "math"

// RoundedBlurRects turns a per-corner rounded rectangle into the rectangles a
// background-effect region needs. A compositor cannot blur only the corners of
// a rectangle, so the region is built row by row from the strictly-inside spans
// and identical neighbouring rows are merged, which keeps a 240x48 capsule at a
// handful of wl_region rectangles instead of one per row.
//
// The region is compositor-agnostic on purpose: it is just rectangles in
// surface-local logical pixels, so niri, KWin, Hyprland or any other compositor
// that honours ext_background_effect_v1 gets the same rounded blur.
func RoundedBlurRects(x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int32) []InputRect {
	if w <= 0 || h <= 0 {
		return nil
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	topLeft = clampBlurRadius(topLeft, limit)
	topRight = clampBlurRadius(topRight, limit)
	bottomRight = clampBlurRadius(bottomRight, limit)
	bottomLeft = clampBlurRadius(bottomLeft, limit)
	if topLeft == 0 && topRight == 0 && bottomRight == 0 && bottomLeft == 0 {
		return []InputRect{{X: x, Y: y, Width: w, Height: h}}
	}

	topMax := topLeft
	if topRight > topMax {
		topMax = topRight
	}
	bottomMax := bottomLeft
	if bottomRight > bottomMax {
		bottomMax = bottomRight
	}
	capHint := topMax + bottomMax + 1
	if capHint > h {
		capHint = h
	}
	rects := make([]InputRect, 0, capHint)
	for row := int32(0); row < h; row++ {
		left := int32(0)
		switch {
		case topLeft > 0 && row < topLeft:
			left = blurCircleInset(topLeft, float64(topLeft-row))
		case bottomLeft > 0 && row >= h-bottomLeft:
			left = blurCircleInset(bottomLeft, float64(row+1-(h-bottomLeft)))
		}
		right := int32(0)
		switch {
		case topRight > 0 && row < topRight:
			right = blurCircleInset(topRight, float64(topRight-row))
		case bottomRight > 0 && row >= h-bottomRight:
			right = blurCircleInset(bottomRight, float64(row+1-(h-bottomRight)))
		}
		width := w - left - right
		if width <= 0 {
			continue
		}
		if count := len(rects); count > 0 {
			last := &rects[count-1]
			if last.X == x+left && last.Width == width && last.Y+last.Height == y+row {
				last.Height++
				continue
			}
		}
		rects = append(rects, InputRect{X: x + left, Y: y + row, Width: width, Height: 1})
	}
	return rects
}

// NotchBlurRects turns a top-attached notch (body [x, x+w) x [y, y+h) with
// concave outer top ears of radius earRadius and convex bottom corners of
// radius bottomRadius) into merged strictly-inside logical rectangles for
// ext_background_effect_v1.
func NotchBlurRects(x, y, w, h, earRadius, bottomRadius int32) []InputRect {
	if w <= 0 || h <= 0 {
		return nil
	}
	botLimit := w / 2
	if h < botLimit {
		botLimit = h
	}
	botR := clampBlurRadius(bottomRadius, botLimit)
	earR := clampBlurRadius(earRadius, h-botR)
	if earR == 0 && botR == 0 {
		return []InputRect{{X: x, Y: y, Width: w, Height: h}}
	}

	capHint := earR + botR + 1
	if capHint > h {
		capHint = h
	}
	rects := make([]InputRect, 0, capHint)
	for row := int32(0); row < h; row++ {
		var rowX, width int32
		switch {
		case earR > 0 && row < earR:
			// Strict inward width along the concave ear: evaluate at the bottom
			// edge of this row (row+1), where the ear is narrowest.
			dy := float64(earR - (row + 1))
			r := float64(earR)
			earExt := earR - int32(math.Ceil(math.Sqrt(max(0.0, r*r-dy*dy))))
			if earExt < 0 {
				earExt = 0
			}
			rowX = x - earExt
			width = w + 2*earExt
		case botR > 0 && row >= h-botR:
			inset := blurCircleInset(botR, float64(row+1-(h-botR)))
			rowX = x + inset
			width = w - 2*inset
		default:
			rowX = x
			width = w
		}
		if width <= 0 {
			continue
		}
		if count := len(rects); count > 0 {
			last := &rects[count-1]
			if last.X == rowX && last.Width == width && last.Y+last.Height == y+row {
				last.Height++
				continue
			}
		}
		rects = append(rects, InputRect{X: rowX, Y: y + row, Width: width, Height: 1})
	}
	return rects
}

// InwardLogicalRect converts a physical-pixel rectangle into surface-local
// logical pixels by rounding every edge inward, so the result never reaches
// past the painted pixels on HiDPI outputs.
func InwardLogicalRect(x, y, w, h, scale int32) (InputRect, bool) {
	if w <= 0 || h <= 0 {
		return InputRect{}, false
	}
	if scale < 1 {
		scale = 1
	}
	left := ceilDivInt64(int64(x), int64(scale))
	top := ceilDivInt64(int64(y), int64(scale))
	right := floorDivInt64(int64(x)+int64(w), int64(scale))
	bottom := floorDivInt64(int64(y)+int64(h), int64(scale))
	if right <= left || bottom <= top {
		return InputRect{}, false
	}
	return InputRect{
		X:      int32(left),
		Y:      int32(top),
		Width:  int32(right - left),
		Height: int32(bottom - top),
	}, true
}

// OutwardLogicalRect converts a physical-pixel rectangle into surface-local
// logical pixels by rounding every edge outward, so a pointer hit region never
// clips inside the visible pixels on HiDPI outputs.
func OutwardLogicalRect(x, y, w, h, scale int32) (InputRect, bool) {
	if w <= 0 || h <= 0 {
		return InputRect{}, false
	}
	if scale < 1 {
		scale = 1
	}
	left := floorDivInt64(int64(x), int64(scale))
	top := floorDivInt64(int64(y), int64(scale))
	right := ceilDivInt64(int64(x)+int64(w), int64(scale))
	bottom := ceilDivInt64(int64(y)+int64(h), int64(scale))
	if right <= left || bottom <= top {
		return InputRect{}, false
	}
	return InputRect{
		X:      int32(left),
		Y:      int32(top),
		Width:  int32(right - left),
		Height: int32(bottom - top),
	}, true
}

// ScaleInputRectsInPlace scales every rectangle in rects by scale in place.
func ScaleInputRectsInPlace(rects []InputRect, scale int32) []InputRect {
	if scale <= 1 {
		return rects
	}
	for i := range rects {
		rects[i].X *= scale
		rects[i].Y *= scale
		rects[i].Width *= scale
		rects[i].Height *= scale
	}
	return rects
}

// ClipInputRects intersects every rectangle in rects with [clipX, clipX+clipW)
// x [clipY, clipY+clipH) in place, dropping any that become empty.
func ClipInputRects(rects []InputRect, clipX, clipY, clipW, clipH int32) []InputRect {
	if clipW <= 0 || clipH <= 0 || len(rects) == 0 {
		return rects[:0]
	}
	cRight := int64(clipX) + int64(clipW)
	cBottom := int64(clipY) + int64(clipH)
	out := rects[:0]
	for _, rect := range rects {
		x0 := max(int64(rect.X), int64(clipX))
		y0 := max(int64(rect.Y), int64(clipY))
		x1 := min(int64(rect.X)+int64(rect.Width), cRight)
		y1 := min(int64(rect.Y)+int64(rect.Height), cBottom)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		out = append(out, InputRect{
			X:      int32(x0),
			Y:      int32(y0),
			Width:  int32(x1 - x0),
			Height: int32(y1 - y0),
		})
	}
	return out
}

func ceilDivInt64(a, b int64) int64 {
	q, r := a/b, a%b
	if r > 0 {
		q++
	}
	return q
}

func floorDivInt64(a, b int64) int64 {
	q, r := a/b, a%b
	if r < 0 {
		q--
	}
	return q
}

// blurCircleInset is the horizontal cut a corner circle takes from one side at
// the given distance from its centre. The distance is taken to the row's outer
// edge, so a pixel included in the region never reaches past the curve.
func blurCircleInset(radius int32, distance float64) int32 {
	if distance <= 0 {
		return 0
	}
	if distance >= float64(radius) {
		return radius
	}
	r := float64(radius)
	return int32(math.Ceil(r - math.Sqrt(r*r-distance*distance)))
}

func clampBlurRadius(radius, limit int32) int32 {
	if radius < 0 {
		return 0
	}
	if radius > limit {
		return limit
	}
	return radius
}
