package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/wl"
)

// fakePressBar reports the targets a test wants a press to hit. Every method
// shares the map, so a case can overlap regions and exercise the priority.
type fakePressBar struct {
	hits      map[clickTarget]bool
	workspace niri.Workspace
}

func (f *fakePressBar) hit(target clickTarget) bool { return f.hits[target] }

func (f *fakePressBar) TrayContains(int32, int32) bool      { return f.hit(targetTray) }
func (f *fakePressBar) ClockContains(int32, int32) bool     { return f.hit(targetClock) }
func (f *fakePressBar) RecordingContains(int32, int32) bool { return f.hit(targetRecording) }
func (f *fakePressBar) BatteryContains(int32, int32) bool   { return f.hit(targetBattery) }
func (f *fakePressBar) VolumeContains(int32, int32) bool    { return f.hit(targetVolume) }
func (f *fakePressBar) BluetoothContains(int32, int32) bool { return f.hit(targetBluetooth) }
func (f *fakePressBar) AIContains(int32, int32) bool        { return f.hit(targetAI) }
func (f *fakePressBar) GitHubContains(int32, int32) bool    { return f.hit(targetGitHub) }
func (f *fakePressBar) WiFiContains(int32, int32) bool      { return f.hit(targetWiFi) }
func (f *fakePressBar) UpdatesContains(int32, int32) bool   { return f.hit(targetUpdates) }
func (f *fakePressBar) CPUContains(int32, int32) bool       { return f.hit(targetCPU) }
func (f *fakePressBar) MemoryContains(int32, int32) bool    { return f.hit(targetMemory) }
func (f *fakePressBar) DiskContains(int32, int32) bool      { return f.hit(targetDisk) }
func (f *fakePressBar) MediaContains(int32, int32) bool     { return f.hit(targetMedia) }
func (f *fakePressBar) WorkspaceAt(int32, int32) (niri.Workspace, bool) {
	if !f.hit(targetWorkspaces) {
		return niri.Workspace{}, false
	}
	return f.workspace, true
}

func TestPressTargetPriority(t *testing.T) {
	tests := []struct {
		name string
		hits map[clickTarget]bool
		want clickTarget
	}{
		{"workspace beats media", map[clickTarget]bool{targetWorkspaces: true, targetMedia: true}, targetWorkspaces},
		{"workspace beats elsewhere", map[clickTarget]bool{targetWorkspaces: true}, targetWorkspaces},
		{"media when no cell", map[clickTarget]bool{targetMedia: true}, targetMedia},
		{"right module beats workspace", map[clickTarget]bool{targetCPU: true, targetWorkspaces: true}, targetCPU},
		{"tray beats workspace", map[clickTarget]bool{targetTray: true, targetWorkspaces: true}, targetTray},
		{"empty background", nil, targetElsewhere},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := &fakePressBar{hits: test.hits}
			if got := pressTargetFor(b, 10, 10); got != test.want {
				t.Fatalf("pressTargetFor() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestWorkspaceFocusOnlyOnLeftAndInactive(t *testing.T) {
	active := niri.Workspace{ID: 11, IsActive: true}
	focused := niri.Workspace{ID: 12, IsFocused: true}
	inactive := niri.Workspace{ID: 13}

	if id, ok := workspaceFocusID(wl.BtnLeft, inactive); !ok || id != 13 {
		t.Fatalf("left press on an inactive workspace = (%d, %v), want (13, true)", id, ok)
	}
	for name, workspace := range map[string]niri.Workspace{"active": active, "focused": focused} {
		if id, ok := workspaceFocusID(wl.BtnLeft, workspace); ok {
			t.Fatalf("left press on the %s workspace focused %d", name, id)
		}
	}
	for name, button := range map[string]uint32{"right": wl.BtnRight, "middle": wl.BtnMiddle} {
		if id, ok := workspaceFocusID(button, inactive); ok {
			t.Fatalf("%s press on a workspace focused %d", name, id)
		}
	}
	if _, ok := textToggleTarget(targetWorkspaces, wl.BtnMiddle); ok {
		t.Fatal("a middle press on a workspace toggles a text module")
	}
}

func TestWorkspaceStepID(t *testing.T) {
	list := []niri.Workspace{
		{ID: 10},
		{ID: 11},
		{ID: 12, IsActive: true},
		{ID: 13},
	}
	tests := []struct {
		name     string
		notches  int
		wantID   uint64
		wantMove bool
	}{
		{"forward one", 1, 13, true},
		{"backward one", -1, 11, true},
		{"forward two", 2, 13, true},
		{"backward two", -2, 10, true},
		{"clamp at end", 8, 13, true},
		{"clamp at start", -8, 10, true},
		{"zero notches", 0, 0, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			id, moved := workspaceStepID(list, test.notches)
			if id != test.wantID || moved != test.wantMove {
				t.Fatalf("workspaceStepID(notches=%d) = (%d, %v), want (%d, %v)",
					test.notches, id, moved, test.wantID, test.wantMove)
			}
		})
	}

	if id, moved := workspaceStepID(nil, 1); moved {
		t.Fatalf("empty list stepped to %d", id)
	}
	noActive := []niri.Workspace{{ID: 20}, {ID: 21}}
	if id, moved := workspaceStepID(noActive, 1); moved {
		t.Fatalf("list without an active workspace stepped to %d", id)
	}
}
