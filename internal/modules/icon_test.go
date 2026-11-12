package modules

import (
	"bytes"
	"image/color"
	"log"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// iconFaces loads the same faces the bar uses at scale 1: Inter regular and
// semibold plus the CaskaydiaCove fallback at 12 px.
func iconFaces(t *testing.T) *render.FaceSet {
	t.Helper()
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Bold: bold, Fallback: fallback}
	if !faces.HasRune(cpuIcon) {
		t.Skipf("icon font %q has no cpu glyph", theme.NerdFontPattern)
	}
	return faces
}

func newIconCanvas() *render.Canvas {
	canvas := &render.Canvas{Pix: make([]byte, 1920*theme.BarHeight*4), W: 1920, H: theme.BarHeight, Stride: 1920 * 4}
	canvas.Fill(theme.BarBackground)
	return canvas
}

// inkBounds returns the tight pixel bounds of ink inside x0..x1. Ink is any
// pixel that differs from the bar background.
func inkBounds(canvas *render.Canvas, x0, x1 int32) (minX, minY, maxX, maxY int32, ok bool) {
	background := theme.BarBackground
	if x0 < 0 {
		x0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	for y := int32(0); y < canvas.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r, a := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2], canvas.Pix[offset+3]
			if b == background.B && g == background.G && r == background.R && a == background.A {
				continue
			}
			if !ok {
				minX, minY, maxX, maxY, ok = x, y, x, y, true
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minX, minY, maxX, maxY, ok
}

func hasInkColor(canvas *render.Canvas, x0, x1 int32, want color.RGBA) bool {
	for y := int32(0); y < canvas.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r, a := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2], canvas.Pix[offset+3]
			if b == want.B && g == want.G && r == want.R && a == want.A {
				return true
			}
		}
	}
	return false
}

func TestModuleIconGlyphsExist(t *testing.T) {
	faces := iconFaces(t)
	for _, icon := range []rune{
		cpuIcon, memoryIcon, diskIcon, wifiIcon,
		volumeIcon, volumeMutedIcon, batteryIcon, batteryChargingIcon,
	} {
		if !faces.HasRune(icon) {
			t.Errorf("glyph %U is missing from %q", icon, theme.NerdFontPattern)
		}
		if advance := faces.MeasureStringBold(string(icon)); advance <= 0 {
			t.Errorf("glyph %U has a zero advance", icon)
		}
	}
}

func TestIconModulesKeepTheirValues(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"cpu", cpuValue(12, true), "12%"},
		{"cpu placeholder", cpuValue(0, false), "--"},
		{"memory", memoryValue(5.84, true), "5.8gb"},
		{"memory placeholder", memoryValue(0, false), "--"},
		{"disk", diskValue(67, true), "67%"},
		{"disk placeholder", diskValue(0, false), "--"},
	}
	for _, tc := range cases {
		if tc.value != tc.want {
			t.Errorf("%s: value = %q, want %q", tc.name, tc.value, tc.want)
		}
	}
}

func TestIconModuleWidthAndGap(t *testing.T) {
	faces := iconFaces(t)
	nextLeft := int32(1900)
	iconWidth := iconFieldWidth

	t.Run("icon and value", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawCPU(canvas, faces, 1, nextLeft, 12, true)
		wantWidth := iconWidth + iconValueGap + int32(faces.MeasureStringBold("12%"))
		if width := right - left; width != wantWidth {
			t.Fatalf("cpu width = %d, want %d (icon %d + gap %d + value)", width, wantWidth, iconWidth, iconValueGap)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("cpu right edge = %d, want %d", right, nextLeft-theme.ModuleTextGap)
		}
	})

	t.Run("icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, nextLeft, "wifi home", false, true)
		if width := right - left; width != iconWidth {
			t.Fatalf("wifi width = %d, want icon field %d", width, iconWidth)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("wifi right edge = %d, want %d", right, nextLeft-theme.ModuleTextGap)
		}
	})
}

func TestIconAndValueShareABaseline(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, _ := DrawCPU(canvas, faces, 1, 1900, 12, true)
	iconWidth := iconFieldWidth

	iconMinX, iconMinY, iconMaxX, iconMaxY, ok := inkBounds(canvas, left, left+iconWidth)
	if !ok {
		t.Fatal("no icon ink")
	}
	valueMinX, valueMinY, valueMaxX, valueMaxY, ok := inkBounds(canvas, left+iconWidth+iconValueGap, left+iconWidth+iconValueGap+60)
	if !ok {
		t.Fatal("no value ink")
	}
	t.Logf("icon ink x=%d..%d y=%d..%d, value ink x=%d..%d y=%d..%d",
		iconMinX, iconMaxX, iconMinY, iconMaxY, valueMinX, valueMaxX, valueMinY, valueMaxY)
	// Sharing a baseline means the two ink bands overlap rather than sitting
	// one above the other.
	if iconMinY > valueMaxY || valueMinY > iconMaxY {
		t.Fatalf("icon ink rows %d..%d and value ink rows %d..%d do not overlap", iconMinY, iconMaxY, valueMinY, valueMaxY)
	}
	if gap := valueMinX - iconMaxX - 1; gap < iconValueGap {
		t.Fatalf("ink gap between icon and value = %d, want at least %d px", gap, iconValueGap)
	}
}

