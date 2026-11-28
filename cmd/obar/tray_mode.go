package main

import (
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

// trayDrawer selects the session tray mode shared by every output. Normal is
// the icon row; drawer is the chevron with hover-expanded icons. Neither mode
// persists or runs a timer, and the tray never moves between modes.
var trayDrawer bool

// toggleTrayMode flips the shared mode and returns the new value.
func toggleTrayMode() bool {
	trayDrawer = !trayDrawer
	return trayDrawer
}

// trayPressAction is what a press inside the tray group does.
type trayPressAction int

const (
	trayPressNone trayPressAction = iota
	trayPressActivate
	trayPressMenu
	trayPressToggleMode
)

// trayPressActionFor keeps the tray's press rules in one place. Middle always
// toggles the mode, on the chevron or on an icon, and never activates or calls
// SecondaryActivate. Left and right only act on a drawn icon; a drawer chevron
// has no item and is therefore inert on both.
func trayPressActionFor(button uint32, target tray.Target, itemFound bool) trayPressAction {
	if button == wl.BtnMiddle {
		return trayPressToggleMode
	}
	if !itemFound {
		return trayPressNone
	}
	switch button {
	case wl.BtnLeft:
		if target.ItemIsMenu {
			return trayPressMenu
		}
		return trayPressActivate
	case wl.BtnRight:
		return trayPressMenu
	}
	return trayPressNone
}
