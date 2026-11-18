package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

const (
	testDisconnectIcon rune = '\uf011'
	testForgetIcon     rune = '\uf1f8'
)

// rowActionTestMenu draws one 42 px plain row in a 460 px card and returns the
// card's first content row top in surface-local pixels.
func rowActionTestMenu(t *testing.T, item Item) (*Menu, int32) {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, 460, 120)
	large, err := render.LoadFace(theme.NerdFontPattern, 16)
	if err != nil {
		t.Skipf("nerd font unavailable: %v", err)
	}
	m.faces.Large = large
	m.header = Header{}
	m.items = []Item{item}
	m.height = 120
	m.publishDrawStateLocked()
	return m, m.cardRectLocked().y + theme.MenuBorderWidth
}

// boxInk counts the pixels brighter than the card background inside one 28 px
// action button.
func boxInk(canvas *render.Canvas, left, rowTop int32) int {
	count := 0
	for y := rowTop + 8; y < rowTop+36; y++ {
		for x := left; x < left+28; x++ {
			if redAt(canvas, x, y) > 0x40 {
				count++
			}
		}
	}
	return count
}

// TestPlainRowWithBothActions: the primary action takes the rightmost button,
// the second action the one 6 px to its left, both keep the card open and the
// row body still reports the row itself. Trailing text stays left of both.
func TestPlainRowWithBothActions(t *testing.T) {
	m, rowTop := rowActionTestMenu(t, Item{
		ID: "current", Label: "Home", Height: 42, Trailing: "75%", TrailingLock: true,
		Detail: "192.168.1.8 · 5 GHz", TrailingDetail: "connected",
		ActionID: "disconnect", ActionIcon: testDisconnectIcon,
		ActionID2: "forget", ActionIcon2: testForgetIcon,
	})
	y := rowTop + 21

	// 460 - 16 indent - 28 button = 416 rightmost; minus 6 gap and 28 = 382.
	if left := rowActionLeft(460, 0); left != 416 {
		t.Fatalf("rightmost button left = %d, want 416", left)
	}
	if left := rowActionLeft(460, 1); left != 382 {
		t.Fatalf("second button left = %d, want 382", left)
	}
	if column := rowActionColumn(2); column != 70 {
		t.Fatalf("two-action column = %d, want 70", column)
	}

	item, ok := m.itemAtLocked(430, y)
	if !ok || item.ID != "disconnect" || !item.KeepOpen || item.Disabled {
		t.Fatalf("rightmost button = %+v (ok=%v)", item, ok)
	}
	item, ok = m.itemAtLocked(396, y)
	if !ok || item.ID != "forget" || !item.KeepOpen {
		t.Fatalf("second button = %+v (ok=%v)", item, ok)
	}
	item, ok = m.itemAtLocked(120, y)
	if !ok || item.ID != "current" {
		t.Fatalf("row body = %+v (ok=%v), want the row ID", item, ok)
	}

	// The trailing value, its lock and the detail marker all end 10 px left of
	// the column, so they clear the leftmost button.
	trailingRight := rowTrailingRight(460-theme.MenuTextIndent, rowActionColumn(2), 1)
	if trailingRight != 364 {
		t.Fatalf("trailing text right edge = %d, want 364", trailingRight)
	}
	if trailingRight >= rowActionLeft(460, 1) {
		t.Fatalf("trailing text right edge %d reaches the leftmost button at %d",
			trailingRight, rowActionLeft(460, 1))
	}

	canvas := drawSlideTest(m, 460, 120)
	for _, left := range []int32{416, 382} {
		if ink := boxInk(canvas, left, rowTop); ink == 0 {
			t.Fatalf("no glyph painted in the button at x=%d", left)
		}
	}
}

// TestPlainRowWithOnlyTheSecondAction: a row that carries only ActionID2, the
// Bluetooth forget button, keeps its rightmost box and the 36 px column.
func TestPlainRowWithOnlyTheSecondAction(t *testing.T) {
	m, rowTop := rowActionTestMenu(t, Item{
		ID: "headphones", Label: "Headphones", Height: 42, Trailing: "90%",
		ActionID2: "forget", ActionIcon2: testForgetIcon,
	})
	y := rowTop + 21

	if column := rowActionColumn(1); column != 36 {
		t.Fatalf("one-action column = %d, want 36", column)
	}
	if trailingRight := rowTrailingRight(460-theme.MenuTextIndent, rowActionColumn(1), 1); trailingRight != 398 {
		t.Fatalf("trailing text right edge = %d, want 398", trailingRight)
	}

	item, ok := m.itemAtLocked(430, y)
	if !ok || item.ID != "forget" || !item.KeepOpen {
		t.Fatalf("rightmost button = %+v (ok=%v)", item, ok)
	}
	if item, ok := m.itemAtLocked(396, y); !ok || item.ID != "headphones" {
		t.Fatalf("box left of the button = %+v (ok=%v), want the row", item, ok)
	}

	canvas := drawSlideTest(m, 460, 120)
	if ink := boxInk(canvas, 416, rowTop); ink == 0 {
		t.Fatal("the second action did not paint in the rightmost button")
	}
	// The trailing value occupies the space the second button would take, so
	// the empty-box check uses the same row without a value.
	bare, bareTop := rowActionTestMenu(t, Item{
		ID: "headphones", Label: "Headphones", Height: 42,
		ActionID2: "forget", ActionIcon2: testForgetIcon,
	})
	if ink := boxInk(drawSlideTest(bare, 460, 120), 382, bareTop); ink != 0 {
		t.Fatalf("%d pixels painted in the empty second button", ink)
	}
}

// TestDisabledPlainRowActionDoesNotFire: a disabled row still reports its
// actions as disabled and a press on one runs no selection.
func TestDisabledPlainRowActionDoesNotFire(t *testing.T) {
	m, rowTop := rowActionTestMenu(t, Item{
		ID: "device", Label: "device", Height: 42, Disabled: true,
		ActionID: "connect", ActionIcon: testDisconnectIcon,
		ActionID2: "forget", ActionIcon2: testForgetIcon,
	})
	y := rowTop + 21

	var selected []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID) }

	for _, point := range []struct {
		x    int32
		want string
	}{{430, "connect"}, {396, "forget"}} {
		item, ok := m.itemAtLocked(point.x, y)
		if !ok || item.ID != point.want || !item.Disabled || !item.KeepOpen {
			t.Fatalf("disabled button at x=%d = %+v (ok=%v)", point.x, item, ok)
		}
		m.handleClick(point.x, y, wl.BtnLeft, 0)
	}
	if len(selected) != 0 {
		t.Fatalf("a disabled row fired %v", selected)
	}
}
