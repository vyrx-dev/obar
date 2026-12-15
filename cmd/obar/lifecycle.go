package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/system"
)

// moduleSet is a fixed-size module lookup. A value, not a map, so a demand
// check allocates nothing and every lookup is a bounds check.
type moduleSet [bar.NumModules]bool

// moduleDemand is the main loop's explicit demand model. enabled is the
// layout's module lookup; cards records host cards that are open even when the
// matching module is hidden. wants therefore covers both "the bar draws it"
// and "a card needs its backend right now".
type moduleDemand struct {
	enabled moduleSet
	cards   moduleSet
}

func (d moduleDemand) wants(id bar.ModuleID) bool {
	return d.enabled[id] || d.cards[id]
}

// enabledModuleSet turns a layout into the demand lookup the bar already uses.
func enabledModuleSet(layout bar.Layout) moduleSet {
	var set moduleSet
	for _, section := range [3][]bar.ModuleID{layout.Left, layout.Center, layout.Right} {
		for _, id := range section {
			if id < bar.NumModules {
				set[id] = true
			}
		}
	}
	return set
}

// systemSamplingFor maps demand onto the shared system client. A module that is
// neither drawn nor carded costs zero /proc probes.
func systemSamplingFor(d moduleDemand) system.Sampling {
	return system.Sampling{
		CPU:       d.wants(bar.ModuleCPU),
		Memory:    d.wants(bar.ModuleMemory),
		Disk:      d.wants(bar.ModuleDisk),
		Recording: d.wants(bar.ModuleRecording),
	}
}

// samplingWithHeartbeat adds the shared 2 s Updates signal for periodic
// consumers that need no /proc probe: an available AI/GitHub module and an open
// media card (whose position advances while the card is visible).
func samplingWithHeartbeat(d moduleDemand, aiAvailable, githubReady bool) system.Sampling {
	sampling := systemSamplingFor(d)
	sampling.Heartbeat = (d.wants(bar.ModuleAI) && aiAvailable) ||
		(d.wants(bar.ModuleGitHub) && githubReady) ||
		d.cards[bar.ModuleMedia]
	return sampling
}

// moduleLifecycle tracks which optional backends the main loop owns. plan
// compares the next demand set with the running one, so an ordering-only layout
// change starts and stops nothing and a disable/enable cycle owns exactly one
// client at a time.
type moduleLifecycle struct {
	running moduleSet
}

func (l *moduleLifecycle) setRunning(id bar.ModuleID, running bool) {
	if id < bar.NumModules {
		l.running[id] = running
	}
}

func (l *moduleLifecycle) plan(next moduleSet) (start, stop moduleSet) {
	for id := bar.ModuleID(0); id < bar.NumModules; id++ {
		switch {
		case next[id] && !l.running[id]:
			start[id] = true
		case !next[id] && l.running[id]:
			stop[id] = true
		}
	}
	l.running = next
	return start, stop
}
