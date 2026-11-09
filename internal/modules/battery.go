package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawBattery draws the battery label to the left of the clock and returns the
// text's left and right edges.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, label string, charging bool) (int32, int32) {
	foreground := theme.BatteryForeground
	if charging {
		foreground = theme.BatteryChargingForeground
	}
	return drawRightAlignedModule(canvas, faces, scale, clockX, label, foreground)
}
