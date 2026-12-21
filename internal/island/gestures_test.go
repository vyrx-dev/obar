package island

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func newSwipeIsland(t *testing.T, media MediaInfo) (*Island, *fakeClock, *gestureCounters) {
	t.Helper()
	island, counters := newGestureIsland(t, PanelMaskAll)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	if media.Visible {
		island.SetMedia(media, clock.now)
		island.Advance(clock.now.Add(MorphDuration))
	} else {
		island.SetMedia(MediaInfo{}, clock.now)
		island.Advance(clock.now.Add(MorphDuration))
	}
	island.hits.Mode = island.Mode()
	island.hits.Panel = PanelNone
	island.hits.HasRecording = false
	return island, clock, counters
}

func playingMedia(generation uint64) MediaInfo {
	return MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, TrackGeneration: generation,
		CanControl: true, CanPlay: true, CanPause: true,
	}
}

func swipePill(island *Island, dx, dy int32) {
	island.onPress(50, 50, wl.BtnLeft, 1)
	island.onMotion(50+dx, 50+dy, 1)
	island.onRelease(50+dx, 50+dy, wl.BtnLeft, 1)
}

func TestCompactSwipeRecognitionMatrix(t *testing.T) {
	t.Run("click zero movement expands media", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelNone {
			t.Fatal("press expanded before release")
		}
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelMedia {
			t.Fatalf("click release panel = %v, want media", island.Panel())
		}
	})

	for _, tc := range []struct {
		name string
		dx   int32
		dy   int32
	}{
		{"movement 6 px is ordinary click", 6, 0},
		{"movement 7 px consumed", 7, 0},
		{"movement 21 px consumed", 21, 0},
		{"vertical movement consumed", 0, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			island, _, _ := newSwipeIsland(t, playingMedia(7))
			swipePill(island, tc.dx, tc.dy)
			wantPanel := PanelNone
			if tc.dx == 6 && tc.dy == 0 {
				wantPanel = PanelMedia
			}
			if island.Panel() != wantPanel {
				t.Fatalf("panel = %v, want %v; mode=%v", island.Panel(), wantPanel, island.Mode())
			}
			if tc.dx != 6 && island.Mode() != ModeMedia {
				t.Fatalf("non-click drag changed mode to %v", island.Mode())
			}
		})
	}

	t.Run("right 22 vertical 0 prefers clock", func(t *testing.T) {
		island, clock, _ := newSwipeIsland(t, playingMedia(7))
		swipePill(island, 22, 0)
		if island.Mode() != ModeClock {
			t.Fatalf("mode = %v, want clock", island.Mode())
		}
		if island.Panel() != PanelNone {
			t.Fatalf("swipe opened panel %v", island.Panel())
		}
		// Preference persists while playback is unchanged.
		clock.now = clock.now.Add(time.Hour)
		island.Tick(clock.now)
		if island.Mode() != ModeClock {
			t.Fatalf("clock preference expired to mode %v", island.Mode())
		}
		// Left swipe restores Media.
		island.hits.Mode = ModeClock
		swipePill(island, -22, 0)
		if island.Mode() != ModeMedia {
			t.Fatalf("restore swipe mode = %v, want media", island.Mode())
		}
	})

	t.Run("right 22 vertical 11 accepted", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		swipePill(island, 22, 11)
		if island.Mode() != ModeClock {
			t.Fatalf("mode = %v, want clock", island.Mode())
		}
	})

	t.Run("right 24 vertical 12 accepted at boundary", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		swipePill(island, 24, 12)
		if island.Mode() != ModeClock || island.Panel() != PanelNone {
			t.Fatalf("boundary swipe mode=%v panel=%v, want clock", island.Mode(), island.Panel())
		}
	})

	for _, tc := range []struct {
		name string
		dx   int32
		dy   int32
	}{
		{"right 22 vertical 12 fails dominance and is consumed", 22, 12},
		{"vertical 13 with 30 horizontal rejected", 30, 13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			island, _, _ := newSwipeIsland(t, playingMedia(7))
			swipePill(island, tc.dx, tc.dy)
			if island.Mode() != ModeMedia || island.Panel() != PanelNone {
				t.Fatalf("rejected drag mode=%v panel=%v", island.Mode(), island.Panel())
			}
		})
	}

	t.Run("vertical first then horizontal stays rejected", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		island.onMotion(50, 58, 1)
		island.onMotion(72, 58, 1)
		island.onRelease(72, 58, wl.BtnLeft, 1)
		if island.Mode() != ModeMedia || island.Panel() != PanelNone {
			t.Fatalf("vertical-first drag mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})

	t.Run("swipe returning to origin is consumed without expansion", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		island.onMotion(75, 50, 1)
		island.onMotion(50, 50, 1)
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Mode() != ModeMedia || island.Panel() != PanelNone {
			t.Fatalf("returning drag mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})

	t.Run("wrong-direction drag consumes without change", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		swipePill(island, -22, 0)
		if island.Mode() != ModeMedia || island.Panel() != PanelNone {
			t.Fatalf("left drag from media mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})

	t.Run("left swipe paused player remains clock", func(t *testing.T) {
		paused := playingMedia(7)
		paused.Playing = false
		paused.Paused = true
		island, _, _ := newSwipeIsland(t, paused)
		if island.Mode() != ModeClock {
			t.Fatalf("paused mode = %v, want clock", island.Mode())
		}
		swipePill(island, -22, 0)
		if island.Mode() != ModeClock || island.Panel() != PanelNone {
			t.Fatalf("paused left swipe mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})

	t.Run("left swipe no player remains clock", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, MediaInfo{})
		swipePill(island, -22, 0)
		if island.Mode() != ModeClock || island.Panel() != PanelNone {
			t.Fatalf("no-player left swipe mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})

	t.Run("cancel and mismatched release", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		island.onCancel(1)
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelNone || island.Mode() != ModeMedia {
			t.Fatal("cancelled gesture still expanded")
		}
		island.onPress(50, 50, wl.BtnLeft, 2)
		island.onRelease(50, 50, wl.BtnLeft, 99)
		if island.Panel() != PanelNone {
			t.Fatal("mismatched pressID release expanded")
		}
	})

	t.Run("OSD interrupts capture", func(t *testing.T) {
		island, clock, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, clock.now)
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelNone || island.Mode() != ModeOSD {
			t.Fatalf("OSD-interrupted gesture panel=%v mode=%v", island.Panel(), island.Mode())
		}
		island.mu.Lock()
		active := island.gesture.active
		island.mu.Unlock()
		if active {
			t.Fatal("OSD coverage left gesture active")
		}
	})

	t.Run("track change interrupts capture", func(t *testing.T) {
		island, clock, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		next := playingMedia(8)
		next.Title = "Next"
		island.SetMedia(next, clock.now.Add(10*time.Millisecond))
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelNone {
			t.Fatal("track-change-interrupted gesture expanded")
		}
	})

	t.Run("middle click cancels capture and opens wallpaper", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.onPress(50, 50, wl.BtnLeft, 1)
		island.onPress(50, 50, wl.BtnMiddle, 2)
		if island.Panel() != PanelWallpaper {
			t.Fatalf("middle click panel = %v, want wallpaper", island.Panel())
		}
		island.onRelease(50, 50, wl.BtnLeft, 1)
		if island.Panel() != PanelWallpaper {
			t.Fatalf("stale left release closed wallpaper: %v", island.Panel())
		}
	})

	t.Run("horizontal scroll on compact does nothing", func(t *testing.T) {
		island, _, _ := newSwipeIsland(t, playingMedia(7))
		island.hits.WallpaperMode = false
		island.onHorizontalScroll(50, 50, 1)
		if island.Mode() != ModeMedia || island.Panel() != PanelNone {
			t.Fatalf("compact horizontal scroll mode=%v panel=%v", island.Mode(), island.Panel())
		}
	})
}

func TestClockPreferenceLifetimePriorityAndInteractionGuards(t *testing.T) {
	state := NewState()
	base := testBase
	playing := playingMedia(7)
	state.Tick(base)
	state.SetMedia(playing, base)
	if state.Mode != ModeMedia {
		t.Fatalf("playing mode = %v, want media", state.Mode)
	}
	if !state.PreferClock(base) || state.Mode != ModeClock {
		t.Fatal("PreferClock did not show clock")
	}
	if state.PreferClock(base.Add(time.Second)) {
		t.Fatal("repeated PreferClock reported a transition")
	}
	// Unchanged metadata, title correction, rate and capability-only changes
	// keep the preference.
	same := playing
	same.Title = "Corrected Title"
	same.Rate = 1.5
	same.CanSeek = true
	state.SetMedia(same, base.Add(2*time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("metadata-only update restored mode %v", state.Mode)
	}
	// Workspace pulse temporarily overrides and returns to the preferred clock.
	state.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true, Active: true}}, base.Add(3*time.Second))
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
	}, base.Add(3*time.Second+100*time.Millisecond))
	if state.Mode != ModeWorkspace {
		t.Fatalf("workspace pulse mode = %v", state.Mode)
	}
	if got := state.Tick(base.Add(3*time.Second + 100*time.Millisecond + WorkspacePulseDuration)); got != ModeClock {
		t.Fatalf("after workspace pulse mode = %v, want preferred clock", got)
	}
	// OSD temporarily overrides.
	state.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, base.Add(6*time.Second))
	if state.Mode != ModeOSD {
		t.Fatalf("OSD mode = %v", state.Mode)
	}
	if got := state.Tick(base.Add(6*time.Second + OSDHoldDuration)); got != ModeClock {
		t.Fatalf("after OSD mode = %v, want clock", got)
	}
	// Open and close Media without playback interaction preserves preference.
	state.SetPanel(PanelMedia, base.Add(9*time.Second))
	if state.Mode != ModeExpanded || state.Panel() != PanelMedia {
		t.Fatalf("open panel mode=%v panel=%v", state.Mode, state.Panel())
	}
	state.SetPanel(PanelNone, base.Add(10*time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("closing media restored mode %v", state.Mode)
	}
	// Delayed/stale interaction timestamps cannot clear a newer preference.
	prefAt := base
	if state.MediaInteractedAt(7, prefAt.Add(-time.Millisecond), prefAt.Add(time.Second)) {
		t.Fatal("stale interaction cleared preference")
	}
	if state.Mode != ModeClock {
		t.Fatalf("stale interaction changed mode %v", state.Mode)
	}
	if !state.MediaInteractedAt(7, prefAt.Add(time.Millisecond), prefAt.Add(2*time.Second)) {
		t.Fatal("fresh matching interaction did not clear preference")
	}
	if state.Mode != ModeMedia {
		t.Fatalf("after interaction mode = %v, want media", state.Mode)
	}

	// Pause/resume clears the preference with no Clock->Media->Clock flash.
	if !state.PreferClock(base.Add(20 * time.Second)) {
		t.Fatal("PreferClock failed before pause")
	}
	paused := playing
	paused.Playing = false
	paused.Paused = true
	state.SetMedia(paused, base.Add(21*time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("paused mode = %v, want clock", state.Mode)
	}
	if state.PreferClock(base.Add(22 * time.Second)) {
		t.Fatal("PreferClock succeeded for paused media")
	}
	resumed := playing
	state.SetMedia(resumed, base.Add(23*time.Second))
	if state.Mode != ModeMedia {
		t.Fatalf("resumed mode = %v, want media (preference must clear on playback change)", state.Mode)
	}
	// Track generation change clears preference.
	if !state.PreferClock(base.Add(24 * time.Second)) {
		t.Fatal("PreferClock failed before track change")
	}
	next := playing
	next.TrackGeneration = 8
	state.SetMedia(next, base.Add(25*time.Second))
	if state.Mode != ModeMedia {
		t.Fatalf("track change mode = %v, want media", state.Mode)
	}
	// Player disappearance clears preference and falls back to clock.
	if !state.PreferClock(base.Add(26 * time.Second)) {
		t.Fatal("PreferClock failed before player loss")
	}
	state.SetMedia(MediaInfo{}, base.Add(27*time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("player loss mode = %v, want clock", state.Mode)
	}
	state.SetMedia(playing, base.Add(28*time.Second))
	if state.Mode != ModeMedia {
		t.Fatalf("player return mode = %v, want media", state.Mode)
	}
	// MediaInteracted clears even behind a higher-priority hold.
	if !state.PreferClock(base.Add(29 * time.Second)) {
		t.Fatal("PreferClock failed before held interaction")
	}
	state.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, base.Add(30*time.Second))
	if state.MediaInteracted(base.Add(30*time.Second + time.Millisecond)) {
		t.Fatal("interaction behind an active OSD reported a visible mode change")
	}
	if got := state.Tick(base.Add(30*time.Second + OSDHoldDuration)); got != ModeMedia {
		t.Fatalf("after held interaction reveal mode = %v, want media", got)
	}
}

func TestIslandInteractionAndAuthoritativeSeekedClearPreference(t *testing.T) {
	island, clock, _ := newSwipeIsland(t, playingMedia(7))
	swipePill(island, 22, 0)
	if island.Mode() != ModeClock {
		t.Fatalf("mode = %v, want clock", island.Mode())
	}
	prefAt := clock.now
	clock.now = clock.now.Add(time.Second)
	if island.ApplyMediaInteraction(MediaInteractionPlayPause, 7, clock.now, clock.now) {
		t.Fatal("play/pause interaction cleared preference immediately")
	}
	if island.Mode() != ModeClock {
		t.Fatalf("play/pause interaction mode = %v, want clock", island.Mode())
	}
	if island.ApplyMediaInteraction(MediaInteractionNext, 7, prefAt.Add(-time.Millisecond), clock.now) {
		t.Fatal("stale interaction cleared preference")
	}
	if island.ApplyMediaInteraction(MediaInteractionNext, 6, prefAt.Add(time.Millisecond), clock.now) {
		t.Fatal("mismatched generation interaction cleared preference")
	}
	if !island.ApplyMediaInteraction(MediaInteractionNext, 7, prefAt.Add(time.Millisecond), clock.now.Add(10*time.Millisecond)) {
		t.Fatal("fresh matching interaction did not clear preference")
	}
	if island.Mode() != ModeMedia {
		t.Fatalf("after interaction mode = %v, want media", island.Mode())
	}

	// ApplyMediaSeeked fresh authoritative signal clears a preference.
	clock.now = clock.now.Add(time.Second)
	island.Advance(clock.now.Add(MorphDuration))
	island.hits.Mode = island.Mode()
	swipePill(island, 22, 0)
	if island.Mode() != ModeClock {
		t.Fatalf("second preference mode = %v", island.Mode())
	}
	prefAt = clock.now
	clock.now = clock.now.Add(time.Second)
	if !island.ApplyMediaSeeked(7, 20*time.Second, prefAt.Add(500*time.Millisecond), clock.now) {
		t.Fatal("fresh authoritative Seeked rejected")
	}
	if island.Mode() != ModeMedia {
		t.Fatalf("fresh Seeked did not restore media: mode=%v", island.Mode())
	}
	// Stale/duplicate Seeked timestamp does not clear a newer preference.
	clock.now = clock.now.Add(time.Second)
	island.Advance(clock.now.Add(MorphDuration))
	island.hits.Mode = island.Mode()
	swipePill(island, 22, 0)
	if island.Mode() != ModeClock {
		t.Fatal("third preference failed")
	}
	clock.now = clock.now.Add(time.Second)
	island.ApplyMediaSeeked(7, 25*time.Second, prefAt.Add(500*time.Millisecond), clock.now)
	if island.Mode() != ModeClock {
		t.Fatalf("duplicate Seeked cleared preference: mode=%v", island.Mode())
	}
	_ = theme.IslandSwipeDistance
}
