package island

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestRecordingTargetWidthsAndExpandedCardGeometry(t *testing.T) {
	cases := []struct {
		mode       Mode
		panel      PanelKind
		workspaces int
		wantW      float64
		wantH      float64
	}{
		{ModeClock, PanelNone, 4, 156, 28},
		{ModeMedia, PanelNone, 4, 300, 28},
		{ModeOSD, PanelNone, 4, 312, 28},
		{ModeWorkspace, PanelNone, 3, 138, 28},
		{ModeWorkspace, PanelNone, 5, 158, 28},
		{ModeExpanded, PanelMedia, 4, 352, 148},
	}
	for _, tc := range cases {
		got := targetPillForPanel(tc.mode, tc.panel, tc.workspaces, true, 0)
		if got.w != tc.wantW || got.h != tc.wantH {
			t.Fatalf("recording target %v/%v/ws%d = %.0fx%.0f, want %.0fx%.0f", tc.mode, tc.panel, tc.workspaces, got.w, got.h, tc.wantW, tc.wantH)
		}
	}
	expanded := targetPillForPanel(ModeExpanded, PanelMedia, 4, false, 0)
	if expanded.w != 352 || expanded.h != 148 {
		t.Fatalf("expanded card geometry = %.0fx%.0f, want 352x148", expanded.w, expanded.h)
	}
	m := pillMetrics{pillX: 10, pillW: 220}
	if got := compactPrimaryMetrics(m, false); got.pillW != 220 {
		t.Fatalf("compactPrimaryMetrics(non-recording) = %+v", got)
	}
	if got := compactPrimaryMetrics(m, true); got.pillW != 140 || got.pillX != 10 {
		t.Fatalf("compactPrimaryMetrics(recording) = %+v, want width 140 at x 10", got)
	}
	if theme.IslandCompactRecordingWidth != 80 {
		t.Fatalf("compact recording width = %d, want 80", theme.IslandCompactRecordingWidth)
	}
}

func TestRecordingDurationFormattingAndDeadlineAlignment(t *testing.T) {
	cases := []struct {
		duration time.Duration
		want     string
	}{
		{0, "0:00"},
		{42 * time.Second, "0:42"},
		{725 * time.Second, "12:05"},
		{3600 * time.Second, "1:00:00"},
		{38104 * time.Second, "10:35:04"},
	}
	for _, tc := range cases {
		if got := formatMediaTime(tc.duration); got != tc.want {
			t.Fatalf("formatMediaTime(%v) = %q, want %q", tc.duration, got, tc.want)
		}
	}
	if got := boundedRecordingTime(123*time.Hour + 45*time.Minute); got != "123h45m" {
		t.Fatalf("boundedRecordingTime = %q, want 123h45m", got)
	}
	// A recorder discovered at 12.250 s waits 750 ms for its next whole second.
	now := testBase
	startBoot := 100 * time.Second
	deadline := nextRecordingDeadline(now, startBoot, startBoot+12*time.Second+250*time.Millisecond)
	if !deadline.Equal(now.Add(750 * time.Millisecond)) {
		t.Fatalf("aligned deadline = %v, want %v", deadline, now.Add(750*time.Millisecond))
	}
	// Exact whole-second boundaries wait one full second instead of spinning.
	deadline = nextRecordingDeadline(now, startBoot, startBoot+12*time.Second)
	if !deadline.Equal(now.Add(time.Second)) {
		t.Fatalf("whole-second deadline = %v, want %v", deadline, now.Add(time.Second))
	}
}

func TestRecordingVisibilityMatrix(t *testing.T) {
	state := NewState()
	state.Tick(testBase)
	state.Recording = true
	for _, tc := range []struct {
		mode  Mode
		panel PanelKind
		want  bool
	}{
		{ModeClock, PanelNone, true},
		{ModeMedia, PanelNone, true},
		{ModeWorkspace, PanelNone, true},
		{ModeOSD, PanelNone, true},
		{ModeExpanded, PanelWallpaper, false},
		{ModeExpanded, PanelQuick, false},
		{ModeExpanded, PanelNotifications, false},
		{ModeExpanded, PanelMedia, true},
	} {
		state.Mode = tc.mode
		state.panel = tc.panel
		if got := recordingTimeVisible(state); got != tc.want {
			t.Fatalf("recordingTimeVisible(%v,%v) = %v, want %v", tc.mode, tc.panel, got, tc.want)
		}
	}
	state.Recording = false
	state.Mode = ModeClock
	if recordingTimeVisible(state) {
		t.Fatal("inactive recording reported visible")
	}
}

