package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
)

func TestCardAnchorFollowsTheLayoutSection(t *testing.T) {
	if got := cardAnchor(settings.SectionLeft); got != menu.AnchorLeft {
		t.Fatalf("left section anchor = %v, want left", got)
	}
	if got := cardAnchor(settings.SectionCenter); got != menu.AnchorCenter {
		t.Fatalf("center section anchor = %v, want center", got)
	}
	if got := cardAnchor(settings.SectionRight); got != menu.AnchorRight {
		t.Fatalf("right section anchor = %v, want right", got)
	}
}

func TestEveryModuleCardUsesItsCurrentSection(t *testing.T) {
	b := &bar.Bar{}
	b.SetLayout(bar.Layout{
		Left:   []bar.ModuleID{bar.ModuleWiFi, bar.ModuleBattery, bar.ModuleTray},
		Center: []bar.ModuleID{bar.ModuleAI, bar.ModuleMedia, bar.ModuleClock},
		Right:  []bar.ModuleID{bar.ModuleBluetooth, bar.ModuleVolume},
	})

	for _, id := range []bar.ModuleID{bar.ModuleWiFi, bar.ModuleBattery, bar.ModuleTray} {
		if got := moduleCardAnchor(b, id); got != menu.AnchorLeft {
			t.Fatalf("%s anchor = %v, want left", id, got)
		}
	}
	for _, id := range []bar.ModuleID{bar.ModuleAI, bar.ModuleMedia, bar.ModuleClock} {
		if got := moduleCardAnchor(b, id); got != menu.AnchorCenter {
			t.Fatalf("%s anchor = %v, want center", id, got)
		}
	}
	for _, id := range []bar.ModuleID{bar.ModuleBluetooth, bar.ModuleVolume} {
		if got := moduleCardAnchor(b, id); got != menu.AnchorRight {
			t.Fatalf("%s anchor = %v, want right", id, got)
		}
	}
}
