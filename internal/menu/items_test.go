package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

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
	m := &Menu{scroll: 4, items: []Item{{ID: "row"}}}
	m.ResetScroll()
	if m.scroll != 0 {
		t.Fatalf("scroll = %d, want 0", m.scroll)
	}
	state := m.drawState.Load()
	if state == nil || state.scroll != 0 {
		t.Fatalf("draw state = %+v", state)
	}
}
