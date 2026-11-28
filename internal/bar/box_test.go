package bar

import "testing"

func TestWiFiBoxAndPopupAnchor(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleWiFi).Store(packBox(1400, 1490))
	if !b.WiFiContains(1400, 10) || !b.WiFiContains(1489, 27) {
		t.Fatal("Wi-Fi hit box does not contain its own edges")
	}
	if b.WiFiContains(1399, 10) || b.WiFiContains(1490, 10) || b.WiFiContains(1400, 28) {
		t.Fatal("Wi-Fi hit box contains a point outside it")
	}
	left, width := b.WiFiPopupAnchor()
	if left != 1400 || width != 90 {
		t.Fatalf("WiFiPopupAnchor() = (%d, %d), want (1400, 90)", left, width)
	}

	b.box(ModuleWiFi).Store(0)
	if left, width := b.WiFiPopupAnchor(); left != 0 || width != 0 {
		t.Fatalf("empty WiFiPopupAnchor() = (%d, %d), want (0, 0)", left, width)
	}
}

func TestClockBoxAndPopupAnchor(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleClock).Store(packBox(1640, 1694))
	if !b.ClockContains(1640, 10) || !b.ClockContains(1693, 27) {
		t.Fatal("clock hit box does not contain its own edges")
	}
	if b.ClockContains(1639, 10) || b.ClockContains(1694, 10) || b.ClockContains(1640, 28) {
		t.Fatal("clock hit box contains a point outside it")
	}
	left, width := b.ClockPopupAnchor()
	if left != 1640 || width != 54 {
		t.Fatalf("ClockPopupAnchor() = (%d, %d), want (1640, 54)", left, width)
	}
	if b.DragAllowed(1650, 10) {
		t.Fatal("the clock starts a bar drag")
	}
	if !b.DragAllowed(1639, 10) {
		t.Fatal("the gap left of the clock is no longer draggable")
	}

	b.box(ModuleClock).Store(0)
	if left, width := b.ClockPopupAnchor(); left != 0 || width != 0 {
		t.Fatalf("empty ClockPopupAnchor() = (%d, %d), want (0, 0)", left, width)
	}
}

func TestDragAllowedOnlyOnEmptyBackground(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleWorkspaces).Store(packBox(0, 50))
	b.box(ModuleMedia).Store(packBox(700, 1000))
	b.moduleBox.Store(packBox(1400, 1920))
	b.box(ModuleBattery).Store(packBox(1814, 1869))

	tests := []struct {
		name string
		x, y int32
		want bool
	}{
		{"workspace cell", 10, 10, false},
		{"workspace right edge", 49, 10, false},
		{"empty centre", 600, 10, true},
		{"media text", 800, 10, false},
		{"media right edge", 999, 10, false},
		{"empty after the media text", 1000, 10, true},
		{"empty just before the right chain", 1399, 10, true},
		{"right chain starts", 1400, 10, false},
		{"module label", 1500, 10, false},
		{"battery hit box", 1840, 10, false},
		{"clock and right margin", 1900, 10, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := b.DragAllowed(test.x, test.y); got != test.want {
				t.Fatalf("DragAllowed(%d, %d) = %v, want %v", test.x, test.y, got, test.want)
			}
		})
	}
}
