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
