package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestSetItemsGrowsSurfaceAndInputRegionToTallCard(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 360, 104)
	m.open = true
	m.height = 104
	m.surfaceW, m.surfaceH = 360, 104
	m.items = []Item{{ID: "small", Label: "small", Height: theme.GitHubTabHeight}}
	m.maxHeight = 300
	m.publishDrawStateLocked()

	items := make([]Item, 20)
	for index := range items {
		items[index] = Item{ID: "row", Label: "row", Height: theme.MenuRowHeight}
	}
	m.SetItems(Header{}, items)

	if m.height <= 104 {
		t.Fatalf("card height = %d, want a grown scrollable card", m.height)
	}
	if m.surfaceW != m.cardWidth || m.surfaceH != m.height {
		t.Fatalf("surface = %dx%d, want card %dx%d", m.surfaceW, m.surfaceH, m.cardWidth, m.height)
	}
	if m.padX.Load() != 0 || m.padY.Load() != 0 {
		t.Fatalf("surface padding = %d/%d, want 0/0", m.padX.Load(), m.padY.Load())
	}
	x, y, width, height := m.inputRectLocked()
	if x != 0 || y != 0 || width != m.cardWidth || height != m.height {
		t.Fatalf("input rect = %d,%d %dx%d, want 0,0 %dx%d", x, y, width, height, m.cardWidth, m.height)
	}

	m.handleScroll(20, 20, 1)
	if m.scroll == 0 {
		t.Fatal("scrolling the grown list did not move its offset")
	}
}

func TestSetWidthAndMaxHeightWhileOpenKeepSurfaceInSync(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 300, 120)
	m.open = true
	for index := 0; index < 20; index++ {
		m.items = append(m.items, Item{ID: "row", Label: "row", Height: theme.MenuRowHeight})
	}
	m.height = 120
	m.surfaceW, m.surfaceH = 300, 120

	m.SetWidth(244)
	if m.surfaceW != 244 || m.cardWidth != 244 {
		t.Fatalf("width resize = card %d surface %d, want 244", m.cardWidth, m.surfaceW)
	}
	m.SetMaxHeight(180)
	if m.surfaceH != m.height || m.height > 180 {
		t.Fatalf("max-height resize = surface %d height %d cap 180", m.surfaceH, m.height)
	}
	_, _, width, height := m.inputRectLocked()
	if width != m.cardWidth || height != m.height {
		t.Fatalf("input rect after resize = %dx%d, want %dx%d", width, height, m.cardWidth, m.height)
	}
}
