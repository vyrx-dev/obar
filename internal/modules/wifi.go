package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWiFi draws the MDI Wi-Fi glyph, or the text label in text mode, to the
// left of the volume module and returns the left and right edges. Disconnected
// state uses F092E. No SSID and no number are drawn in icon mode; ethernet
// always keeps its text label.
func DrawWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, label string, strength uint8, hasStrength, disconnected, wireless bool, connectivity uint32, mode Mode) (int32, int32) {
	foreground := wifiForeground(disconnected)
	if mode != ModeText && wireless {
		icon := wifiIconFor(strength, hasStrength, disconnected, connectivity)
		if hasModuleIcon(faces, icon) {
			return drawRightAlignedIconModule(canvas, faces, scale, volumeLeft, icon, "", foreground)
		}
	}
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, label, foreground)
}

// wifiIconFor maps signal strength onto the five-step ladder: full at 60 %+,
// then 50, 40 and 15; anything lower uses the outline glyph. A portal or
// limited connection takes the restricted glyph, and disconnected/off takes
// F092E.
func wifiIconFor(strength uint8, hasStrength, disconnected bool, connectivity uint32) rune {
	if disconnected {
		return wifiOffIcon
	}
	if connectivity == connectivityPortal || connectivity == connectivityLimited {
		return wifiRestricted
	}
	if !hasStrength {
		return wifiStrength0
	}
	switch {
	case strength >= 60:
		return wifiStrength4
	case strength >= 50:
		return wifiStrength3
	case strength >= 40:
		return wifiStrength2
	case strength >= 15:
		return wifiStrength1
	default:
		return wifiStrength0
	}
}

// wifiForeground keeps the owner's danger colour for disconnected/off and the
// normal module colour for a live connection.
func wifiForeground(disconnected bool) color.RGBA {
	if disconnected {
		return theme.NetworkDisconnectedForeground
	}
	return theme.ModuleForeground
}

// NetworkManager's org.freedesktop.NetworkManager Connectivity values.
const (
	connectivityPortal  uint32 = 2
	connectivityLimited uint32 = 3
)
