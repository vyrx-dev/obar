package modules

import (
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawClock draws the current HH:MM time against rightLimit, which the bar
// passes as the full surface width because the clock is the rightmost module in
// both tray modes. It returns the text's logical left and right edges so the bar
// can keep a hit box around the clock without measuring it twice.
// The clock timer only wakes the bar at minute boundaries; the text itself is
// sampled at paint time so a late wake always shows the current minute.
func DrawClock(canvas *render.Canvas, faces *render.FaceSet, scale, rightLimit int32) (left, right int32) {
	if faces == nil {
		return 0, 0
	}
	if rightLimit <= 0 || rightLimit > canvas.W {
		rightLimit = canvas.W
	}
	text := time.Now().Format("15:04")
	width := int32(faces.MeasureStringBold(text))
	left = rightLimit - theme.ClockRightInset*scale - width
	if left < 0 {
		left = 0
	}
	canvas.DrawStringBold(faces, left, textBaseline(canvas, faces, "0", scale), text, theme.ClockForeground)
	return left, left + width
}
