package island

import (
	"fmt"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func playingTimerTestMedia() MediaInfo {
	return MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		TrackGeneration: 7,
	}
}

func compactTimerFrame(phase TimerPhase, remaining time.Duration, done, recording bool) Frame {
	status := CompactStatus{Recording: recording}
	target := targetPillForPanelStatus(ModeTimer, PanelNone, 0, status, 0)
	frame := Frame{
		Mode:       ModeTimer,
		Now:        testBase,
		Recording:  recording,
		Timer:      TimerInfo{Phase: phase, Remaining: remaining, Total: remaining},
		TimerDone:  done,
		PillW:      target.w,
		PillH:      target.h,
		PillRadius: target.r,
	}
	if recording {
		frame.RecordingPID = 42
		frame.RecordingStartTicks = 99
	}
	return frame
}

func timerPanelFrame(phase TimerPhase, remaining time.Duration, done bool) Frame {
	target := targetPillForPanel(ModeExpanded, PanelTimer, 0, false, 0)
	return Frame{
		Mode:       ModeExpanded,
		Panel:      PanelTimer,
		Now:        testBase,
		Timer:      TimerInfo{Phase: phase, Remaining: remaining, Total: remaining},
		TimerDone:  done,
		PillW:      target.w,
		PillH:      target.h,
		PillRadius: target.r,
	}
}

func preparedTimerText(t *testing.T, faces *render.FaceSet, frame Frame, width, scale int32) (string, bool) {
	t.Helper()
	var cache mediaTextCache
	prepareMediaFrameText(&cache, faces, &frame, width, scale)
	return string(frame.PreparedTimerTextBuf[:frame.PreparedTimerTextLen]), frame.PreparedTimerPauseBars
}

func TestTimerHorizontalSwipeAdjacentMatrixNoWrapAndStaleHits(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	island.faces = testFaces(t, 1)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))

	draw := func() {
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	}
	center := func() (int32, int32) {
		return island.hits.Pill.X + island.hits.Pill.Width/2,
			island.hits.Pill.Y + island.hits.Pill.Height/2
	}

	// Playback media is eligible and rests on Media.
	if !island.SetMedia(playingTimerTestMedia(), clock.now) {
		t.Fatal("media setup did not change state")
	}
	draw()
	if island.Mode() != ModeMedia || island.hits.Mode != ModeMedia || island.hits.Panel != PanelNone {
		t.Fatalf("media setup mode=%v hits=%v/%v", island.Mode(), island.hits.Mode, island.hits.Panel)
	}
	cx, cy := center()
	// Negative X from Media stays.
	island.onHorizontalScroll(cx, cy, -1, true)
	if island.Mode() != ModeMedia {
		t.Fatalf("Media negative X changed mode to %v, want stay Media", island.Mode())
	}
	// Positive X from Media moves one adjacent step to Clock.
	island.onHorizontalScroll(cx, cy, 1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("Media positive X mode=%v, want Clock", island.Mode())
	}
	draw()

	// Painted hit mismatch is ignored.
	island.hits.Mode = ModeMedia
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, 1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("stale painted mode changed to %v", island.Mode())
	}
	draw()
	island.hits.Panel = PanelMedia
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, 1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("stale painted panel changed to %v", island.Mode())
	}
	draw()

	// Negative X from Clock returns to eligible playing Media.
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, -1, true)
	if island.Mode() != ModeMedia {
		t.Fatalf("Clock negative X mode=%v, want Media", island.Mode())
	}
	draw()
	// Positive X returns to Clock, then positive X advances to Timer.
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, 1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("Media->Clock mode=%v", island.Mode())
	}
	draw()
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, 1, true)
	if island.Mode() != ModeTimer {
		t.Fatalf("Clock positive X mode=%v, want Timer", island.Mode())
	}
	draw()
	// Positive X from Timer stays; negative X returns to Clock.
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, 2, true)
	if island.Mode() != ModeTimer {
		t.Fatalf("Timer positive X changed mode to %v", island.Mode())
	}
	island.onHorizontalScroll(cx, cy, -2, true)
	if island.Mode() != ModeClock {
		t.Fatalf("Timer negative X mode=%v, want Clock", island.Mode())
	}
	draw()

	// Non-first tails, outside points, and stale coordinates do nothing.
	cx, cy = center()
	island.hits.Mode = ModeClock
	island.onHorizontalScroll(cx, cy, 1, false)
	island.onHorizontalScroll(0, 0, 1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("tail/outside flick changed mode to %v", island.Mode())
	}

	// Clock negative X with ineligible media stays on Clock.
	paused := playingTimerTestMedia()
	paused.Playing = false
	island.SetMedia(paused, clock.now)
	draw()
	cx, cy = center()
	island.onHorizontalScroll(cx, cy, -1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("Clock negative X with ineligible media mode=%v, want Clock", island.Mode())
	}
	if counters.workspace != 0 || counters.volume != 0 || counters.wallpaper != 0 || counters.stop != 0 {
		t.Fatalf("horizontal timer scroll leaked callbacks: %+v", counters)
	}
}

func TestTimerPriorityOwnershipAndClearing(t *testing.T) {
	state := NewState()
	base := testBase
	state.Tick(base)
	if accepted, changed := state.SelectCompact(ModeTimer, base); !accepted || !changed || state.Mode != ModeTimer {
		t.Fatalf("select Timer accepted=%v changed=%v mode=%v", accepted, changed, state.Mode)
	}
	media := playingTimerTestMedia()
	state.SetMedia(media, base)
	if state.Mode != ModeTimer {
		t.Fatalf("timer selection lost to playing media: %v", state.Mode)
	}
	// Playback/track changes and recording never clear the Timer selection.
	state.SetMedia(MediaInfo{}, base.Add(10*time.Millisecond))
	state.SetMedia(media, base.Add(20*time.Millisecond))
	state.SetRecording(RecordingState{Active: true, PID: 7, StartTicks: 8}, base.Add(30*time.Millisecond))
	state.SetRecording(RecordingState{}, base.Add(40*time.Millisecond))
	if state.Mode != ModeTimer || !state.TimerSelected() {
		t.Fatalf("playback/recording cleared Timer: mode=%v selected=%v", state.Mode, state.TimerSelected())
	}
	// Delayed transport/seek outcomes only clear Clock preference.
	if state.MediaInteractedAt(media.TrackGeneration, base.Add(50*time.Millisecond), base.Add(60*time.Millisecond)) {
		t.Fatal("MediaInteractedAt reported mode change while Timer selected")
	}
	if state.Mode != ModeTimer || !state.TimerSelected() {
		t.Fatal("MediaInteractedAt cleared Timer")
	}
	// Workspace pulse sits above explicit Timer and expires back to Timer.
	state.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true, Active: true}}, base)
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
	}, base.Add(100*time.Millisecond))
	if state.Mode != ModeWorkspace {
		t.Fatalf("workspace did not cover Timer: %v", state.Mode)
	}
	if got := state.Tick(base.Add(100*time.Millisecond + WorkspacePulseDuration)); got != ModeTimer {
		t.Fatalf("workspace expiry mode=%v, want Timer", got)
	}
	// Panel sits above Timer; OSD above panel; both preserve selection.
	state.SetPanel(PanelMedia, base.Add(2*time.Second))
	if state.Mode != ModeExpanded {
		t.Fatalf("panel did not cover Timer: %v", state.Mode)
	}
	state.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, base.Add(2*time.Second+100*time.Millisecond))
	if state.Mode != ModeOSD {
		t.Fatalf("OSD did not cover panel: %v", state.Mode)
	}
	if got := state.Tick(base.Add(2*time.Second + 100*time.Millisecond + OSDHoldDuration)); got != ModeExpanded {
		t.Fatalf("OSD expiry mode=%v, want Expanded", got)
	}
	state.SetPanel(PanelNone, base.Add(3*time.Second))
	if state.Mode != ModeTimer {
		t.Fatalf("panel close mode=%v, want Timer", state.Mode)
	}
	// Explicit Clock clears Timer even when media is eligible.
	if accepted, changed := state.SelectCompact(ModeClock, base.Add(4*time.Second)); !accepted || !changed || state.Mode != ModeClock {
		t.Fatalf("explicit Clock accepted=%v changed=%v mode=%v", accepted, changed, state.Mode)
	}
	if state.TimerSelected() {
		t.Fatal("explicit Clock did not clear Timer selection")
	}
	// Re-select Timer, then rejected Media selection leaves Timer intact.
	state.SelectCompact(ModeTimer, base.Add(5*time.Second))
	paused := media
	paused.Paused = true
	state.SetMedia(paused, base.Add(5*time.Second))
	if accepted, _ := state.SelectCompact(ModeMedia, base.Add(5*time.Second)); accepted {
		t.Fatal("ineligible Media selection accepted")
	}
	if state.Mode != ModeTimer || !state.TimerSelected() {
		t.Fatalf("rejected Media cleared Timer: mode=%v selected=%v", state.Mode, state.TimerSelected())
	}
	// Accepted Media selection clears Timer and switches immediately.
	state.SetMedia(media, base.Add(6*time.Second))
	if accepted, changed := state.SelectCompact(ModeMedia, base.Add(6*time.Second)); !accepted || !changed || state.Mode != ModeMedia {
		t.Fatalf("accepted Media selection accepted=%v changed=%v mode=%v", accepted, changed, state.Mode)
	}
	if state.TimerSelected() {
		t.Fatal("accepted Media did not clear Timer selection")
	}
}

