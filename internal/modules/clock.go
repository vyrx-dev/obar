package modules

import (
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawClock draws the current HH:MM time against the right edge. The clock
// timer only wakes the bar at minute boundaries; the text itself is sampled at
// paint time so a late wake always shows the current minute.
func DrawClock(canvas *render.Canvas, faces *render.FaceSet, scale int32) int32 {
	if faces == nil {
		return 0
	}
	text := time.Now().Format("15:04")
	width := int32(faces.MeasureStringBold(text))
	x := canvas.W - theme.ClockRightInset*scale - width
	if x < 0 {
		x = 0
	}
	canvas.DrawStringBold(faces, x, textBaseline(canvas, faces, "0", scale), text, theme.ClockForeground)
	return x
}
