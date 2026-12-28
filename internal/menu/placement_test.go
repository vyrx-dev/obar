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
		{"bottom bar with margin 30", theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 30}, 0, 58},
		{"top bar with margin 30", theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 30}, 58, 0},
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

// TestPopupOffsetsFollowTheBarMargin pins that the card's bar-side edge lands on
// the bar's inner edge: the supplied margin plus obar's own height, on both
// edges. A margin of 0 keeps the old 28 px offset, so nothing moves without it.
func TestPopupOffsetsFollowTheBarMargin(t *testing.T) {
	tests := []struct {
		name      string
		placement theme.BarPlacement
		top       int32
		bottom    int32
	}{
		{"bottom bar", theme.BarPlacement{Position: theme.BarBottom, Height: 28}, 0, 28},
		{"top bar", theme.BarPlacement{Position: theme.BarTop, Height: 28}, 28, 0},
		{"bottom bar with margin 30", theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 30}, 0, 58},
		{"top bar with margin 30", theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 30}, 58, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := &Menu{placement: test.placement}
			top, bottom := m.popupOffsets()
			if top != test.top || bottom != test.bottom {
				t.Fatalf("popupOffsets() = (%d, %d), want (%d, %d)", top, bottom, test.top, test.bottom)
			}
			if catcherTop, catcherBottom := m.barOffsets(); catcherTop != top || catcherBottom != bottom {
				t.Fatalf("catcher strips = (%d, %d), card margins = (%d, %d), want the same dead band",
					catcherTop, catcherBottom, top, bottom)
			}
		})
	}
}

