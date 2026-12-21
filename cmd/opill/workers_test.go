package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/system"
)

func TestPostActionBoundedNonBlocking(t *testing.T) {
	jobs := make(chan string, actionQueueSize)
	for i := 0; i < actionQueueSize; i++ {
		if !postAction(jobs, "next") {
			t.Fatalf("postAction rejected job %d before queue was full", i)
		}
	}
	if postAction(jobs, "next") {
		t.Fatal("postAction accepted a job into a full queue")
	}
	if len(jobs) != actionQueueSize {
		t.Fatalf("queue length = %d, want %d", len(jobs), actionQueueSize)
	}
}

func TestActionWorkerDrainsAndExitsOnClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	jobs := make(chan string, actionQueueSize)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var got []string
	startActionWorker(ctx, jobs, func(command string) {
		mu.Lock()
		got = append(got, command)
		mu.Unlock()
	}, &wg)

	for _, command := range []string{"prev", "playpause", "next"} {
		if !postAction(jobs, command) {
			t.Fatalf("postAction rejected %q", command)
		}
	}
	close(jobs)

	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not exit after jobs channel closed")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0] != "prev" || got[1] != "playpause" || got[2] != "next" {
		t.Fatalf("worker handled %v, want [prev playpause next]", got)
	}
}

func stepTestWorkspaces(activeID uint64) []niri.Workspace {
	return []niri.Workspace{
		{ID: 1, Idx: 1, IsActive: activeID == 1},
		{ID: 2, Idx: 2, IsActive: activeID == 2},
		{ID: 3, Idx: 3, IsActive: activeID == 3},
		{ID: 4, Idx: 4, IsActive: activeID == 4},
	}
}

func TestWorkspaceStepTrackerAdvancesSequentiallyBeforeNiriCatchesUp(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)

	for i, want := range []uint64{2, 3, 4} {
		id, ok := tracker.step(snapshot, 1, base.Add(time.Duration(i)*50*time.Millisecond), nil)
		if !ok || id != want {
			t.Fatalf("step %d = (%d, %v), want (%d, true)", i+1, id, ok, want)
		}
	}
	if id, ok := tracker.step(snapshot, 1, base.Add(180*time.Millisecond), nil); ok {
		t.Fatalf("step past last workspace = (%d, true), want no move", id)
	}
}

func TestWorkspaceStepTrackerPreservesNewerTargetsOnIntermediateAck(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)

	if id, ok := tracker.step(snapshot, 1, base, nil); !ok || id != 2 {
		t.Fatalf("step 1 = (%d, %v), want (2, true)", id, ok)
	}
	if id, ok := tracker.step(snapshot, 1, base.Add(40*time.Millisecond), nil); !ok || id != 3 {
		t.Fatalf("step 2 = (%d, %v), want (3, true)", id, ok)
	}

	// Niri acknowledges workspace 2 while workspace 3 is still in flight.
	intermediate := stepTestWorkspaces(2)
	tracker.observe(intermediate)
	if !tracker.hasPending() {
		t.Fatal("intermediate acknowledgement cleared newer pending target 3")
	}
	// A third scroll must advance from pending target 3 to 4, not re-enqueue 3.
	if id, ok := tracker.step(intermediate, 1, base.Add(80*time.Millisecond), nil); !ok || id != 4 {
		t.Fatalf("step 3 after intermediate ack = (%d, %v), want (4, true)", id, ok)
	}
	// Once Niri catches up to the newest target, pending clears.
	tracker.observe(stepTestWorkspaces(4))
	if tracker.hasPending() {
		t.Fatal("pending targets survived final acknowledgement")
	}
}

func TestWorkspaceStepTrackerDoesNotAdvanceWhenEnqueueFails(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)

	if id, ok := tracker.step(snapshot, 1, base, func(uint64) bool { return false }); ok {
		t.Fatalf("failed enqueue returned (%d, true), want (0, false)", id)
	}
	if tracker.hasPending() {
		t.Fatal("failed enqueue recorded optimistic pending target")
	}
	if id, ok := tracker.step(snapshot, 1, base.Add(20*time.Millisecond), func(uint64) bool { return true }); !ok || id != 2 {
		t.Fatalf("retry after failed enqueue = (%d, %v), want (2, true)", id, ok)
	}
}