func newRecordingIsland(t *testing.T, startBoot time.Duration) (*Island, *fakeClock, *int) {
	t.Helper()
	island, clock, invalidations := newMediaSchedulingIsland(t)
	island.enabledPanels = PanelMaskAll
	boot := startBoot + 12*time.Second + 250*time.Millisecond
	island.bootNowFn = func() (time.Duration, bool) { return boot, true }
	island.SetRecordingState(RecordingState{
		Active: true, PID: 42, StartTicks: 1234, StartBoot: startBoot, StartKnown: true,
	}, clock.now)
	return island, clock, invalidations
}

func TestRecordingSchedulingAlignsPiggybacksOnEQAndResumes(t *testing.T) {
	const startBoot = 100 * time.Second
	island, clock, invalidations := newRecordingIsland(t, startBoot)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	width, height := CompactWidth, CompactHeight
	pixels := make([]byte, int(width*height*4))
	island.draw(pixels, width, height, width*4, 1)
	clock.now = clock.now.Add(10 * time.Millisecond)
	island.onFrame()
	want := clock.now.Add(750 * time.Millisecond)
	island.mu.Lock()
	deadline := island.recordingDeadline
	timer := island.timer
	timerDeadline := island.timerDeadline
	island.mu.Unlock()
	if !deadline.Equal(want) {
		t.Fatalf("recording deadline = %v, want %v", deadline, want)
	}
	if timer == nil || !timerDeadline.Equal(want) {
		t.Fatalf("recording timer = %v deadline=%v, want %v", timer, timerDeadline, want)
	}

	// Expiry triggers one repaint and does not auto-arm another deadline until
	// a new paint/frame callback pair completes.
	*invalidations = 0
	clock.now = want
	island.Tick(clock.now)
	if *invalidations != 1 {
		t.Fatalf("recording expiry invalidated %d times, want 1", *invalidations)
	}
	island.mu.Lock()
	if !island.recordingDeadline.IsZero() || island.timer != nil {
		island.mu.Unlock()
		t.Fatalf("recording expiry left deadline=%v timer=%v", island.recordingDeadline, island.timer)
	}
	island.mu.Unlock()

	// A late callback resynchronizes directly from boot time (13.0 s elapsed).
	lateBoot := startBoot + 13*time.Second
	island.mu.Lock()
	island.bootNowFn = func() (time.Duration, bool) { return lateBoot, true }
	island.mu.Unlock()
	clock.now = want.Add(700 * time.Millisecond)
	island.draw(pixels, width, height, width*4, 1)
	clock.now = clock.now.Add(100 * time.Millisecond)
	island.onFrame()
	wantLate := clock.now.Add(time.Second)
	island.mu.Lock()
	if !island.recordingDeadline.Equal(wantLate) {
		island.mu.Unlock()
		t.Fatalf("late callback deadline = %v, want %v", island.recordingDeadline, wantLate)
	}
	island.mu.Unlock()

	// Playing compact media piggybacks recording updates on EQ frames and
	// suppresses the separate recording deadline.
	island.SetMedia(playingMedia(9), clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, width, height, width*4, 1)
	island.onFrame()
	island.mu.Lock()
	if !island.recordingDeadline.IsZero() {
		island.mu.Unlock()
		t.Fatalf("EQ-active recording kept separate deadline %v", island.recordingDeadline)
	}
	island.mu.Unlock()

	// Pausing returns to compact Clock and resumes a recording-only deadline
	// after the repaint/frame callback sequence.
	paused := playingMedia(9)
	paused.Playing = false
	paused.Paused = true
	island.SetMedia(paused, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, width, height, width*4, 1)
	clock.now = clock.now.Add(10 * time.Millisecond)
	island.onFrame()
	island.mu.Lock()
	if island.recordingDeadline.IsZero() {
		island.mu.Unlock()
		t.Fatal("recording deadline did not resume after EQ stopped")
	}
	island.mu.Unlock()

	// Wallpaper panel hides recording and clears the deadline.
	island.SetPanel(PanelWallpaper, clock.now)
	island.mu.Lock()
	if !island.recordingDeadline.IsZero() {
		island.mu.Unlock()
		t.Fatal("wallpaper panel kept recording deadline")
	}
	island.mu.Unlock()
}

func TestRecordingDisabledOrExternalPacingHasZeroTimer(t *testing.T) {
	island, clock, _ := newRecordingIsland(t, 100*time.Second)
	island.SetExternalPacing(true)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	island.onFrame()
	island.mu.Lock()
	defer island.mu.Unlock()
	if !island.recordingDeadline.IsZero() || island.recordingFramePending {
		t.Fatalf("external pacing kept recording state deadline=%v pending=%v", island.recordingDeadline, island.recordingFramePending)
	}
	if island.timer != nil {
		t.Fatal("external pacing armed a recording timer")
	}
}

