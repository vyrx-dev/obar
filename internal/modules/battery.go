package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// batteryAlertPercent is the owner's red threshold.
const batteryAlertPercent = 10

// DrawBattery draws the compact MDI vertical battery to the left of the clock
// and returns the text's left and right edges. The glyph family carries three
// levels (low, medium, high) and a charging bolt variant for each; the danger
// colour takes over at or below 10 %. No number and no empty outline are drawn.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, percentage int, ok, charging bool) (int32, int32) {
	foreground := theme.BatteryForeground
	if charging {
		foreground = theme.BatteryChargingForeground
	}
	if ok && percentage <= batteryAlertPercent {
		foreground = theme.BatteryCriticalForeground
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, clockX, "bat --", foreground)
	}
	icon := batteryIconFor(percentage, charging)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, clockX, icon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, clockX, "bat --", foreground)
}

// batteryIconFor picks the compact vertical glyph: low up to 30 %, medium up
// to 70 %, high above that. Charging swaps in the bolt variant of the same
// level, so the battery never grows or jumps when it is plugged in.
func batteryIconFor(percentage int, charging bool) rune {
	level := batteryHighIcon
	switch {
	case percentage <= 30:
		level = batteryLowIcon
	case percentage <= 70:
		level = batteryMediumIcon
	}
	if !charging {
		return level
	}
	switch level {
	case batteryLowIcon:
		return batteryChargingLowIcon
	case batteryMediumIcon:
		return batteryChargingMedIcon
	default:
		return batteryChargingHighIcon
	}
}
