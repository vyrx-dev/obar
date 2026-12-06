package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func testTabMenu(t *testing.T) *Menu {
	t.Helper()
	faces := calendarChevronFaces(t, false)
	faces.TitleRegular, _ = render.LoadFace(theme.WorkspaceFontPattern, 13)
	return &Menu{faces: faces}
}

func TestCompactTabChipsAndHitTesting(t *testing.T) {
	m := testTabMenu(t)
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
	lefts, widths := m.tabChips(item, card, 1)
	if lefts[0] != 14 || widths[0] <= 28 {
		t.Fatalf("first chip = %d/%d", lefts[0], widths[0])
	}
	if gap := lefts[1] - (lefts[0] + widths[0]); gap != 8 {
		t.Fatalf("chip gap = %d, want 8", gap)
	}
	if total := lefts[1] + widths[1]; total >= card.w-84 {
		t.Fatalf("chips span %d, want compact left group", total)
	}

	hit, ok := m.tabsHit(item, card, 0, lefts[0]+2, 20)
	if !ok || hit.ID != "tab:one" || !hit.KeepOpen {
		t.Fatalf("first chip hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, lefts[1]+2, 20)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("second chip hit = %+v/%v", hit, ok)
	}
	if _, ok := m.tabsHit(item, card, 0, 5, 20); ok {
		t.Fatal("a press left of the chips hit a tab")
	}
	if _, ok := m.tabsHit(item, card, 0, lefts[0]+2, 40); ok {
		t.Fatal("a press below the chip row hit a tab")
	}
	hit, ok = m.tabsHit(item, card, 0, 460-14-14, 20)
	if !ok || hit.ID != "refresh" {
		t.Fatalf("refresh hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 460-14-28-6-14, 20)
	if !ok || hit.ID != "mark" {
		t.Fatalf("mark hit = %+v/%v", hit, ok)
	}
}

func TestPinnedCompactHeaderStaysAtTheTop(t *testing.T) {
	items := []Item{
		{Pinned: true, Height: theme.GitHubTabHeight, Tabs: []Tab{{Label: "a", ID: "a"}}},
		{Height: 60},
	}
	if got := pinnedCount(items); got != 1 {
		t.Fatalf("pinned count = %d, want the header", got)
	}
}
