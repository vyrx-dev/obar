package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestTabBarHitTesting(t *testing.T) {
	card := rect{x: 0, y: 0, w: 460, h: 200}
	item := Item{
		Pinned:     true,
		Height:     theme.GitHubTabHeight,
		Tabs:       []Tab{{Label: "Notifications", ID: "tab:one"}, {Label: "Activity", ID: "tab:two"}},
		ActiveTab:  0,
		ActionID:   "refresh",
		ActionIcon: 0xf0450,
		ActionID2:  "mark",
	}
	if itemHeight(item) != theme.GitHubTabHeight {
		t.Fatalf("tab height = %d", itemHeight(item))
	}

	hit, ok := tabsHit(item, card, 0, 100, 18)
	if !ok || hit.ID != "tab:one" || !hit.KeepOpen {
		t.Fatalf("first tab hit = %+v/%v", hit, ok)
	}
	hit, ok = tabsHit(item, card, 0, 300, 18)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("second tab hit = %+v/%v", hit, ok)
	}
	// Refresh is the rightmost 28 px box at 14 px padding.
	hit, ok = tabsHit(item, card, 0, 460-14-14, 18)
	if !ok || hit.ID != "refresh" {
		t.Fatalf("refresh hit = %+v/%v", hit, ok)
	}
	hit, ok = tabsHit(item, card, 0, 460-14-28-6-14, 18)
	if !ok || hit.ID != "mark" {
		t.Fatalf("mark hit = %+v/%v", hit, ok)
	}
	if _, ok := tabsHit(item, card, 0, 100, 40); ok {
		t.Fatal("a press below the tab bar hit a tab")
	}
}

func TestPinnedTabBarStaysAtTheTop(t *testing.T) {
	items := []Item{
		{Pinned: true, Height: theme.GitHubTabHeight, Tabs: []Tab{{Label: "a", ID: "a"}}},
		{Height: 52},
		{Height: 52},
	}
	if got := pinnedCount(items); got != 1 {
		t.Fatalf("pinned count = %d, want the tab bar", got)
	}
}
