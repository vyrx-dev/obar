package modules

import (
	"fmt"
	"image/color"
	"strconv"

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

// BluetoothLabel is the short bar label plus the first connected named device
// and total connected count, derived once per snapshot in cmd/obar.
type BluetoothLabel struct {
	Text      string
	Name      string
	Connected int
}

// DrawBluetooth draws the Bluetooth state glyph, or the short text label in
// text mode, immediately before the Wi-Fi module and returns the text's left and
// right edges. A missing adapter draws nothing and leaves the chain at nextLeft;
// a powered adapter with no connections stays icon-only, while icon+text shows
// the connected device name or the count.
func DrawBluetooth(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, present, powered, connected bool, label BluetoothLabel, mode Mode) (int32, int32) {
	if !present {
		return nextLeft, nextLeft
	}
	icon, foreground := bluetoothIconFor(powered, connected)
	text := label.Text
	if text == "" {
		text = "bt"
	}
	value := ""
	if mode == ModeIconText && powered && connected {
		value = bluetoothValue(faces, scale, label, connected)
	}
	return drawModule(canvas, faces, scale, nextLeft, mode, icon, value, text, foreground)
}

func bluetoothValue(faces *render.FaceSet, scale int32, label BluetoothLabel, connected bool) string {
	if !connected {
		return ""
	}
	count := label.Connected
	if count <= 0 {
		count = 1
	}
	switch {
	case label.Name == "":
		return strconv.Itoa(count)
	case count == 1:
		return fitModuleName(faces, scale, label.Name)
	default:
		suffix := fmt.Sprintf(" +%d", count-1)
		if fitted := fitModuleNameWithSuffix(faces, scale, label.Name, suffix); fitted == "" {
			return strconv.Itoa(count)
		} else {
			return fitted + suffix
		}
	}
}

// bluetoothIconFor maps power and connection state: connected wins over
// powered, and a powered-off adapter keeps the dim off glyph.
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
