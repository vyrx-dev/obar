package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawVolume draws Omarchy's FA volume glyph, or the existing text label in
// text mode, to the left of the battery and returns the text's left and right
// edges. The default three-icon array from Omarchy's waybar config
// (config/waybar/config.jsonc at c0e099fed, lines 125-136) is F026/F027/F028;
// Waybar splits it into 0-32, 33-65 and 66-100. Mute uses F075F from the earlier
// Omarchy waybar config (a66e8ebeb, line 131). No number is drawn in icon mode.
func DrawVolume(canvas *render.Canvas, faces *render.FaceSet, scale, batteryLeft int32, percentage int, muted, ok bool, mode Mode) (int32, int32) {
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, batteryLeft, volumeLabel(percentage, muted, ok), theme.VolumeForeground)
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, batteryLeft, "vol --", theme.VolumeForeground)
	}
	icon := volumeIconFor(percentage, muted)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, batteryLeft, icon, "", theme.VolumeForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, batteryLeft, "vol --", theme.VolumeForeground)
}

func volumeLabel(percentage int, muted, ok bool) string {
	if !ok {
		return "vol --"
	}
	if muted {
		return "vol muted"
	}
	return fmt.Sprintf("vol %d%%", percentage)
}

// volumeIconFor follows Waybar's equal thirds for the three-icon array. A
// muted sink uses the dedicated mute glyph instead of the level.
func volumeIconFor(percentage int, muted bool) rune {
	if muted {
		return volumeMuteIcon
	}
	switch {
	case percentage < 33:
		return volumeLowIcon
	case percentage < 66:
		return volumeMediumIcon
	default:
		return volumeHighIcon
	}
}
