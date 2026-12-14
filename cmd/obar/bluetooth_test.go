package main

import (
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/theme"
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

// connectedRowByLabel finds the unboxed active row for one device name.
func connectedRowByLabel(t *testing.T, items []menu.Item, label string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Label == label && item.Height == 46 && item.LabelDot.A > 0 {
			return item
		}
	}
	t.Fatalf("no connected row %q in %+v", label, items)
	return menu.Item{}
}

func TestBluetoothCardHeaderAndPoweredOff(t *testing.T) {
	header, items := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: false}, nil, "", false, false)
	if header.Title != "bluetooth" || header.Icon != bluetoothIconDevice {
		t.Fatalf("header = %+v", header)
	}
	if header.ActionID != bluetoothToggleID || !header.Switch || header.SwitchOn || header.ActionDisabled {
		t.Fatalf("header switch = %+v", header)
	}
	if header.ExtraActionID != bluetoothRefreshID || header.ExtraActionIcon != bluetoothIconRefresh {
		t.Fatalf("header refresh button = %+v", header)
	}
	if header.ExtraActionSpin || !header.ExtraActionDisabled {
		t.Fatalf("a powered-off adapter must disable refresh: %+v", header)
	}
	// The radio switch reports its progress in the card, so it keeps it open.
	if !header.SwitchKeepOpen {
		t.Fatalf("the bluetooth switch must keep the card open: %+v", header)
	}
	if len(items) != 1 || items[0].Label != "bluetooth is off" || !items[0].Static {
		t.Fatalf("powered-off rows = %+v", items)
	}

	// No adapter is its own static state, with the switch and refresh disabled.
	header, items = bluetoothMenuItems(bluetooth.Snapshot{}, nil, "", false, false)
	if !header.ActionDisabled || header.SwitchOn || !header.ExtraActionDisabled {
		t.Fatalf("no-adapter header = %+v", header)
	}
	if len(items) != 1 || items[0].Label != "no adapter" || !items[0].Static {
		t.Fatalf("no-adapter rows = %+v", items)
	}
}

func TestBluetoothCardConnectedRowsAndSections(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false, false)
	if len(items) == 0 || !items[0].Spacer || items[0].Height != 4 || !items[0].Pinned {
		t.Fatalf("connected list does not open with a 4 px pinned spacer: %+v", items)
	}

	// Connected devices are sorted by name: Anker Speaker, then OnePlus Buds.
	speakerIndex := rowIndexByLabel(items, "Anker Speaker")
	budsIndex := rowIndexByLabel(items, "OnePlus Buds 4")
	if speakerIndex < 0 || budsIndex < 0 || speakerIndex > budsIndex {
		t.Fatalf("connected order = speaker %d, buds %d", speakerIndex, budsIndex)
	}
	if !items[speakerIndex-1].Spacer || items[speakerIndex-1].Height != 4 || !items[speakerIndex-1].Pinned {
		t.Fatalf("first connected row is not 4 px under the header: %+v", items[speakerIndex-1])
	}
	for _, index := range []int{speakerIndex, budsIndex} {
		row := items[index]
		if row.ID != "" || row.Height != 46 || !row.Pinned || !row.KeepOpen || !row.NoHover {
			t.Fatalf("connected row %d = %+v", index, row)
		}
		if row.LabelDot != theme.ActiveGreen || !row.DetailQuiet || !row.LargeIcon {
			t.Fatalf("connected row %d status/detail/icon = %+v", index, row)
		}
		if row.Box || row.BoxStart || row.BoxEnd || row.BoxAccent || row.TitleFace || row.QuietLabel || row.Spacer {
			t.Fatalf("connected row %d is still boxed or split: %+v", index, row)
		}
	}
	if !items[speakerIndex+1].Spacer || items[speakerIndex+1].Height != 2 || !items[speakerIndex+1].Pinned {
		t.Fatalf("connected rows are not 2 px apart: %+v", items[speakerIndex+1])
	}

	pairedIndex := rowIndexByLabel(items, "paired")
	availableIndex := rowIndexByLabel(items, "available")
	if pairedIndex < 0 || availableIndex < 0 || pairedIndex > availableIndex {
		t.Fatalf("section headings = paired %d, available %d", pairedIndex, availableIndex)
	}
	if !items[pairedIndex-1].Spacer || items[pairedIndex-1].Height != 6 {
		t.Fatalf("connected rows are not followed by a 6 px gap: %+v", items[pairedIndex-1])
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
	_, idle := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "", false, false)
	if rowIndexByID(idle, string(testGamepadPath)) >= 0 {
		t.Fatal("the unpaired cached gamepad appeared without a scan")
	}
	if rowIndexByLabel(idle, "available") >= 0 {
		t.Fatalf("an available heading appeared with no nearby devices: %+v", idle)
	}

	// A bounded scan that already stopped keeps its results listed, so the
	// card does not empty itself at the 15 s mark.
	_, retained := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "", false, true)
	if rowIndexByID(retained, string(testGamepadPath)) < 0 {
		t.Fatalf("the finished scan's rows vanished: %+v", retained)
	}

	// A powered adapter with nothing around still says so, as one static row.
	_, empty := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: true}, nil, "", false, false)
	if len(empty) != 1 || empty[0].Label != "no devices" || !empty[0].Static {
		t.Fatalf("empty rows = %+v", empty)
	}
	_, scanning := bluetoothMenuItems(bluetooth.Snapshot{Present: true, Powered: true, Discovering: true}, nil, "", false, false)
	if len(scanning) != 1 || scanning[0].Label != "no devices found" || !scanning[0].Static {
		t.Fatalf("scanning empty row = %+v", scanning)
	}
}

