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

func clockBenchFrame() Frame {
	frame := targetFrame(ModeClock, testBase)
	frame.Recording = true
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
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		geometry := NewGeometry()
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
