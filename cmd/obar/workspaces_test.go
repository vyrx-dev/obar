package main

import (
	"slices"
	"testing"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/wl"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

// fakePressBar reports the targets a test wants a press to hit. Every method
// shares the map, so a case can overlap regions and exercise the priority.
type fakePressBar struct {
	hits      map[clickTarget]bool
	workspace workspaces.Workspace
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
func (f *fakePressBar) WorkspaceAt(int32, int32) (workspaces.Workspace, bool) {
	if !f.hit(targetWorkspaces) {
		return workspaces.Workspace{}, false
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
	active := workspaces.Workspace{ID: 11, IsActive: true}
	focused := workspaces.Workspace{ID: 12, IsFocused: true}
	inactive := workspaces.Workspace{ID: 13}

	if id, ok := workspaceFocusID(wl.BtnLeft, inactive); !ok || id != 13 {
		t.Fatalf("left press on an inactive workspace = (%d, %v), want (13, true)", id, ok)
	}
	for name, workspace := range map[string]workspaces.Workspace{"active": active, "focused": focused} {
		if id, ok := workspaceFocusID(wl.BtnLeft, workspace); ok {
			t.Fatalf("left press on the %s workspace focused %d", name, id)
		}
	}
	for name, button := range map[string]uint32{"right": wl.BtnRight, "middle": wl.BtnMiddle} {
		if id, ok := workspaceFocusID(button, inactive); ok {
			t.Fatalf("%s press on a workspace focused %d", name, id)
		}
	}
	if _, _, ok := moduleDisplayTarget(targetWorkspaces, wl.BtnMiddle); ok {
		t.Fatal("a middle press on a workspace toggles a text module")
	}
}

func TestWorkspaceStepID(t *testing.T) {
	list := []workspaces.Workspace{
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
	noActive := []workspaces.Workspace{{ID: 20}, {ID: 21}}
	if id, moved := workspaceStepID(noActive, 1); moved {
		t.Fatalf("list without an active workspace stepped to %d", id)
	}
}

func TestClassifyBarScroll(t *testing.T) {
	ws := &fakePressBar{hits: map[clickTarget]bool{targetWorkspaces: true}}
	vol := &fakePressBar{hits: map[clickTarget]bool{targetVolume: true}}
	both := &fakePressBar{hits: map[clickTarget]bool{targetVolume: true, targetWorkspaces: true}}
	empty := &fakePressBar{}
	swipe := wl.ScrollEvent{Horizontal: true, First: true, Notches: 3}
	for _, tt := range []struct {
		name   string
		bar    *fakePressBar
		event  wl.ScrollEvent
		target scrollTarget
		step   int
	}{
		{"volume", vol, wl.ScrollEvent{Notches: -2}, scrollVolume, -2},
		{"volume wins overlap", both, wl.ScrollEvent{Notches: 3, Secondary: true}, scrollVolume, 3},
		{"workspace", ws, wl.ScrollEvent{Notches: 2}, scrollWorkspaces, 2},
		{"empty", empty, wl.ScrollEvent{Notches: 1}, scrollNone, 0},
		{"zero", ws, wl.ScrollEvent{}, scrollNone, 0},
		{"swipe", ws, swipe, scrollWorkspaces, 1},
		{"reverse", ws, wl.ScrollEvent{Horizontal: true, First: true, Notches: -4}, scrollWorkspaces, -1},
		{"tail", ws, wl.ScrollEvent{Horizontal: true, Notches: 1}, scrollNone, 0},
		{"swipe volume", vol, swipe, scrollNone, 0},
		{"swipe overlap", both, swipe, scrollNone, 0},
		{"swipe empty", empty, swipe, scrollNone, 0},
		{"swipe zero", ws, wl.ScrollEvent{Horizontal: true, First: true}, scrollNone, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			target, step := classifyBarScroll(tt.bar, 10, 10, tt.event)
			if target != tt.target || step != tt.step {
				t.Fatalf("got (%v, %d), want (%v, %d)", target, step, tt.target, tt.step)
			}
		})
	}
}

func TestWorkspaceDiagonalScroll(t *testing.T) {
	ws := &fakePressBar{hits: map[clickTarget]bool{targetWorkspaces: true}}
	list := []workspaces.Workspace{{ID: 1}, {ID: 2, IsActive: true}, {ID: 3}}
	for _, tt := range []struct {
		x      float64
		xFirst bool
		want   uint64
	}{
		{15, false, 3}, {-15, false, 3},
		{15, true, 3}, {-15, true, 1},
	} {
		var gesture wl.ScrollGesture
		var focused []uint64
		for _, horizontal := range []bool{tt.xFirst, !tt.xFirst} {
			delta := 15.0
			if horizontal {
				delta = tt.x
			}
			event := gesture.Add(horizontal, delta, 100)
			target, step := classifyBarScroll(ws, 10, 10, event)
			if target == scrollWorkspaces {
				id, ok := workspaceStepID(list, step)
				if !ok {
					t.Fatalf("no workspace for step %d", step)
				}
				focused = append(focused, id)
			}
		}
		if !slices.Equal(focused, []uint64{tt.want}) {
			t.Fatalf("x=%v xFirst=%t focused %v, want [%d]", tt.x, tt.xFirst, focused, tt.want)
		}
	}
}

func TestDispatchBarScroll(t *testing.T) {
	current := &bar.Bar{}
	bars := map[*wl.Output]*bar.Bar{current.Output(): current}
	var steps []int
	dispatch := func(b *bar.Bar, target scrollTarget) {
		dispatchBarScroll(bars, barScroll{bar: b, target: target, notches: -2},
			func(id uint64) { t.Fatalf("focused workspace %d without an active workspace", id) },
			func(step int) { steps = append(steps, step) })
	}
	dispatch(&bar.Bar{}, scrollVolume)
	current.SetVisible(false)
	dispatch(current, scrollVolume)
	current.SetVisible(true)
	dispatch(current, scrollWorkspaces)
	dispatch(current, scrollVolume)
	if !slices.Equal(steps, []int{2}) {
		t.Fatalf("volume steps = %v, want [2]", steps)
	}
}

func BenchmarkClassifyBarScroll(b *testing.B) {
	wsBar := &fakePressBar{hits: map[clickTarget]bool{targetWorkspaces: true}}
	b.Run("vertical", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = classifyBarScroll(wsBar, 10, 10, wl.ScrollEvent{Notches: 1})
		}
	})
	b.Run("horizontal", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = classifyBarScroll(wsBar, 10, 10, wl.ScrollEvent{Notches: 1, Horizontal: true, First: true})
		}
	})
}
