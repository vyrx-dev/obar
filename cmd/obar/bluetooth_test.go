package main

import (
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/menu"
)

const (
	testBudsPath     = dbus.ObjectPath("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_FF")
	testSpeakerPath  = dbus.ObjectPath("/org/bluez/hci0/dev_11_22_33_44_55_66")
	testKeyboardPath = dbus.ObjectPath("/org/bluez/hci0/dev_22_33_44_55_66_77")
	testGamepadPath  = dbus.ObjectPath("/org/bluez/hci0/dev_33_44_55_66_77_88")
)

func bluetoothCardSnapshot(discovering bool) bluetooth.Snapshot {
	return bluetooth.Snapshot{
		Present:     true,
		Powered:     true,
		Discovering: discovering,
		ScanOwned:   discovering,
		Name:        "hci0",
		AdapterPath: "/org/bluez/hci0",
		Devices: []bluetooth.Device{
			{
				Path: testBudsPath, Name: "OnePlus Buds 4", Named: true, Icon: "audio-headphones",
				Paired: true, Bonded: true, Connected: true,
				Battery: 90, HasBattery: true,
			},
			{
				Path: testSpeakerPath, Name: "Anker Speaker", Named: true, Icon: "audio-card",
				Paired: true, Bonded: true, Connected: true,
			},
			{
				Path: testKeyboardPath, Name: "Keyboard K380", Named: true, Icon: "input-keyboard",
				Paired: true, Bonded: true,
			},
			{
				Path: testGamepadPath, Name: "Xbox Wireless Controller", Named: true, Icon: "input-gaming",
				RSSI: -70, HasRSSI: true,
			},
		},
	}
}

func rowByID(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("no row with ID %q in %+v", id, items)
	return menu.Item{}
}

func heroMetaByID(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id && item.QuietLabel {
			return item
		}
	}
	t.Fatalf("no hero metadata row with ID %q in %+v", id, items)
	return menu.Item{}
}

func rowIndexByID(items []menu.Item, id string) int {
	for i, item := range items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

func rowIndexByLabel(items []menu.Item, label string) int {
	for i, item := range items {
		if item.Label == label {
			return i
		}
	}
	return -1
}

func TestBluetoothCardHeaderAndPoweredOff(t *testing.T) {
	header, items := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: false}, nil, "", false)
	if header.Title != "bluetooth" || header.Icon != bluetoothIconDevice {
		t.Fatalf("header = %+v", header)
	}
	if header.ActionID != bluetoothToggleID || !header.Switch || header.SwitchOn || header.ActionDisabled {
		t.Fatalf("header switch = %+v", header)
	}
	if header.ExtraActionID != bluetoothRefreshID || header.ExtraActionIcon != bluetoothIconRefresh {
		t.Fatalf("header refresh button = %+v", header)
	}
	if header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("an idle adapter spins or disables the refresh button: %+v", header)
	}
	// The radio switch reports its progress in the card, so it keeps it open.
	if !header.SwitchKeepOpen {
		t.Fatalf("the bluetooth switch must keep the card open: %+v", header)
	}
	if len(items) != 1 || items[0].Label != "bluetooth is off" || !items[0].Static {
		t.Fatalf("powered-off rows = %+v", items)
	}

	// No adapter is its own static state, with the switch disabled.
	header, items = bluetoothMenuItems(bluetooth.Snapshot{}, nil, "", false)
	if !header.ActionDisabled || header.SwitchOn {
		t.Fatalf("no-adapter header = %+v", header)
	}
	if len(items) != 1 || items[0].Label != "no adapter" || !items[0].Static {
		t.Fatalf("no-adapter rows = %+v", items)
	}
}

