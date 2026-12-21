package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/ipc"
	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/testutil"
)

type timerTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *timerTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *timerTestClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type fakeTimerWake struct {
	mu     sync.Mutex
	delays []time.Duration
	armErr error
	closed bool
}

func (w *fakeTimerWake) Arm(delay time.Duration) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return errors.New("closed timer wake")
	}
	if w.armErr != nil {
		return w.armErr
	}
	w.delays = append(w.delays, delay)
	return nil
}

func (w *fakeTimerWake) Close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
}

func (w *fakeTimerWake) delayList() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]time.Duration, len(w.delays))
	copy(out, w.delays)
	return out
}

func (w *fakeTimerWake) isClosed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

type fakeWakeFactory struct {
	mu        sync.Mutex
	wakes     []*fakeTimerWake
	createErr error
	armErr    error
}

func (f *fakeWakeFactory) newWake(_ chan<- struct{}) (timerWake, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return nil, f.createErr
	}
	wake := &fakeTimerWake{armErr: f.armErr}
	f.wakes = append(f.wakes, wake)
	return wake, nil
}

func (f *fakeWakeFactory) last() *fakeTimerWake {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.wakes) == 0 {
		return nil
	}
	return f.wakes[len(f.wakes)-1]
}

func (f *fakeWakeFactory) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.wakes)
}

type timerCoordRig struct {
	island  *island.Island
	clock   *timerTestClock
	factory *fakeWakeFactory
	coord   *timerCoordinator
	base    time.Time
}

func newTimerCoordRig(t *testing.T) *timerCoordRig {
	t.Helper()
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	clock := &timerTestClock{now: base}
	inst := island.NewHeadless(base)
	factory := &fakeWakeFactory{}
	coord := newTimerCoordinatorWith(inst, clock.Now, clock.Now, factory.newWake)
	t.Cleanup(coord.Close)
	return &timerCoordRig{island: inst, clock: clock, factory: factory, coord: coord, base: base}
}

