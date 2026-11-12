package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/network"
)

func TestWiFiMenuUsesTwoSoftPanels(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Home", Active: true, IP: "192.168.1.8", Frequency: 5180, Strength: 75, SavedPath: "/profile/home", APPath: "/ap/home"},
			{SSID: "Saved", Known: true, SavedPath: "/profile/saved", Frequency: 2412, Strength: 60, APPath: "/ap/saved"},
			{SSID: "Open", Frequency: 2412, Strength: 50, APPath: "/ap/open"},
		},
	}
	header, items := wifiMenuItems(snapshot)
	if header.Title != "" {
		t.Fatalf("header = %+v, want no card header", header)
	}
	current := items[1]
	if !current.Inset || !current.Current || current.Panel != "wifi-current" {
		t.Fatalf("current row = %+v", current)
	}
	if current.Suffix != "\uf00c" || current.ActionID != network.WiFiDisconnectID ||
		current.ActionID2 != network.WiFiForgetID || current.ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("current actions = %+v", current)
	}
	if !items[0].StartsPanel || items[0].Panel != "wifi-current" || items[0].PanelHeight <= 0 {
		t.Fatalf("current panel = %+v", items[0])
	}
	if !items[3].Spacer {
		t.Fatalf("panel gap = %+v", items[3])
	}
	list := items[4]
	if !list.StartsPanel || list.Panel != "wifi-list" || list.PanelHeight <= 0 {
		t.Fatalf("list panel = %+v", list)
	}
	title := items[5]
	if !title.TitleRow || title.Label != "wifi" || title.ActionID != network.WiFiToggleID ||
		!title.ToggleOn || title.Panel != "wifi-list" {
		t.Fatalf("list title row = %+v", title)
	}
	// Saved/available labels, saved network under saved and open under available.
	var labels []string
	var rows []string
	for _, item := range items[3:] {
		if item.Section {
			labels = append(labels, item.Label)
		}
		if item.ID == "/ap/saved" || item.ID == "/ap/open" || item.ID == "/ap/home" {
			rows = append(rows, item.ID)
		}
	}
	if len(labels) != 2 || labels[0] != "saved" || labels[1] != "available" {
		t.Fatalf("sections = %v", labels)
	}
	if len(rows) != 2 { // the current network is never repeated in the list
		t.Fatalf("list rows = %v", rows)
	}
	for _, item := range items[4:] {
		if item.ID == "/ap/home" {
			t.Fatal("the current network was repeated in the list")
		}
	}
	if items[len(items)-1].Height != 10 {
		t.Fatalf("list bottom pad = %+v", items[len(items)-1])
	}
}

func TestWiFiForgetOnlyForSavedProfile(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Open", Active: true, APPath: "/ap/open"},
		},
	}
	_, items := wifiMenuItems(snapshot)
	if items[1].ActionID2 != "" {
		t.Fatal("an unsaved current network must not offer forget")
	}
}

func TestWiFiMenuSectionRowsStayScrollable(t *testing.T) {
	// Section labels must not pin the list; only the current panel is pinned.
	snapshot := network.WiFiSnapshot{
		Ready: true,
		Networks: []network.WiFiNetwork{
			{SSID: "Home", Active: true, APPath: "/ap/home"},
			{SSID: "A", Frequency: 2412, APPath: "/ap/a"},
			{SSID: "B", Frequency: 2412, APPath: "/ap/b"},
		},
	}
	_, items := wifiMenuItems(snapshot)
	for index, item := range items {
		if item.Section && item.Pinned {
			t.Fatalf("section %d is pinned", index)
		}
	}
	_ = menu.Item{}
}
