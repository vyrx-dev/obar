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

// inkTint classifies any drawn pixel by its blend. The bar background and both
// module foregrounds are neutral, and the danger colour keeps G == B while R
// rises, so a thin antialiased glyph still reports its state.
func inkTint(canvas *render.Canvas, x0, x1 int32) (gray, red bool) {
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
			if r == g && g == b {
				gray = true
			}
			if r > g && g == b {
				red = true
			}
		}
	}
	return gray, red
}

func TestModuleIconGlyphsExist(t *testing.T) {
	faces := iconFaces(t)
	for _, icon := range []rune{
		cpuIcon, memoryIcon, diskIcon,
		wifiIcon, wifiPortalIcon, wifiOffIcon,
		volumeLowIcon, volumeHighIcon, volumeMuteIcon,
		batteryLowIcon, batteryMediumIcon, batteryHighIcon,
		batteryChargingLowIcon, batteryChargingMedIcon, batteryChargingHighIcon,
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

	assertBox := func(t *testing.T, name string, left, right, wantWidth int32) {
		t.Helper()
		if width := right - left; width != wantWidth {
			t.Fatalf("%s width = %d, want %d", name, width, wantWidth)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("%s right edge = %d, want %d", name, right, nextLeft-theme.ModuleTextGap)
		}
	}

	t.Run("cpu icon and value", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawCPU(canvas, faces, 1, nextLeft, 12, true)
		wantWidth := iconWidth + iconValueGap + int32(faces.MeasureStringBold("12%"))
		assertBox(t, "cpu", left, right, wantWidth)
	})

	t.Run("wifi arc and meter", func(t *testing.T) {
		bounds, ok := faces.GlyphBounds(wifiIcon)
		if !ok {
			t.Skip("wifi glyph unavailable")
		}
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, nextLeft, "wifi home", 76, true, false, true, 4)
		assertBox(t, "wifi", left, right, int32(bounds.Dx())+1+wifiMeterWidth)
	})

	t.Run("volume icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawVolume(canvas, faces, 1, nextLeft, 85, false, true)
		assertBox(t, "volume", left, right, iconWidth)
	})

	t.Run("battery icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, nextLeft, 79, true, false)
		assertBox(t, "battery", left, right, iconWidth)
	})

	t.Run("charging battery keeps the field", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, nextLeft, 79, true, true)
		assertBox(t, "charging battery", left, right, iconWidth)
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

func TestWiFiStrengthMeter(t *testing.T) {
	faces := iconFaces(t)
	bounds, ok := faces.GlyphBounds(wifiIcon)
	if !ok {
		t.Skip("wifi glyph unavailable")
	}
	tests := []struct {
		name     string
		strength uint8
		wantBars int
	}{
		{"weak", 0, 1},
		{"weak at 39", 39, 1},
		{"medium at 40", 40, 2},
		{"medium at 59", 59, 2},
		{"strong at 60", 60, 3},
		{"strong", 100, 3},
	}
	for _, tt := range tests {
		if got := wifiStrengthBars(tt.strength); got != tt.wantBars {
			t.Errorf("%s: wifiStrengthBars() = %d, want %d", tt.name, got, tt.wantBars)
		}
		canvas := newIconCanvas()
		left, _ := DrawWiFi(canvas, faces, 1, 1900, "wifi home", tt.strength, true, false, true, 4)
		meterX := left + int32(bounds.Dx()) + 1
		bars := 0
		for i := 0; i < 3; i++ {
			if _, _, _, _, ok := inkBounds(canvas, meterX+int32(i*2), meterX+int32(i*2)+1); ok {
				bars++
			}
		}
		if bars != tt.wantBars {
			t.Fatalf("%s: drew %d meter bars, want %d", tt.name, bars, tt.wantBars)
		}
		if gray, red := inkTint(canvas, left, left+int32(bounds.Dx())+1+wifiMeterWidth); !gray || red {
			t.Fatalf("%s: wifi did not use the normal grey (gray=%v red=%v)", tt.name, gray, red)
		}
	}
}