func TestTimerCoordinatorVisibilityRearmsSecondAlignedVsCompletionOnly(t *testing.T) {
	rig := newTimerCoordRig(t)
	// A covering Media panel hides the selected compact Timer view, so start
	// must arm only for the completion deadline (no per-second wakes).
	if got := rig.island.SetPanel(island.PanelMedia, rig.base); got != island.PanelMedia {
		t.Fatalf("open cover panel=%v", got)
	}
	if err := rig.coord.Start(5 * time.Minute); err != nil {
		t.Fatalf("start hidden: %v", err)
	}
	wake := rig.factory.last()
	if wake == nil {
		t.Fatal("start hidden created no wake")
	}
	if delays := wake.delayList(); len(delays) != 1 || delays[0] != 5*time.Minute {
		t.Fatalf("hidden start delays=%v, want [5m]", delays)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerRunning {
		t.Fatalf("hidden timer snapshot phase=%v", info.Phase)
	}
	// Closing the cover reveals compact Timer: rearm for the next second.
	rig.island.SetPanel(island.PanelNone, rig.clock.Now())
	if err := rig.coord.Reconcile(); err != nil {
		t.Fatalf("reveal reconcile: %v", err)
	}
	delays := wake.delayList()
	if len(delays) != 2 || delays[1] != time.Second {
		t.Fatalf("visible reveal delays=%v, want ...1s", delays)
	}
	// Hiding again returns to completion-only.
	rig.island.SetPanel(island.PanelMedia, rig.clock.Now())
	if err := rig.coord.Reconcile(); err != nil {
		t.Fatalf("hide reconcile: %v", err)
	}
	delays = wake.delayList()
	if len(delays) != 3 || delays[2] != 5*time.Minute {
		t.Fatalf("hide rearm delays=%v, want ...5m", delays)
	}
	// Revealing via Uncovered Timer panel is also visible.
	rig.island.SetPanel(island.PanelNone, rig.clock.Now())
	if err := rig.coord.Reconcile(); err != nil {
		t.Fatalf("reveal2 reconcile: %v", err)
	}
	delays = wake.delayList()
	if len(delays) != 4 || delays[3] != time.Second {
		t.Fatalf("panel reveal delays=%v, want ...1s", delays)
	}

	// OSD coverage hides compact Timer on start as well.
	rig2 := newTimerCoordRig(t)
	rig2.island.ShowOSD(island.OSDLevel{Kind: island.OSDVolume, Percent: 40}, rig2.base)
	if err := rig2.coord.Start(2 * time.Minute); err != nil {
		t.Fatalf("start under OSD: %v", err)
	}
	if delays := rig2.factory.last().delayList(); len(delays) != 1 || delays[0] != 2*time.Minute {
		t.Fatalf("OSD-hidden start delays=%v, want [2m]", delays)
	}

	// An open Timer control card is visible even when compact selection was
	// previously hidden.
	rig3 := newTimerCoordRig(t)
	rig3.island.SetPanel(island.PanelTimer, rig3.base)
	if err := rig3.coord.Start(5 * time.Minute); err != nil {
		t.Fatalf("start with timer panel: %v", err)
	}
	if delays := rig3.factory.last().delayList(); len(delays) != 1 || delays[0] != time.Second {
		t.Fatalf("Timer-panel visible start delays=%v, want [1s]", delays)
	}
}

func TestTimerCoordinatorPublishesOnlyChangedDisplayedSecond(t *testing.T) {
	rig := newTimerCoordRig(t)
	if err := rig.coord.Start(5 * time.Minute); err != nil {
		t.Fatalf("start: %v", err)
	}
	info, _ := rig.island.TimerSnapshot()
	if info.Phase != island.TimerRunning || info.Remaining != 5*time.Minute {
		t.Fatalf("initial snapshot = %+v", info)
	}
	// Advance less than one displayed second boundary: no snapshot publish.
	rig.clock.Advance(500 * time.Millisecond)
	if err := rig.coord.OnWake(); err != nil {
		t.Fatalf("early wake: %v", err)
	}
	info, _ = rig.island.TimerSnapshot()
	if info.Remaining != 5*time.Minute {
		t.Fatalf("sub-second tick published snapshot: %+v", info)
	}
	// Crossing the displayed second updates the published snapshot once.
	rig.clock.Advance(600 * time.Millisecond)
	if err := rig.coord.OnWake(); err != nil {
		t.Fatalf("boundary wake: %v", err)
	}
	info, _ = rig.island.TimerSnapshot()
	if info.Phase != island.TimerRunning || info.Remaining >= 5*time.Minute ||
		info.Remaining > 4*time.Minute+59*time.Second {
		t.Fatalf("boundary tick snapshot = %+v", info)
	}
	if rig.coord.published.seconds != 299 {
		t.Fatalf("published displayed seconds = %d, want 299", rig.coord.published.seconds)
	}
}

func TestTimerCoordinatorPauseAtCompletionAndSuspendJump(t *testing.T) {
	rig := newTimerCoordRig(t)
	if err := rig.coord.Start(5 * time.Second); err != nil {
		t.Fatalf("start: %v", err)
	}
	wake := rig.factory.last()
	rig.clock.Advance(6 * time.Second)
	if err := rig.coord.Pause(); !errors.Is(err, errTimerNotRunning) {
		t.Fatalf("pause past deadline error=%v, want errTimerNotRunning", err)
	}
	if !wake.isClosed() || rig.coord.wake != nil {
		t.Fatal("pause at completion left wake backend active")
	}
	if !rig.island.TimerDone() {
		t.Fatal("pause at completion did not latch completion")
	}
	if info, done := rig.island.TimerSnapshot(); info.Phase != island.TimerIdle || !done {
		t.Fatalf("completion snapshot=%+v done=%v", info, done)
	}
	if err := rig.coord.Cancel(); err != nil {
		t.Fatalf("cancel latched completion: %v", err)
	}
	if rig.island.TimerDone() {
		t.Fatal("cancel did not clear latched completion")
	}
	if err := rig.coord.Cancel(); !errors.Is(err, errTimerIdle) {
		t.Fatalf("cancel idle error=%v, want errTimerIdle", err)
	}

	// Hidden timer armed for completion only; a boottime/suspend jump past the
	// deadline completes on wake without any per-second intermediate wake.
	rig2 := newTimerCoordRig(t)
	rig2.island.SetPanel(island.PanelMedia, rig2.base)
	if err := rig2.coord.Start(10 * time.Second); err != nil {
		t.Fatalf("start hidden: %v", err)
	}
	rig2.clock.Advance(15 * time.Second)
	if err := rig2.coord.OnWake(); err != nil {
		t.Fatalf("suspend wake: %v", err)
	}
	if !rig2.island.TimerDone() || rig2.coord.wake != nil {
		t.Fatalf("suspend jump done=%v wake=%v", rig2.island.TimerDone(), rig2.coord.wake)
	}

	// Reconcile also catches up a suspend jump on reveal.
	rig3 := newTimerCoordRig(t)
	rig3.island.SetPanel(island.PanelMedia, rig3.base)
	if err := rig3.coord.Start(10 * time.Second); err != nil {
		t.Fatalf("start hidden reconcile: %v", err)
	}
	rig3.clock.Advance(12 * time.Second)
	rig3.island.SetPanel(island.PanelNone, rig3.clock.Now())
	if err := rig3.coord.Reconcile(); err != nil {
		t.Fatalf("reconcile suspend jump: %v", err)
	}
	if !rig3.island.TimerDone() {
		t.Fatal("reconcile suspend jump did not complete timer")
	}
}

func TestTimerCoordinatorFailedArmingRollsBack(t *testing.T) {
	// Wake creation failure leaves no controller state or backend.
	rig := newTimerCoordRig(t)
	rig.factory.createErr = errors.New("create boom")
	if err := rig.coord.Start(time.Minute); err == nil || !strings.Contains(err.Error(), "create boom") {
		t.Fatalf("start create failure err=%v", err)
	}
	if rig.coord.wake != nil || rig.coord.ctrl.Running() {
		t.Fatal("create failure left active timer or wake")
	}
	if info, done := rig.island.TimerSnapshot(); info.Phase != island.TimerIdle || done {
		t.Fatalf("create failure island snapshot=%+v done=%v", info, done)
	}

	// Arm failure closes the created backend and resets controller state.
	rig2 := newTimerCoordRig(t)
	rig2.factory.armErr = errors.New("arm boom")
	if err := rig2.coord.Start(time.Minute); err == nil || !strings.Contains(err.Error(), "arm boom") {
		t.Fatalf("start arm failure err=%v", err)
	}
	if rig2.factory.count() != 1 || !rig2.factory.last().isClosed() {
		t.Fatalf("arm failure wake count=%d closed=%v", rig2.factory.count(), rig2.factory.last().isClosed())
	}
	if rig2.coord.wake != nil || rig2.coord.ctrl.Running() || rig2.island.Mode() == island.ModeTimer {
		t.Fatalf("arm failure left state: wake=%v running=%v mode=%v", rig2.coord.wake, rig2.coord.ctrl.Running(), rig2.island.Mode())
	}
	if _, done := rig2.island.TimerSnapshot(); done {
		t.Fatal("arm failure latched done")
	}

	// Resume arm failure returns to paused with no backend.
	rig3 := newTimerCoordRig(t)
	if err := rig3.coord.Start(time.Minute); err != nil {
		t.Fatalf("start for pause: %v", err)
	}
	if err := rig3.coord.Pause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	rig3.factory.armErr = errors.New("resume arm boom")
	if err := rig3.coord.Resume(); err == nil || !strings.Contains(err.Error(), "resume arm boom") {
		t.Fatalf("resume arm failure err=%v", err)
	}
	if rig3.coord.wake != nil {
		t.Fatal("resume arm failure left wake active")
	}
	if info, _ := rig3.island.TimerSnapshot(); info.Phase != island.TimerPaused {
		t.Fatalf("resume arm failure phase=%v, want paused", info)
	}
	rig3.factory.armErr = nil
	if err := rig3.coord.Resume(); err != nil {
		t.Fatalf("resume retry: %v", err)
	}
	if rig3.coord.wake == nil {
		t.Fatal("resume retry did not arm")
	}
	if err := rig3.coord.Cancel(); err != nil {
		t.Fatalf("cancel after retry: %v", err)
	}
}

func TestTimerCoordinatorRejectsReplaceAndInvalidTransitions(t *testing.T) {
	rig := newTimerCoordRig(t)
	if err := rig.coord.Pause(); !errors.Is(err, errTimerNotRunning) {
		t.Fatalf("pause idle error=%v", err)
	}
	if err := rig.coord.Resume(); !errors.Is(err, errTimerNotPaused) {
		t.Fatalf("resume idle error=%v", err)
	}
	if err := rig.coord.Cancel(); !errors.Is(err, errTimerIdle) {
		t.Fatalf("cancel idle error=%v", err)
	}
	if err := rig.coord.Start(5 * time.Minute); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := rig.coord.Start(time.Minute); !errors.Is(err, errTimerActive) {
		t.Fatalf("replace running error=%v, want errTimerActive", err)
	}
	if err := rig.coord.Resume(); !errors.Is(err, errTimerNotPaused) {
		t.Fatalf("resume running error=%v", err)
	}
	if err := rig.coord.Pause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if err := rig.coord.Start(time.Minute); !errors.Is(err, errTimerActive) {
		t.Fatalf("replace paused error=%v, want errTimerActive", err)
	}
	if err := rig.coord.Pause(); !errors.Is(err, errTimerNotRunning) {
		t.Fatalf("pause paused error=%v", err)
	}
	if err := rig.coord.Cancel(); err != nil {
		t.Fatalf("cancel paused: %v", err)
	}
	if rig.coord.wake != nil {
		t.Fatal("cancel left wake active")
	}
}

func countOpenFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("/proc/self/fd unavailable: %v", err)
	}
	return len(entries)
}

