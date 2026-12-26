package modules

import (
	"image/color"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func assertModuleWidth(t *testing.T, name string, left, right, nextLeft, wantWidth int32) {
	t.Helper()
	if width := right - left; width != wantWidth {
		t.Fatalf("%s width = %d, want %d", name, width, wantWidth)
	}
	if right+theme.ModuleTextGap != nextLeft {
		t.Fatalf("%s right edge = %d, want %d", name, right, nextLeft-theme.ModuleTextGap)
	}
}

func boldWidth(faces *render.FaceSet, text string) int32 {
	return int32(faces.MeasureStringBold(text))
}

func iconTextWidth(faces *render.FaceSet, icon rune, value string) int32 {
	return iconInkWidthFor(faces, icon) + iconValueGap + boldWidth(faces, value)
}

func iconInkWidthFor(faces *render.FaceSet, icon rune) int32 {
	bounds, ok := faces.IconBounds(icon)
	if !ok {
		return 0
	}
	return int32(bounds.Dx())
}

func TestCPUDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	iconWidth := iconInkWidthFor(faces, cpuIcon)

	cases := []struct {
		name      string
		usage     int
		ok        bool
		mode      Mode
		wantWidth int32
	}{
		{"icon", 42, true, ModeIcon, iconWidth},
		{"icon+text", 42, true, ModeIconText, iconTextWidth(faces, cpuIcon, "42%")},
		{"text", 42, true, ModeText, boldWidth(faces, "cpu 42%")},
		{"missing icon", 0, false, ModeIcon, iconWidth},
		{"missing icon+text", 0, false, ModeIconText, iconTextWidth(faces, cpuIcon, "--")},
		{"missing text", 0, false, ModeText, boldWidth(faces, "cpu --")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawCPU(canvas, faces, 1, nextLeft, tc.usage, tc.ok, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
		})
	}

	critical := newIconCanvas()
	left, right := DrawCPU(critical, faces, 1, nextLeft, 95, true, ModeIconText)
	if !hasInkColor(critical, left, right, theme.CPUCriticalForeground) {
		t.Fatal("critical CPU icon+text did not use the critical colour")
	}
}

func TestMemoryAndDiskDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	memoryIconWidth := iconInkWidthFor(faces, memoryIcon)
	diskIconWidth := iconInkWidthFor(faces, diskIcon)

	memoryCases := []struct {
		name      string
		used      float64
		ok        bool
		mode      Mode
		wantWidth int32
	}{
		{"icon", 5.8, true, ModeIcon, memoryIconWidth},
		{"icon+text", 5.8, true, ModeIconText, iconTextWidth(faces, memoryIcon, "5.8gb")},
		{"text", 5.8, true, ModeText, boldWidth(faces, "mem 5.8gb")},
		{"missing icon", 0, false, ModeIcon, memoryIconWidth},
		{"missing icon+text", 0, false, ModeIconText, iconTextWidth(faces, memoryIcon, "--")},
		{"missing text", 0, false, ModeText, boldWidth(faces, "mem --")},
	}
	for _, tc := range memoryCases {
		t.Run("memory "+tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawMemory(canvas, faces, 1, nextLeft, tc.used, tc.ok, tc.mode)
			assertModuleWidth(t, "memory", left, right, nextLeft, tc.wantWidth)
		})
	}

	diskCases := []struct {
		name      string
		percent   int
		ok        bool
		mode      Mode
		wantWidth int32
	}{
		{"icon", 67, true, ModeIcon, diskIconWidth},
		{"icon+text", 67, true, ModeIconText, iconTextWidth(faces, diskIcon, "67%")},
		{"text", 67, true, ModeText, boldWidth(faces, "disk 67%")},
		{"missing icon", 0, false, ModeIcon, diskIconWidth},
		{"missing icon+text", 0, false, ModeIconText, iconTextWidth(faces, diskIcon, "--")},
		{"missing text", 0, false, ModeText, boldWidth(faces, "disk --")},
	}
	for _, tc := range diskCases {
		t.Run("disk "+tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawDisk(canvas, faces, 1, nextLeft, tc.percent, tc.ok, tc.mode)
			assertModuleWidth(t, "disk", left, right, nextLeft, tc.wantWidth)
		})
	}
}

func TestUpdateDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	status := updateStatus(8, false)
	glyph := UpdateIcon(faces, status.Distro)
	glyphWidth := iconInkWidthFor(faces, glyph)
	missing := updateStatus(0, true)

	cases := []struct {
		name      string
		status    lastupdate.Status
		mode      Mode
		wantWidth int32
	}{
		{"icon", status, ModeIcon, glyphWidth},
		{"icon+text", status, ModeIconText, glyphWidth + iconValueGap + boldWidth(faces, "8d")},
		{"text", status, ModeText, boldWidth(faces, "update 8d")},
		{"missing icon", missing, ModeIcon, glyphWidth},
		{"missing icon+text", missing, ModeIconText, glyphWidth + iconValueGap + boldWidth(faces, "--")},
		{"missing text", missing, ModeText, boldWidth(faces, "update --")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawUpdate(canvas, faces, 1, nextLeft, tc.status, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if !hasInkColor(canvas, left, right, updateForeground(tc.status)) {
				t.Fatalf("%s did not use its status colour", tc.name)
			}
		})
	}

	// The update module uses the same 13 px glyph, 4 px ink gap and baseline as
	// the other icon+value modules.
	canvas := newIconCanvas()
	left, _ := DrawUpdate(canvas, faces, 1, nextLeft, status, ModeIconText)
	_, iconMinY, iconMaxX, iconMaxY, ok := inkBounds(canvas, left, left+glyphWidth)
	if !ok {
		t.Fatal("update icon ink missing")
	}
	valueMinX, valueMinY, _, valueMaxY, ok := inkBounds(canvas, left+glyphWidth+iconValueGap, nextLeft)
	if !ok {
		t.Fatal("update value ink missing")
	}
	if gap := valueMinX - iconMaxX - 1; gap < 3 || gap > 5 {
		t.Fatalf("update value ink gap = %d px, want 3-5", gap)
	}
	iconCenter := iconMinY + (iconMaxY-iconMinY)/2
	valueCenter := valueMinY + (valueMaxY-valueMinY)/2
	if diff := iconCenter - valueCenter; diff < -1 || diff > 1 {
		t.Fatalf("update icon centre %d and value centre %d differ by %d", iconCenter, valueCenter, diff)
	}
}

func TestGitHubDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	iconWidth := iconInkWidthFor(faces, githubIcon)

	cases := []struct {
		name       string
		count      int
		ok, vis    bool
		mode       Mode
		wantWidth  int32
		empty      bool
		wantColour color.RGBA
	}{
		{"icon", 3, true, true, ModeIcon, iconWidth, false, theme.ModuleForeground},
		{"icon+text", 3, true, true, ModeIconText, iconTextWidth(faces, githubIcon, "3"), false, theme.ModuleForeground},
		{"text", 3, true, true, ModeText, boldWidth(faces, "gh 3"), false, theme.ModuleForeground},
		{"zero icon+text", 0, true, true, ModeIconText, iconTextWidth(faces, githubIcon, "0"), false, theme.GitHubZeroForeground},
		{"zero text", 0, true, true, ModeText, boldWidth(faces, "gh 0"), false, theme.GitHubZeroForeground},
		{"placeholder icon", 0, false, true, ModeIcon, iconWidth, false, theme.ModuleForeground},
		{"placeholder icon+text", 0, false, true, ModeIconText, iconTextWidth(faces, githubIcon, "--"), false, theme.ModuleForeground},
		{"placeholder text", 0, false, true, ModeText, boldWidth(faces, "gh --"), false, theme.ModuleForeground},
		{"hidden icon", 4, true, false, ModeIcon, 0, true, theme.ModuleForeground},
		{"hidden icon+text", 4, true, false, ModeIconText, 0, true, theme.ModuleForeground},
		{"hidden text", 4, true, false, ModeText, 0, true, theme.ModuleForeground},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawGitHub(canvas, faces, 1, nextLeft, tc.count, tc.ok, tc.vis, tc.mode)
			if tc.empty {
				if left != nextLeft || right != nextLeft {
					t.Fatalf("hidden GitHub = %d..%d, want empty", left, right)
				}
				if _, _, _, _, ok := inkBounds(canvas, 0, canvas.W); ok {
					t.Fatal("hidden GitHub drew ink")
				}
				return
			}
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if !hasInkColor(canvas, left, right, tc.wantColour) {
				t.Fatalf("%s did not use %v", tc.name, tc.wantColour)
			}
			if tc.wantColour != theme.ModuleForeground && hasInkColor(canvas, left, right, theme.ModuleForeground) {
				t.Fatalf("%s drew normal ink over the dim tone", tc.name)
			}
		})
	}
}

func TestAIUsageDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	iconWidth := iconInkWidthFor(faces, aiUsageIcon)

	okCases := []struct {
		name      string
		percent   int
		long      int
		mode      Mode
		wantWidth int32
	}{
		{"icon", 62, -1, ModeIcon, iconWidth},
		{"icon+text", 62, -1, ModeIconText, iconTextWidth(faces, aiUsageIcon, "62%")},
		{"text", 62, -1, ModeText, boldWidth(faces, "ai 62%")},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, faces, 1, nextLeft, tc.percent, tc.long, true, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if tc.mode == ModeIconText {
				if !hasInkColor(canvas, left, left+iconWidth, theme.ModuleForeground) {
					t.Fatal("neutral AI glyph wrong colour")
				}
				if !hasInkColor(canvas, left+iconWidth+iconValueGap, right, theme.ModuleForeground) {
					t.Fatal("neutral AI value wrong colour")
				}
			}
		})
	}

	for _, zone := range []struct {
		name string
		long int
		want color.RGBA
	}{
		{"warning", theme.AIUsageWarningUsage, theme.AIUsageWarningForeground},
		{"critical", theme.AIUsageCriticalUsage, theme.AIUsageCriticalForeground},
	} {
		t.Run("zone "+zone.name+" icon+text", func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, faces, 1, nextLeft, 8, zone.long, true, ModeIconText)
			if !hasInkColor(canvas, left, left+iconWidth, zone.want) {
				t.Fatalf("glyph did not take the %s zone colour", zone.name)
			}
			if !hasInkColor(canvas, left+iconWidth+iconValueGap, right, theme.ModuleForeground) {
				t.Fatalf("value took a colour in the %s zone", zone.name)
			}
			if hasInkColor(canvas, left+iconWidth+iconValueGap, right, zone.want) {
				t.Fatalf("value took the glyph's %s zone colour", zone.name)
			}
		})
		t.Run("zone "+zone.name+" text", func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, faces, 1, nextLeft, 8, zone.long, true, ModeText)
			labelWidth := boldWidth(faces, "ai ")
			if !hasInkColor(canvas, left, left+labelWidth, zone.want) {
				t.Fatalf("text label did not take the %s zone colour", zone.name)
			}
			if !hasInkColor(canvas, left+labelWidth, right, theme.ModuleForeground) {
				t.Fatalf("text value took the %s zone colour", zone.name)
			}
		})
	}

	missingCases := []struct {
		name      string
		mode      Mode
		wantWidth int32
	}{
		{"missing icon", ModeIcon, iconWidth},
		{"missing icon+text", ModeIconText, iconTextWidth(faces, aiUsageIcon, "--")},
		{"missing text", ModeText, boldWidth(faces, "ai --")},
	}
	for _, tc := range missingCases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, faces, 1, nextLeft, 0, -1, false, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
				t.Fatalf("%s not in normal colour", tc.name)
			}
		})
	}

	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	for _, tc := range []struct {
		name  string
		ok    bool
		mode  Mode
		label string
	}{
		{"ok fallback icon", true, ModeIcon, "ai 62%"},
		{"ok fallback icon+text", true, ModeIconText, "ai 62%"},
		{"missing fallback icon", false, ModeIcon, "ai --"},
		{"missing fallback icon+text", false, ModeIconText, "ai --"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, textFaces, 1, nextLeft, 62, theme.AIUsageWarningUsage, tc.ok, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, boldWidth(faces, tc.label))
		})
	}
}

func TestBatteryDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	icon := batteryIconFor(79, 2)
	iconWidth := iconInkWidthFor(faces, icon)

	okCases := []struct {
		name      string
		percent   int
		state     uint32
		mode      Mode
		wantWidth int32
	}{
		{"icon", 79, 2, ModeIcon, iconWidth},
		{"icon+text", 79, 2, ModeIconText, iconTextWidth(faces, icon, "79%")},
		{"text", 79, 2, ModeText, boldWidth(faces, "bat 79%")},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawBattery(canvas, faces, 1, nextLeft, tc.percent, tc.state, true, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
		})
	}

	for _, mode := range []Mode{ModeIcon, ModeIconText, ModeText} {
		canvas := newIconCanvas()
		left, right := DrawBattery(canvas, faces, 1, nextLeft, 0, 2, false, mode)
		assertModuleWidth(t, "unavailable", left, right, nextLeft, boldWidth(faces, "bat --"))
		if !hasInkColor(canvas, left, right, theme.BatteryForeground) {
			t.Fatalf("mode %v unavailable battery did not use the normal placeholder colour", mode)
		}
		if hasInkColor(canvas, left, right, theme.BatteryChargingForeground) ||
			hasInkColor(canvas, left, right, theme.BatteryCriticalForeground) {
			t.Fatalf("mode %v unavailable battery fabricated an active tone", mode)
		}
	}

	charging := newIconCanvas()
	left, right := DrawBattery(charging, faces, 1, nextLeft, 79, 1, true, ModeIconText)
	if !hasInkColor(charging, left, right, theme.BatteryChargingForeground) {
		t.Fatal("charging battery icon+text did not use the charging colour")
	}
	critical := newIconCanvas()
	left, right = DrawBattery(critical, faces, 1, nextLeft, 10, 2, true, ModeIconText)
	if !hasInkColor(critical, left, right, theme.BatteryCriticalForeground) {
		t.Fatal("critical battery icon+text did not use the critical colour")
	}
}

func TestBluetoothDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	absent := newIconCanvas()
	for _, mode := range []Mode{ModeIcon, ModeIconText, ModeText} {
		left, right := DrawBluetooth(absent, faces, 1, nextLeft, false, true, true, BluetoothLabel{Text: "bt"}, mode)
		if left != nextLeft || right != nextLeft {
			t.Fatalf("mode %v absent bluetooth = %d..%d, want empty", mode, left, right)
		}
	}
	if _, _, _, _, ok := inkBounds(absent, 0, absent.W); ok {
		t.Fatal("absent bluetooth drew ink")
	}

	offIconWidth := iconInkWidthFor(faces, bluetoothOffIcon)
	for _, mode := range []Mode{ModeIcon, ModeIconText} {
		canvas := newIconCanvas()
		left, right := DrawBluetooth(canvas, faces, 1, nextLeft, true, false, false, BluetoothLabel{Text: "bt"}, mode)
		assertModuleWidth(t, "off", left, right, nextLeft, offIconWidth)
		if !hasInkColor(canvas, left, right, theme.BluetoothOffForeground) {
			t.Fatalf("mode %v powered-off bluetooth did not use the dim tone", mode)
		}
	}
	offText := newIconCanvas()
	left, right := DrawBluetooth(offText, faces, 1, nextLeft, true, false, false, BluetoothLabel{Text: "bt"}, ModeText)
	assertModuleWidth(t, "off text", left, right, nextLeft, boldWidth(faces, "bt"))
	if !hasInkColor(offText, left, right, theme.BluetoothOffForeground) {
		t.Fatal("powered-off bluetooth text did not use the dim tone")
	}

	onIconWidth := iconInkWidthFor(faces, bluetoothOnIcon)
	for _, mode := range []Mode{ModeIcon, ModeIconText} {
		canvas := newIconCanvas()
		left, right := DrawBluetooth(canvas, faces, 1, nextLeft, true, true, false, BluetoothLabel{Text: "bt"}, mode)
		assertModuleWidth(t, "on", left, right, nextLeft, onIconWidth)
	}

	connectedIcon := bluetoothConnectedIcon
	connectedWidth := iconInkWidthFor(faces, connectedIcon)
	singleLabel := BluetoothLabel{Text: "bt buds", Name: "Pixel Buds", Connected: 1}
	cases := []struct {
		name      string
		mode      Mode
		label     BluetoothLabel
		connected bool
		wantWidth int32
	}{
		{"connected icon", ModeIcon, singleLabel, true, connectedWidth},
		{"connected icon+text", ModeIconText, singleLabel, true, iconTextWidth(faces, connectedIcon, "Pixel Buds")},
		{"connected text", ModeText, singleLabel, true, boldWidth(faces, "bt buds")},
		{"connected icon+text unnamed", ModeIconText, BluetoothLabel{Text: "bt 2", Connected: 2}, true, iconTextWidth(faces, connectedIcon, "2")},
		{"connected icon+text two", ModeIconText, BluetoothLabel{Text: "bt 2", Name: "Pixel Buds", Connected: 2}, true, iconTextWidth(faces, connectedIcon, "Pixel Buds +1")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawBluetooth(canvas, faces, 1, nextLeft, true, true, tc.connected, tc.label, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if tc.connected && !hasInkColor(canvas, left, right, theme.ModuleForeground) {
				t.Fatalf("%s did not use the normal colour", tc.name)
			}
		})
	}

	longName := strings.Repeat("Kitchen Speaker With A Very Long Name ", 4)
	for _, tc := range []struct {
		name      string
		connected int
		suffix    string
	}{
		{"single long", 1, ""},
		{"multi long", 3, " +2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			label := BluetoothLabel{Text: "bt buds", Name: longName, Connected: tc.connected}
			value := bluetoothValue(faces, 1, label, true)
			if !strings.Contains(value, "…") || !strings.HasSuffix(value, tc.suffix) {
				t.Fatalf("value = %q, want ellipsized suffix %q", value, tc.suffix)
			}
			if width := boldWidth(faces, value); width > theme.ModuleNameMaxWidth {
				t.Fatalf("value width = %d, want <= %d", width, theme.ModuleNameMaxWidth)
			}
			canvas := newIconCanvas()
			left, right := DrawBluetooth(canvas, faces, 1, nextLeft, true, true, true, label, ModeIconText)
			assertModuleWidth(t, tc.name, left, right, nextLeft, iconTextWidth(faces, connectedIcon, value))

			textCanvas := newIconCanvas()
			textLeft, textRight := DrawBluetooth(textCanvas, faces, 1, nextLeft, true, true, true, label, ModeText)
			assertModuleWidth(t, tc.name+" text", textLeft, textRight, nextLeft, boldWidth(faces, "bt buds"))
		})
	}

	scaledCanvas := newIconCanvas()
	scaledLabel := BluetoothLabel{Text: "bt buds", Name: longName, Connected: 2}
	scaledValue := bluetoothValue(faces, 2, scaledLabel, true)
	if width := boldWidth(faces, scaledValue); width > theme.ModuleNameMaxWidth*2 {
		t.Fatalf("scale 2 value width = %d, want <= %d", width, theme.ModuleNameMaxWidth*2)
	}
	_, _ = DrawBluetooth(scaledCanvas, faces, 2, 1900, true, true, true, scaledLabel, ModeIconText)
}

