package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// drawFrostedRow paints the shared empty state or inset panel and returns
// the panel bounds and the left edge of its content.
func (m *Menu) drawFrostedRow(canvas *render.Canvas, item Item, card rect,
	top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA) (rect, int32) {
	if item.Static {
		set := m.cardFace(m.faces.Small)
		label := fitText(set, item.Label, card.w-2*theme.MenuBoxInset*scale)
		x := card.x + (card.w-int32(set.MeasureString(label)))/2
		drawCardLine(canvas, set, x, top, rowHeight, label, withContent(theme.MenuSecondaryForeground))
		return rect{}, 0
	}
	inset, gap := theme.MenuBoxInset*scale, 3*scale
	box := rect{x: card.x + inset, y: top + gap, w: card.w - 2*inset, h: rowHeight - 2*gap}
	radius := theme.MenuPanelRadiusValue() * scale
	accent, accented := theme.MenuForeground, item.FeedUnread
	if item.Notification {
		radius = theme.NotifyHistoryCardRadiusValue() * scale
		accent, accented = theme.NotifyUrgencyCritical, item.Critical
	}
	border := theme.MenuBorderWidth * scale
	canvas.FillAndStrokeRoundRect(box.x, box.y, box.w, box.h,
		radius, radius, radius, radius, border,
		withContent(theme.MenuBoxFill), withContent(theme.MenuDivider))
	left := box.x + 12*scale
	if accented {
		canvas.FillRoundRectSegment(box.x, box.y, box.w, box.h,
			radius, radius, radius, radius,
			box.x+border, box.y, theme.NotifyAccentWidth*scale, box.h, withContent(accent))
		left = box.x + 14*scale
	}
	return box, left
}

func drawCardLine(canvas *render.Canvas, face *render.FaceSet, x, top, height int32, text string, colour color.RGBA) {
	if face == nil {
		return
	}
	ascent, descent, _ := face.Metrics()
	canvas.DrawString(face, x, top+(height+int32(ascent)-int32(descent))/2, text, colour)
}

// feedActionBox is the per-card mark-read button's box relative to the card's
// top-left corner. It stays inside the inset card at the row's right edge.
func feedActionBox(cardWidth, rowHeight int32) (left, top, size int32) {
	return cardActionBox(cardWidth, rowHeight, theme.GitHubActionSize)
}

func cardActionBox(cardWidth, rowHeight, size int32) (int32, int32, int32) {
	return cardWidth - theme.MenuBoxInset - 10 - size, (rowHeight - size) / 2, size
}

// drawFeedRow paints one GitHub notification as an inset frosted-glass card:
// a metadata line with the subject-type glyph, owner/repo and relative time, a
// 13/600 title (12/400 and quieter once read) and an 11 px reason. Unread cards
// keep a crisp 2 px accent along their inside left edge and a per-card
// mark-read button at the right. Static rows are the calm centred empty state.
func (m *Menu) drawFeedRow(canvas *render.Canvas, item Item, hovered, actionHovered bool, card rect,
	top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA) {
	box, left := m.drawFrostedRow(canvas, item, card, top, rowHeight, scale, withContent)
	if item.Static {
		return
	}
	textRight := box.x + box.w - 12*scale
	actionLeft, actionTop, actionSize := int32(0), int32(0), int32(0)
	hasAction := item.ActionID != "" && item.ActionIcon != 0
	if hasAction {
		actionLeft, actionTop, actionSize = feedActionBox(card.w/scale, rowHeight/scale)
		textRight = card.x + actionLeft*scale - 8*scale
	}

	metaLine := 14 * scale
	titleLine := 18 * scale
	reasonLine := 14 * scale
	gapTitle := 3 * scale
	gapReason := 2 * scale
	textTop := box.y + (box.h-(metaLine+gapTitle+titleLine+gapReason+reasonLine))/2
	metaTop := textTop
	titleTop := metaTop + metaLine + gapTitle
	reasonTop := titleTop + titleLine + gapReason

	source := m.cardFace(m.faces.Tiny)
	if source == nil {
		source = m.cardFace(m.faces.Small)
	}
	metaLeft := left
	metaMax := textRight - left
	if source != nil {
		if item.Trailing != "" {
			timeWidth := int32(source.MeasureString(item.Trailing))
			drawCardLine(canvas, source, textRight-timeWidth, metaTop, metaLine, item.Trailing, withContent(theme.MenuSecondaryForeground))
			metaMax -= timeWidth + 8*scale
		}
		if item.FeedTypeIcon != 0 {
			glyphFace := m.cardFace(m.faces.EventIcon)
			if m.faces.EventIcon == nil {
				glyphFace = m.cardFace(m.faces.Icon)
			}
			glyph := string(item.FeedTypeIcon)
			glyphWidth := int32(glyphFace.MeasureString(glyph))
			glyphColour := theme.MenuSecondaryForeground
			if item.FeedUnread {
				glyphColour = theme.MenuForeground
			}
			drawCardLine(canvas, glyphFace, metaLeft, metaTop, metaLine, glyph, withContent(glyphColour))
			metaLeft += glyphWidth + 9*scale
			metaMax -= glyphWidth + 9*scale
		}
		drawCardLine(canvas, source, metaLeft, metaTop, metaLine,
			fitText(source, item.FeedSource, metaMax), withContent(theme.MenuSecondaryForeground))
	}

	title := m.cardFace(m.faces.Title)
	titleColour := theme.MenuForeground
	if item.FeedRead {
		title = m.cardFace(m.faces.Primary)
		titleColour = theme.MenuReadForeground
	}
	if hovered {
		titleColour = theme.MenuHoverForeground
	}
	drawCardLine(canvas, title, left, titleTop, titleLine,
		fitText(title, item.Label, textRight-left), withContent(titleColour))

	reason := m.cardFace(m.faces.Small)
	reasonColour := theme.MenuSecondaryForeground
	if item.FeedRead {
		reasonColour = theme.MenuDimForeground
	}
	if hovered {
		reasonColour = theme.MenuForeground
	}
	drawCardLine(canvas, reason, left, reasonTop, reasonLine,
		fitText(reason, item.FeedReason, textRight-left), withContent(reasonColour))

	if hasAction {
		m.drawFeedAction(canvas, item, hovered, actionHovered,
			card.x+actionLeft*scale, top+actionTop*scale, actionSize*scale, scale, withContent)
	}
}