func waitForCondition(t *testing.T, timeout time.Duration, check func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestTimerCoordinatorZeroIdleFDsAndGoroutines(t *testing.T) {
	inst := island.NewHeadless(time.Now())
	coord := newTimerCoordinator(inst)
	defer coord.Close()

	baseFDs := countOpenFDs(t)
	baseGoroutines := runtime.NumGoroutine()
	if coord.wake != nil {
		t.Fatal("idle coordinator holds a wake backend")
	}

	if err := coord.Start(time.Hour); err != nil {
		t.Fatalf("start: %v", err)
	}
	coord.mu.Lock()
	activeWake := coord.wake
	coord.mu.Unlock()
	if activeWake == nil {
		t.Fatal("running timer holds no wake backend")
	}
	if fds := countOpenFDs(t); fds < baseFDs+3 {
		t.Fatalf("running timer fds=%d, want at least %d (timerfd + wake pipe)", fds, baseFDs+3)
	}
	if goroutines := runtime.NumGoroutine(); goroutines < baseGoroutines+1 {
		t.Fatalf("running timer goroutines=%d, want at least %d", goroutines, baseGoroutines+1)
	}

	if err := coord.Pause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if coord.wake != nil {
		t.Fatal("paused timer retained wake backend")
	}
	if !waitForCondition(t, time.Second, func() bool { return countOpenFDs(t) <= baseFDs }) {
		t.Fatalf("paused timer leaked fds: now %d base %d", countOpenFDs(t), baseFDs)
	}
	if !waitForCondition(t, time.Second, func() bool { return runtime.NumGoroutine() <= baseGoroutines }) {
		t.Fatalf("paused timer leaked goroutines: now %d base %d", runtime.NumGoroutine(), baseGoroutines)
	}

	if err := coord.Resume(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if fds := countOpenFDs(t); fds < baseFDs+3 {
		t.Fatalf("resumed timer fds=%d, want at least %d", fds, baseFDs+3)
	}
	if err := coord.Cancel(); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if !waitForCondition(t, time.Second, func() bool { return countOpenFDs(t) <= baseFDs }) {
		t.Fatalf("cancelled timer leaked fds: now %d base %d", countOpenFDs(t), baseFDs)
	}
	if !waitForCondition(t, time.Second, func() bool { return runtime.NumGoroutine() <= baseGoroutines }) {
		t.Fatalf("cancelled timer leaked goroutines: now %d base %d", runtime.NumGoroutine(), baseGoroutines)
	}

	// Hidden completion-only wake fires once and tears down all resources.
	if got := inst.SetPanel(island.PanelMedia, time.Now()); got != island.PanelMedia {
		t.Fatalf("open cover panel=%v", got)
	}
	if err := coord.Start(60 * time.Millisecond); err != nil {
		t.Fatalf("start completion: %v", err)
	}
	select {
	case <-coord.Wake():
	case <-time.After(2 * time.Second):
		t.Fatal("timerfd completion wake did not arrive")
	}
	if err := coord.OnWake(); err != nil {
		t.Fatalf("on completion wake: %v", err)
	}
	if err := coord.OnWake(); err != nil {
		t.Fatalf("on completion wake second: %v", err)
	}
	if !inst.TimerDone() {
		t.Fatal("completion wake did not latch done")
	}
	if !waitForCondition(t, time.Second, func() bool {
		coord.mu.Lock()
		defer coord.mu.Unlock()
		return coord.wake == nil
	}) {
		t.Fatal("completed timer retained wake backend")
	}
	if !waitForCondition(t, time.Second, func() bool { return countOpenFDs(t) <= baseFDs }) {
		t.Fatalf("completed timer leaked fds: now %d base %d", countOpenFDs(t), baseFDs)
	}
	if !waitForCondition(t, time.Second, func() bool { return runtime.NumGoroutine() <= baseGoroutines }) {
		t.Fatalf("completed timer leaked goroutines: now %d base %d", runtime.NumGoroutine(), baseGoroutines)
	}

	// Close while running also joins the reader and closes every FD.
	if err := coord.Start(time.Hour); err != nil {
		t.Fatalf("start before close: %v", err)
	}
	coord.Close()
	if coord.wake != nil {
		t.Fatal("Close retained wake backend")
	}
	if !waitForCondition(t, time.Second, func() bool { return countOpenFDs(t) <= baseFDs }) {
		t.Fatalf("Close leaked fds: now %d base %d", countOpenFDs(t), baseFDs)
	}
	if !waitForCondition(t, time.Second, func() bool { return runtime.NumGoroutine() <= baseGoroutines }) {
		t.Fatalf("Close leaked goroutines: now %d base %d", runtime.NumGoroutine(), baseGoroutines)
	}
}

func TestTimerCoordinatorPointerIntentsSerializeAndRejectStaleSessions(t *testing.T) {
	rig := newTimerCoordRig(t)
	// Opening the timer panel after latched done acknowledges it.
	rig.island.CompleteTimer(rig.base)
	if !rig.island.TimerDone() {
		t.Fatal("complete did not latch")
	}
	if got := rig.island.SetPanel(island.PanelTimer, rig.base); got != island.PanelTimer {
		t.Fatalf("open timer panel=%v", got)
	}
	if rig.island.TimerDone() {
		t.Fatal("opening timer panel did not acknowledge done")
	}
	session, ok := rig.island.TimerPanelSession()
	if !ok {
		t.Fatal("timer panel session unavailable")
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentPauseResume, session: session}); !errors.Is(err, errTimerIdle) {
		t.Fatalf("pause/resume from idle error=%v, want errTimerIdle", err)
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentPreset, duration: 15 * time.Minute, session: session}); err != nil {
		t.Fatalf("preset 15m intent: %v", err)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerRunning || info.Total != 15*time.Minute {
		t.Fatalf("preset intent snapshot=%+v", info)
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentPauseResume, session: session}); err != nil {
		t.Fatalf("pause intent: %v", err)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerPaused {
		t.Fatalf("pause intent phase=%v", info.Phase)
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentPauseResume, session: session}); err != nil {
		t.Fatalf("resume intent: %v", err)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerRunning {
		t.Fatalf("resume intent phase=%v", info.Phase)
	}
	// Closing and reopening invalidates queued intents from the old session.
	rig.island.SetPanel(island.PanelNone, rig.base.Add(time.Second))
	rig.island.SetPanel(island.PanelTimer, rig.base.Add(2*time.Second))
	newSession, ok := rig.island.TimerPanelSession()
	if !ok || newSession == session {
		t.Fatalf("reopen session=%d ok=%v old=%d", newSession, ok, session)
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentCancel, session: session}); !errors.Is(err, errTimerStale) {
		t.Fatalf("stale intent error=%v, want errTimerStale", err)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerRunning {
		t.Fatal("stale intent cancelled active timer")
	}
	if err := rig.coord.HandleIntent(timerIntent{kind: timerIntentCancel, session: newSession}); err != nil {
		t.Fatalf("cancel intent: %v", err)
	}
	if info, _ := rig.island.TimerSnapshot(); info.Phase != island.TimerIdle {
		t.Fatalf("cancel intent phase=%v", info.Phase)
	}
}

func TestTimerCLIAndIPCParsingValidation(t *testing.T) {
	for _, tc := range []struct {
		args []string
		verb string
		arg  string
		err  string
	}{
		{args: []string{"--timer", "open"}, verb: "open"},
		{args: []string{"--timer=open"}, verb: "open"},
		{args: []string{"--timer", "start", "5m"}, verb: "start", arg: "5m"},
		{args: []string{"--timer", "start", "90s"}, verb: "start", arg: "90s"},
		{args: []string{"--timer=start", "1h30m"}, verb: "start", arg: "1h30m"},
		{args: []string{"--timer", "start", "15"}, verb: "start", arg: "15"},
		{args: []string{"--timer", "pause"}, verb: "pause"},
		{args: []string{"--timer", "resume"}, verb: "resume"},
		{args: []string{"--timer", "cancel"}, verb: "cancel"},
		{args: []string{"--timer", "start"}, err: "needs a duration"},
		{args: []string{"--timer", "start", "bogus"}, err: "15m"},
		{args: []string{"--timer", "start", "0"}, err: "15m"},
		{args: []string{"--timer", "bogus"}, err: "unknown timer command"},
		{args: []string{"--timer", "open", "extra"}, err: "unexpected argument"},
	} {
		fs := flag.NewFlagSet("opill", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		timerFlag := fs.String("timer", "", "")
		if err := fs.Parse(tc.args); err != nil {
			if tc.err == "" {
				t.Errorf("%v parse error: %v", tc.args, err)
			}
			continue
		}
		verb, arg, err := timerCommandFromArgs(*timerFlag, fs.Args())
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%v error=%v, want %q", tc.args, err, tc.err)
			}
			continue
		}
		if err != nil || verb != tc.verb || arg != tc.arg {
			t.Errorf("%v = %q/%q/%v, want %q/%q", tc.args, verb, arg, err, tc.verb, tc.arg)
		}
	}

	// IPC wire words omit dashes and validate transitions at ingress.
	for _, tc := range []struct {
		line    string
		kind    string
		verb    string
		arg     string
		problem string
	}{
		{line: "timer open", kind: ipcKindTimer, verb: "open"},
		{line: "timer start 5m", kind: ipcKindTimer, verb: "start", arg: "5m"},
		{line: "timer start 90s", kind: ipcKindTimer, verb: "start", arg: "90s"},
		{line: "timer start 1h30m", kind: ipcKindTimer, verb: "start", arg: "1h30m"},
		{line: "timer start 15", kind: ipcKindTimer, verb: "start", arg: "15"},
		{line: "timer pause", kind: ipcKindTimer, verb: "pause"},
		{line: "timer resume", kind: ipcKindTimer, verb: "resume"},
		{line: "timer cancel", kind: ipcKindTimer, verb: "cancel"},
		{line: "timer", problem: "error timer needs"},
		{line: "timer start", problem: "error start needs a duration"},
		{line: "timer start nope", problem: "error "},
		{line: "timer start 5m extra", problem: "error too many arguments"},
		{line: "timer pause extra", problem: "error pause takes no argument"},
		{line: "timer bogus", problem: "error unknown timer command"},
	} {
		request, problem := parseIPCRequest(tc.line)
		if tc.problem != "" {
			if !strings.HasPrefix(problem, tc.problem) {
				t.Errorf("%q problem=%q, want prefix %q", tc.line, problem, tc.problem)
			}
			continue
		}
		if problem != "" || request.kind != tc.kind || request.verb != tc.verb || request.arg != tc.arg || request.reply == nil {
			t.Errorf("%q parsed=%+v problem=%q, want kind=%q verb=%q arg=%q", tc.line, request, problem, tc.kind, tc.verb, tc.arg)
		}
	}
	for _, tc := range []struct {
		line string
		want string
	}{
		{"timer", "timer open"},
		{"timer start 5m", "timer start 5m"},
		{"timer open", "timer open"},
		{"timer pause", "timer pause"},
		{"timer resume", "timer resume"},
		{"timer cancel", "timer cancel"},
	} {
		verb, arg := "", ""
		if fields := strings.Fields(tc.line); len(fields) > 1 {
			verb = fields[1]
			if verb == "start" && len(fields) > 2 {
				arg = fields[2]
			}
		}
		if got := timerIPCCommand(verb, arg); got != tc.want {
			t.Errorf("timerIPCCommand(%q,%q) = %q, want %q", verb, arg, got, tc.want)
		}
	}
	if conflict := commandConflict(false, false, false, false, false, true, false, true, false, false, false, false); conflict != "cannot combine --timer and --config" {
		t.Fatalf("timer/daemon conflict = %q", conflict)
	}
	if conflict := commandConflict(true, false, false, false, false, true, false, false, false, false, false, false); conflict != "cannot combine --pill and --timer" {
		t.Fatalf("pill/timer conflict = %q", conflict)
	}
	if got := explicitFlags([]string{"--timer", "start", "5m", "--pill", "timer"}); !got["timer"] || !got["pill"] {
		t.Fatalf("explicitFlags timer/pill = %v", got)
	}
}