func TestWiFiDisplayModes(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	offWidth := iconInkWidthFor(faces, wifiOffIcon)
	for _, mode := range []Mode{ModeIcon, ModeIconText} {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, nextLeft, "", 0, false, true, true, 0, mode)
		assertModuleWidth(t, "disconnected", left, right, nextLeft, offWidth)
		if !hasInkColor(canvas, left, right, theme.NetworkDisconnectedForeground) {
			t.Fatalf("mode %v disconnected Wi-Fi did not use danger colour", mode)
		}
		if hasInkColor(canvas, left, right, theme.ModuleForeground) {
			t.Fatalf("mode %v disconnected Wi-Fi used normal colour", mode)
		}
	}
	offText := newIconCanvas()
	left, right := DrawWiFi(offText, faces, 1, nextLeft, "", 0, false, true, true, 0, ModeText)
	assertModuleWidth(t, "disconnected text", left, right, nextLeft, boldWidth(faces, "wifi --"))
	if !hasInkColor(offText, left, right, theme.NetworkDisconnectedForeground) {
		t.Fatal("disconnected Wi-Fi text did not use danger colour")
	}

	fullWidth := iconInkWidthFor(faces, wifiStrength4)
	connectedCases := []struct {
		name      string
		mode      Mode
		wantWidth int32
	}{
		{"icon", ModeIcon, fullWidth},
		{"icon+text", ModeIconText, iconTextWidth(faces, wifiStrength4, "home")},
		{"text", ModeText, boldWidth(faces, "wifi home")},
	}
	for _, tc := range connectedCases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawWiFi(canvas, faces, 1, nextLeft, "home", 76, true, false, true, 4, tc.mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, tc.wantWidth)
			if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
				t.Fatalf("%s did not use normal colour", tc.name)
			}
		})
	}

	restrictedWidth := iconInkWidthFor(faces, wifiRestricted)
	for _, connectivity := range []uint32{connectivityPortal, connectivityLimited} {
		canvas := newIconCanvas()
		left, right := DrawWiFi(canvas, faces, 1, nextLeft, "home", 80, true, false, true, connectivity, ModeIconText)
		assertModuleWidth(t, "restricted icon+text", left, right, nextLeft, iconTextWidth(faces, wifiRestricted, "home"))
		if !hasInkColor(canvas, left, left+restrictedWidth, theme.ModuleForeground) {
			t.Fatal("restricted Wi-Fi did not draw its restricted glyph")
		}
	}

	for _, tc := range []struct {
		name  string
		iface string
		label string
	}{
		{"ethernet", "enp5s0", "eth enp5s0"},
		{"ethernet unnamed", "", "eth"},
	} {
		for _, mode := range []Mode{ModeIcon, ModeIconText, ModeText} {
			canvas := newIconCanvas()
			left, right := DrawWiFi(canvas, faces, 1, nextLeft, tc.iface, 0, false, false, false, 0, mode)
			assertModuleWidth(t, tc.name, left, right, nextLeft, boldWidth(faces, tc.label))
			if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
				t.Fatalf("%s mode %v did not use normal colour", tc.name, mode)
			}
		}
	}

	longSSID := strings.Repeat("Cafe Lumen Guest Network ", 6)
	fitted := fitModuleName(faces, 1, longSSID)
	if !strings.Contains(fitted, "…") || boldWidth(faces, fitted) > theme.ModuleNameMaxWidth {
		t.Fatalf("fitted SSID = %q width %d, want ellipsis within %d", fitted, boldWidth(faces, fitted), theme.ModuleNameMaxWidth)
	}
	iconOnly := newIconCanvas()
	left, right = DrawWiFi(iconOnly, faces, 1, nextLeft, longSSID, 76, true, false, true, 4, ModeIcon)
	assertModuleWidth(t, "long ssid icon", left, right, nextLeft, fullWidth)
	iconText := newIconCanvas()
	left, right = DrawWiFi(iconText, faces, 1, nextLeft, longSSID, 76, true, false, true, 4, ModeIconText)
	assertModuleWidth(t, "long ssid icon+text", left, right, nextLeft, iconTextWidth(faces, wifiStrength4, fitted))
	textMode := newIconCanvas()
	left, right = DrawWiFi(textMode, faces, 1, nextLeft, longSSID, 76, true, false, true, 4, ModeText)
	assertModuleWidth(t, "long ssid text", left, right, nextLeft, boldWidth(faces, "wifi "+fitted))
	if width := right - left; width >= boldWidth(faces, "wifi "+longSSID) {
		t.Fatalf("long SSID text width %d was not capped below full %d", width, boldWidth(faces, "wifi "+longSSID))
	}
	scaledFitted := fitModuleName(faces, 2, longSSID)
	if width := boldWidth(faces, scaledFitted); width > theme.ModuleNameMaxWidth*2 {
		t.Fatalf("scale 2 fitted SSID width = %d, want <= %d", width, theme.ModuleNameMaxWidth*2)
	}
}

func TestFitModuleNameRespectsCapAndScale(t *testing.T) {
	faces := iconFaces(t)
	if got := fitModuleName(faces, 1, "Pixel Buds"); got != "Pixel Buds" {
		t.Fatalf("short name = %q, want unchanged", got)
	}
	if got := fitModuleName(faces, 1, ""); got != "" {
		t.Fatalf("empty name = %q, want empty", got)
	}
	long := strings.Repeat("Home Network ", 12)
	for _, scale := range []int32{1, 2, 3} {
		fitted := fitModuleName(faces, scale, long)
		if !strings.Contains(fitted, "…") {
			t.Fatalf("scale %d long name = %q, want ellipsis", scale, fitted)
		}
		if width := boldWidth(faces, fitted); width > theme.ModuleNameMaxWidth*scale {
			t.Fatalf("scale %d fitted width = %d, want <= %d", scale, width, theme.ModuleNameMaxWidth*scale)
		}
	}
}
