package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestSetItemsRetakesKeyboardFocus(t *testing.T) {
	var modes []uint32
	m := &Menu{open: true, cardWidth: 400, maxHeight: 372}
	m.keyboardRequest = func(mode uint32) { modes = append(modes, mode) }

	m.SetItems(Header{Title: "bluetooth"}, []Item{{ID: "device"}})
	if len(modes) != 2 || modes[0] != wl.KeyboardNone || modes[1] != wl.KeyboardExclusive {
		t.Fatalf("keyboard modes after change = %v, want [none exclusive]", modes)
	}

	// An unchanged refresh is not a state update, so it does not re-request.
	m.SetItems(Header{Title: "bluetooth"}, []Item{{ID: "device"}})
	if len(modes) != 2 {
		t.Fatalf("keyboard modes after unchanged refresh = %v", modes)
	}
}

func TestSetItemsClosedDoesNotRetakeKeyboard(t *testing.T) {
	var modes []uint32
	m := &Menu{cardWidth: 400, maxHeight: 372}
	m.keyboardRequest = func(mode uint32) { modes = append(modes, mode) }

	m.SetItems(Header{Title: "bluetooth"}, []Item{{ID: "device"}})
	if len(modes) != 0 {
		t.Fatalf("keyboard modes while closed = %v", modes)
	}

	m.retakeKeyboardLocked()
	if len(modes) != 0 {
		t.Fatalf("keyboard modes from a closed retake = %v", modes)
	}
}

func TestSeparatorAndToggleMetrics(t *testing.T) {
	if got := itemHeight(Item{Separator: true}); got != theme.MenuSeparatorHeight {
		t.Fatalf("separator height = %d", got)
	}
	if got := itemHeight(Item{}); got != theme.MenuRowHeight {
		t.Fatalf("row height = %d", got)
	}

	cases := []struct {
		item Item
		want rune
	}{
		{Item{Check: true}, 0},
		{Item{Check: true, ToggleOn: true}, '\uf00c'},
		{Item{Check: true, Indeterminate: true}, '\uf068'},
		{Item{Radio: true}, '\uf10c'},
		{Item{Radio: true, ToggleOn: true}, '\uf111'},
		{Item{Radio: true, Indeterminate: true}, '\uf068'},
	}
	for _, test := range cases {
		if got := itemToggleGlyph(test.item); got != test.want {
			t.Errorf("itemToggleGlyph(%+v) = %U, want %U", test.item, got, test.want)
		}
	}
}

func TestResetScrollClearsPosition(t *testing.T) {
	m := &Menu{open: true, scroll: 4, items: []Item{{ID: "row"}}}
	m.ResetScroll()
	if m.scroll != 0 {
		t.Fatalf("scroll = %d, want 0", m.scroll)
	}
	state := m.drawState.Load()
	if state == nil || state.scroll != 0 {
		t.Fatalf("draw state = %+v", state)
	}
}