func TestTimerIslandOwnershipUnderDelayedMediaAndRecording(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = PanelMaskAll
	now := testBase
	if !island.SelectCompactMode(ModeTimer, now) {
		t.Fatal("SelectCompactMode(Timer) rejected")
	}
	media := playingTimerTestMedia()
	island.SetMedia(media, now)
	if island.Mode() != ModeTimer {
		t.Fatalf("playing media changed Timer mode to %v", island.Mode())
	}
	now = now.Add(time.Second)
	island.ApplyMediaInteraction(media.TrackGeneration, now.Add(-time.Second), now)
	island.ApplyMediaSeeked(media.TrackGeneration, 20*time.Second, now, now)
	island.CompleteMediaSeek(media.TrackGeneration, 1, 1, 30*time.Second, true, now, now)
	island.ApplyMediaPosition(35*time.Second, media.TrackGeneration, 0, 0, now, now, now)
	island.SetRecording(RecordingState{Active: true, PID: 42, StartTicks: 99}, now)
	if island.Mode() != ModeTimer || !island.state.TimerSelected() {
		t.Fatalf("delayed media/recording cleared Timer: mode=%v selected=%v", island.Mode(), island.state.TimerSelected())
	}
	island.SelectCompactMode(ModeClock, now.Add(time.Second))
	if island.Mode() != ModeClock || island.state.TimerSelected() {
		t.Fatalf("explicit Clock mode=%v selected=%v", island.Mode(), island.state.TimerSelected())
	}
	island.SelectCompactMode(ModeTimer, now.Add(2*time.Second))
	island.SelectCompactMode(ModeMedia, now.Add(3*time.Second))
	if island.Mode() != ModeMedia || island.state.TimerSelected() {
		t.Fatalf("accepted Media mode=%v selected=%v", island.Mode(), island.state.TimerSelected())
	}
}

func brightPixelsInRect(pixels []byte, width, height int32, minX, minY, maxX, maxY int32) (count int, bbox [4]int32) {
	bbox = [4]int32{width, height, -1, -1}
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > width {
		maxX = width
	}
	if maxY > height {
		maxY = height
	}
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			off := int(y*width*4 + x*4)
			b, g, r := int(pixels[off]), int(pixels[off+1]), int(pixels[off+2])
			if (b+g+r)/3 < 100 {
				continue
			}
			count++
			if x < bbox[0] {
				bbox[0] = x
			}
			if y < bbox[1] {
				bbox[1] = y
			}
			if x > bbox[2] {
				bbox[2] = x
			}
			if y > bbox[3] {
				bbox[3] = y
			}
		}
	}
	return count, bbox
}

func pixelBGRA(pixels []byte, width, x, y int32) [4]uint8 {
	off := int(y*width*4 + x*4)
	return [4]uint8{pixels[off], pixels[off+1], pixels[off+2], pixels[off+3]}
}

