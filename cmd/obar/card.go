package main

import "github.com/vyrx-dev/obar/internal/menu"

// pinned keeps a row in the card's fixed prefix. The grouped cards pin their
// boxes and titles, so only the list body scrolls.
func pinned(item menu.Item) menu.Item {
	item.Pinned = true
	return item
}

// spacer is a gap row with no drawing of its own.
func spacer(id string, height int32) menu.Item {
	return menu.Item{ID: id, Spacer: true, Height: height}
}
