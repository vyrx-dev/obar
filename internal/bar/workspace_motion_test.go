package bar

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/theme"
)

func numberedWorkspaces(count, activeIndex int) []niri.Workspace {
	workspaces := make([]niri.Workspace, count)
	for i := range workspaces {
		workspaces[i] = niri.Workspace{ID: uint64(i + 1), Idx: i + 1, Output: "eDP-1", IsActive: i == activeIndex}
	}
	return workspaces
}

// tickSlotX is the settled tick position under a slot at scale 1.
func tickSlotX(index int) int32 {
	return theme.WorkspaceLeftPadding + int32(index)*theme.WorkspaceCellWidth + theme.WorkspaceTickSideAir
}

func TestWorkspaceTickTravelsOnlyOnChange(t *testing.T) {
	fade := &workspaceTickFade{}
	start := time.Unix(1000, 0)

	if tick, started, wantFrames := fade.update(numberedWorkspaces(5, 0), 1, start); tick != tickSlotX(0) || started || wantFrames {
		t.Fatalf("startup tick = %d started=%v wantFrames=%v, want a static tick under slot 0", tick, started, wantFrames)
	}
	if tick, started, wantFrames := fade.update(numberedWorkspaces(5, 0), 1, start.Add(time.Second)); tick != tickSlotX(0) || started || wantFrames {
		t.Fatal("an unchanged draw moved the tick")
	}

	switchAt := start.Add(2 * time.Second)
	tick, started, wantFrames := fade.update(numberedWorkspaces(5, 2), 1, switchAt)
	if !started || !wantFrames {
		t.Fatal("a real switch did not start the tick travel")
	}
	if tick != tickSlotX(0) {
		t.Fatalf("tick at the switch = %d, want the old slot %d", tick, tickSlotX(0))
	}

	mid := switchAt.Add(theme.WorkspaceTickDuration / 2)
	tick, started, wantFrames = fade.update(numberedWorkspaces(5, 2), 1, mid)
	if started || !wantFrames {
		t.Fatal("a mid-travel draw restarted or stopped the travel")
	}
	if tick <= tickSlotX(0) || tick >= tickSlotX(2) {
		t.Fatalf("mid-travel tick = %d, want between %d and %d", tick, tickSlotX(0), tickSlotX(2))
	}

	// A newer switch retargets from where the tick currently is.
	retarget, started, wantFrames := fade.update(numberedWorkspaces(5, 1), 1, mid)
	if !started || !wantFrames {
		t.Fatal("a newer switch did not take over the travel")
	}
	if retarget != tick {
		t.Fatalf("retargeted tick = %d, want the current position %d", retarget, tick)
	}

	settled, _, wantFrames := fade.update(numberedWorkspaces(5, 1), 1, mid.Add(theme.WorkspaceTickDuration))
	if wantFrames || settled != tickSlotX(1) {
		t.Fatalf("settled tick = %d wantFrames=%v, want %d", settled, wantFrames, tickSlotX(1))
	}
}

func TestWorkspaceTickIgnoresEmptyState(t *testing.T) {
	fade := &workspaceTickFade{}
	start := time.Unix(2000, 0)

	if tick, _, wantFrames := fade.update(nil, 1, start); tick != -1 || wantFrames {
		t.Fatalf("empty state tick = %d wantFrames=%v, want none", tick, wantFrames)
	}
	if tick, started, wantFrames := fade.update(numberedWorkspaces(3, 0), 1, start.Add(time.Second)); started || wantFrames || tick != tickSlotX(0) {
		t.Fatal("the first known active workspace animated instead of starting static")
	}
}

func TestActiveWorkspaceIndex(t *testing.T) {
	workspaces := []niri.Workspace{
		{ID: 1, IsFocused: true},
		{ID: 2, IsActive: true},
		{ID: 3},
	}
	if got := activeWorkspaceIndex(workspaces); got != 1 {
		t.Fatalf("activeWorkspaceIndex() = %d, want the IsActive slot 1", got)
	}
	if got := activeWorkspaceID(workspaces); got != 2 {
		t.Fatalf("activeWorkspaceID() = %d, want 2", got)
	}
	if got := activeWorkspaceIndex([]niri.Workspace{{ID: 4, IsFocused: true}}); got != 0 {
		t.Fatalf("activeWorkspaceIndex() fallback = %d, want 0", got)
	}
	if got := activeWorkspaceIndex(nil); got != -1 {
		t.Fatalf("activeWorkspaceIndex(nil) = %d, want -1", got)
	}
}

// newMotionBar is a named-output bar whose frame chain never fires by itself;
// the hook counts frames and the wide interval keeps the test in control of
// every transition.
func newMotionBar(t *testing.T) (*Bar, *int) {
	t.Helper()
	frames := 0
	b := &Bar{outputName: "eDP-1"}
	b.workspaceMotion.frameInterval = time.Hour
	b.workspaceRepaint = func() { frames++ }
	t.Cleanup(b.stopWorkspaceMotion)
	return b, &frames
}

