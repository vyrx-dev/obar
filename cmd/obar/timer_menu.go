package main

import (
	"fmt"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
)

// The timer card is one page shape while idle and another while a countdown is
// active. Every control reports a KeepOpen ID so the card never closes under a
// running timer.
const (
	timerPomodoroID  = "timer:pomodoro"
	timerStartID     = "timer:start"
	timerPauseID     = "timer:pause"
	timerResumeID    = "timer:resume"
	timerCancelID    = "timer:cancel"
	timerStartNextID = "timer:start-next"
	// The three one-click presets start a standard countdown immediately and
	// ignore whatever text the inline field still holds.
	timerPreset25ID = "timer:preset:25"
	timerPreset60ID = "timer:preset:60"
	timerPreset90ID = "timer:preset:90"
)

// timerMenuItems builds the whole card for a snapshot. inputError is the hint
// under the duration field; it is empty unless the last Enter or Start could
// not parse.
func timerMenuItems(snapshot timer.Snapshot, inputError string) []menu.Item {
	if snapshot.State == timer.StateIdle {
		return timerIdleItems(inputError)
	}
	return timerActiveItems(snapshot)
}

func timerIdleItems(inputError string) []menu.Item {
	items := []menu.Item{
		{Spacer: true, Height: 6},
		// The field takes the keyboard as soon as the card opens, so Enter
		// starts the typed duration and the embedded Start button submits the
		// same value with one click.
		{Input: true, Height: 34, InputPlaceholder: "15m, 1h30m, 05:00", InputSubmitID: timerStartID},
	}
	if inputError != "" {
		items = append(items, menu.Item{
			Label:         inputError,
			Static:        true,
			DetailWarning: true,
			Height:        18,
		})
	}
	// Presets are the quick path; Pomodoro sits below them as a quieter
	// secondary action because it starts a different timed cycle.
	return append(items,
		menu.Item{Spacer: true, Height: 6},
		menu.Item{Segments: []menu.Segment{
			{ID: timerPreset25ID, Label: "25m", Primary: true},
			{ID: timerPreset60ID, Label: "60m", Primary: true},
			{ID: timerPreset90ID, Label: "90m", Primary: true},
		}, Height: theme.MenuCompactSegmentHeight},
		menu.Item{Spacer: true, Height: 6},
		menu.Item{Segments: []menu.Segment{{ID: timerPomodoroID, Label: "Pomodoro · 25/5"}}, Height: theme.MenuCompactSegmentHeight},
	)
}

// timerInputValid is the pure predicate behind the field's embedded Start
// button. It parses the same syntax Enter submits and never starts anything.
func timerInputValid(raw string) bool {
	_, err := timer.ParseDuration(raw)
	return err == nil
}

func timerActiveItems(snapshot timer.Snapshot) []menu.Item {
	clock := snapshot.ClockText
	if snapshot.State == timer.StateAwaitingNext {
		clock = "Break complete"
	}
	phase := menu.Item{Label: timerPhaseLabel(snapshot), QuietLabel: true, Center: true, Height: 18}
	if snapshot.State == timer.StatePaused {
		phase.DetailWarning = true
	}
	items := []menu.Item{
		{Spacer: true, Height: 8},
		{Label: clock, TitleFace: true, Center: true, Height: 36},
		phase,
		{Meter: true, Height: 14, Level: int(math.Round(snapshot.ProgressPercent))},
		{Spacer: true, Height: 8},
	}
	switch snapshot.State {
	case timer.StatePaused:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerResumeID, Label: "Resume"},
			menu.Segment{ID: timerCancelID, Label: "Cancel", Danger: true},
		))
	case timer.StateAwaitingNext:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerStartNextID, Label: "Start Focus"},
			menu.Segment{ID: timerCancelID, Label: "Done"},
		))
	default:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerPauseID, Label: "Pause"},
			menu.Segment{ID: timerCancelID, Label: "Cancel", Danger: true},
		))
	}
	return append(items, menu.Item{Spacer: true, Height: 6})
}

func timerActionSegments(cells ...menu.Segment) menu.Item {
	return menu.Item{Segments: cells, Height: 30}
}

// timerPhaseLabel names the current half under the readout.
func timerPhaseLabel(snapshot timer.Snapshot) string {
	switch snapshot.State {
	case timer.StatePaused:
		return "Paused"
	case timer.StateAwaitingNext:
		return fmt.Sprintf("Ready for focus %d", snapshot.Cycle+1)
	case timer.StateRunning:
		if snapshot.Mode == timer.ModePomodoro {
			if snapshot.Phase == timer.PhaseBreak {
				return fmt.Sprintf("Break · %d", snapshot.Cycle)
			}
			return fmt.Sprintf("Focus · %d", snapshot.Cycle)
		}
		return "Timer"
	default:
		return ""
	}
}

// applyTimerAction runs one card control. It reports any completion triggered
// when Pause catches an already-elapsed deadline and whether the ID belonged to
// the timer so the caller can refresh the card and the ticker.
func applyTimerAction(ctrl *timer.Controller, id string) (timer.CompletionEvent, bool) {
	switch id {
	case timerPomodoroID:
		ctrl.StartPomodoro()
	case timerPreset25ID:
		ctrl.StartStandard(25 * time.Minute)
	case timerPreset60ID:
		ctrl.StartStandard(60 * time.Minute)
	case timerPreset90ID:
		ctrl.StartStandard(90 * time.Minute)
	case timerPauseID:
		event, _ := ctrl.Pause()
		return event, true
	case timerResumeID:
		ctrl.Resume()
	case timerCancelID:
		ctrl.Cancel()
	case timerStartNextID:
		ctrl.StartNextFocus()
	default:
		return timer.CompletionEvent{}, false
	}
	return timer.CompletionEvent{}, true
}

// applyTimerInput parses the inline field and starts a standard countdown. It
// returns the parser's hint so the card can keep the typed value and show it.
func applyTimerInput(ctrl *timer.Controller, raw string) error {
	d, err := timer.ParseDuration(raw)
	if err != nil {
		return err
	}
	ctrl.StartStandard(d)
	return nil
}

// timerCompletionContent is the persistent urgent toast: an explicit
// user-started alarm surfaces through DND and never auto-expires.
func timerCompletionContent(event timer.CompletionEvent) notify.Content {
	summary := event.Summary
	if summary == "" {
		summary = "Timer finished"
	}
	return notify.Content{
		AppName:       "OBAR",
		Summary:       summary,
		Body:          []string{event.Body},
		Urgency:       notify.UrgencyCritical,
		ExpireTimeout: 0,
		Resident:      false,
		BypassDND:     true,
	}
}
