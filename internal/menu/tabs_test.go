package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestTabBarHitTesting(t *testing.T) {
	faces := calendarChevronFaces(t, false)
	faces.TitleRegular, _ = render.LoadFace(theme.WorkspaceFontPattern, 13)
	m := &Menu{faces: faces}
	card := rect{x: 0, y: 0, w: 460, h: 220}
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
	lefts, widths := m.tabLabelRects(item, card, 1)
	if lefts[0] != 14 || lefts[1] <= lefts[0]+widths[0] {
		t.Fatalf("tab label rects = %v/%v", lefts, widths)
	}
	if gap := lefts[1] - (lefts[0] + widths[0]); gap != 24 {
		t.Fatalf("tab gap = %d, want 24", gap)
	}

	hit, ok := m.tabsHit(item, card, 0, lefts[0]+2, 20)
	if !ok || hit.ID != "tab:one" || !hit.KeepOpen {
		t.Fatalf("first tab hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, lefts[1]+2, 20)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("second tab hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 460-14-14, 20)
	if !ok || hit.ID != "refresh" {
		t.Fatalf("refresh hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 460-14-28-6-14, 20)
	if !ok || hit.ID != "mark" {
		t.Fatalf("mark hit = %+v/%v", hit, ok)
	}
	if _, ok := m.tabsHit(item, card, 0, lefts[0]+2, 48); ok {
		t.Fatal("a press below the tab header hit a tab")
	}
}

func TestPinnedTabBarStaysAtTheTop(t *testing.T) {
	items := []Item{
		{Pinned: true, Height: theme.GitHubTabHeight, Tabs: []Tab{{Label: "a", ID: "a"}}},
		{Height: 60},
		{Height: 60},
	}
	if got := pinnedCount(items); got != 1 {
		t.Fatalf("pinned count = %d, want the tab bar", got)
	}
}