func TestCompactTimerRenderingTextAndClipping(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		faces := testFaces(t, scale)
		width, height := CompactWidth*scale, CompactHeight*scale
		stride := width * 4
		pixels := make([]byte, int(stride*height))

		cases := []struct {
			name      string
			phase     TimerPhase
			remaining time.Duration
			done      bool
			wantText  string
			wantBars  bool
		}{
			{name: "idle", phase: TimerIdle, wantText: "Timer"},
			{name: "running", phase: TimerRunning, remaining: 5 * time.Minute, wantText: "Timer 05:00"},
			{name: "running-hour", phase: TimerRunning, remaining: 90 * time.Minute, wantText: "Timer 1:30:00"},
			{name: "paused", phase: TimerPaused, remaining: 5 * time.Minute, wantText: "Paused 05:00"},
			{name: "done", phase: TimerIdle, done: true, wantText: "Timer done"},
		}
		for _, tc := range cases {
			for _, recording := range []bool{false, true} {
				frame := compactTimerFrame(tc.phase, tc.remaining, tc.done, recording)
				wantW := TimerPillWidth
				if recording {
					wantW = float64(theme.IslandCompactTimerRecWidth)
					if frame.PillW != wantW || frame.PillW-frame.PillH != 110 {
						t.Fatalf("scale %d recording timer target = %.0fx%.0f, want 138x28", scale, frame.PillW, frame.PillH)
					}
				} else if frame.PillW != wantW || frame.PillH != CompactPillHeight {
					t.Fatalf("scale %d timer target = %.0fx%.0f, want 124x28", scale, frame.PillW, frame.PillH)
				}
				text, bars := preparedTimerText(t, faces, frame, CompactWidth, scale)
				if text != tc.wantText || bars != tc.wantBars {
					t.Fatalf("scale %d %s recording=%v text=%q bars=%v, want %q/%v",
						scale, tc.name, recording, text, bars, tc.wantText, tc.wantBars)
				}
				hits := Draw(pixels, width, height, stride, scale, frame, faces)
				if hits.Mode != ModeTimer || hits.Panel != PanelNone {
					t.Fatalf("scale %d timer hits mode/panel=%v/%v", scale, hits.Mode, hits.Panel)
				}
				wantHitW := int32(frame.PillW)
				if hits.Pill.Width != wantHitW {
					t.Fatalf("scale %d pill hit width=%d want %d", scale, hits.Pill.Width, wantHitW)
				}
				if recording {
					if !hits.HasRecording || hits.Recording.Width != theme.IslandCompactRecordingHitSize {
						t.Fatalf("scale %d recording timer missing dot hit: %+v", scale, hits.Recording)
					}
					// Text stays inside the primary region through x=W-22,
					// leaving at least 7 px before the dot at W-12.
					pxX := hits.Pill.X * scale
					pxY := hits.Pill.Y * scale
					primaryEnd := pxX + int32(theme.IslandCompactTimerRecWidth-theme.IslandCompactPrimaryClearance)*scale
					dotLeft := pxX + int32(theme.IslandCompactTimerRecWidth-theme.IslandCompactRecordingInset-theme.IslandCompactRecordingDotRadius)*scale
					scanMinX := pxX + int32(theme.IslandTimerTextInsetX)*scale
					scanMaxY := pxY + hits.Pill.Height*scale
					count, bbox := brightPixelsInRect(pixels, width, height, scanMinX, pxY, primaryEnd, scanMaxY)
					if count == 0 {
						t.Fatalf("scale %d %s recording text not rendered", scale, tc.name)
					}
					if bbox[2] >= primaryEnd {
						t.Fatalf("scale %d %s text bbox maxX=%d reached primary end %d", scale, tc.name, bbox[2], primaryEnd)
					}
					if bbox[0] < scanMinX {
						t.Fatalf("scale %d %s text bbox minX=%d before inset %d", scale, tc.name, bbox[0], scanMinX)
					}
					gapCount, _ := brightPixelsInRect(pixels, width, height, primaryEnd, pxY, dotLeft, scanMaxY)
					if gapCount != 0 {
						t.Fatalf("scale %d %s text leaked into dot clearance: %d bright pixels", scale, tc.name, gapCount)
					}
				}
			}
		}

		// Narrow morphs never clip or blank: long durations drop the prefix first
		// and degrade to whole hours when even h:mm:ss exceeds the primary box.
		mid := compactTimerFrame(TimerRunning, 23*time.Hour+59*time.Minute, false, true)
		mid.PillW, mid.PillH, mid.PillRadius = 108, CompactPillHeight, CompactPillRadius
		text, bars := preparedTimerText(t, faces, mid, CompactWidth, scale)
		if text != "23:59:00" || bars {
			t.Fatalf("scale %d mid running text=%q bars=%v, want 23:59:00", scale, text, bars)
		}
		Draw(pixels, width, height, stride, scale, mid, faces)
		midPaused := compactTimerFrame(TimerPaused, 23*time.Hour+59*time.Minute, false, true)
		midPaused.PillW, midPaused.PillH, midPaused.PillRadius = 108, CompactPillHeight, CompactPillRadius
		text, bars = preparedTimerText(t, faces, midPaused, CompactWidth, scale)
		if text != "23:59:00" || !bars {
			t.Fatalf("scale %d mid paused text=%q bars=%v, want clock with pause bars", scale, text, bars)
		}
		Draw(pixels, width, height, stride, scale, midPaused, faces)

		narrow := compactTimerFrame(TimerRunning, 23*time.Hour+59*time.Minute, false, true)
		narrow.PillW, narrow.PillH, narrow.PillRadius = 76, CompactPillHeight, CompactPillRadius
		text, bars = preparedTimerText(t, faces, narrow, CompactWidth, scale)
		if text != "23h" || bars {
			t.Fatalf("scale %d narrow running text=%q bars=%v, want 23h", scale, text, bars)
		}
		Draw(pixels, width, height, stride, scale, narrow, faces)
		narrowPaused := compactTimerFrame(TimerPaused, 23*time.Hour+59*time.Minute, false, true)
		narrowPaused.PillW, narrowPaused.PillH, narrowPaused.PillRadius = 76, CompactPillHeight, CompactPillRadius
		text, bars = preparedTimerText(t, faces, narrowPaused, CompactWidth, scale)
		if text != "23h" || !bars {
			t.Fatalf("scale %d narrow paused text=%q bars=%v, want 23h with pause bars", scale, text, bars)
		}
		Draw(pixels, width, height, stride, scale, narrowPaused, faces)

		// Tabular digits: adjacent seconds have identical prepared clock width.
		a := compactTimerFrame(TimerRunning, 5*time.Minute, false, false)
		b := compactTimerFrame(TimerRunning, 5*time.Minute-time.Second, false, false)
		textA, _ := preparedTimerText(t, faces, a, CompactWidth, scale)
		textB, _ := preparedTimerText(t, faces, b, CompactWidth, scale)
		if textA != "Timer 05:00" || textB != "Timer 04:59" {
			t.Fatalf("scale %d ticking text=%q/%q", scale, textA, textB)
		}
		cell := tabularDigitCell(faces)
		if tabularTextWidth(faces, textA, cell) != tabularTextWidth(faces, textB, cell) {
			t.Fatalf("scale %d tabular width jitter %d vs %d",
				scale, tabularTextWidth(faces, textA, cell), tabularTextWidth(faces, textB, cell))
		}
	}
}

func TestTimerCompletionCueOnClockAndMediaDeferredUnderCovers(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		faces := testFaces(t, scale)
		width, height := CompactWidth*scale, CompactHeight*scale
		stride := width * 4
		for _, mode := range []Mode{ModeClock, ModeMedia} {
			target := targetPillForPanel(mode, PanelNone, 0, false, 0)
			if mode == ModeMedia {
				target = targetPillForPanelStatus(mode, PanelNone, 0, CompactStatus{}, 0)
			}
			base := Frame{
				Mode: mode, Now: testBase, Media: playingTimerTestMedia(),
				PillW: target.w, PillH: target.h, PillRadius: target.r,
			}
			without := make([]byte, int(stride*height))
			with := make([]byte, int(stride*height))
			Draw(without, width, height, stride, scale, base, faces)
			base.TimerDone = true
			hits := Draw(with, width, height, stride, scale, base, faces)
			if hits.Pill.Width != int32(target.w) {
				t.Fatalf("scale %d mode %v pill width=%d", scale, mode, hits.Pill.Width)
			}
			// The cue is an 18x2 amber bar centered 4 px above the bottom.
			cueCX := hits.Pill.X*scale + hits.Pill.Width*scale/2
			cueY := (hits.Pill.Y+hits.Pill.Height-theme.IslandTimerDoneCueBottom)*scale +
				(theme.IslandTimerDoneCueHeight*scale)/2
			got := pixelBGRA(with, width, cueCX, cueY)
			want := theme.IslandTimerDoneForeground
			if got != [4]uint8{want.B, want.G, want.R, want.A} {
				t.Fatalf("scale %d mode %v cue pixel=%v, want BGRA(%d,%d,%d,%d)",
					scale, mode, got, want.B, want.G, want.R, want.A)
			}
			// Difference is confined to the cue rectangle.
			diffCount := 0
			for y := int32(0); y < height; y++ {
				for x := int32(0); x < width; x++ {
					off := int(y*stride + x*4)
					if with[off] != without[off] || with[off+1] != without[off+1] ||
						with[off+2] != without[off+2] || with[off+3] != without[off+3] {
						diffCount++
					}
				}
			}
			if diffCount == 0 {
				t.Fatalf("scale %d mode %v completion cue drew nothing", scale, mode)
			}
		}

		// Covers defer the cue: frames are byte-identical with or without the latch.
		coverFrames := []Frame{
			{Mode: ModeOSD, Now: testBase, OSD: OSDLevel{Kind: OSDVolume, Percent: 60}},
			{Mode: ModeWorkspace, Now: testBase, Workspaces: []Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true}}, WorkspaceDotCount: 4, WorkspaceSelected: 1},
			{Mode: ModeExpanded, Panel: PanelMedia, Now: testBase, Media: playingTimerTestMedia()},
		}
		for _, frame := range coverFrames {
			target := frameTargetPill(frame, 0)
			frame.PillW, frame.PillH, frame.PillRadius = target.w, target.h, target.r
			if frame.Mode == ModeExpanded {
				frame.PillW = float64(theme.IslandMediaWidth)
				frame.PillH = float64(theme.IslandMediaHeight)
				frame.PillRadius = float64(theme.IslandPanelRadius)
			}
			// Workspace uses a compact surface; expanded uses ExpandedWidth/Height.
			w, h := CompactWidth*scale, CompactHeight*scale
			if frame.Mode == ModeExpanded {
				w, h = ExpandedWidth*scale, ExpandedHeight*scale
			}
			str := w * 4
			offPixels := make([]byte, int(str*h))
			onPixels := make([]byte, int(str*h))
			Draw(offPixels, w, h, str, scale, frame, faces)
			frame.TimerDone = true
			Draw(onPixels, w, h, str, scale, frame, faces)
			for index := range offPixels {
				if offPixels[index] != onPixels[index] {
					t.Fatalf("scale %d covered frame mode=%v panel=%v painted completion cue", scale, frame.Mode, frame.Panel)
				}
			}
		}
	}
}

