package menu

import (
	"math"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func currentPanelItems() []Item {
	row := Item{
		ID: "current", Label: "Home", Detail: "192.168.1.8 · 5 GHz · 75%",
		Suffix: "\uf00c", Height: 56, Panel: "wifi-current",
		ActionID: "disconnect", ActionIcon: '\uf011',
		ActionID2: "forget", ActionIcon2: '\uf1f8',
	}
	return []Item{
		{ID: "current:top", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-current", StartsPanel: true,
			PanelHeight: 2*theme.MenuPanelPadY + row.Height},
		row,
		{ID: "current:bottom", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-current"},
	}
}

// TestPanelRowHasNoPersistentHighlight: the current connection is a plain
// #202020 box row. The check suffix is the only marker; no #333 fill and no
// 2 px inset bar survive.
func TestPanelRowHasNoPersistentHighlight(t *testing.T) {
	items := currentPanelItems()
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		height := cardHeight(Header{}, items)
		m := slideTestMenu(t, position, 460, height)
		m.header = Header{}
		m.items = items
		m.height = height
		m.hover = -1
		m.publishDrawStateLocked()
		canvas := drawSlideTest(m, 460, height)

		rowY := theme.MenuBorderWidth + theme.MenuPanelPadY + 30
		if got := redAt(canvas, 200, rowY); got != theme.MenuPanelBackground.R {
			t.Fatalf("%v current row = %#x, want the #202020 panel", position, got)
		}
		if got := redAt(canvas, 10, rowY); got != theme.MenuPanelBackground.R {
			t.Fatalf("%v panel left edge = %#x, want #202020", position, got)
		}
		if got := redAt(canvas, 4, rowY); got != theme.MenuBackground.R {
			t.Fatalf("%v card beside the panel = %#x, want #121212", position, got)
		}
		if got := redAt(canvas, 2, rowY); got == theme.MenuForeground.R {
			t.Fatalf("%v current row still draws the inset bar", position)
		}

		m.hover = 1
		m.publishDrawStateLocked()
		canvas = drawSlideTest(m, 460, height)
		if got := redAt(canvas, 200, rowY); got != theme.MenuHoverBackground.R {
			t.Fatalf("%v hovered panel row = %#x, want #242424", position, got)
		}
	}
}

// TestCappedPanelStopsAtTheBarSideBand: a scrolling box must not paint over
// the clear 10 px band on the card's bar-attached edge.
func TestCappedPanelStopsAtTheBarSideBand(t *testing.T) {
	items := []Item{
		{ID: "list:top", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list",
			StartsPanel: true, PanelHeight: 1000, Pinned: true},
		{ID: "title", Label: "wifi", TitleRow: true, Height: 28, Panel: "wifi-list", Pinned: true},
	}
	for index := 0; index < 10; index++ {
		items = append(items, Item{ID: "net", Label: "network", Height: 42, Panel: "wifi-list"})
	}
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := slideTestMenu(t, position, 460, 400)
		m.header = Header{}
		m.items = items
		m.maxHeight = 200
		m.SetBarInset(theme.MenuBarSideInset)
		m.height = m.clampedCardHeightLocked(Header{}, items)
		m.progress.Store(1000)
		m.publishDrawStateLocked()
		canvas := drawSlideTest(m, 460, 400)

		card := m.cardRectLocked()
		bandTop, bandBottom := card.y, card.y+theme.MenuBarSideInset
		if position == theme.BarBottom {
			bandTop, bandBottom = card.y+card.h-theme.MenuBarSideInset, card.y+card.h
		}
		for y := bandTop; y < bandBottom; y++ {
			if got := redAt(canvas, 200, y); got != theme.MenuBackground.R {
				t.Fatalf("%v panel painted the bar-side band at y=%d: %#x", position, y, got)
			}
		}
	}
}