// TestCardTopFollowsTheBarMargin covers the catcher's own hit test: on a top bar
// the card starts at the bar's inner edge, and on a bottom bar it ends there.
// The 30 px margin moves the card top by exactly 30 px, and a centred card uses
// the same vertical edge.
func TestCardTopFollowsTheBarMargin(t *testing.T) {
	const (
		screenHeight = 1080
		cardHeight   = 200
	)
	for _, anchor := range []Anchor{AnchorRight, AnchorCenter, AnchorLeft} {
		for _, position := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
			base := &Menu{placement: theme.BarPlacement{Position: position, Height: 28}, anchor: anchor}
			moved := &Menu{placement: theme.BarPlacement{Position: position, Height: 28, Margin: 30}, anchor: anchor}

			baseTop := base.cardTopLocked(screenHeight, cardHeight)
			movedTop := moved.cardTopLocked(screenHeight, cardHeight)
			wantShift := int32(30)
			if position == theme.BarBottom {
				wantShift = -30
			}
			if movedTop-baseTop != wantShift {
				t.Fatalf("anchor %v position %v: card top moved by %d, want %d",
					anchor, position, movedTop-baseTop, wantShift)
			}
			if position == theme.BarTop && baseTop != 28 {
				t.Fatalf("top bar: card top = %d, want 28", baseTop)
			}
			if position == theme.BarBottom && baseTop != screenHeight-28-cardHeight {
				t.Fatalf("bottom bar: card top = %d, want %d", baseTop, screenHeight-28-cardHeight)
			}
			if position == theme.BarTop {
				if got := baseTop; got != base.placement.Offset() {
					t.Fatalf("top bar: card top = %d, want the bar's inner edge %d", got, base.placement.Offset())
				}
			} else if got := baseTop + cardHeight; got != screenHeight-base.placement.Offset() {
				t.Fatalf("bottom bar: card bottom = %d, want the bar's inner edge %d", got, screenHeight-base.placement.Offset())
			}
		}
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
			want:  theme.MenuBorderWidth + 3*theme.MenuRowHeight,
		},
		{
			name:   "wifi header and detail row",
			header: Header{Title: "wifi"},
			items:  []Item{{Label: "net", Detail: "wpa2 · saved"}},
			want:   theme.MenuBorderWidth + theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap + theme.MenuDetailRowHeight,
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

func TestSlideRectKeepsTheCardSizeAndMovesIt(t *testing.T) {
	tests := []struct {
		name     string
		progress float64
		position theme.BarPosition
		want     rect
	}{
		{
			name:     "bottom starts behind the bar",
			progress: 0,
			position: theme.BarBottom,
			want:     rect{x: 0, y: 299, w: 400, h: 300},
		},
		{
			name:     "top starts behind the bar",
			progress: 0,
			position: theme.BarTop,
			want:     rect{x: 0, y: -299, w: 400, h: 300},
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
			want:     rect{x: 0, y: 150, w: 400, h: 300},
		},
		{
			name:     "top halfway",
			progress: 0.5,
			position: theme.BarTop,
			want:     rect{x: 0, y: -150, w: 400, h: 300},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := &Menu{}
			state := &drawState{cardWidth: 400, cardHeight: 300, position: test.position, anchor: AnchorLeft}
			got, _, ok := m.cardRects(state, 400, 300, 1, test.progress)
			if !ok {
				t.Fatal("cardRects returned ok=false")
			}
			if got != test.want {
				t.Fatalf("cardRects() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestSlideTravelIsTheSameOnBothEdges(t *testing.T) {
	// The card is the same size on both edges now, and the slide moves it by
	// the surface height at any progress: same distance, same duration, no
	// extra per-edge offset.
	m := &Menu{}
	for _, progress := range []float64{0, 0.25, 0.5, 0.75} {
		bottom, _, okB := m.cardRects(&drawState{cardWidth: 400, cardHeight: 300, position: theme.BarBottom, anchor: AnchorLeft}, 400, 300, 1, progress)
		top, _, okT := m.cardRects(&drawState{cardWidth: 400, cardHeight: 300, position: theme.BarTop, anchor: AnchorLeft}, 400, 300, 1, progress)
		if !okB || !okT {
			t.Fatalf("progress %v: cardRects returned ok=false", progress)
		}
		if top.y != -bottom.y {
			t.Fatalf("progress %v: top y = %d, bottom y = %d, want equal travel", progress, top.y, bottom.y)
		}
		if bottom.h != top.h || bottom.w != top.w {
			t.Fatalf("progress %v: card size changed between edges: %+v / %+v", progress, top, bottom)
		}
	}
	if got := slideDelta(1, theme.BarTop, 300); got != slideDelta(1, theme.BarBottom, 300) {
		t.Fatalf("settled offsets differ: %d", got)
	}
}

func TestCardRectKeepsTheSurfaceAnchoring(t *testing.T) {
	// A settled card in its own surface.
	m := &Menu{
		cardWidth: 120,
		height:    100,
		surfaceW:  120,
		surfaceH:  100,
		placement: theme.BarPlacement{Position: theme.BarBottom},
		destroyed: false,
	}
	m.progress.Store(1000)
	if got := m.cardRectLocked(); got != (rect{x: 0, y: 0, w: 120, h: 100}) {
		t.Fatalf("settled card = %+v", got)
	}

	// After a page swap the surface is larger than the card: the card stays on
	// its anchor and at the bar-side edge.
	m.surfaceW, m.surfaceH = 170, 300
	if got := m.cardRectLocked(); got != (rect{x: 50, y: 200, w: 120, h: 100}) {
		t.Fatalf("padded right card = %+v, want x=50 y=200", got)
	}
	m.anchor = AnchorCenter
	if got := m.cardRectLocked(); got != (rect{x: 25, y: 200, w: 120, h: 100}) {
		t.Fatalf("centered padded card = %+v, want x=25 y=200", got)
	}
	m.anchor = AnchorLeft
	if got := m.cardRectLocked(); got != (rect{x: 0, y: 200, w: 120, h: 100}) {
		t.Fatalf("left padded card = %+v, want x=0 y=200", got)
	}
}

func TestInputRectFollowsTheAnchor(t *testing.T) {
	for _, test := range []struct {
		anchor Anchor
		wantX  int32
	}{
		{AnchorLeft, 0},
		{AnchorCenter, 25},
		{AnchorRight, 50},
	} {
		m := &Menu{
			cardWidth: 120,
			height:    100,
			surfaceW:  170,
			surfaceH:  300,
			placement: theme.BarPlacement{Position: theme.BarBottom},
			anchor:    test.anchor,
		}
		x, y, width, height := m.inputRectLocked()
		if x != test.wantX || y != 200 || width != 120 || height != 100 {
			t.Fatalf("anchor %v input rect = (%d, %d, %d, %d), want (%d, 200, 120, 100)",
				test.anchor, x, y, width, height, test.wantX)
		}
	}
}

func TestAnchoredLeftSettlesBySection(t *testing.T) {
	tests := []struct {
		name        string
		anchor      Anchor
		screenWidth int32
		cardWidth   int32
		want        int32
	}{
		{"right is flush", AnchorRight, 1920, 400, 1520},
		{"center", AnchorCenter, 1920, 400, 760},
		{"left is flush", AnchorLeft, 1920, 400, 0},
		{"narrow output keeps a left card flush", AnchorLeft, 400, 390, 0},
		{"narrow output keeps a right card flush", AnchorRight, 400, 390, 10},
		{"exact fit", AnchorCenter, 400, 400, 0},
		{"wider than the output clamps to zero", AnchorLeft, 400, 460, 0},
		{"wider than the output clamps a right card", AnchorRight, 400, 460, 0},
		{"unknown screen width", AnchorLeft, 0, 400, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := anchoredLeft(test.anchor, test.screenWidth, test.cardWidth); got != test.want {
				t.Fatalf("anchoredLeft(%v, %d, %d) = %d, want %d",
					test.anchor, test.screenWidth, test.cardWidth, got, test.want)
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

	// A settled card fills its surface, so rows start after the border, the
	// header and the header gap.
	firstTop := theme.MenuBorderWidth + theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	tests := []struct {
		name   string
		y      int32
		wantID string
		wantOK bool
	}{
		{"header", theme.MenuBorderWidth + 4, "", false},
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
	got, ok := m.itemAtLocked(10, theme.MenuBorderWidth)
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

	m2 := &Menu{open: true, height: theme.WifiMenuMaxHeight, prompt: &prompt{}}
	m2.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m2.prompt == nil || !m2.promptAnim.active {
		t.Fatal("Escape did not start the prompt collapse")
	}
	m2.finishPromptCollapse(m2.promptAnim.start)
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

func TestCatcherPlacementOnFractionalOutput(t *testing.T) {
	const catcherH, estimatedH = 960, 720
	for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		m := &Menu{open: true, scale: 2, popupX: 100, cardWidth: 300, height: 180,
			placement: theme.BarPlacement{Position: edge, Height: 28, Margin: 30}}
		opts := m.catcherOptions()
		if opts.Anchor != 15 || opts.Width != 0 || opts.Height != 0 || opts.Scale != 1 || !opts.SingleBuffer ||
			opts.Layer != wl.LayerTop || opts.Keyboard != wl.KeyboardNone || opts.ExclusiveZone != -1 ||
			opts.MarginTop != 0 || opts.MarginLeft != 0 || opts.MarginRight != 0 || opts.MarginBottom != 0 {
			t.Fatalf("catcher options = %+v", opts)
		}
		top, bottom := m.barOffsets()
		if opts.InputExcludeTop != top || opts.InputExcludeBottom != bottom || top+bottom != 58 {
			t.Fatalf("catcher exclusions = %+v", opts)
		}
		for _, isPrompt := range []bool{false, true} {
			button := uint32(wl.BtnLeft)
			h := m.height
			if isPrompt {
				m.prompt = &prompt{}
				button = wl.BtnRight
				h = m.promptCardHeight(false)
			}
			y := int32(58)
			if edge == theme.BarBottom {
				y = catcherH - 58 - h
			}
			if m.catcherPressOn(110, y-1, catcherH, button) || !m.catcherPressOn(110, y, catcherH, button) ||
				!m.catcherPressOn(110, y+h-1, catcherH, button) || m.catcherPressOn(110, y+h, catcherH, button) {
				t.Fatalf("edge %v prompt %t: wrong logical hit band [%d,%d)", edge, isPrompt, y, y+h)
			}
			if edge == theme.BarBottom && m.catcherPressOn(110, y+h-1, estimatedH, button) {
				t.Fatal("bottom hit did not follow configured height")
			}
		}
	}
}

func TestLogicalCardHeightCap(t *testing.T) {
	for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		placement := theme.BarPlacement{Position: edge, Height: 28, Margin: 30}
		for _, tc := range []struct{ height, want int32 }{{0, 900}, {50, 1}, {864, 864 - 58 - theme.MenuScreenSideInset}, {1536, 900}} {
			if got := cardHeightLimit(900, tc.height, placement); got != tc.want {
				t.Fatalf("height %d: got %d, want %d", tc.height, got, tc.want)
			}
		}
	}
}
