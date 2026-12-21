package island

import (
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func TestEQContinuousBoundsVelocityIndependenceAndPaused(t *testing.T) {
	// Paused heights are static and independent of elapsed time.
	wantPaused := [5]float64{4, 6, 4, 6, 4}
	for _, elapsed := range []time.Duration{0, 123 * time.Millisecond, 10 * time.Second} {
		if got := eqHeights(elapsed, true, false); got != wantPaused {
			t.Fatalf("paused eqHeights(%v) = %v, want %v", elapsed, got, wantPaused)
		}
	}

	// Sampling at 30 Hz stays inside the compact (4..14) and expanded (6..16)
	// bounds, with adjacent samples differing by at most 0.41 logical px.
	prev := eqHeights(0, false, true)
	prevExpanded := eqHeights(0, true, true)
	var trajectories [5][]float64
	for step := 0; step <= 60*30; step++ {
		elapsed := time.Duration(step) * theme.IslandEQInterval
		compact := eqHeights(elapsed, false, true)
		expanded := eqHeights(elapsed, true, true)
		if again := eqHeights(elapsed, false, true); again != compact {
			t.Fatalf("eqHeights is not deterministic at %v: %v vs %v", elapsed, compact, again)
		}
		for i := 0; i < 5; i++ {
			if compact[i] < 4 || compact[i] > 14 {
				t.Fatalf("bar %d compact height %v outside 4..14 at %v", i, compact[i], elapsed)
			}
			if expanded[i] < 6 || expanded[i] > 16 {
				t.Fatalf("bar %d expanded height %v outside 6..16 at %v", i, expanded[i], elapsed)
			}
			if diff := expanded[i] - compact[i]; diff < 1.999 || diff > 2.001 {
				t.Fatalf("bar %d expanded offset = %v, want 2", i, diff)
			}
			if step > 0 {
				if delta := math.Abs(compact[i] - prev[i]); delta > 0.41 {
					t.Fatalf("bar %d 30 Hz delta = %v, want <= 0.41", i, delta)
				}
				if delta := math.Abs(expanded[i] - prevExpanded[i]); delta > 0.41 {
					t.Fatalf("bar %d expanded 30 Hz delta = %v, want <= 0.41", i, delta)
				}
			}
			trajectories[i] = append(trajectories[i], compact[i])
		}
		prev, prevExpanded = compact, expanded
	}
	// No two bars share an identical trajectory.
	for i := 0; i < 5; i++ {
		for j := i + 1; j < 5; j++ {
			same := true
			for step := range trajectories[i] {
				if math.Abs(trajectories[i][step]-trajectories[j][step]) > 1e-9 {
					same = false
					break
				}
			}
			if same {
				t.Fatalf("bars %d and %d have identical trajectories", i, j)
			}
		}
	}

	if got := eqElapsed(testBase, testBase.Add(1500*time.Millisecond)); got != 1500*time.Millisecond {
		t.Fatalf("eqElapsed = %v, want 1.5s", got)
	}
	if got := eqElapsed(testBase, testBase.Add(-time.Second)); got != 0 {
		t.Fatalf("eqElapsed before origin = %v, want 0", got)
	}
	if got := eqElapsed(time.Time{}, testBase); got != 0 {
		t.Fatalf("eqElapsed with zero origin = %v, want 0", got)
	}
	if theme.IslandEQInterval != time.Second/30 {
		t.Fatalf("IslandEQInterval = %v, want 1/30s", theme.IslandEQInterval)
	}
}

func TestMediaTimelineArithmeticRatesClampingAndUnknownLength(t *testing.T) {
	sampled := testBase
	anchor := mediaPosition{position: 10 * time.Second, sampledAt: sampled, known: true}
	cases := []struct {
		name    string
		rate    float64
		elapsed time.Duration
		length  time.Duration
		playing bool
		want    time.Duration
	}{
		{name: "0.5x", rate: 0.5, elapsed: 10 * time.Second, want: 15 * time.Second},
		{name: "1x", rate: 1, elapsed: 10 * time.Second, want: 20 * time.Second},
		{name: "2x", rate: 2, elapsed: 10 * time.Second, want: 30 * time.Second},
		{name: "invalid rate defaults to 1", rate: math.NaN(), elapsed: 5 * time.Second, want: 15 * time.Second},
		{name: "zero rate defaults to 1", rate: 0, elapsed: 5 * time.Second, want: 15 * time.Second},
		{name: "inf rate defaults to 1", rate: math.Inf(1), elapsed: 5 * time.Second, want: 15 * time.Second},
		{name: "paused static", rate: 1, elapsed: 10 * time.Second, playing: false, want: 10 * time.Second},
		{name: "clamp to length", rate: 2, elapsed: 10 * time.Second, length: 12 * time.Second, want: 12 * time.Second},
		{name: "unknown length", rate: 1, elapsed: 3 * time.Second, length: 0, want: 13 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			playing := tc.name != "paused static"
			got := anchor.elapsed(sampled.Add(tc.elapsed), playing, tc.rate, tc.length)
			if got != tc.want {
				t.Fatalf("elapsed = %v, want %v", got, tc.want)
			}
		})
	}
	negative := mediaPosition{position: -5 * time.Second, sampledAt: sampled, known: true}
	if got := negative.elapsed(sampled, false, 1, 0); got != 0 {
		t.Fatalf("negative anchor elapsed = %v, want 0", got)
	}
	if got := anchor.elapsed(sampled.Add(-time.Second), true, 1, 0); got != 10*time.Second {
		t.Fatalf("elapsed before sample = %v, want 10s", got)
	}
	unknown := mediaPosition{}
	if got := unknown.elapsed(sampled, true, 1, 3*time.Second); got != 0 {
		t.Fatalf("unknown anchor elapsed = %v, want 0", got)
	}
	extreme := mediaPosition{position: time.Duration(math.MaxInt64 - 10), sampledAt: sampled, known: true}
	if got := extreme.elapsed(sampled.Add(time.Hour), true, 1000, 0); got < 0 {
		t.Fatalf("overflowing elapsed = %v, want non-negative", got)
	}
}

