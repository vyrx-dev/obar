package render

import (
	"image/color"
	"math"
)

// attachedNotch describes a top-attached notch silhouette whose body spans
// [x, x+w) x [y, y+h), with concave outer fillets ("ears") of radius earR
// flaring smoothly into the top edge y and convex bottom corners of radius botR.
type attachedNotch struct {
	x, y, w, h int32
	earR, botR int32
	stroke     int32 // >0 for inner fill boundary (inset on sides, ears & bottom; flush at top y)
}

func (n attachedNotch) containsOuter(fx, fy float64) bool {
	lx := fx - float64(n.x)
	ly := fy - float64(n.y)
	w := float64(n.w)
	h := float64(n.h)
	earR := float64(n.earR)
	botR := float64(n.botR)

	if ly < 0 || ly >= h {
		return false
	}
	if lx < -earR || lx >= w+earR {
		return false
	}
	// Top concave ears: outside of the quarter-circles centered at (-earR, earR)
	// and (w+earR, earR) with radius earR.
	if lx < 0 {
		if earR <= 0 || ly >= earR {
			return false
		}
		dx := lx + earR
		dy := ly - earR
		return dx*dx+dy*dy >= earR*earR
	}
	if lx >= w {
		if earR <= 0 || ly >= earR {
			return false
		}
		dx := lx - (w + earR)
		dy := ly - earR
		return dx*dx+dy*dy >= earR*earR
	}
	// Bottom convex corners.
	if botR > 0 && ly >= h-botR {
		if lx < botR {
			dx := lx - botR
			dy := ly - (h - botR)
			return dx*dx+dy*dy <= botR*botR
		}
		if lx >= w-botR {
			dx := lx - (w - botR)
			dy := ly - (h - botR)
			return dx*dx+dy*dy <= botR*botR
		}
	}
	return true
}

func (n attachedNotch) containsInner(fx, fy float64) bool {
	if n.stroke <= 0 {
		return n.containsOuter(fx, fy)
	}
	lx := fx - float64(n.x)
	ly := fy - float64(n.y)
	w := float64(n.w)
	h := float64(n.h)
	s := float64(n.stroke)
	earR := float64(n.earR)
	botR := float64(n.botR)

	// Top edge y stays flush (no top border); bottom is inset by s.
	if ly < 0 || ly >= h-s {
		return false
	}
	if lx < -earR || lx >= w+earR {
		return false
	}
	// Parallel offset of the concave ears: concentric circles centered at
	// (-earR, earR) and (w+earR, earR) with radius earR+s meet the vertical inner
	// walls lx=s and lx=w-s with exact C1 tangency at ly=earR.
	if earR > 0 && ly < earR {
		rIn := earR + s
		rInSq := rIn * rIn
		if lx < s {
			dx := lx + earR
			dy := ly - earR
			if dx*dx+dy*dy < rInSq {
				return false
			}
		}
		if lx >= w-s {
			dx := lx - (w + earR)
			dy := ly - earR
			if dx*dx+dy*dy < rInSq {
				return false
			}
		}
		return true
	}
	if lx < s || lx >= w-s {
		return false
	}
	innerBotR := botR - s
	if innerBotR > 0 && ly >= h-botR {
		if lx < botR {
			dx := lx - botR
			dy := ly - (h - botR)
			return dx*dx+dy*dy <= innerBotR*innerBotR
		}
		if lx >= w-botR {
			dx := lx - (w - botR)
			dy := ly - (h - botR)
			return dx*dx+dy*dy <= innerBotR*innerBotR
		}
	}
	return true
}

