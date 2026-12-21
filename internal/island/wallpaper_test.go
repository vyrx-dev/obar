package island

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestWallpaperFilteringSearchAndInitialSelection(t *testing.T) {
	items := []WallpaperItem{
		{Path: "/w/alpha.png", Name: "alpha.png", Size: 1, ModTime: 1},
		{Path: "/w/beta.jpg", Name: "beta.jpg", Size: 2, ModTime: 2},
		{Path: "/w/Gamma.png", Name: "Gamma.png", Size: 3, ModTime: 3},
	}
	state := newWallpaperState(1)
	state.setItems(items, "/w/beta.jpg")
	if got := state.selectedPath(); got != "/w/beta.jpg" {
		t.Fatalf("active initial selection = %q, want beta", got)
	}
	if state.index != 1 {
		t.Fatalf("active initial index = %d, want 1", state.index)
	}
	// Missing active path falls back to the first filtered match on an initial scan.
	fresh := newWallpaperState(1)
	fresh.setItems(items, "/w/missing.png")
	if fresh.index != 0 || fresh.selectedPath() != "/w/alpha.png" {
		t.Fatalf("fallback initial selection = index %d path %q", fresh.index, fresh.selectedPath())
	}
	// Case-insensitive substring over complete filename.
	state.setQuery("amm")
	if len(state.matches) != 1 || state.selectedPath() != "/w/Gamma.png" {
		t.Fatalf("filtered matches = %v selected %q", state.matches, state.selectedPath())
	}
	state.setQuery(".jpg")
	if len(state.matches) != 1 || state.selectedPath() != "/w/beta.jpg" {
		t.Fatalf("extension filter = %v selected %q", state.matches, state.selectedPath())
	}
	// Query change preserves focused path when still matched and otherwise
	// selects the first filtered match.
	state.setQuery("")
	state.index = 1
	state.setQuery(".png")
	if state.selectedPath() != "/w/alpha.png" {
		t.Fatalf("fallback after filter = %q, want alpha", state.selectedPath())
	}
	state.setQuery("")
	state.index = 2
	state.setQuery(".png")
	if state.selectedPath() != "/w/Gamma.png" {
		t.Fatalf("preserved focused path = %q, want Gamma", state.selectedPath())
	}
	// Zero matches have no selected path.
	state.setQuery("zzz")
	if len(state.matches) != 0 || state.selectedPath() != "" {
		t.Fatalf("zero matches = %v path %q", state.matches, state.selectedPath())
	}
}

func TestWallpaperQueryUTF8EditingAndLimit(t *testing.T) {
	query := ""
	for _, r := range "aé中" {
		next, ok := appendWallpaperQueryRune(query, r)
		if !ok {
			t.Fatalf("printable rune %q rejected", r)
		}
		query = next
	}
	if query != "aé中" || utf8.RuneCountInString(query) != 3 {
		t.Fatalf("query = %q runes=%d", query, utf8.RuneCountInString(query))
	}
	if _, ok := appendWallpaperQueryRune(query, '\n'); ok {
		t.Fatal("control rune accepted")
	}
	if _, ok := appendWallpaperQueryRune(query, 0x7f); ok {
		t.Fatal("DEL control rune accepted")
	}
	removed, changed := backspaceWallpaperQuery(query)
	if !changed || removed != "aé" {
		t.Fatalf("backspace = %q changed=%v, want aé", removed, changed)
	}
	removed, _ = backspaceWallpaperQuery(removed)
	if removed != "a" {
		t.Fatalf("second backspace = %q, want a", removed)
	}
	if removed, changed := backspaceWallpaperQuery(""); changed || removed != "" {
		t.Fatalf("empty backspace = %q/%v", removed, changed)
	}
	query = ""
	for i := 0; i < wallpaperSearchLimit; i++ {
		next, ok := appendWallpaperQueryRune(query, rune('a'+i%26))
		if !ok {
			t.Fatalf("rune %d rejected before 64-rune limit", i)
		}
		query = next
	}
	if utf8.RuneCountInString(query) != wallpaperSearchLimit {
		t.Fatalf("query runes = %d, want %d", utf8.RuneCountInString(query), wallpaperSearchLimit)
	}
	if got, ok := appendWallpaperQueryRune(query, 'x'); ok || got != query {
		t.Fatalf("65th rune accepted or mutated query")
	}
}

