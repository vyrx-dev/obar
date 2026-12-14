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

// fakeAnchorBar is the slice of a bar the card openers read. It lets the
// vertical midpoint and tray decisions be exercised without drawing a surface.
type fakeAnchorBar struct {
	position  theme.BarPosition
	sections  map[bar.ModuleID]settings.Section
	midpoints map[bar.ModuleID]int32
	scale     int32
}

func (f fakeAnchorBar) Placement() theme.BarPlacement {
	return theme.BarPlacement{Position: f.position}
}

func (f fakeAnchorBar) SectionOf(id bar.ModuleID) settings.Section {
	return f.sections[id]
}

func (f fakeAnchorBar) ModuleMidpoint(id bar.ModuleID) (int32, bool) {
	mid, ok := f.midpoints[id]
	return mid, ok
}

func (f fakeAnchorBar) Scale() int32 {
	if f.scale <= 0 {
		return 1
	}
	return f.scale
}

type anchorCall struct {
	kind   string
	anchor menu.Anchor
	value  int32
}

type fakeAnchorMenu struct {
	calls []anchorCall
}

func (f *fakeAnchorMenu) SetAnchor(anchor menu.Anchor) {
	f.calls = append(f.calls, anchorCall{kind: "anchor", anchor: anchor})
}

func (f *fakeAnchorMenu) SetAnchorPoint(y int32) {
	f.calls = append(f.calls, anchorCall{kind: "point", value: y})
}

func (f *fakeAnchorMenu) SetAnchorAt(left int32) {
	f.calls = append(f.calls, anchorCall{kind: "at", value: left})
}

func (f *fakeAnchorMenu) only() anchorCall {
	if len(f.calls) != 1 {
		return anchorCall{kind: "unexpected"}
	}
	return f.calls[0]
}

// A horizontal bar keeps the section lane and ignores a stale midpoint.
func TestApplyModuleCardAnchorHorizontalKeepsTheSection(t *testing.T) {
	b := fakeAnchorBar{
		position:  theme.BarBottom,
		sections:  map[bar.ModuleID]settings.Section{bar.ModuleWiFi: settings.SectionLeft},
		midpoints: map[bar.ModuleID]int32{bar.ModuleWiFi: 300},
	}
	m := &fakeAnchorMenu{}
	applyModuleCardAnchor(m, b, bar.ModuleWiFi)
	if call := m.only(); call.kind != "anchor" || call.anchor != menu.AnchorLeft {
		t.Fatalf("horizontal card calls = %+v, want one left anchor", m.calls)
	}
}

// A vertical bar centres the card on the drawn module's logical midpoint.
func TestApplyModuleCardAnchorVerticalUsesTheDrawnMidpoint(t *testing.T) {
	b := fakeAnchorBar{
		position:  theme.BarLeft,
		sections:  map[bar.ModuleID]settings.Section{bar.ModuleVolume: settings.SectionRight},
		midpoints: map[bar.ModuleID]int32{bar.ModuleVolume: 310},
	}
	m := &fakeAnchorMenu{}
	applyModuleCardAnchor(m, b, bar.ModuleVolume)
	if len(m.calls) != 2 {
		t.Fatalf("vertical card calls = %+v, want a lane anchor and a midpoint", m.calls)
	}
	if m.calls[0].kind != "anchor" || m.calls[0].anchor != menu.AnchorRight {
		t.Fatalf("vertical card anchor = %+v, want right", m.calls[0])
	}
	if m.calls[1].kind != "point" || m.calls[1].value != 310 {
		t.Fatalf("vertical card point = %+v, want 310", m.calls[1])
	}
}

// A module the layout does not draw (for example `--menu <name>` for a hidden
// module) keeps the lane fallback instead of an invented midpoint.
func TestApplyModuleCardAnchorVerticalUndrawnKeepsTheLane(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarLeft, theme.BarRight} {
		b := fakeAnchorBar{
			position: position,
			sections: map[bar.ModuleID]settings.Section{bar.ModuleMemory: settings.SectionRight},
		}
		m := &fakeAnchorMenu{}
		applyModuleCardAnchor(m, b, bar.ModuleMemory)
		if call := m.only(); call.kind != "anchor" || call.anchor != menu.AnchorRight {
			t.Fatalf("%v undrawn card calls = %+v, want one right anchor", position, m.calls)
		}
	}
}

// The tray card keeps riding its clicked icon: the right edge on a horizontal
// bar, the midpoint on a vertical one.
func TestApplyTrayCardAnchorKeepsTheClickedIcon(t *testing.T) {
	sections := map[bar.ModuleID]settings.Section{bar.ModuleTray: settings.SectionRight}

	horizontal := fakeAnchorBar{position: theme.BarBottom, sections: sections, scale: 2}
	hm := &fakeAnchorMenu{}
	applyTrayCardAnchor(hm, horizontal, 1700, 1714)
	if call := hm.only(); call.kind != "at" || call.value != trayCardAnchorLeft(1714, 2) {
		t.Fatalf("horizontal tray calls = %+v, want the icon-right anchor", hm.calls)
	}

	vertical := fakeAnchorBar{position: theme.BarRight, sections: sections, scale: 2}
	vm := &fakeAnchorMenu{}
	applyTrayCardAnchor(vm, vertical, 608, 632)
	if len(vm.calls) != 2 {
		t.Fatalf("vertical tray calls = %+v, want a lane anchor and a midpoint", vm.calls)
	}
	if vm.calls[0].kind != "anchor" || vm.calls[0].anchor != menu.AnchorRight {
		t.Fatalf("vertical tray anchor = %+v, want right", vm.calls[0])
	}
	if vm.calls[1].kind != "point" || vm.calls[1].value != 310 {
		t.Fatalf("vertical tray point = %+v, want the 310 midpoint", vm.calls[1])
	}
}

func TestApplyTrayCardAnchorVerticalWithoutBoundsKeepsTheLane(t *testing.T) {
	b := fakeAnchorBar{
		position: theme.BarLeft,
		sections: map[bar.ModuleID]settings.Section{bar.ModuleTray: settings.SectionLeft},
	}
	m := &fakeAnchorMenu{}
	applyTrayCardAnchor(m, b, 0, 0)
	if call := m.only(); call.kind != "anchor" || call.anchor != menu.AnchorLeft {
		t.Fatalf("vertical tray without bounds calls = %+v, want one left anchor", m.calls)
	}
}

func TestTrayIconMidpointIsLogical(t *testing.T) {
	for _, tc := range []struct {
		left, right, scale, want int32
	}{
		{304, 316, 1, 310},
		{608, 632, 2, 310},
		{308, 312, 2, 155},
		{500, 500, 1, 500},
		{10, 20, 0, 15},
	} {
		if got := trayIconMidpointLogical(tc.left, tc.right, tc.scale); got != tc.want {
			t.Fatalf("trayIconMidpointLogical(%d, %d, %d) = %d, want %d",
				tc.left, tc.right, tc.scale, got, tc.want)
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
