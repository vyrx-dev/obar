package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

// cardAnchor maps a module's layout section to the side its card settles by.
// The module's own position inside the section does not move the card.
func cardAnchor(section settings.Section) menu.Anchor {
	switch section {
	case settings.SectionLeft:
		return menu.AnchorLeft
	case settings.SectionCenter:
		return menu.AnchorCenter
	default:
		return menu.AnchorRight
	}
}

// moduleCardAnchor returns the anchor for a module's card from the bar's
// current layout, so a card opened after a layout change uses the new section.
func moduleCardAnchor(b *bar.Bar, id bar.ModuleID) menu.Anchor {
	return cardAnchor(b.SectionOf(id))
}

// trayCardLeft is the tray card's left edge for a clicked icon. The tray is
// the one card that rides its item instead of the layout section: its right
// edge lands on the icon's right edge and the card extends left over the
// group, clamped to the output by the menu.
func trayCardLeft(iconRight int32) int32 {
	return iconRight - theme.TrayMenuWidth
}

// trayCardAnchorLeft turns an icon's physical right edge into the card's
// logical left edge. It never consults the tray's layout section.
func trayCardAnchorLeft(iconRight, scale int32) int32 {
	if scale <= 0 {
		scale = 1
	}
	return trayCardLeft(iconRight / scale)
}
