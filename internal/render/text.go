package render

// Ellipsize shortens text until it fits maxWidth, ending it with an ellipsis.
// It walks the runes once and sums their widths, so a multi-byte character is
// never split and a long label costs one pass instead of re-measuring every
// shrinking prefix. A width too small for the ellipsis itself returns "".
func Ellipsize(measure func(rune) int32, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	total := int32(0)
	for _, r := range text {
		total += measure(r)
	}
	if total <= maxWidth {
		return text
	}
	const ellipsis = '…'
	ellipsisWidth := measure(ellipsis)
	if ellipsisWidth > maxWidth {
		return ""
	}
	width := int32(0)
	cut := 0
	for index, r := range text {
		runeWidth := measure(r)
		if width+runeWidth+ellipsisWidth > maxWidth {
			break
		}
		width += runeWidth
		cut = index + len(string(r))
	}
	return text[:cut] + string(ellipsis)
}

// EllipsizeMiddle keeps the start and end of text and puts the ellipsis in the
// middle, so a long device name still reads as both its family and its kind.
// Rune widths are measured once; the loop then grows the kept head and tail
// against the remaining budget, never exceeding maxWidth.
func EllipsizeMiddle(measure func(rune) int32, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	runes := []rune(text)
	widths := make([]int32, len(runes))
	total := int32(0)
	for index, r := range runes {
		widths[index] = measure(r)
		total += widths[index]
	}
	if total <= maxWidth {
		return text
	}
	const ellipsis = '…'
	ellipsisWidth := measure(ellipsis)
	if ellipsisWidth > maxWidth {
		return ""
	}
	budget := maxWidth - ellipsisWidth
	head, tail := 0, 0
	headWidth, tailWidth := int32(0), int32(0)
	for head+tail < len(runes) {
		if head <= tail {
			width := widths[head]
			if headWidth+tailWidth+width > budget {
				break
			}
			headWidth += width
			head++
			continue
		}
		width := widths[len(runes)-1-tail]
		if headWidth+tailWidth+width > budget {
			break
		}
		tailWidth += width
		tail++
	}
	return string(runes[:head]) + string(ellipsis) + string(runes[len(runes)-tail:])
}