func TestWiFiSpecialStates(t *testing.T) {
	faces := iconFaces(t)
	tests := []struct {
		name         string
		strength     uint8
		hasStrength  bool
		disconnected bool
		connectivity uint32
		wantRed      bool
	}{
		{"portal", 80, true, false, 2, false},
		{"limited", 80, true, false, 3, false},
		{"unknown strength", 0, false, false, 4, false},
		{"disconnected", 0, false, true, 0, true},
	}
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, 1900, "wifi home", tt.strength, tt.hasStrength,
			tt.disconnected, true, tt.connectivity)
		if width := right - left; width != iconFieldWidth {
			t.Fatalf("%s: wifi width = %d, want %d", tt.name, width, iconFieldWidth)
		}
		if _, _, _, _, ok := inkBounds(canvas, left, right); !ok {
			t.Fatalf("%s: wifi drew no glyph", tt.name)
		}
		gray, red := inkTint(canvas, left, right)
		if tt.wantRed && !red {
			t.Fatalf("%s: wifi did not use the danger colour", tt.name)
		}
		if !tt.wantRed && (!gray || red) {
			t.Fatalf("%s: wifi did not use the normal grey (gray=%v red=%v)", tt.name, gray, red)
		}
	}
}

func TestVolumeStateGlyphs(t *testing.T) {
	tests := []struct {
		name       string
		percentage int
		muted      bool
		ok         bool
		want       rune
	}{
		{"muted", 85, true, true, volumeMuteIcon},
		{"muted unknown level", 0, true, false, volumeMuteIcon},
		{"mute at zero", 0, false, true, volumeMuteIcon},
		{"low at 1", 1, false, true, volumeLowIcon},
		{"low at 50", 50, false, true, volumeLowIcon},
		{"high at 51", 51, false, true, volumeHighIcon},
		{"high", 100, false, true, volumeHighIcon},
	}
	for _, tt := range tests {
		if got := volumeIconFor(tt.percentage, tt.muted); got != tt.want {
			t.Errorf("%s: volumeIconFor() = %U, want %U", tt.name, got, tt.want)
		}
	}

	faces := iconFaces(t)
	seen := map[rune]bool{}
	for _, tt := range tests {
		if !tt.ok {
			continue
		}
		canvas := newIconCanvas()
		left, right := DrawVolume(canvas, faces, 1, 1900, tt.percentage, tt.muted, true)
		if width := right - left; width != iconFieldWidth {
			t.Fatalf("%s: volume width = %d, want %d", tt.name, width, iconFieldWidth)
		}
		if !hasInkColor(canvas, left, right, theme.VolumeForeground) {
			t.Fatalf("%s: volume did not use the normal colour", tt.name)
		}
		seen[tt.want] = true
	}
	if len(seen) != 3 {
		t.Fatalf("volume states used %d glyphs, want 3 distinct", len(seen))
	}

	unknown := newIconCanvas()
	left, right := DrawVolume(unknown, faces, 1, 1900, 0, false, false)
	wantWidth := int32(faces.MeasureStringBold("vol --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("unknown volume width = %d, want text placeholder width %d", width, wantWidth)
	}
}

func TestBatteryLevelGlyphs(t *testing.T) {
	tests := []struct {
		name       string
		percentage int
		charging   bool
		want       rune
	}{
		{"low at 0", 0, false, batteryLowIcon},
		{"low at 30", 30, false, batteryLowIcon},
		{"medium at 31", 31, false, batteryMediumIcon},
		{"medium at 70", 70, false, batteryMediumIcon},
		{"high at 71", 71, false, batteryHighIcon},
		{"high at 100", 100, false, batteryHighIcon},
		{"charging low", 0, true, batteryChargingLowIcon},
		{"charging medium", 31, true, batteryChargingMedIcon},
		{"charging high", 71, true, batteryChargingHighIcon},
	}
	for _, tt := range tests {
		if got := batteryIconFor(tt.percentage, tt.charging); got != tt.want {
			t.Errorf("%s: batteryIconFor() = %U, want %U", tt.name, got, tt.want)
		}
	}

	faces := iconFaces(t)
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, 1900, tt.percentage, true, tt.charging)
		if width := right - left; width != iconFieldWidth {
			t.Fatalf("%s: battery width = %d, want %d", tt.name, width, iconFieldWidth)
		}
		if _, _, _, _, ok := inkBounds(canvas, left, right); !ok {
			t.Fatalf("%s: battery drew no glyph", tt.name)
		}
	}

	alert := newIconCanvas()
	alertLeft, alertRight := DrawBattery(alert, faces, 1, 1900, batteryAlertPercent, true, false)
	if !hasInkColor(alert, alertLeft, alertRight, theme.BatteryCriticalForeground) {
		t.Fatal("battery at the alert threshold did not use the danger colour")
	}
	if hasInkColor(alert, alertLeft, alertRight, theme.BatteryForeground) {
		t.Fatal("battery at the alert threshold also used the normal colour")
	}

	above := newIconCanvas()
	aboveLeft, aboveRight := DrawBattery(above, faces, 1, 1900, batteryAlertPercent+1, true, false)
	if !hasInkColor(above, aboveLeft, aboveRight, theme.BatteryForeground) {
		t.Fatal("battery above the alert threshold did not use the normal colour")
	}

	alertCharging := newIconCanvas()
	chargingLeft, chargingRight := DrawBattery(alertCharging, faces, 1, 1900, batteryAlertPercent, true, true)
	if !hasInkColor(alertCharging, chargingLeft, chargingRight, theme.BatteryCriticalForeground) {
		t.Fatal("alert battery did not keep the danger colour while charging")
	}
	if hasInkColor(alertCharging, chargingLeft, chargingRight, theme.BatteryChargingForeground) {
		t.Fatal("alert battery also used the charging colour")
	}
}

