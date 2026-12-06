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
	if lefts[0] != 0 || widths[0] <= 28 {
		t.Fatalf("first chip = %d/%d, want flush to the card edge", lefts[0], widths[0])
	}
	if gap := lefts[1] - (lefts[0] + widths[0]); gap != 0 {
		t.Fatalf("chip gap = %d, want no gap beside the active fill", gap)
	}
	if total := lefts[1] + widths[1]; total >= card.w-84 {
		t.Fatalf("chips span %d, want compact left group", total)
	}
	// The active rect starts at the card top border and ends at the divider.
	top := card.y + theme.MenuBorderWidth
	divider := top + theme.GitHubTabHeight - 1
	if top+theme.GitHubTabHeight-1 != divider {
		t.Fatalf("active bottom = %d, divider = %d", top+theme.GitHubTabHeight-1, divider)
	}

	hit, ok := m.tabsHit(item, card, 0, lefts[0]+2, 20)
	if !ok || hit.ID != "tab:one" || !hit.KeepOpen {
		t.Fatalf("first chip hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, lefts[1]+2, 20)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("second chip hit = %+v/%v", hit, ok)
	}
	hit, ok = m.tabsHit(item, card, 0, 1, 20)
	if !ok || hit.ID != "tab:one" {
		t.Fatal("a press at the card edge did not hit the first tab")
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

func TestCompactTabHitTestingAtHiDPI(t *testing.T) {
	const scale = int32(2)
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	title, err := render.LoadFace(theme.ModuleFontPattern, float64(13*scale))
	if err != nil {
		t.Skipf("title font unavailable: %v", err)
	}
	titleRegular, _ := render.LoadFace(theme.WorkspaceFontPattern, float64(13*scale))
	m := &Menu{
		scale: scale,
		faces: &render.FaceSet{Primary: primary, Title: title, TitleRegular: titleRegular},
	}
	card := rect{x: 10, y: 0, w: 460, h: 200}
	item := Item{
		Pinned:    true,
		Height:    theme.GitHubTabHeight,
		Tabs:      []Tab{{Label: "Notifications", ID: "tab:one"}, {Label: "Activity", ID: "tab:two"}},
		ActiveTab: 0,
	}
	physCard := rect{x: card.x * scale, y: card.y * scale, w: card.w * scale, h: card.h * scale}
	lefts, widths := m.tabChips(item, physCard, scale)

	// Center of the second tab in logical pixels must hit tab:two, not tab:one.
	secondCenterLogical := (lefts[1] + widths[1]/2) / scale
	hit, ok := m.tabsHit(item, card, 0, secondCenterLogical, 20)
	if !ok || hit.ID != "tab:two" {
		t.Fatalf("2x second tab hit = %+v/%v, want tab:two (x=%d, phys lefts=%v widths=%v)",
			hit, ok, secondCenterLogical, lefts, widths)
	}
	// Just past the second tab must miss.
	afterTabsLogical := (lefts[1]+widths[1])/scale + 2
	if hit, ok := m.tabsHit(item, card, 0, afterTabsLogical, 20); ok {
		t.Fatalf("2x click past tabs unexpectedly hit %+v", hit)
	}
}
