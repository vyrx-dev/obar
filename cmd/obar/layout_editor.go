package main

import (
	"sort"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/wl"
)

// layoutEntryLabel is the lowercase module name the Phase 13 editor draws.
func layoutEntryLabel(id string) string {
	if id == "updates" {
		return "last update"
	}
	return id
}

func layoutSectionIndex(section settings.Section) int {
	switch section {
	case settings.SectionLeft:
		return 0
	case settings.SectionCenter:
		return 1
	default:
		return 2
	}
}

func layoutSectionFromEntry(section menu.LayoutSection) settings.Section {
	switch section {
	case menu.LayoutLeft:
		return settings.SectionLeft
	case menu.LayoutCenter:
		return settings.SectionCenter
	default:
		return settings.SectionRight
	}
}

// layoutEntriesFromModules converts the layout file rows into the editor's
// three lanes. A stable sort keeps the file's own order when it is already
// sectioned; a hand-edited file with sparse orders still draws in order.
func layoutEntriesFromModules(modules []settings.Module) []menu.LayoutEntry {
	ordered := append([]settings.Module(nil), modules...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := layoutSectionIndex(ordered[i].Section), layoutSectionIndex(ordered[j].Section)
		if left != right {
			return left < right
		}
		return ordered[i].Order < ordered[j].Order
	})
	entries := make([]menu.LayoutEntry, 0, len(ordered))
	for _, module := range ordered {
		if !settings.ValidModule(module.ID) {
			continue
		}
		entries = append(entries, menu.LayoutEntry{
			ID:      module.ID,
			Label:   layoutEntryLabel(module.ID),
			Enabled: module.Enabled,
			Section: menu.LayoutSection(layoutSectionIndex(module.Section)),
		})
	}
	return entries
}

// layoutModulesFromEntries rebuilds the layout file rows from the editor's
// flattened lanes. Unknown and duplicate ids are dropped and each section is
// renumbered from zero, so the saved file always has one row per module.
func layoutModulesFromEntries(entries []menu.LayoutEntry) []settings.Module {
	seen := make(map[string]bool, len(entries))
	orders := [3]int{}
	modules := make([]settings.Module, 0, len(entries))
	for _, entry := range entries {
		if !settings.ValidModule(entry.ID) || seen[entry.ID] {
			continue
		}
		seen[entry.ID] = true
		section := layoutSectionFromEntry(entry.Section)
		index := layoutSectionIndex(section)
		modules = append(modules, settings.Module{
			ID:      entry.ID,
			Enabled: entry.Enabled,
			Section: section,
			Order:   orders[index],
		})
		orders[index]++
	}
	return modules
}

func sameLayoutModules(left, right []settings.Module) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// layoutEditorPress reports whether a bar press opens the editor. Only a right
// press on empty background qualifies; module boxes, the left-hold bar drag and
// the future middle-click wallpaper trigger keep their own actions.
func layoutEditorPress(button uint32, emptyBackground bool) bool {
	return button == wl.BtnRight && emptyBackground
}

// layoutEditorGesture is what an empty-background right-click does to this
// output's editor: close an open panel, or open a closed one.
type layoutEditorGesture int

const (
	layoutEditorInert layoutEditorGesture = iota
	layoutEditorOpen
	layoutEditorClose
)

func layoutEditorGestureFor(button uint32, emptyBackground, open bool) layoutEditorGesture {
	if !layoutEditorPress(button, emptyBackground) {
		return layoutEditorInert
	}
	if open {
		return layoutEditorClose
	}
	return layoutEditorOpen
}

// layoutChange is one settled editor order crossing to the main loop.
type layoutChange struct {
	entries []menu.LayoutEntry
}

// sendLatestLayout queues a settled order without blocking the pointer
// dispatch. The channel holds one pending change, so a newer settled order
// replaces the older one and the main loop always applies and writes the last.
func sendLatestLayout(changes chan layoutChange, change layoutChange) {
	select {
	case changes <- change:
	default:
		select {
		case <-changes:
		default:
		}
		select {
		case changes <- change:
		default:
		}
	}
}

// layoutTarget is one bar that follows a settled layout change. Keeping it an
// interface lets a test prove every output is updated without a Wayland seat.
type layoutTarget interface {
	SetLayout(bar.Layout)
	Invalidate()
}

// applyLayoutToTargets gives every output the same immutable section order.
func applyLayoutToTargets(layout bar.Layout, targets []layoutTarget) {
	for _, target := range targets {
		target.SetLayout(layout)
		target.Invalidate()
	}
}

// settleLayoutEntries applies one settled editor change. It returns the same
// slice and false when the change left the order untouched, so a same-slot drop
// never reaches the layout writer.
func settleLayoutEntries(entries []menu.LayoutEntry, current []settings.Module, apply func([]settings.Module), persist func([]settings.Module)) ([]settings.Module, bool) {
	modules := layoutModulesFromEntries(entries)
	if sameLayoutModules(modules, current) {
		return current, false
	}
	apply(modules)
	persist(modules)
	return modules, true
}
