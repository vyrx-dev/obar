package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// drawNotificationRow paints one three-line notification-history row. The
// source, title, body and relative time share the 42 px row; a critical row
// keeps the same 2 px danger accent as the on-screen toast. Static rows are
// the "… N more" and empty-state lines and use only Label.
func (m *Menu) drawNotificationRow(canvas *render.Canvas, item Item, hovered bool, card rect,
	top, rowHeight, contentX, contentW, rightEdge, scale int32,
	withContent func(color.RGBA) color.RGBA, fillRow func(top, height int32, col color.RGBA)) {
	if hovered {
		fillRow(top, rowHeight, withContent(theme.MenuHoverBackground))
	}
	if item.Static {
		set := m.cardFace(m.faces.Small)
		ascent, descent, _ := set.Metrics()
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(set, contentX, baseline,
			fitText(set, item.Label, contentW), withContent(theme.MenuSecondaryForeground))
		return
	}
	if item.Critical {
		accentX := card.x + theme.MenuBorderWidth*scale
		canvas.FillRect(accentX, top, theme.NotifyAccentWidth*scale, rowHeight,
			withContent(theme.NotifyUrgencyCritical))
	}

	small := m.cardFace(m.faces.Small)
	title := m.cardFace(m.faces.Bold)
	tiny := m.cardFace(m.faces.Tiny)
	if tiny == nil {
		tiny = small
	}
	timeText := item.Trailing
	timeWidth := int32(0)
	if timeText != "" {
		timeWidth = int32(tiny.MeasureString(timeText))
	}
	sourceWidth := contentW - timeWidth
	if timeText != "" {
		sourceWidth -= 8 * scale
	}
	source := item.Source
	if source == "" {
		source = "notification"
	}
	titleText := item.Label
	if titleText == "" {
		titleText = "notification"
	}

	sourceTop := top + 2*scale
	titleTop := top + 14*scale
	bodyTop := top + 29*scale
	sourceLine := 12 * scale
	titleLine := 15 * scale
	bodyLine := 13 * scale
	drawLine := func(set *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		ascent, descent, _ := set.Metrics()
		baseline := lineTop + (lineHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(set, x, baseline, text, withContent(colour))
	}
	drawLine(small, contentX, sourceTop, sourceLine,
		fitText(small, source, sourceWidth), theme.MenuSecondaryForeground)
	drawLine(title, contentX, titleTop, titleLine,
		fitText(title, titleText, contentW), theme.MenuForeground)
	drawLine(small, contentX, bodyTop, bodyLine,
		fitText(small, item.Detail, contentW), theme.NotifyBodyForeground)
	if timeText != "" {
		drawLine(tiny, rightEdge-timeWidth, sourceTop, sourceLine, timeText, theme.MenuSecondaryForeground)
	}
}