func TestMediaVisibilityAnimationAndLabelPredicates(t *testing.T) {
	state := NewState()
	state.Tick(testBase)
	state.Media = MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}
	state.Mode = ModeMedia
	if !mediaAnimationAllowed(state, false, false) {
		t.Fatal("compact playing media not allowed to animate")
	}
	if !mediaVisibleFor(ModeMedia, PanelNone) || !mediaVisibleFor(ModeExpanded, PanelMedia) {
		t.Fatal("media visibility predicate missed compact/card")
	}
	if mediaVisibleFor(ModeExpanded, PanelQuick) || mediaVisibleFor(ModeOSD, PanelMedia) {
		t.Fatal("media visibility predicate allowed covered panel")
	}
	if mediaAnimationAllowed(state, true, false) || mediaAnimationAllowed(state, false, true) {
		t.Fatal("closed/external pacing still permitted media animation")
	}
	state.Mode = ModeExpanded
	state.SetPanel(PanelQuick, testBase)
	if mediaAnimationAllowed(state, false, false) {
		t.Fatal("Quick panel permitted media animation")
	}
	state.SetPanel(PanelMedia, testBase)
	if !mediaAnimationAllowed(state, false, false) {
		t.Fatal("Media panel did not permit animation")
	}
	state.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, testBase)
	if mediaAnimationAllowed(state, false, false) {
		t.Fatal("OSD coverage permitted media animation")
	}
	state.Mode = ModeExpanded
	state.Media.Playing = false
	state.Media.Paused = true
	if mediaAnimationAllowed(state, false, false) {
		t.Fatal("paused media permitted animation")
	}

	emptyTitle := MediaInfo{Artist: "  Brad Sucks , , nero remix ", Playing: true, Visible: true}
	if got := mediaPrimaryLabel(emptyTitle); got != "Brad Sucks, nero remix" {
		t.Fatalf("primary label from artist = %q", got)
	}
	if got := mediaSubtitle(MediaInfo{Title: "Song", Artist: "Brad Sucks", Album: "nerotunes"}); got != "Brad Sucks · nerotunes" {
		t.Fatalf("subtitle artist+album = %q", got)
	}
	if got := mediaSubtitle(MediaInfo{Album: "nerotunes"}); got != "nerotunes" {
		t.Fatalf("subtitle album only = %q", got)
	}
	if got := mediaSubtitle(MediaInfo{Artist: "Brad Sucks", Album: "nerotunes", Title: ""}); got != "nerotunes" {
		t.Fatalf("subtitle avoided repeated artist = %q", got)
	}

	playing := MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}
	capOnly := playing
	capOnly.CanSeek = true
	capOnly.CanGoNext = true
	if mediaInvalidationNeeded(playing, capOnly, ModeMedia, PanelNone) {
		t.Fatal("capability-only update repainted compact playback")
	}
	if !mediaInvalidationNeeded(playing, capOnly, ModeExpanded, PanelMedia) {
		t.Fatal("capability-only update skipped expanded card")
	}
	if mediaInvalidationNeeded(playing, capOnly, ModeOSD, PanelMedia) {
		t.Fatal("hidden covered media requested invalidation")
	}
}

func newMediaSchedulingIsland(t *testing.T) (*Island, *fakeClock, *int) {
	t.Helper()
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	island.setSizeFn = func(int32, int32) error { return nil }
	invalidations := 0
	island.invalidateFn = func() { invalidations++ }
	return island, clock, &invalidations
}

func TestMediaFrameScheduling50msNoCatchUpAndHiddenPauseZeroWork(t *testing.T) {
	island, clock, invalidations := newMediaSchedulingIsland(t)
	playing := MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		CanControl: true, CanPlay: true, CanPause: true,
	}
	island.SetMedia(playing, clock.now)
	// Geometry settles; draw the first media frame.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	width, height := CompactWidth, CompactHeight
	pixels := make([]byte, int(width*height*4))
	island.draw(pixels, width, height, width*4, 1)

	island.mu.Lock()
	pending := island.mediaFramePending
	lastPaint := island.lastMediaPaint
	island.mu.Unlock()
	if !pending || !lastPaint.Equal(clock.now) {
		t.Fatalf("media paint state pending=%v lastPaint=%v, want true/%v", pending, lastPaint, clock.now)
	}

	// The compositor callback arms the next 30 ms deadline.
	clock.now = clock.now.Add(10 * time.Millisecond)
	island.onFrame()
	island.mu.Lock()
	deadline := island.mediaDeadline
	timer := island.timer
	timerDeadline := island.timerDeadline
	island.mu.Unlock()
	wantDeadline := lastPaint.Add(theme.IslandEQInterval)
	if !deadline.Equal(wantDeadline) {
		t.Fatalf("media deadline = %v, want %v", deadline, wantDeadline)
	}
	if timer == nil || !timerDeadline.Equal(wantDeadline) {
		t.Fatalf("one-shot timer = %v deadline %v, want %v", timer, timerDeadline, wantDeadline)
	}

	// Timer expiry performs at most one invalidation and waits for the next
	// paint/callback pair before arming again.
	*invalidations = 0
	clock.now = wantDeadline
	island.Tick(clock.now)
	if *invalidations != 1 {
		t.Fatalf("media timer expiry invalidated %d times, want 1", *invalidations)
	}
	island.mu.Lock()
	if !island.mediaDeadline.IsZero() || island.timer != nil {
		t.Fatalf("expired media timer rearmed deadline=%v timer=%v", island.mediaDeadline, island.timer)
	}
	island.mu.Unlock()

	// A stale wake after consumption is harmless.
	*invalidations = 0
	island.Tick(clock.now.Add(time.Millisecond))
	if *invalidations != 0 {
		t.Fatalf("stale timer wake invalidated %d times", *invalidations)
	}

	// Delayed compositor callback requests exactly one frame immediately and
	// never bursts for missed samples.
	island.draw(pixels, width, height, width*4, 1)
	*invalidations = 0
	clock.now = clock.now.Add(500 * time.Millisecond)
	island.onFrame()
	if *invalidations != 1 {
		t.Fatalf("overdue callback invalidated %d times, want 1", *invalidations)
	}
	island.mu.Lock()
	if !island.mediaDeadline.IsZero() || island.timer != nil {
		t.Fatalf("overdue callback armed repeating timer: deadline=%v timer=%v", island.mediaDeadline, island.timer)
	}
	island.mu.Unlock()

	// OSD coverage stops animation immediately.
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, clock.now)
	island.mu.Lock()
	if !island.mediaDeadline.IsZero() || island.mediaFramePending || !island.mediaEpoch.IsZero() {
		t.Fatalf("OSD coverage left media animation active deadline=%v pending=%v epoch=%v",
			island.mediaDeadline, island.mediaFramePending, island.mediaEpoch)
	}
	island.mu.Unlock()
	island.Tick(clock.now.Add(OSDHoldDuration))
	island.mu.Lock()
	if !island.mediaDeadline.IsZero() || island.mediaFramePending {
		t.Fatal("OSD restore armed animation before a paint")
	}
	island.mu.Unlock()

	// Pause returns to the resting clock with zero media scheduling.
	island.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Paused: true, Visible: true}, clock.now)
	island.mu.Lock()
	if !island.mediaDeadline.IsZero() || island.mediaFramePending || !island.mediaEpoch.IsZero() {
		t.Fatal("paused media kept animation scheduling")
	}
	if island.timer != nil {
		t.Fatal("paused resting clock kept a timer")
	}
	island.mu.Unlock()
}