func TestTimerPanelLayoutHitsAndHover(t *testing.T) {
	if got := targetPillForPanel(ModeExpanded, PanelTimer, 0, false, 0); got.w != 252 || got.h != 108 || got.r != 28 {
		t.Fatalf("timer card target = %.1fx%.1f r%.1f, want 252x108 r28", got.w, got.h, got.r)
	}
	if tierForPanel(PanelTimer) != TierExpanded {
		t.Fatalf("PanelTimer tier = %v, want TierExpanded", tierForPanel(PanelTimer))
	}
	if !PanelMaskAll.Allows(PanelTimer) || !PanelMaskTimer.Allows(PanelTimer) || PanelMaskTimer.Allows(PanelMedia) {
		t.Fatal("PanelMaskTimer gating wrong")
	}
	if PanelTimer.String() != "timer" || ModeTimer.String() != "timer" {
		t.Fatalf("timer enum strings = %q/%q", PanelTimer, ModeTimer)
	}

	for _, scale := range []int32{1, 2, 3} {
		faces := testFaces(t, scale)
		width, height := ExpandedWidth*scale, ExpandedHeight*scale
		stride := width * 4
		pixels := make([]byte, int(stride*height))

		idle := timerPanelFrame(TimerIdle, 0, false)
		text, bars := preparedTimerText(t, faces, idle, ExpandedWidth, scale)
		if text != "Timer" || bars {
			t.Fatalf("scale %d idle panel header=%q bars=%v", scale, text, bars)
		}
		hits := Draw(pixels, width, height, stride, scale, idle, faces)
		if !hits.TimerPanel || hits.Mode != ModeExpanded || hits.Panel != PanelTimer || hits.TimerPrimaryResume {
			t.Fatalf("scale %d idle panel hits=%+v", scale, hits)
		}
		if hits.Pill.Width != 252 || hits.Pill.Height != 108 {
			t.Fatalf("scale %d timer card pill hit = %+v", scale, hits.Pill)
		}
		baseX := hits.Pill.X + theme.IslandTimerButtonMarginX
		wantPreset := wl.InputRect{X: baseX, Y: hits.Pill.Y + theme.IslandTimerButtonY, Width: theme.IslandTimerButtonPresetWidth, Height: theme.IslandTimerButtonHeight}
		if hits.TimerPreset5 != wantPreset {
			t.Fatalf("scale %d preset5 hit = %+v, want %+v", scale, hits.TimerPreset5, wantPreset)
		}
		wantPreset15 := wantPreset
		wantPreset15.X += theme.IslandTimerButtonPresetWidth + theme.IslandTimerButtonGap
		wantPreset25 := wantPreset15
		wantPreset25.X += theme.IslandTimerButtonPresetWidth + theme.IslandTimerButtonGap
		if hits.TimerPreset15 != wantPreset15 || hits.TimerPreset25 != wantPreset25 {
			t.Fatalf("scale %d preset hits = %+v/%+v/%+v", scale, hits.TimerPreset5, hits.TimerPreset15, hits.TimerPreset25)
		}
		if hits.TimerPrimary.Width != 0 || hits.TimerCancel.Width != 0 {
			t.Fatalf("scale %d idle panel exposed action buttons: %+v/%+v", scale, hits.TimerPrimary, hits.TimerCancel)
		}

		running := timerPanelFrame(TimerRunning, 5*time.Minute, false)
		text, bars = preparedTimerText(t, faces, running, ExpandedWidth, scale)
		if text != "05:00" || bars {
			t.Fatalf("scale %d running header=%q bars=%v", scale, text, bars)
		}
		hits = Draw(pixels, width, height, stride, scale, running, faces)
		if !hits.TimerPanel || hits.TimerPreset5.Width != 0 || hits.TimerPrimaryResume {
			t.Fatalf("scale %d running panel hits=%+v", scale, hits)
		}
		primaryX := hits.Pill.X + theme.IslandTimerButtonMarginX
		wantPrimary := wl.InputRect{X: primaryX, Y: hits.Pill.Y + theme.IslandTimerButtonY, Width: theme.IslandTimerButtonActionWidth, Height: theme.IslandTimerButtonHeight}
		wantCancel := wantPrimary
		wantCancel.X += theme.IslandTimerButtonActionWidth + theme.IslandTimerButtonGap
		if hits.TimerPrimary != wantPrimary || hits.TimerCancel != wantCancel {
			t.Fatalf("scale %d running action hits = %+v/%+v", scale, hits.TimerPrimary, hits.TimerCancel)
		}

		paused := timerPanelFrame(TimerPaused, 5*time.Minute, false)
		text, bars = preparedTimerText(t, faces, paused, ExpandedWidth, scale)
		if text != "05:00" || !bars {
			t.Fatalf("scale %d paused header=%q bars=%v, want pause bars + 05:00", scale, text, bars)
		}
		hits = Draw(pixels, width, height, stride, scale, paused, faces)
		if !hits.TimerPanel || !hits.TimerPrimaryResume || hits.TimerCancel.Width == 0 {
			t.Fatalf("scale %d paused panel hits=%+v", scale, hits)
		}

		done := timerPanelFrame(TimerIdle, 0, true)
		text, bars = preparedTimerText(t, faces, done, ExpandedWidth, scale)
		if text != "Done" || bars {
			t.Fatalf("scale %d done header=%q bars=%v", scale, text, bars)
		}
		hits = Draw(pixels, width, height, stride, scale, done, faces)
		if !hits.TimerPanel || hits.TimerPreset5.Width == 0 || hits.TimerPreset25.Width == 0 {
			t.Fatalf("scale %d done panel should show presets: %+v", scale, hits)
		}
	}
}

type timerRig struct {
	island      *Island
	clock       *fakeClock
	faces       *render.FaceSet
	pixels      []byte
	width       int32
	height      int32
	scale       int32
	presets     []time.Duration
	pauses      int
	resumes     int
	cancel      int
	sessions    []uint64
	generations []uint64
	workspace   int
	volume      int
	changes     []string
}

func newTimerRig(t *testing.T, scale int32) *timerRig {
	t.Helper()
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() {}
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	faces := testFaces(t, scale)
	island.faces = faces
	width, height := ExpandedWidth*scale, ExpandedHeight*scale
	rig := &timerRig{
		island: island,
		clock:  clock,
		faces:  faces,
		pixels: make([]byte, int(width*height*4)),
		width:  width,
		height: height,
		scale:  scale,
	}
	island.callbacks = Callbacks{
		OnTimerPreset: func(duration time.Duration, session, generation uint64) {
			rig.presets = append(rig.presets, duration)
			rig.sessions = append(rig.sessions, session)
			rig.generations = append(rig.generations, generation)
		},
		OnTimerPause: func(session, generation uint64) {
			rig.pauses++
			rig.sessions = append(rig.sessions, session)
			rig.generations = append(rig.generations, generation)
		},
		OnTimerResume: func(session, generation uint64) {
			rig.resumes++
			rig.sessions = append(rig.sessions, session)
			rig.generations = append(rig.generations, generation)
		},
		OnTimerCancel: func(session, generation uint64) {
			rig.cancel++
			rig.sessions = append(rig.sessions, session)
			rig.generations = append(rig.generations, generation)
		},
		OnWorkspaceStep: func(int) { rig.workspace++ },
		OnVolumeStep:    func(int) { rig.volume++ },
		OnPanelChange: func(prev, current PanelKind) {
			rig.changes = append(rig.changes, fmt.Sprintf("%s->%s", prev, current))
		},
	}
	return rig
}

func (r *timerRig) draw() HitRects {
	r.island.draw(r.pixels, r.width, r.height, r.width*4, r.scale)
	return r.island.hits
}

func (r *timerRig) openPanel() HitRects {
	r.island.SetPanel(PanelTimer, r.clock.now)
	r.clock.now = r.clock.now.Add(MorphDuration)
	r.island.Advance(r.clock.now)
	return r.draw()
}

