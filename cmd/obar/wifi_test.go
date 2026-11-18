package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/theme"
)

func wifiSnapshotFixture() network.WiFiSnapshot {
	return network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Device:  true,
		Networks: []network.WiFiNetwork{
			{SSID: "Home", Active: true, IP: "192.168.1.8", Frequency: 5180, Strength: 75, SavedPath: "/profile/home", APPath: "/ap/home"},
			{SSID: "Saved", Known: true, SavedPath: "/profile/saved", Security: "wpa2", Frequency: 2412, Strength: 60, APPath: "/ap/saved"},
			{SSID: "Open", Security: "open", Frequency: 2412, Strength: 50, APPath: "/ap/open"},
		},
	}
}

func wifiItemIndex(items []menu.Item, id string) int {
	for index, item := range items {
		if item.ID == id {
			return index
		}
	}
	return -1
}

func wifiSectionLabels(items []menu.Item) []string {
	var labels []string
	for _, item := range items {
		if item.Section {
			labels = append(labels, item.Label)
		}
	}
	return labels
}

func TestWiFiMenuUsesTwoSquareBoxes(t *testing.T) {
	header, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "")
	if header.Title != "" || header.Switch {
		t.Fatalf("header = %+v, want no card header", header)
	}

	top := items[0]
	if top.Panel != "" || !top.Spacer || !top.Pinned || top.Height != theme.MenuScreenSideInset-theme.MenuBorderWidth {
		t.Fatalf("top content inset = %+v", top)
	}

	currentTop := items[1]
	if !currentTop.StartsPanel || currentTop.Panel != wifiCurrentPanel ||
		!currentTop.Spacer || !currentTop.Pinned || currentTop.Height != theme.MenuPanelPadY {
		t.Fatalf("current box top = %+v", currentTop)
	}
	// The current box header is one compact line: glyph, `wifi` and the small
	// inline switch. The connection sits on the lines below it.
	boxHeader := items[2]
	if !boxHeader.TitleRow || boxHeader.Label != "wifi" || boxHeader.Icon != '\uf1eb' ||
		boxHeader.ActionID != network.WiFiToggleID || !boxHeader.ToggleOn ||
		boxHeader.Panel != wifiCurrentPanel || !boxHeader.Pinned {
		t.Fatalf("current box header = %+v", boxHeader)
	}
	ssid := items[3]
	if ssid.Label != "Home" || ssid.Suffix != "\uf00c" || ssid.Panel != wifiCurrentPanel ||
		ssid.Pinned || ssid.ActionID != "" || ssid.Height != 28 {
		t.Fatalf("current SSID row = %+v", ssid)
	}
	if ssid.ID != "/ap/home" {
		t.Fatalf("current SSID id = %q, want the access point for right-click actions", ssid.ID)
	}
	detail := items[4]
	if detail.Panel != wifiCurrentPanel || detail.Pinned || detail.Label != "" ||
		detail.Detail != "192.168.1.8 · 5 GHz · 75%" {
		t.Fatalf("current detail row = %+v", detail)
	}
	if detail.ActionID != network.WiFiDisconnectID || detail.ActionIcon != '\uf011' ||
		detail.ActionID2 != network.WiFiForgetID || detail.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("current actions = %+v", detail)
	}
	if want := boxHeader.Height + ssid.Height + detail.Height + 2*theme.MenuPanelPadY; currentTop.PanelHeight != want {
		t.Fatalf("current box height = %d, want %d", currentTop.PanelHeight, want)
	}
	if bottom := items[5]; bottom.Panel != wifiCurrentPanel || !bottom.Pinned || bottom.Height != theme.MenuPanelPadY {
		t.Fatalf("current box bottom = %+v", bottom)
	}
	if gap := items[6]; !gap.Spacer || !gap.Pinned || gap.Height != theme.MenuPanelGap || gap.Panel != "" {
		t.Fatalf("box gap = %+v, want a %d px gap", gap, theme.MenuPanelGap)
	}

	listTop := items[7]
	if !listTop.StartsPanel || listTop.Panel != wifiListPanel || !listTop.Pinned || listTop.Height != theme.MenuPanelPadY {
		t.Fatalf("list box top = %+v", listTop)
	}
	if wifiItemIndex(items, "wifi:title") >= 0 {
		t.Fatal("the list still has its own toggle title row")
	}
	if labels := wifiSectionLabels(items); len(labels) != 2 || labels[0] != "saved" || labels[1] != "available" {
		t.Fatalf("sections = %v, want saved then available", labels)
	}
	savedIndex := wifiItemIndex(items, "/ap/saved")
	availableIndex := wifiItemIndex(items, "/ap/open")
	if savedIndex < 0 || availableIndex < 0 || savedIndex > availableIndex {
		t.Fatalf("saved row %d and available row %d are out of order", savedIndex, availableIndex)
	}
	if wifiItemIndex(items[7:], "/ap/home") >= 0 {
		t.Fatal("the current network was repeated in the list")
	}
	for _, index := range []int{savedIndex, availableIndex} {
		row := items[index]
		if row.Panel != wifiListPanel || row.Trailing == "" || row.Height != 42 {
			t.Fatalf("list row = %+v", row)
		}
		if row.TrailingColumn != wifiTrailingColumn {
			t.Fatalf("list row column = %d, want %d", row.TrailingColumn, wifiTrailingColumn)
		}
	}
	if !items[savedIndex].TrailingLock {
		t.Fatal("the saved list row lost its lock")
	}
	if items[availableIndex].TrailingLock {
		t.Fatal("the open list row must not draw a lock")
	}

	listBottom := wifiItemIndex(items, "wifi:list:bottom")
	if listBottom < 0 {
		t.Fatal("the list box has no bottom padding")
	}
	var panelHeight int32
	for _, item := range items[7 : listBottom+1] {
		panelHeight += item.Height
	}
	if listTop.PanelHeight != panelHeight {
		t.Fatalf("list box height = %d, want %d", listTop.PanelHeight, panelHeight)
	}
	if listBottom != len(items)-1 {
		t.Fatalf("bottom bar list box should end the item list, got %+v", items[listBottom+1:])
	}
}