func TestMediaExternalPacingDisablesAnimationDeadline(t *testing.T) {
	island, clock, _ := newMediaSchedulingIsland(t)
	island.SetExternalPacing(true)
	island.SetMedia(MediaInfo{Title: "Track", Playing: true, Visible: true}, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	island.onFrame()
	island.mu.Lock()
	defer island.mu.Unlock()
	if !island.mediaDeadline.IsZero() || island.mediaFramePending || !island.mediaEpoch.IsZero() {
		t.Fatalf("external pacing left media scheduling active: deadline=%v pending=%v epoch=%v",
			island.mediaDeadline, island.mediaFramePending, island.mediaEpoch)
	}
	if island.timer != nil {
		t.Fatal("external pacing armed a media timer")
	}
}

func TestMediaPositionAnchorGenerationSessionAndRebase(t *testing.T) {
	island, clock, _ := newMediaSchedulingIsland(t)
	playing := MediaInfo{
		Title: "Track", Playing: true, Visible: true, Length: 2 * time.Minute, Rate: 1,
		CanControl: true, CanPlay: true, CanPause: true, TrackGeneration: 4,
	}
	island.SetMedia(playing, clock.now)
	island.SetPanel(PanelMedia, clock.now)
	// Advance enough for the card to fit and session to settle.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	generation, session, cardVisible, stamp := island.PositionSyncState()
	if !cardVisible || generation != 4 || stamp.After(clock.now.Add(time.Millisecond)) {
		t.Fatalf("sync state = gen %d session %d visible %v stamp %v", generation, session, cardVisible, stamp)
	}

	sampledAt := clock.now
	if !island.ApplyMediaPosition(10*time.Second, generation, session, 0, clock.now, sampledAt, clock.now) {
		t.Fatal("valid position sample rejected")
	}
	// Stale generation, visibility session and pre-anchor-start reads are
	// discarded.
	if island.ApplyMediaPosition(20*time.Second, generation+1, session, 0, clock.now, clock.now, clock.now) {
		t.Fatal("stale generation position accepted")
	}
	if island.ApplyMediaPosition(20*time.Second, generation, session+1, 0, clock.now, clock.now, clock.now) {
		t.Fatal("stale session position accepted")
	}
	anchorSnapshot := island.MediaPositionAnchor()
	if !anchorSnapshot.Known || anchorSnapshot.Position != 10*time.Second {
		t.Fatalf("anchor = %+v, want 10s", anchorSnapshot)
	}

	// Playback pause rebases using the previous playing status/rate.
	later := clock.now.Add(5 * time.Second)
	island.SetMedia(pausedCopy(playing), later)
	rebased := island.MediaPositionAnchor()
	if !rebased.Known || rebased.Position != 15*time.Second {
		t.Fatalf("rebased anchor after pause = %+v, want 15s", rebased)
	}

	// Rate change rebases using the previous rate.
	island.SetMedia(playing, later)
	if got := island.MediaPositionAnchor(); !got.Known {
		t.Fatalf("anchor missing after resume: %+v", got)
	}
	rateTwo := playing
	rateTwo.Rate = 2
	island.SetMedia(rateTwo, later.Add(2*time.Second))
	// Previous playing/rate at resume was 1x for 2 seconds, so 15s + 2s = 17s.
	if got := island.MediaPositionAnchor(); !got.Known || got.Position != 17*time.Second {
		t.Fatalf("rebased anchor after rate change = %+v, want 17s", got)
	}

	// Seeked consumes position and timestamp directly and clears scrub preview.
	if !island.ApplyMediaSeeked(generation, 40*time.Second, later.Add(3*time.Second), later.Add(3*time.Second)) {
		t.Fatal("matching Seeked rejected")
	}
	seeked := island.MediaPositionAnchor()
	if !seeked.Known || seeked.Position != 40*time.Second {
		t.Fatalf("Seeked anchor = %+v, want 40s", seeked)
	}

	// New track clears the anchor and artwork.
	island.mu.Lock()
	island.artwork = &Artwork{}
	island.mu.Unlock()
	next := playing
	next.TrackGeneration = 5
	next.Title = "Next"
	island.SetMedia(next, later.Add(4*time.Second))
	if got := island.MediaPositionAnchor(); got.Known || got.Generation != 5 {
		t.Fatalf("new track anchor = %+v, want unknown gen 5", got)
	}
	island.mu.Lock()
	art := island.artwork
	island.mu.Unlock()
	if art != nil {
		t.Fatal("new track kept previous artwork")
	}
}

func pausedCopy(media MediaInfo) MediaInfo {
	media.Playing = false
	media.Paused = true
	return media
}

func TestScrubCancellationRestoresPanelIdleOnTrackChangeSeekedAndCompletion(t *testing.T) {
	t.Run("track change during drag", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		island.onPress(64+80, 80, wl.BtnLeft, 21)
		if _, ok := island.state.NextExpiry(); ok {
			t.Fatal("scrub capture did not pause panel idle expiry")
		}
		now := time.Now()
		next := MediaInfo{
			Title: "Next", Playing: true, Visible: true, Length: 100 * time.Second,
			CanControl: true, CanPlay: true, CanPause: true, CanSeek: true, TrackGeneration: 8,
		}
		island.SetMedia(next, now)
		island.mu.Lock()
		active := island.scrub.active || island.scrub.pending
		island.mu.Unlock()
		if active {
			t.Fatal("track change kept scrub capture")
		}
		expiry, ok := island.state.NextExpiry()
		if !ok || expiry.Before(now.Add(ExpandedIdleDuration-time.Second)) {
			t.Fatalf("panel idle expiry after track change = %v (ok=%v), want ~%v", expiry, ok, now.Add(ExpandedIdleDuration))
		}
	})

	t.Run("Seeked during drag", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		island.onPress(64+80, 80, wl.BtnLeft, 22)
		now := time.Now()
		if !island.ApplyMediaSeeked(7, 30*time.Second, now, now) {
			t.Fatal("Seeked rejected during drag")
		}
		island.mu.Lock()
		active := island.scrub.active || island.scrub.pending
		island.mu.Unlock()
		if active {
			t.Fatal("Seeked kept scrub capture")
		}
		expiry, ok := island.state.NextExpiry()
		if !ok || expiry.Before(now.Add(ExpandedIdleDuration-time.Second)) {
			t.Fatalf("panel idle expiry after Seeked = %v (ok=%v), want ~%v", expiry, ok, now.Add(ExpandedIdleDuration))
		}
	})

	t.Run("seek completion during drag", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		island.onPress(64+80, 80, wl.BtnLeft, 23)
		island.mu.Lock()
		opID := island.scrub.seekOpID
		island.mu.Unlock()
		if opID == 0 {
			t.Fatal("scrub capture did not allocate a seek operation id")
		}
		now := time.Now()
		if !island.CompleteMediaSeek(7, opID, 2, 40*time.Second, true, now.Add(-time.Second), now) {
			t.Fatal("seek completion rejected during drag")
		}
		island.mu.Lock()
		active := island.scrub.active || island.scrub.pending
		island.mu.Unlock()
		if active {
			t.Fatal("seek completion kept scrub capture")
		}
		expiry, ok := island.state.NextExpiry()
		if !ok || expiry.Before(now.Add(ExpandedIdleDuration-time.Second)) {
			t.Fatalf("panel idle expiry after completion = %v (ok=%v), want ~%v", expiry, ok, now.Add(ExpandedIdleDuration))
		}
	})
}

