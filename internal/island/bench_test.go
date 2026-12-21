package island

import (
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

var benchSinkHits HitRects

func morphFrameCount(interval time.Duration) int {
	return int(math.Ceil(float64(MorphDuration) / float64(interval)))
}

func benchBuffer(scale int32, mode Mode) ([]byte, int32, int32, int32) {
	width := CompactWidth * scale
	height := CompactHeight * scale
	if mode == ModeExpanded {
		width = ExpandedWidth * scale
		height = ExpandedHeight * scale
	}
	stride := width * 4
	return make([]byte, int(stride*height)), width, height, stride
}

func compactTimerBenchFrame(phase TimerPhase, remaining time.Duration, done, recording bool) Frame {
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

func timerPanelBenchFrame(phase TimerPhase, remaining time.Duration, done bool) Frame {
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

func benchmarkDrawTimerFrame(b *testing.B, scale int32, frame Frame, ticking bool) {
	b.Helper()
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	if frame.Mode == ModeExpanded {
		pixels, width, height, stride = benchBuffer(scale, ModeExpanded)
	}
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		if ticking {
			frame.Timer.Remaining = 5*time.Minute - time.Duration(iteration%300)*time.Second
		}
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkDrawCompactTimerIdle1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerIdle, 0, false, false), false)
}

func BenchmarkDrawCompactTimerIdleRecording1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerIdle, 0, false, true), false)
}

func BenchmarkDrawCompactTimerTicking1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, false), true)
}

func BenchmarkDrawCompactTimerTicking2x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 2, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, false), true)
}

func BenchmarkDrawCompactTimerTicking3x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 3, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, false), true)
}

func BenchmarkDrawCompactTimerTickingRecording1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, true), true)
}

func BenchmarkDrawCompactTimerTickingRecording2x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 2, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, true), true)
}

func BenchmarkDrawCompactTimerTickingRecording3x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 3, compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, true), true)
}

func BenchmarkDrawCompactTimerPaused1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerPaused, 5*time.Minute, false, false), false)
}

func BenchmarkDrawCompactTimerPausedRecording1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerPaused, 5*time.Minute, false, true), false)
}

func BenchmarkDrawCompactTimerDone1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerIdle, 0, true, false), false)
}

func BenchmarkDrawCompactTimerDoneRecording1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, compactTimerBenchFrame(TimerIdle, 0, true, true), false)
}

func BenchmarkDrawTimerPanelIdle1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, timerPanelBenchFrame(TimerIdle, 0, false), false)
}

func BenchmarkDrawTimerPanelIdle2x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 2, timerPanelBenchFrame(TimerIdle, 0, false), false)
}

func BenchmarkDrawTimerPanelIdle3x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 3, timerPanelBenchFrame(TimerIdle, 0, false), false)
}

func BenchmarkDrawTimerPanelTicking1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, timerPanelBenchFrame(TimerRunning, 5*time.Minute, false), true)
}

func BenchmarkDrawTimerPanelTicking2x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 2, timerPanelBenchFrame(TimerRunning, 5*time.Minute, false), true)
}

func BenchmarkDrawTimerPanelTicking3x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 3, timerPanelBenchFrame(TimerRunning, 5*time.Minute, false), true)
}

func BenchmarkDrawTimerPanelPaused1x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 1, timerPanelBenchFrame(TimerPaused, 5*time.Minute, false), false)
}

func BenchmarkDrawTimerPanelPaused2x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 2, timerPanelBenchFrame(TimerPaused, 5*time.Minute, false), false)
}

func BenchmarkDrawTimerPanelPaused3x(b *testing.B) {
	benchmarkDrawTimerFrame(b, 3, timerPanelBenchFrame(TimerPaused, 5*time.Minute, false), false)
}

func BenchmarkMorphClockToTimer144Hz1x(b *testing.B) {
	benchmarkMorphClockTimer(b, 1, time.Second/144)
}

