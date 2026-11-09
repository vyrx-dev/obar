package menu

import (
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/wl"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBarOffsetsFollowBarEdge(t *testing.T) {
	tests := []struct {
		name      string
		placement theme.BarPlacement
		top       int32
		bottom    int32
	}{
		{"bottom bar", theme.BarPlacement{Position: theme.BarBottom, Height: 28}, 0, 28},
		{"top bar", theme.BarPlacement{Position: theme.BarTop, Height: 28}, 28, 0},
		{"bottom bar with margin", theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 4}, 0, 32},
		{"top bar with margin", theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 4}, 32, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := &Menu{placement: test.placement}
			top, bottom := m.barOffsets()
			if top != test.top || bottom != test.bottom {
				t.Fatalf("barOffsets() = (%d, %d), want (%d, %d)", top, bottom, test.top, test.bottom)
			}
		})
	}
}

func TestCardHeight(t *testing.T) {
	tests := []struct {
		name   string
		header Header
		items  []Item
		want   int32
	}{
		{
			name:  "three plain rows",
			items: []Item{{Label: "a"}, {Label: "b"}, {Label: "c"}},
			want:  theme.MenuPadding + 3*theme.MenuRowHeight,
		},
		{
			name:   "wifi header and detail row",
			header: Header{Title: "wifi"},
			items:  []Item{{Label: "net", Detail: "wpa2 · saved"}},
			want:   theme.MenuPadding + theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap + theme.MenuDetailRowHeight,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := cardHeight(test.header, test.items); got != test.want {
				t.Errorf("cardHeight() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestMorphRectGrowsFromTheModule(t *testing.T) {
	tests := []struct {
		name     string
		progress float64
		position theme.BarPosition
		want     rect
	}{
		{
			name:     "bottom starts flush with the bar",
			progress: 0,
			position: theme.BarBottom,
			want:     rect{x: 100, y: 296, w: 120, h: 4},
		},
		{
			name:     "top starts flush with the bar",
			progress: 0,
			position: theme.BarTop,
			want:     rect{x: 100, y: 0, w: 120, h: 4},
		},
		{
			name:     "bottom settled",
			progress: 1,
			position: theme.BarBottom,
			want:     rect{x: 0, y: 0, w: 400, h: 300},
		},
		{
			name:     "top settled",
			progress: 1,
			position: theme.BarTop,
			want:     rect{x: 0, y: 0, w: 400, h: 300},
		},
		{
			name:     "bottom halfway",
			progress: 0.5,
			position: theme.BarBottom,
			want:     rect{x: 50, y: 148, w: 260, h: 152},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := morphRect(test.progress, test.position, 400, 300, 100, 120, 4)
			if got != test.want {
				t.Fatalf("morphRect() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestMorphRectClampsStartInsideCard(t *testing.T) {
	got := morphRect(0, theme.BarBottom, 400, 300, 350, 120, 4)
	if got.x != 280 || got.w != 120 {
		t.Fatalf("clamped start = %+v, want x=280 w=120", got)
	}
	got = morphRect(0, theme.BarBottom, 400, 300, -50, 600, 4)
	if got.x != 0 || got.w != 400 {
		t.Fatalf("wide start = %+v, want the full card width", got)
	}
}

func TestPopupLeftAlignsTheCardRightEdge(t *testing.T) {
	tests := []struct {
		name        string
		moduleRight int32
		screenWidth int32
		want        int32
	}{
		{"mid screen", 1700, 1920, 1300},
		{"near the left edge", 300, 1920, 8},
		{"near the right edge", 1912, 1920, 1512},
		{"unknown screen width", 700, 0, 300},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := popupLeft(test.moduleRight, test.screenWidth, 400); got != test.want {
				t.Fatalf("popupLeft() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestMorphStartClampsIntoFinalBounds(t *testing.T) {
	tests := []struct {
		name        string
		finalX      int32
		moduleLeft  int32
		moduleWidth int32
		wantX       int32
		wantWidth   int32
	}{
		{"inside", 1300, 1570, 130, 270, 130},
		{"left of the card", 1300, 100, 130, 0, 130},
		{"right of the card", 1300, 1900, 130, 270, 130},
		{"wider than the card", 1300, 1300, 500, 0, 400},
		{"zero width", 1300, 1500, 0, 200, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			x, width := morphStart(test.finalX, test.moduleLeft, test.moduleWidth, 400)
			if x != test.wantX || width != test.wantWidth {
				t.Fatalf("morphStart() = (%d, %d), want (%d, %d)", x, width, test.wantX, test.wantWidth)
			}
		})
	}
}

func TestVisibleItemCount(t *testing.T) {
	items := make([]Item, 20)
	for i := range items {
		items[i] = Item{Label: "row", Detail: "detail"}
	}
	// 372 px card with a header: 372 - 5 - 41 = 326, so 7 rows of 42 fit.
	if got := bodyVisibleCount(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight); got != 7 {
		t.Fatalf("bodyVisibleCount = %d, want 7", got)
	}
	// No header: 367 / 42 = 8 rows.
	if got := bodyVisibleCount(Header{}, items, theme.WifiMenuMaxHeight); got != 8 {
		t.Fatalf("bodyVisibleCount without header = %d, want 8", got)
	}
	if got := bodyVisibleCount(Header{}, items, 20); got != 1 {
		t.Fatalf("visibleItemCount tiny = %d, want 1", got)
	}
}

func TestItemAtSkipsHeaderAndSlide(t *testing.T) {
	items := []Item{
		{ID: "one", Label: "one"},
		{ID: "two", Label: "two", Detail: "detail"},
		{ID: "three", Label: "three"},
	}
	m := &Menu{
		header:    Header{Title: "wifi"},
		items:     items,
		cardWidth: 400,
		height:    cardHeight(Header{Title: "wifi"}, items),
		placement: theme.BarPlacement{Position: theme.BarBottom},
	}
	m.progress.Store(1000)

	// A settled card fills its surface, so rows start after the padding, the
	// header and the header gap.
	firstTop := theme.MenuBorderWidth + theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	tests := []struct {
		name   string
		y      int32
		wantID string
		wantOK bool
	}{
		{"header", theme.MenuPadding + 4, "", false},
		{"above the card", -1, "", false},
		{"first row", firstTop, "one", true},
		{"first row bottom", firstTop + theme.MenuRowHeight - 1, "one", true},
		{"second row", firstTop + theme.MenuRowHeight, "two", true},
		{"second row bottom", firstTop + theme.MenuRowHeight + theme.MenuDetailRowHeight - 1, "two", true},
		{"third row", firstTop + theme.MenuRowHeight + theme.MenuDetailRowHeight, "three", true},
		{"past the last row", firstTop + 2*theme.MenuRowHeight + theme.MenuDetailRowHeight, "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := m.itemAtLocked(10, test.y)
			if ok != test.wantOK || got.ID != test.wantID {
				t.Fatalf("itemAtLocked(10, %d) = (%q, %v), want (%q, %v)", test.y, got.ID, ok, test.wantID, test.wantOK)
			}
		})
	}

	// While the card is still a sliver at the bar, the same row is not
	// clickable outside the visible card.
	m.progress.Store(0)
	if _, ok := m.itemAtLocked(10, firstTop); ok {
		t.Fatal("a row was clickable outside the morphing card")
	}
}

func TestItemAtHonoursScroll(t *testing.T) {
	items := []Item{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	m := &Menu{
		items:     items,
		cardWidth: 400,
		height:    cardHeight(Header{}, items),
		placement: theme.BarPlacement{Position: theme.BarTop},
		scroll:    1,
	}
	m.progress.Store(1000)
	got, ok := m.itemAtLocked(10, theme.MenuPadding)
	if !ok || got.ID != "b" {
		t.Fatalf("scrolled itemAt = (%q, %v), want b", got.ID, ok)
	}
}

func TestPinnedPrefixAndBodyCount(t *testing.T) {
	items := []Item{
		{Label: "current", Height: 54, Inset: true, Pinned: true},
		{Spacer: true, Height: 8, Pinned: true},
	}
	for i := 0; i < 20; i++ {
		items = append(items, Item{Label: "net", Height: 42})
	}
	if got := pinnedCount(items); got != 2 {
		t.Fatalf("pinnedCount = %d, want 2", got)
	}
	// 372 card: 372 - 5 bottom padding - 41 header - 54 block - 8 spacer = 264,
	// so 6 rows of 42 fit.
	if got := bodyVisibleCount(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight); got != 6 {
		t.Fatalf("bodyVisibleCount = %d, want 6", got)
	}
}

func TestPromptKeyHandling(t *testing.T) {
	var submitted string
	m := &Menu{
		open:   true,
		height: theme.WifiMenuMaxHeight,
		prompt: &prompt{
			rowID:    "net",
			ssid:     "home",
			onSubmit: func(password string) { submitted = password },
		},
	}
	m.handleKey(wl.KeyEvent{Key: 30, Rune: 's'})
	m.handleKey(wl.KeyEvent{Key: 48, Rune: 'e'})
	m.handleKey(wl.KeyEvent{Key: 14})
	if got := string(m.prompt.password); got != "s" {
		t.Fatalf("after backspace password = %q, want s", got)
	}
	m.handleKey(wl.KeyEvent{Key: 28})
	if submitted != "s" {
		t.Fatalf("submitted = %q, want s", submitted)
	}
	if len(m.prompt.password) != 0 {
		t.Fatal("password buffer was not cleared after submit")
	}

	m2 := &Menu{open: true, height: theme.WifiMenuMaxHeight, prompt: &prompt{rowID: "net"}}
	m2.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m2.prompt == nil || !m2.promptAnim.active {
		t.Fatal("Escape did not start the prompt collapse")
	}
	m2.finishPromptCollapse()
	if m2.prompt != nil {
		t.Fatal("collapse did not clear the prompt")
	}
}

func TestFitTextEllipsisesAtTheRight(t *testing.T) {
	faces, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	set := &render.FaceSet{Primary: faces}
	long := "A_very_long_network_name_that_cannot_fit"
	got := fitText(set, long, 100)
	if got == long {
		t.Fatalf("fitText left %q unchanged", got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("fitText(%q) = %q, want an ellipsis", long, got)
	}
	if width := set.MeasureStringBold(got); width > 100 {
		t.Fatalf("fitted text measures %d px, want <= 100", width)
	}
}

func TestPromptTokenChanges(t *testing.T) {
	m := &Menu{open: true, height: 400, cardWidth: 400}
	first := m.PromptToken()
	m.ShowPrompt("a", "A", nil)
	second := m.PromptToken()
	m.ShowPrompt("b", "B", nil)
	third := m.PromptToken()
	if second == first || third == second {
		t.Fatalf("prompt tokens did not advance: %d %d %d", first, second, third)
	}
	m.stopAnimationLocked()
}

func TestSameItems(t *testing.T) {
	a := []Item{{ID: "a", Label: "A", Current: true}, {ID: "b", Label: "B", Detail: "x"}}
	if !sameItems(a, append([]Item(nil), a...)) {
		t.Fatal("identical items compared unequal")
	}
	b := append([]Item(nil), a...)
	b[1].Detail = "y"
	if sameItems(a, b) {
		t.Fatal("a changed detail compared equal")
	}
	if sameItems(a, a[:1]) {
		t.Fatal("different lengths compared equal")
	}
}
