package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/timer"
)

func testTimerController() (*timer.Controller, *time.Time) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	return timer.New(func() time.Time { return now }), &now
}

func segmentLabelList(segments []menu.Segment) string {
	labels := make([]string, len(segments))
	for i, segment := range segments {
		labels[i] = segment.Label
	}
	return strings.Join(labels, ",")
}

func segmentIDList(item menu.Item) string {
	ids := make([]string, len(item.Segments))
	for i, segment := range item.Segments {
		ids[i] = segment.ID
	}
	return strings.Join(ids, ",")
}

func TestTimerMenuIdleLayout(t *testing.T) {
	if theme.TimerMenuWidth != 252 {
		t.Fatalf("TimerMenuWidth = %d, want the compact 252 px card", theme.TimerMenuWidth)
	}
	items := timerMenuItems(timer.Snapshot{State: timer.StateIdle}, "")
	if len(items) != 4 {
		t.Fatalf("idle items = %d, want field and Reset/Start only: %+v", len(items), items)
	}
	if !items[0].Spacer || items[0].Height != theme.MenuActionGap {
		t.Fatalf("top spacer = %+v", items[0])
	}
	input := items[1]
	if !input.Input || input.Height != 34 || input.InputPlaceholder != "" {
		t.Fatalf("input row = %+v, want one empty 34 px field", input)
	}
	if !items[2].Spacer || items[2].Height != theme.MenuActionGap {
		t.Fatalf("field gap = %+v", items[2])
	}
	actions := items[3]
	if actions.Height != 30 || len(actions.Segments) != 2 {
		t.Fatalf("idle actions = %+v, want two equal normal segments", actions)
	}
	if got := segmentIDList(actions); got != timerResetID+","+timerStartID {
		t.Fatalf("idle action IDs = %s", got)
	}
	if got := segmentLabelList(actions.Segments); got != "Reset,Start" {
		t.Fatalf("idle action labels = %s", got)
	}
	if actions.Segments[0].Primary || !actions.Segments[1].Primary {
		t.Fatalf("idle action tones = %+v, want quiet Reset and primary Start", actions.Segments)
	}
	for _, item := range items {
		for _, segment := range item.Segments {
			switch segment.ID {
			case "timer:pomodoro", "timer:preset:25", "timer:preset:60", "timer:preset:90":
				t.Fatalf("old timer action %q is still in the idle page", segment.ID)
			}
			switch segment.Label {
			case "Pomodoro · 25/5", "25m", "60m", "90m", "Start Focus":
				t.Fatalf("old timer label %q is still in the idle page", segment.Label)
			}
		}
	}
	if last := items[len(items)-1]; last.Spacer {
		t.Fatalf("bottom spacer = %+v, want the card's own 10 px bar band", last)
	}
}

func TestTimerMenuErrorRowAppearsOnlyAfterInvalidSubmit(t *testing.T) {
	if items := timerMenuItems(timer.Snapshot{State: timer.StateIdle}, ""); len(items) != 4 {
		t.Fatalf("resting idle items = %d, want no validation row: %+v", len(items), items)
	}
	items := timerMenuItems(timer.Snapshot{State: timer.StateIdle}, timer.InvalidDurationHint)
	if len(items) != 5 {
		t.Fatalf("invalid idle items = %d, want the validation row: %+v", len(items), items)
	}
	if !items[1].Input || items[2].Label != timer.InvalidDurationHint ||
		!items[2].Static || !items[2].DetailWarning || items[2].Height != 18 {
		t.Fatalf("validation row = %+v, want it directly under the field", items)
	}
	if !items[3].Spacer || items[3].Height != theme.MenuActionGap || len(items[4].Segments) != 2 {
		t.Fatalf("actions moved after the validation row: %+v", items)
	}
}

