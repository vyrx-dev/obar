// Package timer implements the clock card's countdown and Pomodoro state
// machine. It is pure stdlib: every remaining value is derived from a deadline
// and one clock, so a late wake or a suspend can never make the countdown
// drift. The package owns no goroutine and no ticker; the caller drives Tick
// from its shared one-second wakeup while a timer runs.
package timer

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// State is the controller's lifecycle state.
type State int

const (
	StateIdle State = iota
	StateRunning
	StatePaused
	// StateAwaitingNext is a finished Pomodoro break. The ticker is stopped so
	// an unattended cycle can never loop forever; the owner starts the next
	// focus session explicitly.
	StateAwaitingNext
)

// Mode selects a plain countdown or the 25/5 Pomodoro cycle.
type Mode int

const (
	ModeStandard Mode = iota
	ModePomodoro
)

// Phase is the Pomodoro half currently shown. It is PhaseFocus for a standard
// countdown.
type Phase int

const (
	PhaseFocus Phase = iota
	PhaseBreak
)

const (
	// PomodoroFocus and PomodoroBreak are the fixed Pomodoro intervals.
	PomodoroFocus = 25 * time.Minute
	PomodoroBreak = 5 * time.Minute
	// MaxDuration is the longest accepted countdown.
	MaxDuration = 24 * time.Hour
)

// InvalidDurationHint is the short, actionable message shown for a duration
// that ParseDuration rejects.
const InvalidDurationHint = "enter e.g. 15m, 1h30m, 90s, or 45"

// ErrInvalidDuration is returned by ParseDuration for every rejected input.
var ErrInvalidDuration = errors.New(InvalidDurationHint)

// CompletionEvent is emitted exactly once when a phase reaches its deadline.
// Standard mode fills Label; Pomodoro fills Mode, Phase and Cycle so the card
// and the notification can name the half that finished.
type CompletionEvent struct {
	Completed bool
	Mode      Mode
	Phase     Phase
	Cycle     int
	Label     string
	Summary   string
	Body      string
	Duration  time.Duration
}

// Snapshot is one immutable view of the controller for the card and the bar.
// ClockText is empty while idle or awaiting the next focus session so the bar
// stays uncluttered.
type Snapshot struct {
	State           State
	Mode            Mode
	Phase           Phase
	Cycle           int
	Total           time.Duration
	Remaining       time.Duration
	ProgressPercent float64
	ClockText       string
}

// Controller owns one timer. Every exported method is safe from a different
// goroutine than the one that draws the bar.
type Controller struct {
	mu sync.Mutex

	now func() time.Time

	state    State
	mode     Mode
	phase    Phase
	cycle    int
	total    time.Duration
	deadline time.Time
	// pausedRemaining is the exact time left when Pause ran. Resume turns it
	// back into a deadline; no counter is ever decremented.
	pausedRemaining time.Duration
}

// New returns an idle controller. A nil now falls back to time.Now.
func New(now func() time.Time) *Controller {
	if now == nil {
		now = time.Now
	}
	return &Controller{now: now}
}

// Running reports whether a countdown is actively counting down. A paused or
// awaiting timer is not running, so the caller stops its ticker.
func (c *Controller) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == StateRunning
}

// StartStandard starts a plain countdown of d.
func (c *Controller) StartStandard(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startStandardLocked(d)
}

func (c *Controller) startStandardLocked(d time.Duration) {
	if d <= 0 {
		return
	}
	c.resetLocked()
	c.state = StateRunning
	c.mode = ModeStandard
	c.phase = PhaseFocus
	c.total = d
	c.deadline = c.now().Add(d)
}

// StartPomodoro starts a fresh 25-minute focus session as cycle 1.
func (c *Controller) StartPomodoro() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startPomodoroLocked()
}

func (c *Controller) startPomodoroLocked() {
	c.resetLocked()
	c.state = StateRunning
	c.mode = ModePomodoro
	c.phase = PhaseFocus
	c.cycle = 1
	c.total = PomodoroFocus
	c.deadline = c.now().Add(PomodoroFocus)
}

// StartNextFocus continues an awaiting Pomodoro cycle with the next focus
// session. From any other state it starts a fresh Pomodoro.
func (c *Controller) StartNextFocus() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mode != ModePomodoro || c.state != StateAwaitingNext {
		c.startPomodoroLocked()
		return
	}
	c.state = StateRunning
	c.phase = PhaseFocus
	c.cycle++
	c.total = PomodoroFocus
	c.pausedRemaining = 0
	c.deadline = c.now().Add(PomodoroFocus)
}

// Pause freezes a running countdown at its exact remaining time.
func (c *Controller) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateRunning {
		return
	}
	remaining := c.deadline.Sub(c.now())
	if remaining < 0 {
		remaining = 0
	}
	c.pausedRemaining = remaining
	c.state = StatePaused
	c.deadline = time.Time{}
}

// Resume turns a paused remaining time back into a deadline.
func (c *Controller) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StatePaused {
		return
	}
	c.state = StateRunning
	c.deadline = c.now().Add(c.pausedRemaining)
	c.pausedRemaining = 0
}

// Cancel stops the timer and returns to idle.
func (c *Controller) Cancel() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
}

// Reset clears every mode, phase and cycle back to idle.
func (c *Controller) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
}

