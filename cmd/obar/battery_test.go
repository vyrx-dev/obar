package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
)

func batteryMeter(t *testing.T, items []menu.Item) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Meter {
			return item
		}
	}
	t.Fatalf("no meter row in %+v", items)
	return menu.Item{}
}

func batteryProfileRow(t *testing.T, items []menu.Item, name string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == name {
			return item
		}
	}
	t.Fatalf("no profile row %q in %+v", name, items)
	return menu.Item{}
}

func TestBatteryStateLabel(t *testing.T) {
	tests := map[uint32]string{
		0: "battery",
		1: "charging",
		2: "discharging",
		3: "empty",
		4: "full",
		5: "pending charge",
		6: "pending discharge",
		7: "battery",
	}
	for state, want := range tests {
		if got := batteryStateLabel(state); got != want {
			t.Errorf("batteryStateLabel(%d) = %q, want %q", state, got, want)
		}
	}
}

func TestBatteryStatusIcon(t *testing.T) {
	tests := []struct {
		percent int
		state   uint32
		want    rune
	}{
		{100, 2, '\uf240'},
		{88, 2, '\uf240'},
		{87, 2, '\uf241'},
		{63, 2, '\uf241'},
		{62, 2, '\uf242'},
		{38, 2, '\uf242'},
		{37, 2, '\uf243'},
		{13, 2, '\uf243'},
		{12, 2, '\uf244'},
		{0, 2, '\uf244'},
		{100, 1, '\uf0e7'},
		{5, 1, '\uf0e7'},
		{5, 5, '\uf0e7'},
	}
	for _, test := range tests {
		if got := batteryStatusIcon(test.percent, test.state); got != test.want {
			t.Errorf("batteryStatusIcon(%d, %d) = %U, want %U", test.percent, test.state, got, test.want)
		}
	}
}

func TestBatteryMenuCharging(t *testing.T) {
	items := batteryMenuItems([]string{"performance", "balanced", "power-saver"}, "balanced", 80, 1, true)
	if len(items) != 9 {
		t.Fatalf("items = %d, want 5 hero rows, a heading and 3 profiles: %+v", len(items), items)
	}
	if !items[0].Spacer || items[0].Height != 8 {
		t.Fatalf("top spacer = %+v", items[0])
	}
	if !items[1].Spacer || !items[1].BoxStart {
		t.Fatalf("meter box start = %+v", items[1])
	}
	meter := items[2]
	if !meter.Meter || !meter.Box || meter.Height != 36 {
		t.Fatalf("meter shape = %+v", meter)
	}
	if meter.Label != string('\uf0e7')+"  charging" {
		t.Fatalf("meter label = %q", meter.Label)
	}
	if meter.Level != 80 || meter.Trailing != "80%" {
		t.Fatalf("meter value = %+v", meter)
	}
	if meter.DetailCritical || meter.DetailWarning {
		t.Fatalf("a healthy charge carries a warning tone: %+v", meter)
	}
	if !items[3].Spacer || !items[3].BoxEnd || !items[4].Spacer || items[4].Height != 6 {
		t.Fatalf("meter box end = %+v / %+v", items[3], items[4])
	}
	if !items[5].Heading || items[5].Label != "power profile" || items[5].Height != 22 || !items[5].Static {
		t.Fatalf("power profile heading = %+v", items[5])
	}

	for _, name := range []string{"performance", "balanced", "power-saver"} {
		row := batteryProfileRow(t, items, name)
		if row.Label != name || row.Icon != powerProfileIcon(name) || !row.TightIcon || row.Height != 34 {
			t.Fatalf("profile row %q = %+v", name, row)
		}
		if row.Current {
			t.Fatalf("profile row %q still uses the old Current flag: %+v", name, row)
		}
	}
	active := batteryProfileRow(t, items, "balanced")
	if !active.TitleFace || !active.EndDot {
		t.Fatalf("active profile = %+v", active)
	}
	for _, name := range []string{"performance", "power-saver"} {
		row := batteryProfileRow(t, items, name)
		if row.TitleFace || row.EndDot {
			t.Fatalf("inactive profile %q is marked: %+v", name, row)
		}
	}
}

func TestBatteryMenuWarningAndCritical(t *testing.T) {
	warning := batteryMeter(t, batteryMenuItems(nil, "", 20, 2, true))
	if !warning.DetailWarning || warning.DetailCritical {
		t.Fatalf("warning meter = %+v", warning)
	}
	edge := batteryMeter(t, batteryMenuItems(nil, "", 25, 2, true))
	if !edge.DetailWarning || edge.DetailCritical {
		t.Fatalf("warning edge meter = %+v", edge)
	}
	healthy := batteryMeter(t, batteryMenuItems(nil, "", 26, 2, true))
	if healthy.DetailWarning || healthy.DetailCritical {
		t.Fatalf("healthy meter = %+v", healthy)
	}
	critical := batteryMeter(t, batteryMenuItems(nil, "", 10, 2, true))
	if !critical.DetailCritical || critical.DetailWarning {
		t.Fatalf("critical meter = %+v", critical)
	}
	// Charging never draws the low-battery warning.
	charging := batteryMeter(t, batteryMenuItems(nil, "", 20, 1, true))
	if charging.DetailWarning || charging.DetailCritical {
		t.Fatalf("charging meter = %+v", charging)
	}
}

func TestBatteryMenuClampsPercent(t *testing.T) {
	low := batteryMeter(t, batteryMenuItems(nil, "", -5, 2, true))
	if low.Level != 0 || low.Trailing != "0%" || !low.DetailCritical {
		t.Fatalf("low clamp meter = %+v", low)
	}
	high := batteryMeter(t, batteryMenuItems(nil, "", 150, 2, true))
	if high.Level != 100 || high.Trailing != "100%" || high.DetailCritical || high.DetailWarning {
		t.Fatalf("high clamp meter = %+v", high)
	}
}

func TestBatteryMenuWithoutBattery(t *testing.T) {
	items := batteryMenuItems([]string{"balanced"}, "balanced", 0, 0, false)
	if len(items) != 3 {
		t.Fatalf("items = %+v, want a spacer, a heading and one profile", items)
	}
	if !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("missing-battery spacer = %+v", items[0])
	}
	for _, item := range items {
		if item.Meter {
			t.Fatalf("a machine without a battery drew a meter: %+v", item)
		}
	}
	if !items[1].Heading || items[1].Label != "power profile" {
		t.Fatalf("missing-battery heading = %+v", items[1])
	}
	profile := items[2]
	if profile.ID != "balanced" || !profile.TitleFace || !profile.EndDot {
		t.Fatalf("missing-battery profile = %+v", profile)
	}

	if items := batteryMenuItems(nil, "", 0, 0, false); len(items) != 0 {
		t.Fatalf("empty desktop items = %+v", items)
	}
}