func TestBluetoothCardHeroAndSections(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false)
	if len(items) == 0 || !items[0].Spacer || items[0].Height != 8 || !items[0].Pinned {
		t.Fatalf("connected list does not open with an 8 px pinned spacer: %+v", items)
	}

	// Connected devices are sorted by name: Anker Speaker, then OnePlus Buds.
	speakerIndex := rowIndexByID(items, string(testSpeakerPath))
	budsIndex := rowIndexByID(items, string(testBudsPath))
	if speakerIndex < 0 || budsIndex < 0 || speakerIndex > budsIndex {
		t.Fatalf("connected order = speaker %d, buds %d", speakerIndex, budsIndex)
	}
	if !items[speakerIndex-1].Spacer || !items[speakerIndex-1].BoxStart || !items[speakerIndex-1].BoxAccent || !items[speakerIndex-1].Pinned {
		t.Fatalf("hero box does not start with an accented pinned spacer: %+v", items[speakerIndex-1])
	}
	title := items[speakerIndex]
	if !title.Box || !title.Pinned || title.Height != 28 || !title.TitleFace || !title.TightIcon {
		t.Fatalf("hero title = %+v", title)
	}
	meta := items[speakerIndex+1]
	if !meta.Box || !meta.Pinned || !meta.QuietLabel || meta.Height != 30 {
		t.Fatalf("hero metadata = %+v", meta)
	}
	if !items[speakerIndex+2].Spacer || !items[speakerIndex+2].BoxEnd || !items[speakerIndex+2].Pinned {
		t.Fatalf("hero box does not end with a pinned spacer: %+v", items[speakerIndex+2])
	}
	if !items[speakerIndex+3].Spacer || items[speakerIndex+3].Height != 6 || items[speakerIndex+3].Box {
		t.Fatalf("hero card is not followed by a 6 px gap: %+v", items[speakerIndex+3])
	}

	pairedIndex := rowIndexByLabel(items, "paired")
	availableIndex := rowIndexByLabel(items, "available")
	if pairedIndex < 0 || availableIndex < 0 || pairedIndex > availableIndex {
		t.Fatalf("section headings = paired %d, available %d", pairedIndex, availableIndex)
	}
	for _, heading := range []menu.Item{items[pairedIndex], items[availableIndex]} {
		if !heading.Heading || !heading.Static || heading.Height != 22 {
			t.Fatalf("section heading = %+v", heading)
		}
	}

	keyboard := rowByID(t, items, string(testKeyboardPath))
	if !keyboard.TightIcon || keyboard.Height != 40 || keyboard.Trailing != "" {
		t.Fatalf("paired row = %+v", keyboard)
	}
	if keyboard.ActionID2 != bluetoothForgetPrefix+string(testKeyboardPath) {
		t.Fatalf("paired forget action = %+v", keyboard)
	}

	gamepad := rowByID(t, items, string(testGamepadPath))
	if !gamepad.TightIcon || gamepad.Height != 40 {
		t.Fatalf("available row = %+v", gamepad)
	}
	if gamepad.ActionID2 != "" || gamepad.ActionIcon2 != 0 {
		t.Fatalf("an unpaired available row must not offer forget: %+v", gamepad)
	}

	// Without a scan, a cached discovery entry is not offered at all and no
	// available section appears.
	_, idle := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "", false)
	if rowIndexByID(idle, string(testGamepadPath)) >= 0 {
		t.Fatal("the unpaired cached gamepad appeared without a scan")
	}
	if rowIndexByLabel(idle, "available") >= 0 {
		t.Fatalf("an available heading appeared with no nearby devices: %+v", idle)
	}

	// A powered adapter with nothing around still says so, as one static row.
	_, empty := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: true}, nil, "", false)
	if len(empty) != 1 || empty[0].Label != "no devices" || !empty[0].Static {
		t.Fatalf("empty rows = %+v", empty)
	}
	_, scanning := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: true, Discovering: true}, nil, "", false)
	if len(scanning) != 1 || scanning[0].Label != "no devices found" || !scanning[0].Static {
		t.Fatalf("scanning empty row = %+v", scanning)
	}
}