func TestTimerMenuRunningLayout(t *testing.T) {
	ctrl, now := testTimerController()
	ctrl.StartStandard(10 * time.Minute)
	*now = now.Add(2*time.Minute + 30*time.Second)
	snapshot := ctrl.Snapshot(*now)

	items := timerMenuItems(snapshot, "")
	if !items[0].Spacer || items[0].Height != 8 {
		t.Fatalf("top spacer = %+v", items[0])
	}
	if items[1].Label != "07:30" || !items[1].Center || !items[1].TitleFace || items[1].Height != 36 {
		t.Fatalf("countdown row = %+v", items[1])
	}
	if items[2].Label != "Timer" || !items[2].Center || !items[2].QuietLabel {
		t.Fatalf("phase row = %+v", items[2])
	}
	if items[2].DetailWarning {
		t.Fatalf("running phase row = %+v, want the normal quiet tone", items[2])
	}
	if !items[3].Meter || items[3].Height != 14 || items[3].Level != 25 {
		t.Fatalf("meter row = %+v", items[3])
	}
	if got := segmentIDList(items[5]); got != "timer:pause,timer:cancel" {
		t.Fatalf("running actions = %s", got)
	}
	if items[5].Segments[0].Danger || !items[5].Segments[1].Danger || items[5].Segments[1].Label != "Cancel" {
		t.Fatalf("running actions = %+v, want a neutral Pause and a danger Cancel", items[5].Segments)
	}
}

func TestTimerMenuPausedAndAwaitingLayouts(t *testing.T) {
	ctrl, now := testTimerController()
	ctrl.StartStandard(5 * time.Minute)
	*now = now.Add(time.Minute)
	ctrl.Pause()
	paused := timerMenuItems(ctrl.Snapshot(*now), "")
	if paused[2].Label != "Paused" || !paused[2].DetailWarning {
		t.Fatalf("paused phase = %+v, want the muted amber warning tone", paused[2])
	}
	if got := segmentIDList(paused[5]); got != "timer:resume,timer:cancel" {
		t.Fatalf("paused actions = %s", got)
	}
	if paused[5].Segments[0].Danger || !paused[5].Segments[1].Danger {
		t.Fatalf("paused actions = %+v, want a neutral Resume and a danger Cancel", paused[5].Segments)
	}

	ctrl.StartPomodoro()
	*now = now.Add(timer.PomodoroFocus)
	ctrl.Tick(*now)
	*now = now.Add(timer.PomodoroBreak)
	ctrl.Tick(*now)
	awaiting := ctrl.Snapshot(*now)
	if awaiting.State != timer.StateAwaitingNext {
		t.Fatalf("state = %v", awaiting.State)
	}
	items := timerMenuItems(awaiting, "")
	if items[1].Label != "Break complete" {
		t.Fatalf("awaiting readout = %q", items[1].Label)
	}
	if items[2].Label != "Ready for focus 2" || items[2].DetailWarning {
		t.Fatalf("awaiting subtitle = %+v, want the normal quiet tone", items[2])
	}
	if got := segmentIDList(items[5]); got != "timer:start-next,timer:cancel" {
		t.Fatalf("awaiting actions = %s", got)
	}
	for _, segment := range items[5].Segments {
		if segment.Danger {
			t.Fatalf("awaiting actions = %+v, want neutral Done", items[5].Segments)
		}
	}
}

func TestTimerPhaseLabels(t *testing.T) {
	if got := timerPhaseLabel(timer.Snapshot{State: timer.StateRunning, Mode: timer.ModeStandard}); got != "Timer" {
		t.Fatalf("standard label = %q", got)
	}
	if got := timerPhaseLabel(timer.Snapshot{State: timer.StateRunning, Mode: timer.ModePomodoro, Phase: timer.PhaseFocus, Cycle: 1}); got != "Focus · 1" {
		t.Fatalf("focus label = %q", got)
	}
	if got := timerPhaseLabel(timer.Snapshot{State: timer.StateRunning, Mode: timer.ModePomodoro, Phase: timer.PhaseBreak, Cycle: 2}); got != "Break · 2" {
		t.Fatalf("break label = %q", got)
	}
	if got := timerPhaseLabel(timer.Snapshot{State: timer.StatePaused}); got != "Paused" {
		t.Fatalf("paused label = %q", got)
	}
	if got := timerPhaseLabel(timer.Snapshot{State: timer.StateAwaitingNext, Cycle: 3}); got != "Ready for focus 4" {
		t.Fatalf("awaiting label = %q", got)
	}
}

func TestTimerIdleControlsAreInputAndResetNotControllerActions(t *testing.T) {
	ctrl, now := testTimerController()
	for _, id := range []string{timerStartID, timerResetID} {
		if _, ok := applyTimerAction(ctrl, id); ok {
			t.Fatalf("%s resolved as a plain timer action", id)
		}
	}
	if ctrl.Running() {
		t.Fatal("idle controls began a countdown without an input value")
	}

	// Start click and Enter both submit the typed field through applyTimerInput.
	if err := applyTimerInput(ctrl, "15m"); err != nil {
		t.Fatalf("Start input = %v", err)
	}
	if snapshot := ctrl.Snapshot(*now); !ctrl.Running() || snapshot.Total != 15*time.Minute {
		t.Fatalf("Start input snapshot = %+v", snapshot)
	}
}