func TestSeekOutcomeCorrelationByOpIDAndAuthoritativeSeeked(t *testing.T) {
	t.Run("unrelated completion cannot clear active drag", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		island.onPress(64+80, 80, wl.BtnLeft, 31)
		island.mu.Lock()
		activeOpID := island.scrub.seekOpID
		island.mu.Unlock()
		otherOpID := NextMediaSeekOpID()
		if otherOpID == activeOpID {
			t.Fatal("seek op ids were not unique")
		}
		now := time.Now()
		island.CompleteMediaSeek(7, otherOpID, 2, 50*time.Second, true, now.Add(-time.Second), now)
		island.mu.Lock()
		active := island.scrub.active
		keptOpID := island.scrub.seekOpID
		island.mu.Unlock()
		if !active || keptOpID != activeOpID {
			t.Fatalf("unrelated completion cleared drag: active=%v op=%d want op=%d", active, keptOpID, activeOpID)
		}
		if island.FailMediaSeek(7, otherOpID, now) {
			t.Fatal("unrelated failure matched active drag")
		}
		island.mu.Lock()
		defer island.mu.Unlock()
		if !island.scrub.active || island.scrub.seekOpID != activeOpID {
			t.Fatal("unrelated failure cleared active drag")
		}
	})

	t.Run("newer Seeked is not overwritten by completion", func(t *testing.T) {
		island, _, seeks := newScrubIsland(t)
		island.onPress(64+80, 80, wl.BtnLeft, 32)
		island.onRelease(64+80, 80, wl.BtnLeft, 32)
		if len(*seeks) != 1 {
			t.Fatalf("seeks = %+v, want one", *seeks)
		}
		opID := (*seeks)[0].seekOpID
		base := time.Now()
		dispatchAt := base
		seekedAt := base.Add(100 * time.Millisecond)
		if !island.ApplyMediaSeeked(7, 80*time.Second, seekedAt, seekedAt) {
			t.Fatal("authoritative Seeked rejected")
		}
		island.CompleteMediaSeek(7, opID, 2, 50*time.Second, true, dispatchAt, seekedAt.Add(time.Millisecond))
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 80*time.Second {
			t.Fatalf("completion overwrote authoritative Seeked anchor: %+v", anchor)
		}
	})

	t.Run("older Seeked does not block later completion", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		seekedAt := base
		dispatchAt := base.Add(100 * time.Millisecond)
		if !island.ApplyMediaSeeked(7, 80*time.Second, seekedAt, seekedAt) {
			t.Fatal("older Seeked rejected")
		}
		if !island.CompleteMediaSeek(7, NextMediaSeekOpID(), 2, 50*time.Second, true, dispatchAt, dispatchAt.Add(time.Millisecond)) {
			t.Fatal("later completion rejected")
		}
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 50*time.Second {
			t.Fatalf("later completion did not install target: %+v", anchor)
		}
	})

	t.Run("older Seeked rebased after dispatch does not block completion", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		seekedAt := base
		dispatchAt := base.Add(100 * time.Millisecond)
		rebaseAt := base.Add(200 * time.Millisecond)
		completeAt := base.Add(250 * time.Millisecond)
		if !island.ApplyMediaSeeked(7, 80*time.Second, seekedAt, seekedAt) {
			t.Fatal("older Seeked rejected")
		}
		// Playback/rate rebase advances sampledAt past dispatchAt, but the
		// authoritative Seeked signal itself predates dispatchAt.
		island.SetMedia(MediaInfo{
			Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true,
			Length: 2 * time.Minute, Rate: 1, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 7,
		}, rebaseAt)
		if !island.CompleteMediaSeek(7, NextMediaSeekOpID(), 2, 50*time.Second, true, dispatchAt, completeAt) {
			t.Fatal("later completion rejected after rebase")
		}
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 50*time.Second {
			t.Fatalf("rebased older Seeked blocked later completion: %+v", anchor)
		}
	})

	t.Run("newer Seeked rebased after dispatch still blocks stale completion", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		dispatchAt := base
		seekedAt := base.Add(100 * time.Millisecond)
		rebaseAt := base.Add(200 * time.Millisecond)
		completeAt := base.Add(250 * time.Millisecond)
		if !island.ApplyMediaSeeked(7, 80*time.Second, seekedAt, seekedAt) {
			t.Fatal("newer Seeked rejected")
		}
		island.SetMedia(MediaInfo{
			Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true,
			Length: 2 * time.Minute, Rate: 1, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 7,
		}, rebaseAt)
		island.CompleteMediaSeek(7, NextMediaSeekOpID(), 2, 50*time.Second, true, dispatchAt, completeAt)
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position < 80*time.Second || anchor.Position > 81*time.Second {
			t.Fatalf("stale completion overwrote rebased newer Seeked: %+v", anchor)
		}
	})

	t.Run("position refresh after newer Seeked preserves authoritative ordering", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		dispatchAt := base
		seekedAt := base.Add(100 * time.Millisecond)
		rebaseAt := base.Add(200 * time.Millisecond)
		refreshAt := base.Add(220 * time.Millisecond)
		completeAt := base.Add(250 * time.Millisecond)

		if !island.ApplyMediaSeeked(7, 80*time.Second, seekedAt, seekedAt) {
			t.Fatal("newer Seeked rejected")
		}
		island.SetMedia(MediaInfo{
			Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true,
			Length: 2 * time.Minute, Rate: 1, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 7,
		}, rebaseAt)
		generation, session, cardVisible, _ := island.PositionSyncState()
		if !cardVisible || generation != 7 {
			t.Fatalf("sync state gen=%d visible=%v", generation, cardVisible)
		}
		if !island.ApplyMediaPosition(80*time.Second, generation, session, 2, refreshAt, refreshAt, refreshAt) {
			t.Fatal("fresh Position refresh rejected")
		}
		island.CompleteMediaSeek(7, NextMediaSeekOpID(), 2, 50*time.Second, true, dispatchAt, completeAt)
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 80*time.Second {
			t.Fatalf("delayed completion overwrote refreshed 80s anchor after newer Seeked: %+v", anchor)
		}
	})
}

