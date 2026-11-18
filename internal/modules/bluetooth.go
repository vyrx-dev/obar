package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Bluetooth's three MDI glyphs, verified in the installed CaskaydiaCove 3.5.0
// font: off, on and connected. The module is glyph-only and hidden when the
// machine has no adapter, so there is no permanent placeholder.
const (
	bluetoothOffIcon       rune = '\U000F00B2'
	bluetoothOnIcon        rune = '\U000F00AF'
	bluetoothConnectedIcon rune = '\U000F00B1'
)

// DrawBluetooth draws the Bluetooth state glyph immediately before the Wi-Fi
// module and returns the text's left and right edges. A missing adapter draws
// nothing and leaves the chain at nextLeft, so no gap is reserved. A missing
// glyph falls back to the text label.
func DrawBluetooth(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, present, powered, connected bool) (int32, int32) {
	if !present {
		return nextLeft, nextLeft
	}
	icon, foreground := bluetoothIconFor(powered, connected)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, nextLeft, icon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, nextLeft, "bluetooth", foreground)
}

// bluetoothIconFor follows Omarchy and Noctalia: connected wins over powered,
// and a powered-off adapter keeps the dim off glyph.
func bluetoothIconFor(powered, connected bool) (rune, color.RGBA) {
	switch {
	case !powered:
		return bluetoothOffIcon, theme.BluetoothOffForeground
	case connected:
		return bluetoothConnectedIcon, theme.ModuleForeground
	default:
		return bluetoothOnIcon, theme.ModuleForeground
	}
}
