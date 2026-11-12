package main

import (
	"errors"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/network"
)

// TestWiFiRowsKeepSavedNetworksPromptless: a saved profile activates on click,
// so its row must not keep the card open for a password. Only a locked network
// with no compatible profile opens the prompt.
func TestWiFiRowsKeepSavedNetworksPromptless(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Networks: []network.WiFiNetwork{
			{SSID: "home", Security: "wpa2", APPath: "/ap/1", Strength: 80, Known: true, SavedPath: "/settings/1"},
			{SSID: "other", Security: "wpa2", APPath: "/ap/2", Strength: 60},
			{SSID: "cafe", Security: "open", APPath: "/ap/3", Strength: 40},
		},
	}
	_, items := wifiMenuItems(snapshot)
	byID := make(map[string]menu.Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	if row, ok := byID["/ap/1"]; !ok || row.KeepOpen {
		t.Fatalf("saved network row = %+v, want KeepOpen false", row)
	}
	if row := byID["/ap/2"]; !row.KeepOpen {
		t.Fatal("an unsaved locked network must keep the card open for the prompt")
	}
	if row := byID["/ap/3"]; row.KeepOpen {
		t.Fatal("an open network must activate without the prompt")
	}
}

// TestWiFiCurrentBlockIsPinnedNotListed: the connected network is the pinned
// block and never repeats in the list, so a click on it can only be a no-op.
func TestWiFiCurrentBlockIsPinnedNotListed(t *testing.T) {
	snapshot := network.WiFiSnapshot{
		Ready:   true,
		Enabled: true,
		Current: "home",
		Networks: []network.WiFiNetwork{
			{SSID: "home", Security: "wpa2", APPath: "/ap/1", Strength: 80, Known: true, Active: true, IP: "192.168.1.8"},
			{SSID: "other", Security: "wpa2", APPath: "/ap/2", Strength: 60},
		},
	}
	header, items := wifiMenuItems(snapshot)
	if header.Title != "wifi" || !header.Switch {
		t.Fatalf("header = %+v, want the wifi title and toggle", header)
	}
	if !items[0].Pinned || !items[0].Current || items[0].ID != "/ap/1" || items[0].Suffix != "\uf00c" {
		t.Fatalf("first row = %+v, want the pinned current block with the shared check", items[0])
	}
	activeRows := 0
	for _, item := range items {
		if item.ID == "/ap/1" && !item.Pinned {
			activeRows++
		}
	}
	if activeRows != 0 {
		t.Fatal("the current network must not repeat in the list")
	}
}

func TestWiFiActivationMessage(t *testing.T) {
	if got := wifiActivationMessage(network.ErrWrongPassword); got != "wrong password" {
		t.Fatalf("secret failure message = %q", got)
	}
	if got := wifiActivationMessage(errors.New("device gone")); got != "could not connect" {
		t.Fatalf("generic failure message = %q", got)
	}
}

// TestWiFiCurrentBlockOffersForgetOnlyWhenSaved: the current block always has
// the power action and gains the trash action only with a stored profile.
func TestWiFiCurrentBlockOffersForgetOnlyWhenSaved(t *testing.T) {
	saved := network.WiFiSnapshot{
		Ready: true, Enabled: true,
		Networks: []network.WiFiNetwork{{
			SSID: "home", Security: "wpa2", APPath: "/ap/1", Strength: 80,
			Known: true, Active: true, SavedPath: "/settings/1",
		}},
	}
	_, items := wifiMenuItems(saved)
	if items[0].ActionID != network.WiFiDisconnectID || items[0].ActionIcon != '\uf011' {
		t.Fatalf("disconnect action = %+v", items[0])
	}
	if items[0].ActionID2 != network.WiFiForgetID || items[0].ActionIcon2 != network.WiFiForgetIcon {
		t.Fatalf("forget action = %+v, want the trash icon", items[0])
	}

	unsaved := network.WiFiSnapshot{
		Ready: true, Enabled: true,
		Networks: []network.WiFiNetwork{{
			SSID: "home", Security: "wpa2", APPath: "/ap/1", Strength: 80, Active: true,
		}},
	}
	_, items = wifiMenuItems(unsaved)
	if items[0].ActionID2 != "" || items[0].ActionIcon2 != 0 {
		t.Fatalf("forget offered without a saved profile: %+v", items[0])
	}
}