func TestMediaFramePacingSequenceAndInterveningRepaints(t *testing.T) {
	playing := MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		CanControl: true, CanPlay: true, CanPause: true,
	}
	width, height := CompactWidth, CompactHeight
	pixels := make([]byte, int(width*height*4))

	t.Run("dirty repaint before callback and intervening repaint", func(t *testing.T) {
		island, clock, invalidations := newMediaSchedulingIsland(t)
		island.SetMedia(playing, clock.now)
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		t0 := clock.now
		island.draw(pixels, width, height, width*4, 1)

		// Wayland paints dirty content (B) before invoking callback A on the
		// same tick. Callback A must not invalidate immediately; it arms one
		// deadline 30 ms from B, and callback B must not duplicate or shift it.
		clock.now = t0.Add(10 * time.Millisecond)
		island.draw(pixels, width, height, width*4, 1)
		*invalidations = 0
		island.onFrame()
		wantDeadlineB := t0.Add(10*time.Millisecond + theme.IslandEQInterval)
		island.mu.Lock()
		deadlineAfterA := island.mediaDeadline
		island.mu.Unlock()
		if *invalidations != 0 {
			t.Fatalf("callback A after dirty paint B invalidated %d times", *invalidations)
		}
		if !deadlineAfterA.Equal(wantDeadlineB) {
			t.Fatalf("deadline after callback A = %v, want %v", deadlineAfterA, wantDeadlineB)
		}

		// Callback B arrives before the 30 ms deadline and leaves it intact.
		clock.now = clock.now.Add(5 * time.Millisecond)
		island.onFrame()
		island.mu.Lock()
		deadlineB := island.mediaDeadline
		pending := island.mediaFramePending
		island.mu.Unlock()
		if pending {
			t.Fatal("callback B left media paint pending")
		}
		if *invalidations != 0 {
			t.Fatalf("callback B invalidated %d times before deadline", *invalidations)
		}
		if !deadlineB.Equal(wantDeadlineB) {
			t.Fatalf("deadline after callback B = %v, want %v", deadlineB, wantDeadlineB)
		}

		// An intervening hover/artwork repaint clears the armed deadline and
		// reschedules the timer; the old deadline must not fire an extra frame.
		clock.now = t0.Add(20 * time.Millisecond)
		island.draw(pixels, width, height, width*4, 1)
		island.mu.Lock()
		if !island.mediaDeadline.IsZero() {
			island.mu.Unlock()
			t.Fatalf("intervening paint kept armed deadline %v", island.mediaDeadline)
		}
		if island.timer != nil {
			island.mu.Unlock()
			t.Fatalf("intervening paint kept media timer at %v", island.timerDeadline)
		}
		island.mu.Unlock()
		*invalidations = 0
		clock.now = wantDeadlineB
		island.Tick(clock.now)
		if *invalidations != 0 {
			t.Fatalf("old deadline invalidated %d times before new paint callback", *invalidations)
		}

		// Callback C arms a fresh deadline based on C's paint time.
		clock.now = wantDeadlineB.Add(5 * time.Millisecond)
		island.onFrame()
		island.mu.Lock()
		deadlineC := island.mediaDeadline
		island.mu.Unlock()
		wantDeadlineC := t0.Add(20*time.Millisecond + theme.IslandEQInterval)
		if !deadlineC.Equal(wantDeadlineC) {
			t.Fatalf("deadline after callback C = %v, want %v", deadlineC, wantDeadlineC)
		}
	})

	t.Run("discarded callback on buffer release does not wedge EQ", func(t *testing.T) {
		island, clock, invalidations := newMediaSchedulingIsland(t)
		island.SetMedia(playing, clock.now)
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		t0 := clock.now
		island.draw(pixels, width, height, width*4, 1)

		// LayerSurface buffer release destroys callback A and immediately
		// paints B, so only callback B ever arrives.
		clock.now = t0.Add(10 * time.Millisecond)
		island.draw(pixels, width, height, width*4, 1)

		// Single surviving callback B arrives and must arm the 30 ms deadline.
		*invalidations = 0
		clock.now = t0.Add(25 * time.Millisecond)
		island.onFrame()
		wantDeadline := t0.Add(10*time.Millisecond + theme.IslandEQInterval)
		island.mu.Lock()
		gotDeadline := island.mediaDeadline
		pending := island.mediaFramePending
		island.mu.Unlock()
		if pending {
			t.Fatal("surviving callback B left media paint pending")
		}
		if *invalidations != 0 {
			t.Fatalf("callback B invalidated early (%d times)", *invalidations)
		}
		if !gotDeadline.Equal(wantDeadline) {
			t.Fatalf("deadline after discarded callback A + callback B = %v, want %v", gotDeadline, wantDeadline)
		}

		// Timer expiry triggers the next EQ frame.
		clock.now = wantDeadline
		island.Tick(clock.now)
		if *invalidations != 1 {
			t.Fatalf("deadline tick invalidated %d times, want 1", *invalidations)
		}

		// Repeat with an overdue surviving callback: requests one immediate
		// frame rather than wedging or bursting.
		t1 := clock.now
		island.draw(pixels, width, height, width*4, 1)
		clock.now = t1.Add(10 * time.Millisecond)
		island.draw(pixels, width, height, width*4, 1)
		*invalidations = 0
		clock.now = t1.Add(80 * time.Millisecond)
		island.onFrame()
		if *invalidations != 1 {
			t.Fatalf("overdue surviving callback invalidated %d times, want 1", *invalidations)
		}
	})
}

func TestMediaPlayPauseCapabilityMatchesPlaybackState(t *testing.T) {
	base := MediaInfo{Visible: true, CanControl: true}

	playingCanPause := base
	playingCanPause.Playing = true
	playingCanPause.CanPause = true
	if !mediaPlayPauseEnabled(playingCanPause) {
		t.Fatal("playing with CanPause should be enabled")
	}

	playingOnlyCanPlay := base
	playingOnlyCanPlay.Playing = true
	playingOnlyCanPlay.CanPlay = true
	playingOnlyCanPlay.CanPause = false
	if mediaPlayPauseEnabled(playingOnlyCanPlay) {
		t.Fatal("playing without CanPause must be disabled even when CanPlay is true")
	}

	pausedCanPlay := base
	pausedCanPlay.Paused = true
	pausedCanPlay.CanPlay = true
	if !mediaPlayPauseEnabled(pausedCanPlay) {
		t.Fatal("paused with CanPlay should be enabled")
	}

	pausedOnlyCanPause := base
	pausedOnlyCanPause.Paused = true
	pausedOnlyCanPause.CanPause = true
	pausedOnlyCanPause.CanPlay = false
	if mediaPlayPauseEnabled(pausedOnlyCanPause) {
		t.Fatal("paused without CanPlay must be disabled even when CanPause is true")
	}
}

