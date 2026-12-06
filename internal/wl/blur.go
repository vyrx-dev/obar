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

	rects := make([]InputRect, 0, h)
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
	return int32(math.Ceil(float64(radius) - math.Sqrt(float64(radius*radius)-distance*distance)))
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
