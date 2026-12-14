package timer

import (
	"testing"
	"time"
)

func fixedClock(start time.Time) (*Controller, *time.Time) {
	now := start
	return New(func() time.Time { return now }), &now
}

func TestParseDuration(t *testing.T) {
	valid := []struct {
		raw  string
		want time.Duration
	}{
		{"45", 45 * time.Minute},
		{"1", time.Minute},
		{"15m", 15 * time.Minute},
		{"12m", 12 * time.Minute},
		{"1h30m", 90 * time.Minute},
		{"1h 30m", 90 * time.Minute},
		{"90s", 90 * time.Second},
		{"2h", 2 * time.Hour},
		{"1m30s", 90 * time.Second},
		{"05:30", 5*time.Minute + 30*time.Second},
		{" 45 ", 45 * time.Minute},
		{"24h", 24 * time.Hour},
		{"1440", 24 * time.Hour},
		{"1440:00", 24 * time.Hour},
		{"24:00", 24 * time.Minute},
	}
	for _, test := range valid {
		got, err := ParseDuration(test.raw)
		if err != nil {
			t.Errorf("ParseDuration(%q) error = %v", test.raw, err)
			continue
		}
		if got != test.want {
			t.Errorf("ParseDuration(%q) = %v, want %v", test.raw, got, test.want)
		}
	}

	invalid := []string{"", " ", "0", "0m", "0s", "00:00", "-5", "-5m", "abc", "5:", ":30",
		"1:60", "25h", "24h1m", "1441", "1441:00", "1.5", "1h 30", "5m 30"}
	for _, raw := range invalid {
		if _, err := ParseDuration(raw); err == nil {
			t.Errorf("ParseDuration(%q) accepted an invalid duration", raw)
		} else if err != ErrInvalidDuration {
			t.Errorf("ParseDuration(%q) error = %v, want ErrInvalidDuration", raw, err)
		}
	}
}

func TestFormatClockRoundsUp(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{25 * time.Minute, "25:00"},
		{25*time.Minute - time.Millisecond, "25:00"},
		{24*time.Minute + 59*time.Second + time.Millisecond, "25:00"},
		{24 * time.Minute, "24:00"},
		{90 * time.Second, "01:30"},
		{0, "00:00"},
		{-time.Second, "00:00"},
		{time.Hour, "1:00:00"},
		{time.Hour + 2*time.Minute + 3*time.Second, "1:02:03"},
	}
	for _, test := range cases {
		if got := FormatClock(test.d); got != test.want {
			t.Errorf("FormatClock(%v) = %q, want %q", test.d, got, test.want)
		}
	}
}

func TestStandardDeadlineCountdown(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)
	c.StartStandard(10 * time.Minute)

	snapshot := c.Snapshot(*now)
	if snapshot.State != StateRunning || snapshot.ClockText != "10:00" {
		t.Fatalf("fresh standard snapshot = %+v", snapshot)
	}
	if snapshot.ProgressPercent != 0 {
		t.Fatalf("fresh progress = %v, want 0", snapshot.ProgressPercent)
	}

	*now = now.Add(time.Minute)
	snapshot = c.Snapshot(*now)
	if snapshot.Remaining != 9*time.Minute || snapshot.ClockText != "09:00" {
		t.Fatalf("after one minute = %v / %q", snapshot.Remaining, snapshot.ClockText)
	}
	if snapshot.ProgressPercent < 9.99 || snapshot.ProgressPercent > 10.01 {
		t.Fatalf("progress = %v, want 10", snapshot.ProgressPercent)
	}

	// A completion fires exactly once.
	*now = now.Add(9 * time.Minute)
	event, changed := c.Tick(*now)
	if !changed || !event.Completed {
		t.Fatalf("deadline tick = %+v (changed=%v)", event, changed)
	}
	if event.Mode != ModeStandard || event.Label != "Timer" || event.Duration != 10*time.Minute || event.Summary != "Timer finished" {
		t.Fatalf("standard completion = %+v", event)
	}
	if c.Running() || c.Snapshot(*now).State != StateIdle {
		t.Fatal("standard completion did not return to idle")
	}
	if _, changed := c.Tick(now.Add(time.Hour)); changed {
		t.Fatal("a completed timer emitted a second event")
	}
}

