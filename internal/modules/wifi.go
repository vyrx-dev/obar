package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWiFi draws the Wi-Fi glyph to the left of the volume module and returns
// the text's left and right edges. The glyph replaces the whole `wifi <ssid>`
// label; ethernet keeps its `eth <ifname>` text because the Wi-Fi glyph would
// misdescribe the connection. The text label is also the fallback when the
// glyph is unavailable.
func DrawWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, label string, disconnected, wireless bool) (int32, int32) {
	foreground := wifiForeground(disconnected)
	if wireless && hasModuleIcon(faces, wifiIcon) {
		return drawRightAlignedIconModule(canvas, faces, scale, volumeLeft, wifiIcon, "", foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, label, foreground)
}

// wifiForeground matches the owner's Waybar `#network.disconnected` danger
// colour; a live connection keeps the normal module colour.
func wifiForeground(disconnected bool) color.RGBA {
	if disconnected {
		return theme.NetworkDisconnectedForeground
	}
	return theme.ModuleForeground
}