func TestWiFiOffKeepsTheSwitchInTheCurrentBox(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready: true, Device: true, Problem: network.WiFiProblemOff,
	}
	_, items := wifiMenuItems(snapshot, theme.BarBottom, "")
	if wifiItemIndex(items, "wifi:list:top") >= 0 {
		t.Fatal("the list box must be omitted while the radio is off")
	}
	boxHeader := items[2]
	if boxHeader.Label != "wifi" || !boxHeader.TitleRow || boxHeader.ToggleOn ||
		boxHeader.ActionID != network.WiFiToggleID || boxHeader.Disabled {
		t.Fatalf("off header = %+v, want a working switch and the wifi header", boxHeader)
	}
	status := items[3]
	if status.Detail != network.WiFiProblemOff || status.Height != 28 || status.Panel != wifiCurrentPanel {
		t.Fatalf("off status = %+v, want wi-fi is off", status)
	}
	if current := items[1]; current.PanelHeight != boxHeader.Height+status.Height+2*theme.MenuPanelPadY {
		t.Fatalf("off box height = %d, want a header and one status row", current.PanelHeight)
	}
	if len(items) != 6 {
		t.Fatalf("off current box = %d items, want the box only", len(items))
	}
}

func TestWiFiCurrentBoxKeepsTheConnectionCompact(t *testing.T) {
	_, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "")
	if status := wifiItemIndex(items, "wifi:current:status"); status >= 0 {
		t.Fatal("a connected card drew an extra status row")
	}
	if wifiCurrentPanelBox(items) > 100 {
		t.Fatalf("current box = %d px, want a compact header plus two rows", wifiCurrentPanelBox(items))
	}

	notConnected := network.WiFiSnapshot{Ready: true, Enabled: true, Device: true}
	_, items = wifiMenuItems(notConnected, theme.BarBottom, "")
	status := wifiItemIndex(items, "wifi:current:status")
	if status < 0 || items[status].Detail != "not connected" {
		t.Fatalf("enabled with no AP status = %+v", items[status])
	}
}

// wifiCurrentPanelBox is the painted height of the current connection box.
func wifiCurrentPanelBox(items []menu.Item) int32 {
	for _, item := range items {
		if item.StartsPanel && item.Panel == wifiCurrentPanel {
			return item.PanelHeight
		}
	}
	return 0
}

