package render

import "unicode/utf8"

// Ellipsize shortens text until it fits maxWidth, ending it with an ellipsis.
// It walks the runes once and tracks the last cut point that leaves room for
// the ellipsis, stopping as soon as the budget is exceeded. A width too small
// for the ellipsis itself returns "".
func Ellipsize(measure func(rune) int32, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	const ellipsis = '…'
	maxW := int64(maxWidth)
	ellipsisWidth := int64(measure(ellipsis))
	total := int64(0)
	cut := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		runeWidth := int64(measure(r))
		if total+runeWidth > maxW {
			if ellipsisWidth > maxW {
				return ""
			}
			return text[:cut] + string(ellipsis)
		}
		total += runeWidth
		i += size
		if total+ellipsisWidth <= maxW {
			cut = i
		}
	}
	return text
}

// EllipsizeMiddle keeps the start and end of text and puts the ellipsis in the
// middle, so a long device name still reads as both its family and its kind.
// Rune widths are measured once; the loop then grows the kept head and tail
// against the remaining budget, never exceeding maxWidth.
func EllipsizeMiddle(measure func(rune) int32, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	maxW := int64(maxWidth)
	runes := []rune(text)
	widths := make([]int64, len(runes))
	total := int64(0)
	for index, r := range runes {
		widths[index] = int64(measure(r))
		total += widths[index]
	}
	if total <= maxW {
		return text
	}
	const ellipsis = '…'
	ellipsisWidth := int64(measure(ellipsis))
	if ellipsisWidth > maxW {
		return ""
	}
	budget := maxW - ellipsisWidth
	head, tail := 0, 0
	headWidth, tailWidth := int64(0), int64(0)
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
