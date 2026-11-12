package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawBattery draws the battery glyph to the left of the clock and returns the
// text's left and right edges. Charging swaps the battery for the charge glyph;
// the text label is the fallback when the glyph is unavailable.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, label string, charging bool) (int32, int32) {
	foreground := theme.BatteryForeground
	if charging {
		foreground = theme.BatteryChargingForeground
	}
	icon := batteryIcon
	if charging {
		icon = batteryChargingIcon
	}
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, clockX, icon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, clockX, label, foreground)
}
