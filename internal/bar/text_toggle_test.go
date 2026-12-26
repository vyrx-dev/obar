package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
)

func TestTextToggleModuleBoxes(t *testing.T) {
	b := &Bar{scale: 1}
	b.moduleBox.Store(packBox(1500, 1920))
	b.box(ModuleCPU).Store(packBox(1600, 1626))
	b.box(ModuleMemory).Store(packBox(1640, 1672))
	b.box(ModuleDisk).Store(packBox(1686, 1706))
	b.box(ModuleUpdates).Store(packBox(1570, 1590))

	boxes := []struct {
		name     string
		left     int32
		right    int32
		contains func(int32, int32) bool
	}{
		{"cpu", 1600, 1626, b.CPUContains},
		{"memory", 1640, 1672, b.MemoryContains},
		{"disk", 1686, 1706, b.DiskContains},
		{"updates", 1570, 1590, b.UpdatesContains},
	}
	for _, box := range boxes {
		if !box.contains(box.left, 10) || !box.contains(box.right-1, 27) {
			t.Fatalf("%s box does not cover its own span", box.name)
		}
		if box.contains(box.left-1, 10) || box.contains(box.right, 10) {
			t.Fatalf("%s box covers a neighbouring module", box.name)
		}
		if b.DragAllowed(box.left, 10) {
			t.Fatalf("%s box starts a bar drag", box.name)
		}
	}
}

func TestSetModuleModesSwitchesOnlyTheListedModules(t *testing.T) {
	b := &Bar{scale: 1}
	if b.textMode("cpu") != modules.ModeIcon {
		t.Fatal("a new bar is not in icon mode")
	}

	b.SetModuleModes([]string{"cpu", "battery", "bluetooth", "updates"}, nil)
	if b.textMode("cpu") != modules.ModeText || b.textMode("battery") != modules.ModeText ||
		b.textMode("bluetooth") != modules.ModeText || b.textMode("updates") != modules.ModeText {
		t.Fatal("listed modules are not in text mode")
	}
	for _, id := range []string{"memory", "disk", "wifi", "volume"} {
		if b.textMode(id) != modules.ModeIcon {
			t.Fatalf("%s switched without being listed", id)
		}
	}
	for _, id := range []string{"clock", "tray", "media"} {
		if b.textMode(id) != modules.ModeIcon {
			t.Fatalf("%s must never gain a text mode", id)
		}
	}
}

func TestSetModuleModesIgnoresUnknownIDsAndCopiesTheSlice(t *testing.T) {
	b := &Bar{scale: 1}
	ids := []string{"cpu", "ghost"}
	b.SetModuleModes(ids, nil)
	ids[0] = "disk"
	if b.textMode("cpu") != modules.ModeText || b.textMode("disk") != modules.ModeIcon {
		t.Fatal("the bar kept a mutable reference to the caller's slice")
	}
}

// Every output is given the same list, and a later toggle updates them all.
func TestAllBarsShareTheTextState(t *testing.T) {
	first, second := &Bar{scale: 1}, &Bar{scale: 2}
	first.SetModuleModes([]string{"volume"}, nil)
	second.SetModuleModes([]string{"volume"}, nil)
	if first.textMode("volume") != modules.ModeText || second.textMode("volume") != modules.ModeText {
		t.Fatal("outputs disagree on the text state")
	}

	first.SetModuleModes([]string{"volume", "wifi"}, nil)
	second.SetModuleModes([]string{"volume", "wifi"}, nil)
	if second.textMode("wifi") != modules.ModeText {
		t.Fatal("the second output did not follow the toggle")
	}
}

func TestSetModuleModesResolvesLabelsTextAndPrecedence(t *testing.T) {
	b := &Bar{scale: 1}
	b.SetModuleModes([]string{"cpu", "wifi", "ghost"}, []string{"wifi", "battery", "volume", "ghost"})
	if got := b.textMode("cpu"); got != modules.ModeText {
		t.Fatalf("cpu mode = %v, want text", got)
	}
	if got := b.textMode("wifi"); got != modules.ModeText {
		t.Fatalf("wifi mode = %v, want text precedence over label", got)
	}
	if got := b.textMode("battery"); got != modules.ModeIconText {
		t.Fatalf("battery mode = %v, want icon+text", got)
	}
	for _, id := range []string{"volume", "ghost", "memory", "clock"} {
		if got := b.textMode(id); got != modules.ModeIcon {
			t.Fatalf("%s mode = %v, want icon", id, got)
		}
	}

	// A direct SetModuleModes replaces both lists together.
	b.SetModuleModes(nil, []string{"cpu", "battery"})
	b.SetModuleModes([]string{"wifi"}, nil)
	if b.textMode("cpu") != modules.ModeIcon || b.textMode("battery") != modules.ModeIcon ||
		b.textMode("wifi") != modules.ModeText {
		t.Fatalf("modes after SetModuleModes = cpu:%v battery:%v wifi:%v",
			b.textMode("cpu"), b.textMode("battery"), b.textMode("wifi"))
	}

	// The bar owns its resolved modes; mutating caller slices changes nothing.
	texts, labels := []string{"battery"}, []string{"cpu"}
	b.SetModuleModes(texts, labels)
	texts[0] = "wifi"
	labels[0] = "wifi"
	if b.textMode("battery") != modules.ModeText || b.textMode("cpu") != modules.ModeIconText {
		t.Fatal("the bar kept a mutable reference to caller slices")
	}
}