func TestBluetoothUnnamedDevicesSitBehindAToggle(t *testing.T) {
	unnamedPath := dbus.ObjectPath("/org/bluez/hci0/dev_42_F2_B4_39_72_5E")
	secondUnnamedPath := dbus.ObjectPath("/org/bluez/hci0/dev_55_66_77_88_99_AA")
	knownUnnamedPath := dbus.ObjectPath("/org/bluez/hci0/dev_44_55_66_77_88_99")
	snapshot := bluetooth.Snapshot{
		Present: true, Powered: true, Discovering: true,
		Devices: []bluetooth.Device{
			{
				Path: unnamedPath, Name: "42-F2-B4-39-72-5E", Icon: "audio-card",
				RSSI: -60, HasRSSI: true,
			},
			{
				Path: secondUnnamedPath, Name: "55:66:77:88:99:AA", Icon: "audio-card",
			},
			{
				Path: testGamepadPath, Name: "Xbox Wireless Controller", Named: true, Icon: "input-gaming",
			},
			{
				Path: testBudsPath, Name: "AA:BB:CC:DD:EE:FF", Icon: "audio-headphones",
				Paired: true, Bonded: true, Connected: true,
			},
			{
				Path: knownUnnamedPath, Name: "44:55:66:77:88:99", Icon: "input-keyboard",
				Paired: true,
			},
		},
	}

	// Collapsed: named available rows are listed, the unnamed ones wait behind
	// one row that reads as expandable.
	_, collapsed := bluetoothMenuItems(snapshot, nil, "", false)
	if rowIndexByID(collapsed, string(unnamedPath)) >= 0 || rowIndexByID(collapsed, string(secondUnnamedPath)) >= 0 {
		t.Fatalf("an address-only nearby device was listed before expanding: %+v", collapsed)
	}
	gamepadIndex := rowIndexByID(collapsed, string(testGamepadPath))
	toggleIndex := rowIndexByID(collapsed, bluetoothUnnamedID)
	if gamepadIndex < 0 {
		t.Fatal("a named nearby device was dropped")
	}
	if toggleIndex != len(collapsed)-1 || toggleIndex < gamepadIndex {
		t.Fatalf("the unnamed toggle sits at %d of %d rows, want last after the named rows", toggleIndex, len(collapsed))
	}
	toggle := rowByID(t, collapsed, bluetoothUnnamedID)
	if toggle.Label != "show 2 unnamed devices" {
		t.Fatalf("toggle label = %q", toggle.Label)
	}
	if !toggle.KeepOpen || !toggle.Submenu {
		t.Fatalf("toggle row must keep the card open and draw a chevron: %+v", toggle)
	}
	if toggle.Disabled || toggle.Static || toggle.Height != 36 || toggle.Detail != "" {
		t.Fatalf("toggle row is not a plain 36 px row: %+v", toggle)
	}
	if toggle.ActionID2 != "" || toggle.ActionIcon2 != 0 {
		t.Fatalf("the toggle row must not offer forget: %+v", toggle)
	}

	// The count is singular for one device.
	single := snapshot
	single.Devices = []bluetooth.Device{
		{Path: unnamedPath, Name: "42-F2-B4-39-72-5E", Icon: "audio-card"},
		{Path: testGamepadPath, Name: "Xbox Wireless Controller", Named: true, Icon: "input-gaming"},
	}
	_, singleCollapsed := bluetoothMenuItems(single, nil, "", false)
	if got := rowByID(t, singleCollapsed, bluetoothUnnamedID).Label; got != "show 1 unnamed device" {
		t.Fatalf("single toggle label = %q", got)
	}

	// Expanded: a hide row stands in the toggle's place and the unnamed rows
	// follow it with the address BlueZ reports, still without a forget icon.
	_, expanded := bluetoothMenuItems(snapshot, nil, "", true)
	hide := rowByID(t, expanded, bluetoothUnnamedID)
	if hide.Label != "hide unnamed devices" || !hide.KeepOpen || hide.Height != 36 {
		t.Fatalf("hide row = %+v", hide)
	}
	unnamedIndex := rowIndexByID(expanded, string(unnamedPath))
	if unnamedIndex < 0 || rowIndexByID(expanded, string(secondUnnamedPath)) < 0 {
		t.Fatalf("expanding did not list the unnamed devices: %+v", expanded)
	}
	unnamed := rowByID(t, expanded, string(unnamedPath))
	if unnamed.Label != "42-F2-B4-39-72-5E" || unnamed.Height != 40 || unnamed.Detail != "" {
		t.Fatalf("unnamed row = %+v", unnamed)
	}
	if unnamed.ActionID2 != "" || unnamed.ActionIcon2 != 0 || unnamed.Trailing != "" {
		t.Fatalf("an unpaired unnamed row invented an action or value: %+v", unnamed)
	}

	// A known device stays useful even when BlueZ can only report its address,
	// in both states and without the toggle.
	for _, items := range [][]menu.Item{collapsed, expanded} {
		if rowIndexByID(items, string(testBudsPath)) < 0 || rowIndexByID(items, string(knownUnnamedPath)) < 0 {
			t.Fatalf("an address-only known device disappeared: %+v", items)
		}
	}

	// No unnamed devices means no toggle at all, expanded or not.
	_, namedOnly := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false)
	if rowIndexByID(namedOnly, bluetoothUnnamedID) >= 0 {
		t.Fatalf("a toggle appeared with no unnamed devices: %+v", namedOnly)
	}
	_, namedOnlyExpanded := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", true)
	if rowIndexByID(namedOnlyExpanded, bluetoothUnnamedID) >= 0 {
		t.Fatalf("a hide row appeared with no unnamed devices: %+v", namedOnlyExpanded)
	}
	if len(namedOnlyExpanded) != len(namedOnly) {
		t.Fatalf("collapsed and expanded rows differ with no unnamed devices: %+v / %+v", namedOnly, namedOnlyExpanded)
	}
}