func TestWorkspaceTickArmsOneTimerAndSettles(t *testing.T) {
	b, _ := newMotionBar(t)
	b.workspaceTickFor(numberedWorkspaces(5, 0), 1)

	tick := b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
	if tick != tickSlotX(0) {
		t.Fatalf("tick at the switch = %d, want the old slot %d", tick, tickSlotX(0))
	}
	motion := &b.workspaceMotion
	timer := motion.timer
	if timer == nil {
		t.Fatal("the switch did not arm a frame timer")
	}

	// An unchanged draw must not arm a second timer for the same run.
	b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
	if motion.timer != timer {
		t.Fatal("an unchanged draw replaced the run's timer")
	}

	// Age the travel past its duration; the next draw settles and stops.
	motion.mu.Lock()
	motion.fade.startedAt = time.Now().Add(-2 * theme.WorkspaceTickDuration)
	motion.mu.Unlock()
	tick = b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
	if tick != tickSlotX(2) {
		t.Fatalf("settled tick = %d, want %d", tick, tickSlotX(2))
	}
	if motion.timer != nil {
		t.Fatal("the settle left a frame timer armed")
	}
	if motion.fade.running {
		t.Fatal("the settle left the travel running")
	}
}

func TestWorkspaceTickSecondSwitchTakesOverWithoutStaleFrame(t *testing.T) {
	b, frames := newMotionBar(t)
	b.workspaceTickFor(numberedWorkspaces(5, 0), 1)
	b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
	motion := &b.workspaceMotion
	motion.mu.Lock()
	firstGeneration, firstTimer := motion.generation, motion.timer
	motion.mu.Unlock()

	b.workspaceTickFor(numberedWorkspaces(5, 1), 1)
	motion.mu.Lock()
	secondGeneration, secondTimer := motion.generation, motion.timer
	motion.mu.Unlock()
	if secondTimer == nil || secondTimer == firstTimer {
		t.Fatal("the second switch did not replace the old timer")
	}
	if secondGeneration == firstGeneration {
		t.Fatal("the second switch kept the old run's generation")
	}

	b.workspaceFrame(firstGeneration)
	if *frames != 0 {
		t.Fatal("a stale frame callback requested a repaint")
	}
	motion.mu.Lock()
	timerStillLive := motion.timer == secondTimer
	running := motion.fade.running
	motion.mu.Unlock()
	if !timerStillLive || !running {
		t.Fatal("a stale frame callback disturbed the newer run")
	}

	b.workspaceFrame(secondGeneration)
	if *frames != 1 {
		t.Fatalf("frame hook calls = %d, want 1", *frames)
	}
	motion.mu.Lock()
	timer := motion.timer
	motion.mu.Unlock()
	if timer != nil {
		t.Fatal("the live callback left its timer armed")
	}
}

func TestWorkspaceTickMotionStopsOnBarLifecycle(t *testing.T) {
	tests := []struct {
		name string
		stop func(*Bar)
	}{
		{"BeginDrag", func(b *Bar) { b.BeginDrag() }},
		{"SetPlacement", func(b *Bar) { b.SetPlacement(theme.BarPlacement{Height: theme.BarHeight}) }},
		{"Destroy", func(b *Bar) { b.Destroy() }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b, _ := newMotionBar(t)
			b.workspaceTickFor(numberedWorkspaces(5, 0), 1)
			b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
			if b.workspaceMotion.timer == nil {
				t.Fatal("the switch did not arm a timer")
			}
			test.stop(b)
			if b.workspaceMotion.timer != nil {
				t.Fatalf("%s left a frame timer armed", test.name)
			}
			if b.workspaceMotion.fade.running {
				t.Fatalf("%s left the travel running", test.name)
			}
			if b.workspaceMotion.fade.tickX != tickSlotX(2) {
				t.Fatalf("%s left the tick at %d, want the target %d",
					test.name, b.workspaceMotion.fade.tickX, tickSlotX(2))
			}
		})
	}
}

func TestWorkspaceTickIdleArmsNoTimer(t *testing.T) {
	b, _ := newMotionBar(t)
	b.workspaceTickFor(numberedWorkspaces(5, 0), 1)
	b.workspaceTickFor(numberedWorkspaces(5, 0), 1)
	if b.workspaceMotion.timer != nil {
		t.Fatal("an idle bar armed a workspace frame timer")
	}
}

func TestWorkspaceTickUnnamedOutputStaysStatic(t *testing.T) {
	b := &Bar{outputName: ""}
	b.workspaceMotion.frameInterval = time.Hour
	frames := 0
	b.workspaceRepaint = func() { frames++ }
	t.Cleanup(b.stopWorkspaceMotion)

	b.workspaceTickFor(numberedWorkspaces(5, 0), 1)
	tick := b.workspaceTickFor(numberedWorkspaces(5, 2), 1)
	if tick != tickSlotX(2) {
		t.Fatalf("unnamed output tick = %d, want the static active slot %d", tick, tickSlotX(2))
	}
	if b.workspaceMotion.timer != nil || b.workspaceMotion.fade.running {
		t.Fatal("an unnamed output armed the tick travel")
	}
	if frames != 0 {
		t.Fatalf("frame hook calls = %d, want 0", frames)
	}
}