func TestExpandedMediaHitsRequireSettledGeometryAndFits(t *testing.T) {
	faces := testFaces(t, 1)
	width, height := ExpandedWidth, ExpandedHeight
	pixels := make([]byte, int(width*height*4))
	media := MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 2 * time.Minute, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
		TrackGeneration: 3,
	}

	frame := targetFrame(ModeExpanded, testBase)
	frame.Recording = true
	frame.Media = media

	// Layout does not fit: neither transport/seek nor recorded stop may be hit.
	small := frame
	small.PillW = 200
	small.PillH = 100
	hits := Draw(pixels, width, height, width*4, 1, small, faces)
	if hits.HasTransport || hits.HasSeek || hits.HasRecording {
		t.Fatalf("unfitted expanded hits = %+v, want none", hits)
	}

	// Layout fits but target geometry is not settled yet.
	unsettled := frame
	unsettled.PillW = float64(theme.IslandMediaWidth) + 1
	unsettled.PillH = float64(theme.IslandMediaHeight) + 1
	hits = Draw(pixels, width, height, width*4, 1, unsettled, faces)
	if hits.HasTransport || hits.HasSeek || hits.HasRecording {
		t.Fatalf("pre-settled expanded hits = %+v, want none", hits)
	}

	// Settled target geometry exposes hits for actual drawn content.
	hits = Draw(pixels, width, height, width*4, 1, frame, faces)
	if !hits.HasTransport || !hits.HasSeek || !hits.HasRecording {
		t.Fatalf("settled expanded hits = %+v, want transport, seek and recording", hits)
	}
}

func TestStaleTransportAndSeekHitsIgnoredDuringOSDCoverage(t *testing.T) {
	island, counters, seeks := newScrubIsland(t)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, time.Now())
	if island.Mode() != ModeOSD || island.state.Panel() != PanelMedia {
		t.Fatalf("OSD coverage mode=%v panel=%v", island.Mode(), island.state.Panel())
	}
	// Stale painted expanded hits still exist in island.hits before next paint.
	island.onHover(156+10, 102+10, true)
	island.mu.Lock()
	hover := island.hover
	island.mu.Unlock()
	if hover != HitNone {
		t.Fatalf("hover over stale transport hit during OSD = %v, want none", hover)
	}
	island.onPress(156+10, 102+10, wl.BtnLeft, 41)
	island.onPress(64+80, 80, wl.BtnLeft, 42)
	if counters.mediaPlayPause != 0 {
		t.Fatalf("stale transport dispatched during OSD: %d", counters.mediaPlayPause)
	}
	if len(*seeks) != 0 {
		t.Fatalf("stale seek dispatched during OSD: %+v", *seeks)
	}
	island.mu.Lock()
	active := island.scrub.active || island.scrub.pending
	island.mu.Unlock()
	if active {
		t.Fatal("stale seek hit began scrub capture during OSD")
	}
}

