package menu

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// drawFeedRow paints one GitHub-style notification: a 10 px source line with
// the relative time at the right, a 13/600 title (12/400 and quieter once
// read) and an 11 px reason. The unread dot occupies its own column so read and
// unread rows keep the same text edge.
func (m *Menu) drawFeedRow(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale int32,
	hovered bool, withContent func(color.RGBA) color.RGBA, fillRow func(top, height int32, col color.RGBA)) {
	if hovered {
		fillRow(top, rowHeight, withContent(theme.MenuSelectedBackground))
	}
	left := card.x + 14*scale
	right := card.x + card.w - 14*scale
	if item.FeedUnread {
		canvas.FillCircle(left+3*scale, top+15*scale, 3*scale,
			withContent(theme.MenuForeground))
	}
	textLeft := left + 14*scale

	source := m.cardFace(m.faces.Tiny)
	if source == nil {
		source = m.cardFace(m.faces.Small)
	}
	title := m.cardFace(m.faces.Title)
	titleColour := theme.MenuForeground
	if item.FeedRead {
		title = m.cardFace(m.faces.Primary)
		titleColour = theme.MenuReadForeground
	}
	reason := m.cardFace(m.faces.Small)

	drawLine := func(face *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		if face == nil {
			return
		}
		ascent, descent, _ := face.Metrics()
		baseline := lineTop + (lineHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, x, baseline, text, withContent(colour))
	}

	sourceTop := top + 8*scale
	drawLine(source, textLeft, sourceTop, 14*scale,
		fitText(source, item.FeedSource, right-textLeft), theme.MenuSecondaryForeground)
	if item.Trailing != "" {
		timeWidth := int32(source.MeasureString(item.Trailing))
		drawLine(source, right-timeWidth, sourceTop, 14*scale, item.Trailing,
			theme.MenuSecondaryForeground)
	}

	titleTop := sourceTop + 18*scale
	titleWidth := right - textLeft
	if item.Trailing != "" {
		titleWidth = right - textLeft
	}
	drawLine(title, textLeft, titleTop, 18*scale,
		fitText(title, item.Label, titleWidth), titleColour)

	reasonTop := titleTop + 20*scale
	drawLine(reason, textLeft, reasonTop, 13*scale,
		fitText(reason, item.FeedReason, right-textLeft), theme.MenuSecondaryForeground)
}

// drawAvatarRow paints one activity event: a 28 px circular initial, @login on
// the first line with the relative time at the right, and the action on the
// second line.
func (m *Menu) drawAvatarRow(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale int32,
	hovered bool, withContent func(color.RGBA) color.RGBA, fillRow func(top, height int32, col color.RGBA)) {
	if hovered {
		fillRow(top, rowHeight, withContent(theme.MenuSelectedBackground))
	}
	left := card.x + 14*scale
	right := card.x + card.w - 14*scale
	size := theme.GitHubAvatarSize * scale
	centreX := left + size/2
	centreY := top + rowHeight/2
	canvas.FillCircle(centreX, centreY, size/2, withContent(theme.MenuBoxFill))

	initialFace := m.cardFace(m.faces.Primary)
	initial := item.AvatarInitial
	if initial == "" {
		initial = "?"
	}
	ascent, descent, _ := initialFace.Metrics()
	initialWidth := int32(initialFace.MeasureString(initial))
	canvas.DrawString(initialFace,
		centreX-initialWidth/2,
		centreY+(int32(ascent)-int32(descent))/2,
		initial, withContent(theme.MenuSecondaryForeground))

	textLeft := left + size + 12*scale
	login := m.cardFace(m.faces.Title)
	timeFace := m.cardFace(m.faces.Tiny)
	action := m.cardFace(m.faces.Small)
	loginTop := top + 12*scale
	drawLine := func(face *render.FaceSet, x, lineTop, lineHeight int32, text string, colour color.RGBA) {
		if face == nil {
			return
		}
		ascent, descent, _ := face.Metrics()
		canvas.DrawString(face, x, lineTop+(lineHeight+int32(ascent)-int32(descent))/2,
			text, withContent(colour))
	}
	if item.Trailing != "" && timeFace != nil {
		timeWidth := int32(timeFace.MeasureString(item.Trailing))
		drawLine(timeFace, right-timeWidth, loginTop, 18*scale, item.Trailing,
			theme.MenuSecondaryForeground)
	}
	drawLine(login, textLeft, loginTop, 18*scale,
		fitText(login, item.Label, right-textLeft), theme.MenuForeground)
	actionLeft := textLeft
	if item.AvatarGlyph != 0 {
		glyphFace := m.cardFace(m.faces.EventIcon)
		if m.faces.EventIcon == nil {
			glyphFace = m.cardFace(m.faces.Primary)
		}
		glyph := string(item.AvatarGlyph)
		glyphWidth := int32(glyphFace.MeasureString(glyph))
		drawLine(glyphFace, actionLeft, top+34*scale, 14*scale, glyph,
			theme.MenuSecondaryForeground)
		actionLeft += glyphWidth + 6*scale
	}
	drawLine(action, actionLeft, top+34*scale, 14*scale,
		fitText(action, item.AvatarAction, right-actionLeft), theme.MenuSecondaryForeground)
}

// avatarInitial is the uppercase first rune of a login, or "?".
func avatarInitial(login string) string {
	for _, r := range login {
		if r == ' ' || r == '\t' || r == '\n' {
			continue
		}
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		return string(r)
	}
	return "?"
}