func centerOf(rect wl.InputRect) (int32, int32) {
	return rect.X + rect.Width/2, rect.Y + rect.Height/2
}

func TestTimerPanelPressReleaseSafetyAndConsumption(t *testing.T) {
	rig := newTimerRig(t, 1)
	hits := rig.openPanel()
	if !hits.TimerPanel || rig.island.Panel() != PanelTimer {
		t.Fatalf("open timer panel hits=%+v", hits)
	}
	x, y := centerOf(hits.TimerPreset5)
	// Matched press and release commits one preset with the panel session.
	rig.island.onPress(x, y, wl.BtnLeft, 10)
	if !rig.island.timerArm.active || len(rig.presets) != 0 {
		t.Fatal("preset press did not arm or fired early")
	}
	rig.island.onRelease(x, y, wl.BtnLeft, 10)
	if len(rig.presets) != 1 || rig.presets[0] != 5*time.Minute || rig.island.timerArm.active {
		t.Fatalf("preset release presets=%v arm=%v", rig.presets, rig.island.timerArm.active)
	}
	if rig.island.Panel() != PanelTimer {
		t.Fatalf("preset commit closed panel to %v", rig.island.Panel())
	}

	// Wrong press id, outside release, and motion off button cancel.
	rig.island.onPress(x, y, wl.BtnLeft, 11)
	rig.island.onRelease(x, y, wl.BtnLeft, 12)
	if len(rig.presets) != 1 {
		t.Fatal("mismatched press id committed preset")
	}
	rig.island.onPress(x, y, wl.BtnLeft, 13)
	rig.island.onMotion(hits.Pill.X+2, hits.Pill.Y+2, 13)
	if rig.island.timerArm.active {
		t.Fatal("motion off button did not cancel arm")
	}
	rig.island.onRelease(x, y, wl.BtnLeft, 13)
	if len(rig.presets) != 1 {
		t.Fatal("cancelled motion release committed preset")
	}
	rig.island.onPress(x, y, wl.BtnLeft, 14)
	rig.island.onCancel(14)
	rig.island.onRelease(x, y, wl.BtnLeft, 14)
	if len(rig.presets) != 1 || rig.island.timerArm.active {
		t.Fatal("cancel did not disarm timer action")
	}

	// Resize/scale change cancels a pending arm.
	rig.island.onPress(x, y, wl.BtnLeft, 15)
	if !rig.island.timerArm.active {
		t.Fatal("preset 15 did not arm before scale change")
	}
	scale2Pixels := make([]byte, int(ExpandedWidth*2*ExpandedHeight*2*4))
	rig.island.draw(scale2Pixels, ExpandedWidth*2, ExpandedHeight*2, ExpandedWidth*2*4, 2)
	rig.island.onRelease(x, y, wl.BtnLeft, 15)
	if len(rig.presets) != 1 || rig.island.timerArm.active {
		t.Fatal("scale/painted resize did not cancel timer arm")
	}
	rig.scale = 2
	rig.width = ExpandedWidth * 2
	rig.height = ExpandedHeight * 2
	rig.pixels = scale2Pixels
	hits = rig.draw()

	// Background click is consumed without closing and refreshes idle expiry.
	rig.clock.now = rig.clock.now.Add(7 * time.Second)
	rig.island.Tick(rig.clock.now)
	before := rig.island.state.panelUntil
	bgX, bgY := hits.Pill.X+10, hits.Pill.Y+20
	rig.island.onPress(bgX, bgY, wl.BtnLeft, 16)
	rig.island.onRelease(bgX, bgY, wl.BtnLeft, 16)
	if rig.island.Panel() != PanelTimer || !rig.island.state.panelUntil.Equal(rig.clock.now.Add(ExpandedIdleDuration)) ||
		!rig.island.state.panelUntil.After(before) {
		t.Fatalf("background click panel=%v deadline=%v before=%v", rig.island.Panel(), rig.island.state.panelUntil, before)
	}
	if len(rig.presets) != 1 || len(rig.changes) != 1 {
		t.Fatalf("background click fired callback or panel change: presets=%v changes=%v", rig.presets, rig.changes)
	}

	// Scroll over the card is consumed and refreshes idle expiry only.
	scrollAt := rig.clock.now.Add(2 * time.Second)
	rig.clock.now = scrollAt
	rig.island.Tick(scrollAt)
	rig.island.onScroll(bgX, bgY, 1)
	if rig.island.Panel() != PanelTimer || rig.workspace != 0 || rig.volume != 0 ||
		!rig.island.state.panelUntil.Equal(scrollAt.Add(ExpandedIdleDuration)) {
		t.Fatalf("card scroll panel=%v deadline=%v workspace=%d volume=%d",
			rig.island.Panel(), rig.island.state.panelUntil, rig.workspace, rig.volume)
	}

	// Cover, close, and action changes cancel a pending arm.
	rig.island.onPress(x, y, wl.BtnLeft, 17)
	rig.island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 70}, rig.clock.now)
	if rig.island.timerArm.active {
		t.Fatal("OSD cover did not cancel timer arm")
	}
	rig.island.onRelease(x, y, wl.BtnLeft, 17)
	rig.island.Tick(rig.clock.now.Add(OSDHoldDuration))
	rig.draw()
	rig.island.onPress(x, y, wl.BtnLeft, 18)
	rig.island.SetPanel(PanelNone, rig.clock.now)
	rig.island.onRelease(x, y, wl.BtnLeft, 18)
	if len(rig.presets) != 1 {
		t.Fatal("close did not cancel timer arm")
	}
	// Action change from Pause to Resume cancels pending Pause arm.
	rig.island.SetPanel(PanelTimer, rig.clock.now)
	rig.clock.now = rig.clock.now.Add(MorphDuration)
	rig.island.Advance(rig.clock.now)
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 5 * time.Minute, Total: 5 * time.Minute}, rig.clock.now)
	hits = rig.draw()
	px, py := centerOf(hits.TimerPrimary)
	rig.island.onPress(px, py, wl.BtnLeft, 19)
	if !rig.island.timerArm.active {
		t.Fatal("pause press did not arm")
	}
	rig.clock.now = rig.clock.now.Add(time.Second)
	rig.island.SetTimer(TimerInfo{Phase: TimerPaused, Remaining: 4*time.Minute + 59*time.Second, Total: 5 * time.Minute}, rig.clock.now)
	rig.island.onRelease(px, py, wl.BtnLeft, 19)
	if rig.pauses != 0 || rig.resumes != 0 || rig.island.timerArm.active {
		t.Fatal("action change did not cancel timer arm")
	}
	// Paused resume and cancel actions commit through their callbacks.
	hits = rig.draw()
	rx, ry := centerOf(hits.TimerPrimary)
	rig.island.onPress(rx, ry, wl.BtnLeft, 20)
	rig.island.onRelease(rx, ry, wl.BtnLeft, 20)
	cx, cy := centerOf(hits.TimerCancel)
	rig.island.onPress(cx, cy, wl.BtnLeft, 21)
	rig.island.onRelease(cx, cy, wl.BtnLeft, 21)
	if rig.pauses != 0 || rig.resumes != 1 || rig.cancel != 1 {
		t.Fatalf("action callbacks pauses=%d resumes=%d cancel=%d", rig.pauses, rig.resumes, rig.cancel)
	}
}

