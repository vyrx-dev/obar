package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/theme"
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

func TestWiFiCardConnectedRowAndAvailable(t *testing.T) {
	_, items := wifiMenuItems(wifiCardSnapshot())
	if len(items) != 7 {
		t.Fatalf("rows = %d: %+v", len(items), items)
	}

	if !items[0].Spacer || items[0].Height != 4 || !items[0].Pinned {
		t.Fatalf("connected list does not open with a 4 px pinned spacer: %+v", items[0])
	}

	active := items[1]
	if active.ID != "" || active.Label != "Home" || active.Icon != '\U000F0928' || !active.LargeIcon {
		t.Fatalf("connected row = %+v", active)
	}
	if active.Height != 46 || !active.Pinned || !active.KeepOpen || !active.NoHover {
		t.Fatalf("connected row shape = %+v", active)
	}
	if active.LabelDot != theme.ActiveGreen {
		t.Fatalf("connected row status dot = %+v, want theme.ActiveGreen", active.LabelDot)
	}
	if active.Detail != "5 GHz · 192.168.1.8 · 75%" || !active.DetailQuiet {
		t.Fatalf("connected row detail = %+v", active)
	}
	if active.Box || active.BoxStart || active.BoxEnd || active.BoxAccent || active.TitleFace || active.QuietLabel {
		t.Fatalf("connected row is still boxed or split: %+v", active)
	}
	if active.ActionID != network.WiFiDisconnectID || active.ActionIcon != '\uf011' {
		t.Fatalf("connected disconnect action = %+v", active)
	}
	if active.ActionID2 != network.WiFiForgetID || active.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("connected forget action = %+v", active)
	}

	if !items[2].Spacer || items[2].Height != 6 || items[2].Pinned {
		t.Fatalf("connected row is not followed by a 6 px gap: %+v", items[2])
	}
	if !items[3].Heading || items[3].Label != "available" || items[3].Height != 22 || !items[3].Static {
		t.Fatalf("available heading = %+v", items[3])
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
		row := items[i+4]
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
		if i > 1 && item.ID == "/ap/home" {
			t.Fatalf("the current network was repeated at row %d: %+v", i, item)
		}
	}
}

// TestWiFiMultipleActiveRows pins the 2 px rhythm between active networks and
// that each one stays an unboxed informational row with its own actions.
func TestWiFiMultipleActiveRows(t *testing.T) {
	snapshot := wifiCardSnapshot()
	snapshot.Networks[1].Active = true
	_, items := wifiMenuItems(snapshot)

	if !items[0].Spacer || items[0].Height != 4 || !items[0].Pinned {
		t.Fatalf("leading spacer = %+v", items[0])
	}
	if items[1].Height != 46 || !items[1].Pinned || items[1].ID != "" {
		t.Fatalf("first active row = %+v", items[1])
	}
	if !items[2].Spacer || items[2].Height != 2 || !items[2].Pinned {
		t.Fatalf("active rows are not 2 px apart: %+v", items[2])
	}
	if items[3].Label != "Saved" || items[3].Height != 46 || !items[3].Pinned {
		t.Fatalf("second active row = %+v", items[3])
	}
	if items[3].ActionID != network.WiFiDisconnectID || items[3].ActionID2 != network.WiFiForgetID {
		t.Fatalf("second active row actions = %+v", items[3])
	}
	if !items[4].Spacer || items[4].Height != 6 {
		t.Fatalf("active rows are not followed by a 6 px gap: %+v", items[4])
	}
	if !items[5].Heading || items[5].Label != "available" {
		t.Fatalf("available heading = %+v", items[5])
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
	if len(items) != 3 {
		t.Fatalf("rows = %+v", items)
	}
	active := items[1]
	if active.ID != "" || active.Label != "Open" || active.Icon != '\U000F0925' {
		t.Fatalf("the current network is not the connected row: %+v", active)
	}
	if active.Detail != "62%" || !active.DetailQuiet {
		t.Fatalf("detail without band or IP = %q", active.Detail)
	}
	if active.ActionID2 != "" || active.ActionIcon2 != 0 {
		t.Fatal("an unsaved current network must not offer forget")
	}
	if active.ActionID != network.WiFiDisconnectID {
		t.Fatalf("the unsaved current row lost its disconnect: %+v", active)
	}
	if heading := items[2]; heading.Label != "no other networks" || !heading.Disabled || heading.Height != 42 {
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
