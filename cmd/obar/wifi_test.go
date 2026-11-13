package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/network"
	"github.com/vyrx-dev/obar/internal/theme"
)

func wifiSnapshotFixture() network.WiFiSnapshot {
	return network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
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
	header, items := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom)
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
	current := items[2]
	if current.Panel != wifiCurrentPanel || !current.Pinned || current.Inset || current.Current {
		t.Fatalf("current row = %+v, want a plain panel row with no highlight", current)
	}
	if current.Label != "Home" || current.Detail != "192.168.1.8 · 5 GHz · 75%" ||
		current.Suffix != "\uf00c" {
		t.Fatalf("current row content = %+v", current)
	}
	if current.ActionID != network.WiFiDisconnectID || current.ActionIcon != '\uf011' ||
		current.ActionID2 != network.WiFiForgetID || current.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("current actions = %+v", current)
	}
	if want := current.Height + 2*theme.MenuPanelPadY; currentTop.PanelHeight != want {
		t.Fatalf("current box height = %d, want %d", currentTop.PanelHeight, want)
	}
	if bottom := items[3]; bottom.Panel != wifiCurrentPanel || !bottom.Pinned || bottom.Height != theme.MenuPanelPadY {
		t.Fatalf("current box bottom = %+v", bottom)
	}
	if gap := items[4]; !gap.Spacer || !gap.Pinned || gap.Height != theme.MenuPanelGap || gap.Panel != "" {
		t.Fatalf("box gap = %+v, want a %d px gap", gap, theme.MenuPanelGap)
	}

	listTop := items[5]
	if !listTop.StartsPanel || listTop.Panel != wifiListPanel || !listTop.Pinned || listTop.Height != theme.MenuPanelPadY {
		t.Fatalf("list box top = %+v", listTop)
	}
	title := items[6]
	if !title.TitleRow || title.Label != "wifi" || title.Icon != '\uf1eb' ||
		title.ActionID != network.WiFiToggleID || !title.ToggleOn ||
		title.Panel != wifiListPanel || !title.Pinned {
		t.Fatalf("list title row = %+v", title)
	}
	if labels := wifiSectionLabels(items); len(labels) != 2 || labels[0] != "saved" || labels[1] != "available" {
		t.Fatalf("sections = %v, want saved then available", labels)
	}
	savedIndex := wifiItemIndex(items, "/ap/saved")
	availableIndex := wifiItemIndex(items, "/ap/open")
	if savedIndex < 0 || availableIndex < 0 || savedIndex > availableIndex {
		t.Fatalf("saved row %d and available row %d are out of order", savedIndex, availableIndex)
	}
	if wifiItemIndex(items[5:], "/ap/home") >= 0 {
		t.Fatal("the current network was repeated in the list")
	}
	for _, index := range []int{savedIndex, availableIndex} {
		row := items[index]
		if row.Panel != wifiListPanel || row.Trailing == "" || row.Height != 42 {
			t.Fatalf("list row = %+v", row)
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
	for _, item := range items[5 : listBottom+1] {
		panelHeight += item.Height
	}
	if listTop.PanelHeight != panelHeight {
		t.Fatalf("list box height = %d, want %d", listTop.PanelHeight, panelHeight)
	}
	if listBottom != len(items)-1 {
		t.Fatalf("bottom bar list box should end the item list, got %+v", items[listBottom+1:])
	}
}

func TestWiFiContentInsetFollowsTheBarSide(t *testing.T) {
	// The card keeps its 10 px bar-side band through SetBarInset (set by the
	// opener); the item builder adds only the 8 px screen-facing inset, so the
	// band is never padded twice and a capped list still reserves it.
	screen := theme.MenuScreenSideInset - theme.MenuBorderWidth

	_, bottomItems := wifiMenuItems(wifiSnapshotFixture(), theme.BarBottom)
	if top := bottomItems[0]; !top.Spacer || !top.Pinned || top.Height != screen || top.Panel != "" {
		t.Fatalf("bottom bar screen inset = %+v, want %d px", top, screen)
	}
	if last := bottomItems[len(bottomItems)-1]; last.ID != "wifi:list:bottom" {
		t.Fatalf("bottom bar gained a second bar-side spacer: %+v", last)
	}

	_, topItems := wifiMenuItems(wifiSnapshotFixture(), theme.BarTop)
	if first := topItems[0]; first.ID != "wifi:current:top" {
		t.Fatalf("top bar gained a second bar-side spacer: %+v", first)
	}
	if bottom := topItems[len(topItems)-1]; !bottom.Spacer || bottom.Pinned ||
		bottom.Height != theme.MenuScreenSideInset || bottom.Panel != "" {
		t.Fatalf("top bar screen inset = %+v, want %d px", bottom, theme.MenuScreenSideInset)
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
		Ready: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Saved", SavedPath: "/profile/saved", APPath: "/ap/saved"},
		},
	}
	_, items := wifiMenuItems(savedOnly, theme.BarBottom)
	if labels := wifiSectionLabels(items); len(labels) != 1 || labels[0] != "saved" {
		t.Fatalf("saved-only sections = %v, want just saved", labels)
	}
	if wifiItemIndex(items, "empty") >= 0 {
		t.Fatal("a saved-only list must not claim there are no networks")
	}

	empty := network.WiFiSnapshot{Ready: true, Enabled: true}
	_, items = wifiMenuItems(empty, theme.BarBottom)
	if labels := wifiSectionLabels(items); len(labels) != 1 || labels[0] != "available" {
		t.Fatalf("empty sections = %v, want just available", labels)
	}
	if wifiItemIndex(items, "empty") < 0 {
		t.Fatal("an empty scan lost its placeholder row")
	}
}

func TestWiFiForgetOnlyForSavedProfile(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Open", Active: true, APPath: "/ap/open"},
		},
	}
	_, items := wifiMenuItems(snapshot, theme.BarBottom)
	if items[2].ActionID2 != "" {
		t.Fatal("an unsaved current network must not offer forget")
	}
}