// TestBluetoothConnectedRowsPinAtMostTwo keeps the 372 px cap safe: only the
// first two active rows stay pinned, so a third scrolls with the list.
func TestBluetoothConnectedRowsPinAtMostTwo(t *testing.T) {
	third := dbus.ObjectPath("/org/bluez/hci0/dev_44_55_66_77_88_99")
	snapshot := bluetoothCardSnapshot(false)
	snapshot.Devices = append(snapshot.Devices, []bluetooth.Device{
		{Path: third, Name: "Zebra Mouse", Named: true, Icon: "input-mouse", Paired: true, Connected: true},
		{Path: "/org/bluez/hci0/dev_55_66_77_88_99_AA", Name: "Alpha Pad", Named: true, Icon: "input-gaming", Connected: true},
	}...)
	_, items := bluetoothMenuItems(snapshot, nil, "", false, false)

	names := []string{"Alpha Pad", "Anker Speaker", "OnePlus Buds 4", "Zebra Mouse"}
	pinned := 0
	for index, name := range names {
		row := connectedRowByLabel(t, items, name)
		if row.Spacer || row.Box {
			t.Fatalf("connected row %q is not a plain row: %+v", name, row)
		}
		if row.Pinned {
			pinned++
			if index >= bluetoothPinnedConnected {
				t.Fatalf("connected row %q beyond the pin limit is still pinned", name)
			}
		}
	}
	if pinned != bluetoothPinnedConnected {
		t.Fatalf("pinned connected rows = %d, want %d", pinned, bluetoothPinnedConnected)
	}

	// The two rows above the limit sit after the last pinned row and are
	// separated by the same 2 px rhythm.
	lastPinned := -1
	for index, item := range items {
		if item.Pinned {
			lastPinned = index
		}
	}
	if lastPinned < 0 || !items[lastPinned+1].Spacer || items[lastPinned+1].Height != 2 {
		t.Fatalf("rows past the pin limit lost their 2 px spacer: %+v", items)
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
	_, collapsed := bluetoothMenuItems(snapshot, nil, "", false, false)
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
	_, singleCollapsed := bluetoothMenuItems(single, nil, "", false, false)
	if got := rowByID(t, singleCollapsed, bluetoothUnnamedID).Label; got != "show 1 unnamed device" {
		t.Fatalf("single toggle label = %q", got)
	}

	// Expanded: a hide row stands in the toggle's place and the unnamed rows
	// follow it with the address BlueZ reports, still without a forget icon.
	_, expanded := bluetoothMenuItems(snapshot, nil, "", true, false)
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
		if connectedRowByLabel(t, items, "AA:BB:CC:DD:EE:FF").Height != 46 || rowIndexByID(items, string(knownUnnamedPath)) < 0 {
			t.Fatalf("an address-only known device disappeared: %+v", items)
		}
	}

	// No unnamed devices means no toggle at all, expanded or not.
	_, namedOnly := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false, false)
	if rowIndexByID(namedOnly, bluetoothUnnamedID) >= 0 {
		t.Fatalf("a toggle appeared with no unnamed devices: %+v", namedOnly)
	}
	_, namedOnlyExpanded := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", true, false)
	if rowIndexByID(namedOnlyExpanded, bluetoothUnnamedID) >= 0 {
		t.Fatalf("a hide row appeared with no unnamed devices: %+v", namedOnlyExpanded)
	}
	if len(namedOnlyExpanded) != len(namedOnly) {
		t.Fatalf("collapsed and expanded rows differ with no unnamed devices: %+v / %+v", namedOnly, namedOnlyExpanded)
	}
}