func TestExpandedRecordingStopPressReleaseIdentityAndInFlightGate(t *testing.T) {
	baseBoot := 100 * time.Second
	setup := func(t *testing.T) (*Island, *fakeClock, *struct {
		instance int
		legacy   int
		lastPID  int
		lastTick uint64
	}, []byte) {
		t.Helper()
		island := newHeadlessIsland(testBase)
		stopHeadlessIsland(t, island)
		clock := &fakeClock{now: testBase}
		island.nowFn = clock.Now
		island.faces = testFaces(t, 1)
		island.enabledPanels = PanelMaskAll
		island.setSizeFn = func(int32, int32) error { return nil }
		island.invalidateFn = func() {}
		calls := &struct {
			instance int
			legacy   int
			lastPID  int
			lastTick uint64
		}{}
		island.callbacks = Callbacks{
			OnStopRecording: func() { calls.legacy++ },
			OnStopRecordingInstance: func(pid int, ticks uint64) {
				calls.instance++
				calls.lastPID, calls.lastTick = pid, ticks
			},
		}
		bootNow := baseBoot + 10*time.Second
		island.bootNowFn = func() (time.Duration, bool) { return bootNow, true }
		media := playingMedia(7)
		media.Length = 3 * time.Minute
		media.CanSeek = true
		island.SetMedia(media, clock.now)
		island.SetRecordingState(RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: baseBoot, StartKnown: true}, clock.now)
		island.SetPanel(PanelMedia, clock.now)
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		width, height := ExpandedWidth, ExpandedHeight
		pixels := make([]byte, int(width*height*4))
		island.draw(pixels, width, height, width*4, 1)
		if !island.hits.HasRecording {
			t.Fatal("expanded media stop hit rect missing")
		}
		return island, clock, calls, pixels
	}

	t.Run("matching press and release dispatch once and consume in flight", func(t *testing.T) {
		island, clock, calls, _ := setup(t)
		stop := island.hits.Recording
		cx, cy := stop.X+stop.Width/2, stop.Y+stop.Height/2
		island.onPress(cx, cy, wl.BtnLeft, 5)
		if calls.instance != 0 {
			t.Fatal("Stop dispatched on press")
		}
		island.onRelease(cx, cy, wl.BtnLeft, 5)
		if calls.instance != 1 || calls.legacy != 0 || calls.lastPID != 77 || calls.lastTick != 999 {
			t.Fatalf("stop calls instance=%d legacy=%d pid=%d ticks=%d", calls.instance, calls.legacy, calls.lastPID, calls.lastTick)
		}
		island.mu.Lock()
		inFlight := island.recordingStopInFlight
		island.mu.Unlock()
		if !inFlight {
			t.Fatal("stop did not enter in-flight state")
		}
		clock.now = clock.now.Add(time.Millisecond)
		island.onPress(cx, cy, wl.BtnLeft, 6)
		island.onRelease(cx, cy, wl.BtnLeft, 6)
		if calls.instance != 1 {
			t.Fatalf("in-flight stop dispatched again: %d", calls.instance)
		}
	})

	t.Run("release outside, motion leave, cancel and identity change cancel", func(t *testing.T) {
		island, clock, calls, _ := setup(t)
		stop := island.hits.Recording
		cx, cy := stop.X+stop.Width/2, stop.Y+stop.Height/2
		// Release outside control.
		island.onPress(cx, cy, wl.BtnLeft, 7)
		island.onRelease(cx+stop.Width, cy, wl.BtnLeft, 7)
		if calls.instance != 0 {
			t.Fatal("outside release dispatched stop")
		}
		// Motion leave cancels capture permanently.
		island.onPress(cx, cy, wl.BtnLeft, 8)
		island.onMotion(cx+stop.Width, cy, 8)
		island.onRelease(cx, cy, wl.BtnLeft, 8)
		if calls.instance != 0 {
			t.Fatal("motion-leave stop still dispatched")
		}
		// Pointer cancellation.
		island.onPress(cx, cy, wl.BtnLeft, 9)
		island.onCancel(9)
		island.onRelease(cx, cy, wl.BtnLeft, 9)
		if calls.instance != 0 {
			t.Fatal("cancelled stop dispatched")
		}
		// Recorder identity change during press cancels and clears in-flight.
		island.onPress(cx, cy, wl.BtnLeft, 10)
		island.SetRecordingState(RecordingState{Active: true, PID: 77, StartTicks: 1000, StartBoot: baseBoot, StartKnown: true}, clock.now)
		island.onRelease(cx, cy, wl.BtnLeft, 10)
		if calls.instance != 0 {
			t.Fatal("identity-changed stop dispatched")
		}
		island.mu.Lock()
		inFlight := island.recordingStopInFlight
		island.mu.Unlock()
		if inFlight {
			t.Fatal("identity change left stop in flight")
		}
	})

	t.Run("recorder replacement before repaint cannot target new recorder", func(t *testing.T) {
		island, _, calls, _ := setup(t)
		stop := island.hits.Recording
		cx, cy := stop.X+stop.Width/2, stop.Y+stop.Height/2
		// Backend identity changes to a new instance while the old painted
		// Stop hit still shows PID 77 / ticks 999.
		island.SetRecordingState(RecordingState{Active: true, PID: 88, StartTicks: 1000, StartBoot: baseBoot, StartKnown: true}, island.currentTime())
		island.onPress(cx, cy, wl.BtnLeft, 12)
		island.onRelease(cx, cy, wl.BtnLeft, 12)
		if calls.instance != 0 || calls.legacy != 0 {
			t.Fatalf("stale painted Stop targeted new recorder: %+v", calls)
		}
		island.mu.Lock()
		active := island.stopPress.active
		island.mu.Unlock()
		if active {
			t.Fatal("stale painted Stop started a press capture")
		}
	})

	t.Run("unknown identity disables stop action", func(t *testing.T) {
		island := newHeadlessIsland(testBase)
		stopHeadlessIsland(t, island)
		clock := &fakeClock{now: testBase}
		island.nowFn = clock.Now
		island.faces = testFaces(t, 1)
		island.enabledPanels = PanelMaskAll
		island.setSizeFn = func(int32, int32) error { return nil }
		island.invalidateFn = func() {}
		calls := 0
		island.callbacks = Callbacks{OnStopRecording: func() { calls++ }}
		media := playingMedia(7)
		media.Length = 3 * time.Minute
		media.CanSeek = true
		island.SetMedia(media, clock.now)
		island.SetRecordingState(RecordingState{Active: true, PID: 77, StartKnown: false}, clock.now)
		island.SetPanel(PanelMedia, clock.now)
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		pixels := make([]byte, int(ExpandedWidth*ExpandedHeight*4))
		island.draw(pixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1)
		if !island.hits.HasRecording {
			t.Fatal("stopped-expanded recording hit rect missing")
		}
		stop := island.hits.Recording
		cx, cy := stop.X+stop.Width/2, stop.Y+stop.Height/2
		island.onPress(cx, cy, wl.BtnLeft, 11)
		island.onRelease(cx, cy, wl.BtnLeft, 11)
		if calls != 0 {
			t.Fatal("unknown-identity stop dispatched native action")
		}
	})
}

