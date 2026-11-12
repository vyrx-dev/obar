package modules

import (
	"image"
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWiFi draws the FA Wi-Fi arc to the left of the volume module and returns
// the text's left and right edges. The arc stays in the owner's preferred
// style; a three-bar meter beside it carries the strength (1 weak, 2 medium,
// 3 strong). Portal/limited uses the arc-with-alert glyph, disconnected uses
// the crossed arc in the danger colour, and an unreadable Strength leaves the
// bare arc. No SSID and no number are drawn; ethernet keeps its text label.
func DrawWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, label string, strength uint8, hasStrength, disconnected, wireless bool, connectivity uint32) (int32, int32) {
	foreground := wifiForeground(disconnected)
	if wireless {
		var icon rune
		bars := 0
		switch {
		case disconnected:
			icon = wifiOffIcon
		case connectivity == connectivityPortal || connectivity == connectivityLimited:
			icon = wifiPortalIcon
		case !hasStrength:
			icon = wifiIcon
		default:
			icon = wifiIcon
			bars = wifiStrengthBars(strength)
		}
		bounds, ok := faces.GlyphBounds(icon)
		if ok {
			return drawRightAlignedWiFi(canvas, faces, scale, volumeLeft, icon, bars, bounds, foreground)
		}
		hasModuleIcon(faces, icon)
	}
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, label, foreground)
}

// wifiStrengthBars collapses NetworkManager's 0-100 Strength into the three
// meter bars: weak below 40, medium 40-59, strong 60 and above.
func wifiStrengthBars(strength uint8) int {
	switch {
	case strength < 40:
		return 1
	case strength < 60:
		return 2
	default:
		return 3
	}
}

// drawRightAlignedWiFi right-aligns the arc and, when bars is non-zero, its
// meter. The meter shares the arc's ink bottom so the two read as one icon.
func drawRightAlignedWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, icon rune, bars int, bounds image.Rectangle, foreground color.RGBA) (int32, int32) {
	fieldWidth := iconFieldWidth * scale
	if bars > 0 {
		fieldWidth = int32(bounds.Dx()) + scale + wifiMeterWidth*scale
	}
	return drawRightAlignedIconValue(canvas, faces, scale, nextLeft, fieldWidth, func(x, baseline int32) {
		canvas.DrawStringBold(faces, x-int32(bounds.Min.X), baseline, string(icon), foreground)
		if bars == 0 {
			return
		}
		bottom := baseline + int32(bounds.Max.Y)
		meterX := x + int32(bounds.Dx()) + scale
		for i := 0; i < bars; i++ {
			height := int32(i+2) * scale
			canvas.FillRect(meterX+int32(i)*2*scale, bottom-height, scale, height, foreground)
		}
	}, "", foreground)
}

// wifiForeground matches the owner's Waybar `#network.disconnected` danger
// colour; a live connection keeps the normal module colour.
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