func TestTimerPanelTicksDoNotRefreshIdleAndAutoCollapse(t *testing.T) {
	rig := newTimerRig(t, 1)
	openAt := rig.clock.now
	rig.openPanel()
	if deadline, ok := rig.island.state.NextExpiry(); !ok || !deadline.Equal(openAt.Add(ExpandedIdleDuration)) {
		t.Fatalf("open deadline=%v ok=%v, want %v", deadline, ok, openAt.Add(ExpandedIdleDuration))
	}
	for step := time.Second; step < ExpandedIdleDuration; step += time.Second {
		rig.clock.now = openAt.Add(step)
		rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 5*time.Minute - step, Total: 5 * time.Minute}, rig.clock.now)
		deadline, ok := rig.island.state.NextExpiry()
		if !ok || !deadline.Equal(openAt.Add(ExpandedIdleDuration)) {
			t.Fatalf("tick at %v refreshed panel deadline to %v ok=%v", step, deadline, ok)
		}
	}
	rig.clock.now = openAt.Add(ExpandedIdleDuration)
	rig.island.Tick(rig.clock.now)
	if rig.island.Panel() != PanelNone {
		t.Fatalf("timer panel did not auto-collapse after 8s: %v", rig.island.Panel())
	}
}

func TestTimerCompletionAcknowledgementOpenVsAlreadyOpen(t *testing.T) {
	rig := newTimerRig(t, 1)
	// Completion while closed latches the compact cue; opening acknowledges.
	completeAt := rig.clock.now
	rig.island.CompleteTimer(completeAt)
	if !rig.island.TimerDone() {
		t.Fatal("completion did not latch")
	}
	rig.clock.now = rig.clock.now.Add(time.Second)
	hits := rig.openPanel()
	if rig.island.TimerDone() {
		t.Fatal("opening Timer panel after completion did not acknowledge latch")
	}
	text, _ := preparedTimerText(t, rig.faces, timerPanelFrame(TimerIdle, 0, false), ExpandedWidth, rig.scale)
	if text != "Timer" || !hits.TimerPanel || hits.TimerPreset5.Width == 0 {
		t.Fatalf("opened-after-completion panel text=%q hits=%+v", text, hits)
	}

	// Completion while already open keeps Done above the presets until closed.
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 10 * time.Second, Total: 10 * time.Second}, rig.clock.now)
	hits = rig.draw()
	rig.island.CompleteTimer(rig.clock.now.Add(time.Second))
	if !rig.island.TimerDone() {
		t.Fatal("completion while open did not latch Done")
	}
	hits = rig.draw()
	if !hits.TimerPanel || hits.TimerPreset5.Width == 0 || hits.TimerPreset25.Width == 0 {
		t.Fatalf("already-open done panel lost presets: %+v", hits)
	}
	frame := timerPanelFrame(TimerIdle, 0, true)
	text, bars := preparedTimerText(t, rig.faces, frame, ExpandedWidth, rig.scale)
	if text != "Done" || bars {
		t.Fatalf("already-open done header text=%q bars=%v", text, bars)
	}
	// Background click acknowledges Done without closing.
	bgX, bgY := hits.Pill.X+10, hits.Pill.Y+20
	rig.island.onPress(bgX, bgY, wl.BtnLeft, 30)
	if rig.island.TimerDone() || rig.island.Panel() != PanelTimer {
		t.Fatalf("background click ack done=%v panel=%v", rig.island.TimerDone(), rig.island.Panel())
	}
	rig.island.onRelease(bgX, bgY, wl.BtnLeft, 30)

	// Completion again while open, then close clears the latch.
	rig.island.CompleteTimer(rig.clock.now.Add(2 * time.Second))
	if !rig.island.TimerDone() {
		t.Fatal("second completion did not latch")
	}
	rig.island.SetPanel(PanelNone, rig.clock.now.Add(2*time.Second))
	if rig.island.TimerDone() {
		t.Fatal("closing Timer panel did not clear done latch")
	}
	// New start clears Done and replaces the header with countdown.
	rig.clock.now = rig.clock.now.Add(3 * time.Second)
	rig.island.CompleteTimer(rig.clock.now)
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 25 * time.Minute, Total: 25 * time.Minute}, rig.clock.now.Add(time.Second))
	if rig.island.TimerDone() {
		t.Fatal("new active timer did not clear done latch")
	}
}

func TestTimerCompactPressExpandGenericAndPointerCallbacks(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	island.faces = testFaces(t, 1)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))
	island.SelectCompactMode(ModeTimer, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	centerX := island.hits.Pill.X + island.hits.Pill.Width/2
	centerY := island.hits.Pill.Y + island.hits.Pill.Height/2
	island.onPress(centerX, centerY, wl.BtnLeft, 1)
	if island.Panel() != PanelTimer {
		t.Fatalf("compact Timer press opened %v, want PanelTimer", island.Panel())
	}
	island.onRelease(centerX, centerY, wl.BtnLeft, 1)
	if counters.mediaPlayPause != 0 || counters.stop != 0 {
		t.Fatalf("compact Timer press leaked callbacks: %+v", counters)
	}

	// Generic expand/toggle maps Timer to PanelTimer and Clock to PanelMedia.
	expandIsland, _ := newGestureIsland(t, PanelMaskAll)
	expandIsland.SelectCompactMode(ModeTimer, testBase)
	if !expandIsland.SetExpanded(true, testBase) || expandIsland.Panel() != PanelTimer {
		t.Fatalf("SetExpanded on Timer panel=%v", expandIsland.Panel())
	}
	expandIsland.SetExpanded(false, testBase.Add(time.Second))
	expandIsland.SelectCompactMode(ModeClock, testBase.Add(2*time.Second))
	if !expandIsland.ToggleExpanded(testBase.Add(3*time.Second)) || expandIsland.Panel() != PanelMedia {
		t.Fatalf("ToggleExpanded on Clock panel=%v", expandIsland.Panel())
	}
	expandIsland.SelectCompactMode(ModeTimer, testBase.Add(4*time.Second))
	expandIsland.SetPanel(PanelNone, testBase.Add(4*time.Second))
	if !expandIsland.ToggleExpanded(testBase.Add(5*time.Second)) || expandIsland.Panel() != PanelTimer {
		t.Fatalf("ToggleExpanded on Timer panel=%v", expandIsland.Panel())
	}
}

func TestTimerPointerCallbackSessionsAndStaleRejection(t *testing.T) {
	rig := newTimerRig(t, 1)
	hits := rig.openPanel()
	x, y := centerOf(hits.TimerPreset15)
	rig.island.onPress(x, y, wl.BtnLeft, 1)
	rig.island.onRelease(x, y, wl.BtnLeft, 1)
	if len(rig.presets) != 1 || rig.presets[0] != 15*time.Minute || len(rig.sessions) != 1 {
		t.Fatalf("preset15 callbacks presets=%v sessions=%v", rig.presets, rig.sessions)
	}
	firstSession := rig.sessions[0]
	if session, ok := rig.island.TimerPanelSession(); !ok || session != firstSession {
		t.Fatalf("panel session=%d ok=%v, want %d", session, ok, firstSession)
	}
	// Reopen produces a new session.
	rig.island.SetPanel(PanelNone, rig.clock.now)
	rig.island.SetPanel(PanelTimer, rig.clock.now)
	secondSession, ok := rig.island.TimerPanelSession()
	if !ok || secondSession == firstSession {
		t.Fatalf("reopen session=%d ok=%v (old %d)", secondSession, ok, firstSession)
	}
}

