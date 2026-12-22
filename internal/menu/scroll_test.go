package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Single-axis inputs for menu tests that do not need a gesture sequence.
func (m *Menu) handleScroll(x, y int32, notches int) {
	m.handleAxisScroll(x, y, wl.ScrollEvent{Notches: notches})
}

func (m *Menu) handleHorizontalScroll(x, y int32, notches int, first bool) {
	m.handleAxisScroll(x, y, wl.ScrollEvent{Notches: notches, Horizontal: true, First: first})
}

// shortBatteryItems is the battery card: three 34 px power-profile rows and no
// header. The card fits them, so it must never show a scrollbar.
func shortBatteryItems() []Item {
	return []Item{
		{ID: "performance", Label: "performance", Height: 34},
		{ID: "balanced", Label: "balanced", Height: 34},
		{ID: "power-saver", Label: "power-saver", Height: 34},
	}
}

// wifiItems is shaped like the Wi-Fi card: a titled header, a pinned current
// block and a section label before the scrollable list.
func wifiItems(rows int) []Item {
	items := []Item{
		{ID: "current", Label: "Airtel_vish_0449", Height: 54, Inset: true, Pinned: true},
		{ID: "networks", Label: "networks", Section: true},
	}
	for index := 0; index < rows; index++ {
		items = append(items, Item{ID: "row", Label: "network", Height: 42})
	}
	return items
}

func TestScrollIndicatorHiddenWhenContentFits(t *testing.T) {
	items := shortBatteryItems()
	height := cardHeight(Header{}, items)
	if scrollIndicatorVisible(Header{}, items, height, true, false) {
		t.Fatalf("short card reported an overflow at %d px", height)
	}

	// A volume main page or a device picker that fits is also silent, and so
	// is a row list that fills the card exactly.
	exact := make([]Item, 4)
	for index := range exact {
		exact[index] = Item{ID: "row"}
	}
	if scrollIndicatorVisible(Header{}, exact, cardHeight(Header{}, exact), true, false) {
		t.Fatal("an exactly filled card reported an overflow")
	}
}

func TestScrollIndicatorShownWhenContentOverflows(t *testing.T) {
	items := make([]Item, 5)
	for index := range items {
		items[index] = Item{ID: "row"}
	}
	fits := cardHeight(Header{}, items[:4])
	if !scrollIndicatorVisible(Header{}, items, fits, true, false) {
		t.Fatal("one row past the card did not report an overflow")
	}

	// The Wi-Fi-shaped card overflows six 42 px rows at its 372 px cap.
	wifi := wifiItems(6)
	if !scrollIndicatorVisible(Header{Title: "wifi"}, wifi, theme.WifiMenuMaxHeight, true, false) {
		t.Fatal("six Wi-Fi rows at the 372 px cap did not report an overflow")
	}
	// A short Wi-Fi list fits, so the same card shows nothing.
	short := wifiItems(3)
	total := cardHeight(Header{Title: "wifi"}, short)
	if scrollIndicatorVisible(Header{Title: "wifi"}, short, total, true, false) {
		t.Fatalf("a three-row Wi-Fi list reported an overflow at %d px", total)
	}
}

func TestScrollIndicatorWaitsForTheSettledCard(t *testing.T) {
	items := wifiItems(6)
	// A card still sliding in is measured shorter than its settled size and
	// must not draw the indicator.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, 40, false, false) {
		t.Fatal("indicator drawn during the open slide")
	}
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, false, false) {
		t.Fatal("indicator drawn mid-morph with the settled height")
	}
	// The password prompt covers the list; no indicator behind it.
	if scrollIndicatorVisible(Header{Title: "wifi"}, items, theme.WifiMenuMaxHeight, true, true) {
		t.Fatal("indicator drawn under the password prompt")
	}
}

