package modules

import (
	"bytes"
	"crypto/sha256"
	"image/color"
	"log"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// iconFaces loads the same faces the bar uses at scale 1: Inter regular and
// semibold at 12 px, the Nerd fallback at 12 px for the nix glyph, and the
// 13 px icon face for the six module glyphs.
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
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.ModuleIconSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	chevron, err := render.LoadFace(theme.NerdFontPattern, float64(theme.TrayChevronSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Bold: bold, Fallback: fallback, Icon: icon, Chevron: chevron}
	if !faces.HasIcon(cpuIcon) {
		t.Skipf("icon font %q has no cpu glyph", theme.NerdFontPattern)
	}
	return faces
}

func newIconCanvas() *render.Canvas {
	canvas := &render.Canvas{Pix: make([]byte, 1920*theme.BarHeight*4), W: 1920, H: theme.BarHeight, Stride: 1920 * 4}
	canvas.Fill(theme.BarBackground)
	return canvas
}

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

func iconInkWidth(t *testing.T, faces *render.FaceSet, icon rune) int32 {
	t.Helper()
	bounds, ok := faces.IconBounds(icon)
	if !ok {
		t.Fatalf("no ink bounds for %U", icon)
	}
	return int32(bounds.Dx())
}

func allModuleIcons() []rune {
	icons := []rune{
		cpuIcon, memoryIcon, diskIcon,
		wifiStrength0, wifiStrength1, wifiStrength2, wifiStrength3, wifiStrength4,
		wifiRestricted, wifiOffIcon,
		volumeLowIcon, volumeMediumIcon, volumeHighIcon, volumeMuteIcon,
	}
	return append(icons, batteryIcons[:]...)
}

func TestModuleIconGlyphsExist(t *testing.T) {
	faces := iconFaces(t)
	for _, icon := range allModuleIcons() {
		if !faces.HasIcon(icon) {
			t.Errorf("glyph %U is missing from the 13 px icon face", icon)
		}
		if _, ok := faces.IconBounds(icon); !ok {
			t.Errorf("glyph %U has no ink bounds", icon)
		}
	}
	for _, icon := range batteryChargingIcons {
		if !faces.HasIcon(icon) {
			t.Errorf("charging glyph %U is missing from the 13 px icon face", icon)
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
		left, right := DrawCPU(canvas, faces, 1, nextLeft, 12, true, ModeIconText)
		wantWidth := iconInkWidth(t, faces, cpuIcon) + iconValueGap + int32(faces.MeasureStringBold("12%"))
		assertBox(t, "cpu", left, right, wantWidth)
	})

	t.Run("wifi icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, nextLeft, "home", 76, true, false, true, 4, ModeIcon)
		assertBox(t, "wifi", left, right, iconInkWidth(t, faces, wifiStrength4))
	})

	t.Run("volume icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawVolume(canvas, faces, 1, nextLeft, 85, false, true, ModeIcon)
		assertBox(t, "volume", left, right, iconInkWidth(t, faces, volumeHighIcon))
	})

	t.Run("battery icon only", func(t *testing.T) {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, nextLeft, 79, 2, true, ModeIcon)
		assertBox(t, "battery", left, right, iconInkWidth(t, faces, batteryIconFor(79, 2)))
	})
}

func TestIconAndValueShareABaseline(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, _ := DrawCPU(canvas, faces, 1, 1900, 12, true, ModeIconText)
	iconWidth := iconInkWidth(t, faces, cpuIcon)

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
	if iconMinY > valueMaxY || valueMinY > iconMaxY {
		t.Fatalf("icon ink rows %d..%d and value ink rows %d..%d do not overlap", iconMinY, iconMaxY, valueMinY, valueMaxY)
	}
	iconCenter := iconMinY + (iconMaxY-iconMinY)/2
	valueCenter := valueMinY + (valueMaxY-valueMinY)/2
	if diff := iconCenter - valueCenter; diff < -1 || diff > 1 {
		t.Fatalf("icon ink centre %d and value ink centre %d differ by more than 1 px", iconCenter, valueCenter)
	}
	if gap := valueMinX - iconMaxX - 1; gap < iconValueGap {
		t.Fatalf("ink gap between icon and value = %d, want at least %d px", gap, iconValueGap)
	}
}

