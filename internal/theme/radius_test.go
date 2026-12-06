package theme

import "testing"

func resetRadius(t *testing.T) {
	t.Helper()
	SetBorderRadius(-1)
	t.Cleanup(func() { SetBorderRadius(-1) })
}

func TestBorderRadiusDefaults(t *testing.T) {
	resetRadius(t)

	if value, ok := BorderRadiusOverride(); ok || value != 0 {
		t.Fatalf("BorderRadiusOverride() = %d/%v, want 0/false", value, ok)
	}
	if got := MenuCardRadiusValue(); got != 0 {
		t.Fatalf("MenuCardRadiusValue() = %d, want 0", got)
	}
	if got := MenuPanelRadiusValue(); got != 0 {
		t.Fatalf("MenuPanelRadiusValue() = %d, want 0", got)
	}
	if got := NotifyHistoryCardRadiusValue(); got != 0 {
		t.Fatalf("NotifyHistoryCardRadiusValue() = %d, want 0", got)
	}
	if got := NotifyCornerRadiusValue(); got != 0 {
		t.Fatalf("NotifyCornerRadiusValue() = %d, want 0", got)
	}
	if got := OSDCapsuleRadiusValue(); got != 0 {
		t.Fatalf("OSDCapsuleRadiusValue() = %d, want 0", got)
	}
	if got := MenuButtonRadiusValue(); got != 0 {
		t.Fatalf("MenuButtonRadiusValue() = %d, want 0", got)
	}
}

func TestBorderRadiusZeroStaysSharp(t *testing.T) {
	resetRadius(t)
	SetBorderRadius(0)

	if value, ok := BorderRadiusOverride(); !ok || value != 0 {
		t.Fatalf("BorderRadiusOverride() = %d/%v, want 0/true", value, ok)
	}
	for name, got := range map[string]int32{
		"card":    MenuCardRadiusValue(),
		"panel":   MenuPanelRadiusValue(),
		"history": NotifyHistoryCardRadiusValue(),
		"notify":  NotifyCornerRadiusValue(),
		"osd":     OSDCapsuleRadiusValue(),
		"button":  MenuButtonRadiusValue(),
	} {
		if got != 0 {
			t.Fatalf("%s radius = %d, want 0", name, got)
		}
	}
}

func TestBorderRadiusStaircase(t *testing.T) {
	resetRadius(t)

	tests := []struct {
		set     int32
		card    int32
		panel   int32
		history int32
		notify  int32
		osd     int32
		button  int32
	}{
		{set: 2, card: 2, panel: 2, history: 2, notify: 2, osd: 2, button: 2},
		{set: 4, card: 4, panel: 2, history: 2, notify: 4, osd: 4, button: 2},
		{set: 8, card: 8, panel: 6, history: 6, notify: 8, osd: 8, button: 4},
	}
	for _, test := range tests {
		SetBorderRadius(test.set)
		if value, ok := BorderRadiusOverride(); !ok || value != test.set {
			t.Fatalf("SetBorderRadius(%d): override = %d/%v", test.set, value, ok)
		}
		if got := MenuCardRadiusValue(); got != test.card {
			t.Fatalf("SetBorderRadius(%d): card = %d, want %d", test.set, got, test.card)
		}
		if got := MenuPanelRadiusValue(); got != test.panel {
			t.Fatalf("SetBorderRadius(%d): panel = %d, want %d", test.set, got, test.panel)
		}
		if got := NotifyHistoryCardRadiusValue(); got != test.history {
			t.Fatalf("SetBorderRadius(%d): history = %d, want %d", test.set, got, test.history)
		}
		if got := NotifyCornerRadiusValue(); got != test.notify {
			t.Fatalf("SetBorderRadius(%d): notify = %d, want %d", test.set, got, test.notify)
		}
		if got := OSDCapsuleRadiusValue(); got != test.osd {
			t.Fatalf("SetBorderRadius(%d): osd = %d, want %d", test.set, got, test.osd)
		}
		if got := MenuButtonRadiusValue(); got != test.button {
			t.Fatalf("SetBorderRadius(%d): button = %d, want %d", test.set, got, test.button)
		}
	}
}

func TestBorderRadiusClampsAndResets(t *testing.T) {
	resetRadius(t)

	SetBorderRadius(99)
	if value, ok := BorderRadiusOverride(); !ok || value != BorderRadiusMax {
		t.Fatalf("clamped override = %d/%v, want %d/true", value, ok, BorderRadiusMax)
	}
	if got := MenuCardRadiusValue(); got != BorderRadiusMax {
		t.Fatalf("clamped card = %d, want %d", got, BorderRadiusMax)
	}
	if got := MenuPanelRadiusValue(); got != BorderRadiusMax-2 {
		t.Fatalf("clamped panel = %d, want %d", got, BorderRadiusMax-2)
	}

	SetBorderRadius(-1)
	if value, ok := BorderRadiusOverride(); ok || value != 0 {
		t.Fatalf("reset override = %d/%v, want 0/false", value, ok)
	}
	if got := MenuCardRadiusValue(); got != 0 {
		t.Fatalf("reset card = %d, want the sharp default", got)
	}
	if got := NotifyCornerRadiusValue(); got != 0 {
		t.Fatalf("reset notify = %d, want the sharp 0 px default", got)
	}
	if got := OSDCapsuleRadiusValue(); got != 0 {
		t.Fatalf("reset osd = %d, want the sharp 0 px default", got)
	}
}
