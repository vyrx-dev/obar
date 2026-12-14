package modules

import (
	"strings"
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
	return DrawClockWithTimer(canvas, faces, scale, rightLimit, "", "", false)
}

// DrawClockWithTimer adds a compact countdown after the clock. An empty timer
// text draws exactly the original clock. The countdown reserves a fixed-width
// reference derived from the timer's total duration ("00:00", "0:00:00", or
// "00:00:00"), so changing digits never move the clock or the modules to its
// left—even across 10:00:00->9:59:59 or 1:00:00->59:59. A paused countdown
// uses the secondary tone.
func DrawClockWithTimer(canvas *render.Canvas, faces *render.FaceSet, scale, rightLimit int32, timerText, timerReference string, timerPaused bool) (left, right int32) {
	if faces == nil {
		return 0, 0
	}
	if rightLimit <= 0 || rightLimit > canvas.W {
		rightLimit = canvas.W
	}
	text := time.Now().Format("15:04")
	width := int32(faces.MeasureStringBold(text))
	right = rightLimit - theme.ClockRightInset*scale
	if timerText == "" {
		left = right - width
		if left < 0 {
			left = 0
		}
		canvas.DrawStringBold(faces, left, textBaseline(canvas, faces, "0", scale), text, theme.ClockForeground)
		// The measurement canvas is zero-width, so a clamped left edge must
		// still report the label's real span.
		return left, left + width
	}

	// Keep the clock's left edge stable while only the trailing digits change.
	reference := timerReference
	if reference == "" {
		reference = "00:00"
		if strings.Count(timerText, ":") >= 2 {
			reference = "0:00:00"
		}
	}
	reserve := int32(faces.MeasureStringBold(reference))
	countdownWidth := int32(faces.MeasureStringBold(timerText))
	if countdownWidth > reserve {
		reserve = countdownWidth
	}
	const gap int32 = 8
	totalWidth := width + gap*scale + reserve
	baseline := textBaseline(canvas, faces, "0", scale)
	countdownLeft := right - countdownWidth
	left = right - totalWidth
	if left < 0 {
		left = 0
	}
	canvas.DrawStringBold(faces, left, baseline, text, theme.ClockForeground)
	countdownColour := theme.ClockForeground
	if timerPaused {
		countdownColour = theme.MenuSecondaryForeground
	}
	canvas.DrawStringBold(faces, countdownLeft, baseline, timerText, countdownColour)
	return left, left + totalWidth
}