func TestWiFiStateGlyphs(t *testing.T) {
	tests := []struct {
		name         string
		strength     uint8
		hasStrength  bool
		disconnected bool
		connectivity uint32
		want         rune
	}{
		{"outline at 0", 0, true, false, 4, wifiStrength0},
		{"outline at 14", 14, true, false, 4, wifiStrength0},
		{"weak at 15", 15, true, false, 4, wifiStrength1},
		{"weak at 39", 39, true, false, 4, wifiStrength1},
		{"medium at 40", 40, true, false, 4, wifiStrength2},
		{"medium at 49", 49, true, false, 4, wifiStrength2},
		{"third at 50", 50, true, false, 4, wifiStrength3},
		{"third at 59", 59, true, false, 4, wifiStrength3},
		{"full at 60", 60, true, false, 4, wifiStrength4},
		{"full at 100", 100, true, false, 4, wifiStrength4},
		{"portal", 80, true, false, 2, wifiRestricted},
		{"limited", 80, true, false, 3, wifiRestricted},
		{"unknown strength", 0, false, false, 4, wifiStrength0},
		{"disconnected", 80, true, true, 0, wifiOffIcon},
	}
	for _, tt := range tests {
		if got := wifiIconFor(tt.strength, tt.hasStrength, tt.disconnected, tt.connectivity); got != tt.want {
			t.Errorf("%s: wifiIconFor() = %U, want %U", tt.name, got, tt.want)
		}
	}

	faces := iconFaces(t)
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, 1900, "home", tt.strength, tt.hasStrength,
			tt.disconnected, true, tt.connectivity, ModeIcon)
		wantWidth := iconInkWidth(t, faces, tt.want)
		if width := right - left; width != wantWidth {
			t.Fatalf("%s: wifi width = %d, want %d", tt.name, width, wantWidth)
		}
		if _, _, _, _, ok := inkBounds(canvas, left, right); !ok {
			t.Fatalf("%s: wifi drew no glyph", tt.name)
		}
		want := theme.ModuleForeground
		if tt.disconnected {
			want = theme.NetworkDisconnectedForeground
		}
		if !hasInkColor(canvas, left, right, want) {
			t.Fatalf("%s: wifi did not use %v", tt.name, want)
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
		{"low at 0", 0, false, true, volumeLowIcon},
		{"low at 32", 32, false, true, volumeLowIcon},
		{"medium at 33", 33, false, true, volumeMediumIcon},
		{"medium at 65", 65, false, true, volumeMediumIcon},
		{"high at 66", 66, false, true, volumeHighIcon},
		{"high", 100, false, true, volumeHighIcon},
	}
	for _, tt := range tests {
		if got := VolumeIconFor(tt.percentage, tt.muted); got != tt.want {
			t.Errorf("%s: VolumeIconFor() = %U, want %U", tt.name, got, tt.want)
		}
	}

	faces := iconFaces(t)
	seen := map[rune]bool{}
	for _, tt := range tests {
		if !tt.ok {
			continue
		}
		canvas := newIconCanvas()
		left, right := DrawVolume(canvas, faces, 1, 1900, tt.percentage, tt.muted, true, ModeIcon)
		wantWidth := iconInkWidth(t, faces, tt.want)
		if width := right - left; width != wantWidth {
			t.Fatalf("%s: volume width = %d, want %d", tt.name, width, wantWidth)
		}
		if !hasInkColor(canvas, left, right, theme.VolumeForeground) {
			t.Fatalf("%s: volume did not use the normal colour", tt.name)
		}
		seen[tt.want] = true
	}
	if len(seen) != 4 {
		t.Fatalf("volume states used %d glyphs, want 4 distinct", len(seen))
	}

	unknown := newIconCanvas()
	left, right := DrawVolume(unknown, faces, 1, 1900, 0, false, false, ModeIcon)
	wantWidth := int32(faces.MeasureStringBold("vol --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("unknown volume width = %d, want text placeholder width %d", width, wantWidth)
	}
}