func TestBluetoothConnectedRowShape(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false, false)

	buds := connectedRowByLabel(t, items, "OnePlus Buds 4")
	if buds.Icon != bluetoothIconHeadphones || buds.Detail != "connected · 90%" {
		t.Fatalf("connected row = %+v", buds)
	}
	if buds.ActionID != string(testBudsPath) || buds.ActionIcon != bluetoothIconDisconnect {
		t.Fatalf("connected disconnect = %+v", buds)
	}
	if buds.ActionID2 != bluetoothForgetPrefix+string(testBudsPath) || buds.ActionIcon2 != bluetoothIconForget {
		t.Fatalf("connected forget = %+v", buds)
	}

	speaker := connectedRowByLabel(t, items, "Anker Speaker")
	if speaker.Detail != "connected" {
		t.Fatalf("battery-less connected detail = %+v", speaker)
	}
	if speaker.ActionID != string(testSpeakerPath) || speaker.ActionID2 != bluetoothForgetPrefix+string(testSpeakerPath) {
		t.Fatalf("battery-less connected actions = %+v", speaker)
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

// TestBluetoothConnectedRowBodyIsInformational pins the UX rule: the active
// row's body never disconnects. Only the two icon buttons resolve a device.
func TestBluetoothConnectedRowBodyIsInformational(t *testing.T) {
	snapshot := bluetoothCardSnapshot(false)
	_, items := bluetoothMenuItems(snapshot, nil, "", false, false)
	buds := connectedRowByLabel(t, items, "OnePlus Buds 4")

	if buds.ID != "" {
		t.Fatalf("connected row body reports an ID: %+v", buds)
	}
	if _, ok := bluetoothClickDevice(snapshot, buds.ID); ok {
		t.Fatalf("a click on the connected row body resolved the device: %+v", buds)
	}

	// The Disconnect button reports the device and resolves to its disconnect
	// action; Forget reports its own prefixed action.
	device, ok := bluetoothClickDevice(snapshot, buds.ActionID)
	if !ok || device.Path != testBudsPath || !device.Connected {
		t.Fatalf("disconnect button resolved %+v (ok=%v)", device, ok)
	}
	if buds.ActionID2 != bluetoothForgetPrefix+string(testBudsPath) {
		t.Fatalf("forget button = %q", buds.ActionID2)
	}
	if _, ok := bluetoothClickDevice(snapshot, strings.TrimPrefix(buds.ActionID2, bluetoothForgetPrefix)); !ok {
		t.Fatal("forget button does not resolve its device")
	}

	// The paired row keeps a body click meaningful: connecting is its action.
	keyboard := rowByID(t, items, string(testKeyboardPath))
	if _, ok := bluetoothClickDevice(snapshot, keyboard.ID); !ok {
		t.Fatalf("paired row body stopped resolving: %+v", keyboard)
	}
}

func TestBluetoothConnectedMetaBattery(t *testing.T) {
	snapshot := bluetoothCardSnapshot(false)
	snapshot.Devices = []bluetooth.Device{
		{Path: testBudsPath, Name: "Buds", Paired: true, Connected: true, Battery: 87, HasBattery: true},
		{Path: testKeyboardPath, Name: "Keyboard", Paired: true},
		{Path: testGamepadPath, Name: "Pad", Paired: true},
	}
	_, items := bluetoothMenuItems(snapshot, nil, "", false, false)

	if got := connectedRowByLabel(t, items, "Buds").Detail; got != "connected · 87%" {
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
	header, _ := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "", false, false)
	if header.ExtraActionID != bluetoothRefreshID || header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("idle refresh = %+v", header)
	}

	header, _ = bluetoothMenuItems(bluetoothCardSnapshot(true), nil, "", false, false)
	if !header.ExtraActionSpin || header.ExtraActionDisabled {
		t.Fatalf("owned scan refresh = %+v", header)
	}

	// Another client's scan spins but cannot be stopped from this card.
	other := bluetoothCardSnapshot(true)
	other.ScanOwned = false
	header, _ = bluetoothMenuItems(other, nil, "", false, false)
	if !header.ExtraActionSpin || !header.ExtraActionDisabled {
		t.Fatalf("foreign scan refresh = %+v", header)
	}
}

