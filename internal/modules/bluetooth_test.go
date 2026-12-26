package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Row glyphs used by cmd/obar/bluetooth.go. They live in package main, so the
// test repeats the codepoints; every one must exist in the same icon face.
func bluetoothRowGlyphs() map[string]rune {
	return map[string]rune{
		"headphones": '\U000F02CB',
		"headset":    '\U000F02CE',
		"earbuds":    '\U000F184F',
		"speaker":    '\U000F04C3',
		"keyboard":   '\U000F030C',
		"mouse":      '\U000F037D',
		"gamepad":    '\U000F0297',
		"phone":      '\U000F011C',
		"computer":   '\U000F0322',
		"fallback":   '\U000F00AF',
		"scan":       '\U0000F002',
		"forget":     '\U0000F1F8',
		"connected":  '\U0000F00C',
	}
}

func TestBluetoothGlyphsExist(t *testing.T) {
	faces := iconFaces(t)
	glyphs := map[string]rune{
		"off":       bluetoothOffIcon,
		"on":        bluetoothOnIcon,
		"connected": bluetoothConnectedIcon,
	}
	for name, glyph := range bluetoothRowGlyphs() {
		glyphs["row "+name] = glyph
	}
	for name, glyph := range glyphs {
		if !faces.HasIcon(glyph) {
			t.Errorf("%s glyph %U is missing from the 13 px icon face", name, glyph)
		}
		if _, ok := faces.IconBounds(glyph); !ok {
			t.Errorf("%s glyph %U has no ink bounds", name, glyph)
		}
	}
}

func TestBluetoothHiddenWithoutAdapter(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	nextLeft := int32(1900)

	left, right := DrawBluetooth(canvas, faces, 1, nextLeft, false, true, true, BluetoothLabel{Text: "bt"}, ModeIcon)
	if left != nextLeft || right != nextLeft {
		t.Fatalf("no adapter returned (%d, %d), want (%d, %d)", left, right, nextLeft, nextLeft)
	}
	if _, _, _, _, ok := inkBounds(canvas, 0, canvas.W); ok {
		t.Fatal("no adapter drew ink")
	}
}

func TestBluetoothStateGlyphsAndColours(t *testing.T) {
	tests := []struct {
		name      string
		powered   bool
		connected bool
		want      rune
		colour    color.RGBA
	}{
		{"off", false, false, bluetoothOffIcon, theme.BluetoothOffForeground},
		{"off despite a stale connection", false, true, bluetoothOffIcon, theme.BluetoothOffForeground},
		{"on", true, false, bluetoothOnIcon, theme.ModuleForeground},
		{"connected", true, true, bluetoothConnectedIcon, theme.ModuleForeground},
	}
	faces := iconFaces(t)
	for _, test := range tests {
		canvas := newIconCanvas()
		nextLeft := int32(1900)
		left, right := DrawBluetooth(canvas, faces, 1, nextLeft, true, test.powered, test.connected, BluetoothLabel{Text: "bt"}, ModeIcon)
		if width, want := right-left, iconInkWidth(t, faces, test.want); width != want {
			t.Fatalf("%s width = %d, want %d", test.name, width, want)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("%s right edge = %d, want %d", test.name, right, nextLeft-theme.ModuleTextGap)
		}
		if got, _ := bluetoothIconFor(test.powered, test.connected); got != test.want {
			t.Fatalf("%s glyph = %U, want %U", test.name, got, test.want)
		}
		if !hasInkColor(canvas, left, right, test.colour) {
			t.Fatalf("%s did not use %v", test.name, test.colour)
		}
	}
}

func TestBluetoothMissingGlyphFallsBackToText(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	canvas := newIconCanvas()
	left, right := DrawBluetooth(canvas, textFaces, 1, 1900, true, true, false, BluetoothLabel{Text: "bt"}, ModeIcon)
	want := int32(faces.MeasureStringBold("bt"))
	if width := right - left; width != want {
		t.Fatalf("fallback width = %d, want %d", width, want)
	}
}

func TestBluetoothTextModeLabels(t *testing.T) {
	faces := iconFaces(t)
	labels := []string{"bt", "bt buds", "bt phones", "bt speaker", "bt pad", "bt kb", "bt mouse", "bt phone", "bt pc", "bt 2"}
	for _, label := range labels {
		canvas := newIconCanvas()
		left, right := DrawBluetooth(canvas, faces, 1, 1900, true, true, true, BluetoothLabel{Text: label}, ModeText)
		wantWidth := int32(faces.MeasureStringBold(label))
		if width := right - left; width != wantWidth {
			t.Fatalf("%q width = %d, want %d", label, width, wantWidth)
		}
		if right+theme.ModuleTextGap != 1900 {
			t.Fatalf("%q right edge = %d, want %d", label, right, 1900-theme.ModuleTextGap)
		}
		if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
			t.Fatalf("%q did not use the normal module colour", label)
		}
	}
}

func TestBluetoothTextModeColours(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawBluetooth(canvas, faces, 1, 1900, true, false, false, BluetoothLabel{Text: "bt"}, ModeText)
	if !hasInkColor(canvas, left, right, theme.BluetoothOffForeground) {
		t.Fatal("powered-off text did not use the dim Bluetooth colour")
	}

	canvas = newIconCanvas()
	left, right = DrawBluetooth(canvas, faces, 1, 1900, true, true, true, BluetoothLabel{Text: "bt buds"}, ModeText)
	if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
		t.Fatal("connected text did not use the normal module colour")
	}
}

func TestBluetoothTextModeStaysHiddenWithoutAnAdapter(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawBluetooth(canvas, faces, 1, 1900, false, true, false, BluetoothLabel{Text: "bt"}, ModeText)
	if left != 1900 || right != 1900 {
		t.Fatalf("no adapter returned (%d, %d), want (1900, 1900)", left, right)
	}
	if _, _, _, _, ok := inkBounds(canvas, 0, canvas.W); ok {
		t.Fatal("no adapter drew a text label")
	}
}
