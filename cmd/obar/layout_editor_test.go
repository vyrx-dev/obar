package main

import (
	"slices"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestLayoutEntryLabelNamesTheLastUpdateModule(t *testing.T) {
	if got := layoutEntryLabel("updates"); got != "last update" {
		t.Fatalf("updates label = %q, want last update", got)
	}
	if got := layoutEntryLabel("cpu"); got != "cpu" {
		t.Fatalf("cpu label = %q, want cpu", got)
	}
}

func TestLayoutEntriesRoundTripTheDefault(t *testing.T) {
	modules := settings.DefaultModules()
	entries := layoutEntriesFromModules(modules)
	if len(entries) != len(settings.ModuleIDs) {
		t.Fatalf("editor rows = %d, want all %d module ids", len(entries), len(settings.ModuleIDs))
	}
	if entries[0].ID != "updates" || entries[1].ID != "workspaces" || entries[2].ID != "media" {
		t.Fatalf("first rows = %q, %q, %q, want updates, workspaces then media", entries[0].ID, entries[1].ID, entries[2].ID)
	}
	if entries[len(entries)-1].ID != "github" {
		t.Fatalf("last row = %q, want github", entries[len(entries)-1].ID)
	}
	roundTrip := layoutModulesFromEntries(entries)
	if !slices.Equal(roundTrip, modules) {
		t.Fatalf("round trip = %+v, want the shipped default", roundTrip)
	}
}

func TestSettleLayoutWritesOnceAndSkipsAnIdenticalOrder(t *testing.T) {
	current := settings.DefaultModules()
	entries := layoutEntriesFromModules(current)
	for index := range entries {
		if entries[index].ID == "cpu" {
			entries[index].Enabled = true
			break
		}
	}
	applied, persisted := 0, 0
	apply := func([]settings.Module) { applied++ }
	persist := func([]settings.Module) { persisted++ }

	modules, changed := settleLayoutEntries(entries, current, apply, persist)
	if !changed || applied != 1 || persisted != 1 {
		t.Fatalf("settled toggle = changed %v, apply %d, persist %d, want one each",
			changed, applied, persisted)
	}
	if _, changed := settleLayoutEntries(entries, modules, apply, persist); changed {
		t.Fatal("an identical order was applied a second time")
	}
	if applied != 1 || persisted != 1 {
		t.Fatalf("identical order wrote again: apply %d, persist %d", applied, persisted)
	}
}

func TestSettleLayoutRenumbersThroughTheBarLayout(t *testing.T) {
	current := settings.DefaultModules()
	var entries []menu.LayoutEntry
	for _, entry := range layoutEntriesFromModules(current) {
		if entry.ID == "workspaces" {
			// Move workspaces behind media in the centre lane.
			continue
		}
		entries = append(entries, entry)
		if entry.ID == "media" {
			entries = append(entries, menu.LayoutEntry{
				ID: "workspaces", Label: "workspaces", Enabled: true, Section: menu.LayoutCenter,
			})
		}
	}
	for index := range entries {
		if entries[index].ID == "clock" {
			entries[index].Enabled = false
		}
	}
	var applied []settings.Module
	modules, changed := settleLayoutEntries(entries, current,
		func(next []settings.Module) { applied = next }, func([]settings.Module) {})
	if !changed || applied == nil {
		t.Fatal("the settled move was not applied")
	}
	layout := bar.LayoutFromModules(applied)
	if len(layout.Center) != 2 || layout.Center[0] != bar.ModuleMedia || layout.Center[1] != bar.ModuleWorkspaces {
		t.Fatalf("center layout = %v, want media then workspaces", layout.Center)
	}
	if len(layout.Left) != 1 || layout.Left[0] != bar.ModuleUpdates {
		t.Fatalf("left layout = %v, want only updates", layout.Left)
	}
	for _, id := range layout.Right {
		if id == bar.ModuleClock {
			t.Fatal("the disabled clock is still drawn")
		}
	}
	if len(modules) != len(settings.ModuleIDs) {
		t.Fatalf("settled modules = %d, want all %d rows", len(modules), len(settings.ModuleIDs))
	}
}

func TestRightClickOnEmptyBackgroundOpensTheEditor(t *testing.T) {
	for _, test := range []struct {
		name     string
		button   uint32
		empty    bool
		expected bool
	}{
		{"right on empty", wl.BtnRight, true, true},
		{"right on module", wl.BtnRight, false, false},
		{"left on empty", wl.BtnLeft, true, false},
		{"middle on empty", wl.BtnMiddle, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := layoutEditorPress(test.button, test.empty); got != test.expected {
				t.Fatalf("opens editor = %v, want %v", got, test.expected)
			}
		})
	}
}