// drawFeedAction paints one feed card's mark-read button: quiet at rest, a
// little brighter while its card is hovered, and the brightest neutral glyph
// when the button itself is under the pointer. There is no hover fill and the
// treatment stays monochrome: green belongs to live operational status only.
func (m *Menu) drawFeedAction(canvas *render.Canvas, item Item, cardHovered, hovered bool,
	left, top, size, scale int32, withContent func(color.RGBA) color.RGBA) {
	if m.faces == nil {
		return
	}
	face := m.faces.Icon
	if face == nil {
		face = m.faces.Action
	}
	if face == nil {
		return
	}
	colour := theme.MenuDimForeground
	if cardHovered {
		colour = theme.MenuSecondaryForeground
	}
	if hovered {
		colour = theme.MenuHoverForeground
	}
	set := &render.FaceSet{Primary: face, Fallback: m.faces.Fallback}
	glyph := string(item.ActionIcon)
	width := int32(set.MeasureString(glyph))
	ascent, descent, _ := set.Metrics()
	x := left + (size-width)/2
	baseline := top + (size+int32(ascent)-int32(descent))/2
	canvas.DrawString(set, x, baseline, glyph, withContent(colour))
}

// drawAvatarRow paints one activity event as an inset frosted-glass card: a
// 28 px circular initial on the left, @login on the first line with the relative
// time at the right, and the action on the second line. Static rows are the calm
// centred empty state.
func (m *Menu) drawAvatarRow(canvas *render.Canvas, item Item, hovered bool, card rect,
	top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA) {
	box, avatarX := m.drawFrostedRow(canvas, item, card, top, rowHeight, scale, withContent)
	if item.Static {
		return
	}
	avatarSize := theme.GitHubAvatarSize * scale
	centreX := avatarX + avatarSize/2
	centreY := box.y + box.h/2
	canvas.FillCircle(centreX, centreY, avatarSize/2, withContent(theme.MenuSelectedBackground))

	initialFace := m.cardFace(m.faces.Primary)
	initial := item.AvatarInitial
	if initial == "" {
		initial = "?"
	}
	if initialFace != nil {
		ascent, descent, _ := initialFace.Metrics()
		initialWidth := int32(initialFace.MeasureString(initial))
		canvas.DrawString(initialFace,
			centreX-initialWidth/2,
			centreY+(int32(ascent)-int32(descent))/2,
			initial, withContent(theme.MenuForeground))
	}

	textLeft := avatarX + avatarSize + 10*scale
	textRight := box.x + box.w - 12*scale
	login := m.cardFace(m.faces.Title)
	timeFace := m.cardFace(m.faces.Tiny)
	action := m.cardFace(m.faces.Small)

	loginLine := 18 * scale
	actionLine := 14 * scale
	gap := 2 * scale
	textTop := box.y + (box.h-(loginLine+gap+actionLine))/2
	actionTop := textTop + loginLine + gap

	labelWidth := textRight - textLeft
	if item.Trailing != "" && timeFace != nil {
		timeWidth := int32(timeFace.MeasureString(item.Trailing))
		drawCardLine(canvas, timeFace, textRight-timeWidth, textTop, loginLine, item.Trailing, withContent(theme.MenuSecondaryForeground))
		labelWidth -= timeWidth + 8*scale
	}
	loginColour := theme.MenuForeground
	actionColour := theme.MenuSecondaryForeground
	if hovered {
		loginColour = theme.MenuHoverForeground
		actionColour = theme.MenuForeground
	}
	drawCardLine(canvas, login, textLeft, textTop, loginLine,
		fitText(login, item.Label, labelWidth), withContent(loginColour))

	actionLeft := textLeft
	if item.AvatarGlyph != 0 {
		glyphFace := m.cardFace(m.faces.EventIcon)
		if m.faces.EventIcon == nil {
			glyphFace = m.cardFace(m.faces.Primary)
		}
		if glyphFace != nil {
			glyph := string(item.AvatarGlyph)
			glyphWidth := int32(glyphFace.MeasureString(glyph))
			drawCardLine(canvas, glyphFace, actionLeft, actionTop, actionLine, glyph, withContent(actionColour))
			actionLeft += glyphWidth + 9*scale
		}
	}
	drawCardLine(canvas, action, actionLeft, actionTop, actionLine,
		fitText(action, item.AvatarAction, textRight-actionLeft), withContent(actionColour))
}