func TestRecordingStatePreservesKnownStartAcrossSingleAuxFailure(t *testing.T) {
	state := NewState()
	known := RecordingState{Active: true, PID: 42, StartTicks: 100, StartBoot: 5 * time.Second, StartKnown: true}
	if !state.SetRecordingState(known, testBase) {
		t.Fatal("first recording state reported unchanged")
	}
	if state.SetRecordingState(known, testBase) {
		t.Fatal("identical recording state reported change")
	}
	// Same PID with the same non-zero start ticks keeps the established time
	// across a transient conversion failure.
	unknownSame := RecordingState{Active: true, PID: 42, StartTicks: 100}
	if state.SetRecordingState(unknownSame, testBase) {
		t.Fatal("same-identity aux failure reported a change")
	}
	if !state.RecordingInfo.StartKnown || state.RecordingInfo.StartTicks != 100 || state.RecordingInfo.StartBoot != 5*time.Second {
		t.Fatalf("aux failure reset established start: %+v", state.RecordingInfo)
	}
	// Same PID with different start ticks and an unknown converted time must
	// NOT inherit the old timestamp: REC shows without elapsed and Stop is
	// disabled until identity is established.
	unknownChanged := RecordingState{Active: true, PID: 42, StartTicks: 200}
	if !state.SetRecordingState(unknownChanged, testBase) {
		t.Fatal("changed unknown identity not reported")
	}
	if state.RecordingInfo.StartKnown || state.RecordingInfo.StartTicks != 200 {
		t.Fatalf("changed unknown identity inherited timestamp: %+v", state.RecordingInfo)
	}
	if state.SetRecordingState(unknownChanged, testBase) {
		t.Fatal("identical unknown identity reported a change")
	}
	// A fully known changed identity replaces the start time.
	changed := RecordingState{Active: true, PID: 42, StartTicks: 200, StartBoot: 9 * time.Second, StartKnown: true}
	if !state.SetRecordingState(changed, testBase) {
		t.Fatal("changed identity not reported")
	}
	if state.RecordingInfo.StartTicks != 200 || state.RecordingInfo.StartBoot != 9*time.Second {
		t.Fatalf("changed identity start = %+v", state.RecordingInfo)
	}
	// Disappearance clears all metadata.
	if !state.SetRecordingState(RecordingState{}, testBase) || state.Recording || state.RecordingInfo != (RecordingState{}) {
		t.Fatalf("disappearance left recording=%v info=%+v", state.Recording, state.RecordingInfo)
	}
}