func BenchmarkMorphClockToTimer144Hz2x(b *testing.B) {
	benchmarkMorphClockTimer(b, 2, time.Second/144)
}

func benchmarkMorphClockTimer(b *testing.B, scale int32, interval time.Duration) {
	b.Helper()
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	frames := morphFrameCount(interval)
	base := testBase
	clockFrame := targetFrame(ModeClock, base)
	timerFrame := compactTimerBenchFrame(TimerRunning, 5*time.Minute, false, false)
	var cache mediaTextCache
	var geometry Geometry
	for iteration := -1; iteration < b.N; iteration++ {
		if iteration == 0 {
			b.ReportAllocs()
			b.ResetTimer()
		}
		geometry = Geometry{duration: MorphDuration, wsDuration: WorkspaceMorphDuration}
		geometry.SetMode(ModeClock, base)
		geometry.SetMode(ModeTimer, base)
		for frameIndex := 1; frameIndex <= frames; frameIndex++ {
			now := base.Add(time.Duration(frameIndex) * interval)
			geometry.StepAt(now)
			frame := timerFrame
			frame.Now = now
			frame.PillW = geometry.W
			frame.PillH = geometry.H
			frame.PillRadius = geometry.Radius
			benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
		}
		geometry = Geometry{duration: MorphDuration, wsDuration: WorkspaceMorphDuration}
		geometry.SetMode(ModeTimer, base)
		geometry.SetMode(ModeClock, base)
		for frameIndex := 1; frameIndex <= frames; frameIndex++ {
			now := base.Add(time.Duration(frameIndex) * interval)
			geometry.StepAt(now)
			frame := clockFrame
			frame.Now = now
			frame.PillW = geometry.W
			frame.PillH = geometry.H
			frame.PillRadius = geometry.Radius
			benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
		}
	}
}

func clockBenchFrame() Frame {
	status := CompactStatus{Recording: true}
	target := targetPillForPanelStatus(ModeClock, PanelNone, 0, status, 0)
	frame := targetFrame(ModeClock, testBase)
	frame.PillW, frame.PillH, frame.PillRadius = target.w, target.h, target.r
	frame.Recording = true
	return frame
}

func clockElapsedBenchFrame() Frame {
	status := CompactStatus{Recording: true, ElapsedKnown: true}
	target := targetPillForPanelStatus(ModeClock, PanelNone, 0, status, 0)
	frame := targetFrame(ModeClock, testBase)
	frame.PillW, frame.PillH, frame.PillRadius = target.w, target.h, target.r
	frame.Recording = true
	frame.RecordingElapsedKnown = true
	frame.RecordingElapsed = 12*time.Minute + 34*time.Second
	return frame
}

func expandedBenchFrame() Frame {
	frame := targetFrame(ModeExpanded, testBase)
	frame.Recording = true
	frame.Hover = HitPlayPause
	frame.Media = MediaInfo{
		Title:   "Island feasibility benchmark track title",
		Artist:  "OBAR Systems",
		Playing: true,
		Visible: true,
	}
	return frame
}

func BenchmarkDrawClock1x(b *testing.B) {
	benchmarkDraw(b, 1)
}

func BenchmarkDrawClock2x(b *testing.B) {
	benchmarkDraw(b, 2)
}

func BenchmarkDrawClock3x(b *testing.B) {
	benchmarkDraw(b, 3)
}

