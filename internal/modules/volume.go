package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawVolume draws the volume glyph to the left of the battery and returns the
// text's left and right edges. The mute glyph replaces the normal one; the text
// label is the fallback when the glyph is unavailable.
func DrawVolume(canvas *render.Canvas, faces *render.FaceSet, scale, batteryLeft int32, label string, muted bool) (int32, int32) {
	icon := volumeIcon
	if muted {
		icon = volumeMutedIcon
	}
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, batteryLeft, icon, "", theme.VolumeForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, batteryLeft, label, theme.VolumeForeground)
}
