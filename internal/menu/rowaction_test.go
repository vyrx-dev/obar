package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// rowActionTestMenu opens a card with one network row and the two-half strip
// directly under it, the shape the Wi-Fi card builds for a saved row.
func rowActionTestMenu(t *testing.T) *Menu {
	t.Helper()
	items := []Item{
		{ID: "row:saved", Label: "saved", Height: 42},
		{
			ID: wifiTestStripID, RowActions: true, Height: 32, KeepOpen: true,
			ActionID: "connect", ActionLabel: "connect",
			ActionID2: "forget", ActionLabel2: "forget",
		},
	}
	return sliderTestMenu(items)
}

const wifiTestStripID = "wifi:actions"

// rowActionPoint returns a point in the strip's left or right half (side 0 or
// 1), measured from the card.
func rowActionPoint(m *Menu, side int) (int32, int32) {
	card := m.cardRectLocked()
	inset := theme.MenuTextIndent
	width := m.cardWidth - 2*inset
	return card.x + inset + int32(side)*(width/2) + width/4, card.y + 42 + 16
}

// TestRowActionsStripSitsBetweenTheRowAndTheList: the expansion is one row
// high, square and inset, with the row above it staying a normal 42 px network
// row and the list continuing below.
func TestRowActionsStripSitsBetweenTheRowAndTheList(t *testing.T) {
	m := rowActionTestMenu(t)
	item := m.items[1]
	if !item.RowActions || itemHeight(item) != 32 {
		t.Fatalf("strip = %+v, want a 32 px row action strip", item)
	}
	if item.Panel != "" || item.StartsPanel {
		t.Fatalf("strip started its own panel: %+v", item)
	}
	if item.Expanded {
		t.Fatal("the strip marked itself as the expanded row")
	}
}

// TestRowActionsPaletteMatchesTheExpansionLook pins the strip's colours: the
// darker #181818 raised tone against the #202020 list panel, the 1 px divider
// and the lighter red that stays readable at 12 px.
func TestRowActionsPaletteMatchesTheExpansionLook(t *testing.T) {
	if theme.MenuRowActionBackground != theme.MenuPromptBackground {
		t.Fatalf("strip background = %#v, want the #181818 raised tone", theme.MenuRowActionBackground)
	}
	if theme.MenuRowActionBackground == theme.MenuPanelBackground {
		t.Fatal("the strip is not darker than the list panel")
	}
	if theme.MenuRowActionForeground != (color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}) {
		t.Fatalf("strip text = %#v, want #b37070", theme.MenuRowActionForeground)
	}
	if theme.MenuRowActionForeground == theme.MenuCriticalForeground {
		t.Fatal("the strip reused the too-dark critical fill colour")
	}
	if theme.MenuDivider != (color.RGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff}) {
		t.Fatalf("strip divider = %#v, want #2a2a2a", theme.MenuDivider)
	}
}

// TestRowActionsHalvesAreWholeHitBoxes: each half of the strip is one 32 px hit
// box, a press in the middle gap picks the nearer half, and both keep the card
// open so the caller runs the action.
func TestRowActionsHalvesAreWholeHitBoxes(t *testing.T) {
	m := rowActionTestMenu(t)
	var selected []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID) }

	for side, want := range []string{"connect", "forget"} {
		x, y := rowActionPoint(m, side)
		m.handleClick(x, y, wl.BtnLeft, uint64(side+1))
		if len(selected) != side+1 || selected[side] != want {
			t.Fatalf("half %d selected %v, want %s", side, selected, want)
		}
		if !m.IsOpen() {
			t.Fatalf("half %d closed the card before the action ran", side)
		}
	}

	// The exact midpoint belongs to the right half, so no pixel is a dead zone.
	card := m.cardRectLocked()
	mid := card.x + theme.MenuTextIndent + (m.cardWidth-2*theme.MenuTextIndent)/2
	m.handleClick(mid, card.y+42+16, wl.BtnLeft, 3)
	if len(selected) != 3 || selected[2] != "forget" {
		t.Fatalf("midpoint selected %v, want forget", selected)
	}
}

