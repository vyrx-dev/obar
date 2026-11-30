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
// transparent: a strip wider than its toasts is the only empty area.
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

// drawToast paints one rounded toast and reports whether it is mid-motion.
// Every child uses the toast's own y (plus the animation offset), not the strip
// origin, so stacked toasts never overprint at the top.
func drawToast(canvas *render.Canvas, faces *render.FaceSet, scale int32, toast ToastLayout, state *StripState, now time.Time) bool {
	animating := (toast.Closing && closeProgress(toast, now) < 1) || (!toast.Closing && enterProgress(toast, now) < 1)
	travel := float64(slideTravel(state.Width, toast.X) * scale)
	var offset int32
	if toast.Closing {
		// The menus' close curve: ease back out to the right-edge clip.
		offset = int32(math.Round(travel * render.EaseInOutQuad(closeProgress(toast, now))))
	} else {
		offset = int32(math.Round(travel * (1 - render.EaseOutQuint(enterProgress(toast, now)))))
	}

	x := toast.X*scale + offset
	y := toast.Y * scale
	width := toast.W * scale
	height := toast.H * scale
	radius := theme.NotifyCornerRadius * scale

	base := theme.BarBackground
	if state.HoveredID == toast.ID {
		base = theme.MenuHoverBackground
	}
	// The opaque border ring is drawn first and the base is inset by one
	// logical pixel, so the ring survives the translucent base.
	canvas.FillRoundRect(x, y, width, height, radius, theme.MenuDivider)
	if width > 2*scale && height > 2*scale {
		innerRadius := radius - scale
		if innerRadius < 0 {
			innerRadius = 0
		}
		canvas.FillRoundRect(x+scale, y+scale, width-2*scale, height-2*scale,
			innerRadius, theme.WithSurfaceOpacity(base))
	}

	if toast.Urgency == UrgencyCritical {
		innerRadius := radius - scale
		if innerRadius < 0 {
			innerRadius = 0
		}
		canvas.FillRoundRectLeftEdge(x+scale, y+scale, width-2*scale, height-2*scale,
			innerRadius, theme.NotifyAccentWidth*scale, theme.NotifyUrgencyCritical)
	}

	imageIndent := int32(0)
	if toast.HasImage {
		imageIndent = theme.NotifyImageSize + theme.NotifyImageGap
		if toast.Image != nil {
			canvas.DrawImageScaled(toast.Image, x+theme.NotifyPadding*scale, y+toast.ImageY*scale,
				theme.NotifyImageSize*scale, theme.NotifyImageSize*scale)
		}
	}

	if faces != nil {
		textX := x + (theme.NotifyPadding+imageIndent)*scale
		if toast.TitleText != "" && faces.Title != nil {
			drawText(canvas, faces.Title, faces.Fallback, textX, y+toast.TitleY*scale,
				theme.NotifyTitleLine*scale, toast.TitleText, theme.MenuForeground)
		}
		if faces.Primary != nil {
			for index, line := range toast.BodyText {
				bodyTop := y + (toast.BodyY+int32(index)*theme.NotifyBodyLine)*scale
				drawText(canvas, faces.Primary, faces.Fallback, textX, bodyTop,
					theme.NotifyBodyLine*scale, line, theme.NotifyBodyForeground)
			}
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
		drawText(canvas, faces.Bold, faces.Fallback, labelX, actionY, actionHeight,
			action.Label, theme.MenuForeground)
	}

	if toast.Close.W > 0 && faces != nil && faces.Action != nil {
		closeSet := &render.FaceSet{Primary: faces.Action, Fallback: faces.Fallback}
		glyph := string(theme.NotifyCloseGlyphRune)
		glyphWidth := int32(faces.Action.MeasureString(glyph))
		glyphX := x + toast.Close.X*scale + (toast.Close.W*scale-glyphWidth)/2
		canvas.DrawString(closeSet, glyphX,
			baseline(faces.Action, y+toast.Close.Y*scale, theme.NotifyCloseBox*scale),
			glyph, theme.MenuSecondaryForeground)
	}
	return animating
}

// drawText draws one line with a specific face, keeping the Nerd fallback for a
// missing character. top is the physical top of the line box.
func drawText(canvas *render.Canvas, face, fallback *render.Face, x, top, lineHeight int32,
	text string, colour color.RGBA) {
	set := &render.FaceSet{Primary: face, Fallback: fallback}
	canvas.DrawString(set, x, baseline(face, top, lineHeight), text, colour)
}

// baseline centres a face's ascent/descent band inside an already physical line.
func baseline(face *render.Face, top, lineHeight int32) int32 {
	ascent, descent, _ := face.Metrics()
	return top + (lineHeight+int32(ascent)-int32(descent))/2
}
