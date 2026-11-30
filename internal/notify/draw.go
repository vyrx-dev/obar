package notify

import (
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Draw paints one strip and reports whether any toast is still animating, so
// the frame callback can request another frame. The buffer starts fully
// transparent: a strip narrower than its toasts is the only empty area.
func Draw(pixels []byte, width, height, stride, scale int32, state *StripState, now time.Time) bool {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(color.RGBA{})
	if state == nil {
		return false
	}
	if scale < 1 {
		scale = 1
	}
	animating := false
	for _, toast := range state.Toasts {
		if drawToast(canvas, state.Faces, scale, toast, state, now) {
			animating = true
		}
	}
	return animating
}

// drawToast paints one square toast and reports whether it is mid-motion.
func drawToast(canvas *render.Canvas, faces *render.FaceSet, scale int32, toast ToastLayout, state *StripState, now time.Time) bool {
	animating := (toast.Closing && closeProgress(toast, now) < 1) || (!toast.Closing && enterProgress(toast, now) < 1)
	travel := int32(0)
	if toast.Closing {
		travel = int32(math.Round(float64(theme.NotifyTravel*scale) * render.EaseOutCubic(closeProgress(toast, now))))
	} else {
		travel = int32(math.Round(float64(theme.NotifyTravel*scale) * (1 - render.EaseOutCubic(enterProgress(toast, now)))))
	}

	x := toast.X * scale
	y := toast.Y * scale
	if state.Placement == theme.BarTop {
		y += travel
	} else {
		y -= travel
	}
	width := toast.W * scale
	height := toast.H * scale

	base := theme.BarBackground
	if state.HoveredID == toast.ID {
		base = theme.MenuHoverBackground
	}
	canvas.FillRect(x, y, width, height, theme.WithSurfaceOpacity(base))

	accent := theme.NotifyUrgencyNormal
	switch toast.Urgency {
	case UrgencyLow:
		accent = theme.NotifyUrgencyLow
	case UrgencyCritical:
		accent = theme.NotifyUrgencyCritical
	}
	canvas.FillRect(x+scale, y, theme.NotifyAccentWidth*scale, height, accent)

	// The border is drawn after the accent so the 2 px stripe sits inside it.
	border := theme.MenuDivider
	canvas.FillRect(x, y, width, scale, border)
	canvas.FillRect(x, y+height-scale, width, scale, border)
	canvas.FillRect(x, y, scale, height, border)
	canvas.FillRect(x+width-scale, y, scale, height, border)

	imageX := x + theme.NotifyPadding*scale
	imageY := y + theme.NotifyPadding*scale
	imageSize := theme.NotifyImageSize * scale
	if toast.Image != nil {
		canvas.DrawImageScaled(toast.Image, imageX, imageY, imageSize, imageSize)
	} else if faces != nil && faces.Placeholder != nil {
		glyph := string(theme.NotifyPlaceholderRune)
		set := &render.FaceSet{Primary: faces.Placeholder, Fallback: faces.Fallback}
		glyphWidth := int32(faces.Placeholder.MeasureString(glyph))
		glyphX := imageX + (imageSize-glyphWidth)/2
		canvas.DrawString(set, glyphX, baseline(faces.Placeholder, theme.NotifyPadding, theme.NotifyImageSize, scale),
			glyph, theme.MenuArtGlyph)
	}

	textX := x + theme.NotifyTextIndent*scale
	lineTop := theme.NotifyPadding
	if toast.AppText != "" && faces != nil && faces.Tiny != nil {
		drawFaceText(canvas, faces.Tiny, faces.Fallback, textX, lineTop, theme.NotifyAppLine, scale,
			toast.AppText, theme.MenuSecondaryForeground)
		lineTop += theme.NotifyAppLine
	}
	if toast.TitleText != "" && faces != nil && faces.Bold != nil {
		drawFaceText(canvas, faces.Bold, faces.Fallback, textX, lineTop, theme.NotifyTitleLine, scale,
			toast.TitleText, theme.MenuForeground)
		lineTop += theme.NotifyTitleLine
	}
	if faces != nil && faces.Small != nil {
		for _, line := range toast.BodyText {
			drawFaceText(canvas, faces.Small, faces.Fallback, textX, lineTop, theme.NotifyBodyLine, scale,
				line, theme.NotifyBodyForeground)
			lineTop += theme.NotifyBodyLine
		}
	}

	for _, action := range toast.Actions {
		actionX := x + action.X*scale
		actionY := y + action.Y*scale
		actionWidth := action.W * scale
		actionHeight := action.H * scale
		if state.HoveredID == toast.ID && state.HoveredAction == action.Key {
			canvas.FillRect(actionX, actionY, actionWidth, actionHeight, theme.MenuSelectedBackground)
		}
		if faces == nil || faces.Bold == nil {
			continue
		}
		labelWidth := int32(faces.Bold.MeasureString(action.Label))
		labelX := actionX + (actionWidth-labelWidth)/2
		canvas.DrawStringBold(faces, labelX,
			baseline(faces.Bold, action.Y, action.H, scale),
			action.Label, theme.MenuForeground)
	}

	if faces != nil && faces.Action != nil {
		closeSet := &render.FaceSet{Primary: faces.Action, Fallback: faces.Fallback}
		glyph := string(theme.NotifyCloseGlyphRune)
		glyphWidth := int32(faces.Action.MeasureString(glyph))
		glyphX := x + toast.Close.X*scale + (toast.Close.W*scale-glyphWidth)/2
		canvas.DrawString(closeSet, glyphX,
			baseline(faces.Action, theme.NotifyPadding, theme.NotifyCloseBox, scale),
			glyph, theme.MenuSecondaryForeground)
	}
	return animating
}

// drawFaceText draws one line with a specific face while keeping the Nerd
// fallback for a missing character.
func drawFaceText(canvas *render.Canvas, face, fallback *render.Face, x, top, lineHeight, scale int32,
	text string, colour color.RGBA) {
	set := &render.FaceSet{Primary: face, Fallback: fallback}
	canvas.DrawString(set, x, baseline(face, top, lineHeight, scale), text, colour)
}

// baseline centres a face's ascent/descent band inside a logical line.
func baseline(face *render.Face, top, lineHeight, scale int32) int32 {
	ascent, descent, _ := face.Metrics()
	return top*scale + (lineHeight*scale+int32(ascent)-int32(descent))/2
}