func TestWiFiScanningRowClearsWithResults(t *testing.T) {
	snapshot := wifiSnapshotFixture()
	snapshot.Scanning = true
	_, items := wifiMenuItems(snapshot, theme.BarBottom, "")
	index := wifiItemIndex(items, "wifi:scanning")
	if index < 0 {
		t.Fatal("an active scan has no scanning row")
	}
	row := items[index]
	if row.Label != "scanning…" || row.Icon != '\uf021' || !row.Disabled || row.Height != 28 {
		t.Fatalf("scanning row = %+v", row)
	}
	if saved := wifiItemIndex(items, "wifi:section:saved"); saved < 0 || index > saved {
		t.Fatal("the scanning row must sit at the top of the list box")
	}

	snapshot.Scanning = false
	_, items = wifiMenuItems(snapshot, theme.BarBottom, "")
	if wifiItemIndex(items, "wifi:scanning") >= 0 {
		t.Fatal("the scanning row survived a finished scan")
	}

	emptyScan := network.WiFiSnapshot{Ready: true, Enabled: true, Device: true, Scanning: true}
	_, items = wifiMenuItems(emptyScan, theme.BarBottom, "")
	if wifiItemIndex(items, "wifi:scanning") < 0 {
		t.Fatal("an empty scan lost its scanning row")
	}
	if wifiItemIndex(items, "empty") >= 0 {
		t.Fatal("a scan in flight also claimed there are no other networks")
	}
}

func TestWiFiContentInsetFollowsTheBarSide(t *testing.T) {
	// The card keeps its 10 px bar-side band through SetBarInset (set by the
	// opener); the item builder adds only the 8 px screen-facing inset, so the
	// band is never padded twice and a capped list still reserves it. A top
	// bar's 10 px gap below the list comes from SetBottomGap, not an item.
	screen := theme.MenuScreenSideInset - theme.MenuBorderWidth

	_, bottomItems := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "")
	if top := bottomItems[0]; !top.Spacer || !top.Pinned || top.Height != screen || top.Panel != "" {
		t.Fatalf("bottom bar screen inset = %+v, want %d px", top, screen)
	}
	if last := bottomItems[len(bottomItems)-1]; last.ID != "wifi:list:bottom" {
		t.Fatalf("bottom bar gained a second bar-side spacer: %+v", last)
	}

	_, topItems := wifiMenuItems(wifiSnapshotFixture(), theme.BarTop, "")
	if first := topItems[0]; first.ID != "wifi:current:top" {
		t.Fatalf("top bar gained a second bar-side spacer: %+v", first)
	}
	if last := topItems[len(topItems)-1]; last.ID != "wifi:list:bottom" {
		t.Fatalf("top bar list box should end the item list, got %+v", last)
	}
}

func TestWiFiSavedProfileActivatesWithoutAPrompt(t *testing.T) {
	for _, network := range wifiSnapshotFixture().Networks {
		if network.SSID == "Saved" && network.NeedsPrompt() {
			t.Fatal("a saved profile must activate directly")
		}
		if network.SSID == "Open" && network.NeedsPrompt() {
			t.Fatal("an open network must activate directly")
		}
	}
}

func TestWiFiSectionLabelsFollowTheRows(t *testing.T) {
	savedOnly := network.WiFiSnapshot{
		Ready: true, Enabled: true, Device: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Saved", SavedPath: "/profile/saved", APPath: "/ap/saved"},
		},
	}
	_, items := wifiMenuItems(savedOnly, theme.BarBottom, "")
	if labels := wifiSectionLabels(items); len(labels) != 1 || labels[0] != "saved" {
		t.Fatalf("saved-only sections = %v, want just saved", labels)
	}
	if wifiItemIndex(items, "empty") >= 0 {
		t.Fatal("a saved-only list must not claim there are no networks")
	}

	empty := network.WiFiSnapshot{Ready: true, Enabled: true, Device: true}
	_, items = wifiMenuItems(empty, theme.BarBottom, "")
	if labels := wifiSectionLabels(items); len(labels) != 1 || labels[0] != "available" {
		t.Fatalf("empty sections = %v, want just available", labels)
	}
	if wifiItemIndex(items, "empty") < 0 {
		t.Fatal("an empty scan lost its placeholder row")
	}
}

func TestWiFiForgetOnlyForSavedProfile(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready: true, Enabled: true, Device: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Open", Active: true, APPath: "/ap/open"},
		},
	}
	_, items := wifiMenuItems(snapshot, theme.BarBottom, "")
	detail := items[wifiItemIndex(items, "/ap/open")]
	if detail.ActionID2 != "" {
		t.Fatal("an unsaved current network must not offer forget")
	}
}

func wifiActionIDString(actions []wifiAction) string {
	ids := make([]string, 0, len(actions))
	for _, action := range actions {
		ids = append(ids, action.ID)
	}
	return strings.Join(ids, ",")
}

