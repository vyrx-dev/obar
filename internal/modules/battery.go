package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Omarchy's waybar battery arrays (config/waybar/config.jsonc at c0e099fed,
// lines 101-105) and its shell's batteryIcon index (panels/power/Model.js,
// lines 66-77). The ten steps run 0-90 %, with F0079 for a full battery and
// F0085 for the charging/full state.
var (
	batteryIcons = [10]rune{
		0xF007A, 0xF007B, 0xF007C, 0xF007D, 0xF007E,
		0xF007F, 0xF0080, 0xF0081, 0xF0082, 0xF0079,
	}
	batteryChargingIcons = [10]rune{
		0xF089C, 0xF0086, 0xF0087, 0xF0088, 0xF089D,
		0xF0089, 0xF089E, 0xF008A, 0xF008B, 0xF0085,
	}
)

// UPower device states used by the icon choice.
const (
	upowerCharging     uint32 = 1
	upowerFullyCharged uint32 = 4
)

// batteryAlertPercent keeps the owner's danger threshold.
const batteryAlertPercent = 10

// DrawBattery draws Omarchy's vertical battery glyph, or the existing text
// label in text mode, to the left of the clock and returns the text's left and
// right edges. The ten-step array follows floor(percentage/10), charging swaps
// in the matching charging array, and a fully charged battery uses F0085. No
// number is drawn in icon mode.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, percentage int, state uint32, ok bool, mode Mode) (int32, int32) {
	foreground := theme.BatteryForeground
	if state == upowerCharging {
		foreground = theme.BatteryChargingForeground
	}
	if ok && percentage <= batteryAlertPercent {
		foreground = theme.BatteryCriticalForeground
	}
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, clockX, batteryLabel(percentage, ok), foreground)
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, clockX, "bat --", foreground)
	}
	icon := batteryIconFor(percentage, state)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, clockX, icon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, clockX, "bat --", foreground)
}

func batteryLabel(percentage int, ok bool) string {
	if !ok {
		return "bat --"
	}
	return fmt.Sprintf("bat %d%%", percentage)
}

// batteryIconFor copies Omarchy's index: floor(percentage * 10) over a 0-1
// fraction, clamped to the ten-step array. A fully charged device always uses
// the charging-full glyph; otherwise the charging array is used while UPower
// reports Charging.
func batteryIconFor(percentage int, state uint32) rune {
	if state == upowerFullyCharged {
		return batteryChargingIcons[9]
	}
	index := percentage / 10
	if index < 0 {
		index = 0
	}
	if index > 9 {
		index = 9
	}
	if state == upowerCharging {
		return batteryChargingIcons[index]
	}
	return batteryIcons[index]
}
