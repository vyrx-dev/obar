package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// notificationDeleteBox is the dismiss button's box relative to the card's
// top-left corner. It stays inside the inset card at the row's right edge.
func notificationDeleteBox(cardWidth, rowHeight int32) (left, top, size int32) {
	return cardActionBox(cardWidth, rowHeight, theme.NotifyHistoryDeleteSize)
}

// drawNotificationRow paints one two-line notification card inset inside the
// history row: a 13/600 title with the 10/400 relative time on the same line,
// and an optional 12/400 body. A title with no body centres alone. A critical
// card keeps the 2 px danger accent. Static rows are the empty state and use
// only Label.
func (m *Menu) drawNotificationRow(canvas *render.Canvas, item Item, hovered, deleteHovered bool, card rect,
	top, rowHeight int32, scale int32, withContent func(color.RGBA) color.RGBA) {
	box, left := m.drawFrostedRow(canvas, item, card, top, rowHeight, scale, withContent)
	if item.Static {
		return
	}
	deleteLeft, deleteTop, deleteSize := notificationDeleteBox(card.w/scale, rowHeight/scale)
	textRight := card.x + deleteLeft*scale - 8*scale

	title := m.cardFace(m.faces.Title)
	body := m.cardFace(m.faces.Primary)
	tiny := m.cardFace(m.faces.Tiny)
	if tiny == nil {
		tiny = body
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

	titleHeight := theme.NotifyTitleLine * scale
	titleTop := box.y + (box.h-titleHeight)/2
	if item.Detail != "" {
		titleHeight = 18 * scale
		bodyHeight, gap := 16*scale, 4*scale
		titleTop = box.y + (box.h-titleHeight-gap-bodyHeight)/2
		drawCardLine(canvas, body, left, titleTop+titleHeight+gap, bodyHeight,
			fitText(body, item.Detail, textRight-left), withContent(theme.NotifyBodyForeground))
	}
	drawCardLine(canvas, title, left, titleTop, titleHeight,
		fitText(title, titleText, titleWidth), withContent(titleColour))
	if timeText != "" {
		drawCardLine(canvas, tiny, textRight-timeWidth, titleTop, titleHeight,
			timeText, withContent(theme.MenuSecondaryForeground))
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