func TestBatteryIconMapping(t *testing.T) {
	tests := []struct {
		name       string
		percentage int
		state      uint32
		want       rune
	}{
		{"0%", 0, 2, batteryIcons[0]},
		{"9%", 9, 2, batteryIcons[0]},
		{"10%", 10, 2, batteryIcons[1]},
		{"19%", 19, 2, batteryIcons[1]},
		{"20%", 20, 2, batteryIcons[2]},
		{"79%", 79, 2, batteryIcons[7]},
		{"90%", 90, 2, batteryIcons[9]},
		{"100% clamps to full", 100, 2, batteryIcons[9]},
		{"charging 0%", 0, 1, batteryChargingIcons[0]},
		{"charging 79%", 79, 1, batteryChargingIcons[7]},
		{"charging 100%", 100, 1, batteryChargingIcons[9]},
		{"fully charged", 100, 4, batteryChargingIcons[9]},
	}
	for _, tt := range tests {
		if got := batteryIconFor(tt.percentage, tt.state); got != tt.want {
			t.Errorf("%s: batteryIconFor() = %U, want %U", tt.name, got, tt.want)
		}
	}

	faces := iconFaces(t)
	for _, tt := range tests[:len(tests)-1] {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, 1900, tt.percentage, tt.state, true, ModeIcon)
		wantWidth := iconInkWidth(t, faces, tt.want)
		if width := right - left; width != wantWidth {
			t.Fatalf("%s: battery width = %d, want %d", tt.name, width, wantWidth)
		}
		if _, _, _, _, ok := inkBounds(canvas, left, right); !ok {
			t.Fatalf("%s: battery drew no glyph", tt.name)
		}
	}
}

func TestBatteryTenStepDistinctness(t *testing.T) {
	faces := iconFaces(t)
	seen := map[[32]byte]int{}
	for i := range batteryIcons {
		canvas := newIconCanvas()
		DrawBattery(canvas, faces, 1, 1900, i*10, 2, true, ModeIcon)
		hash := sha256.Sum256(canvas.Pix)
		seen[hash]++
	}
	t.Logf("10 battery steps rasterise to %d distinct icons at 13 px", len(seen))
	if len(seen) < 2 {
		t.Fatalf("all ten battery steps drew the same bitmap")
	}
}

func TestBatteryColours(t *testing.T) {
	faces := iconFaces(t)

	alert := newIconCanvas()
	alertLeft, alertRight := DrawBattery(alert, faces, 1, 1900, batteryAlertPercent, 2, true, ModeIcon)
	if !hasInkColor(alert, alertLeft, alertRight, theme.BatteryCriticalForeground) {
		t.Fatal("battery at the alert threshold did not use the danger colour")
	}

	above := newIconCanvas()
	aboveLeft, aboveRight := DrawBattery(above, faces, 1, 1900, batteryAlertPercent+1, 2, true, ModeIcon)
	if !hasInkColor(above, aboveLeft, aboveRight, theme.BatteryForeground) {
		t.Fatal("battery above the alert threshold did not use the normal colour")
	}

	charging := newIconCanvas()
	chargingLeft, chargingRight := DrawBattery(charging, faces, 1, 1900, 79, 1, true, ModeIcon)
	if !hasInkColor(charging, chargingLeft, chargingRight, theme.BatteryChargingForeground) {
		t.Fatal("charging battery did not use the charging colour")
	}

	full := newIconCanvas()
	fullLeft, fullRight := DrawBattery(full, faces, 1, 1900, 100, 4, true, ModeIcon)
	if !hasInkColor(full, fullLeft, fullRight, theme.BatteryForeground) {
		t.Fatal("fully charged battery did not use the normal colour")
	}
}

