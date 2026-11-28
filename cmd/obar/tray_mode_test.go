package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestTrayMiddleTogglesModeOnTheChevronOrAnIcon(t *testing.T) {
	item := tray.Target{Service: "item", Path: "/StatusNotifierItem"}
	for _, found := range []bool{true, false} {
		if got := trayPressActionFor(wl.BtnMiddle, item, found); got != trayPressToggleMode {
			t.Fatalf("middle press (item found=%v) = %d, want mode toggle", found, got)
		}
	}
}

func TestTrayMiddleNeverActivateOrSecondary(t *testing.T) {
	item := tray.Target{Service: "item", Path: "/StatusNotifierItem"}
	if got := trayPressActionFor(wl.BtnMiddle, item, true); got == trayPressActivate || got == trayPressMenu {
		t.Fatalf("middle press = %d, want no item action", got)
	}
}

func TestTrayIconPressesKeepActivateAndMenu(t *testing.T) {
	item := tray.Target{Service: "item", Path: "/StatusNotifierItem"}
	if got := trayPressActionFor(wl.BtnLeft, item, true); got != trayPressActivate {
		t.Fatalf("left on item = %d, want activate", got)
	}
	if got := trayPressActionFor(wl.BtnRight, item, true); got != trayPressMenu {
		t.Fatalf("right on item = %d, want menu", got)
	}
	menuItem := tray.Target{Service: "item", Path: "/StatusNotifierItem", ItemIsMenu: true}
	if got := trayPressActionFor(wl.BtnLeft, menuItem, true); got != trayPressMenu {
		t.Fatalf("left on ItemIsMenu = %d, want menu", got)
	}
	if got := trayPressActionFor(wl.BtnLeft, item, false); got != trayPressNone {
		t.Fatalf("left on the chevron = %d, want none", got)
	}
	if got := trayPressActionFor(wl.BtnRight, item, false); got != trayPressNone {
		t.Fatalf("right on the chevron = %d, want none", got)
	}
}

func TestToggleTrayModeFlipsTheSharedState(t *testing.T) {
	previous := trayDrawer
	t.Cleanup(func() { trayDrawer = previous })
	trayDrawer = false
	if !toggleTrayMode() || !trayDrawer {
		t.Fatal("first toggle did not enter drawer mode")
	}
	if toggleTrayMode() || trayDrawer {
		t.Fatal("second toggle did not return to normal mode")
	}
}
