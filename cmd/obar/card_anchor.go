package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

// cardAnchorBar is the part of a bar the card openers read. Keeping it an
// interface lets the horizontal and vertical anchor decisions be tested
// without a Wayland surface; *bar.Bar satisfies it.
type cardAnchorBar interface {
	Placement() theme.BarPlacement
	SectionOf(id bar.ModuleID) settings.Section
	ModuleMidpoint(id bar.ModuleID) (int32, bool)
	Scale() int32
}

// cardAnchorMenu is the part of a menu the card openers set; *menu.Menu
// satisfies it.
type cardAnchorMenu interface {
	SetAnchor(anchor menu.Anchor)
	SetAnchorPoint(y int32)
	SetAnchorAt(left int32)
}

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
func moduleCardAnchor(b cardAnchorBar, id bar.ModuleID) menu.Anchor {
	return cardAnchor(b.SectionOf(id))
}

// applyModuleCardAnchor points one module's card at its lane, and on a vertical
// bar at the module's drawn midpoint instead. SetAnchor always clears a stale
// point first, so an undrawn module (for example `--menu <name>` for a module
// the layout hides) keeps the lane fallback.
func applyModuleCardAnchor(m cardAnchorMenu, b cardAnchorBar, id bar.ModuleID) {
	m.SetAnchor(moduleCardAnchor(b, id))
	if !b.Placement().Position.Vertical() {
		return
	}
	if mid, ok := b.ModuleMidpoint(id); ok {
		m.SetAnchorPoint(mid)
	}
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

// trayIconMidpointLogical turns a tray icon's physical primary-axis bounds into
// its logical midpoint. On a vertical bar those bounds are the icon's Y span.
func trayIconMidpointLogical(iconLeft, iconRight, scale int32) int32 {
	if scale <= 0 {
		scale = 1
	}
	if iconRight <= iconLeft {
		return iconLeft / scale
	}
	return int32((int64(iconLeft) + int64(iconRight)) / (2 * int64(scale)))
}

// applyTrayCardAnchor anchors a tray card on the clicked icon. A horizontal bar
// keeps the icon's right edge as the card's left edge; a vertical bar centres
// the card on the icon's midpoint, falling back to the tray lane when the icon
// bounds are unknown.
func applyTrayCardAnchor(m cardAnchorMenu, b cardAnchorBar, iconLeft, iconRight int32) {
	if !b.Placement().Position.Vertical() {
		m.SetAnchorAt(trayCardAnchorLeft(iconRight, b.Scale()))
		return
	}
	m.SetAnchor(moduleCardAnchor(b, bar.ModuleTray))
	if iconRight > iconLeft {
		m.SetAnchorPoint(trayIconMidpointLogical(iconLeft, iconRight, b.Scale()))
	}
}
