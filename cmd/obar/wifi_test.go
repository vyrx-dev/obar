package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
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

func wifiMetaRow(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id && item.QuietLabel {
			return item
		}
	}
	t.Fatalf("no hero metadata row with ID %q in %+v", id, items)
	return menu.Item{}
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

func TestWiFiCardHeroAndAvailable(t *testing.T) {
	_, items := wifiMenuItems(wifiCardSnapshot())
	if len(items) != 10 {
		t.Fatalf("rows = %d: %+v", len(items), items)
	}

	if !items[0].Spacer || items[0].Height != 8 || !items[0].Pinned {
		t.Fatalf("connected list does not open with an 8 px pinned spacer: %+v", items[0])
	}
	if !items[1].Spacer || !items[1].BoxStart || !items[1].BoxAccent || !items[1].Pinned {
		t.Fatalf("hero box does not start with an accented pinned spacer: %+v", items[1])
	}

	title := items[2]
	if title.ID != "/ap/home" || title.Label != "Home" || title.Icon != '\U000F0928' || !title.TightIcon {
		t.Fatalf("hero title = %+v", title)
	}
	if !title.TitleFace || title.EndDot || !title.Box || !title.Pinned || !title.KeepOpen || !title.NoHover {
		t.Fatalf("hero title shape = %+v", title)
	}
	if title.Height != 28 {
		t.Fatalf("hero title height = %d", title.Height)
	}

	meta := items[3]
	if meta.ID != "/ap/home" || meta.Label != "5 GHz · 192.168.1.8 · 75%" || !meta.QuietLabel {
		t.Fatalf("hero metadata = %+v", meta)
	}
	if !meta.Box || !meta.Pinned || !meta.KeepOpen || !meta.NoHover || meta.Height != 30 {
		t.Fatalf("hero metadata shape = %+v", meta)
	}
	if meta.ActionID != network.WiFiDisconnectID || meta.ActionIcon != '\uf011' {
		t.Fatalf("hero disconnect action = %+v", meta)
	}
	if meta.ActionID2 != network.WiFiForgetID || meta.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("hero forget action = %+v", meta)
	}

	if !items[4].Spacer || !items[4].BoxEnd || !items[4].Pinned {
		t.Fatalf("hero box does not end with a pinned spacer: %+v", items[4])
	}
	if !items[5].Spacer || items[5].Height != 6 || items[5].Box {
		t.Fatalf("hero card is not followed by a 6 px gap: %+v", items[5])
	}
	if !items[6].Heading || items[6].Label != "available" || items[6].Height != 22 || !items[6].Static {
		t.Fatalf("available heading = %+v", items[6])
	}

	want := []struct {
		id       string
		label    string
		icon     rune
		saved    string
		trailing string
		lock     bool
		keepOpen bool
	}{
		{"/ap/saved", "Saved", '\U000F0925', "saved", "60%", true, false},
		{"/ap/open", "Open", '\U000F0925', "", "50%", false, false},
		{"/ap/locked", "Locked", '\U000F0922', "", "40%", true, true},
	}
	for i, expect := range want {
		row := items[i+7]
		if row.ID != expect.id || row.Label != expect.label || row.Icon != expect.icon {
			t.Fatalf("available row %d = %+v", i, row)
		}
		if !row.TightIcon || row.Height != 40 {
			t.Fatalf("available row %d is not a 40 px icon row: %+v", i, row)
		}
		if row.QuietSecondary != expect.saved || row.Trailing != expect.trailing || row.TrailingLock != expect.lock {
			t.Fatalf("available row %d metadata = %+v", i, row)
		}
		if row.KeepOpen != expect.keepOpen {
			t.Fatalf("available row %d KeepOpen = %v, want %v", i, row.KeepOpen, expect.keepOpen)
		}
	}

	// The connected network is never repeated in the list.
	for i, item := range items {
		if i > 2 && item.ID == "/ap/home" && !item.QuietLabel {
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
	if len(items) != 7 {
		t.Fatalf("rows = %+v", items)
	}
	title := items[2]
	if title.ID != "/ap/open" || title.Icon != '\U000F0925' {
		t.Fatalf("the current network is not the hero title: %+v", title)
	}
	meta := wifiMetaRow(t, items, "/ap/open")
	if meta.Label != "62%" {
		t.Fatalf("metadata without band or IP = %q", meta.Label)
	}
	if meta.ActionID2 != "" || meta.ActionIcon2 != 0 {
		t.Fatal("an unsaved current network must not offer forget")
	}
	if meta.ActionID != network.WiFiDisconnectID {
		t.Fatalf("the unsaved current row lost its disconnect: %+v", meta)
	}
	if heading := items[6]; heading.Label != "no other networks" || !heading.Disabled || heading.Height != 42 {
		t.Fatalf("the only network left an empty marker: %+v", heading)
	}
	for _, item := range items {
		if item.Heading && item.Label == "available" {
			t.Fatalf("an available heading appeared with no other networks: %+v", item)
		}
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

func TestWiFiSignalIcon(t *testing.T) {
	tests := []struct {
		strength uint8
		want     rune
	}{
		{100, '\U000F0928'},
		{75, '\U000F0928'},
		{74, '\U000F0925'},
		{50, '\U000F0925'},
		{49, '\U000F0922'},
		{25, '\U000F0922'},
		{24, '\U000F091F'},
		{0, '\U000F091F'},
	}
	for _, test := range tests {
		if got := wifiSignalIcon(test.strength); got != test.want {
			t.Errorf("wifiSignalIcon(%d) = %U, want %U", test.strength, got, test.want)
		}
	}
}

func TestWiFiBandLabelAndConnectionMeta(t *testing.T) {
	bands := map[uint32]string{
		0:    "",
		2400: "2.4 GHz",
		2412: "2.4 GHz",
		4899: "2.4 GHz",
		4900: "5 GHz",
		5180: "5 GHz",
		5924: "5 GHz",
		5925: "6 GHz",
		6115: "6 GHz",
	}
	for freq, want := range bands {
		if got := wifiBandLabel(freq); got != want {
			t.Errorf("wifiBandLabel(%d) = %q, want %q", freq, got, want)
		}
	}

	full := wifiConnectionMeta(network.WiFiNetwork{
		Frequency: 5180, IP: "192.168.1.8", Strength: 75,
	})
	if full != "5 GHz · 192.168.1.8 · 75%" {
		t.Fatalf("full metadata = %q", full)
	}
	noBand := wifiConnectionMeta(network.WiFiNetwork{IP: "10.0.0.2", Strength: 62})
	if noBand != "10.0.0.2 · 62%" {
		t.Fatalf("metadata without band = %q", noBand)
	}
	noIP := wifiConnectionMeta(network.WiFiNetwork{Frequency: 2412, Strength: 40})
	if noIP != "2.4 GHz · 40%" {
		t.Fatalf("metadata without IP = %q", noIP)
	}
}

// The refresh action itself is handled inline in handleWiFiSelect, which owns
// the live session. Its scan behaviour (one real scan per request, spinning
// until LastScan advances, a request during a scan dropped) is covered by
// TestWiFiRefreshOnPrivateBus in internal/network/wifi_test.go.