func TestTimerPanelGenerationInvalidatesReplacementActions(t *testing.T) {
	rig := newTimerRig(t, 1)
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 5 * time.Minute, Total: 5 * time.Minute, Generation: 1}, rig.clock.now)
	hits := rig.openPanel()
	cx, cy := centerOf(hits.TimerCancel)
	// Press Cancel on generation 1, then replace with generation 3 while panel stays open.
	rig.island.onPress(cx, cy, wl.BtnLeft, 101)
	if !rig.island.timerArm.active || rig.island.timerArm.generation != 1 {
		t.Fatalf("cancel arm=%+v, want active generation 1", rig.island.timerArm)
	}
	rig.clock.now = rig.clock.now.Add(time.Second)
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 15 * time.Minute, Total: 15 * time.Minute, Generation: 3}, rig.clock.now)
	rig.island.onRelease(cx, cy, wl.BtnLeft, 101)
	if rig.cancel != 0 {
		t.Fatalf("stale cancel fired across generation replacement: cancel=%d", rig.cancel)
	}
	// Pre-repaint press on stale painted hits (TimerGeneration 1 != state Generation 3) is ignored.
	rig.island.onPress(cx, cy, wl.BtnLeft, 102)
	if rig.island.timerArm.active {
		t.Fatal("stale painted hits armed cancel before repaint")
	}
	rig.island.onRelease(cx, cy, wl.BtnLeft, 102)
	if rig.cancel != 0 {
		t.Fatal("stale pre-repaint press committed cancel")
	}
	// After repaint, Pause fires OnTimerPause (not Resume) with generation 3.
	hits = rig.draw()
	px, py := centerOf(hits.TimerPrimary)
	rig.island.onPress(px, py, wl.BtnLeft, 103)
	rig.island.onRelease(px, py, wl.BtnLeft, 103)
	if rig.pauses != 1 || rig.resumes != 0 || len(rig.generations) != 1 || rig.generations[0] != 3 {
		t.Fatalf("pause callback pauses=%d resumes=%d gens=%v, want 1/0/[3]", rig.pauses, rig.resumes, rig.generations)
	}
}

func TestTimerCompletionSimultaneousWithPanelExpiry(t *testing.T) {
	// Order 1: CompleteTimer arrives at exact 8s panel expiry before Tick.
	rig1 := newTimerRig(t, 1)
	openAt := rig1.clock.now
	rig1.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: ExpandedIdleDuration, Total: ExpandedIdleDuration, Generation: 1}, openAt)
	rig1.island.SetPanel(PanelTimer, openAt)
	expireAt := openAt.Add(ExpandedIdleDuration)
	rig1.clock.now = expireAt
	rig1.island.CompleteTimerGeneration(2, expireAt)
	if rig1.island.Panel() != PanelNone || !rig1.island.TimerDone() {
		t.Fatalf("complete-first at expiry panel=%v done=%v, want PanelNone/true", rig1.island.Panel(), rig1.island.TimerDone())
	}

	// Order 2: Tick expires PanelTimer at exact 8s, then CompleteTimer arrives.
	rig2 := newTimerRig(t, 1)
	rig2.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: ExpandedIdleDuration, Total: ExpandedIdleDuration, Generation: 1}, openAt)
	rig2.island.SetPanel(PanelTimer, openAt)
	rig2.clock.now = expireAt
	rig2.island.Tick(expireAt)
	rig2.island.CompleteTimerGeneration(2, expireAt)
	if rig2.island.Panel() != PanelNone || !rig2.island.TimerDone() {
		t.Fatalf("tick-first at expiry panel=%v done=%v, want PanelNone/true", rig2.island.Panel(), rig2.island.TimerDone())
	}
}

func TestTimerNarrowMorphNeverRendersBlank(t *testing.T) {
	recStartW := WorkspacePillWidthFor(2, true)
	if recStartW != 58 {
		t.Fatalf("WorkspacePillWidthFor(2, true) = %.1f, want 58", recStartW)
	}
	cases := []struct {
		name      string
		startW    float64
		endW      float64
		recording bool
		phase     TimerPhase
		remaining time.Duration
		done      bool
	}{
		{"rec_idle", recStartW, 138, true, TimerIdle, 0, false},
		{"rec_done", recStartW, 138, true, TimerIdle, 0, true},
		{"rec_running_5m", recStartW, 138, true, TimerRunning, 5 * time.Minute, false},
		{"rec_running_59m59s", recStartW, 138, true, TimerRunning, 59*time.Minute + 59*time.Second, false},
		{"rec_running_23h59m", recStartW, 138, true, TimerRunning, 23*time.Hour + 59*time.Minute, false},
		{"rec_paused_5m", recStartW, 138, true, TimerPaused, 5 * time.Minute, false},
		{"rec_paused_23h59m", recStartW, 138, true, TimerPaused, 23*time.Hour + 59*time.Minute, false},
		{"norec_idle", 58, 124, false, TimerIdle, 0, false},
		{"norec_done", 58, 124, false, TimerIdle, 0, true},
		{"norec_running_23h59m", 58, 124, false, TimerRunning, 23*time.Hour + 59*time.Minute, false},
		{"norec_paused_23h59m", 58, 124, false, TimerPaused, 23*time.Hour + 59*time.Minute, false},
	}
	for _, scale := range []int32{1, 2, 3} {
		faces := testFaces(t, scale)
		width, height := CompactWidth*scale, CompactHeight*scale
		stride := width * 4
		pixels := make([]byte, int(stride*height))
		baseline := make([]byte, int(stride*height))
		for _, tc := range cases {
			var cache mediaTextCache
			const steps = 24
			for step := 0; step <= steps; step++ {
				frac := float64(step) / float64(steps)
				pillW := tc.startW + (tc.endW-tc.startW)*frac
				frame := Frame{
					Mode:       ModeTimer,
					Now:        testBase,
					Recording:  tc.recording,
					Timer:      TimerInfo{Phase: tc.phase, Remaining: tc.remaining, Total: tc.remaining},
					TimerDone:  tc.done,
					PillW:      pillW,
					PillH:      CompactPillHeight,
					PillRadius: CompactPillRadius,
				}
				// Baseline paints the identical pill shell, border stroke, and
				// recording dot with empty timer content so border pixels can
				// never mask a blank primary region.
				emptyFrame := frame
				emptyFrame.PreparedMediaText = true
				emptyFrame.PreparedTimerTextLen = 0
				emptyFrame.PreparedTimerPauseBars = false
				Draw(baseline, width, height, stride, scale, emptyFrame, faces)
				drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)

				m := metricsFor(frame, width, scale)
				layout := compactLayoutForMetrics(ModeTimer, m, frameCompactStatus(frame))
				leftLimit, rightLimit := compactTimerBounds(m, layout, scale)
				y0 := px(m.pillY+1, scale)
				y1 := px(m.pillY+m.pillH-1, scale)
				fgPixels := 0
				for y := y0; y < y1; y++ {
					for x := leftLimit; x < rightLimit; x++ {
						off := int(y*stride + x*4)
						if pixels[off] != baseline[off] || pixels[off+1] != baseline[off+1] ||
							pixels[off+2] != baseline[off+2] || pixels[off+3] != baseline[off+3] {
							fgPixels++
						}
					}
				}
				if fgPixels == 0 {
					t.Fatalf("scale=%d case=%s step=%d pillW=%.2f rendered blank primary region (prepared=%q bars=%v)",
						scale, tc.name, step, pillW, string(cache.timerBuf[:cache.timerLen]), cache.timerPauseBars)
				}
				if tc.recording {
					// Ensure zero pixel delta in the 7 px clearance before the recording dot.
					gapLeft := px(m.pillX+layout.primaryWidth, scale)
					gapRight := px(m.pillX+layout.dotLocalX-float64(theme.IslandCompactRecordingDotRadius), scale)
					for y := y0; y < y1; y++ {
						for x := gapLeft; x < gapRight; x++ {
							off := int(y*stride + x*4)
							if pixels[off] != baseline[off] || pixels[off+1] != baseline[off+1] ||
								pixels[off+2] != baseline[off+2] || pixels[off+3] != baseline[off+3] {
								t.Fatalf("scale=%d case=%s step=%d pillW=%.2f bled into recording clearance at x=%d y=%d",
									scale, tc.name, step, pillW, x, y)
							}
						}
					}
				}
			}
		}
	}
}