func TestWallpaperNavigationWrapShortListsAndSnapSelection(t *testing.T) {
	state := newWallpaperState(1)
	var items []WallpaperItem
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png", "e.png"} {
		items = append(items, WallpaperItem{Path: "/w/" + name, Name: name})
	}
	state.setItems(items, "")
	now := testBase
	if !state.moveBy(1, now, true) || state.index != 1 || !state.animation.active {
		t.Fatalf("next = index %d active %v", state.index, state.animation.active)
	}
	if state.animation.offsetAt(now) != 1 {
		t.Fatalf("animation start offset = %v, want 1", state.animation.offsetAt(now))
	}
	// Left from index 0 wraps to last without a huge discontinuous animation.
	state.stopAnimation()
	state.index = 0
	if !state.moveBy(-1, now, true) || state.index != 4 {
		t.Fatalf("wrap prev = index %d", state.index)
	}
	if !state.animation.active || state.animation.from != -1 {
		t.Fatalf("wrap prev animation = %+v", state.animation)
	}
	// Page move wraps by 3 and snaps.
	state.stopAnimation()
	state.index = 0
	if !state.moveBy(3, now, false) || state.index != 3 {
		t.Fatalf("page down = index %d", state.index)
	}
	if state.animation.active {
		t.Fatal("page move left animation active")
	}
	state.index = 4
	if !state.moveBy(3, now, false) || state.index != 2 {
		t.Fatalf("page down wrap = index %d, want 2", state.index)
	}
	// Home and End snap absolutely.
	if !state.jumpTo(0, now) || state.index != 0 || state.animation.active {
		t.Fatalf("home = index %d active %v", state.index, state.animation.active)
	}
	if !state.jumpTo(len(state.matches)-1, now) || state.index != 4 {
		t.Fatalf("end = index %d", state.index)
	}
	// Two matches show the other file on the right of the first selection.
	short := newWallpaperState(2)
	short.setItems(items[:2], "")
	rightItem, _, ok := short.slotItem(1)
	if !ok || rightItem.Name != "b.png" {
		t.Fatalf("two-item right slot = %+v ok=%v", rightItem, ok)
	}
	leftItem, _, leftOk := short.slotItem(-1)
	if leftOk {
		t.Fatalf("two-item left slot unexpectedly present: %+v", leftItem)
	}
	// Short lists never duplicate entries in snapshot slots.
	snap := short.snapshot(now, 1, false, "")
	seen := map[string]bool{}
	for _, slot := range snap.Slots {
		if !slot.Present {
			continue
		}
		if seen[slot.Path] {
			t.Fatalf("duplicate short-list slot for %q", slot.Path)
		}
		seen[slot.Path] = true
	}
}

func TestWallpaperActivePathSyncAndFailureRetention(t *testing.T) {
	items := []WallpaperItem{
		{Path: "/w/a.png", Name: "a.png", Size: 10, ModTime: 1},
		{Path: "/w/b.png", Name: "b.png", Size: 20, ModTime: 2},
		{Path: "/w/c.png", Name: "c.png", Size: 30, ModTime: 3},
	}
	state := newWallpaperState(4)
	state.setItems(items, "/w/a.png")
	if state.session != 4 || state.revision != 2 {
		t.Fatalf("session/revision = %d/%d", state.session, state.revision)
	}
	state.index = 2
	state.setQuery("a")
	if state.selectedPath() != "/w/a.png" {
		t.Fatalf("filtered selection = %q", state.selectedPath())
	}
	// Failure is keyed by full metadata and retained across repaint/scroll.
	key := wallPaperKeyFor(items[0], 1)
	state.failed[key] = struct{}{}
	if _, ok := state.failed[key]; !ok {
		t.Fatal("failed key missing")
	}
	state.animation.active = true
	state.index = 2
	state.setQuery("")
	state.animation = wallpaperAnimation{active: false}
	state.prunePreviews()
	// Failed keys outside the new window are evicted, and scrolling back can
	// retry only if it left the retained window.
	if len(state.failed) > 1 {
		t.Fatalf("failed window not bounded: %d", len(state.failed))
	}
}