func TestMediaPositionSubSecondFillWidthTriggersRepaint(t *testing.T) {
	island, clock, invalidations := newMediaSchedulingIsland(t)
	paused := MediaInfo{
		Title: "Track", Artist: "Artist", Paused: true, Visible: true, Length: 4 * time.Second,
		CanControl: true, CanPlay: true, CanPause: true, CanSeek: true, TrackGeneration: 5,
	}
	island.SetMedia(paused, clock.now)
	island.SetPanel(PanelMedia, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	generation, session, cardVisible, _ := island.PositionSyncState()
	if !cardVisible || generation != 5 {
		t.Fatalf("sync state gen=%d visible=%v", generation, cardVisible)
	}
	start := clock.now
	if !island.ApplyMediaPosition(100*time.Millisecond, generation, session, 0, start, start, start) {
		t.Fatal("initial position rejected")
	}
	if got := mediaTimelineFillWidth(island.faces, 1, paused.Length, 100*time.Millisecond, true); got == mediaTimelineFillWidth(island.faces, 1, paused.Length, 700*time.Millisecond, true) {
		t.Fatal("test setup did not produce a fill width change")
	}
	*invalidations = 0
	now := start.Add(100 * time.Millisecond)
	if !island.ApplyMediaPosition(700*time.Millisecond, generation, session, 0, now, now, now) {
		t.Fatal("sub-second position update rejected")
	}
	if *invalidations == 0 {
		t.Fatal("sub-second paused fill width change did not repaint")
	}
}

func TestMediaSettledPositionAndTimelineRev(t *testing.T) {
	t.Run("delayed latest outcome does not overwrite fresher same-epoch Position sample", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		paused := MediaInfo{
			Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true,
			Length: 100 * time.Second, Rate: 1, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 7,
		}
		island.SetMedia(paused, base)
		generation, session, cardVisible, _ := island.PositionSyncState()
		if !cardVisible || generation != 7 {
			t.Fatalf("sync state gen=%d visible=%v", generation, cardVisible)
		}

		// Seek 1 dispatched at base and finished at seekEpoch=2 with provisional target 40s,
		// but before CompleteMediaSeek ran, a settled Position() read at seekEpoch=2
		// observed the real player position (42s).
		revBefore := island.MediaTimelineRev()
		if !island.ApplyMediaPosition(42*time.Second, generation, session, 2, base.Add(10*time.Millisecond), base.Add(12*time.Millisecond), base.Add(15*time.Millisecond)) {
			t.Fatal("settled same-epoch Position sample rejected")
		}
		revAfterPos := island.MediaTimelineRev()
		if revAfterPos <= revBefore {
			t.Fatalf("timeline rev did not advance on ApplyMediaPosition: %d -> %d", revBefore, revAfterPos)
		}
		// Intervening playback rebase must not clear settled-position protection.
		playing := paused
		playing.Playing = true
		playing.Paused = false
		island.SetMedia(playing, base.Add(20*time.Millisecond))
		island.SetMedia(paused, base.Add(20*time.Millisecond))
		revAfterRebase := island.MediaTimelineRev()
		if revAfterRebase <= revAfterPos {
			t.Fatalf("timeline rev did not advance on playback rebase: %d -> %d", revAfterPos, revAfterRebase)
		}

		// Delayed CompleteMediaSeek for seekEpoch=2 must preserve the fresher 42s anchor.
		island.CompleteMediaSeek(generation, NextMediaSeekOpID(), 2, 40*time.Second, true, base, base.Add(30*time.Millisecond))
		anchor := island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 42*time.Second || anchor.SeekEpoch != 2 || anchor.TimelineRev != revAfterRebase {
			t.Fatalf("delayed completion overwrote fresher settled Position sample: %+v (want 42s, epoch 2, rev %d)", anchor, revAfterRebase)
		}

		// A later seek at seekEpoch=4 installs cleanly once its outcome arrives.
		if !island.CompleteMediaSeek(generation, NextMediaSeekOpID(), 4, 80*time.Second, true, base.Add(40*time.Millisecond), base.Add(theme.IslandEQInterval)) {
			t.Fatal("newer seekEpoch=4 completion rejected")
		}
		anchor = island.MediaPositionAnchor()
		if !anchor.Known || anchor.Position != 80*time.Second || anchor.SeekEpoch != 4 || anchor.TimelineRev <= revAfterRebase {
			t.Fatalf("newer completion did not install 80s anchor: %+v", anchor)
		}

		// Stale Position() read from older seekEpoch=2 is rejected behind seekEpoch=4.
		if island.ApplyMediaPosition(45*time.Second, generation, session, 2, base.Add(60*time.Millisecond), base.Add(60*time.Millisecond), base.Add(60*time.Millisecond)) {
			t.Fatal("stale lower-epoch Position read overwrote newer seekEpoch=4 anchor")
		}
	})

	t.Run("provisional completion before already-sampled same-epoch Position preserves settled read", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		paused := MediaInfo{
			Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true,
			Length: 100 * time.Second, Rate: 1, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 7,
		}
		island.SetMedia(paused, base)
		generation, session, cardVisible, _ := island.PositionSyncState()
		if !cardVisible || generation != 7 {
			t.Fatalf("sync state gen=%d visible=%v", generation, cardVisible)
		}

		// Seek 1 dispatched at t0 and completed at seekEpoch=2; a Position() read
		// started at t1 (after finishSeekDispatch, seekEpoch=2) reading 42s, but
		// CompleteMediaSeek was delivered to the UI loop FIRST at t2 > t1.
		t0 := base.Add(10 * time.Millisecond)
		t1 := base.Add(20 * time.Millisecond)
		t2 := base.Add(30 * time.Millisecond)
		t3 := base.Add(40 * time.Millisecond)

		if !island.CompleteMediaSeek(generation, NextMediaSeekOpID(), 2, 40*time.Second, true, t0, t2) {
			t.Fatal("provisional completion rejected")
		}
		if got := island.MediaPositionAnchor(); !got.Known || got.Position != 40*time.Second || got.SeekEpoch != 2 {
			t.Fatalf("provisional anchor = %+v, want 40s epoch 2", got)
		}

		// Pre-seek (epoch 0) and in-flight (epoch 1) reads are still rejected.
		if island.ApplyMediaPosition(20*time.Second, generation, session, 0, t1, t1, t3) {
			t.Fatal("pre-seek epoch 0 Position overwrote epoch 2 provisional anchor")
		}
		if island.ApplyMediaPosition(25*time.Second, generation, session, 1, t1, t1, t3) {
			t.Fatal("in-flight epoch 1 Position overwrote epoch 2 provisional anchor")
		}

		// Already-sampled settled same-epoch Position() read (startedAt t1 < t2)
		// must supersede the provisional 40s estimate with the real 42s read.
		if !island.ApplyMediaPosition(42*time.Second, generation, session, 2, t1, t1, t3) {
			t.Fatal("already-sampled same-epoch Position rejected after earlier CompleteMediaSeek")
		}
		if got := island.MediaPositionAnchor(); !got.Known || got.Position != 42*time.Second || got.SeekEpoch != 2 {
			t.Fatalf("settled anchor = %+v, want 42s epoch 2", got)
		}
	})

	t.Run("MediaTimelineRev advances on Seeked and matches MediaPositionAnchor", func(t *testing.T) {
		island, _, _ := newScrubIsland(t)
		base := time.Now()
		before := island.MediaPositionAnchor()
		if !island.ApplyMediaSeeked(7, 40*time.Second, base.Add(10*time.Millisecond), base.Add(10*time.Millisecond)) {
			t.Fatal("ApplyMediaSeeked rejected")
		}
		after := island.MediaPositionAnchor()
		if after.TimelineRev <= before.TimelineRev || after.TimelineRev != island.MediaTimelineRev() {
			t.Fatalf("timeline rev after Seeked = %d (live %d), before = %d", after.TimelineRev, island.MediaTimelineRev(), before.TimelineRev)
		}
	})
}

func TestMediaMorphPaintsContentBeforeSettling(t *testing.T) {
	faces := testFaces(t, 1)
	countInteriorDiff := func(a, b []byte, rect wl.InputRect, stride int32) int {
		diff := 0
		for y := rect.Y + 4; y < rect.Y+rect.Height-4; y++ {
			for x := rect.X + 6; x < rect.X+rect.Width-6; x++ {
				off := int(y*stride + x*4)
				if a[off] != b[off] || a[off+1] != b[off+1] || a[off+2] != b[off+2] || a[off+3] != b[off+3] {
					diff++
				}
			}
		}
		return diff
	}

	t.Run("expanded media card and Date/Info fallback paint while morphing", func(t *testing.T) {
		width, height := ExpandedWidth, ExpandedHeight
		stride := width * 4
		blank := make([]byte, int(stride*height))
		painted := make([]byte, int(stride*height))

		for _, tc := range []struct {
			name    string
			visible bool
			pillW   float64
			pillH   float64
		}{
			{"active media mid-morph", true, 260, 110},
			{"active media near-settled", true, 350, 147},
			{"date info fallback mid-morph", false, 260, 110},
		} {
			t.Run(tc.name, func(t *testing.T) {
				frame := targetFrame(ModeExpanded, testBase)
				frame.PillW = tc.pillW
				frame.PillH = tc.pillH
				frame.PillRadius = ExpandedPillRadius
				if tc.visible {
					frame.Media = MediaInfo{
						Title: "Midnight City", Artist: "M83", Album: "Hurry Up",
						Playing: true, Visible: true, Length: 4 * time.Minute,
						CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
						TrackGeneration: 1,
					}
					frame.MediaPosKnown = true
					frame.MediaPosition = time.Minute
				}
				// Paint bare pill shell (nil faces skips content) as baseline.
				Draw(blank, width, height, stride, 1, frame, nil)
				hits := Draw(painted, width, height, stride, 1, frame, faces)
				if hits.HasTransport || hits.HasSeek || hits.HasRecording {
					t.Fatalf("unsettled hits = %+v, want none until settled", hits)
				}
				pill := pillPhysicalRect(frame.PillW, frame.PillH, width, height, 1)
				if diff := countInteriorDiff(blank, painted, pill, stride); diff == 0 {
					t.Fatalf("%s drew an empty expanded canvas at %.0fx%.0f", tc.name, tc.pillW, tc.pillH)
				}
			})
		}
	})

	t.Run("compact media paints artwork and title while widening", func(t *testing.T) {
		width, height := CompactWidth, CompactHeight
		stride := width * 4
		blank := make([]byte, int(stride*height))
		painted := make([]byte, int(stride*height))

		frame := targetFrame(ModeMedia, testBase)
		frame.PillW = 150
		frame.PillH = CompactPillHeight
		frame.PillRadius = CompactPillRadius
		frame.Media = MediaInfo{Title: "Midnight City", Artist: "M83", Playing: true, Visible: true}

		Draw(blank, width, height, stride, 1, frame, nil)
		Draw(painted, width, height, stride, 1, frame, faces)
		pill := pillPhysicalRect(frame.PillW, frame.PillH, width, height, 1)
		if diff := countInteriorDiff(blank, painted, pill, stride); diff == 0 {
			t.Fatalf("compact media drew an empty pill at %.0fx%.0f", frame.PillW, frame.PillH)
		}
	})
}

