package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/network"
)

func wifiCardSnapshot() network.WiFiSnapshot {
	return network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Device:  true,
		Current: "Home",
		Networks: []network.WiFiNetwork{
			{SSID: "Home", Active: true, Security: "wpa2", IP: "192.168.1.8", Frequency: 5180, Strength: 75, SavedPath: "/profile/home", APPath: "/ap/home"},
			{SSID: "Saved", Known: true, Security: "wpa2", SavedPath: "/profile/saved", Frequency: 2412, Strength: 60, APPath: "/ap/saved"},
			{SSID: "Open", Security: "open", Frequency: 2412, Strength: 50, APPath: "/ap/open"},
			{SSID: "Locked", Security: "wpa2", Frequency: 2412, Strength: 40, APPath: "/ap/locked"},
		},
	}
}

func TestWiFiCardHeaderRunsTheScan(t *testing.T) {
	header, _ := wifiMenuItems(network.WiFiSnapshot{Ready: true, Enabled: true, Device: true})
	if header.Title != "wifi" || header.Icon != '\uf1eb' || !header.Switch || !header.SwitchOn {
		t.Fatalf("header = %+v", header)
	}
	if header.ActionID != network.WiFiToggleID {
		t.Fatalf("header switch id = %q", header.ActionID)
	}
	// The radio switch reports its progress in the card, so it keeps it open.
	if !header.SwitchKeepOpen {
		t.Fatalf("the wifi switch must keep the card open: %+v", header)
	}
	if header.ExtraActionID != wifiRefreshID || header.ExtraActionIcon != wifiRefreshIcon {
		t.Fatalf("header refresh button = %+v", header)
	}
	if header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("idle refresh spins or disables: %+v", header)
	}

	// A real scan spins and cannot be restarted while it runs.
	scanning := network.WiFiSnapshot{Ready: true, Enabled: true, Device: true, Scanning: true}
	if header, _ := wifiMenuItems(scanning); !header.ExtraActionSpin || !header.ExtraActionDisabled {
		t.Fatalf("scanning refresh = %+v", header)
	}

	// Refresh is dead without a radio, without the device and before the first
	// snapshot lands.
	for name, snapshot := range map[string]network.WiFiSnapshot{
		"off":       {Ready: true, Device: true},
		"no device": {Ready: true, Enabled: true},
		"initial":   {},
	} {
		if header, _ := wifiMenuItems(snapshot); !header.ExtraActionDisabled || header.ExtraActionSpin {
			t.Fatalf("%s refresh = %+v", name, header)
		}
	}
}

func TestWiFiCardIsOneFlatList(t *testing.T) {
	_, items := wifiMenuItems(wifiCardSnapshot())
	if len(items) != 4 {
		t.Fatalf("rows = %d: %+v", len(items), items)
	}

	current := items[0]
	if current.ID != "/ap/home" || current.Label != "Home" {
		t.Fatalf("the current network is not first: %+v", current)
	}
	if current.Height != 42 || current.Detail != "" {
		t.Fatalf("the current row is not one 42 px line: %+v", current)
	}
	if current.Suffix != "\uf00c" || current.Trailing != "75%" || !current.TrailingLock {
		t.Fatalf("the current row lost its tick, signal or lock: %+v", current)
	}
	if current.ActionID != network.WiFiDisconnectID || current.ActionIcon != '\uf011' {
		t.Fatalf("the current row's disconnect action = %+v", current)
	}
	if current.ActionID2 != network.WiFiForgetID || current.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("the current row's forget action = %+v", current)
	}

	want := []struct {
		id       string
		trailing string
		lock     bool
		keepOpen bool
	}{
		{"/ap/saved", "60%", true, false},
		{"/ap/open", "50%", false, false},
		{"/ap/locked", "40%", true, true},
	}
	for i, expect := range want {
		row := items[i+1]
		if row.ID != expect.id || row.Height != 42 || row.Detail != "" {
			t.Fatalf("row %d is not a flat 42 px line: %+v", i+1, row)
		}
		if row.Trailing != expect.trailing || row.TrailingLock != expect.lock {
			t.Fatalf("row %d signal/lock = %+v", i+1, row)
		}
		if row.KeepOpen != expect.keepOpen {
			t.Fatalf("row %d KeepOpen = %v, want %v (only a password row keeps the card up)", i+1, row.KeepOpen, expect.keepOpen)
		}
		if row.Suffix != "" || row.ActionID != "" || row.ActionIcon != 0 {
			t.Fatalf("a listed row invented a marker or action: %+v", row)
		}
	}

	for _, item := range items {
		if item.Inset || item.Current || item.Pinned || item.Section || item.Spacer || item.Panel != "" || item.StartsPanel {
			t.Fatalf("block layout survived: %+v", item)
		}
		if item.Detail != "" {
			t.Fatalf("second line survived: %+v", item)
		}
	}
	// The connected network is never repeated in the list.
	for i, item := range items {
		if i > 0 && item.ID == "/ap/home" {
			t.Fatalf("the current network was repeated at row %d: %+v", i, item)
		}
	}
}

