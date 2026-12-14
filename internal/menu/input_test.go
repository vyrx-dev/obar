package menu

import (
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func inputTestMenu(t *testing.T) *Menu {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, theme.TimerMenuWidth, theme.TimerMenuMaxHeight)
	m.items = []Item{{Input: true, Height: 32, InputPlaceholder: "Custom duration…"}}
	m.resetInputLocked(m.items)
	m.publishDrawStateLocked()
	return m
}

func TestTextInputEditingAndSubmit(t *testing.T) {
	m := inputTestMenu(t)
	var submitted string
	var changes []string
	m.SetTextInput(func(value string) { submitted = value }, func(value string) {
		changes = append(changes, value)
	})

	for _, r := range []rune{'1', '5', 'm'} {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if got := string(m.inputValue); got != "15m" {
		t.Fatalf("typed value = %q, want 15m", got)
	}
	if len(changes) != 3 || changes[2] != "15m" {
		t.Fatalf("onChange values = %v", changes)
	}
	if items := m.displayItemsLocked(); len(items) != 1 || items[0].InputValue != "15m" {
		t.Fatalf("displayed input value = %+v", items)
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if got := string(m.inputValue); got != "15" {
		t.Fatalf("after backspace = %q, want 15", got)
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if submitted != "15" {
		t.Fatalf("submitted = %q, want 15", submitted)
	}
}

func TestTextInputIsCappedAndIgnoresControlRunes(t *testing.T) {
	m := inputTestMenu(t)
	for i := 0; i < 40; i++ {
		m.handleKey(wl.KeyEvent{Rune: 'a'})
	}
	if got := len(m.inputValue); got != 24 {
		t.Fatalf("input length = %d, want 24", got)
	}
	m.handleKey(wl.KeyEvent{Rune: 0x7f})
	m.handleKey(wl.KeyEvent{Rune: 0x01})
	if got := len(m.inputValue); got != 24 {
		t.Fatalf("control runes changed the length to %d", got)
	}
}

func TestTextInputEscapeClearsBeforeClosing(t *testing.T) {
	m := inputTestMenu(t)
	m.SetTextInput(nil, nil)
	m.handleKey(wl.KeyEvent{Rune: '4'})
	m.handleKey(wl.KeyEvent{Rune: '5'})

	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !m.IsOpen() {
		t.Fatal("the first Escape closed the card instead of clearing the field")
	}
	if len(m.inputValue) != 0 {
		t.Fatalf("first Escape left %q", string(m.inputValue))
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.IsOpen() {
		t.Fatal("the second Escape did not close the empty input card")
	}
}

func TestInputRowIsPointerInertAndSeedsValue(t *testing.T) {
	m := inputTestMenu(t)
	m.items = []Item{{Input: true, Height: 32, InputValue: "seed"}}
	m.resetInputLocked(m.items)
	m.publishDrawStateLocked()
	if got := string(m.inputValue); got != "seed" {
		t.Fatalf("seeded value = %q", got)
	}
	card := m.cardRectLocked()
	if _, ok := m.itemAtLocked(card.x+20, card.y+m.contentTopLocked()+10); ok {
		t.Fatal("an input row accepted a click")
	}
}

func TestInputErrorReplacesTheHint(t *testing.T) {
	m := inputTestMenu(t)
	m.SetInputError("bad")
	if got := m.displayItemsLocked()[0].InputError; got != "bad" {
		t.Fatalf("displayed error = %q", got)
	}
	m.handleKey(wl.KeyEvent{Rune: 'x'})
	if m.inputError != "" {
		t.Fatalf("typing left error %q", m.inputError)
	}
	if !strings.Contains(string(m.inputValue), "x") {
		t.Fatalf("value = %q", string(m.inputValue))
	}
	// Drawing an errored input must not panic.
	drawSlideTest(m, theme.TimerMenuWidth, theme.TimerMenuMaxHeight)
}

// TestInputValueGetterMatchesEnter: a button that starts the typed duration
// reads the same value Enter would submit, through the mutex-safe getter.
func TestInputValueGetterMatchesEnter(t *testing.T) {
	m := inputTestMenu(t)
	if got := m.InputValue(); got != "" {
		t.Fatalf("empty InputValue = %q", got)
	}
	for _, r := range []rune{'1', 'h', '3', '0', 'm'} {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if got, want := m.InputValue(), "1h30m"; got != want {
		t.Fatalf("InputValue = %q, want %q", got, want)
	}

	var submitted string
	m.SetTextInput(func(value string) { submitted = value }, nil)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if submitted != m.InputValue() {
		t.Fatalf("Enter submitted %q, getter reports %q", submitted, m.InputValue())
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if got, want := m.InputValue(), "1h30"; got != want {
		t.Fatalf("InputValue after backspace = %q, want %q", got, want)
	}
}