func TestWallpaperDemandKeysPriorityAndBound(t *testing.T) {
	state := newWallpaperState(1)
	var items []WallpaperItem
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png", "e.png", "f.png", "g.png", "h.png", "i.png"} {
		items = append(items, WallpaperItem{Path: "/w/" + name, Name: name})
	}
	state.setItems(items, "/w/e.png")
	keys, count := state.demandKeys(2)
	if count != wallpaperWindowSize {
		t.Fatalf("demand count = %d, want %d", count, wallpaperWindowSize)
	}
	var got []string
	for i := 0; i < count; i++ {
		if keys[i].Scale != 2 {
			t.Fatalf("key scale = %d, want 2", keys[i].Scale)
		}
		got = append(got, keys[i].Path)
	}
	want := []string{"/w/e.png", "/w/d.png", "/w/f.png", "/w/c.png", "/w/g.png", "/w/b.png", "/w/h.png"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("priority order = %v, want %v", got, want)
	}
	// Edge slots omit missing neighbours rather than wrapping duplicates.
	state.setItems(items[:2], "")
	keys, count = state.demandKeys(1)
	if count != 2 || keys[0].Path != "/w/a.png" || keys[1].Path != "/w/b.png" {
		t.Fatalf("short demand = %d %+v", count, keys)
	}
}

func TestWallpaperCircularSlotMappingForShortAndLongLists(t *testing.T) {
	type mappingCase struct {
		count    int
		expected map[int]int // slot -> match index; missing slots are absent
		steady   int
		animated int
	}
	short := map[int]map[int]int{
		1: {0: 0},
		2: {0: 0, 1: 1},
		3: {0: 0, 1: 1, -1: 2},
		4: {0: 0, 1: 1, -1: 3, 2: 2},
	}
	cases := []mappingCase{
		{count: 1, expected: short[1], steady: 1, animated: 1},
		{count: 2, expected: short[2], steady: 2, animated: 2},
		{count: 3, expected: short[3], steady: 3, animated: 3},
		{count: 4, expected: short[4], steady: 4, animated: 4},
		{count: 5, expected: nil, steady: 5, animated: 5},
		{count: 10, expected: nil, steady: 7, animated: 7},
	}
	for _, tc := range cases {
		items := make([]WallpaperItem, tc.count)
		for i := range items {
			name := fmt.Sprintf("%02d.png", i)
			items[i] = WallpaperItem{Path: "/w/" + name, Name: name, Size: int64(i + 1), ModTime: int64(i + 1)}
		}
		state := newWallpaperState(1)
		state.setItems(items, "")
		if state.index != 0 {
			t.Fatalf("count %d initial index = %d", tc.count, state.index)
		}
		seen := make(map[string]int)
		for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
			item, matchIndex, ok := state.slotItem(slot)
			wantIndex, wantPresent := tc.expected[slot]
			if tc.expected == nil {
				wantPresent = true
				wantIndex = wrapWallpaperIndex(0, slot, tc.count)
			}
			if ok != wantPresent || (ok && matchIndex != wantIndex) || (ok && item.Path != items[wantIndex].Path) {
				t.Fatalf("count %d slot %d = %q/%d ok=%v, want index %d present=%v",
					tc.count, slot, item.Path, matchIndex, ok, wantIndex, wantPresent)
			}
			if ok && tc.count < wallpaperVisibleSlots {
				seen[item.Path]++
				if seen[item.Path] > 1 {
					t.Fatalf("count %d duplicated short-list entry %q", tc.count, item.Path)
				}
			}
		}
		keys, count := state.demandKeys(1)
		if count != tc.steady {
			t.Fatalf("count %d steady demand = %d, want %d (%+v)", tc.count, count, tc.steady, keys[:count])
		}
		state.animation = wallpaperAnimation{active: true, from: 1, started: testBase}
		keys, count = state.demandKeys(1)
		if count != tc.animated {
			t.Fatalf("count %d animated demand = %d, want %d (%+v)", tc.count, count, tc.animated, keys[:count])
		}
		if tc.count == 10 {
			state.animation = wallpaperAnimation{active: true, from: 2, started: testBase}
			keys, count = state.demandKeys(1)
			if count != 8 {
				t.Fatalf("count %d two-step animated demand = %d, want 8 (%+v)", tc.count, count, keys[:count])
			}
		}
		// Visible five slots of circular lists stay distinct.
		if tc.count >= wallpaperVisibleSlots {
			visible := make(map[string]struct{})
			for slot := -2; slot <= 2; slot++ {
				item, _, ok := state.slotItem(slot)
				if !ok {
					t.Fatalf("count %d visible slot %d missing", tc.count, slot)
				}
				visible[item.Path] = struct{}{}
			}
			if len(visible) != wallpaperVisibleSlots {
				t.Fatalf("count %d visible slots distinct = %d, want %d", tc.count, len(visible), wallpaperVisibleSlots)
			}
		}
	}
	// Wrapping left from item 0 exposes item n-1 on the left and item 1 on the right.
	items := make([]WallpaperItem, 5)
	for i := range items {
		items[i] = WallpaperItem{Path: fmt.Sprintf("/w/%d.png", i), Name: fmt.Sprintf("%d.png", i)}
	}
	state := newWallpaperState(1)
	state.setItems(items, "")
	if !state.moveBy(-1, testBase, true) || state.index != 4 {
		t.Fatalf("left wrap selection = %d, want 4", state.index)
	}
	left, _, leftOK := state.slotItem(-1)
	right, _, rightOK := state.slotItem(1)
	if !leftOK || left.Path != items[3].Path || !rightOK || right.Path != items[0].Path {
		t.Fatalf("wrapped slots left=%+v/%v right=%+v/%v", left, leftOK, right, rightOK)
	}
}

