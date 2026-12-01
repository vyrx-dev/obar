package wl

import "testing"

func TestInputRegionOnlyEnabledWhileMapped(t *testing.T) {
	if !(&LayerSurface{}).inputRegionEnabled() {
		t.Error("a mapped surface has an empty input region")
	}
	if (&LayerSurface{hidden: true}).inputRegionEnabled() {
		t.Error("a hidden surface still takes input")
	}
	if (&LayerSurface{inputNone: true}).inputRegionEnabled() {
		t.Error("an InputNone surface still takes input")
	}
}

func TestHiddenSurfaceReservesNoExclusiveZone(t *testing.T) {
	if got := committedExclusiveZoneFor(28, false); got != -1 {
		t.Errorf("hidden 28 px bar commits zone %d, want -1", got)
	}
	if got := committedExclusiveZoneFor(28, true); got != 28 {
		t.Errorf("shown 28 px bar commits zone %d, want 28", got)
	}
	// -1 is the surface's own "reserve nothing" value and stays that way.
	if got := committedExclusiveZoneFor(-1, true); got != -1 {
		t.Errorf("a no-zone surface became %d, want -1", got)
	}
}

func TestSetExclusiveZoneRecordsTheCommittedZone(t *testing.T) {
	surface := &LayerSurface{exclusiveZone: 28}
	surface.setExclusiveZoneLocked(committedExclusiveZoneFor(surface.exclusiveZone, false))
	if surface.committedExclusiveZone != -1 {
		t.Errorf("hidden surface committed zone %d, want -1", surface.committedExclusiveZone)
	}
	surface.setExclusiveZoneLocked(surface.exclusiveZone)
	if surface.committedExclusiveZone != 28 {
		t.Errorf("shown surface committed zone %d, want 28", surface.committedExclusiveZone)
	}
}
