package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWiFi draws the network label to the left of the volume module and returns
// the text's left and right edges.
func DrawWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, label string, disconnected bool) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, label, wifiForeground(disconnected))
}

// wifiForeground matches the owner's Waybar `#network.disconnected` danger
// colour; a live connection keeps the normal module colour.
func wifiForeground(disconnected bool) color.RGBA {
	if disconnected {
		return theme.NetworkDisconnectedForeground
	}
	return theme.ModuleForeground
}