func TestWorkspaceStepTrackerPreservesPendingAcrossDirectionReversal(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)

	// Scroll forward (1 -> 2), then immediately reverse (2 -> 1).
	if id, ok := tracker.step(snapshot, 1, base, nil); !ok || id != 2 {
		t.Fatalf("forward step = (%d, %v), want (2, true)", id, ok)
	}
	if id, ok := tracker.step(snapshot, -1, base.Add(20*time.Millisecond), nil); !ok || id != 1 {
		t.Fatalf("reverse step = (%d, %v), want (1, true)", id, ok)
	}
	// A rejected forward enqueue must not clear pending [2, 1].
	if id, ok := tracker.step(snapshot, 1, base.Add(30*time.Millisecond), func(uint64) bool { return false }); ok {
		t.Fatalf("rejected step = (%d, true), want (0, false)", id)
	}
	// Niri acknowledges intermediate target 2 while return target 1 is still queued.
	ack2 := stepTestWorkspaces(2)
	tracker.observe(ack2)
	if !tracker.hasPending() {
		t.Fatal("intermediate acknowledgement cleared pending return target 1")
	}
	// Next forward step must advance from pending target 1 -> 2, not 2 -> 3.
	if id, ok := tracker.step(ack2, 1, base.Add(50*time.Millisecond), nil); !ok || id != 2 {
		t.Fatalf("step after reversal and intermediate ack = (%d, %v), want (2, true)", id, ok)
	}
}

func TestWorkspaceStepTrackerResetsWhenNiriCatchesUp(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)
	if id, ok := tracker.step(snapshot, 1, base, nil); !ok || id != 2 {
		t.Fatalf("initial step = (%d, %v), want (2, true)", id, ok)
	}

	caughtUp := stepTestWorkspaces(2)
	tracker.observe(caughtUp)
	if tracker.hasPending() {
		t.Fatal("pending target survived Niri reporting new active workspace")
	}
	if id, ok := tracker.step(caughtUp, 1, base.Add(100*time.Millisecond), nil); !ok || id != 3 {
		t.Fatalf("step after catch-up = (%d, %v), want (3, true)", id, ok)
	}
}

func TestWorkspaceStepTrackerResetsOnExternalJump(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)
	if id, ok := tracker.step(snapshot, 1, base, nil); !ok || id != 2 {
		t.Fatalf("initial step = (%d, %v), want (2, true)", id, ok)
	}

	// External keybind jumps straight to workspace 4, which was never queued.
	tracker.observe(stepTestWorkspaces(4))
	if tracker.hasPending() {
		t.Fatal("pending target survived external workspace jump")
	}
}

func TestWorkspaceStepTrackerResetsAfterTimeout(t *testing.T) {
	base := time.Unix(1000, 0)
	snapshot := stepTestWorkspaces(1)
	var tracker workspaceStepTracker
	tracker.observe(snapshot)
	if id, ok := tracker.step(snapshot, 1, base, nil); !ok || id != 2 {
		t.Fatalf("initial step = (%d, %v), want (2, true)", id, ok)
	}

	// With the stale snapshot still reporting workspace 1, an expired pending
	// target must restart from Niri's active workspace instead of skipping.
	id, ok := tracker.step(snapshot, 1, base.Add(workspaceStepTTL+time.Millisecond), nil)
	if !ok || id != 2 {
		t.Fatalf("step after timeout = (%d, %v), want (2, true)", id, ok)
	}
	if id, ok := tracker.step(snapshot, 1, base.Add(workspaceStepTTL+50*time.Millisecond), nil); !ok || id != 3 {
		t.Fatalf("step after re-arming pending = (%d, %v), want (3, true)", id, ok)
	}
}

func TestActionWorkerDropsWhenSaturatedAndStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	jobs := make(chan uint64, actionQueueSize)
	var wg sync.WaitGroup
	started := make(chan struct{})
	release := make(chan struct{})
	startActionWorker(ctx, jobs, func(uint64) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
	}, &wg)

	if !postAction(jobs, uint64(1)) {
		t.Fatal("postAction rejected initial job")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start handling initial job")
	}
	for i := 0; i < actionQueueSize; i++ {
		if !postAction(jobs, uint64(i+2)) {
			t.Fatalf("postAction rejected queued job %d", i)
		}
	}
	if postAction(jobs, uint64(99)) {
		t.Fatal("postAction accepted a job while worker queue was full")
	}

	cancel()
	close(release)
	close(jobs)

	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not exit after cancellation")
	}
}