func TestWiFiInlineActionsOfferConnectAndForget(t *testing.T) {
	actions := wifiActions(network.WiFiNetwork{
		SSID: "Saved", Security: "wpa2", SavedPath: "/profile/saved", APPath: "/ap/saved",
	})
	want := network.WiFiActionConnectID + "," + network.WiFiActionForgetID
	if got := wifiActionIDString(actions); got != want {
		t.Fatalf("saved actions = %s, want %s", got, want)
	}
	if len(actions) != 2 || actions[0].Label != "connect" || actions[1].Label != "forget" {
		t.Fatalf("saved actions = %+v, want a connect / forget pair", actions)
	}
	// connect uses the stored profile, so it must not be a prompt action.
	if !(network.WiFiNetwork{SavedPath: "/profile/saved", Security: "wpa2"}).CanActivate() {
		t.Fatal("a saved profile must connect without a password")
	}
}

// TestWiFiInlineActionsFollowTheRowState: an unsaved row only offers connect
// (the prompt handles a lock), while the connected row swaps it for disconnect
// and keeps forget only when a profile exists.
func TestWiFiInlineActionsFollowTheRowState(t *testing.T) {
	locked := wifiActions(network.WiFiNetwork{SSID: "Locked", Security: "wpa2", APPath: "/ap/locked"})
	if got, want := wifiActionIDString(locked), network.WiFiActionConnectID; got != want {
		t.Fatalf("locked unsaved actions = %s, want %s", got, want)
	}
	open := wifiActions(network.WiFiNetwork{SSID: "Open", Security: "open", APPath: "/ap/open"})
	if got, want := wifiActionIDString(open), network.WiFiActionConnectID; got != want {
		t.Fatalf("open actions = %s, want %s", got, want)
	}
	currentSaved := wifiActions(network.WiFiNetwork{
		SSID: "Home", Security: "wpa2", Active: true, SavedPath: "/profile/home", APPath: "/ap/home",
	})
	want := network.WiFiActionDisconnectID + "," + network.WiFiActionForgetID
	if got := wifiActionIDString(currentSaved); got != want {
		t.Fatalf("current saved actions = %s, want %s", got, want)
	}
	currentOpen := wifiActions(network.WiFiNetwork{SSID: "Home", Security: "open", Active: true, APPath: "/ap/home"})
	if got, want := wifiActionIDString(currentOpen), network.WiFiActionDisconnectID; got != want {
		t.Fatalf("current unsaved actions = %s, want %s", got, want)
	}
}

func wifiListPanelBox(items []menu.Item) int32 {
	for _, item := range items {
		if item.StartsPanel && item.Panel == wifiListPanel {
			return item.PanelHeight
		}
	}
	return 0
}

// TestWiFiInlineActionsSitUnderTheSavedRow: a right-click expands one strip
// directly under the saved row inside the same list. The row keeps its name,
// lock and signal column; the list, the sections and the scrolling card are
// untouched.
func TestWiFiInlineActionsSitUnderTheSavedRow(t *testing.T) {
	target := wifiSnapshotFixture().Networks[1]
	_, collapsed := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "")
	_, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, string(target.APPath))

	index := wifiItemIndex(items, string(target.APPath))
	if index < 0 {
		t.Fatal("the expanded saved row disappeared")
	}
	row := items[index]
	if !row.Expanded || row.Trailing != "60%" || row.TrailingColumn != wifiTrailingColumn ||
		!row.TrailingLock || row.Height != 42 {
		t.Fatalf("expanded saved row = %+v", row)
	}
	if section := items[index-1]; !section.Section || section.Label != "saved" {
		t.Fatalf("expanded row lost its section: %+v", section)
	}

	strip := items[index+1]
	if !strip.RowActions || strip.Height != wifiActionRowHeight ||
		strip.Panel != wifiListPanel || !strip.KeepOpen || strip.ID != wifiActionsRowID {
		t.Fatalf("inline strip = %+v", strip)
	}
	if strip.ActionID != network.WiFiActionConnectID || strip.ActionLabel != "connect" ||
		strip.ActionID2 != network.WiFiActionForgetID || strip.ActionLabel2 != "forget" {
		t.Fatalf("strip halves = %+v, want connect / forget", strip)
	}
	if strip.Label != "" || strip.Detail != "" || strip.Trailing != "" {
		t.Fatalf("strip drew row text of its own: %+v", strip)
	}
	if next := items[index+2]; !next.Section || next.Label != "available" {
		t.Fatalf("the rest of the list moved away: %+v", next)
	}
	if open := wifiItemIndex(items, "/ap/open"); open <= index+1 {
		t.Fatalf("the available rows moved above the strip: open at %d", open)
	}
	if want := wifiActionRowHeight; wifiListPanelBox(items)-wifiListPanelBox(collapsed) != want {
		t.Fatalf("list panel grew by %d px, want %d",
			wifiListPanelBox(items)-wifiListPanelBox(collapsed), want)
	}
	for _, id := range []string{network.WiFiActionConnectID, network.WiFiActionForgetID, wifiActionsRowID} {
		if wifiItemIndex(collapsed, id) >= 0 {
			t.Fatalf("collapsed list still contains %s", id)
		}
	}
	if wifiForgetQuestion != "forget this network?" {
		t.Fatalf("forget question = %q", wifiForgetQuestion)
	}
}

