package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawBattery draws the battery label to the left of the clock and returns the
// text's left and right edges. The module box is wider than the text; the bar
// adds its padding for hit testing.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, label string, charging bool) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	width := int32(faces.MeasureStringBold(label))
	right := clockX - theme.ModuleTextGap*scale
	x := right - width
	if x < 0 {
		x = 0
	}
	foreground := theme.BatteryForeground
	if charging {
		foreground = theme.BatteryChargingForeground
	}
	canvas.DrawStringBold(faces, x, textBaseline(canvas, faces, "0", scale), label, foreground)
	return x, x + width
}