func TestBluetoothDeviceRowShape(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false)

	buds := rowByID(t, items, string(testBudsPath))
	if buds.Icon != bluetoothIconHeadphones || buds.Label != "OnePlus Buds 4" {
		t.Fatalf("connected title = %+v", buds)
	}
	if buds.Detail != "" || buds.Height != 28 || !buds.TitleFace || buds.EndDot {
		t.Fatalf("connected title shape = %+v", buds)
	}
	if buds.ActionID != "" || buds.ActionID2 != "" {
		t.Fatalf("connected title invented an action: %+v", buds)
	}

	budsMeta := heroMetaByID(t, items, string(testBudsPath))
	if budsMeta.Label != "connected · 90%" || !budsMeta.QuietLabel || budsMeta.Height != 30 {
		t.Fatalf("connected metadata = %+v", budsMeta)
	}
	if budsMeta.ActionID != string(testBudsPath) || budsMeta.ActionIcon != bluetoothIconDisconnect {
		t.Fatalf("connected disconnect = %+v", budsMeta)
	}
	if budsMeta.ActionID2 != bluetoothForgetPrefix+string(testBudsPath) || budsMeta.ActionIcon2 != bluetoothIconForget {
		t.Fatalf("connected forget = %+v", budsMeta)
	}

	speakerMeta := heroMetaByID(t, items, string(testSpeakerPath))
	if speakerMeta.Label != "connected" || speakerMeta.Trailing != "" {
		t.Fatalf("battery-less connected metadata = %+v", speakerMeta)
	}

	paired := rowByID(t, items, string(testKeyboardPath))
	if paired.Trailing != "" || paired.Suffix != "" || paired.Detail != "" || !paired.TightIcon || paired.Height != 40 {
		t.Fatalf("paired row = %+v", paired)
	}
	if paired.ActionID2 != bluetoothForgetPrefix+string(testKeyboardPath) {
		t.Fatalf("paired forget action = %+v", paired)
	}

	available := rowByID(t, items, string(testGamepadPath))
	if available.Detail != "" || available.Trailing != "" || !available.TightIcon || available.Height != 40 {
		t.Fatalf("available row = %+v", available)
	}
	if available.Suffix != "" {
		t.Fatalf("available row has a suffix: %+v", available)
	}
	if available.ActionID2 != "" || available.ActionIcon2 != 0 {
		t.Fatalf("an unpaired available row must not offer forget: %+v", available)
	}

	// A row action runs while the card stays up, so the pending text and any
	// error line are visible.
	if !buds.KeepOpen || !paired.KeepOpen || !available.KeepOpen {
		t.Fatalf("device rows must keep the card open: buds=%+v paired=%+v available=%+v",
			buds, paired, available)
	}
}

func TestBluetoothConnectedMetaBattery(t *testing.T) {
	snapshot := bluetoothCardSnapshot(false)
	snapshot.Devices = []bluetooth.Device{
		{Path: testBudsPath, Name: "Buds", Paired: true, Connected: true, Battery: 87, HasBattery: true},
		{Path: testKeyboardPath, Name: "Keyboard", Paired: true},
		{Path: testGamepadPath, Name: "Pad", Paired: true},
	}
	_, items := bluetoothMenuItems(snapshot, nil, "", false)

	if got := heroMetaByID(t, items, string(testBudsPath)).Label; got != "connected · 87%" {
		t.Fatalf("connected metadata = %q, want connected · 87%%", got)
	}
	if got := rowByID(t, items, string(testKeyboardPath)).Trailing; got != "" {
		t.Fatalf("paired trailing = %q, want nothing", got)
	}
	if got := rowByID(t, items, string(testGamepadPath)).Trailing; got != "" {
		t.Fatalf("battery-less trailing = %q, want nothing", got)
	}
	// An unknown battery must never draw a placeholder percent.
	for _, item := range items {
		if item.Label == "Keyboard" || item.Label == "Pad" {
			for _, needle := range []string{"--", "%"} {
				if strings.Contains(item.Trailing, needle) {
					t.Fatalf("row %+v invented a battery value", item)
				}
			}
		}
	}
}

func TestBluetoothRefreshButtonFollowsTheScan(t *testing.T) {
	header, _ := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "", false)
	if header.ExtraActionID != bluetoothRefreshID || header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("idle refresh = %+v", header)
	}

	header, _ = bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false)
	if !header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("owned scan refresh = %+v", header)
	}

	// Another client's scan spins but cannot be stopped from this card.
	other := bluetoothCardSnapshot(true)
	other.ScanOwned = false
	header, _ = bluetoothMenuItems(other, nil, "", false)
	if !header.ExtraActionSpin || !header.ExtraActionDisabled {
		t.Fatalf("foreign scan refresh = %+v", header)
	}
}

