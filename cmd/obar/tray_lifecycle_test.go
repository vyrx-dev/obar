package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/bar"
)

func TestTrayLifecycleFollowsVisibleModuleAndOpenCard(t *testing.T) {
	var lifecycle moduleLifecycle
	desiredFor := func(d moduleDemand) moduleSet {
		var desired moduleSet
		desired[bar.ModuleTray] = d.wants(bar.ModuleTray)
		return desired
	}

	visible := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Right: []bar.ModuleID{bar.ModuleTray},
	})}
	start, stop := lifecycle.plan(desiredFor(visible))
	if !start[bar.ModuleTray] || stop != (moduleSet{}) {
		t.Fatalf("visible tray start=%v stop=%v, want start[ModuleTray]", start, stop)
	}

	carded := moduleDemand{cards: moduleSet{bar.ModuleTray: true}}
	start, stop = lifecycle.plan(desiredFor(carded))
	if start != (moduleSet{}) || stop != (moduleSet{}) {
		t.Fatalf("visible -> open card changed lifecycle: start=%v stop=%v", start, stop)
	}

	start, stop = lifecycle.plan(desiredFor(moduleDemand{}))
	if start != (moduleSet{}) || !stop[bar.ModuleTray] {
		t.Fatalf("closing the tray card did not stop the client: start=%v stop=%v", start, stop)
	}

	start, stop = lifecycle.plan(desiredFor(carded))
	if !start[bar.ModuleTray] || stop != (moduleSet{}) {
		t.Fatalf("reopening a hidden tray card did not restart the client: start=%v stop=%v", start, stop)
	}
}
