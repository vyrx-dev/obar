package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// feedActionBox is the per-card mark-read button's box relative to the card's
// top-left corner. It stays inside the inset card at the row's right edge.
func feedActionBox(cardWidth, rowHeight int32) (left, top, size int32) {
	size = theme.GitHubActionSize
	left = cardWidth - theme.MenuBoxInset - 10 - size
	top = (rowHeight - size) / 2
	return left, top, size
}

// drawFeedRow paints one GitHub notification as an inset frosted-glass card:
// a metadata line with the subject-type glyph, owner/repo and relative time, a
// 13/600 title (12/400 and quieter once read) and an 11 px reason. Unread cards
// keep a crisp 2 px accent along their inside left edge and a per-card
// mark-read button at the right. Static rows are the calm centred empty state.
func (m *Menu) drawFeedRow(canvas *render.Canvas, item Item, hovered, actionHovered bool, card rect,
	top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA,
	fillRow func(top, height int32, col color.RGBA)) {
	set := m.cardFace(m.faces.Small)
	if item.Static {
		if set == nil {
			return
		}
		ascent, descent, _ := set.Metrics()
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
	radius := theme.MenuPanelRadiusValue() * scale
	background := theme.MenuBoxFill
	canvas.FillAndStrokeRoundRect(boxX, boxY, boxW, boxH,
		radius, radius, radius, radius, theme.MenuBorderWidth*scale,
		withContent(background), withContent(theme.MenuDivider))

	if item.FeedUnread {
		border := theme.MenuBorderWidth * scale
		canvas.FillRoundRectSegment(boxX, boxY, boxW, boxH,
			radius, radius, radius, radius,
			boxX+border, boxY, theme.NotifyAccentWidth*scale, boxH,
			withContent(theme.MenuForeground))
	}

	left := boxX + 12*scale
	if item.FeedUnread {
		left = boxX + 14*scale
	}
	textRight := boxX + boxW - 12*scale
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
	textTop := boxY + (boxH-(metaLine+gapTitle+titleLine+gapReason+reasonLine))/2
	metaTop := textTop
	titleTop := metaTop + metaLine + gapTitle
	reasonTop := titleTop + titleLine + gapReason

	drawLine := func(face *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		if face == nil {
			return
		}
		ascent, descent, _ := face.Metrics()
		baseline := lineTop + (lineHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, x, baseline, text, withContent(colour))
	}

	source := m.cardFace(m.faces.Tiny)
	if source == nil {
		source = m.cardFace(m.faces.Small)
	}
	metaLeft := left
	metaMax := textRight - left
	if source != nil {
		if item.Trailing != "" {
			timeWidth := int32(source.MeasureString(item.Trailing))
			drawLine(source, textRight-timeWidth, metaTop, metaLine, item.Trailing,
				theme.MenuSecondaryForeground)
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
			drawLine(glyphFace, metaLeft, metaTop, metaLine, glyph, glyphColour)
			metaLeft += glyphWidth + 9*scale
			metaMax -= glyphWidth + 9*scale
		}
		drawLine(source, metaLeft, metaTop, metaLine,
			fitText(source, item.FeedSource, metaMax), theme.MenuSecondaryForeground)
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
	drawLine(title, left, titleTop, titleLine,
		fitText(title, item.Label, textRight-left), titleColour)

	reason := m.cardFace(m.faces.Small)
	reasonColour := theme.MenuSecondaryForeground
	if item.FeedRead {
		reasonColour = theme.MenuDimForeground
	}
	if hovered {
		reasonColour = theme.MenuForeground
	}
	drawLine(reason, left, reasonTop, reasonLine,
		fitText(reason, item.FeedReason, textRight-left), reasonColour)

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
	top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA,
	fillRow func(top, height int32, col color.RGBA)) {
	set := m.cardFace(m.faces.Small)
	if item.Static {
		if set == nil {
			return
		}
		ascent, descent, _ := set.Metrics()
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
	radius := theme.MenuPanelRadiusValue() * scale
	background := theme.MenuBoxFill
	canvas.FillAndStrokeRoundRect(boxX, boxY, boxW, boxH,
		radius, radius, radius, radius, theme.MenuBorderWidth*scale,
		withContent(background), withContent(theme.MenuDivider))

	avatarSize := theme.GitHubAvatarSize * scale
	avatarX := boxX + 12*scale
	centreX := avatarX + avatarSize/2
	centreY := boxY + boxH/2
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
	textRight := boxX + boxW - 12*scale
	login := m.cardFace(m.faces.Title)
	timeFace := m.cardFace(m.faces.Tiny)
	action := m.cardFace(m.faces.Small)

	loginLine := 18 * scale
	actionLine := 14 * scale
	gap := 2 * scale
	textTop := boxY + (boxH-(loginLine+gap+actionLine))/2
	actionTop := textTop + loginLine + gap

	drawLine := func(face *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		if face == nil {
			return
		}
		ascent, descent, _ := face.Metrics()
		canvas.DrawString(face, x, lineTop+(lineHeight+int32(ascent)-int32(descent))/2,
			text, withContent(colour))
	}

	labelWidth := textRight - textLeft
	if item.Trailing != "" && timeFace != nil {
		timeWidth := int32(timeFace.MeasureString(item.Trailing))
		drawLine(timeFace, textRight-timeWidth, textTop, loginLine, item.Trailing,
			theme.MenuSecondaryForeground)
		labelWidth -= timeWidth + 8*scale
	}
	loginColour := theme.MenuForeground
	actionColour := theme.MenuSecondaryForeground
	if hovered {
		loginColour = theme.MenuHoverForeground
		actionColour = theme.MenuForeground
	}
	drawLine(login, textLeft, textTop, loginLine,
		fitText(login, item.Label, labelWidth), loginColour)

	actionLeft := textLeft
	if item.AvatarGlyph != 0 {
		glyphFace := m.cardFace(m.faces.EventIcon)
		if m.faces.EventIcon == nil {
			glyphFace = m.cardFace(m.faces.Primary)
		}
		if glyphFace != nil {
			glyph := string(item.AvatarGlyph)
			glyphWidth := int32(glyphFace.MeasureString(glyph))
			drawLine(glyphFace, actionLeft, actionTop, actionLine, glyph, actionColour)
			actionLeft += glyphWidth + 9*scale
		}
	}
	drawLine(action, actionLeft, actionTop, actionLine,
		fitText(action, item.AvatarAction, textRight-actionLeft), actionColour)
}
