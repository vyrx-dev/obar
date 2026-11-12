package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWiFi draws the FA Wi-Fi arc to the left of the volume module and returns
// the text's left and right edges. The same full arc is used in every connected
// state; a weak signal dims it, a strong one uses the normal module colour and
// disconnected/off uses the danger colour. No SSID and no number are drawn;
// ethernet keeps its text label.
func DrawWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, label string, strength uint8, hasStrength, disconnected, wireless bool) (int32, int32) {
	foreground := wifiForeground(disconnected, strength, hasStrength)
	if wireless && hasModuleIcon(faces, wifiIcon) {
		return drawRightAlignedIconModule(canvas, faces, scale, volumeLeft, wifiIcon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, label, foreground)
}

// wifiForeground keeps the strong signal at the normal module colour, dims a
// weak one with the secondary tone, and reserves the danger red for
// disconnected/off. An unreadable Strength is treated as normal rather than
// claiming a weak link.
func wifiForeground(disconnected bool, strength uint8, hasStrength bool) color.RGBA {
	if disconnected {
		return theme.NetworkDisconnectedForeground
	}
	if hasStrength && strength < 50 {
		return theme.ModuleDimForeground
	}
	return theme.ModuleForeground
}