func TestBluetoothPendingDisablesTheRow(t *testing.T) {
	pending := map[dbus.ObjectPath]string{testBudsPath: "pairing…"}
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(true), pending, "", false, false)

	buds := connectedRowByLabel(t, items, "OnePlus Buds 4")
	if !buds.Disabled || buds.Detail != "pairing…" {
		t.Fatalf("pending row = %+v", buds)
	}
	if buds.ActionID != "" || buds.ActionID2 != "" {
		t.Fatalf("pending row kept its actions: %+v", buds)
	}
	if !buds.KeepOpen {
		t.Fatalf("a pending row must keep the card open until its result lands: %+v", buds)
	}

	// Every other row keeps its normal shape while one operation runs.
	speaker := connectedRowByLabel(t, items, "Anker Speaker")
	if speaker.Disabled || speaker.ActionID == "" || speaker.ActionID2 == "" {
		t.Fatalf("unrelated row changed during a pending action: %+v", speaker)
	}
}

func TestBluetoothErrorRow(t *testing.T) {
	_, items := bluetoothMenuItems(bluetoothCardSnapshot(false), nil, "connection failed", false, false)
	if len(items) < 2 {
		t.Fatalf("rows = %+v", items)
	}
	first := items[0]
	if first.Label != "connection failed" || !first.DetailCritical || !first.Static || first.ID != "" {
		t.Fatalf("error row = %+v", first)
	}
	if !items[1].Spacer || items[1].Height != 4 {
		t.Fatalf("error row did not sit above the connected spacer: %+v", items[1])
	}
	if rowIndexByID(items, string(testSpeakerPath)) >= 0 {
		t.Fatalf("a connected row kept a device ID: %+v", items)
	}
	if rowIndexByLabel(items, "Anker Speaker") < 0 {
		t.Fatalf("connected rows vanished after an error: %+v", items)
	}

	// The error survives the powered-off branches as exactly one static line.
	_, off := bluetoothMenuItems(bluetooth.Snapshot{Present: true}, nil, "could not switch the radio", false, false)
	if len(off) != 2 || off[0].Label != "could not switch the radio" || off[1].Label != "bluetooth is off" {
		t.Fatalf("powered-off error rows = %+v", off)
	}
}

func TestBluetoothManualScanIntent(t *testing.T) {
	snapshot := bluetoothCardSnapshot(false)
	if got := bluetoothManualScan(snapshot); got != bluetoothScanStart {
		t.Fatalf("idle refresh intent = %v, want start", got)
	}

	owned := bluetoothCardSnapshot(true)
	if got := bluetoothManualScan(owned); got != bluetoothScanStop {
		t.Fatalf("owned refresh intent = %v, want stop", got)
	}

	foreign := bluetoothCardSnapshot(true)
	foreign.ScanOwned = false
	if got := bluetoothManualScan(foreign); got != bluetoothScanLeave {
		t.Fatalf("foreign refresh intent = %v, want leave", got)
	}
}