func benchmarkDraw(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	frame := clockBenchFrame()
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkDrawClockElapsed1x(b *testing.B) { benchmarkDrawClockElapsed(b, 1) }
func BenchmarkDrawClockElapsed2x(b *testing.B) { benchmarkDrawClockElapsed(b, 2) }

func benchmarkDrawClockElapsed(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	frame := clockElapsedBenchFrame()
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func workspaceBenchFrame(scale int32, count, focus, idx int, recording bool) Frame {
	workspaces := make([]Workspace, count)
	for i := range workspaces {
		workspaces[i] = Workspace{ID: uint64(100 + i*7), Idx: i + 1, Label: string(rune('A' + i%26))}
	}
	workspaces[focus].Focused = true
	workspaces[focus].Active = true
	workspaces[focus].Idx = idx
	var geometry Geometry
	geometry.SetWorkspacesAnimated(workspaces, false, testBase)
	status := CompactStatus{Recording: recording}
	target := targetPillForPanelStatus(ModeWorkspace, PanelNone, count, status, 0)
	frame := Frame{
		Mode:              ModeWorkspace,
		Now:               testBase,
		Recording:         recording,
		Workspaces:        workspaces,
		WorkspaceDots:     geometry.WorkspaceDots,
		WorkspaceDotCount: geometry.WorkspaceDotCount,
		WorkspaceSelected: geometry.WorkspaceSelected,
		WorkspaceWindow:   geometry.WorkspaceWindow,
		PillW:             target.w,
		PillH:             target.h,
		PillRadius:        target.r,
	}
	if recording {
		frame.RecordingPID = 42
		frame.RecordingStartTicks = 99
	}
	return frame
}

func BenchmarkDrawWorkspaceSmall1x(b *testing.B) {
	benchmarkDrawWorkspace(b, 1, workspaceBenchFrame(1, 4, 1, 2, true))
}

func BenchmarkDrawWorkspaceSmall2x(b *testing.B) {
	benchmarkDrawWorkspace(b, 2, workspaceBenchFrame(2, 4, 1, 2, true))
}

func BenchmarkDrawWorkspaceOverflow1x(b *testing.B) {
	benchmarkDrawWorkspace(b, 1, workspaceBenchFrame(1, 30, 20, 21, true))
}

func BenchmarkDrawWorkspaceOverflow2x(b *testing.B) {
	benchmarkDrawWorkspace(b, 2, workspaceBenchFrame(2, 30, 20, 21, true))
}

func benchmarkDrawWorkspace(b *testing.B, scale int32, frame Frame) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeWorkspace)
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkDrawOSDRecording1x(b *testing.B) { benchmarkDrawOSDRecording(b, 1) }
func BenchmarkDrawOSDRecording2x(b *testing.B) { benchmarkDrawOSDRecording(b, 2) }

func benchmarkDrawOSDRecording(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeOSD)
	status := CompactStatus{Recording: true}
	target := targetPillForPanelStatus(ModeOSD, PanelNone, 0, status, 0)
	frame := Frame{
		Mode:      ModeOSD,
		Now:       testBase,
		Recording: true,
		OSD:       OSDLevel{Kind: OSDVolume, Percent: 150},
		PillW:     target.w, PillH: target.h, PillRadius: target.r,
	}
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func benchmarkDrawCompactMedia(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeMedia)
	frame := targetFrame(ModeMedia, testBase)
	frame.Media = MediaInfo{
		Title: "Island feasibility benchmark track title", Artist: "OBAR Systems",
		Playing: true, Visible: true, CanControl: true, CanPlay: true, CanPause: true,
		TrackGeneration: 1,
	}
	frame.EQElapsed = 7 * theme.IslandEQInterval
	frame.Artwork = benchArtwork(scale)
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		frame.EQElapsed += theme.IslandEQInterval
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func benchmarkDrawExpandedArt(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeExpanded)
	frame := targetFrame(ModeExpanded, testBase)
	frame.Media = MediaInfo{
		Title: "Island feasibility benchmark track title", Artist: "OBAR Systems", Album: "Bench",
		Playing: true, Visible: true, Length: 5 * time.Minute,
		CanControl: true, CanPlay: true, CanPause: true, CanGoNext: true, CanGoPrevious: true, CanSeek: true,
		TrackGeneration: 1,
	}
	frame.MediaPosKnown = true
	frame.MediaPosition = 93 * time.Second
	frame.EQElapsed = 7 * theme.IslandEQInterval
	frame.Artwork = benchArtwork(scale)
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		frame.EQElapsed += theme.IslandEQInterval
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func benchArtwork(scale int32) *Artwork {
	return &Artwork{
		Large: makeTestNRGBA(int(theme.IslandMediaArtSize * scale)),
		Small: makeTestNRGBA(int(theme.IslandCompactArtSize * scale)),
	}
}

func BenchmarkDrawCompactMediaEQ1x(b *testing.B) { benchmarkDrawCompactMedia(b, 1) }
func BenchmarkDrawCompactMediaEQ2x(b *testing.B) { benchmarkDrawCompactMedia(b, 2) }
func BenchmarkDrawCompactMediaEQ3x(b *testing.B) { benchmarkDrawCompactMedia(b, 3) }

func BenchmarkDrawExpandedMediaArtEQ1x(b *testing.B) { benchmarkDrawExpandedArt(b, 1) }
func BenchmarkDrawExpandedMediaArtEQ2x(b *testing.B) { benchmarkDrawExpandedArt(b, 2) }
func BenchmarkDrawExpandedMediaArtEQ3x(b *testing.B) { benchmarkDrawExpandedArt(b, 3) }

func BenchmarkDrawExpandedMedia1x(b *testing.B) {
	benchmarkDrawExpanded(b, 1)
}

func BenchmarkDrawExpandedMedia2x(b *testing.B) {
	benchmarkDrawExpanded(b, 2)
}

func BenchmarkDrawExpandedMedia3x(b *testing.B) {
	benchmarkDrawExpanded(b, 3)
}

func benchmarkDrawExpanded(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeExpanded)
	frame := expandedBenchFrame()
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkMorphClockToOSD60Hz1x(b *testing.B) {
	benchmarkMorph(b, 1, ModeOSD, time.Second/60)
}

func BenchmarkMorphClockToOSD60Hz2x(b *testing.B) {
	benchmarkMorph(b, 2, ModeOSD, time.Second/60)
}

func BenchmarkMorphClockToOSD144Hz1x(b *testing.B) {
	benchmarkMorph(b, 1, ModeOSD, time.Second/144)
}

func BenchmarkMorphClockToOSD144Hz2x(b *testing.B) {
	benchmarkMorph(b, 2, ModeOSD, time.Second/144)
}

func BenchmarkMorphCompactToExpanded144Hz1x(b *testing.B) {
	benchmarkMorph(b, 1, ModeExpanded, time.Second/144)
}

func BenchmarkMorphCompactToExpanded144Hz2x(b *testing.B) {
	benchmarkMorph(b, 2, ModeExpanded, time.Second/144)
}

func BenchmarkWallpaperSettled1x(b *testing.B) {
	benchmarkWallpaperDraw(b, 1, false)
}

func BenchmarkWallpaperSettled2x(b *testing.B) {
	benchmarkWallpaperDraw(b, 2, false)
}

func BenchmarkWallpaperScrolling1x(b *testing.B) {
	benchmarkWallpaperDraw(b, 1, true)
}

func BenchmarkWallpaperScrolling2x(b *testing.B) {
	benchmarkWallpaperDraw(b, 2, true)
}

func benchmarkWallpaperDraw(b *testing.B, scale int32, scrolling bool) {
	b.Helper()
	faces := testFaces(b, scale)
	items := make([]WallpaperItem, 10)
	for i := range items {
		name := "wallpaper-benchmark-file-" + string(rune('a'+i)) + ".png"
		items[i] = WallpaperItem{Path: "/pictures/" + name, Name: name, Size: int64(100 + i), ModTime: int64(1000 + i)}
	}
	state := newWallpaperState(1)
	state.scanning = false
	state.setItems(items, items[0].Path)
	state.updateCaptions(faces, scale, int32(theme.IslandWallpaperFocalWidth), int32(theme.IslandWallpaperSideWidth))
	preview := makeWallpaperTestPreview(scale)
	for _, item := range items {
		state.previews[wallPaperKeyFor(item, scale)] = preview
	}
	if scrolling {
		state.animation = wallpaperAnimation{active: true, from: 1.4, started: testBase}
	}
	snap := state.snapshot(testBase, scale, false, "")
	snap.Visible = true
	frame := wallpaperTestFrame(scale, snap)
	width, height := WideWidth*scale, WideHeight*scale
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkMorphCompactToExpanded240Hz2x(b *testing.B) {
	benchmarkMorph(b, 2, ModeExpanded, time.Second/240)
}

func BenchmarkDrawClockElapsedTicking1x(b *testing.B) { benchmarkDrawClockElapsedTicking(b, 1) }
func BenchmarkDrawClockElapsedTicking2x(b *testing.B) { benchmarkDrawClockElapsedTicking(b, 2) }

func benchmarkDrawClockElapsedTicking(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	frame := clockElapsedBenchFrame()
	var cache mediaTextCache
	benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		frame.RecordingElapsed = time.Duration(iteration%3500) * time.Second
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkDrawOSDChangingPercent1x(b *testing.B) { benchmarkDrawOSDChangingPercent(b, 1) }
func BenchmarkDrawOSDChangingPercent2x(b *testing.B) { benchmarkDrawOSDChangingPercent(b, 2) }

func benchmarkDrawOSDChangingPercent(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeOSD)
	status := CompactStatus{Recording: true}
	target := targetPillForPanelStatus(ModeOSD, PanelNone, 0, status, 0)
	frame := Frame{
		Mode:      ModeOSD,
		Now:       testBase,
		Recording: true,
		OSD:       OSDLevel{Kind: OSDVolume, Percent: 100},
		PillW:     target.w, PillH: target.h, PillRadius: target.r,
	}
	var cache mediaTextCache
	for _, sample := range []int{100, 23, 45, 67, 89} {
		frame.OSD.Percent = sample
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		frame.OSD.Percent = iteration % 201
		benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
	}
}

func BenchmarkMorphClockToMedia144Hz1x(b *testing.B) {
	benchmarkMorph(b, 1, ModeMedia, time.Second/144)
}

func BenchmarkMorphClockToMedia144Hz2x(b *testing.B) {
	benchmarkMorph(b, 2, ModeMedia, time.Second/144)
}

func benchmarkMorph(b *testing.B, scale int32, target Mode, interval time.Duration) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, target)
	frames := morphFrameCount(interval)
	base := testBase
	targetFrameBase := targetFrame(target, base)
	if target == ModeOSD {
		targetFrameBase.OSD = OSDLevel{Kind: OSDVolume, Percent: 150}
	} else {
		targetFrameBase.Recording = true
		targetFrameBase.Hover = HitPlayPause
		targetFrameBase.Media = MediaInfo{
			Title:   "Island feasibility benchmark track title",
			Artist:  "OBAR Systems",
			Playing: true,
			Visible: true,
		}
	}
	var cache mediaTextCache
	var geometry Geometry
	for iteration := -1; iteration < b.N; iteration++ {
		if iteration == 0 {
			b.ReportAllocs()
			b.ResetTimer()
		}
		geometry = Geometry{duration: MorphDuration, wsDuration: WorkspaceMorphDuration}
		geometry.SetMode(ModeClock, base)
		geometry.SetMode(target, base)
		for frameIndex := 1; frameIndex <= frames; frameIndex++ {
			now := base.Add(time.Duration(frameIndex) * interval)
			geometry.StepAt(now)
			frame := targetFrameBase
			frame.Now = now
			frame.EQElapsed += interval
			frame.PillW = geometry.W
			frame.PillH = geometry.H
			frame.PillRadius = geometry.Radius
			benchSinkHits = drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
		}
	}
}