// TestWiFiUnsavedRowOffersConnectInline: a locked or open row expands one
// whole-width connect half and never offers forget.
func TestWiFiUnsavedRowOffersConnectInline(t *testing.T) {
	_, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "/ap/open")
	index := wifiItemIndex(items, "/ap/open")
	if index < 0 || !items[index].Expanded {
		t.Fatalf("open row = %+v, want it expanded", items[index])
	}
	strip := items[index+1]
	if !strip.RowActions || strip.ActionID != network.WiFiActionConnectID ||
		strip.ActionLabel != "connect" || strip.ActionID2 != "" || strip.ActionLabel2 != "" {
		t.Fatalf("unsaved strip = %+v, want one connect half", strip)
	}
	if next := items[index+2]; next.ID != "wifi:list:bottom" || !next.Spacer {
		t.Fatalf("the list after the strip = %+v, want the list bottom", next)
	}
}

// TestWiFiCurrentRowExpandsItsActions: the connected network keeps its power
// and trash icon buttons in the current box and also expands disconnect and
// forget inline under its detail row.
func TestWiFiCurrentRowExpandsItsActions(t *testing.T) {
	target := wifiSnapshotFixture().Networks[0]
	_, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, string(target.APPath))
	index := wifiItemIndex(items, string(target.APPath))
	if index < 0 || !items[index].Expanded || items[index].Suffix != "\uf00c" {
		t.Fatalf("current SSID row = %+v, want it expanded with its check", items[index])
	}
	detail := items[index+1]
	if detail.ActionID != network.WiFiDisconnectID || detail.ActionID2 != network.WiFiForgetID {
		t.Fatalf("current detail actions = %+v", detail)
	}
	strip := items[index+2]
	if !strip.RowActions || strip.ActionID != network.WiFiActionDisconnectID ||
		strip.ActionLabel != "disconnect" || strip.ActionID2 != network.WiFiActionForgetID ||
		strip.ActionLabel2 != "forget" {
		t.Fatalf("current strip = %+v, want disconnect / forget halves", strip)
	}
}

func TestWiFiRightClickTogglesTheSameRow(t *testing.T) {
	if got := nextWiFiExpandedPath("", "/ap/saved"); got != "/ap/saved" {
		t.Fatalf("first right-click = %q, want the row", got)
	}
	if got := nextWiFiExpandedPath("/ap/saved", "/ap/saved"); got != "" {
		t.Fatalf("second right-click = %q, want collapse", got)
	}
	if got := nextWiFiExpandedPath("/ap/saved", "/ap/open"); got != "/ap/open" {
		t.Fatalf("right-click another row = %q, want the new row", got)
	}
	if got := nextWiFiExpandedPath("/ap/saved", ""); got != "/ap/saved" {
		t.Fatalf("empty click state = %q, want unchanged", got)
	}
}

func TestWiFiSavedRowWaitsForItsSecrets(t *testing.T) {
	_, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom, "")
	saved := items[wifiItemIndex(items, "/ap/saved")]
	if !saved.KeepOpen || saved.Disabled {
		t.Fatalf("saved row = %+v, want a usable row that keeps the card for a secret repair", saved)
	}
	open := items[wifiItemIndex(items, "/ap/open")]
	if open.KeepOpen {
		t.Fatalf("open row = %+v, want the card to close on a direct connect", open)
	}
}

func TestWiFiActivationAsksForPasswordOnlyForFixableSecrets(t *testing.T) {
	locked := network.WiFiNetwork{SSID: "Home", Security: "wpa2"}
	if !wifiActivationNeedsPassword(locked, network.ErrWrongPassword) {
		t.Fatal("a rejected stored PSK must reopen the prompt")
	}
	if wifiActivationNeedsPassword(network.WiFiNetwork{Security: "open"}, network.ErrWrongPassword) {
		t.Fatal("an open network has no password to re-enter")
	}
	if wifiActivationNeedsPassword(network.WiFiNetwork{Security: "enterprise"}, network.ErrWrongPassword) {
		t.Fatal("the prompt cannot build an enterprise profile")
	}
	if wifiActivationNeedsPassword(locked, errors.New("could not connect")) {
		t.Fatal("a generic failure must not ask for a password")
	}
}
