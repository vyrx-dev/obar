package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/timer"
)

// The timer card is one page shape while idle and another while a countdown is
// active. Every control reports a KeepOpen ID so the card never closes under a
// running timer.
const (
	timerPomodoroID  = "timer:pomodoro"
	timerPauseID     = "timer:pause"
	timerResumeID    = "timer:resume"
	timerCancelID    = "timer:cancel"
	timerStartNextID = "timer:start-next"
	timerPresetID    = "timer:preset:"

	timerIcon rune = '\uf017'
)

// timerMenuItems builds the whole card for a snapshot. inputError is the hint
// under the duration field; it is empty unless the last Enter could not parse.
func timerMenuItems(snapshot timer.Snapshot, inputError string) []menu.Item {
	if snapshot.State == timer.StateIdle {
		return timerIdleItems(inputError)
	}
	return timerActiveItems(snapshot)
}

func timerIdleItems(inputError string) []menu.Item {
	items := []menu.Item{
		{Spacer: true, Height: 6},
		{
			ID:        timerPomodoroID,
			Label:     "Timer",
			Suffix:    "25/5",
			Icon:      timerIcon,
			TitleFace: true,
			Trailing:  "Pomodoro",
			Height:    32,
			KeepOpen:  true,
		},
		{Separator: true, Height: 9},
		{Segments: []menu.Segment{
			{ID: timerPresetID + "5m", Label: "5m"},
			{ID: timerPresetID + "10m", Label: "10m"},
			{ID: timerPresetID + "15m", Label: "15m"},
		}, Height: 30},
		{Spacer: true, Height: 6},
		{Segments: []menu.Segment{
			{ID: timerPresetID + "25m", Label: "25m"},
			{ID: timerPresetID + "45m", Label: "45m"},
			{ID: timerPresetID + "60m", Label: "60m"},
		}, Height: 30},
		{Spacer: true, Height: 8},
		{Input: true, Height: 32, InputPlaceholder: "Custom duration…"},
	}
	if inputError != "" {
		items = append(items, menu.Item{
			Label:         inputError,
			Static:        true,
			DetailWarning: true,
			Height:        18,
		})
	}
	return append(items, menu.Item{Spacer: true, Height: 6})
}

func timerActiveItems(snapshot timer.Snapshot) []menu.Item {
	clock := snapshot.ClockText
	if snapshot.State == timer.StateAwaitingNext {
		clock = "Break complete"
	}
	items := []menu.Item{
		{Spacer: true, Height: 8},
		{Label: clock, TitleFace: true, Center: true, Height: 36},
		{Label: timerPhaseLabel(snapshot), QuietLabel: true, Center: true, Height: 18},
		{Meter: true, Height: 14, Level: int(math.Round(snapshot.ProgressPercent))},
		{Spacer: true, Height: 8},
	}
	switch snapshot.State {
	case timer.StatePaused:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerResumeID, Label: "Resume"},
			menu.Segment{ID: timerCancelID, Label: "Cancel"},
		))
	case timer.StateAwaitingNext:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerStartNextID, Label: "Start Focus"},
			menu.Segment{ID: timerCancelID, Label: "Done"},
		))
	default:
		items = append(items, timerActionSegments(
			menu.Segment{ID: timerPauseID, Label: "Pause"},
			menu.Segment{ID: timerCancelID, Label: "Cancel"},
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

// timerPresetDuration resolves one preset segment ID.
func timerPresetDuration(id string) (time.Duration, bool) {
	raw, ok := strings.CutPrefix(id, timerPresetID)
	if !ok || raw == "" {
		return 0, false
	}
	d, err := timer.ParseDuration(raw)
	if err != nil {
		return 0, false
	}
	return d, true
}

// applyTimerAction runs one card control. It reports any completion triggered
// when Pause catches an already-elapsed deadline and whether the ID belonged to
// the timer so the caller can refresh the card and the ticker.
func applyTimerAction(ctrl *timer.Controller, id string) (timer.CompletionEvent, bool) {
	switch id {
	case timerPomodoroID:
		ctrl.StartPomodoro()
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
		d, ok := timerPresetDuration(id)
		if !ok {
			return timer.CompletionEvent{}, false
		}
		ctrl.StartStandard(d)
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