func (c *Controller) resetLocked() {
	c.state = StateIdle
	c.mode = ModeStandard
	c.phase = PhaseFocus
	c.cycle = 0
	c.total = 0
	c.deadline = time.Time{}
	c.pausedRemaining = 0
}

// Tick advances the state machine to now. It is called once a second while
// running and directly on system resume, so a deadline that passed during
// suspend still completes immediately. A completion is emitted exactly once
// because the state leaves StateRunning in the same call.
func (c *Controller) Tick(now time.Time) (CompletionEvent, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateRunning || now.Before(c.deadline) {
		return CompletionEvent{}, false
	}

	total := c.total
	switch {
	case c.mode == ModeStandard:
		c.resetLocked()
		return CompletionEvent{
			Completed: true,
			Mode:      ModeStandard,
			Phase:     PhaseFocus,
			Label:     "Timer",
			Summary:   "Timer finished",
			Body:      shortDuration(total) + " timer finished",
			Duration:  total,
		}, true
	case c.phase == PhaseFocus:
		cycle := c.cycle
		c.state = StateRunning
		c.phase = PhaseBreak
		c.total = PomodoroBreak
		c.pausedRemaining = 0
		c.deadline = now.Add(PomodoroBreak)
		return CompletionEvent{
			Completed: true,
			Mode:      ModePomodoro,
			Phase:     PhaseFocus,
			Cycle:     cycle,
			Summary:   "Focus complete",
			Body:      "5m break started",
			Duration:  total,
		}, true
	default:
		cycle := c.cycle
		c.state = StateAwaitingNext
		c.deadline = time.Time{}
		c.pausedRemaining = 0
		return CompletionEvent{
			Completed: true,
			Mode:      ModePomodoro,
			Phase:     PhaseBreak,
			Cycle:     cycle,
			Summary:   "Break complete",
			Body:      fmt.Sprintf("Ready for focus %d", cycle+1),
			Duration:  total,
		}, true
	}
}

// Snapshot returns the current state for the card and the bar. A running
// remaining value is always derived from the deadline, never from a counter.
func (c *Controller) Snapshot(now time.Time) Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	snapshot := Snapshot{
		State: c.state,
		Mode:  c.mode,
		Phase: c.phase,
		Cycle: c.cycle,
		Total: c.total,
	}
	switch c.state {
	case StateRunning:
		snapshot.Remaining = c.deadline.Sub(now)
	case StatePaused:
		snapshot.Remaining = c.pausedRemaining
	}
	if snapshot.Remaining < 0 {
		snapshot.Remaining = 0
	}
	if snapshot.Total > 0 {
		elapsed := snapshot.Total - snapshot.Remaining
		snapshot.ProgressPercent = float64(elapsed) / float64(snapshot.Total) * 100
		if snapshot.ProgressPercent < 0 {
			snapshot.ProgressPercent = 0
		}
		if snapshot.ProgressPercent > 100 {
			snapshot.ProgressPercent = 100
		}
	}
	if c.state != StateIdle && c.state != StateAwaitingNext {
		snapshot.ClockText = FormatClock(snapshot.Remaining)
	}
	return snapshot
}

// FormatClock renders d as a fixed-width countdown, rounding up to the next
// whole second so a freshly started 25m timer shows 25:00 and only reaches
// 00:00 at the deadline.
func FormatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	seconds := int64((d + 999*time.Millisecond) / time.Second)
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, (seconds%3600)/60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

// ParseDuration accepts a bare minute count, a Go duration, or MM:SS. It
// rejects zero, negative, empty and longer-than-24h input with one short hint.
func ParseDuration(raw string) (time.Duration, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, ErrInvalidDuration
	}

	var d time.Duration
	if strings.Contains(text, ":") {
		parts := strings.Split(text, ":")
		if len(parts) != 2 {
			return 0, ErrInvalidDuration
		}
		minutes, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || minutes < 0 {
			return 0, ErrInvalidDuration
		}
		seconds, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || seconds < 0 || seconds >= 60 {
			return 0, ErrInvalidDuration
		}
		d = time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
	} else {
		compact := strings.ReplaceAll(text, " ", "")
		if compact == "" {
			return 0, ErrInvalidDuration
		}
		if allDigits(compact) {
			minutes, err := strconv.Atoi(compact)
			if err != nil {
				return 0, ErrInvalidDuration
			}
			d = time.Duration(minutes) * time.Minute
		} else {
			parsed, err := time.ParseDuration(compact)
			if err != nil {
				return 0, ErrInvalidDuration
			}
			d = parsed
		}
	}
	if d <= 0 || d > MaxDuration {
		return 0, ErrInvalidDuration
	}
	return d, nil
}

func allDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// shortDuration names a completed standard interval in one compact phrase.
func shortDuration(d time.Duration) string {
	if d >= time.Hour {
		hours := d / time.Hour
		minutes := (d % time.Hour) / time.Minute
		if minutes == 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dh%02dm", hours, minutes)
	}
	if d >= time.Minute {
		minutes := d / time.Minute
		seconds := (d % time.Minute) / time.Second
		if seconds == 0 {
			return fmt.Sprintf("%dm", minutes)
		}
		return fmt.Sprintf("%dm%02ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", d/time.Second)
}
