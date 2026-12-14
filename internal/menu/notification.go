package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// notificationDeleteBox is the dismiss button's box relative to the card's
// top-left corner. It stays inside the inset card at the row's right edge.
func notificationDeleteBox(cardWidth, rowHeight int32) (left, top, size int32) {
	size = theme.NotifyHistoryDeleteSize
	left = cardWidth - theme.MenuBoxInset - 10 - size
	top = (rowHeight - size) / 2
	return left, top, size
}

// drawNotificationRow paints one two-line notification card inset inside the
// history row: a 13/600 title with the 10/400 relative time on the same line,
// and an optional 12/400 body. A title with no body centres alone. A critical
// card keeps the 2 px danger accent. Static rows are the empty state and use
// only Label.
func (m *Menu) drawNotificationRow(canvas *render.Canvas, item Item, hovered, deleteHovered bool, card rect,
	top, rowHeight int32, scale int32, withContent func(color.RGBA) color.RGBA,
	fillRow func(top, height int32, col color.RGBA)) {
	set := m.cardFace(m.faces.Small)
	ascent, descent, _ := set.Metrics()
	if item.Static {
		label := fitText(set, item.Label, card.w-2*theme.MenuBoxInset*scale)
		labelWidth := int32(set.MeasureString(label))
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(set, card.x+(card.w-labelWidth)/2, baseline,
			label, withContent(theme.MenuSecondaryForeground))
		return
	}

	boxInset := theme.MenuBoxInset * scale
	boxGapY := 3 * scale
	boxX := card.x + boxInset
	boxY := top + boxGapY
	boxW := card.w - 2*boxInset
	boxH := rowHeight - 2*boxGapY
	radius := theme.NotifyHistoryCardRadiusValue() * scale
	// The resting frosted card stays unchanged on hover; only the title and the
	// dismiss glyph brighten.
	canvas.FillAndStrokeRoundRect(boxX, boxY, boxW, boxH,
		radius, radius, radius, radius, theme.MenuBorderWidth*scale,
		withContent(theme.MenuBoxFill), withContent(theme.MenuDivider))
	if item.Critical {
		canvas.FillRoundRectSegment(boxX, boxY, boxW, boxH,
			radius, radius, radius, radius,
			boxX+theme.MenuBorderWidth*scale, boxY, theme.NotifyAccentWidth*scale, boxH,
			withContent(theme.NotifyUrgencyCritical))
	}

	left := boxX + 12*scale
	if item.Critical {
		left = boxX + 14*scale
	}
	deleteLeft, deleteTop, deleteSize := notificationDeleteBox(card.w/scale, rowHeight/scale)
	textRight := card.x + deleteLeft*scale - 8*scale

	title := m.cardFace(m.faces.Title)
	body := m.cardFace(m.faces.Primary)
	tiny := m.cardFace(m.faces.Tiny)
	if tiny == nil {
		tiny = body
	}
	drawLine := func(set *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		lineAscent, lineDescent, _ := set.Metrics()
		baseline := lineTop + (lineHeight+int32(lineAscent)-int32(lineDescent))/2
		canvas.DrawString(set, x, baseline, text, withContent(colour))
	}

	titleText := item.Label
	if titleText == "" {
		titleText = "notification"
	}
	titleColour := theme.MenuForeground
	if hovered {
		titleColour = theme.MenuHoverForeground
	}
	timeText := item.Trailing
	timeWidth := int32(0)
	if timeText != "" {
		timeWidth = int32(tiny.MeasureString(timeText))
	}
	titleWidth := textRight - left - timeWidth
	if timeText != "" {
		titleWidth -= 8 * scale
	}

	if item.Detail == "" {
		lineHeight := theme.NotifyTitleLine * scale
		lineTop := boxY + (boxH-lineHeight)/2
		drawLine(title, left, lineTop, lineHeight,
			fitText(title, titleText, titleWidth), titleColour)
		if timeText != "" {
			drawLine(tiny, textRight-timeWidth, lineTop, lineHeight,
				timeText, theme.MenuSecondaryForeground)
		}
		drawNotificationClose(canvas, m.faces, card.x+deleteLeft*scale, top+deleteTop*scale,
			deleteSize*scale, scale, hovered, deleteHovered, withContent)
		return
	}

	const titleLine int32 = 18
	const bodyLine int32 = 16
	const gap int32 = 4
	textTop := boxY + (boxH-(titleLine+gap+bodyLine)*scale)/2
	titleTop := textTop
	bodyTop := titleTop + (titleLine+gap)*scale
	drawLine(title, left, titleTop, titleLine*scale,
		fitText(title, titleText, titleWidth), titleColour)
	drawLine(body, left, bodyTop, bodyLine*scale,
		fitText(body, item.Detail, textRight-left), theme.NotifyBodyForeground)
	if timeText != "" {
		drawLine(tiny, textRight-timeWidth, titleTop, titleLine*scale,
			timeText, theme.MenuSecondaryForeground)
	}
	drawNotificationClose(canvas, m.faces, card.x+deleteLeft*scale, top+deleteTop*scale,
		deleteSize*scale, scale, hovered, deleteHovered, withContent)
}

// notificationCloseRune picks the MDI close when the installed CaskaydiaCove
// face has it, otherwise the card close glyph.
func notificationCloseRune(faces *render.FaceSet) rune {
	if faces != nil && faces.HasIcon(theme.NotifyHistoryCloseGlyph) {
		return theme.NotifyHistoryCloseGlyph
	}
	return theme.NotifyHistoryCloseLegacy
}

// drawNotificationClose paints the card's dismiss button: quiet at rest, a
// little brighter while its card is hovered, and the danger red glyph when the
// button itself is under the pointer. The danger tone never turns gray and the
// button never fills.
func drawNotificationClose(canvas *render.Canvas, faces *render.FaceSet, left, top, size, scale int32,
	cardHovered, hovered bool, withContent func(color.RGBA) color.RGBA) {
	if faces == nil || faces.Icon == nil {
		return
	}
	set := &render.FaceSet{Primary: faces.Icon, Fallback: faces.Fallback}
	colour := theme.MenuDimForeground
	switch {
	case hovered:
		colour = theme.NotifyUrgencyCritical
	case cardHovered:
		colour = theme.MenuSecondaryForeground
	}
	glyph := string(notificationCloseRune(faces))
	width := int32(faces.Icon.MeasureString(glyph))
	ascent, descent, _ := set.Metrics()
	x := left + (size-width)/2
	baseline := top + (size+int32(ascent)-int32(descent))/2
	canvas.DrawString(set, x, baseline, glyph, withContent(colour))
}