func TestWorkspaceSelectionFocusedFirstAndOutputFilter(t *testing.T) {
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, Output: "DP-1", IsActive: true},
		{ID: 2, Idx: 2, Output: "DP-1"},
		{ID: 3, Idx: 1, Output: "HDMI-A-1", IsActive: true},
		{ID: 4, Idx: 2, Output: "HDMI-A-1", IsFocused: true},
	}
	if id, ok := workspaceSelectionID(workspaces); !ok || id != 4 {
		t.Fatalf("focused-first selection = (%d,%v), want focused ID 4", id, ok)
	}
	filtered := restrictWorkspacesToOutput(workspaces, "HDMI-A-1")
	if len(filtered) != 2 || filtered[0].ID != 3 || filtered[1].ID != 4 {
		t.Fatalf("focused output filter = %+v, want HDMI-A-1 workspaces", filtered)
	}
	if group := workspaceOutputGroup(filtered); group != "HDMI-A-1" {
		t.Fatalf("group = %q, want HDMI-A-1", group)
	}
	// Without a focused flag, the first Active workspace becomes the anchor.
	activeOnly := []niri.Workspace{
		{ID: 10, Idx: 1, Output: "DP-1"},
		{ID: 11, Idx: 2, Output: "DP-1", IsActive: true},
		{ID: 12, Idx: 3, Output: "DP-1", IsActive: true},
	}
	if id, ok := workspaceSelectionID(activeOnly); !ok || id != 11 {
		t.Fatalf("active fallback selection = (%d,%v), want 11", id, ok)
	}
}

func TestWorkspaceStepTrackerFocusedFirstOutputGroupAndEmptyReset(t *testing.T) {
	base := time.Unix(1000, 0)
	outputA := []niri.Workspace{
		{ID: 1, Idx: 1, Output: "DP-1", IsActive: true},
		{ID: 2, Idx: 2, Output: "DP-1"},
		{ID: 3, Idx: 3, Output: "DP-1"},
	}
	outputB := []niri.Workspace{
		{ID: 10, Idx: 1, Output: "HDMI-A-1", IsActive: true},
		{ID: 11, Idx: 2, Output: "HDMI-A-1", IsFocused: true},
		{ID: 12, Idx: 3, Output: "HDMI-A-1"},
	}
	var tracker workspaceStepTracker
	tracker.observe(outputB)
	// Focused-first starts at 11 (not the first Active 10), so +1 advances to 12.
	if id, ok := tracker.step(outputB, 1, base, nil); !ok || id != 12 {
		t.Fatalf("focused-first step = (%d,%v), want 12", id, ok)
	}
	// Switching output groups clears pending steps and reseeds silently.
	tracker.observe(outputA)
	if tracker.hasPending() {
		t.Fatal("output-group change preserved pending steps")
	}
	if id, ok := tracker.step(outputA, 1, base.Add(20*time.Millisecond), nil); !ok || id != 2 {
		t.Fatalf("step in new output = (%d,%v), want 2", id, ok)
	}
	// Empty snapshot clears pending and resets the baseline.
	tracker.observe(nil)
	if tracker.hasPending() || tracker.observed {
		t.Fatal("empty snapshot did not clear tracker state")
	}
	tracker.observe(outputA)
	if tracker.hasPending() {
		t.Fatal("baseline after empty snapshot queued pending work")
	}
	if id, ok := tracker.step(outputA, 1, base.Add(40*time.Millisecond), nil); !ok || id != 2 {
		t.Fatalf("step after empty snapshot = (%d,%v), want 2", id, ok)
	}
	// Stepping with an empty list also clears pending state.
	tracker.step(nil, 1, base.Add(60*time.Millisecond), nil)
	if tracker.hasPending() {
		t.Fatal("empty-list step preserved pending state")
	}
}

func TestRecordingStateFromSnapshotMapsBootAnchor(t *testing.T) {
	snapshot := system.Snapshot{
		Recording: true,
		RecordingInfo: system.RecordingInfo{
			PID:        42,
			StartTicks: 12345,
			StartBoot:  90 * time.Second,
			StartKnown: true,
		},
	}
	got := recordingStateFromSnapshot(snapshot)
	want := island.RecordingState{
		Active:     true,
		PID:        42,
		StartTicks: 12345,
		StartBoot:  90 * time.Second,
		StartKnown: true,
	}
	if got != want {
		t.Fatalf("recordingStateFromSnapshot = %+v, want %+v", got, want)
	}
	snapshot.Recording = false
	got = recordingStateFromSnapshot(snapshot)
	if got.Active || got.StartKnown || got.StartBoot != 0 {
		t.Fatalf("inactive snapshot mapped elapsed anchor: %+v", got)
	}
}
