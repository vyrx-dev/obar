package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestSegmentedTabGeometryAndHitTesting(t *testing.T) {
	faces := calendarChevronFaces(t, false)
	faces.TitleRegular, _ = render.LoadFace(theme.WorkspaceFontPattern, 13)
	m := &Menu{faces: faces}
	card := rect{x: 0, y: 0, w: 460, h: 200}
	item := Item{
		Pinned:    true,
		Height:    theme.GitHubTabHeight,
		Tabs:      []Tab{{Label: "Notifications", ID: "tab:one"}, {Label: "Activity", ID: "tab:two"}},
		ActiveTab: 0,
	}
	if itemHeight(item) != theme.GitHubTabHeight {
		t.Fatalf("tab height = %d", itemHeight(item))
	}
	left, width := tabRects(card, int32(len(item.Tabs)))
	if left != 0 || width != 230 {
		t.Fatalf("tab rects = %d/%d, want 0/230", left, width)
	}
	if got := int32(len(item.Tabs)) * width; got != card.w {
		t.Fatalf("tabs span %d, want full width %d", got, card.w)
	}

	hit, ok := m.tabsHit(item, card, 0, 15, 20)
	if !ok || hit.ID != "tab:one" || !hit.KeepOpen {
		t.Fatalf("first half hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 240, 20)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("second half hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 5, 20)
	if !ok || hit.ID != "tab:one" {
		t.Fatal("a press at the card edge did not hit the first tab")
	}
	if _, ok := m.tabsHit(item, card, 0, 15, 40); ok {
		t.Fatal("a press below the tab control hit a tab")
	}
}

func TestActionRowHitTesting(t *testing.T) {
	item := Item{
		ActionRow:  true,
		Height:     theme.MenuRowHeight,
		ActionID:   "refresh",
		ActionIcon: 0xf0450,
		ActionID2:  "mark",
	}
	card := rect{x: 0, y: 0, w: 460, h: 100}
	m := &Menu{}
	if itemHeight(item) != theme.MenuRowHeight {
		t.Fatalf("action row height = %d", itemHeight(item))
	}
	// Refresh is the rightmost 28 px box at a 14 px inset.
	hit, ok := m.actionRowHit(item, card, 10, 460-14-14, 24)
	if !ok || hit.ID != "refresh" {
		t.Fatalf("refresh hit = %+v/%v", hit, ok)
	}
	hit, ok = m.actionRowHit(item, card, 10, 460-14-28-6-14, 24)
	if !ok || hit.ID != "mark" {
		t.Fatalf("mark hit = %+v/%v", hit, ok)
	}
	if _, ok := m.actionRowHit(item, card, 10, 200, 24); ok {
		t.Fatal("a press on empty action-row space hit a button")
	}
}

func TestPinnedTabAndActionRowsStayAtTheTop(t *testing.T) {
	items := []Item{
		{Pinned: true, Height: theme.GitHubTabHeight, Tabs: []Tab{{Label: "a", ID: "a"}}},
		{Pinned: true, Height: theme.MenuRowHeight, ActionRow: true},
		{Height: 60},
	}
	if got := pinnedCount(items); got != 2 {
		t.Fatalf("pinned count = %d, want tabs and action row", got)
	}
}

func TestSegmentedControlActiveFill(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.GitHubMenuWidth, theme.GitHubMenuMaxHeight)
	m.SetBarInset(theme.MenuBarSideInset)
	m.SetItems(Header{}, []Item{{
		Pinned:    true,
		Height:    theme.GitHubTabHeight,
		Tabs:      []Tab{{Label: "Notifications", ID: "n"}, {Label: "Activity", ID: "a"}},
		ActiveTab: 0,
	}})
	canvas := drawSlideTest(m, theme.GitHubMenuWidth, m.height)
	card := m.cardRectLocked()
	activeX := card.x + 18
	inactiveX := card.x + theme.GitHubMenuWidth/2 + 10
	if got := redAt(canvas, activeX, 4); got != theme.MenuSelectedBackground.R {
		t.Fatalf("active half red = %d, want %d", got, theme.MenuSelectedBackground.R)
	}
	if got := redAt(canvas, inactiveX, 4); got != theme.MenuBackground.R {
		t.Fatalf("inactive half red = %d, want %d", got, theme.MenuBackground.R)
	}
}
