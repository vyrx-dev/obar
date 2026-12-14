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
	if len(items) != 10 {
		t.Fatalf("idle items = %d, want the compact 10-row page: %+v", len(items), items)
	}
	if !items[0].Spacer || items[0].Height != 6 {
		t.Fatalf("top spacer = %+v", items[0])
	}
	heading := items[1]
	if !heading.Heading || heading.Label != "Timer" || !heading.Static || heading.Height != theme.MenuCompactHeadingHeight {
		t.Fatalf("heading = %+v, want a static 18 px Timer label", heading)
	}
	if heading.ID != "" || heading.KeepOpen {
		t.Fatalf("heading = %+v, want no fake clickable action", heading)
	}
	if !items[2].Spacer || items[2].Height != 4 {
		t.Fatalf("heading spacer = %+v", items[2])
	}
	input := items[3]
	if !input.Input || input.Height != 32 || input.InputPlaceholder != "15m, 1h30m, 05:00" {
		t.Fatalf("input row = %+v", input)
	}
	if !items[4].Spacer || items[4].Height != 6 {
		t.Fatalf("input spacer = %+v", items[4])
	}
	start := items[5]
	if start.Height != 30 || segmentIDList(start) != timerStartID || segmentLabelList(start.Segments) != "Start" {
		t.Fatalf("start row = %+v, want one Start segment", start)
	}
	if !start.Segments[0].Primary {
		t.Fatalf("start segment = %+v, want the primary foreground", start.Segments[0])
	}
	if !items[6].Spacer || items[6].Height != 4 {
		t.Fatalf("start spacer = %+v", items[6])
	}
	pomodoro := items[7]
	if pomodoro.Height != theme.MenuCompactSegmentHeight || segmentIDList(pomodoro) != timerPomodoroID ||
		segmentLabelList(pomodoro.Segments) != "Pomodoro · 25/5" {
		t.Fatalf("pomodoro row = %+v, want one explicit Pomodoro segment", pomodoro)
	}
	if pomodoro.Segments[0].Primary {
		t.Fatalf("pomodoro segment = %+v, want the quieter secondary tone", pomodoro.Segments[0])
	}
	if !items[8].Spacer || items[8].Height != 8 {
		t.Fatalf("preset gap = %+v", items[8])
	}
	presets := items[9]
	if presets.Height != theme.MenuCompactSegmentHeight || len(presets.Segments) != 3 {
		t.Fatalf("preset row = %+v, want three compact cells", presets)
	}
	if got := segmentIDList(presets); got != timerPreset25ID+","+timerPreset60ID+","+timerPreset90ID {
		t.Fatalf("preset IDs = %s", got)
	}
	if got := segmentLabelList(presets.Segments); got != "25m,60m,90m" {
		t.Fatalf("preset labels = %s", got)
	}
	for _, segment := range presets.Segments {
		if segment.Primary {
			t.Fatalf("preset segment = %+v, want the quiet secondary tone", segment)
		}
	}
	if last := items[len(items)-1]; last.Spacer {
		t.Fatalf("bottom spacer = %+v, want the card's own 10 px bar band", last)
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

func TestTimerStartIsSubmittedAsInputNotAnAction(t *testing.T) {
	ctrl, now := testTimerController()
	if _, ok := applyTimerAction(ctrl, timerStartID); ok {
		t.Fatal("the Start button resolved as a plain timer action; it must submit the field")
	}
	if ctrl.Running() {
		t.Fatal("Start action began a countdown without an input value")
	}

	// The same value that Enter submits starts the countdown when the button
	// hands over the field's current contents.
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

func TestTimerPresetsStartStandardCountdowns(t *testing.T) {
	for _, test := range []struct {
		id       string
		duration time.Duration
	}{
		{timerPreset25ID, 25 * time.Minute},
		{timerPreset60ID, 60 * time.Minute},
		{timerPreset90ID, 90 * time.Minute},
	} {
		ctrl, now := testTimerController()
		if _, ok := applyTimerAction(ctrl, test.id); !ok {
			t.Fatalf("%s was not handled", test.id)
		}
		snapshot := ctrl.Snapshot(*now)
		if !ctrl.Running() || snapshot.Mode != timer.ModeStandard || snapshot.Total != test.duration {
			t.Fatalf("%s snapshot = %+v, want a running %v standard countdown",
				test.id, snapshot, test.duration)
		}
	}
}

// TestTimerPresetIgnoresStaleInputAndClearsTheHint pins the card's action path:
// a preset starts immediately even when the field still holds rejected text, and
// the resulting running page never carries the idle error row.
func TestTimerPresetIgnoresStaleInputAndClearsTheHint(t *testing.T) {
	ctrl, now := testTimerController()
	stale := timer.InvalidDurationHint
	if items := timerMenuItems(ctrl.Snapshot(*now), stale); items[4].Label != stale {
		t.Fatalf("the stale hint was not drawn under the input: %+v", items[4])
	}

	if _, ok := applyTimerAction(ctrl, timerPreset60ID); !ok {
		t.Fatal("the preset action was not handled")
	}
	snapshot := ctrl.Snapshot(*now)
	if snapshot.Total != 60*time.Minute || snapshot.Mode != timer.ModeStandard {
		t.Fatalf("preset snapshot = %+v, want the ignored field and a 60m countdown", snapshot)
	}
	running := timerMenuItems(snapshot, stale)
	for _, item := range running {
		if item.DetailWarning || item.Label == stale {
			t.Fatalf("the running page kept the stale hint: %+v", running)
		}
	}
	if !running[0].Spacer || running[0].Height != 8 {
		t.Fatalf("running page = %+v, want the active layout", running)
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
