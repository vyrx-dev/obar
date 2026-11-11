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

	rows := trayMenuRows(nodes, true)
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

	root := trayMenuRows(nodes[:1], false)
	if len(root) != 1 || root[0].ID == trayMenuBackID {
		t.Fatalf("top-level rows = %+v", root)
	}
}

func TestTrayMenuRowsEmptyRoot(t *testing.T) {
	if rows := trayMenuRows(nil, false); len(rows) != 0 {
		t.Fatalf("empty root rows = %+v", rows)
	}
	if rows := trayMenuRows(nil, true); len(rows) != 1 || rows[0].ID != trayMenuBackID {
		t.Fatalf("empty submenu rows = %+v", rows)
	}
}