func TestBluetoothAutoScanAllowed(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	idle := bluetoothCardSnapshot(false)
	// The baseline has connected audio, which deliberately pauses the scan;
	// eligibility itself is tested on a snapshot with an input device only.
	idle.Devices = []bluetooth.Device{
		{Path: testKeyboardPath, Name: "Keyboard", Named: true, Icon: "input-keyboard", Paired: true, Connected: true},
		{Path: testGamepadPath, Name: "Gamepad", Named: true, Icon: "input-gaming"},
	}

	if !bluetoothAutoScanAllowed(idle, time.Time{}, now) {
		t.Fatal("an idle powered adapter outside the cooldown must auto-scan")
	}
	if !bluetoothAutoScanAllowed(idle, now.Add(-bluetoothScanCooldown), now) {
		t.Fatal("the cooldown boundary must allow a new scan")
	}
	if bluetoothAutoScanAllowed(idle, now.Add(-bluetoothScanCooldown+time.Second), now) {
		t.Fatal("a scan inside the 30 s cooldown started early")
	}

	// A connected audio device pauses automatic discovery for A2DP safety,
	// including a speaker and earbuds, but not an input device.
	for _, icon := range []string{"audio-headphones", "audio-headset", "audio-speaker", "audio-speakers", "audio-card", "vendor-earbuds"} {
		audio := idle
		audio.Devices = []bluetooth.Device{{
			Path: testBudsPath, Name: "Audio", Named: true, Icon: icon,
			Paired: true, Bonded: true, Connected: true,
		}}
		if bluetoothAutoScanAllowed(audio, time.Time{}, now) {
			t.Errorf("a connected %q device did not pause automatic discovery", icon)
		}
	}
	input := idle
	input.Devices = []bluetooth.Device{{
		Path: testKeyboardPath, Name: "Keyboard", Named: true, Icon: "input-keyboard",
		Paired: true, Bonded: true, Connected: true,
	}}
	if !bluetoothAutoScanAllowed(input, time.Time{}, now) {
		t.Fatal("a connected input device wrongly paused automatic discovery")
	}

	// Off, absent and already-scanning radios never auto-scan.
	off := idle
	off.Powered = false
	if bluetoothAutoScanAllowed(off, time.Time{}, now) {
		t.Fatal("a powered-off adapter auto-scanned")
	}
	absent := bluetooth.Snapshot{}
	if bluetoothAutoScanAllowed(absent, time.Time{}, now) {
		t.Fatal("a missing adapter auto-scanned")
	}
	scanning := bluetoothCardSnapshot(true)
	if bluetoothAutoScanAllowed(scanning, time.Time{}, now) {
		t.Fatal("an already-running scan was restarted")
	}
	foreign := bluetoothCardSnapshot(true)
	foreign.ScanOwned = false
	if bluetoothAutoScanAllowed(foreign, time.Time{}, now) {
		t.Fatal("another client's live scan was restarted")
	}
}

func TestBluetoothHasConnectedAudio(t *testing.T) {
	snapshot := bluetoothCardSnapshot(false)
	if !bluetoothHasConnectedAudio(snapshot) {
		t.Fatal("the connected headphones and speaker were not classified as audio")
	}
	withoutAudio := bluetooth.Snapshot{Devices: []bluetooth.Device{
		{Path: testKeyboardPath, Name: "Keyboard", Icon: "input-keyboard", Connected: true},
		{Path: testBudsPath, Name: "Buds", Icon: "audio-headphones"},
	}}
	if bluetoothHasConnectedAudio(withoutAudio) {
		t.Fatal("a merely paired audio device paused discovery")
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
		{"audio-speaker", bluetoothIconSpeaker},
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

func TestBluetoothScanQueueSerializesAndSkipsStaleStarts(t *testing.T) {
	var q bluetoothScanQueue
	block := make(chan struct{})
	started := make(chan struct{})
	done := make(chan struct{})

	var logMu []string
	q.enqueue(func(_ uint64, _ func() uint64) {
		close(started)
		<-block
		logMu = append(logMu, "first")
	})
	<-started

	// Queue a start immediately followed by a stop before the first op finishes.
	// The stale start must be skipped and only the stop runs.
	q.enqueue(func(gen uint64, latest func() uint64) {
		if latest() != gen {
			logMu = append(logMu, "skipped-start")
			return
		}
		logMu = append(logMu, "start")
	})
	q.enqueue(func(_ uint64, _ func() uint64) {
		logMu = append(logMu, "stop")
		close(done)
	})
	close(block)
	<-done

	want := []string{"first", "skipped-start", "stop"}
	if len(logMu) != len(want) {
		t.Fatalf("order = %v, want %v", logMu, want)
	}
	for i := range want {
		if logMu[i] != want[i] {
			t.Fatalf("order[%d] = %q, want %q (all=%v)", i, logMu[i], want[i], logMu)
		}
	}
}
