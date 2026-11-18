package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// shortBatteryItems is the battery card: three 34 px power-profile rows and no
// header. The card fits them, so it must never show a scrollbar.
func shortBatteryItems() []Item {
	return []Item{
		{ID: "performance", Label: "performance", Height: 34},
		{ID: "balanced", Label: "balanced", Height: 34},
		{ID: "power-saver", Label: "power-saver", Height: 34},
	}
}

// wifiItems is shaped like the Wi-Fi card: a titled header, a pinned current
// block and a section label before the scrollable list.
func wifiItems(rows int) []Item {
	items := []Item{
		{ID: "current", Label: "Airtel_vish_0449", Height: 54, Inset: true, Pinned: true},
		{ID: "networks", Label: "networks", Section: true},
	}
	for index := 0; index < rows; index++ {
		items = append(items, Item{ID: "row", Label: "network", Height: 42})
	}
	return items
}

func TestScrollIndicatorHiddenWhenContentFits(t *testing.T) {
	items := shortBatteryItems()
	height := cardHeight(Header{}, items)
	if scrollIndicatorVisible(Header{}, items, height, true, false) {
		t.Fatalf("short card reported an overflow at %d px", height)
	}

	// A volume main page or a device picker that fits is also silent, and so
	// is a row list that fills the card exactly.
	exact := make([]Item, 4)
	for index := range exact {
		exact[index] = Item{ID: "row"}
	}
	if scrollIndicatorVisible(Header{}, exact, cardHeight(Header{}, exact), true, false) {
		t.Fatal("an exactly filled card reported an overflow")
	}
}

func TestScrollIndicatorShownWhenContentOverflows(t *testing.T) {
	items := make([]Item, 5)
	for index := range items {
		items[index] = Item{ID: "row"}
	}
	fits := cardHeight(Header{}, items[:4])
	if !scrollIndicatorVisible(Header{}, items, fits, true, false) {
		t.Fatal("one row past the card did not report an overflow")
	}

	// The Wi-Fi-shaped card overflows six 42 px rows at its 372 px cap.
	wifi := wifiItems(6)
	if !scrollIndicatorVisible(Header{Title: "wifi"}, wifi, theme.WifiMenuMaxHeight, true, false) {
		t.Fatal("six Wi-Fi rows at the 372 px cap did not report an overflow")
	}
	// A short Wi-Fi list fits, so the same card shows nothing.
	short := wifiItems(3)
	total := cardHeight(Header{Title: "wifi"}, short)
	if scrollIndicatorVisible(Header{Title: "wifi"}, short, total, true, false) {
		t.Fatalf("a three-row Wi-Fi list reported an overflow at %d px", total)
	}
}

// TestRevealRowBringsAnInlineStripBackIntoTheList: opening a row near the
// bottom scrolls the body just enough to show the strip, without moving a row
// that already fits.
func TestRevealRowBringsAnInlineStripBackIntoTheList(t *testing.T) {
	items := make([]Item, 0, 9)
	for index := 0; index < 8; index++ {
		items = append(items, Item{ID: "row", Height: 42})
	}
	items = append(items, Item{ID: "actions", Height: 32, RowActions: true})
	m := &Menu{open: true, maxHeight: 150, scale: 1, items: items}
	m.height = m.clampedCardHeightLocked(Header{}, items)

	m.RevealRow("actions")
	visible := bodyVisibleCount(Header{}, items, m.height)
	body := int32(len(items) - 1)
	if want := body - visible + 1; m.scroll != want {
		t.Fatalf("scroll = %d, want %d", m.scroll, want)
	}

	// Already visible: a second call must not move the list.
	before := m.scroll
	m.RevealRow("actions")
	if m.scroll != before {
		t.Fatalf("a visible row scrolled the list from %d to %d", before, m.scroll)
	}
}

func TestScrollIndicatorWaitsForTheSettledCard(t *testing.T) {
	items := wifiItems(6)
	// A card still sliding in is measured shorter than its settled size and
	// must not draw the indicator.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, 40, false, false) {
		t.Fatal("indicator drawn during the open slide")
	}
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, false, false) {
		t.Fatal("indicator drawn mid-morph with the settled height")
	}
	// The password prompt covers the list; no indicator behind it.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, true, true) {
		t.Fatal("indicator drawn under the password prompt")
	}
}

// TestScrollableCardEndsAtItsLastFullRow: a capped card shrinks to a whole
// number of rows, so the last fully visible row is flush with the bottom and
// no dead band is left for the scroll indicator to hide in.
func TestScrollableCardEndsAtItsLastFullRow(t *testing.T) {
	header := Header{Title: "wifi"}
	items := wifiItems(20)
	m := &Menu{maxHeight: theme.WifiMenuMaxHeight}
	height := m.clampedCardHeightLocked(header, items)
	if height > theme.WifiMenuMaxHeight {
		t.Fatalf("height = %d, want <= %d", height, theme.WifiMenuMaxHeight)
	}
	prefix := int(pinnedCount(items))
	visible := bodyVisibleCount(header, items, height)
	if visible <= 0 || prefix+int(visible) >= len(items) {
		t.Fatalf("visible body rows = %d, want a non-empty clipped list", visible)
	}
	want := cardHeight(header, items[:prefix+int(visible)])
	if height != want {
		t.Fatalf("height = %d, want the last full row at %d", height, want)
	}
	next := itemHeight(items[prefix+int(visible)])
	if height+next <= theme.WifiMenuMaxHeight {
		t.Fatalf("height = %d leaves room for another %d px row", height, next)
	}
}
