package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func githubScrollItems(rows int) []Item {
	items := []Item{
		{Pinned: true, Height: theme.GitHubTabHeight, Tabs: []Tab{{Label: "Notifications", ID: "n"}, {Label: "Activity", ID: "a"}}},
		{Pinned: true, Height: theme.MenuRowHeight, ActionRow: true},
	}
	for index := 0; index < rows; index++ {
		items = append(items, Item{ID: "row", Height: theme.GitHubFeedRowHeight})
	}
	return items
}

func TestGitHubCardWheelScrollsBodyRows(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.GitHubMenuWidth, theme.GitHubMenuMaxHeight)
	m.SetBarInset(theme.MenuBarSideInset)
	m.SetMaxHeight(theme.GitHubMenuMaxHeight)
	m.SetItems(Header{}, githubScrollItems(10))
	if !scrollIndicatorVisible(m.header, m.items, m.height, true, false) {
		t.Fatalf("activity rows do not overflow the %d px card", m.height)
	}
	if m.scroll != 0 {
		t.Fatalf("initial scroll = %d", m.scroll)
	}
	m.handleScroll(100, m.cardRectLocked().y+80, 1)
	if m.scroll != 1 {
		t.Fatalf("wheel down scroll = %d, want 1", m.scroll)
	}
	m.handleScroll(100, m.cardRectLocked().y+80, -1)
	if m.scroll != 0 {
		t.Fatalf("wheel up scroll = %d, want 0", m.scroll)
	}
	m.handleScroll(100, m.cardRectLocked().y+80, 99)
	maxScroll := int32(len(m.items)) - pinnedCount(m.items) - bodyVisibleCount(m.header, m.items, m.height-m.contentPadsLocked())
	if m.scroll != maxScroll {
		t.Fatalf("clamped scroll = %d, want %d", m.scroll, maxScroll)
	}
	m.handleScroll(100, m.cardRectLocked().y+80, 1)
	if m.scroll != maxScroll {
		t.Fatalf("end clamp = %d, want %d", m.scroll, maxScroll)
	}
}

func TestGitHubScrollIndicatorOnlyWhenOverflowing(t *testing.T) {
	items := githubScrollItems(2)
	height := cardHeight(Header{}, items)
	if scrollIndicatorVisible(Header{}, items, height, true, false) {
		t.Fatal("a short GitHub card reported an overflow")
	}
	if !scrollIndicatorVisible(Header{}, githubScrollItems(10), theme.GitHubMenuMaxHeight, true, false) {
		t.Fatal("a long GitHub card did not report an overflow")
	}
}

func TestGitHubPageSwapResetsScroll(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.GitHubMenuWidth, theme.GitHubMenuMaxHeight)
	m.SetBarInset(theme.MenuBarSideInset)
	m.SetMaxHeight(theme.GitHubMenuMaxHeight)
	m.SetItems(Header{}, githubScrollItems(10))
	m.handleScroll(100, m.cardRectLocked().y+80, 3)
	if m.scroll == 0 {
		t.Fatal("scroll did not move")
	}
	m.ResetScroll()
	if m.scroll != 0 {
		t.Fatalf("page swap scroll = %d, want 0", m.scroll)
	}
}
