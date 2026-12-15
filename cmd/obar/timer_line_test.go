package main

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
)

func TestTimerLineFromSnapshotStates(t *testing.T) {
	if line := timerLineFromSnapshot(timer.Snapshot{State: timer.StateIdle}); line != nil {
		t.Fatalf("idle line = %+v, want nil", line)
	}
	if line := timerLineFromSnapshot(timer.Snapshot{State: timer.StateAwaitingNext, Total: time.Minute, Remaining: time.Minute}); line != nil {
		t.Fatalf("awaiting line = %+v, want nil", line)
	}
	running := timerLineFromSnapshot(timer.Snapshot{
		State: timer.StateRunning, Mode: timer.ModeStandard, Phase: timer.PhaseFocus,
		Total: 10 * time.Minute, Remaining: 4 * time.Minute,
	})
	if running == nil || running.Total != 10*time.Minute || running.Remaining != 4*time.Minute ||
		running.Paused || running.Break {
		t.Fatalf("running line = %+v", running)
	}
	paused := timerLineFromSnapshot(timer.Snapshot{
		State: timer.StatePaused, Mode: timer.ModeStandard, Total: 10 * time.Minute, Remaining: 4 * time.Minute,
	})
	if paused == nil || !paused.Paused || paused.Break {
		t.Fatalf("paused line = %+v", paused)
	}
	brk := timerLineFromSnapshot(timer.Snapshot{
		State: timer.StateRunning, Mode: timer.ModePomodoro, Phase: timer.PhaseBreak,
		Total: timer.PomodoroBreak, Remaining: timer.PomodoroBreak,
	})
	if brk == nil || !brk.Break || brk.Paused {
		t.Fatalf("break line = %+v", brk)
	}
	focus := timerLineFromSnapshot(timer.Snapshot{
		State: timer.StateRunning, Mode: timer.ModePomodoro, Phase: timer.PhaseFocus,
		Total: timer.PomodoroFocus, Remaining: timer.PomodoroFocus,
	})
	if focus == nil || focus.Break {
		t.Fatalf("focus line = %+v, want non-break", focus)
	}

	// A full Pomodoro cycle resets the break flag when the next focus begins.
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	now := start
	ctrl := timer.New(func() time.Time { return now })
	ctrl.StartPomodoro()
	now = now.Add(timer.PomodoroFocus)
	if event, changed := ctrl.TickNow(); !changed || !event.Completed {
		t.Fatal("focus did not complete")
	}
	if line := timerLineFromSnapshot(ctrl.SnapshotNow()); line == nil || !line.Break {
		t.Fatalf("break snapshot line = %+v, want break", line)
	}
	now = now.Add(timer.PomodoroBreak)
	if event, changed := ctrl.TickNow(); !changed || !event.Completed {
		t.Fatal("break did not complete")
	}
	if line := timerLineFromSnapshot(ctrl.SnapshotNow()); line != nil {
		t.Fatalf("awaiting snapshot line = %+v, want nil", line)
	}
	ctrl.StartNextFocus()
	if line := timerLineFromSnapshot(ctrl.SnapshotNow()); line == nil || line.Break ||
		line.Total != timer.PomodoroFocus || line.Remaining != timer.PomodoroFocus {
		t.Fatalf("next focus line = %+v, want fresh focus", line)
	}
}

