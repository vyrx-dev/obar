package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/wl"
)

// A right-click reports the row it landed on and leaves the card open, so a
// caller can expand that row's actions in place. Left-click keeps its
// select-and-close behaviour.
func TestRightClickReportsTheRowAndKeepsTheCardOpen(t *testing.T) {
	m := sliderTestMenu([]Item{
		{ID: "row:a", Label: "a"},
		{ID: "row:b", Label: "b"},
	})
	var secondary []string
	m.SetSecondaryHandler(func(item Item) { secondary = append(secondary, item.ID) })

	m.handleClick(10, 10, wl.BtnRight, 1)
	if len(secondary) != 1 || secondary[0] != "row:a" {
		t.Fatalf("right-click reported %v, want row:a", secondary)
	}
	if !m.IsOpen() {
		t.Fatal("a right-click closed the card")
	}

	var selected string
	m.onSelect = func(item Item) { selected = item.ID }
	m.handleClick(10, 10, wl.BtnLeft, 2)
	if selected != "row:a" {
		t.Fatalf("left-click selected %q, want row:a", selected)
	}
	if m.IsOpen() {
		t.Fatal("a left-click on a normal row must close the card")
	}
}

func TestRightClickIgnoresDisabledRows(t *testing.T) {
	m := sliderTestMenu([]Item{{ID: "row:disabled", Label: "disabled", Disabled: true}})
	called := false
	m.SetSecondaryHandler(func(Item) { called = true })

	m.handleClick(10, 10, wl.BtnRight, 1)
	if called {
		t.Fatal("a right-click on a disabled row reported a choice")
	}
	if !m.IsOpen() {
		t.Fatal("a right-click on a disabled row closed the card")
	}
}

// A row with action buttons reports the row itself on a right-click, even over
// the button area, so the caller can open that row's inline actions instead of
// running one of the buttons.
func TestRightClickOnARowReportsTheRowNotItsButton(t *testing.T) {
	m := sliderTestMenu([]Item{{
		ID: "row:current", Label: "Home", Height: 28,
		ActionID: "disconnect", ActionIcon: '\uf011',
		ActionID2: "forget", ActionIcon2: '\uf1f8',
	}})
	var reported []string
	m.SetSecondaryHandler(func(item Item) { reported = append(reported, item.ID) })

	m.handleClick(m.cardWidth-20, 10, wl.BtnRight, 1)
	if len(reported) != 1 || reported[0] != "row:current" {
		t.Fatalf("right-click reported %v, want the whole row", reported)
	}
}

// A press on a section, a spacer or another empty band collapses an open row
// menu through the idle callback and leaves the card itself open.
func TestIdlePressCollapsesWithoutClosingTheCard(t *testing.T) {
	m := sliderTestMenu([]Item{
		{ID: "row:a", Label: "a"},
		{ID: "gap", Spacer: true, Height: 20},
	})
	idle := 0
	m.SetIdleHandler(func() { idle++ })

	m.handleClick(10, 35, wl.BtnLeft, 1)
	if idle != 1 {
		t.Fatalf("left press on the spacer reported %d idle presses, want 1", idle)
	}
	if !m.IsOpen() {
		t.Fatal("an idle press closed the card")
	}

	m.handleClick(10, 35, wl.BtnRight, 2)
	if idle != 2 {
		t.Fatalf("right press on the spacer reported %d idle presses, want 2", idle)
	}
	if !m.IsOpen() {
		t.Fatal("an idle right press closed the card")
	}
}

// Escape asks the card's expandable row to collapse before the card closes.
func TestEscapeCollapsesBeforeClosing(t *testing.T) {
	m := sliderTestMenu([]Item{{ID: "row:a", Label: "a"}})
	asked := 0
	m.SetEscapeHandler(func() bool {
		asked++
		return asked == 1
	})

	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if asked != 1 || !m.IsOpen() {
		t.Fatalf("first Escape asked %d times (open=%v), want the row to collapse first", asked, m.IsOpen())
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if asked != 2 || m.IsOpen() {
		t.Fatalf("second Escape asked %d times (open=%v), want the card to close", asked, m.IsOpen())
	}
}
