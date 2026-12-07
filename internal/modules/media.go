package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// mediaIcon is the headphones glyph that leads the media label in both display
// modes. It comes from the same 13 px icon face as every other module glyph, so
// the bar needs no extra face.
const mediaIcon rune = '\uF025'

// mediaTitleRunes caps the title drawn beside the headphones, so a long song
// name never sprawls even on a wide bar.
const mediaTitleRunes = 32

// mediaIconOnlyLabel is what MediaLabel returns in compact mode: the label is
// the headphones alone. Keeping it non-empty means the module still has a hit
// box and a width, while DrawMediaText knows not to add a title after it.
var mediaIconOnlyLabel = string(mediaIcon)

// MediaLabel returns the label that fits the free space around the bar centre,
// or an empty string when no usable label remains. Normal mode returns the song
// title, capped at mediaTitleRunes runes, so the bar draws `headphones title`.
// Compact mode returns mediaIconOnlyLabel so the module collapses to the
// headphones. Without the glyph it falls back to the full `artist • title`
// text, because a text-only label cannot show an icon-only state.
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
	ink, hasIcon := mediaIconInk(faces)
	if !hasIcon {
		return ellipsize(measure, label, budget)
	}
	if compact {
		if int(ink) > budget {
			return ""
		}
		return mediaIconOnlyLabel
	}
	budget -= int(ink) + int(iconValueGap*scale)
	if budget <= 0 {
		return ""
	}
	text := title
	if text == "" {
		// A player without a title keeps its full label; the upstream 55-rune
		// cap already bounds it.
		return ellipsize(measure, label, budget)
	}
	return ellipsize(measure, capMediaTitle(text), budget)
}

// MediaTextWidth returns the drawn width of an already resolved media label.
// The headphones' ink and their 4 px ink gap are included whenever the label
// carries text beside them.
func MediaTextWidth(faces *render.FaceSet, scale int32, label string) int32 {
	if faces == nil || label == "" {
		return 0
	}
	ink, hasIcon := mediaIconInk(faces)
	if label == mediaIconOnlyLabel {
		if !hasIcon {
			return 0
		}
		return ink
	}
	width := int32(faces.MeasureStringBold(label))
	if hasIcon {
		width += ink + iconValueGap*scale
	}
	return width
}

// DrawMediaText draws an already resolved media label with its left ink at x
// and returns its width. The headphones lead in both modes; compact passes
// mediaIconOnlyLabel, so no title follows them.
func DrawMediaText(canvas *render.Canvas, faces *render.FaceSet, scale, x int32, label string, paused bool) int32 {
	if faces == nil || label == "" {
		return 0
	}
	foreground := mediaForeground(paused)
	baseline := textBaseline(canvas, faces, "0", scale)
	inkWidth := int32(0)
	textX := x
	if bounds, ok := faces.IconBounds(mediaIcon); ok {
		inkWidth = int32(bounds.Dx())
		center := canvas.H / 2
		if minY, maxY, ok := faces.InkExtent("0"); ok {
			center = baseline + int32(minY+maxY)/2
		}
		iconBaseline := center - int32(bounds.Min.Y+bounds.Max.Y)/2
		canvas.DrawStringIcon(faces, x-int32(bounds.Min.X), iconBaseline, string(mediaIcon), foreground)
		textX = x + inkWidth + iconValueGap*scale
	}
	if label == mediaIconOnlyLabel {
		return inkWidth
	}
	if inkWidth == 0 {
		textX = x
	}
	canvas.DrawStringBold(faces, textX, baseline, label, foreground)
	return textX + int32(faces.MeasureStringBold(label)) - x
}

// mediaIconInk returns the headphones' ink width, so the label budget and the
// drawn width both reserve exactly what the glyph covers.
func mediaIconInk(faces *render.FaceSet) (int32, bool) {
	bounds, ok := faces.IconBounds(mediaIcon)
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

// capMediaTitle limits the title to mediaTitleRunes runes, replacing the last
// rune with an ellipsis when it had to cut. It runs before the width ellipsis
// so the rune cap owns the title and the free centre only refines it.
func capMediaTitle(text string) string {
	runes := []rune(text)
	if len(runes) <= mediaTitleRunes {
		return text
	}
	return string(runes[:mediaTitleRunes-1]) + "…"
}

// ellipsize cuts text until it plus an ellipsis fits maxWidth. It keeps the
// module's rule that a label with no room for even one glyph is hidden, while
// render.Ellipsize handles the single-pass rune walk.
func ellipsize(measure func(string) int, text string, maxWidth int) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	fitted := render.Ellipsize(func(r rune) int32 { return int32(measure(string(r))) }, text, int32(maxWidth))
	if fitted == "…" {
		return ""
	}
	return fitted
}