func TestPauseResumeKeepsExactRemaining(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)
	c.StartStandard(5 * time.Minute)

	*now = now.Add(90 * time.Second)
	c.Pause()
	if c.Running() {
		t.Fatal("Pause left the controller running")
	}
	paused := c.Snapshot(*now)
	if paused.State != StatePaused || paused.Remaining != 3*time.Minute+30*time.Second {
		t.Fatalf("paused snapshot = %+v", paused)
	}

	// Elapsed wall time while paused never shortens the countdown.
	*now = now.Add(10 * time.Minute)
	if got := c.Snapshot(*now).Remaining; got != 3*time.Minute+30*time.Second {
		t.Fatalf("paused remaining drifted to %v", got)
	}

	c.Resume()
	if !c.Running() {
		t.Fatal("Resume did not restart the countdown")
	}
	if got := c.Snapshot(*now).Remaining; got != 3*time.Minute+30*time.Second {
		t.Fatalf("resumed remaining = %v", got)
	}
	*now = now.Add(3 * time.Minute)
	if got := c.Snapshot(*now).Remaining; got != 30*time.Second {
		t.Fatalf("remaining after resume = %v", got)
	}
}

func TestSleepResumeCompletesImmediately(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)
	c.StartStandard(2 * time.Minute)

	// The process was suspended for an hour; Tick runs on resume with the
	// current clock and must complete at once.
	*now = now.Add(time.Hour)
	event, changed := c.Tick(*now)
	if !changed || !event.Completed {
		t.Fatalf("resume tick = %+v (changed=%v)", event, changed)
	}
	if event.Duration != 2*time.Minute || event.Body != "2m timer finished" {
		t.Fatalf("resume completion = %+v", event)
	}
}

func TestPomodoroFocusBreakAndAwaitingNext(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)
	c.StartPomodoro()

	snapshot := c.Snapshot(*now)
	if snapshot.Mode != ModePomodoro || snapshot.Phase != PhaseFocus || snapshot.Cycle != 1 {
		t.Fatalf("fresh pomodoro = %+v", snapshot)
	}
	if snapshot.Total != PomodoroFocus || snapshot.ClockText != "25:00" {
		t.Fatalf("fresh pomodoro total/clock = %v / %q", snapshot.Total, snapshot.ClockText)
	}

	*now = now.Add(PomodoroFocus)
	focus, changed := c.Tick(*now)
	if !changed || !focus.Completed {
		t.Fatalf("focus tick = %+v (changed=%v)", focus, changed)
	}
	if focus.Mode != ModePomodoro || focus.Phase != PhaseFocus || focus.Cycle != 1 ||
		focus.Summary != "Focus complete" || focus.Body != "5m break started" {
		t.Fatalf("focus completion = %+v", focus)
	}

	// The break starts from the tick's now, not a stale deadline.
	snapshot = c.Snapshot(*now)
	if snapshot.State != StateRunning || snapshot.Phase != PhaseBreak ||
		snapshot.Total != PomodoroBreak || snapshot.ClockText != "05:00" {
		t.Fatalf("break snapshot = %+v", snapshot)
	}
	if got := c.Snapshot(now.Add(time.Minute)).ClockText; got != "04:00" {
		t.Fatalf("break countdown = %q", got)
	}

	*now = now.Add(PomodoroBreak)
	brk, changed := c.Tick(*now)
	if !changed || !brk.Completed {
		t.Fatalf("break tick = %+v (changed=%v)", brk, changed)
	}
	if brk.Phase != PhaseBreak || brk.Cycle != 1 || brk.Summary != "Break complete" ||
		brk.Body != "Ready for focus 2" {
		t.Fatalf("break completion = %+v", brk)
	}

	snapshot = c.Snapshot(*now)
	if snapshot.State != StateAwaitingNext {
		t.Fatalf("after break state = %v, want awaiting", snapshot.State)
	}
	if snapshot.ClockText != "" {
		t.Fatalf("awaiting clock text = %q, want empty", snapshot.ClockText)
	}
	if c.Running() {
		t.Fatal("awaiting next still reports running")
	}
	if _, changed := c.Tick(now.Add(time.Hour)); changed {
		t.Fatal("awaiting next emitted another event")
	}

	c.StartNextFocus()
	snapshot = c.Snapshot(*now)
	if snapshot.State != StateRunning || snapshot.Cycle != 2 || snapshot.Phase != PhaseFocus ||
		snapshot.ClockText != "25:00" {
		t.Fatalf("next focus = %+v", snapshot)
	}

	// A second full cycle still ends in awaiting-next.
	*now = now.Add(PomodoroFocus)
	if event, _ := c.Tick(*now); event.Cycle != 2 || event.Phase != PhaseFocus {
		t.Fatalf("second focus completion = %+v", event)
	}
	*now = now.Add(PomodoroBreak)
	if event, _ := c.Tick(*now); event.Body != "Ready for focus 3" {
		t.Fatalf("second break completion = %+v", event)
	}
}

