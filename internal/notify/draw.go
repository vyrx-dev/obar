package notify

import (
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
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
	if state.OverflowCount > 0 && state.OverflowRect.W > 0 && state.OverflowRect.H > 0 {
		drawOverflowPill(canvas, state.Faces, scale, state)
	}
	return animating
}

// drawOverflowPill paints the "+N more" affordance at the far end of the
// stack, right-aligned with the toasts and highlighted while hovered.
func drawOverflowPill(canvas *render.Canvas, faces *render.FaceSet, scale int32, state *StripState) {
	rect := state.OverflowRect
	x, y := rect.X*scale, rect.Y*scale
	width, height := rect.W*scale, rect.H*scale
	base := theme.BarBackground
	foreground := theme.MenuSecondaryForeground
	if state.HoveredOverflow {
		base = theme.MenuHoverBackground
		foreground = theme.MenuHoverForeground
	}
	radius := theme.NotifyCornerRadiusValue() * scale
	canvas.FillAndStrokeRoundRect(x, y, width, height, radius, radius, radius, radius,
		scale, theme.WithSurfaceOpacity(base), theme.MenuDivider)

	var face *render.Face
	if faces != nil {
		face = faces.Bold
		if face == nil {
			face = faces.Primary
		}
	}
	if face == nil || state.OverflowText == "" {
		return
	}
	textX := x + (width-int32(face.MeasureString(state.OverflowText)))/2
	drawText(canvas, face, faces.Fallback, textX, y, height, state.OverflowText, foreground)
}

// toastSlideOffset is a toast's horizontal travel in physical pixels at now:
// entering from the right edge, or leaving back out through it. Draw and the
// strip's blur region share it so the frost moves with the toast.
func toastSlideOffset(state *StripState, toast ToastLayout, scale int32, now time.Time) int32 {
	travel := float64(slideTravel(state.Width, toast.X) * scale)
	if toast.Closing {
		// The menus' close curve: ease back out to the right-edge clip.
		return int32(math.Round(travel * render.EaseInOutQuad(closeProgress(toast, now))))
	}
	return int32(math.Round(travel * (1 - render.EaseOutQuint(enterProgress(toast, now)))))
}

// toastBlurRects is the strip's blur region: one rectangle per visible toast at
// its current slide offset, clipped to the surface. A right-flushed stack of
// narrower toasts therefore leaves the transparent left band out of the frost.
func toastBlurRects(state *StripState, now time.Time, scale, width, height int32) []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return nil
	}
	if state == nil {
		return nil
	}
	if scale < 1 {
		scale = 1
	}
	rects := make([]wl.InputRect, 0, len(state.Toasts)*4)
	radius := theme.NotifyCornerRadiusValue()
	for _, toast := range state.Toasts {
		physX0 := toast.X*scale + toastSlideOffset(state, toast, scale, now)
		physY0 := toast.Y * scale
		physW := toast.W * scale
		physH := toast.H * scale
		// Round every edge inward so the logical rectangle never reaches past the
		// painted pixels on HiDPI outputs.
		logical, ok := wl.InwardLogicalRect(physX0, physY0, physW, physH, scale)
		if !ok {
			continue
		}
		// Compute the rounded strips in logical coordinates first, then scale and
		// clip to the strip surface. That keeps a sliding toast's clipped edge
		// square (no false corner notch) and keeps HiDPI coordinates aligned to
		// scale multiples.
		rounded := wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
			radius, radius, radius, radius)
		rounded = wl.ScaleInputRectsInPlace(rounded, scale)
		rounded = wl.ClipInputRects(rounded, 0, 0, width, height)
		rects = append(rects, rounded...)
	}
	if state.OverflowCount > 0 && state.OverflowRect.W > 0 && state.OverflowRect.H > 0 {
		rect := state.OverflowRect
		logical, ok := wl.InwardLogicalRect(rect.X*scale, rect.Y*scale, rect.W*scale, rect.H*scale, scale)
		if ok {
			rounded := wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
				radius, radius, radius, radius)
			rounded = wl.ScaleInputRectsInPlace(rounded, scale)
			rects = append(rects, wl.ClipInputRects(rounded, 0, 0, width, height)...)
		}
	}
	return rects
}

// drawToast paints one rounded toast and reports whether it is mid-motion.
// Every child uses the toast's own y (plus the animation offset), not the strip
// origin, so stacked toasts never overprint at the top.
func drawToast(canvas *render.Canvas, faces *render.FaceSet, scale int32, toast ToastLayout, state *StripState, now time.Time) bool {
	animating := (toast.Closing && closeProgress(toast, now) < 1) || (!toast.Closing && enterProgress(toast, now) < 1)

	x := toast.X*scale + toastSlideOffset(state, toast, scale, now)
	y := toast.Y * scale
	width := toast.W * scale
	height := toast.H * scale

	base := theme.BarBackground
	if state.HoveredID == toast.ID {
		base = theme.MenuHoverBackground
	}
	radius := theme.NotifyCornerRadiusValue() * scale
	canvas.FillAndStrokeRoundRect(x, y, width, height, radius, radius, radius, radius,
		scale, theme.WithSurfaceOpacity(base), theme.MenuDivider)

	if toast.Urgency == UrgencyCritical {
		// The accent is clipped to the rounded toast so it never pokes outside
		// the left corners.
		accent := toast.Accent
		canvas.FillRoundRectSegment(x, y, width, height, radius, radius, radius, radius,
			x+accent.X*scale, y+accent.Y*scale, accent.W*scale, accent.H*scale,
			theme.NotifyUrgencyCritical)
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
			canvas.FillRoundRect(actionX, actionY, actionWidth, actionHeight,
				4*scale, theme.MenuSelectedBackground)
		}
		if faces == nil || faces.Bold == nil {
			continue
		}
		labelWidth := int32(faces.Bold.MeasureString(action.Label))
		labelX := actionX + (actionWidth-labelWidth)/2
		drawText(canvas, faces.Bold, faces.Fallback, labelX, actionY, actionHeight,
			action.Label, theme.MenuForeground)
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
