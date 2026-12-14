package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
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
	items := timerMenuItems(timer.Snapshot{State: timer.StateIdle}, "")
	if len(items) < 8 {
		t.Fatalf("idle items = %d", len(items))
	}
	if !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("top spacer = %+v", items[0])
	}
	pomodoro := items[1]
	if pomodoro.ID != timerPomodoroID || pomodoro.Label != "Timer" ||
		pomodoro.Trailing != "Pomodoro" || !pomodoro.KeepOpen {
		t.Fatalf("pomodoro row = %+v", pomodoro)
	}
	if !items[2].Separator || items[2].Height != 9 {
		t.Fatalf("separator = %+v", items[2])
	}
	if got := segmentLabelList(items[3].Segments); got != "5m,10m,15m" {
		t.Fatalf("first presets = %s", got)
	}
	if !items[4].Spacer || items[4].Height != 6 {
		t.Fatalf("preset spacer = %+v", items[4])
	}
	if got := segmentLabelList(items[5].Segments); got != "25m,45m,60m" {
		t.Fatalf("second presets = %s", got)
	}
	if !items[6].Spacer || items[6].Height != 8 {
		t.Fatalf("input spacer = %+v", items[6])
	}
	if !items[7].Input || items[7].Height != 32 || items[7].InputPlaceholder != "Custom duration…" {
		t.Fatalf("input row = %+v", items[7])
	}
	if last := items[len(items)-1]; !last.Spacer || last.Height != 6 {
		t.Fatalf("bottom spacer = %+v", last)
	}
}

func TestTimerMenuErrorRowAppearsAfterTheInput(t *testing.T) {
	items := timerMenuItems(timer.Snapshot{State: timer.StateIdle}, timer.InvalidDurationHint)
	foundInput, foundError := false, false
	for index, item := range items {
		if item.Input {
			foundInput = true
			if index+1 >= len(items) {
				continue
			}
			next := items[index+1]
			foundError = next.Label == timer.InvalidDurationHint && next.Static && next.DetailWarning && next.Height == 18
		}
	}
	if !foundInput || !foundError {
		t.Fatalf("error row missing from %+v", items)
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
	if !items[3].Meter || items[3].Height != 14 || items[3].Level != 25 {
		t.Fatalf("meter row = %+v", items[3])
	}
	if got := segmentIDList(items[5]); got != "timer:pause,timer:cancel" {
		t.Fatalf("running actions = %s", got)
	}
}

func TestTimerMenuPausedAndAwaitingLayouts(t *testing.T) {
	ctrl, now := testTimerController()
	ctrl.StartStandard(5 * time.Minute)
	*now = now.Add(time.Minute)
	ctrl.Pause()
	paused := timerMenuItems(ctrl.Snapshot(*now), "")
	if paused[2].Label != "Paused" {
		t.Fatalf("paused phase = %q", paused[2].Label)
	}
	if got := segmentIDList(paused[5]); got != "timer:resume,timer:cancel" {
		t.Fatalf("paused actions = %s", got)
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
	if items[2].Label != "Ready for focus 2" {
		t.Fatalf("awaiting subtitle = %q", items[2].Label)
	}
	if got := segmentIDList(items[5]); got != "timer:start-next,timer:cancel" {
		t.Fatalf("awaiting actions = %s", got)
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

func TestTimerPresets(t *testing.T) {
	for id, want := range map[string]time.Duration{
		"timer:preset:5m":  5 * time.Minute,
		"timer:preset:10m": 10 * time.Minute,
		"timer:preset:15m": 15 * time.Minute,
		"timer:preset:25m": 25 * time.Minute,
		"timer:preset:45m": 45 * time.Minute,
		"timer:preset:60m": time.Hour,
	} {
		got, ok := timerPresetDuration(id)
		if !ok || got != want {
			t.Errorf("preset %q = %v/%v, want %v", id, got, ok, want)
		}
	}
	if _, ok := timerPresetDuration("timer:preset:"); ok {
		t.Error("an empty preset resolved")
	}
	if _, ok := timerPresetDuration("timer:pause"); ok {
		t.Error("a non-preset resolved as a preset")
	}
}

func TestApplyTimerActions(t *testing.T) {
	ctrl, now := testTimerController()

	if _, ok := applyTimerAction(ctrl, "timer:preset:10m"); !ok {
		t.Fatal("preset action was not handled")
	}
	if snapshot := ctrl.Snapshot(*now); !ctrl.Running() || snapshot.Total != 10*time.Minute {
		t.Fatalf("preset did not start: %+v", snapshot)
	}
	if event, ok := applyTimerAction(ctrl, timerPauseID); !ok || event.Completed || ctrl.Running() {
		t.Fatalf("pause action = (%+v, %v), running=%v", event, ok, ctrl.Running())
	}
	if _, ok := applyTimerAction(ctrl, timerResumeID); !ok || !ctrl.Running() {
		t.Fatal("resume action did not resume")
	}
	if _, ok := applyTimerAction(ctrl, timerCancelID); !ok || ctrl.Running() {
		t.Fatal("cancel action did not cancel")
	}
	if _, ok := applyTimerAction(ctrl, timerPomodoroID); !ok {
		t.Fatal("pomodoro action was not handled")
	}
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