func TestIconOnlyModulesDrawOneGlyph(t *testing.T) {
	faces := iconFaces(t)
	iconWidth := iconFieldWidth

	canvas := newIconCanvas()
	left, right := DrawVolume(canvas, faces, 1, 1900, "vol 70%", false)
	if width := right - left; width != iconWidth {
		t.Fatalf("volume width = %d, want %d", width, iconWidth)
	}
	if _, _, maxX, _, ok := inkBounds(canvas, left, right+theme.ModuleTextGap); !ok || maxX >= left+iconWidth+2 {
		t.Fatalf("volume ink reaches x=%d past its %d px glyph; the value must be hidden", maxX, iconWidth)
	}

	muted := newIconCanvas()
	DrawVolume(muted, faces, 1, 1900, "vol muted", true)
	if bytes.Equal(canvas.Pix, muted.Pix) {
		t.Fatal("muted volume drew the same glyph as the normal volume")
	}

	battery := newIconCanvas()
	batteryLeft, batteryRight := DrawBattery(battery, faces, 1, 1900, "bat 80%", false)
	if width := batteryRight - batteryLeft; width != iconWidth {
		t.Fatalf("battery width = %d, want %d", width, iconWidth)
	}
	if _, _, maxX, _, ok := inkBounds(battery, batteryLeft, battery.W); !ok || maxX >= batteryLeft+iconWidth+2 {
		t.Fatalf("battery ink reaches x=%d past its %d px glyph; the label must be hidden", maxX, iconWidth)
	}
	charging := newIconCanvas()
	DrawBattery(charging, faces, 1, 1900, "bat 80%", true)
	if bytes.Equal(battery.Pix, charging.Pix) {
		t.Fatal("charging battery drew the same glyph as the normal battery")
	}
}

func TestIconModuleForegrounds(t *testing.T) {
	faces := iconFaces(t)

	critical := newIconCanvas()
	DrawCPU(critical, faces, 1, 1900, 95, true)
	if !hasInkColor(critical, 0, critical.W, theme.CPUCriticalForeground) {
		t.Error("critical CPU did not draw its icon and value in the critical colour")
	}

	charging := newIconCanvas()
	DrawBattery(charging, faces, 1, 1900, "bat 80%", true)
	if !hasInkColor(charging, 0, charging.W, theme.BatteryChargingForeground) {
		t.Error("charging battery did not draw in the charging colour")
	}

	disconnected := newIconCanvas()
	DrawWiFi(disconnected, faces, 1, 1900, "wifi --", true, true)
	if !hasInkColor(disconnected, 0, disconnected.W, theme.NetworkDisconnectedForeground) {
		t.Error("disconnected Wi-Fi did not draw in the disconnected colour")
	}

	muted := newIconCanvas()
	DrawVolume(muted, faces, 1, 1900, "vol muted", true)
	if !hasInkColor(muted, 0, muted.W, theme.VolumeForeground) {
		t.Error("muted volume did not keep the normal module colour")
	}
}

func TestEthernetKeepsItsTextLabel(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawWiFi(canvas, faces, 1, 1900, "eth enp5s0", false, false)
	wantWidth := int32(faces.MeasureStringBold("eth enp5s0"))
	if width := right - left; width != wantWidth {
		t.Fatalf("ethernet width = %d, want text width %d", width, wantWidth)
	}
}

func TestMissingIconFallsBackToText(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()

	// Without the fallback face the glyph is unavailable and the module must
	// keep its existing `cpu 12%` label instead of drawing a blank.
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	left, right := DrawCPU(canvas, textFaces, 1, 1900, 12, true)
	wantWidth := int32(faces.MeasureStringBold("cpu 12%"))
	if width := right - left; width != wantWidth {
		t.Fatalf("cpu fallback width = %d, want %d", width, wantWidth)
	}
	if right+theme.ModuleTextGap != 1900 {
		t.Fatalf("cpu fallback right edge = %d, want %d", right, 1900-theme.ModuleTextGap)
	}
}

func TestMissingIconLogsOnce(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })

	const missing rune = '\U000F0FFF'
	faces := &render.FaceSet{}
	for i := 0; i < 3; i++ {
		if hasModuleIcon(faces, missing) {
			t.Fatal("hasModuleIcon reported a glyph that is absent")
		}
	}
	lines := strings.Count(output.String(), "missing from the icon font")
	if lines != 1 {
		t.Fatalf("logged %d lines for one missing glyph, want 1: %q", lines, output.String())
	}
}

// TestRightChainDoesNotOverlap draws the six modules as the bar does, right to
// left, and checks each module keeps its 14 px gap and that the chain fits.
func TestRightChainDoesNotOverlap(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()

	nextLeft := int32(1900)
	draw := func(name string, drawFn func(*render.Canvas, *render.FaceSet, int32, int32) (int32, int32)) {
		left, right := drawFn(canvas, faces, 1, nextLeft)
		if right <= left {
			t.Fatalf("%s has an empty box %d..%d", name, left, right)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("%s right edge %d does not keep the 14 px gap to %d", name, right, nextLeft)
		}
		if left < 0 {
			t.Fatalf("%s starts off-screen at %d", name, left)
		}
		nextLeft = left
	}

	draw("battery", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawBattery(c, f, s, n, "bat 80%", false)
	})
	draw("volume", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawVolume(c, f, s, n, "vol 70%", false)
	})
	draw("wifi", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawWiFi(c, f, s, n, "wifi home", false, true)
	})
	draw("disk", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawDisk(c, f, s, n, 67, true)
	})
	draw("memory", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawMemory(c, f, s, n, 5.8, true)
	})
	draw("cpu", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawCPU(c, f, s, n, 12, true)
	})

	if chainWidth := 1900 - nextLeft; chainWidth > 900 {
		t.Fatalf("icon chain width = %d, wider than the text chain budget", chainWidth)
	}
	t.Logf("icon chain width = %d", 1900-nextLeft)
}
