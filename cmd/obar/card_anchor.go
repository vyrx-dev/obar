package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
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