func TestWiFiForgetOnlyForSavedProfile(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Device:  true,
		Networks: []network.WiFiNetwork{
			{SSID: "Open", Active: true, Security: "open", Strength: 62, APPath: "/ap/open"},
		},
	}
	_, items := wifiMenuItems(snapshot)
	if len(items) != 2 {
		t.Fatalf("rows = %+v", items)
	}
	if items[0].ID != "/ap/open" {
		t.Fatalf("the current network is not first: %+v", items[0])
	}
	if items[0].ActionID2 != "" || items[0].ActionIcon2 != 0 {
		t.Fatal("an unsaved current network must not offer forget")
	}
	if items[0].ActionID != network.WiFiDisconnectID || items[0].Suffix != "\uf00c" {
		t.Fatalf("the unsaved current row lost its actions: %+v", items[0])
	}
	if items[1].Label != "no other networks" || !items[1].Disabled {
		t.Fatalf("the only network left an empty marker: %+v", items[1])
	}
}

func TestWiFiCardStateRows(t *testing.T) {
	problem := network.WiFiSnapshot{Ready: true, Device: true, Enabled: true, Problem: network.WiFiProblemScan}
	_, items := wifiMenuItems(problem)
	if len(items) != 1 || items[0].Label != network.WiFiProblemScan || !items[0].Disabled || items[0].Detail != "" {
		t.Fatalf("problem rows = %+v", items)
	}

	_, items = wifiMenuItems(network.WiFiSnapshot{})
	if len(items) != 1 || items[0].Label != "scanning…" || !items[0].Disabled {
		t.Fatalf("initial rows = %+v", items)
	}

	empty := network.WiFiSnapshot{Ready: true, Enabled: true, Device: true}
	_, items = wifiMenuItems(empty)
	if len(items) != 1 || items[0].Label != "no other networks" || !items[0].Disabled || items[0].Height != 42 {
		t.Fatalf("empty rows = %+v", items)
	}

	off := network.WiFiSnapshot{Ready: true, Device: true, Problem: network.WiFiProblemOff}
	header, items := wifiMenuItems(off)
	// A radio that is off must still be switchable back on.
	if header.ActionDisabled || header.SwitchOn {
		t.Fatalf("powered-off header = %+v", header)
	}
	if len(items) != 1 || items[0].Label != network.WiFiProblemOff || !items[0].Disabled {
		t.Fatalf("powered-off rows = %+v", items)
	}

	noDevice := network.WiFiSnapshot{Ready: true, Enabled: true, Problem: network.WiFiProblemNoDevice}
	_, items = wifiMenuItems(noDevice)
	if len(items) != 1 || items[0].Label != network.WiFiProblemNoDevice || !items[0].Disabled {
		t.Fatalf("no-device rows = %+v", items)
	}

	// Every state row is a plain disabled line, not a section or a panel.
	for _, item := range items {
		if item.Section || item.Inset || item.Pinned || item.Detail != "" {
			t.Fatalf("state row uses block layout: %+v", item)
		}
	}
}

// The refresh action itself is handled inline in handleWiFiSelect, which owns
// the live session. Its scan behaviour (one real scan per request, spinning
// until LastScan advances, a request during a scan dropped) is covered by
// TestWiFiRefreshOnPrivateBus in internal/network/wifi_test.go.