func TestWallpaperRescanPreservesFilteredSelection(t *testing.T) {
	initial := []WallpaperItem{
		{Path: "/w/xray.png", Name: "xray.png"},
		{Path: "/w/xylophone.png", Name: "xylophone.png"},
		{Path: "/w/zebra.png", Name: "zebra.png"},
	}
	state := newWallpaperState(1)
	state.setItems(initial, "/w/xylophone.png")
	state.setQuery("x")
	if state.selectedPath() != "/w/xylophone.png" || state.index != 1 {
		t.Fatalf("filtered selection = %q index %d", state.selectedPath(), state.index)
	}
	// A rescan whose newly active wallpaper is excluded by the current query
	// must not jump back to the first match.
	state.setItems(initial, "/w/zebra.png")
	if state.selectedPath() != "/w/xylophone.png" || state.index != 1 {
		t.Fatalf("rescan reset filtered selection to %q index %d", state.selectedPath(), state.index)
	}
	// An active path that matches still wins over the previous selection.
	state.setItems(initial, "/w/xray.png")
	if state.selectedPath() != "/w/xray.png" || state.index != 0 {
		t.Fatalf("rescan active selection = %q index %d", state.selectedPath(), state.index)
	}
}

func TestWallpaperAnimationEasesAndSettles(t *testing.T) {
	anim := wallpaperAnimation{active: true, from: 2, started: testBase}
	if got := anim.offsetAt(testBase); got != 2 {
		t.Fatalf("start offset = %v", got)
	}
	mid := testBase.Add(time.Duration(float64(themeIslandWallpaperSnapDuration()) * 0.5))
	got := anim.offsetAt(mid)
	if got <= 0 || got >= 2 {
		t.Fatalf("mid offset = %v, want between 0 and 2", got)
	}
	end := testBase.Add(themeIslandWallpaperSnapDuration())
	if got := anim.offsetAt(end); got != 0 {
		t.Fatalf("end offset = %v, want 0", got)
	}
}

func themeIslandWallpaperSnapDuration() time.Duration {
	return 180 * time.Millisecond
}
