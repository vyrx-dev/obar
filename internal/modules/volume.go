package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawVolume draws the FA volume glyph to the left of the battery and returns
// the text's left and right edges. The glyph family carries mute/off, low and
// high; mute or 0 % uses the mute glyph and the range splits at half. No number
// is drawn; `vol --` is only the placeholder when the audio snapshot or the
// selected glyph is unavailable.
func DrawVolume(canvas *render.Canvas, faces *render.FaceSet, scale, batteryLeft int32, percentage int, muted, ok bool) (int32, int32) {
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, batteryLeft, "vol --", theme.VolumeForeground)
	}
	icon := volumeIconFor(percentage, muted)
	if hasModuleIcon(faces, icon) {
		return drawRightAlignedIconModule(canvas, faces, scale, batteryLeft, icon, "", theme.VolumeForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, batteryLeft, "vol --", theme.VolumeForeground)
}

// volumeIconFor uses the FA volume family, whose optical size matches the
// Wi-Fi and battery glyphs at 12 px. Muted and 0 % share the mute glyph; the
// remaining range is low up to half and high above it.
func volumeIconFor(percentage int, muted bool) rune {
	if muted || percentage <= 0 {
		return volumeMuteIcon
	}
	if percentage <= 50 {
		return volumeLowIcon
	}
	return volumeHighIcon
}