// TestRowActionsGapCollapsesInsteadOfActing: the 16 px band outside the strip
// belongs to no half, so a press there reports the idle case the card uses to
// collapse the expansion.
func TestRowActionsGapCollapsesInsteadOfActing(t *testing.T) {
	m := rowActionTestMenu(t)
	idle := 0
	m.SetIdleHandler(func() { idle++ })
	selected := 0
	m.onSelect = func(Item) { selected++ }

	card := m.cardRectLocked()
	y := card.y + 42 + 16
	m.handleClick(card.x+theme.MenuTextIndent-6, y, wl.BtnLeft, 1)
	if selected != 0 {
		t.Fatalf("a press in the side band ran an action")
	}
	if idle != 1 {
		t.Fatalf("a press in the side band reported %d idle presses, want 1", idle)
	}
	if !m.IsOpen() {
		t.Fatal("a press beside the strip closed the card")
	}
}

// TestRowActionsRightClickCollapses: a right-click on the strip that belongs to
// the open row counts as a press outside the expansion, so it collapses instead
// of reporting another row.
func TestRowActionsRightClickCollapses(t *testing.T) {
	m := rowActionTestMenu(t)
	secondary := 0
	m.SetSecondaryHandler(func(Item) { secondary++ })
	idle := 0
	m.SetIdleHandler(func() { idle++ })

	x, y := rowActionPoint(m, 0)
	m.handleClick(x, y, wl.BtnRight, 1)
	if secondary != 0 {
		t.Fatal("a right-click on the strip reported a row")
	}
	if idle != 1 {
		t.Fatalf("a right-click on the strip reported %d idle presses, want 1", idle)
	}
	if !m.IsOpen() {
		t.Fatal("a right-click on the strip closed the card")
	}
}

// TestRowActionsHoverFollowsTheHalves: the pointer highlights one half at a
// time, and only while it is inside the inset strip.
func TestRowActionsHoverFollowsTheHalves(t *testing.T) {
	m := rowActionTestMenu(t)
	for side := 0; side < 2; side++ {
		x, y := rowActionPoint(m, side)
		m.handleHover(x, y, true)
		if m.rowActionHover != side {
			t.Fatalf("hover over half %d set side %d", side, m.rowActionHover)
		}
		if m.hover != 1 {
			t.Fatalf("hover over half %d reported row %d, want the strip", side, m.hover)
		}
	}

	card := m.cardRectLocked()
	m.handleHover(card.x+theme.MenuTextIndent-6, card.y+42+16, true)
	if m.rowActionHover != -1 {
		t.Fatalf("hover beside the strip set side %d", m.rowActionHover)
	}
}

// TestRowActionsStripIsNotAnIconButtonRow: the strip owns two halves, so the
// trailing icon-button hit boxes and their hover must stay off.
func TestRowActionsStripIsNotAnIconButtonRow(t *testing.T) {
	item := Item{
		RowActions: true, ActionID: "connect", ActionLabel: "connect",
		ActionID2: "forget", ActionLabel2: "forget",
	}
	if hasActionButtons(item) {
		t.Fatal("the strip was treated as a pair of trailing icon buttons")
	}
}

// TestRowActionsOneActionUsesTheWholeStrip: an unsaved or current row has only
// one action, so both halves of the strip, and the midpoint, are the same box.
func TestRowActionsOneActionUsesTheWholeStrip(t *testing.T) {
	m := sliderTestMenu([]Item{{
		ID: "row", Label: "row", Height: 42,
	}, {
		ID: wifiTestStripID, RowActions: true, Height: 32, KeepOpen: true,
		ActionID: "connect", ActionLabel: "connect",
	}})
	var selected []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID) }

	card := m.cardRectLocked()
	left := card.x + theme.MenuTextIndent
	width := m.cardWidth - 2*theme.MenuTextIndent
	y := card.y + 42 + 16
	for side := 0; side < 2; side++ {
		x := left + width/4 + int32(side)*(width/2)
		m.handleClick(x, y, wl.BtnLeft, uint64(side+1))
		if len(selected) != side+1 || selected[side] != "connect" {
			t.Fatalf("half %d selected %v, want connect", side, selected)
		}
	}

	m.handleHover(left+10, y, true)
	if m.rowActionHover != 0 || m.hover != 1 {
		t.Fatalf("one-action hover = side %d row %d, want 0 / 1", m.rowActionHover, m.hover)
	}
}
