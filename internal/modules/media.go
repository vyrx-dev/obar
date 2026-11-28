package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawMedia draws the centred media label between the workspace cells and the
// right-side chain and returns its text bounds. The label is limited to the
// symmetric free space around the bar centre and ellipsised with an ellipsis
// when it does not fit, so the right chain never moves. Nothing is drawn when
// there is no usable label.
func DrawMedia(canvas *render.Canvas, faces *render.FaceSet, scale, workspaceRight, rightChainLeft int32, label string, paused bool) (int32, int32) {
	label = MediaLabel(faces, canvas.W, workspaceRight, rightChainLeft, scale, label)
	if label == "" {
		return 0, 0
	}
	width := int32(faces.MeasureStringBold(label))
	x := (canvas.W - width) / 2
	DrawMediaText(canvas, faces, scale, x, label, paused)
	return x, x + width
}

// MediaLabel returns the ellipsised label that fits the free space around the
// bar centre, or an empty string when no usable label remains.
func MediaLabel(faces *render.FaceSet, barWidth, workspaceRight, rightChainLeft, scale int32, label string) string {
	if faces == nil || label == "" {
		return ""
	}
	gap := theme.ModuleTextGap * scale
	half := mediaHalfWidth(barWidth, workspaceRight, rightChainLeft, gap)
	if half <= 0 {
		return ""
	}
	measure := func(text string) int { return faces.MeasureStringBold(text) }
	return ellipsize(measure, label, int(2*half))
}

// DrawMediaText draws an already ellipsised media label with its left ink at x
// and returns its width. Layout assembly uses it to place the label inside a
// measured section group without re-centring it.
func DrawMediaText(canvas *render.Canvas, faces *render.FaceSet, scale, x int32, label string, paused bool) int32 {
	if faces == nil || label == "" {
		return 0
	}
	width := int32(faces.MeasureStringBold(label))
	canvas.DrawStringBold(faces, x, textBaseline(canvas, faces, "0", scale), label, mediaForeground(paused))
	return width
}

// mediaHalfWidth is the space each side of the bar centre may use: the smaller
// of the gap after the workspace cells and the gap before the right chain. The
// text is always centred on the bar, so the nearer boundary sets both halves.
func mediaHalfWidth(barWidth, workspaceRight, rightChainLeft, gap int32) int32 {
	center := barWidth / 2
	half := center - (workspaceRight + gap)
	if rightHalf := (rightChainLeft - gap) - center; rightHalf < half {
		half = rightHalf
	}
	if half < 0 {
		return 0
	}
	return half
}

func mediaForeground(paused bool) color.RGBA {
	if paused {
		return theme.MediaPausedForeground
	}
	return theme.MediaForeground
}

// ellipsize cuts text until it plus an ellipsis fits maxWidth. It walks runes,
// so multi-byte characters are never split, and hides the label entirely when
// even one glyph and the ellipsis do not fit.
func ellipsize(measure func(string) int, text string, maxWidth int) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	if measure(text) <= maxWidth {
		return text
	}
	const ellipsis = "…"
	ellipsisWidth := measure(ellipsis)
	if maxWidth <= ellipsisWidth {
		return ""
	}

	cut := 0
	width := 0
	for index, r := range text {
		runeWidth := measure(string(r))
		if width+runeWidth+ellipsisWidth > maxWidth {
			break
		}
		width += runeWidth
		cut = index + len(string(r))
	}
	if cut == 0 {
		return ""
	}
	return text[:cut] + ellipsis
}