func TestLayoutEditorRightClickTogglesPerOutput(t *testing.T) {
	open := map[string]bool{"eDP-1": false, "HDMI-A-1": false}
	press := func(output string, empty bool) layoutEditorGesture {
		gesture := layoutEditorGestureFor(wl.BtnRight, empty, open[output])
		switch gesture {
		case layoutEditorOpen:
			open[output] = true
		case layoutEditorClose:
			open[output] = false
		}
		return gesture
	}

	if gesture := press("eDP-1", true); gesture != layoutEditorOpen {
		t.Fatalf("first right-click = %v, want open", gesture)
	}
	if gesture := press("eDP-1", true); gesture != layoutEditorClose {
		t.Fatalf("second right-click = %v, want close and no reopen", gesture)
	}
	if open["eDP-1"] {
		t.Fatal("the editor reopened in the same toggle")
	}
	if gesture := press("eDP-1", true); gesture != layoutEditorOpen {
		t.Fatalf("third right-click = %v, want a clean reopen", gesture)
	}
	if open["HDMI-A-1"] {
		t.Fatal("toggling eDP-1 changed the other output")
	}

	// A right-click inside the card is not empty background, so the toggle is
	// inert; the panel's own catcher keeps its existing close-on-right-click.
	if gesture := press("eDP-1", false); gesture != layoutEditorInert || !open["eDP-1"] {
		t.Fatalf("right-click inside the card = %v, want inert with the panel still open", gesture)
	}
	if gesture := press("HDMI-A-1", true); gesture != layoutEditorOpen {
		t.Fatalf("HDMI right-click = %v, want its own open", gesture)
	}
	if !open["eDP-1"] || !open["HDMI-A-1"] {
		t.Fatal("per-output open state did not survive")
	}
	for _, button := range []uint32{wl.BtnLeft, wl.BtnMiddle} {
		if gesture := layoutEditorGestureFor(button, true, false); gesture != layoutEditorInert {
			t.Fatalf("button %d = %v, want inert", button, gesture)
		}
	}
}

func TestLayoutDropsUnknownAndDuplicateRows(t *testing.T) {
	modules := layoutModulesFromEntries([]menu.LayoutEntry{
		{ID: "cpu", Enabled: true, Section: menu.LayoutLeft},
		{ID: "ghost", Enabled: true, Section: menu.LayoutLeft},
		{ID: "cpu", Enabled: false, Section: menu.LayoutRight},
		{ID: "clock", Enabled: true, Section: menu.LayoutRight},
	})
	if len(modules) != 2 || modules[0].ID != "cpu" || modules[1].ID != "clock" {
		t.Fatalf("modules = %+v, want one cpu and one clock", modules)
	}
	if modules[0].Section != settings.SectionLeft || modules[0].Order != 0 {
		t.Fatalf("cpu row = %+v, want the left section at order 0", modules[0])
	}
	if !modules[0].Enabled {
		t.Fatal("the duplicate row overwrote the first cpu entry")
	}
}

type fakeLayoutTarget struct {
	layouts       []bar.Layout
	invalidations int
}

func (f *fakeLayoutTarget) SetLayout(layout bar.Layout) {
	f.layouts = append(f.layouts, layout)
}

func (f *fakeLayoutTarget) Invalidate() {
	f.invalidations++
}

func TestApplyLayoutReachesEveryOutput(t *testing.T) {
	first, second := &fakeLayoutTarget{}, &fakeLayoutTarget{}
	layout := bar.Layout{
		Left:   []bar.ModuleID{bar.ModuleWorkspaces},
		Center: []bar.ModuleID{bar.ModuleMedia, bar.ModuleCPU},
		Right:  []bar.ModuleID{bar.ModuleClock},
	}
	applyLayoutToTargets(layout, []layoutTarget{first, second})
	for index, target := range []*fakeLayoutTarget{first, second} {
		if target.invalidations != 1 || len(target.layouts) != 1 {
			t.Fatalf("output %d = %d layouts, %d invalidations, want one each",
				index, len(target.layouts), target.invalidations)
		}
		got := target.layouts[0]
		if len(got.Center) != 2 || got.Center[0] != bar.ModuleMedia || got.Center[1] != bar.ModuleCPU {
			t.Fatalf("output %d layout = %+v, want the settled centre order", index, got)
		}
	}
}

func TestSendLatestLayoutKeepsTheLastSettledOrder(t *testing.T) {
	changes := make(chan layoutChange, 1)
	entry := func(id string) layoutChange {
		return layoutChange{entries: []menu.LayoutEntry{{ID: id, Enabled: true, Section: menu.LayoutRight}}}
	}
	sendLatestLayout(changes, entry("cpu"))
	sendLatestLayout(changes, entry("memory"))

	done := make(chan struct{})
	go func() {
		sendLatestLayout(changes, entry("clock"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the settled-layout send blocked the input path")
	}

	got := <-changes
	if len(got.entries) != 1 || got.entries[0].ID != "clock" {
		t.Fatalf("pending layout = %+v, want the last settled clock order", got)
	}
	select {
	case extra := <-changes:
		t.Fatalf("a superseded layout stayed queued: %+v", extra)
	default:
	}
}