func TestDelayedRecordingFrameCallbackRefreshesStaleDisplayedSecond(t *testing.T) {
	const startBoot = 100 * time.Second
	island, clock, invalidations := newRecordingIsland(t, startBoot)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	// Painted at 12.25 s elapsed (displayed whole second 12).
	// Delay the compositor callback to 15.25 s before it arrives.
	lateBoot := startBoot + 15*time.Second + 250*time.Millisecond
	island.mu.Lock()
	island.bootNowFn = func() (time.Duration, bool) { return lateBoot, true }
	island.mu.Unlock()
	clock.now = clock.now.Add(3 * time.Second)
	*invalidations = 0
	island.onFrame()
	if *invalidations != 1 {
		t.Fatalf("delayed callback invalidated %d times, want immediate one-shot refresh", *invalidations)
	}
	island.mu.Lock()
	deadline := island.recordingDeadline
	timer := island.timer
	island.mu.Unlock()
	if !deadline.IsZero() || timer != nil {
		t.Fatalf("delayed stale callback armed deadline=%v timer=%v, want immediate refresh only", deadline, timer)
	}

	// The immediate repaint displays second 15; the next callback arms the
	// aligned boundary to 16 s (750 ms later).
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	*invalidations = 0
	island.onFrame()
	want := clock.now.Add(750 * time.Millisecond)
	island.mu.Lock()
	deadline = island.recordingDeadline
	timer = island.timer
	island.mu.Unlock()
	if !deadline.Equal(want) || timer == nil {
		t.Fatalf("post-refresh deadline=%v timer=%v, want %v", deadline, timer, want)
	}
	if *invalidations != 0 {
		t.Fatalf("matching refreshed callback invalidated %d times", *invalidations)
	}
}

func TestCompleteRecordingStopClearsBusyOnlyForMatchingIdentity(t *testing.T) {
	baseBoot := 100 * time.Second
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() {}
	island.bootNowFn = func() (time.Duration, bool) { return baseBoot + 10*time.Second, true }
	calls := 0
	island.callbacks = Callbacks{OnStopRecording: func() { calls++ }}
	media := playingMedia(7)
	media.Length = 3 * time.Minute
	media.CanSeek = true
	island.SetMedia(media, clock.now)
	island.SetRecordingState(RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: baseBoot, StartKnown: true}, clock.now)
	island.SetPanel(PanelMedia, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	pixels := make([]byte, int(ExpandedWidth*ExpandedHeight*4))
	island.draw(pixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1)
	stop := island.hits.Recording
	cx, cy := stop.X+stop.Width/2, stop.Y+stop.Height/2
	island.onPress(cx, cy, wl.BtnLeft, 21)
	island.onRelease(cx, cy, wl.BtnLeft, 21)
	if calls != 1 {
		t.Fatalf("stop callback calls = %d, want 1", calls)
	}
	if island.CompleteRecordingStop(88, 1000, clock.now) {
		t.Fatal("wrong-identity stop completion cleared busy state")
	}
	island.mu.Lock()
	busy := island.recordingStopInFlight
	island.mu.Unlock()
	if !busy {
		t.Fatal("wrong identity completion cleared busy state")
	}
	if !island.CompleteRecordingStop(77, 999, clock.now) {
		t.Fatal("matching stop completion did not clear busy state")
	}
	island.mu.Lock()
	busy = island.recordingStopInFlight
	recording := island.state.Recording
	island.mu.Unlock()
	if busy || !recording {
		t.Fatalf("after completion busy=%v recording=%v, want false/true until backend confirms", busy, recording)
	}
	// Repaint exposes Stop as enabled again for the still-active recorder.
	island.draw(pixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1)
	if !island.hits.RecordingStopEnabled {
		t.Fatal("Stop stayed disabled after completion")
	}
}