func TestBatteryUnavailableUsesTheTextPlaceholder(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawBattery(canvas, faces, 1, 1900, 0, 2, false, ModeIcon)
	wantWidth := int32(faces.MeasureStringBold("bat --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("unknown battery width = %d, want %d", width, wantWidth)
	}
}

func TestIconModuleForegrounds(t *testing.T) {
	faces := iconFaces(t)

	critical := newIconCanvas()
	DrawCPU(critical, faces, 1, 1900, 95, true, ModeIcon)
	if !hasInkColor(critical, 0, critical.W, theme.CPUCriticalForeground) {
		t.Error("critical CPU did not draw its icon and value in the critical colour")
	}

	charging := newIconCanvas()
	DrawBattery(charging, faces, 1, 1900, 79, 1, true, ModeIcon)
	if !hasInkColor(charging, 0, charging.W, theme.BatteryChargingForeground) {
		t.Error("charging battery did not draw in the charging colour")
	}

	disconnected := newIconCanvas()
	DrawWiFi(disconnected, faces, 1, 1900, "", 0, false, true, true, 0, ModeIcon)
	if !hasInkColor(disconnected, 0, disconnected.W, theme.NetworkDisconnectedForeground) {
		t.Error("disconnected Wi-Fi did not draw in the disconnected colour")
	}

	muted := newIconCanvas()
	DrawVolume(muted, faces, 1, 1900, 85, true, true, ModeIcon)
	if !hasInkColor(muted, 0, muted.W, theme.VolumeForeground) {
		t.Error("muted volume did not keep the normal module colour")
	}
}

func TestEthernetKeepsItsTextLabel(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawWiFi(canvas, faces, 1, 1900, "enp5s0", 0, false, false, false, 0, ModeIcon)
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
			return DrawCPU(c, textFaces, 1, 1900, 12, true, ModeIcon)
		}},
		{"wifi", "wifi home", func(c *render.Canvas) (int32, int32) {
			return DrawWiFi(c, textFaces, 1, 1900, "home", 76, true, false, true, 4, ModeIcon)
		}},
		{"volume", "vol 85%", func(c *render.Canvas) (int32, int32) {
			return DrawVolume(c, textFaces, 1, 1900, 85, false, true, ModeIcon)
		}},
		{"volume-muted", "vol muted", func(c *render.Canvas) (int32, int32) {
			return DrawVolume(c, textFaces, 1, 1900, 85, true, true, ModeIcon)
		}},
		{"battery", "bat 79%", func(c *render.Canvas) (int32, int32) {
			return DrawBattery(c, textFaces, 1, 1900, 79, 2, true, ModeIcon)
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

func TestHasGlyph(t *testing.T) {
	faces := iconFaces(t)
	for _, id := range []string{"cpu", "memory", "disk"} {
		if !HasGlyph(faces, id) {
			t.Fatalf("HasGlyph(%q) = false, want true", id)
		}
	}
	if HasGlyph(faces, "wifi") || HasGlyph(faces, "") {
		t.Fatal("HasGlyph accepted a non-system module id")
	}
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	if HasGlyph(textFaces, "cpu") {
		t.Fatal("HasGlyph reported a glyph missing from the face set")
	}
	if HasGlyph(nil, "cpu") {
		t.Fatal("HasGlyph(nil) reported a glyph")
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

func TestValueGapsAreConsistent(t *testing.T) {
	faces := iconFaces(t)
	tests := []struct {
		name string
		icon rune
		draw func(*render.Canvas) (int32, int32)
	}{
		{"cpu", cpuIcon, func(c *render.Canvas) (int32, int32) { return DrawCPU(c, faces, 1, 1900, 12, true, ModeIconText) }},
		{"memory", memoryIcon, func(c *render.Canvas) (int32, int32) { return DrawMemory(c, faces, 1, 1900, 5.8, true, ModeIconText) }},
		{"disk", diskIcon, func(c *render.Canvas) (int32, int32) { return DrawDisk(c, faces, 1, 1900, 68, true, ModeIconText) }},
	}
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, _ := tt.draw(canvas)
		inkWidth := iconInkWidth(t, faces, tt.icon)
		_, iconMinY, iconMaxX, iconMaxY, ok := inkBounds(canvas, left, left+inkWidth)
		if !ok {
			t.Fatalf("%s: no icon ink", tt.name)
		}
		valueMinX, valueMinY, _, valueMaxY, ok := inkBounds(canvas, left+inkWidth+iconValueGap, left+inkWidth+iconValueGap+80)
		if !ok {
			t.Fatalf("%s: no value ink", tt.name)
		}
		gap := valueMinX - iconMaxX - 1
		if gap < 3 || gap > 5 {
			t.Fatalf("%s: value ink gap = %d px, want 3-5", tt.name, gap)
		}
		iconCenter := iconMinY + (iconMaxY-iconMinY)/2
		valueCenter := valueMinY + (valueMaxY-valueMinY)/2
		if diff := iconCenter - valueCenter; diff < -1 || diff > 1 {
			t.Fatalf("%s: icon ink centre %d and value ink centre %d differ by more than 1 px", tt.name, iconCenter, valueCenter)
		}
	}
}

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
		return DrawBattery(c, f, s, n, 79, 2, true, ModeIcon)
	})
	draw("volume", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawVolume(c, f, s, n, 85, false, true, ModeIcon)
	})
	draw("wifi", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawWiFi(c, f, s, n, "home", 76, true, false, true, 4, ModeIcon)
	})
	draw("disk", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawDisk(c, f, s, n, 67, true, ModeIcon)
	})
	draw("memory", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawMemory(c, f, s, n, 5.8, true, ModeIcon)
	})
	draw("cpu", func(c *render.Canvas, f *render.FaceSet, s, n int32) (int32, int32) {
		return DrawCPU(c, f, s, n, 12, true, ModeIcon)
	})

	if chainWidth := 1900 - nextLeft; chainWidth > 900 {
		t.Fatalf("icon chain width = %d, wider than the text chain budget", chainWidth)
	}
	t.Logf("icon chain width = %d", 1900-nextLeft)
}
