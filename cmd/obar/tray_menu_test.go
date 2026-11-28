package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/tray"
)

func TestTrayMenuRowsMapProtocolState(t *testing.T) {
	nodes := []tray.MenuItem{
		{ID: 15, Label: "Open app", Enabled: true, Visible: true},
		{ID: 16, Label: "CMF", Enabled: true, Visible: true, Submenu: true},
		{ID: 17, Label: "Battery", Enabled: true, ToggleType: "checkmark", ToggleState: 1},
		{ID: 18, Enabled: true, Separator: true},
		{ID: 19, Label: "LTE", Enabled: true, ToggleType: "radio", ToggleState: 2},
		{ID: 20, Label: "run command", Enabled: false},
	}

	rows := trayMenuRows(nodes, true, false)
	if len(rows) != len(nodes)+1 {
		t.Fatalf("rows = %d, want %d", len(rows), len(nodes)+1)
	}
	if rows[0].ID != trayMenuBackID || !rows[0].KeepOpen || rows[0].Label != "‹ Back" {
		t.Fatalf("back row = %+v", rows[0])
	}
	open, submenu, check, separator, radio, disabled := rows[1], rows[2], rows[3], rows[4], rows[5], rows[6]
	if open.ID != "15" || open.Label != "Open app" || !open.KeepOpen || open.Submenu {
		t.Fatalf("action row = %+v", open)
	}
	if !submenu.Submenu || !submenu.KeepOpen {
		t.Fatalf("submenu row = %+v", submenu)
	}
	if !check.Check || !check.ToggleOn || check.Radio || check.Indeterminate {
		t.Fatalf("check row = %+v", check)
	}
	if !separator.Separator || separator.Label != "" {
		t.Fatalf("separator row = %+v", separator)
	}
	if !radio.Radio || !radio.Indeterminate || radio.ToggleOn {
		t.Fatalf("radio row = %+v", radio)
	}
	if disabled.Disabled != true {
		t.Fatalf("disabled row = %+v", disabled)
	}

	root := trayMenuRows(nodes[:1], false, false)
	if len(root) != 1 || root[0].ID == trayMenuBackID {
		t.Fatalf("top-level rows = %+v", root)
	}
}

func TestTrayMenuRowsEmptyRoot(t *testing.T) {
	if rows := trayMenuRows(nil, false, false); len(rows) != 0 {
		t.Fatalf("empty root rows = %+v", rows)
	}
	if rows := trayMenuRows(nil, true, false); len(rows) != 2 || rows[0].ID != trayMenuBackID || rows[1].ID != "menu:empty" {
		t.Fatalf("empty submenu rows = %+v", rows)
	}
}

func TestTrayMenuRowsMakeLazyStateExplicit(t *testing.T) {
	loading := trayMenuRows(nil, true, true)
	if len(loading) != 2 || loading[0].ID != trayMenuBackID {
		t.Fatalf("loading rows = %+v", loading)
	}
	if loading[1].Label != "loading…" || !loading[1].Disabled {
		t.Fatalf("loading row = %+v", loading[1])
	}

	empty := trayMenuRows(nil, true, false)
	if len(empty) != 2 || empty[1].Label != "no items" || !empty[1].Disabled {
		t.Fatalf("empty submenu rows = %+v", empty)
	}

	if rows := trayMenuRows(nil, false, true); len(rows) != 0 {
		t.Fatalf("empty root rows = %+v", rows)
	}
}

func TestOnlyDismissedCardIncludesTheTrayCard(t *testing.T) {
	if onlyDismissedCard(false, false, false, false, false, false, false, false, false, false) {
		t.Fatal("no open card must arm the drag")
	}
	for _, test := range []struct {
		battery, wifi, tray, volume, media, calendar bool
	}{
		{true, false, false, false, false, false},
		{false, true, false, false, false, false},
		{false, false, true, false, false, false},
		{false, false, false, true, false, false},
		{false, false, false, false, true, false},
		{false, false, false, false, false, true},
		{true, true, true, true, true, true},
	} {
		if !onlyDismissedCard(test.battery, test.wifi, test.tray, test.volume, test.media, false, test.calendar, false, false, false) {
			t.Fatalf("open card not consumed: %+v", test)
		}
	}
	if !onlyDismissedCard(false, false, false, false, false, false, false, true, false, false) {
		t.Fatal("the open AI card did not consume the dismissing press")
	}
	if !onlyDismissedCard(false, false, false, false, false, false, false, false, true, false) {
		t.Fatal("the open layout editor did not consume the dismissing press")
	}
	if !onlyDismissedCard(false, false, false, false, false, false, false, false, false, true) {
		t.Fatal("the open wallpaper picker did not consume the dismissing press")
	}
}
