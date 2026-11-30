package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// mediaCompactIcon is the headphones glyph that leads the compact media label.
// It comes from the same 13 px icon face as every other module glyph, so the
// bar needs no extra face.
const mediaCompactIcon rune = '\uF025'

// mediaCompactTitleRunes caps the compact title before the width ellipsis, so a
// long song name never sprawls even on a wide bar. The full label keeps its
// 55-rune cap.
const mediaCompactTitleRunes = 32

// DrawMedia draws the centred media label between the workspace cells and the
// right-side chain and returns its text bounds. The label is limited to the
// symmetric free space around the bar centre and ellipsised with an ellipsis
// when it does not fit, so the right chain never moves. Nothing is drawn when
// there is no usable label. compact selects the title-only form with the music
// note; label and title are its two sources.
func DrawMedia(canvas *render.Canvas, faces *render.FaceSet, scale, workspaceRight, rightChainLeft int32, label, title string, paused, compact bool) (int32, int32) {
	label = MediaLabel(faces, canvas.W, workspaceRight, rightChainLeft, scale, label, title, compact)
	if label == "" {
		return 0, 0
	}
	width := MediaTextWidth(faces, scale, label, compact)
	x := (canvas.W - width) / 2
	DrawMediaText(canvas, faces, scale, x, label, paused, compact)
	return x, x + width
}

// MediaLabel returns the ellipsised label that fits the free space around the
// bar centre, or an empty string when no usable label remains. compact asks for
// the title-only form; it is used only when the track has a title and the icon
// face can draw the headphones, otherwise the full label is kept. The compact
// title is capped at 32 runes before the width ellipsis.
func MediaLabel(faces *render.FaceSet, barWidth, workspaceRight, rightChainLeft, scale int32, label, title string, compact bool) string {
	if faces == nil || label == "" {
		return ""
	}
	gap := theme.ModuleTextGap * scale
	half := mediaHalfWidth(barWidth, workspaceRight, rightChainLeft, gap)
	if half <= 0 {
		return ""
	}
	budget := int(2 * half)
	measure := func(text string) int { return faces.MeasureStringBold(text) }
	if compact && title != "" && hasModuleIcon(faces, mediaCompactIcon) {
		if ink, ok := mediaCompactInk(faces); ok {
			budget -= int(ink) + int(iconValueGap*scale)
			if budget <= 0 {
				return ""
			}
			return ellipsize(measure, capMediaTitle(title), budget)
		}
	}
	return ellipsize(measure, label, budget)
}

// MediaTextWidth returns the drawn width of an already ellipsised media label.
// The compact form adds the headphones' ink and its 4 px ink gap.
func MediaTextWidth(faces *render.FaceSet, scale int32, label string, compact bool) int32 {
	if faces == nil || label == "" {
		return 0
	}
	width := int32(faces.MeasureStringBold(label))
	if compact && hasModuleIcon(faces, mediaCompactIcon) {
		if ink, ok := mediaCompactInk(faces); ok {
			width += ink + iconValueGap*scale
		}
	}
	return width
}

// DrawMediaText draws an already ellipsised media label with its left ink at x
// and returns its width. Layout assembly uses it to place the label inside a
// measured section group without re-centring it. compact draws the headphones,
// a 4 px ink gap and the title in the same tone as the text.
func DrawMediaText(canvas *render.Canvas, faces *render.FaceSet, scale, x int32, label string, paused, compact bool) int32 {
	if faces == nil || label == "" {
		return 0
	}
	foreground := mediaForeground(paused)
	baseline := textBaseline(canvas, faces, "0", scale)
	if compact && hasModuleIcon(faces, mediaCompactIcon) {
		if bounds, ok := faces.IconBounds(mediaCompactIcon); ok {
			inkWidth := int32(bounds.Dx())
			center := canvas.H / 2
			if minY, maxY, ok := faces.InkExtent("0"); ok {
				center = baseline + int32(minY+maxY)/2
			}
			iconBaseline := center - int32(bounds.Min.Y+bounds.Max.Y)/2
			canvas.DrawStringIcon(faces, x-int32(bounds.Min.X), iconBaseline, string(mediaCompactIcon), foreground)
			textX := x + inkWidth + iconValueGap*scale
			canvas.DrawStringBold(faces, textX, baseline, label, foreground)
			return textX + int32(faces.MeasureStringBold(label)) - x
		}
	}
	canvas.DrawStringBold(faces, x, baseline, label, foreground)
	return int32(faces.MeasureStringBold(label))
}

// mediaCompactInk returns the headphones' ink width, so the label budget and
// the drawn width both reserve exactly what the glyph covers.
func mediaCompactInk(faces *render.FaceSet) (int32, bool) {
	bounds, ok := faces.IconBounds(mediaCompactIcon)
	if !ok {
		return 0, false
	}
	return int32(bounds.Dx()), true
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

// capMediaTitle limits the compact title to mediaCompactTitleRunes runes,
// replacing the last rune with an ellipsis when it had to cut. It runs before
// the width ellipsis so the rune cap owns the title and the free centre only
// refines it.
func capMediaTitle(text string) string {
	runes := []rune(text)
	if len(runes) <= mediaCompactTitleRunes {
		return text
	}
	return string(runes[:mediaCompactTitleRunes-1]) + "…"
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
