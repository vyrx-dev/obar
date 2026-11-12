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
		{ID: "current", Label: "Airtel_vish_0449", Height: theme.MenuDetailRowHeight, Inset: true, Pinned: true},
		{ID: "networks", Label: "networks", Section: true},
	}
	for index := 0; index < rows; index++ {
		items = append(items, Item{ID: "row", Label: "network", Height: theme.MenuRowHeight})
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

	// The Wi-Fi-shaped card overflows seven 36 px rows at its 404 px cap.
	wifi := wifiItems(7)
	if !scrollIndicatorVisible(Header{Title: "wifi"}, wifi, theme.WifiMenuMaxHeight, true, false) {
		t.Fatal("seven Wi-Fi rows at the 404 px cap did not report an overflow")
	}
	// A short Wi-Fi list fits, so the same card shows nothing.
	short := wifiItems(3)
	total := cardHeight(Header{Title: "wifi"}, short)
	if scrollIndicatorVisible(Header{Title: "wifi"}, short, total, true, false) {
		t.Fatalf("a three-row Wi-Fi list reported an overflow at %d px", total)
	}
}

func TestScrollIndicatorWaitsForTheSettledCard(t *testing.T) {
	items := wifiItems(6)
	// A card that is still sliding in is measured at a partial height and must
	// not draw the indicator.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.MenuRowHeight, false, false) {
		t.Fatal("indicator drawn during the open motion")
	}
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, false, false) {
		t.Fatal("indicator drawn mid-slide with the settled height")
	}
	// The password prompt covers the list; no indicator behind it.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, true, true) {
		t.Fatal("indicator drawn under the password prompt")
	}
}