// FillAndStrokeAttachedNotch paints a top-attached notch silhouette with
// C1-continuous concave outer top fillets (ears) and convex bottom corners in a
// single 4x4 supersampled pass. There is no stroke along the top edge y so the
// notch merges seamlessly into the display bezel, and translucent fills never
// double-blend at the ear-to-body transition.
func (c *Canvas) FillAndStrokeAttachedNotch(x, y, w, h, earRadius, bottomRadius, strokeWidth int32, fill, stroke color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	botLimit := w / 2
	if h < botLimit {
		botLimit = h
	}
	botR := clampRadius(bottomRadius, botLimit)
	earR := clampRadius(earRadius, h-botR)

	hasStroke := strokeWidth > 0 && stroke.A > 0
	s := int32(0)
	if hasStroke {
		s = strokeWidth
	}

	fillPre := toPremul(fill)
	borderPre := fillPre
	if hasStroke {
		borderPre = premulOver(fillPre, toPremul(stroke))
	}

	notch := attachedNotch{
		x: x, y: y, w: w, h: h,
		earR:   earR,
		botR:   botR,
		stroke: s,
	}
	solidBorder := hasStroke && (int64(s)*2 >= int64(w) || int64(s) >= int64(h))

	visLeft, visTop, visRight, visBottom := c.clipRect(0, 0, c.W, c.H)
	if visLeft >= visRight || visTop >= visBottom {
		return
	}
	rowStart := clampInt64ToInt32(int64(visTop)-int64(y), 0, h)
	rowEnd := clampInt64ToInt32(int64(visBottom)-int64(y), 0, h)

	for row := rowStart; row < rowEnd; row++ {
		py := y + row

		switch {
		case earR > 0 && row < earR:
			// Concave ear band: curve moves inward (toward body) as row increases.
			dyTop := float64(earR - row)
			dyBot := float64(earR - (row + 1))
			rOut := float64(earR)
			rIn := float64(earR + s)

			outDx := math.Sqrt(max(0.0, rOut*rOut-dyTop*dyTop))
			inDx := math.Sqrt(max(0.0, rIn*rIn-dyBot*dyBot))

			leftStart := x - earR + int32(math.Floor(outDx))
			leftEnd := x - earR + int32(math.Ceil(inDx))
			rightStart := x + w + earR - int32(math.Ceil(inDx))
			rightEnd := x + w + earR - int32(math.Floor(outDx))

			if rightStart < leftEnd {
				c.fillNotchSpan(leftStart, rightEnd, py, visLeft, visRight, notch, solidBorder, fillPre, borderPre)
				continue
			}
			c.fillNotchSpan(leftStart, leftEnd, py, visLeft, visRight, notch, solidBorder, fillPre, borderPre)
			midCol := fillPre
			if solidBorder || (hasStroke && row >= h-s) {
				midCol = borderPre
			}
			c.fillPremulSpan(leftEnd, rightStart, py, visLeft, visRight, midCol)
			c.fillNotchSpan(rightStart, rightEnd, py, visLeft, visRight, notch, solidBorder, fillPre, borderPre)

		case botR > 0 && row >= h-botR:
			// Bottom convex corner band.
			outerLeftStart, outerLeftEnd := leftSpan(x, row, h, 0, botR)
			outerRightStart, outerRightEnd := rightSpan(x, w, row, h, 0, botR)

			if solidBorder || !hasStroke || row >= h-s {
				midCol := fillPre
				if solidBorder || (hasStroke && row >= h-s) {
					midCol = borderPre
				}
				c.fillNotchSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, notch, solidBorder, fillPre, borderPre)
				rightStart := max(outerRightStart, outerLeftEnd)
				if rightStart > outerLeftEnd {
					c.fillPremulSpan(outerLeftEnd, rightStart, py, visLeft, visRight, midCol)
				}
				c.fillNotchSpan(rightStart, outerRightEnd, py, visLeft, visRight, notch, solidBorder, fillPre, borderPre)
				continue
			}

			innerBotR := max(botR-s, int32(0))
			innerH := h - s
			innerLeftStart, innerLeftEnd := leftSpan(x+s, row, innerH, 0, innerBotR)
			innerRightStart, innerRightEnd := rightSpan(x+s, w-2*s, row, innerH, 0, innerBotR)

			c.fillNotchSpan(outerLeftStart, outerLeftEnd, py, visLeft, visRight, notch, false, fillPre, borderPre)
			cursor := outerLeftEnd
			if innerLeftStart > cursor {
				c.fillPremulSpan(cursor, innerLeftStart, py, visLeft, visRight, borderPre)
				cursor = innerLeftStart
			}
			if innerLeftEnd > cursor {
				c.fillNotchSpan(cursor, innerLeftEnd, py, visLeft, visRight, notch, false, fillPre, borderPre)
				cursor = innerLeftEnd
			}
			if innerRightStart > cursor {
				c.fillPremulSpan(cursor, innerRightStart, py, visLeft, visRight, fillPre)
				cursor = innerRightStart
			}
			if innerRightEnd > cursor {
				c.fillNotchSpan(cursor, innerRightEnd, py, visLeft, visRight, notch, false, fillPre, borderPre)
				cursor = innerRightEnd
			}
			if outerRightStart > cursor {
				c.fillPremulSpan(cursor, outerRightStart, py, visLeft, visRight, borderPre)
				cursor = outerRightStart
			}
			if outerRightEnd > cursor {
				c.fillNotchSpan(cursor, outerRightEnd, py, visLeft, visRight, notch, false, fillPre, borderPre)
			}

		default:
			// Straight vertical walls between ears and bottom corners: zero supersampling.
			if solidBorder || (hasStroke && row >= h-s) {
				c.fillPremulSpan(x, x+w, py, visLeft, visRight, borderPre)
				continue
			}
			if !hasStroke {
				c.fillPremulSpan(x, x+w, py, visLeft, visRight, fillPre)
				continue
			}
			c.fillPremulSpan(x, x+s, py, visLeft, visRight, borderPre)
			c.fillPremulSpan(x+s, x+w-s, py, visLeft, visRight, fillPre)
			c.fillPremulSpan(x+w-s, x+w, py, visLeft, visRight, borderPre)
		}
	}
}

func (c *Canvas) fillNotchSpan(first, last, py, visLeft, visRight int32, notch attachedNotch, solidBorder bool, fillPre, borderPre premulColor) {
	start := clampInt32(first, visLeft, visRight)
	end := clampInt32(last, visLeft, visRight)
	for px := start; px < end; px++ {
		fillCount := uint32(0)
		strokeCount := uint32(0)
		for sy := 0; sy < 4; sy++ {
			fy := float64(py) + (float64(sy)+0.5)/4
			for sx := 0; sx < 4; sx++ {
				fx := float64(px) + (float64(sx)+0.5)/4
				if !notch.containsOuter(fx, fy) {
					continue
				}
				if !solidBorder && notch.containsInner(fx, fy) {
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