func TestEQSamplerAndWarmedMediaDrawZeroAllocations(t *testing.T) {
	elapsed := 3 * time.Second
	allocs := testing.AllocsPerRun(200, func() {
		_ = eqHeights(elapsed, false, true)
		_ = eqHeights(elapsed, true, true)
		elapsed += time.Duration(theme.IslandEQInterval)
	})
	if allocs != 0 {
		t.Fatalf("eqHeights allocations = %v, want 0", allocs)
	}

	faces := testFaces(t, 1)
	// Warm the single-entry presentation text cache and then verify steady
	// state draws allocate nothing.
	compactFrame := targetFrame(ModeMedia, testBase)
	compactFrame.Media = MediaInfo{
		Title: "Island feasibility benchmark track title", Artist: "Artist", Album: "Album",
		Playing: true, Visible: true, TrackGeneration: 1,
	}
	compactFrame.Artwork = nil
	compactFrame.EQElapsed = time.Second
	compactPixels := make([]byte, int(CompactWidth*CompactHeight*4))
	compactAllocs := testing.AllocsPerRun(20, func() {
		benchSinkHits = Draw(compactPixels, CompactWidth, CompactHeight, CompactWidth*4, 1, compactFrame, faces)
	})
	if compactAllocs != 0 {
		t.Fatalf("warmed compact media Draw allocations = %v, want 0", compactAllocs)
	}

	expandedFrame := targetFrame(ModeExpanded, testBase)
	expandedFrame.Media = MediaInfo{
		Title: "Island feasibility benchmark track title", Artist: "OBAR Systems", Album: "Bench",
		Playing: true, Visible: true, Length: 5 * time.Minute,
		CanControl: true, CanPlay: true, CanPause: true, CanGoNext: true, CanGoPrevious: true, CanSeek: true,
		TrackGeneration: 1,
	}
	expandedFrame.MediaPosKnown = true
	expandedFrame.MediaPosition = 93 * time.Second
	expandedFrame.EQElapsed = time.Second
	expandedPixels := make([]byte, int(ExpandedWidth*ExpandedHeight*4))
	expandedAllocs := testing.AllocsPerRun(10, func() {
		benchSinkHits = Draw(expandedPixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1, expandedFrame, faces)
	})
	if expandedAllocs != 0 {
		t.Fatalf("warmed expanded media Draw allocations = %v, want 0", expandedAllocs)
	}

	// Artist-only tracks exercise the fallback label cleanup path; prepared
	// title state must keep both compact and expanded frames allocation-free.
	artistOnly := MediaInfo{
		Title: "", Artist: " Brad Sucks , , nero remix ", Album: "",
		Playing: true, Visible: true, TrackGeneration: 2,
	}
	artistCompact := targetFrame(ModeMedia, testBase)
	artistCompact.Media = artistOnly
	artistCompact.EQElapsed = time.Second
	artistCompactAllocs := testing.AllocsPerRun(20, func() {
		benchSinkHits = Draw(compactPixels, CompactWidth, CompactHeight, CompactWidth*4, 1, artistCompact, faces)
	})
	if artistCompactAllocs != 0 {
		t.Fatalf("artist-only compact media Draw allocations = %v, want 0", artistCompactAllocs)
	}
	artistExpanded := targetFrame(ModeExpanded, testBase)
	artistExpanded.Media = artistOnly
	artistExpanded.Media.Length = 5 * time.Minute
	artistExpanded.MediaPosKnown = true
	artistExpanded.MediaPosition = 93 * time.Second
	artistExpanded.EQElapsed = time.Second
	artistExpandedAllocs := testing.AllocsPerRun(10, func() {
		benchSinkHits = Draw(expandedPixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1, artistExpanded, faces)
	})
	if artistExpandedAllocs != 0 {
		t.Fatalf("artist-only expanded media Draw allocations = %v, want 0", artistExpandedAllocs)
	}
}

func TestPrepareMediaTextSetsTitleEmptyFlag(t *testing.T) {
	faces := testFaces(t, 1)

	var cache mediaTextCache
	emptyCompact := targetFrame(ModeMedia, testBase)
	emptyCompact.Media = MediaInfo{Playing: true, Visible: true, TrackGeneration: 1}
	prepareMediaFrameText(&cache, faces, &emptyCompact, CompactWidth, 1)
	if !emptyCompact.PreparedTitleEmpty || emptyCompact.PreparedCompactTitle != "No media" {
		t.Fatalf("empty compact prepared = (empty=%v, title=%q), want (true, %q)",
			emptyCompact.PreparedTitleEmpty, emptyCompact.PreparedCompactTitle, "No media")
	}

	emptyExpanded := targetFrame(ModeExpanded, testBase)
	emptyExpanded.Media = MediaInfo{Playing: true, Visible: true, TrackGeneration: 1}
	prepareMediaFrameText(&cache, faces, &emptyExpanded, ExpandedWidth, 1)
	if !emptyExpanded.PreparedTitleEmpty || emptyExpanded.PreparedCardTitle != "No media" {
		t.Fatalf("empty expanded prepared = (empty=%v, title=%q), want (true, %q)",
			emptyExpanded.PreparedTitleEmpty, emptyExpanded.PreparedCardTitle, "No media")
	}

	artistCompact := targetFrame(ModeMedia, testBase)
	artistCompact.Media = MediaInfo{Artist: "Brad Sucks", Playing: true, Visible: true, TrackGeneration: 2}
	prepareMediaFrameText(&cache, faces, &artistCompact, CompactWidth, 1)
	if artistCompact.PreparedTitleEmpty || artistCompact.PreparedCompactTitle != "Brad Sucks" {
		t.Fatalf("artist compact prepared = (empty=%v, title=%q), want (false, %q)",
			artistCompact.PreparedTitleEmpty, artistCompact.PreparedCompactTitle, "Brad Sucks")
	}
}