// TestTitleRowSwitchRoutesTheToggle: the list box's glyph/toggle title is a
// row, not the card header, and a disabled title ignores the press.
func TestTitleRowSwitchRoutesTheToggle(t *testing.T) {
	items := []Item{
		{ID: "list:top", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list", StartsPanel: true,
			PanelHeight: theme.MenuPanelPadY + 28 + theme.MenuPanelPadY},
		{ID: "title", Label: "wifi", Icon: '\uf1eb', TitleRow: true, ToggleOn: true,
			ActionID: "wifi:toggle", Height: 28, Panel: "wifi-list"},
		{ID: "list:bottom", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list"},
	}
	height := cardHeight(Header{}, items)
	m := slideTestMenu(t, theme.BarBottom, 460, height)
	m.header = Header{}
	m.items = items
	m.height = height
	m.publishDrawStateLocked()

	switchX := func() int32 {
		_, _, x := m.titleRowLayout(items[1], m.cardWidth)
		return x
	}()
	card := m.cardRectLocked()
	switchY := m.contentTopLocked() + theme.MenuPanelPadY + (28-titleSwitchHeight)/2
	item, ok := m.itemAtLocked(card.x+switchX+titleSwitchWidth/2, card.y+switchY+titleSwitchHeight/2)
	if !ok || item.ID != "wifi:toggle" || !item.KeepOpen {
		t.Fatalf("title switch = %+v ok=%v, want the toggle", item, ok)
	}

	m.items[1].Disabled = true
	m.publishDrawStateLocked()
	if _, ok := m.itemAtLocked(card.x+switchX+titleSwitchWidth/2, card.y+switchY+titleSwitchHeight/2); ok {
		t.Fatal("a disabled title switch still routed a press")
	}
}

// TestTitleRowSwitchSitsOnTheRightEdge: the header keeps the glyph and the
// label on the left, parks the capsule on the right edge and leaves the wider
// gap after the glyph. The label is fitted to the room that is left.
func TestTitleRowSwitchSitsOnTheRightEdge(t *testing.T) {
	items := []Item{
		{ID: "list:top", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list", StartsPanel: true,
			PanelHeight: theme.MenuPanelPadY + 28 + theme.MenuPanelPadY},
		{ID: "title", Label: "wifi", Icon: '\uf1eb', TitleRow: true, ToggleOn: true,
			ActionID: "wifi:toggle", Height: 28, Panel: "wifi-list"},
		{ID: "list:bottom", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list"},
	}
	height := cardHeight(Header{}, items)
	m := slideTestMenu(t, theme.BarBottom, 460, height)
	m.header = Header{}
	m.items = items
	m.height = height
	m.publishDrawStateLocked()

	title := items[1]
	labelX, _, switchX := m.titleRowLayout(title, m.cardWidth)
	if want := m.cardWidth - theme.MenuTextIndent - titleSwitchWidth; switchX != want {
		t.Fatalf("switch x = %d, want the right edge at %d", switchX, want)
	}
	iconWidth := int32(math.Round(float64(m.faces.MeasureString(string(title.Icon))) / float64(m.scale)))
	if want := theme.MenuTextIndent + iconWidth + titleIconGap; labelX != want {
		t.Fatalf("label x = %d, want %d (glyph gap %d)", labelX, want, titleIconGap)
	}
	if titleIconGap <= titleSwitchGap {
		t.Fatalf("glyph gap = %d, want more than the %d px label gap", titleIconGap, titleSwitchGap)
	}
}

// TestFixedTrailingColumn pins the Wi-Fi value column: the column width is
// fixed, its value is right-aligned and the lock is placed on the column's left
// edge, so neither moves with the label or the number of digits.
func TestFixedTrailingColumn(t *testing.T) {
	short := Item{Trailing: "8%", TrailingLock: true, TrailingColumn: 56}
	long := Item{Trailing: "100%", TrailingLock: true, TrailingColumn: 56}
	if got, want := trailingColumnWidth(short), int32(56); got != want {
		t.Fatalf("short column = %d, want %d", got, want)
	}
	if got, want := trailingColumnWidth(long), int32(56); got != want {
		t.Fatalf("long column = %d, want %d", got, want)
	}
	if left, right := trailingLockPosition(short, 444, 1), trailingLockPosition(long, 444, 1); left != right || left != 388 {
		t.Fatalf("lock columns moved: %d vs %d", left, right)
	}
	if got := trailingLockPosition(short, 444, 2); got != 444-2*56 {
		t.Fatalf("scaled lock column = %d, want %d", got, 444-2*56)
	}
	if got := trailingColumnWidth(Item{Trailing: "55%"}); got != theme.MenuTrailingWidth {
		t.Fatalf("default column = %d, want %d", got, theme.MenuTrailingWidth)
	}
}

// TestTopBarListKeepsItsBottomGap: a capped list box on a top bar stops 10 px
// above the card's bottom edge instead of painting into it.
func TestTopBarListKeepsItsBottomGap(t *testing.T) {
	items := []Item{
		{ID: "list:top", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list",
			StartsPanel: true, PanelHeight: 1000, Pinned: true},
	}
	for index := 0; index < 10; index++ {
		items = append(items, Item{ID: "net", Label: "network", Height: 42, Panel: "wifi-list"})
	}
	items = append(items, Item{ID: "list:bottom", Spacer: true, Height: theme.MenuPanelPadY, Panel: "wifi-list"})

	m := slideTestMenu(t, theme.BarTop, 460, 400)
	m.header = Header{}
	m.items = items
	m.maxHeight = 200
	m.SetBarInset(theme.MenuBarSideInset)
	m.SetBottomGap(theme.MenuBarSideInset)
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.progress.Store(1000)
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 460, 400)

	card := m.cardRectLocked()
	// The bottom 1 px is the card's screen-facing divider, which stays.
	for y := card.y + card.h - theme.MenuBarSideInset; y < card.y+card.h-theme.MenuBorderWidth; y++ {
		if got := redAt(canvas, 200, y); got != theme.MenuBackground.R {
			t.Fatalf("panel painted the bottom gap at y=%d: %#x", y, got)
		}
	}
}