func TestApplyTimerActions(t *testing.T) {
	ctrl, now := testTimerController()
	ctrl.StartStandard(10 * time.Minute)

	if event, ok := applyTimerAction(ctrl, timerPauseID); !ok || event.Completed || ctrl.Running() {
		t.Fatalf("pause action = (%+v, %v), running=%v", event, ok, ctrl.Running())
	}
	if _, ok := applyTimerAction(ctrl, timerResumeID); !ok || !ctrl.Running() {
		t.Fatal("resume action did not resume")
	}
	if _, ok := applyTimerAction(ctrl, timerCancelID); !ok || ctrl.Running() {
		t.Fatal("cancel action did not cancel")
	}
	// Pomodoro remains supported by the controller backend even without an
	// idle-card action.
	ctrl.StartPomodoro()
	if snapshot := ctrl.Snapshot(*now); snapshot.Mode != timer.ModePomodoro || snapshot.Cycle != 1 {
		t.Fatalf("pomodoro did not start: %+v", snapshot)
	}
	*now = now.Add(timer.PomodoroFocus)
	if event, ok := applyTimerAction(ctrl, timerPauseID); !ok || !event.Completed || event.Phase != timer.PhaseFocus {
		t.Fatalf("pausing expired focus = (%+v, %v), want focus completion", event, ok)
	}
	if _, ok := applyTimerAction(ctrl, "timer:bogus"); ok {
		t.Fatal("an unknown action was handled")
	}
}

func TestApplyTimerInputAcceptsTypedSyntax(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want time.Duration
	}{
		{"15", 15 * time.Minute},
		{"05:00", 5 * time.Minute},
		{"1h30m", 90 * time.Minute},
	} {
		ctrl, now := testTimerController()
		if err := applyTimerInput(ctrl, test.raw); err != nil {
			t.Fatalf("valid input %q error = %v", test.raw, err)
		}
		if snapshot := ctrl.Snapshot(*now); snapshot.Total != test.want || !ctrl.Running() {
			t.Fatalf("valid input %q snapshot = %+v", test.raw, snapshot)
		}
	}
}

func TestApplyTimerInput(t *testing.T) {
	ctrl, now := testTimerController()
	if err := applyTimerInput(ctrl, "1h30m"); err != nil {
		t.Fatalf("valid input error = %v", err)
	}
	if snapshot := ctrl.Snapshot(*now); snapshot.Total != 90*time.Minute || !ctrl.Running() {
		t.Fatalf("valid input snapshot = %+v", snapshot)
	}
	if err := applyTimerInput(ctrl, "nope"); err != timer.ErrInvalidDuration {
		t.Fatalf("invalid input error = %v", err)
	}
	if snapshot := ctrl.Snapshot(*now); snapshot.Total != 90*time.Minute {
		t.Fatalf("invalid input changed the timer: %+v", snapshot)
	}
	for _, item := range timerMenuItems(ctrl.Snapshot(*now), timer.InvalidDurationHint) {
		if item.DetailWarning || item.Label == timer.InvalidDurationHint {
			t.Fatalf("running page kept the idle hint: %+v", item)
		}
	}
}

func TestTimerCompletionContentIsPersistentAndUrgent(t *testing.T) {
	content := timerCompletionContent(timer.CompletionEvent{
		Completed: true,
		Summary:   "Focus complete",
		Body:      "5m break started",
	})
	if content.AppName != "OBAR" || content.Summary != "Focus complete" {
		t.Fatalf("content = %+v", content)
	}
	if len(content.Body) != 1 || content.Body[0] != "5m break started" {
		t.Fatalf("body = %v", content.Body)
	}
	if content.Urgency != notify.UrgencyCritical || content.ExpireTimeout != 0 ||
		content.Resident || !content.BypassDND {
		t.Fatalf("persistent/urgency flags = %+v", content)
	}
	if got := timerCompletionContent(timer.CompletionEvent{Completed: true}).Summary; got != "Timer finished" {
		t.Fatalf("fallback summary = %q", got)
	}
}