func TestTimerLineWakeIntervalCaps(t *testing.T) {
	tests := []struct {
		name          string
		total         time.Duration
		remaining     time.Duration
		physicalWidth int32
		want          time.Duration
	}{
		{"no visible width uses 1s", 25 * time.Minute, 25 * time.Minute, 0, time.Second},
		{"width one pixel per frame", 25 * time.Minute, 25 * time.Minute, 1920, 25 * time.Minute / 1920},
		{"min 24 fps cap", time.Second, time.Second, 1920, theme.TimerLineMinInterval},
		{"max 1s cap", 24 * time.Hour, 24 * time.Hour, 100, time.Second},
		{"remaining caps expiry", 25 * time.Minute, 250 * time.Millisecond, 1920, 250 * time.Millisecond},
		{"zero remaining wakes now", time.Minute, 0, 1920, 0},
		{"negative remaining wakes now", time.Minute, -time.Second, 1920, 0},
		{"invalid total falls back", 0, 500 * time.Millisecond, 1920, 500 * time.Millisecond},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := timerLineWakeInterval(test.total, test.remaining, test.physicalWidth); got != test.want {
				t.Fatalf("interval = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTimerLineDisabledCadencePreservesExpiry(t *testing.T) {
	// With settings.timerProgress=false, widestTimerBar returns 0 immediately:
	// the wake cadence stays at most one second and still wakes exactly at
	// expiry so the open timer menu refreshes on completion.
	tests := []struct {
		name      string
		total     time.Duration
		remaining time.Duration
		want      time.Duration
	}{
		{"disabled long timer uses one second steps", 25 * time.Minute, 25 * time.Minute, time.Second},
		{"disabled cadence keeps exact sub-second expiry", 25 * time.Minute, 250 * time.Millisecond, 250 * time.Millisecond},
		{"disabled cadence keeps exact expiry under one second", 25 * time.Minute, 750 * time.Millisecond, 750 * time.Millisecond},
		{"disabled cadence keeps exact one-second expiry", 25 * time.Minute, time.Second, time.Second},
		{"disabled cadence wakes immediately at zero", 25 * time.Minute, 0, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := timerLineWakeInterval(test.total, test.remaining, 0); got != test.want {
				t.Fatalf("interval = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTimerLineChangedSkipsUnchanged(t *testing.T) {
	full := &bar.TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
	if timerLineChanged(nil, nil, 100) {
		t.Fatal("nil-to-nil invalidated")
	}
	if timerLineChanged(full, full, 100) {
		t.Fatal("same line invalidated")
	}
	// A tick that does not change the ceil pixel width on this output is skipped.
	slightlyShorter := &bar.TimerLine{Remaining: 59160 * time.Millisecond, Total: 2 * time.Minute}
	if full.Width(100) != slightlyShorter.Width(100) {
		t.Fatal("test fixture did not keep the same pixel width")
	}
	if timerLineChanged(full, slightlyShorter, 100) {
		t.Fatal("unchanged pixel width invalidated")
	}
	// The same fraction on a wider output changes the pixel width.
	if !timerLineChanged(full, slightlyShorter, 101) {
		t.Fatal("changed pixel width did not invalidate")
	}
	if !timerLineChanged(nil, full, 100) || !timerLineChanged(full, nil, 100) {
		t.Fatal("show/hide did not invalidate")
	}
	paused := *full
	paused.Paused = true
	if !timerLineChanged(full, &paused, 100) {
		t.Fatal("running-to-paused color change did not invalidate")
	}
	brk := *full
	brk.Break = true
	if !timerLineChanged(&paused, &brk, 100) {
		t.Fatal("paused-to-break color change did not invalidate")
	}
	hiddenPaused := &bar.TimerLine{Total: 2 * time.Minute}
	hiddenBreak := &bar.TimerLine{Total: 2 * time.Minute, Break: true}
	if timerLineChanged(hiddenPaused, hiddenBreak, 100) {
		t.Fatal("hidden color change invalidated")
	}
	if timerLineChanged(nil, full, 0) {
		t.Fatal("zero-width output invalidated")
	}
}

func TestTimerMenuSnapshotChanged(t *testing.T) {
	base := timer.Snapshot{
		State: timer.StateRunning, Mode: timer.ModeStandard, Phase: timer.PhaseFocus,
		Total: 10 * time.Minute, Remaining: 5 * time.Minute, ProgressPercent: 50, ClockText: "05:00",
	}
	animated := base
	animated.Remaining = 4*time.Minute + 59*time.Second
	animated.ProgressPercent = 50.2
	if timerMenuSnapshotChanged(base, animated) {
		t.Fatal("progress-only animation rebuilt the timer menu")
	}
	text := animated
	text.ClockText = "04:59"
	if !timerMenuSnapshotChanged(base, text) {
		t.Fatal("clock text change did not rebuild the timer menu")
	}
	paused := base
	paused.State = timer.StatePaused
	if !timerMenuSnapshotChanged(base, paused) {
		t.Fatal("state change did not rebuild the timer menu")
	}
	brk := base
	brk.Mode = timer.ModePomodoro
	brk.Phase = timer.PhaseBreak
	if !timerMenuSnapshotChanged(base, brk) {
		t.Fatal("phase change did not rebuild the timer menu")
	}
	next := brk
	next.Cycle = 2
	if !timerMenuSnapshotChanged(brk, next) {
		t.Fatal("cycle change did not rebuild the timer menu")
	}
}