func TestTimerCompactPressRejectsStalePaintedMode(t *testing.T) {
	island, _ := newGestureIsland(t, PanelMaskAll)
	island.faces = testFaces(t, 1)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))

	// Paint Clock so hits reflect ModeClock.
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	if island.hits.Mode != ModeClock || island.hits.Panel != PanelNone {
		t.Fatalf("initial painted hits=%v/%v", island.hits.Mode, island.hits.Panel)
	}
	cx, cy := centerOf(island.hits.Pill)

	// Switch logical state to ModeTimer without repainting; stale Clock click must be ignored.
	island.SelectCompactMode(ModeTimer, clock.now)
	island.onPress(cx, cy, wl.BtnLeft, 1)
	island.onRelease(cx, cy, wl.BtnLeft, 1)
	if island.Panel() != PanelNone {
		t.Fatalf("stale painted Clock click opened panel %v after ModeTimer switch", island.Panel())
	}

	// After repainting ModeTimer, clicking the pill opens PanelTimer.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	cx, cy = centerOf(island.hits.Pill)
	island.onPress(cx, cy, wl.BtnLeft, 2)
	island.onRelease(cx, cy, wl.BtnLeft, 2)
	if island.Panel() != PanelTimer {
		t.Fatalf("painted Timer click opened panel %v, want PanelTimer", island.Panel())
	}
}

func TestTimerStalePaintedControlsDoNotAcknowledgeDone(t *testing.T) {
	rig := newTimerRig(t, 1)
	rig.island.SetTimer(TimerInfo{Phase: TimerRunning, Remaining: 5 * time.Second, Total: 5 * time.Second, Generation: 1}, rig.clock.now)
	hits := rig.openPanel()
	if !hits.TimerPanel || hits.TimerPhase != TimerRunning || hits.TimerDone {
		t.Fatalf("initial running hits=%+v", hits)
	}

	// Timer completes while PanelTimer is open, before a repaint occurs.
	rig.clock.now = rig.clock.now.Add(5 * time.Second)
	rig.island.CompleteTimerGeneration(2, rig.clock.now)
	if !rig.island.TimerDone() {
		t.Fatal("completion did not latch Done")
	}

	// Clicking the stale Pause button, stale Cancel button, or card background
	// before Done is painted must NOT clear TimerDone or arm any callback.
	px, py := centerOf(hits.TimerPrimary)
	rig.island.onPress(px, py, wl.BtnLeft, 1)
	rig.island.onRelease(px, py, wl.BtnLeft, 1)
	cx, cy := centerOf(hits.TimerCancel)
	rig.island.onPress(cx, cy, wl.BtnLeft, 2)
	rig.island.onRelease(cx, cy, wl.BtnLeft, 2)
	bgX := hits.Pill.X + 4
	bgY := hits.Pill.Y + 4
	rig.island.onPress(bgX, bgY, wl.BtnLeft, 3)
	rig.island.onRelease(bgX, bgY, wl.BtnLeft, 3)
	if !rig.island.TimerDone() {
		t.Fatal("pre-repaint stale hit silently cleared unseen TimerDone")
	}
	if rig.pauses != 0 || rig.resumes != 0 || rig.cancel != 0 || len(rig.presets) != 0 {
		t.Fatalf("pre-repaint hits fired callbacks: pauses=%d resumes=%d cancel=%d presets=%v",
			rig.pauses, rig.resumes, rig.cancel, rig.presets)
	}

	// Once Done is painted, clicking card background acknowledges it cleanly.
	hits = rig.draw()
	if !hits.TimerDone || hits.TimerGeneration != 2 {
		t.Fatalf("repainted Done hits=%+v", hits)
	}
	rig.island.onPress(hits.Pill.X+4, hits.Pill.Y+4, wl.BtnLeft, 4)
	rig.island.onRelease(hits.Pill.X+4, hits.Pill.Y+4, wl.BtnLeft, 4)
	if rig.island.TimerDone() {
		t.Fatal("post-repaint background click did not acknowledge TimerDone")
	}
}

func TestTimerPanelExpiryAndReopenRotatesSessionAndDisarms(t *testing.T) {
	reopeners := []struct {
		name string
		open func(i *Island, at time.Time) PanelKind
	}{
		{"SetPanel", func(i *Island, at time.Time) PanelKind { return i.SetPanel(PanelTimer, at) }},
		{"TogglePanel", func(i *Island, at time.Time) PanelKind { return i.TogglePanel(PanelTimer, at) }},
		{"ToggleExpanded", func(i *Island, at time.Time) PanelKind {
			i.ToggleExpanded(at)
			return i.Panel()
		}},
		{"SetExpanded", func(i *Island, at time.Time) PanelKind {
			i.SetExpanded(true, at)
			return i.Panel()
		}},
	}
	for _, tc := range reopeners {
		t.Run(tc.name, func(t *testing.T) {
			rig := newTimerRig(t, 1)
			rig.island.SelectCompactMode(ModeTimer, rig.clock.now)
			hits := rig.openPanel()
			oldSession, ok := rig.island.TimerPanelSessionAt(rig.clock.now)
			if !ok {
				t.Fatal("initial TimerPanelSessionAt returned false")
			}
			// Arm preset 5m just before expiry (and latch Done after arming).
			p5x, p5y := centerOf(hits.TimerPreset5)
			rig.island.onPress(p5x, p5y, wl.BtnLeft, 10)
			if !rig.island.timerArm.active {
				t.Fatal("preset 5m press did not arm")
			}
			// TouchPanel moved deadline to rig.clock.now + ExpandedIdleDuration.
			expireAt := rig.clock.now.Add(ExpandedIdleDuration)
			rig.island.CompleteTimerGeneration(2, rig.clock.now.Add(time.Second))
			if !rig.island.TimerDone() {
				t.Fatal("completion did not latch before expiry")
			}

			// Reopen at exact expiry without a prior Tick: session must rotate,
			// prior arm must disarm, and Done must be acknowledged on reopen.
			rig.clock.now = expireAt
			if got := tc.open(rig.island, expireAt); got != PanelTimer {
				t.Fatalf("%s at expiry panel=%v, want PanelTimer", tc.name, got)
			}
			newSession, ok := rig.island.TimerPanelSessionAt(expireAt)
			if !ok || newSession == oldSession {
				t.Fatalf("%s at expiry session=%d ok=%v old=%d, want rotated", tc.name, newSession, ok, oldSession)
			}
			if rig.island.timerArm.active {
				t.Fatalf("%s at expiry preserved old timerArm", tc.name)
			}
			if rig.island.TimerDone() {
				t.Fatalf("%s at expiry did not acknowledge latched Done", tc.name)
			}
		})
	}

	// Pressing or releasing at exact expiry without prior Tick expires the
	// panel and never commits a button action.
	rig := newTimerRig(t, 1)
	hits := rig.openPanel()
	p5x, p5y := centerOf(hits.TimerPreset5)
	rig.island.onPress(p5x, p5y, wl.BtnLeft, 20)
	if !rig.island.timerArm.active {
		t.Fatal("preset 5m press did not arm")
	}
	rig.clock.now = rig.clock.now.Add(ExpandedIdleDuration)
	rig.island.onRelease(p5x, p5y, wl.BtnLeft, 20)
	if len(rig.presets) != 0 {
		t.Fatalf("release at expiry fired presets=%v", rig.presets)
	}
	if rig.island.Panel() != PanelNone {
		t.Fatalf("release at expiry left panel open: %v", rig.island.Panel())
	}

	// Fresh button press at expiry expires PanelTimer without arming or committing.
	rig2 := newTimerRig(t, 1)
	openAt := rig2.clock.now
	hits2 := rig2.openPanel()
	expireAt := openAt.Add(ExpandedIdleDuration)
	rig2.clock.now = expireAt
	p5x2, p5y2 := centerOf(hits2.TimerPreset5)
	rig2.island.onPress(p5x2, p5y2, wl.BtnLeft, 21)
	rig2.island.onRelease(p5x2, p5y2, wl.BtnLeft, 21)
	if rig2.island.Panel() != PanelNone {
		t.Fatalf("press at expiry left panel open: %v", rig2.island.Panel())
	}
	if rig2.island.timerArm.active || len(rig2.presets) != 0 {
		t.Fatalf("press at expiry armed or fired preset: arm=%v presets=%v", rig2.island.timerArm.active, rig2.presets)
	}
}