func TestBatteryUnavailableUsesTheTextPlaceholder(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawBattery(canvas, faces, 1, 1900, 0, false, false)
	wantWidth := int32(faces.MeasureStringBold("bat --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("unknown battery width = %d, want %d", width, wantWidth)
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
	DrawBattery(charging, faces, 1, 1900, 79, true, true)
	if !hasInkColor(charging, 0, charging.W, theme.BatteryChargingForeground) {
		t.Error("charging battery did not draw in the charging colour")
	}

	disconnected := newIconCanvas()
	DrawWiFi(disconnected, faces, 1, 1900, "wifi --", 0, false, true, true, 0)
	if !hasInkColor(disconnected, 0, disconnected.W, theme.NetworkDisconnectedForeground) {
		t.Error("disconnected Wi-Fi did not draw in the disconnected colour")
	}

	muted := newIconCanvas()
	DrawVolume(muted, faces, 1, 1900, 85, true, true)
	if !hasInkColor(muted, 0, muted.W, theme.VolumeForeground) {
		t.Error("muted volume did not keep the normal module colour")
	}
}

func TestEthernetKeepsItsTextLabel(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawWiFi(canvas, faces, 1, 1900, "eth enp5s0", 0, false, false, false, 0)
	wantWidth := int32(faces.MeasureStringBold("eth enp5s0"))
	if width := right - left; width != wantWidth {
		t.Fatalf("ethernet width = %d, want text width %d", width, wantWidth)
	}
}

func TestMissingIconFallsBackToText(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	tests := []struct {
		name      string
		wantLabel string
		draw      func(*render.Canvas) (int32, int32)
	}{
		{"cpu", "cpu 12%", func(c *render.Canvas) (int32, int32) {
			return DrawCPU(c, textFaces, 1, 1900, 12, true)
		}},
		{"wifi", "wifi home", func(c *render.Canvas) (int32, int32) {
			return DrawWiFi(c, textFaces, 1, 1900, "wifi home", 76, true, false, true, 4)
		}},
		{"volume", "vol --", func(c *render.Canvas) (int32, int32) {
			return DrawVolume(c, textFaces, 1, 1900, 85, false, true)
		}},
		{"battery", "bat --", func(c *render.Canvas) (int32, int32) {
			return DrawBattery(c, textFaces, 1, 1900, 79, true, false)
		}},
	}
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := tt.draw(canvas)
		wantWidth := int32(faces.MeasureStringBold(tt.wantLabel))
		if width := right - left; width != wantWidth {
			t.Fatalf("%s fallback width = %d, want %d for %q", tt.name, width, wantWidth, tt.wantLabel)
		}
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
		return DrawBattery(c, f, s, n, 79, true, false)
	})
	draw("volume", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawVolume(c, f, s, n, 85, false, true)
	})
	draw("wifi", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawWiFi(c, f, s, n, "wifi home", 76, true, false, true, 4)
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
