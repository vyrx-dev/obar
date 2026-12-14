package main

import (
	"image/color"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
)

// timerLineFromSnapshot converts one controller snapshot into the immutable
// bar progress value. Idle and awaiting-next have no line.
func timerLineFromSnapshot(snapshot timer.Snapshot) *bar.TimerLine {
	if snapshot.State == timer.StateIdle || snapshot.State == timer.StateAwaitingNext {
		return nil
	}
	return &bar.TimerLine{
		Remaining: snapshot.Remaining,
		Total:     snapshot.Total,
		Paused:    snapshot.State == timer.StatePaused,
		Break:     snapshot.Mode == timer.ModePomodoro && snapshot.Phase == timer.PhaseBreak,
	}
}

// timerLineWakeInterval picks the next running-timer wakeup: about one physical
// pixel of progress per wake, clamped to 1 s at the slow end and 24 fps at the
// fast end, and never later than the remaining time so expiry is exact. Without
// a visible clock/bar it falls back to a one-second cadence.
func timerLineWakeInterval(total, remaining time.Duration, physicalWidth int32) time.Duration {
	interval := time.Second
	if total > 0 && physicalWidth > 0 {
		interval = time.Duration(int64(total) / int64(physicalWidth))
		if interval < theme.TimerLineMinInterval {
			interval = theme.TimerLineMinInterval
		}
		if interval > time.Second {
			interval = time.Second
		}
	}
	if remaining <= 0 {
		return 0
	}
	if remaining < interval {
		return remaining
	}
	return interval
}

func timerLineColor(line *bar.TimerLine) color.RGBA {
	if line == nil {
		return color.RGBA{}
	}
	return line.Color()
}

// timerLineChanged reports whether a bar of physicalWidth pixels needs a
// repaint for the old-to-new timer line transition.
func timerLineChanged(oldLine, newLine *bar.TimerLine, physicalWidth int32) bool {
	if physicalWidth <= 0 {
		return false
	}
	var oldWidth, newWidth int32
	if oldLine != nil {
		oldWidth = oldLine.Width(physicalWidth)
	}
	if newLine != nil {
		newWidth = newLine.Width(physicalWidth)
	}
	if oldWidth != newWidth {
		return true
	}
	return oldWidth > 0 && timerLineColor(oldLine) != timerLineColor(newLine)
}

// timerMenuSnapshotChanged limits open-card rebuilds to clock-text, phase or
// state changes; the progress animation wakes far more often than that.
func timerMenuSnapshotChanged(previous, next timer.Snapshot) bool {
	return previous.State != next.State ||
		previous.Mode != next.Mode ||
		previous.Phase != next.Phase ||
		previous.Cycle != next.Cycle ||
		previous.ClockText != next.ClockText
}
