package island

import (
	"math"
	"testing"
	"time"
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

func benchmarkDraw(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeClock)
	frame := clockBenchFrame()
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = Draw(pixels, width, height, stride, scale, frame, faces)
	}
}

func BenchmarkDrawExpandedMedia1x(b *testing.B) {
	benchmarkDrawExpanded(b, 1)
}

func BenchmarkDrawExpandedMedia2x(b *testing.B) {
	benchmarkDrawExpanded(b, 2)
}

func benchmarkDrawExpanded(b *testing.B, scale int32) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, ModeExpanded)
	frame := expandedBenchFrame()
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = Draw(pixels, width, height, stride, scale, frame, faces)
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
	benchmarkMorphStyle(b, StyleFloating, 2, ModeExpanded, time.Second/144)
}

func BenchmarkDrawNotchClock1x(b *testing.B) {
	benchmarkDrawStyle(b, StyleNotch, 1, ModeClock)
}

func BenchmarkDrawNotchClock2x(b *testing.B) {
	benchmarkDrawStyle(b, StyleNotch, 2, ModeClock)
}

func BenchmarkDrawNotchClock3x(b *testing.B) {
	benchmarkDrawStyle(b, StyleNotch, 3, ModeClock)
}

func BenchmarkDrawNotchExpandedMedia2x(b *testing.B) {
	benchmarkDrawStyle(b, StyleNotch, 2, ModeExpanded)
}

func BenchmarkDrawNotchExpandedMedia3x(b *testing.B) {
	benchmarkDrawStyle(b, StyleNotch, 3, ModeExpanded)
}

func BenchmarkMorphNotchCompactToExpanded144Hz1x(b *testing.B) {
	benchmarkMorphStyle(b, StyleNotch, 1, ModeExpanded, time.Second/144)
}

func BenchmarkMorphNotchCompactToExpanded144Hz2x(b *testing.B) {
	benchmarkMorphStyle(b, StyleNotch, 2, ModeExpanded, time.Second/144)
}

func BenchmarkMorphNotchCompactToExpanded240Hz2x(b *testing.B) {
	benchmarkMorphStyle(b, StyleNotch, 2, ModeExpanded, time.Second/240)
}

func benchmarkDrawStyle(b *testing.B, style Style, scale int32, mode Mode) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, mode)
	target := targetPillForStyle(mode, style)
	var frame Frame
	if mode == ModeExpanded {
		frame = expandedBenchFrame()
	} else {
		frame = clockBenchFrame()
	}
	frame.Style = style
	frame.PillW = target.w
	frame.PillH = target.h
	frame.PillRadius = target.r
	frame.EarRadius = target.earR
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		benchSinkHits = Draw(pixels, width, height, stride, scale, frame, faces)
	}
}

func benchmarkMorph(b *testing.B, scale int32, target Mode, interval time.Duration) {
	benchmarkMorphStyle(b, StyleFloating, scale, target, interval)
}

func benchmarkMorphStyle(b *testing.B, style Style, scale int32, target Mode, interval time.Duration) {
	faces := testFaces(b, scale)
	pixels, width, height, stride := benchBuffer(scale, target)
	frames := morphFrameCount(interval)
	base := testBase
	targetFrameBase := targetFrame(target, base)
	targetFrameBase.Style = style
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
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		geometry := NewGeometryWithStyle(style)
		geometry.SetMode(ModeClock, base)
		geometry.SetMode(target, base)
		for frameIndex := 1; frameIndex <= frames; frameIndex++ {
			now := base.Add(time.Duration(frameIndex) * interval)
			geometry.StepAt(now)
			frame := targetFrameBase
			frame.Now = now
			frame.PillW = geometry.W
			frame.PillH = geometry.H
			frame.PillRadius = geometry.Radius
			frame.EarRadius = geometry.EarRadius
			benchSinkHits = Draw(pixels, width, height, stride, scale, frame, faces)
		}
	}
}