func TestCancelAndReset(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)

	c.StartStandard(10 * time.Minute)
	c.Pause()
	c.Cancel()
	if c.Running() || c.Snapshot(*now).State != StateIdle {
		t.Fatal("Cancel did not return to idle")
	}
	if snap := c.Snapshot(*now); snap.Total != 0 || snap.ClockText != "" {
		t.Fatalf("cancelled snapshot = %+v", snap)
	}

	c.StartPomodoro()
	*now = now.Add(PomodoroFocus)
	c.Tick(*now)
	c.Reset()
	snap := c.Snapshot(*now)
	if snap.State != StateIdle || snap.Mode != ModeStandard || snap.Cycle != 0 {
		t.Fatalf("reset snapshot = %+v", snap)
	}
	if _, changed := c.Tick(*now); changed {
		t.Fatal("a reset controller emitted an event")
	}
}

func TestPauseResumeIgnoreWrongStates(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, _ := fixedClock(start)
	c.Pause()
	c.Resume()
	if c.Running() {
		t.Fatal("Pause/Resume changed an idle controller")
	}
	c.StartStandard(time.Minute)
	c.Resume()
	if !c.Running() {
		t.Fatal("Resume stopped a running controller")
	}
	c.Cancel()
	c.Pause()
	if c.Snapshot(start).State != StateIdle {
		t.Fatal("Pause restarted a cancelled controller")
	}
}

func TestPauseAtOrAfterDeadlineCompletesImmediately(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	c, now := fixedClock(start)

	c.StartStandard(time.Minute)
	*now = now.Add(time.Minute + 5*time.Second)
	event, completed := c.Pause()
	if !completed || !event.Completed || c.Snapshot(*now).State != StateIdle {
		t.Fatalf("pause on expired standard timer = (%+v, %v), state=%v", event, completed, c.Snapshot(*now).State)
	}

	c.StartPomodoro()
	*now = now.Add(PomodoroFocus)
	event, completed = c.Pause()
	if !completed || !event.Completed || event.Phase != PhaseFocus {
		t.Fatalf("pause on expired pomodoro focus = (%+v, %v)", event, completed)
	}
	if snap := c.Snapshot(*now); snap.State != StateRunning || snap.Phase != PhaseBreak {
		t.Fatalf("state after expired focus pause = %+v, want running break", snap)
	}
}

func TestParseDurationRejectsOverflowAndFormatClockCeilsNanoseconds(t *testing.T) {
	for _, raw := range []string{"307445735", "307445735:00", "1441", "1440:01"} {
		if d, err := ParseDuration(raw); err == nil {
			t.Errorf("ParseDuration(%q) = %v, want error", raw, d)
		}
	}
	if d, err := ParseDuration("1440:00"); err != nil || d != MaxDuration {
		t.Fatalf("ParseDuration(1440:00) = (%v, %v), want 24h", d, err)
	}
	if got := FormatClock(time.Nanosecond); got != "00:01" {
		t.Fatalf("FormatClock(1ns) = %q, want 00:01", got)
	}
	if got := ClockReference(25 * time.Minute); got != "00:00" {
		t.Fatalf("ClockReference(25m) = %q, want 00:00", got)
	}
	if got := ClockReference(time.Hour); got != "0:00:00" {
		t.Fatalf("ClockReference(1h) = %q, want 0:00:00", got)
	}
	if got := ClockReference(10 * time.Hour); got != "00:00:00" {
		t.Fatalf("ClockReference(10h) = %q, want 00:00:00", got)
	}
}
