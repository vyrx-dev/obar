package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawVolume draws the Font Awesome volume glyph, or the text label in text
// mode, to the left of the battery and returns the left and right edges. The
// three-step icon array (F026/F027/F028) splits across 0–32, 33–65, and 66–100;
// mute uses F075F. No number is drawn in icon mode.
func DrawVolume(canvas *render.Canvas, faces *render.FaceSet, scale, batteryLeft int32, percentage int, muted, ok bool, mode Mode) (int32, int32) {
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, batteryLeft, volumeLabel(percentage, muted, ok), theme.VolumeForeground)
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, batteryLeft, "vol --", theme.VolumeForeground)
	}
	icon := VolumeIconFor(percentage, muted)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, batteryLeft, icon, "", theme.VolumeForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, batteryLeft, volumeLabel(percentage, muted, ok), theme.VolumeForeground)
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

// VolumeIconFor splits the three-icon array into equal thirds. A muted sink
// uses the dedicated mute glyph instead of the level.
func VolumeIconFor(percentage int, muted bool) rune {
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
