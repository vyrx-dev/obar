package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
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

// TestTrayCardRidesTheClickedIconNotTheSection pins the tray exception: the
// card's left edge comes from the icon's right edge whatever section the tray
// sits in, so moving the tray in the editor never moves the card to a section
// edge.
func TestTrayCardRidesTheClickedIconNotTheSection(t *testing.T) {
	const (
		iconRight = int32(1714)
		scale     = int32(2)
	)
	want := iconRight/scale - theme.TrayMenuWidth
	if got := trayCardAnchorLeft(iconRight, scale); got != want {
		t.Fatalf("trayCardAnchorLeft = %d, want %d", got, want)
	}
	for _, section := range []settings.Section{
		settings.SectionLeft, settings.SectionCenter, settings.SectionRight,
	} {
		b := &bar.Bar{}
		layout := bar.Layout{}
		switch section {
		case settings.SectionLeft:
			layout.Left = []bar.ModuleID{bar.ModuleTray}
		case settings.SectionCenter:
			layout.Center = []bar.ModuleID{bar.ModuleTray}
		default:
			layout.Right = []bar.ModuleID{bar.ModuleTray}
		}
		b.SetLayout(layout)
		if got := trayCardAnchorLeft(iconRight, scale); got != want {
			t.Fatalf("tray in %v anchored at %d, want the icon's %d", section, got, want)
		}
		if got := moduleCardAnchor(b, bar.ModuleTray); got == menu.AnchorAt {
			t.Fatalf("tray in %v fell back to the section anchor", section)
		}
	}
}
