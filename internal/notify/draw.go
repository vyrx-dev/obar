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
	return animating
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
	rects := make([]wl.InputRect, 0, len(state.Toasts))
	radius := theme.NotifyCornerRadius
	for _, toast := range state.Toasts {
		physX0 := toast.X*scale + toastSlideOffset(state, toast, scale, now)
		physX1 := physX0 + toast.W*scale
		logX0 := ceilDivInt32(physX0, scale)
		logX1 := floorDivInt32(physX1, scale)
		logW := logX1 - logX0
		if logW <= 0 || toast.H <= 0 {
			continue
		}
		// Compute the rounded strips for the full toast in logical coordinates
		// first, then scale and clip each strip to the strip surface. That keeps
		// a sliding toast's clipped edge square (no false corner notch) and
		// keeps HiDPI coordinates aligned to scale multiples.
		for _, r := range wl.RoundedBlurRects(logX0, toast.Y, logW, toast.H, radius, radius, radius, radius) {
			x0 := r.X * scale
			y0 := r.Y * scale
			x1 := (r.X + r.Width) * scale
			y1 := (r.Y + r.Height) * scale
			if x0 < 0 {
				x0 = 0
			}
			if y0 < 0 {
				y0 = 0
			}
			if x1 > width {
				x1 = width
			}
			if y1 > height {
				y1 = height
			}
			if x1 <= x0 || y1 <= y0 {
				continue
			}
			rects = append(rects, wl.InputRect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0})
		}
	}
	return rects
}

func ceilDivInt32(a, b int32) int32 {
	if a >= 0 {
		return (a + b - 1) / b
	}
	return a / b
}

func floorDivInt32(a, b int32) int32 {
	if a >= 0 {
		return a / b
	}
	return (a - b + 1) / b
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
	radius := theme.NotifyCornerRadius * scale
	canvas.FillRoundRect(x, y, width, height, radius, theme.WithSurfaceOpacity(base))
	canvas.StrokeRoundRectCorners(x, y, width, height, radius, radius, radius, radius,
		scale, theme.MenuDivider)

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