// TestScrollableCardEndsAtItsLastFullRow: a capped card shrinks to a whole
// number of rows, so the last fully visible row is flush with the bottom and
// no dead band is left for the scroll indicator to hide in.
func TestScrollableCardEndsAtItsLastFullRow(t *testing.T) {
	header := Header{Title: "wifi"}
	items := wifiItems(20)
	m := &Menu{maxHeight: theme.WifiMenuMaxHeight}
	height := m.clampedCardHeightLocked(header, items)
	if height > theme.WifiMenuMaxHeight {
		t.Fatalf("height = %d, want <= %d", height, theme.WifiMenuMaxHeight)
	}
	prefix := int(pinnedCount(items))
	visible := bodyVisibleCount(header, items, height)
	if visible <= 0 || prefix+int(visible) >= len(items) {
		t.Fatalf("visible body rows = %d, want a non-empty clipped list", visible)
	}
	want := cardHeight(header, items[:prefix+int(visible)])
	if height != want {
		t.Fatalf("height = %d, want the last full row at %d", height, want)
	}
	next := itemHeight(items[prefix+int(visible)])
	if height+next <= theme.WifiMenuMaxHeight {
		t.Fatalf("height = %d leaves room for another %d px row", height, next)
	}
}

func TestMenuAxisScrollRoutingTable(t *testing.T) {
	t.Run("layout_editor_clamps_and_ignores_horizontal", func(t *testing.T) {
		m := layoutTestMenu(t, theme.BarTop)
		m.height = 180
		m.surfaceH = m.height
		m.publishDrawStateLocked()
		before := m.drawState.Load()
		// Scrolling up at top is clamped and must not republish.
		m.handleScroll(10, 10, -1)
		if m.layout.scroll != 0 || m.drawState.Load() != before {
			t.Fatalf("clamped layout scroll republished: scroll=%d", m.layout.scroll)
		}
		// Horizontal scroll is ignored in layout editor.
		m.handleHorizontalScroll(10, 10, 2, true)
		if m.layout.scroll != 0 || m.drawState.Load() != before {
			t.Fatalf("horizontal scroll moved layout editor: scroll=%d", m.layout.scroll)
		}
		// Vertical down advances when layout overflows.
		m.handleAxisScroll(10, 10, wl.ScrollEvent{Notches: 1, Secondary: true})
		if m.layout.scroll != 1 || m.drawState.Load() == before {
			t.Fatalf("vertical down in layout editor = %d, want 1", m.layout.scroll)
		}
	})

	t.Run("commit_on_release_slider_and_disabled_slider", func(t *testing.T) {
		items := []Item{
			{ID: "limit", Label: "Charge limit", Slider: true, SliderCommitOnRelease: true, Level: 80, SliderStep: 5, SliderMin: 50, SliderMax: 100},
			{ID: "disabled", Label: "Locked", Slider: true, SliderCommitOnRelease: true, Disabled: true, Level: 80, SliderStep: 5, SliderMin: 50, SliderMax: 100},
		}
		m := sliderTestMenu(items)
		var gotID string
		var gotLevel int
		calls := 0
		m.onLevel = func(id string, level int) {
			calls++
			gotID, gotLevel = id, level
		}
		// Horizontal scroll over slider is ignored.
		m.handleHorizontalScroll(10, theme.MenuBorderWidth+8, -1, true)
		if calls != 0 {
			t.Fatalf("horizontal scroll changed commit slider: %d calls", calls)
		}
		// Vertical up (-1) raises level by Step.
		m.handleAxisScroll(10, theme.MenuBorderWidth+8, wl.ScrollEvent{Notches: -1, Secondary: true})
		if calls != 1 || gotID != "limit" || gotLevel != 85 {
			t.Fatalf("vertical slider step = (%q, %d, calls=%d), want (limit, 85, 1)", gotID, gotLevel, calls)
		}
		// Disabled slider does not fire onLevel.
		secondY := theme.MenuBorderWidth + itemHeight(items[0]) + 8
		m.handleScroll(10, secondY, -1)
		if calls != 1 {
			t.Fatalf("disabled slider fired onLevel (%d calls)", calls)
		}
	})

	t.Run("ordinary_slider_and_split_rows", func(t *testing.T) {
		items := []Item{
			{ID: "stream:1", Label: "Music", Slider: true, Level: 50},
			splitTestItem(),
		}
		m := sliderTestMenu(items)
		type stepCall struct {
			id      string
			notches int
		}
		var steps []stepCall
		m.onLevelStep = func(id string, notches int) {
			steps = append(steps, stepCall{id, notches})
		}
		// Ordinary slider: Y calls onLevelStep, X ignored.
		m.handleHorizontalScroll(20, theme.MenuBorderWidth+8, 1, true)
		m.handleAxisScroll(20, theme.MenuBorderWidth+8, wl.ScrollEvent{Notches: -2, Secondary: true})
		if len(steps) != 1 || steps[0] != (stepCall{"stream:1", -2}) {
			t.Fatalf("ordinary slider steps = %+v, want [{stream:1 -2}]", steps)
		}
		// Split row level track & mute zone call onLevelStep; X ignored; disabled ignored.
		splitTop := itemHeight(items[0])
		levelY := splitTop + splitLevelY()
		leftX := splitColumnX(m.cardWidth, 0) + 4
		m.handleHorizontalScroll(leftX, levelY, 1, true)
		m.handleAxisScroll(leftX, levelY, wl.ScrollEvent{Notches: 1, Secondary: true})
		if len(steps) != 2 || steps[1] != (stepCall{"level:output", 1}) {
			t.Fatalf("split mute zone steps = %+v, want second {level:output 1}", steps)
		}
		trackX, _ := m.splitTrackX(m.cardWidth, 1, items[1].Right.Percent)
		m.handleScroll(m.cardRectLocked().x+trackX+4, levelY, -1)
		if len(steps) != 3 || steps[2] != (stepCall{"level:input", -1}) {
			t.Fatalf("split track zone steps = %+v, want third {level:input -1}", steps)
		}
		// Disabled split level ignores step.
		m.items[1].Left.LevelDisabled = true
		m.handleScroll(leftX, levelY, 1)
		if len(steps) != 3 {
			t.Fatalf("disabled split column stepped: %+v", steps)
		}
	})

	t.Run("list_body_scroll_and_calendar_rejection", func(t *testing.T) {
		items := wifiItems(12)
		m := &Menu{
			open:      true,
			scale:     1,
			header:    Header{Title: "wifi"},
			items:     items,
			cardWidth: theme.MenuWidth,
			maxHeight: theme.WifiMenuMaxHeight,
		}
		m.height = m.clampedCardHeightLocked(m.header, m.items)
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		m.publishDrawStateLocked()
		before := m.drawState.Load()

		// Zero notches and clamped top scroll do not republish.
		m.handleScroll(10, 10, 0)
		m.handleScroll(10, 10, -1)
		if m.scroll != 0 || m.drawState.Load() != before {
			t.Fatalf("clamped list scroll republished: scroll=%d", m.scroll)
		}
		// Horizontal scroll is ignored on lists.
		m.handleHorizontalScroll(10, 10, 1, true)
		if m.scroll != 0 || m.drawState.Load() != before {
			t.Fatalf("horizontal scroll moved list: scroll=%d", m.scroll)
		}
		// Vertical scroll moves list down and publishes.
		m.handleAxisScroll(10, 10, wl.ScrollEvent{Notches: 2, Secondary: true})
		if m.scroll != 2 || m.drawState.Load() == before {
			t.Fatalf("list vertical scroll = %d, want 2", m.scroll)
		}
		// Calendar rejects both axes.
		m.calendar = &calendarState{}
		afterList := m.drawState.Load()
		m.handleScroll(10, 10, 1)
		m.handleHorizontalScroll(10, 10, 1, true)
		if m.scroll != 2 || m.drawState.Load() != afterList {
			t.Fatalf("calendar allowed scroll: scroll=%d", m.scroll)
		}
	})
}