func TestTimerCLIOneShotOpillSocketOnly(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-timer")
	opillPath, err := ipc.SocketPath(dir, "opill", "wayland-timer")
	if err != nil {
		t.Fatal(err)
	}
	obarPath, err := ipc.SocketPath(dir, "obar", "wayland-timer")
	if err != nil {
		t.Fatal(err)
	}
	obarLines := make(chan string, 4)
	obar := startFakeIPC(t, obarPath, func(line string) string {
		obarLines <- line
		return "ok unexpected"
	})
	defer obar.Close()

	// --timer without a running opill never falls back to obar.
	stdout, stderr := &strings.Builder{}, &strings.Builder{}
	if code := runTimerCLI("start", "5m", stdout, stderr); code != 1 {
		t.Fatalf("runTimerCLI without opill code=%d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "not running") {
		t.Fatalf("runTimerCLI stderr=%q", stderr.String())
	}
	select {
	case line := <-obarLines:
		t.Fatalf("--timer fell back to obar: %q", line)
	default:
	}

	opillPathSrv := opillPath
	lines := make(chan string, 8)
	server := startFakeIPC(t, opillPathSrv, func(line string) string {
		lines <- line
		switch line {
		case "timer start 5m", "timer pause", "timer resume", "timer cancel", "timer open":
			return "ok " + strings.Fields(line)[1]
		default:
			return "error unexpected"
		}
	})
	defer server.Close()
	for _, tc := range []struct {
		verb string
		arg  string
		wire string
	}{
		{verb: "start", arg: "5m", wire: "timer start 5m"},
		{verb: "pause", wire: "timer pause"},
		{verb: "resume", wire: "timer resume"},
		{verb: "cancel", wire: "timer cancel"},
		{verb: "open", wire: "timer open"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := runTimerCLI(tc.verb, tc.arg, stdout, stderr); code != 0 {
			t.Fatalf("runTimerCLI %s code=%d stderr=%q", tc.verb, code, stderr.String())
		}
		if stdout.String() != "ok "+tc.verb+"\n" {
			t.Fatalf("runTimerCLI %s stdout=%q", tc.verb, stdout.String())
		}
		select {
		case line := <-lines:
			if line != tc.wire {
				t.Fatalf("wire line=%q, want %q", line, tc.wire)
			}
		case <-time.After(time.Second):
			t.Fatalf("opill socket saw no %s line", tc.verb)
		}
	}
}
