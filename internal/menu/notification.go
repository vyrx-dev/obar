package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// drawNotificationRow paints one two-line notification-history row: a 13/600
// title with the 10/400 relative time on the same line, and a 12/400 body.
// There is no source/app line, matching the on-screen toast. A title with no
// body centres alone in the 52 px row; a critical row keeps the 2 px danger
// accent. Static rows are the "… N more"/empty line and use only Label.
func (m *Menu) drawNotificationRow(canvas *render.Canvas, item Item, hovered bool, card rect,
	top, rowHeight int32, scale int32, withContent func(color.RGBA) color.RGBA,
	fillRow func(top, height int32, col color.RGBA)) {
	if hovered {
		fillRow(top, rowHeight, withContent(theme.MenuHoverBackground))
	}
	left := card.x + 14*scale
	right := card.x + card.w - 14*scale
	deleteSize := theme.NotifyHistoryDeleteSize * scale
	deleteLeft := right - deleteSize
	textRight := deleteLeft - 8*scale
	if item.Static {
		set := m.cardFace(m.faces.Small)
		ascent, descent, _ := set.Metrics()
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(set, left, baseline,
			fitText(set, item.Label, right-left), withContent(theme.MenuSecondaryForeground))
		return
	}
	if item.Critical {
		accentX := card.x + theme.MenuBorderWidth*scale
		canvas.FillRect(accentX, top, theme.NotifyAccentWidth*scale, rowHeight,
			withContent(theme.NotifyUrgencyCritical))
	}

	title := m.cardFace(m.faces.Title)
	body := m.cardFace(m.faces.Primary)
	tiny := m.cardFace(m.faces.Tiny)
	if tiny == nil {
		tiny = body
	}
	drawLine := func(set *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		ascent, descent, _ := set.Metrics()
		baseline := lineTop + (lineHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(set, x, baseline, text, withContent(colour))
	}

	titleText := item.Label
	if titleText == "" {
		titleText = "notification"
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
		lineTop := top + (rowHeight-theme.NotifyTitleLine*scale)/2
		drawLine(title, left, lineTop, theme.NotifyTitleLine*scale,
			fitText(title, titleText, titleWidth), theme.MenuForeground)
		if timeText != "" {
			drawLine(tiny, textRight-timeWidth, lineTop, theme.NotifyTitleLine*scale,
				timeText, theme.MenuSecondaryForeground)
		}
		drawNotificationTrash(canvas, m.faces, card, top, rowHeight, deleteLeft, deleteSize, hovered, withContent)
		return
	}

	const titleLine int32 = 18
	const bodyLine int32 = 16
	const gap int32 = 4
	textTop := top + (rowHeight-(titleLine+gap+bodyLine)*scale)/2
	titleTop := textTop
	bodyTop := titleTop + (titleLine+gap)*scale
	drawLine(title, left, titleTop, titleLine*scale,
		fitText(title, titleText, titleWidth), theme.MenuForeground)
	drawLine(body, left, bodyTop, bodyLine*scale,
		fitText(body, item.Detail, textRight-left), theme.NotifyBodyForeground)
	if timeText != "" {
		drawLine(tiny, textRight-timeWidth, titleTop, titleLine*scale, timeText, theme.MenuSecondaryForeground)
	}
	drawNotificationTrash(canvas, m.faces, card, top, rowHeight, deleteLeft, deleteSize, hovered, withContent)
}

// notificationTrashRune picks the MDI trash when the installed CaskaydiaCove
// face has it, otherwise the card close glyph.
func notificationTrashRune(faces *render.FaceSet) rune {
	if faces != nil && faces.HasIcon(theme.NotifyHistoryTrashGlyph) {
		return theme.NotifyHistoryTrashGlyph
	}
	return theme.NotifyHistoryTrashFallback
}

func drawNotificationTrash(canvas *render.Canvas, faces *render.FaceSet, card rect, top, rowHeight, left, size int32,
	hovered bool, withContent func(color.RGBA) color.RGBA) {
	if faces == nil || faces.Icon == nil {
		return
	}
	colour := theme.MenuArtGlyph
	if hovered {
		colour = theme.NotifyUrgencyCritical
	}
	set := &render.FaceSet{Primary: faces.Icon, Fallback: faces.Fallback}
	glyph := string(notificationTrashRune(faces))
	width := int32(faces.Icon.MeasureString(glyph))
	ascent, descent, _ := set.Metrics()
	x := left + (size-width)/2
	baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
	canvas.DrawString(set, x, baseline, glyph, withContent(colour))
}