func TestBluetoothPendingDisablesTheRow(t *testing.T) {
	pending := map[dbus.ObjectPath]string{testBudsPath: "pairing…"}
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), pending, "", false)

	buds := rowByID(t, items, string(testBudsPath))
	if !buds.Disabled || buds.EndDot {
		t.Fatalf("pending title = %+v", buds)
	}
	budsMeta := heroMetaByID(t, items, string(testBudsPath))
	if budsMeta.Label != "pairing…" || !budsMeta.Disabled {
		t.Fatalf("pending metadata = %+v", budsMeta)
	}
	if budsMeta.ActionID != "" || budsMeta.ActionID2 != "" {
		t.Fatalf("pending metadata kept its actions: %+v", budsMeta)
	}
	if !buds.KeepOpen || !budsMeta.KeepOpen {
		t.Fatalf("pending rows must keep the card open until their result lands: %+v / %+v", buds, budsMeta)
	}

	// Every other row keeps its normal shape while one operation runs.
	speakerMeta := heroMetaByID(t, items, string(testSpeakerPath))
	if speakerMeta.Disabled || speakerMeta.ActionID == "" || speakerMeta.ActionID2 == "" {
		t.Fatalf("unrelated row changed during a pending action: %+v", speakerMeta)
	}
}

func TestBluetoothErrorRow(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "connection failed", false)
	if len(items) < 2 {
		t.Fatalf("rows = %+v", items)
	}
	first := items[0]
	if first.Label != "connection failed" || !first.DetailCritical || !first.Static || first.ID != "" {
		t.Fatalf("error row = %+v", first)
	}
	if !items[1].Spacer || items[1].Height != 8 {
		t.Fatalf("error row did not sit above the connected spacer: %+v", items[1])
	}
	if rowIndexByID(items, string(testSpeakerPath)) < 0 {
		t.Fatalf("connected rows vanished after an error: %+v", items)
	}

	// The error survives the powered-off branches as exactly one static line.
	_, off := bluetoothMenuItems(bluetooth.Snapshot{Present: true}, nil, "could not switch the radio", false)
	if len(off) != 2 || off[0].Label != "could not switch the radio" || off[1].Label != "bluetooth is off" {
		t.Fatalf("powered-off error rows = %+v", off)
	}
}

func TestBluetoothKindIconAndServiceName(t *testing.T) {
	kinds := []struct {
		icon string
		want rune
	}{
		{"audio-headphones", bluetoothIconHeadphones},
		{"audio-headset", bluetoothIconHeadset},
		{"audio-card", bluetoothIconSpeaker},
		{"audio-speakers", bluetoothIconSpeaker},
		{"input-keyboard", bluetoothIconKeyboard},
		{"input-mouse", bluetoothIconMouse},
		{"input-gaming", bluetoothIconGamepad},
		{"phone", bluetoothIconPhone},
		{"computer", bluetoothIconComputer},
		{"audio-earbuds", bluetoothIconEarbuds},
		{"vendor-earbuds-pro", bluetoothIconEarbuds},
		{"unknown", bluetoothIconDevice},
		{"", bluetoothIconDevice},
	}
	for _, kind := range kinds {
		if got := bluetoothKindIcon(bluetooth.Device{Icon: kind.icon}); got != kind.want {
			t.Errorf("bluetoothKindIcon(%q) = %U, want %U", kind.icon, got, kind.want)
		}
	}

	services := map[string]string{
		"0000110b-0000-1000-8000-00805f9b34fb": "audio sink",
		"0000110a-0000-1000-8000-00805f9b34fb": "audio source",
		"00001108-0000-1000-8000-00805f9b34fb": "headset",
		"0000110e-0000-1000-8000-00805f9b34fb": "remote control",
		"00001124-0000-1000-8000-00805f9b34fb": "input device",
		"00001105-0000-1000-8000-00805f9b34fb": "this service",
	}
	for uuid, want := range services {
		if got := bluetoothServiceName(uuid); got != want {
			t.Errorf("bluetoothServiceName(%q) = %q, want %q", uuid, got, want)
		}
	}

	snapshot := bluetoothCardSnapshot(false)
	if got := bluetoothDeviceName(snapshot, testBudsPath); got != "OnePlus Buds 4" {
		t.Fatalf("device name = %q", got)
	}
	if got := bluetoothDeviceName(snapshot, "/org/bluez/hci0/dev_missing"); got != "this device" {
		t.Fatalf("missing device name = %q", got)
	}
}
