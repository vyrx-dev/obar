package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/network"
)

func TestWiFiMenuKeepsTheSingleCardLayout(t *testing.T) {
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
	if header.Title != "wifi" || !header.Switch || !header.SwitchOn || header.Icon != '\uf1eb' {
		t.Fatalf("header = %+v", header)
	}
	current := items[0]
	if !current.Inset || !current.Current || !current.Pinned || current.Height != 54 {
		t.Fatalf("current row = %+v", current)
	}
	if current.Label != "Home" || current.Detail != "192.168.1.8 · 5 GHz · 75%" {
		t.Fatalf("current detail = %q", current.Detail)
	}
	if current.ActionID != network.WiFiDisconnectID || current.ActionID2 != network.WiFiForgetID {
		t.Fatalf("current actions = %+v", current)
	}
	if !items[1].Spacer || items[1].Height != 8 {
		t.Fatalf("current gap = %+v", items[1])
	}
	// The current row is not repeated; rows follow directly after the gap.
	for _, item := range items[2:] {
		if item.Panel != "" || item.Section || item.StartsPanel {
			t.Fatalf("list row still uses soft-panel layout: %+v", item)
		}
		if item.ID == "/ap/home" {
			t.Fatal("the current network was repeated in the list")
		}
	}
	if len(items) != 4 {
		t.Fatalf("rows = %d: %+v", len(items), items)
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
	if items[0].ActionID2 != "" {
		t.Fatal("an unsaved current network must not offer forget")
	}
}
