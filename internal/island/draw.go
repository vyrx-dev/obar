package island

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// HitTarget is one interactive region of the pill.
type HitTarget uint8

const (
	HitNone HitTarget = iota
	HitPill
	HitRecording
	HitPrev
	HitPlayPause
	HitNext
	HitSeek
	HitWallpaperToggle
	HitWallpaperField
	HitWallpaperClear
	HitWallpaperCard
	HitTimerPreset5
	HitTimerPreset15
	HitTimerPreset25
	HitTimerPauseResume
	HitTimerCancel
)

// Aliases keep the search field target name readable at call sites.
const HitWallpaperSearch = HitWallpaperField

// HitRects holds the exact surface-local logical hit rectangles computed by
// the last Draw call. It is returned by value so the hot draw loop allocates
// nothing for hit testing.
type HitRects struct {
	Pill                wl.InputRect
	Mode                Mode
	Panel               PanelKind
	Recording           wl.InputRect
	HasRecording        bool
	RecordingPID        int
	RecordingStartTicks uint64
	Seek                wl.InputRect
	Track               wl.InputRect
	HasSeek             bool
	SeekEnabled         bool
	MediaGeneration     uint64
	Prev                wl.InputRect
	PlayPause           wl.InputRect
	Next                wl.InputRect
	HasTransport        bool

	// Wallpaper carousel hits. The five card rectangles are ordered for slots
	// -2..2 and are already clipped to the visible carousel clip.
	WallpaperMode      bool
	WallpaperSession   uint64
	WallpaperRevision  uint64
	HasWallpaperSearch bool
	WallpaperToggle    wl.InputRect
	WallpaperField     wl.InputRect
	WallpaperClear     wl.InputRect
	WallpaperCards     [5]wl.InputRect
	WallpaperPaths     [5]string

	// Expanded timer control hits. TimerPanel is true only while the settled
	// timer card exposes actionable buttons in this frame.
	TimerPanel         bool
	TimerGeneration    uint64
	TimerPhase         TimerPhase
	TimerDone          bool
	TimerPreset5       wl.InputRect
	TimerPreset15      wl.InputRect
	TimerPreset25      wl.InputRect
	TimerPrimary       wl.InputRect
	TimerPrimaryResume bool
	TimerCancel        wl.InputRect
}

// TargetAt resolves one surface-local logical point to its interactive target.
// Priority is recording, seek, transport, wallpaper, timer, then the pill.
func (h HitRects) TargetAt(x, y int32) HitTarget {
	if h.HasRecording && containsPoint(h.Recording, x, y) {
		return HitRecording
	}
	if h.HasSeek && containsPoint(h.Seek, x, y) {
		return HitSeek
	}
	if h.HasTransport {
		switch {
		case containsPoint(h.Prev, x, y):
			return HitPrev
		case containsPoint(h.PlayPause, x, y):
			return HitPlayPause
		case containsPoint(h.Next, x, y):
			return HitNext
		}
	}
	if h.WallpaperMode && h.HasWallpaperSearch {
		if containsPoint(h.WallpaperClear, x, y) {
			return HitWallpaperClear
		}
		if containsPoint(h.WallpaperField, x, y) {
			return HitWallpaperField
		}
		if containsPoint(h.WallpaperToggle, x, y) {
			return HitWallpaperToggle
		}
		for _, card := range h.WallpaperCards {
			if containsPoint(card, x, y) {
				return HitWallpaperCard
			}
		}
	}
	if h.TimerPanel {
		switch {
		case containsPoint(h.TimerPreset5, x, y):
			return HitTimerPreset5
		case containsPoint(h.TimerPreset15, x, y):
			return HitTimerPreset15
		case containsPoint(h.TimerPreset25, x, y):
			return HitTimerPreset25
		case containsPoint(h.TimerPrimary, x, y):
			return HitTimerPauseResume
		case containsPoint(h.TimerCancel, x, y):
			return HitTimerCancel
		}
	}
	if !containsPoint(h.Pill, x, y) {
		return HitNone
	}
	return HitPill
}

func containsPoint(rect wl.InputRect, x, y int32) bool {
	if rect.Width <= 0 || rect.Height <= 0 {
		return false
	}
	return x >= rect.X && y >= rect.Y && x < rect.X+rect.Width && y < rect.Y+rect.Height
}

// Frame is the immutable input to Draw. Geometry values are logical pixels.
type Frame struct {
	Mode                        Mode
	Panel                       PanelKind
	Now                         time.Time
	Recording                   bool
	OSD                         OSDLevel
	Workspaces                  []Workspace
	WorkspaceDots               [maxCompactWorkspaces]WorkspaceDot
	WorkspaceDotCount           int
	WorkspaceSelected           int
	Media                       MediaInfo
	Artwork                     *Artwork
	PreparedMediaText           bool
	PreparedClockText           string
	RecordingElapsed            time.Duration
	RecordingElapsedKnown       bool
	PreparedRecordingElapsed    string
	PreparedRecordingElapsedBuf [20]byte
	PreparedRecordingElapsedLen uint8
	PreparedWorkspaceIndex      string
	PreparedOSDText             string
	PreparedDateText            string
	WorkspaceWindow             WorkspaceWindowInfo
	PreparedCompactTitle        string
	PreparedCompactTruncated    bool
	PreparedCardTitle           string
	PreparedCardSubtitle        string
	PreparedElapsedText         string
	PreparedTotalText           string
	PreparedTitleEmpty          bool
	PreparedTimerTextBuf        [20]byte
	PreparedTimerTextLen        uint8
	PreparedTimerPauseBars      bool
	EQElapsed                   time.Duration
	RecordingPID                int
	RecordingStartTicks         uint64
	MediaPosition               time.Duration
	MediaPosKnown               bool
	MediaScrubbing              bool
	Hover                       HitTarget
	PillW                       float64
	PillH                       float64
	PillRadius                  float64
	Wallpaper                   wallpaperFrame
	Timer                       TimerInfo
	TimerDone                   bool
}

// Glyph constants keep the icon strings allocation-free in the hot draw loop.
// Their codepoints mirror the theme and module glyphs.
type glyphDef struct {
	r rune
	s string
}

var (
	musicNoteGlyph     = glyphDef{'\uF001', "\uF001"}
	osdBrightnessGlyph = glyphDef{'\U000F05A8', "\U000F05A8"}
	osdVolumeGlyph     = glyphDef{'\uF028', "\uF028"}
	osdMuteGlyph       = glyphDef{'\U000F075F', "\U000F075F"}
	prevGlyph          = glyphDef{'\uF048', "\uF048"}
	playGlyph          = glyphDef{'\uF04B', "\uF04B"}
	pauseGlyph         = glyphDef{'\uF04C', "\uF04C"}
	nextGlyph          = glyphDef{'\uF051', "\uF051"}
)

const (
	expandedPadX         = 20.0
	expandedTopInset     = 10.0
	expandedTopRowHeight = 22.0
	expandedButtonWidth  = 36.0
	expandedButtonHeight = 28.0
	expandedButtonGap    = 8.0
	expandedBottomInset  = 12.0
	expandedTitleTop     = 40.0
	expandedTitleHeight  = 16.0
	expandedArtistTop    = 56.0
	expandedArtistHeight = 14.0
)

type floatRect struct {
	x, y, w, h float64
}

func (r floatRect) logical() wl.InputRect {
	return wl.InputRect{
		X:      int32(math.Round(r.x)),
		Y:      int32(math.Round(r.y)),
		Width:  maxInt32(int32(math.Round(r.w)), 0),
		Height: maxInt32(int32(math.Round(r.h)), 0),
	}
}

func (r floatRect) physical(scale int32) wl.InputRect {
	return wl.InputRect{
		X:      int32(math.Round(r.x * float64(scale))),
		Y:      int32(math.Round(r.y * float64(scale))),
		Width:  maxInt32(int32(math.Round(r.w*float64(scale))), 0),
		Height: maxInt32(int32(math.Round(r.h*float64(scale))), 0),
	}
}

func maxInt32(v, floor int32) int32 {
	if v < floor {
		return floor
	}
	return v
}

type pillMetrics struct {
	pillX, pillY        float64
	pillW, pillH, pillR float64
}

func metricsFor(frame Frame, width, scale int32) pillMetrics {
	if scale < 1 {
		scale = 1
	}
	surfaceW := float64(width) / float64(scale)
	return pillMetrics{
		pillX: (surfaceW - frame.PillW) / 2,
		pillY: float64(TopMargin),
		pillW: frame.PillW,
		pillH: frame.PillH,
		pillR: frame.PillRadius,
	}
}

// Draw paints one floating-pill island frame into an ARGB8888 buffer and
// returns its exact hit rectangles. A cold standalone call uses a stack text
// cache; warmed callers can supply a caller-owned cache via drawWithCache.
func Draw(pixels []byte, width, height, stride, scale int32, frame Frame, faces *render.FaceSet) HitRects {
	var cache mediaTextCache
	return drawWithCache(pixels, width, height, stride, scale, frame, faces, &cache)
}

func drawWithCache(pixels []byte, width, height, stride, scale int32, frame Frame, faces *render.FaceSet, cache *mediaTextCache) HitRects {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Clear()
	if scale < 1 {
		scale = 1
	}
	if frame.PillW <= 0 || frame.PillH <= 0 {
		target := frameTargetPill(frame, 0)
		frame.PillW, frame.PillH, frame.PillRadius = target.w, target.h, target.r
	}
	if !frame.PreparedMediaText {
		if cache == nil {
			var local mediaTextCache
			cache = &local
		}
		prepareMediaFrameText(cache, faces, &frame, width, scale)
	}
	m := metricsFor(frame, width, scale)
	physicalPill := pillPhysicalRect(frame.PillW, frame.PillH, width, height, scale)
	content := mediaFrameContent{}
	if frame.Mode == ModeExpanded && effectivePanel(frame) == PanelMedia {
		content = computeMediaFrameContent(faces, frame, m, scale)
	}
	hits := computeHits(m, frame, physicalPill, width, height, scale, faces, content)
	if physicalPill.Width <= 0 || physicalPill.Height <= 0 {
		return hits
	}

	radius := int32(math.Round(m.pillR * float64(scale)))
	bg := theme.WithSurfaceOpacity(theme.OSDCapsuleBackground)
	canvas.FillAndStrokeRoundRect(physicalPill.X, physicalPill.Y, physicalPill.Width, physicalPill.Height,
		radius, radius, radius, radius, scale, bg, theme.MenuDivider)
	canvas.SetClip(physicalPill.X, physicalPill.Y, physicalPill.Width, physicalPill.Height)

	if faces == nil || faces.Primary == nil {
		return hits
	}
	if frame.Mode != ModeExpanded {
		layout := compactLayoutForMetrics(frame.Mode, m, frameCompactStatus(frame))
		primaryM := m
		primaryM.pillW = layout.primaryWidth
		if layout.recording {
			primaryWidth := physicalPill.Width - int32(layout.clearance)*scale
			if primaryWidth < 0 {
				primaryWidth = 0
			}
			canvas.SetClip(physicalPill.X, physicalPill.Y, primaryWidth, physicalPill.Height)
		}
		switch frame.Mode {
		case ModeWorkspace:
			drawCompactWorkspaces(canvas, faces, scale, m, physicalPill, frame)
		case ModeMedia:
			drawCompactMedia(canvas, faces, scale, primaryM, frame)
		case ModeOSD:
			drawCompactOSD(canvas, faces, scale, m, frame)
		case ModeTimer:
			drawCompactTimer(canvas, faces, scale, m, layout, frame)
		default:
			drawCompactClock(canvas, faces, scale, m, frame)
		}
		canvas.ClearClip()
		canvas.SetClip(physicalPill.X, physicalPill.Y, physicalPill.Width, physicalPill.Height)
		if frame.Recording {
			drawRecordingDot(canvas, scale, m)
		}
		if frame.TimerDone && (frame.Mode == ModeClock || frame.Mode == ModeMedia) && frame.Panel == PanelNone {
			drawTimerDoneCue(canvas, scale, m)
		}
	} else {
		panel := effectivePanel(frame)
		switch panel {
		case PanelWallpaper:
			drawWallpaperPanel(canvas, faces, scale, m, frame, width, height)
		case PanelTimer:
			drawTimerPanel(canvas, faces, scale, m, frame, width, height)
		case PanelQuick, PanelNotifications:
			drawPlaceholderPanel(canvas, faces, scale, m, frame, panel)
		default:
			drawExpandedMedia(canvas, faces, scale, m, frame, content)
		}
	}
	return hits
}

func compactRecordingCenter(m pillMetrics) (float64, float64) {
	return m.pillX + m.pillW - float64(theme.IslandCompactRecordingInset), m.pillY + m.pillH/2
}

func drawRecordingDot(canvas *render.Canvas, scale int32, m pillMetrics) {
	centerXLogical, centerYLogical := compactRecordingCenter(m)
	centerX := px(centerXLogical, scale)
	centerY := px(centerYLogical, scale)
	radius := int32(math.Round(float64(theme.IslandCompactRecordingDotRadius) * float64(scale)))
	if radius < 1 {
		radius = 1
	}
	canvas.FillCircle(centerX, centerY, radius, theme.RecordingDot)
}

// effectivePanel resolves the drawn panel: ModeExpanded with no explicit panel
// keeps the historical Media default for existing callers and tests.
func effectivePanel(frame Frame) PanelKind {
	if frame.Mode == ModeExpanded && frame.Panel == PanelNone {
		return PanelMedia
	}
	return frame.Panel
}

// mediaFrameContent is the per-frame expanded media layout and formatted
// timeline strings computed once in Draw and reused by hit testing and paint.
type mediaFrameContent struct {
	layout      mediaCardLayout
	elapsedText string
	totalText   string
	hasLayout   bool
}

func computeMediaFrameContent(faces *render.FaceSet, frame Frame, m pillMetrics, scale int32) mediaFrameContent {
	elapsedText, totalText := mediaTimelineTexts(frame)
	slot := mediaTimestampSlot(faces, elapsedText, totalText, scale)
	return mediaFrameContent{
		layout:      layoutMediaCard(m, slot),
		elapsedText: elapsedText,
		totalText:   totalText,
		hasLayout:   true,
	}
}

func mediaCardLayoutFor(faces *render.FaceSet, frame Frame, m pillMetrics, scale int32) mediaCardLayout {
	return computeMediaFrameContent(faces, frame, m, scale).layout
}

func mediaTimelineTexts(frame Frame) (elapsed, total string) {
	if frame.PreparedMediaText {
		return frame.PreparedElapsedText, frame.PreparedTotalText
	}
	return mediaTimelineTextsFor(frame.Media.Length, frame.MediaPosition, frame.MediaPosKnown)
}

func expandedMediaGeometrySettled(frame Frame) bool {
	target := frameTargetPill(frame, 0)
	const epsilon = 0.01
	return math.Abs(frame.PillW-target.w) < epsilon &&
		math.Abs(frame.PillH-target.h) < epsilon &&
		math.Abs(frame.PillRadius-target.r) < epsilon
}

func computeHits(m pillMetrics, frame Frame, physicalPill wl.InputRect, width, height, scale int32, faces *render.FaceSet, content mediaFrameContent) HitRects {
	hits := HitRects{Mode: frame.Mode, Panel: frame.Panel, MediaGeneration: frame.Media.TrackGeneration}
	if pill, ok := wl.OutwardLogicalRect(physicalPill.X, physicalPill.Y, physicalPill.Width, physicalPill.Height, scale); ok {
		hits.Pill = pill
	}
	if frame.Mode == ModeExpanded {
		panel := effectivePanel(frame)
		switch panel {
		case PanelMedia:
			if !content.hasLayout {
				content = computeMediaFrameContent(faces, frame, m, scale)
			}
			layout := content.layout
			settled := expandedMediaGeometrySettled(frame)
			if layout.fits && settled && frame.Media.Visible {
				hits.HasTransport = true
				hits.Prev = layout.prev.logical()
				hits.PlayPause = layout.playPause.logical()
				hits.Next = layout.next.logical()
				hits.HasSeek = true
				hits.SeekEnabled = mediaSeekEnabled(frame.Media)
				hits.Seek = layout.seek.logical()
				hits.Track = layout.track.logical()
			}
		case PanelWallpaper:
			surfaceLogical := float64(width) / float64(maxInt32(scale, 1))
			computeWallpaperHits(&hits, frame, surfaceLogical, scale)
		case PanelTimer:
			computeTimerHits(&hits, frame, m, width, height, scale)
		}
		return hits
	}
	if frame.Recording && frame.Panel == PanelNone {
		centerX, centerY := compactRecordingCenter(m)
		half := float64(theme.IslandCompactRecordingHitSize) / 2
		hits.HasRecording = true
		hits.Recording = (floatRect{
			x: centerX - half,
			y: centerY - half,
			w: float64(theme.IslandCompactRecordingHitSize),
			h: float64(theme.IslandCompactRecordingHitSize),
		}).logical()
		hits.RecordingPID = frame.RecordingPID
		hits.RecordingStartTicks = frame.RecordingStartTicks
	}
	return hits
}

func tabularAdvance(faces *render.FaceSet, r rune, cell int32) int32 {
	if r >= '0' && r <= '9' {
		return cell
	}
	if w := measureRuneBold(faces, r); w > 0 {
		return w
	}
	return 0
}

func tabularDigitCell(faces *render.FaceSet) int32 {
	var cell int32
	for r := rune('0'); r <= '9'; r++ {
		if w := measureRuneBold(faces, r); w > cell {
			cell = w
		}
	}
	return cell
}

func tabularTextWidth(faces *render.FaceSet, text string, cell int32) int32 {
	var width int32
	for _, r := range text {
		width += tabularAdvance(faces, r, cell)
	}
	return width
}

// drawTabularBold paints text with fixed digit columns so changing digits never
// jitter. It only emits ASCII digit/colon slices and allocates nothing.
func drawTabularBold(canvas *render.Canvas, faces *render.FaceSet, x, baseline int32, text string, fg color.RGBA, cell int32) int32 {
	pen := x
	for index := 0; index < len(text); index++ {
		b := text[index]
		var r rune
		if b < utf8.RuneSelf {
			r = rune(b)
		} else {
			rr, size := utf8.DecodeRuneInString(text[index:])
			r = rr
			canvas.DrawStringBold(faces, pen, baseline, text[index:index+size], fg)
			pen += tabularAdvance(faces, r, cell)
			index += size - 1
			continue
		}
		canvas.DrawStringBold(faces, pen, baseline, text[index:index+1], fg)
		pen += tabularAdvance(faces, r, cell)
	}
	return pen
}

func drawTabularBoldRight(canvas *render.Canvas, faces *render.FaceSet, rightX, baseline int32, text string, fg color.RGBA, cell int32) {
	width := tabularTextWidth(faces, text, cell)
	drawTabularBold(canvas, faces, rightX-width, baseline, text, fg, cell)
}

func tabularBytesWidth(faces *render.FaceSet, text []byte, cell int32) int32 {
	var width int32
	for _, b := range text {
		width += tabularAdvance(faces, rune(b), cell)
	}
	return width
}

func drawTabularBoldBytes(canvas *render.Canvas, faces *render.FaceSet, x, baseline int32, text []byte, fg color.RGBA, cell int32) int32 {
	pen := x
	for _, b := range text {
		if b < utf8.RuneSelf {
			canvas.DrawStringBold(faces, pen, baseline, asciiGlyphStrings[b], fg)
			pen += tabularAdvance(faces, rune(b), cell)
		}
	}
	return pen
}

func drawTabularBoldRightBytes(canvas *render.Canvas, faces *render.FaceSet, rightX, baseline int32, text []byte, fg color.RGBA, cell int32) {
	width := tabularBytesWidth(faces, text, cell)
	drawTabularBoldBytes(canvas, faces, rightX-width, baseline, text, fg, cell)
}

func clockBaseline(faces *render.FaceSet, top, height int32) int32 {
	return centeredBaseline(faces, top, height, "0123456789:")
}

func drawCompactClock(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	text := frame.PreparedClockText
	if text == "" {
		text = clockText(frame.Now)
	}
	top := px(m.pillY, scale)
	height := px(m.pillH, scale)
	baseline := clockBaseline(faces, top, height)
	cell := tabularDigitCell(faces)
	minLeft := px(m.pillX+4, scale)
	if frame.Recording && frame.RecordingElapsedKnown {
		primaryRight := px(m.pillX+m.pillW-float64(theme.IslandCompactPrimaryClearance), scale)
		clockW := tabularTextWidth(faces, text, cell)
		clockCenter := px(m.pillX+float64(theme.IslandCompactElapsedClockCX), scale)
		clockLeft := clockCenter - clockW/2
		if clockLeft >= minLeft && clockLeft+clockW <= primaryRight {
			drawTabularBold(canvas, faces, clockLeft, baseline, text, theme.ClockForeground, cell)
			targetWidth := float64(theme.IslandCompactElapsedWidth)
			elapsedRight := float64(theme.IslandCompactElapsedRight)
			if frame.RecordingElapsed >= time.Hour {
				targetWidth = float64(theme.IslandCompactElapsedHourWidth)
				elapsedRight = float64(theme.IslandCompactElapsedHourRight)
			}
			// Omit divider and elapsed cleanly until the widened shell fits.
			if m.pillW+0.01 >= targetWidth {
				hasElapsedBytes := frame.PreparedRecordingElapsedLen > 0
				hasElapsedStr := !hasElapsedBytes && frame.PreparedRecordingElapsed != ""
				if hasElapsedBytes || hasElapsedStr {
					divX := px(m.pillX+float64(theme.IslandCompactElapsedDividerX), scale)
					divY := px(m.pillY+float64(theme.IslandCompactElapsedDividerY), scale)
					divH := px(m.pillY+float64(theme.IslandCompactElapsedDividerY+theme.IslandCompactElapsedDividerH), scale) - divY
					divW := scale
					if divW < 1 {
						divW = 1
					}
					canvas.FillRect(divX, divY, divW, divH, theme.MenuDivider)
					right := px(m.pillX+elapsedRight, scale)
					if hasElapsedBytes {
						drawTabularBoldRightBytes(canvas, faces, right, baseline,
							frame.PreparedRecordingElapsedBuf[:frame.PreparedRecordingElapsedLen],
							theme.MenuSecondaryForeground, cell)
					} else {
						drawTabularBoldRight(canvas, faces, right, baseline,
							frame.PreparedRecordingElapsed, theme.MenuSecondaryForeground, cell)
					}
				}
			}
			return
		}
		// Narrow morphs (e.g. 58 px entry): keep HH:MM right-aligned to W-22
		// only when the full string clears the left pill edge cleanly.
		if left := primaryRight - clockW; left >= minLeft {
			drawTabularBold(canvas, faces, left, baseline, text, theme.ClockForeground, cell)
		}
		return
	}
	if frame.Recording {
		// Dot-only fallback: keep 76x28 and right-align HH:MM to W-22,
		// omitting clipped digits on ultra-narrow morph frames.
		right := px(m.pillX+m.pillW-float64(theme.IslandCompactPrimaryClearance), scale)
		clockW := tabularTextWidth(faces, text, cell)
		if left := right - clockW; left >= minLeft {
			drawTabularBold(canvas, faces, left, baseline, text, theme.ClockForeground, cell)
		}
		return
	}
	width := int32(faces.MeasureStringBold(text))
	centerX := px(m.pillX+m.pillW/2, scale) - width/2
	if centerX >= minLeft {
		canvas.DrawStringBold(faces, centerX, baseline, text, theme.ClockForeground)
	}
}

func drawPlainActiveCapsule(canvas *render.Canvas, scale int32, physicalPill wl.InputRect, rowW int32, primaryEnd int32, recording bool, pad int32) {
	activeW := int32(math.Round(wsActiveWidth * float64(scale)))
	activeH := int32(math.Round(wsActiveHeight * float64(scale)))
	if activeW <= 0 || activeH <= 0 {
		return
	}
	X := physicalPill.X
	padNow := pad
	left, right := int32(0), int32(0)
	for {
		left = X + padNow
		right = X + rowW - padNow
		if recording && right > primaryEnd {
			right = primaryEnd
		}
		if right-left >= activeW || padNow == 0 {
			break
		}
		padNow--
	}
	inner := right - left
	if inner <= 0 {
		return
	}
	if activeW > inner {
		activeW = inner
	}
	centerY := physicalPill.Y + physicalPill.Height/2
	x := left + (inner-activeW)/2
	y := centerY - activeH/2
	radius := activeH / 2
	if radius > activeW/2 {
		radius = activeW / 2
	}
	canvas.FillRoundRect(x, y, activeW, activeH, radius, theme.AccentForeground)
}

func drawCompactWorkspaces(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, physicalPill wl.InputRect, frame Frame) {
	info := frame.WorkspaceWindow
	count := frame.WorkspaceDotCount
	var dots [maxCompactWorkspaces]WorkspaceDot
	windowReady := false
	var window []Workspace
	if count > 0 && info.Count == count && info.Start >= 0 && info.Start+info.Count <= len(frame.Workspaces) {
		window = frame.Workspaces[info.Start : info.Start+info.Count]
		windowReady = true
	}
	if count == 0 || info.Count != count {
		info = workspaceWindowInfoFor(frame.Workspaces)
		count = info.Count
		if count == 0 {
			return
		}
		window = frame.Workspaces[info.Start : info.Start+info.Count]
		windowReady = true
	}
	overflow := info.Total > maxCompactWorkspaces
	if windowReady {
		// Raw frames and overflow rows use settled targets directly.
		if frame.WorkspaceDotCount == 0 || overflow {
			for i := 0; i < count; i++ {
				dots[i] = workspaceDotTargetForLayout(window[i], i == info.Selected, overflow, true)
			}
		} else {
			dots = frame.WorkspaceDots
		}
	} else {
		dots = frame.WorkspaceDots
	}

	// Physical row interior derived from the actual painted pill rectangle.
	pillX := physicalPill.X
	pillW := physicalPill.Width
	rowW := pillW
	if frame.Recording {
		rowW -= int32(10) * scale
	}
	if rowW < 0 {
		rowW = 0
	}
	primaryEnd := pillX + pillW
	if frame.Recording {
		primaryEnd = pillX + maxInt32(pillW-int32(theme.IslandCompactPrimaryClearance)*scale, 0)
	}
	pad := int32(math.Round(wsPadX * float64(scale)))
	if pad < 0 {
		pad = 0
	}

	// Capacity is computed in scaled integer units, never from interpolated
	// float widths.
	activeW := int32(math.Round(wsActiveWidth * float64(scale)))
	dotW := int32(math.Round(wsInactiveDiameter * float64(scale)))
	gap := int32(math.Round(wsDotGap * float64(scale)))
	if overflow {
		activeW = int32(math.Round(wsOverflowActiveW * float64(scale)))
		dotW = int32(math.Round(wsInactiveDiameter * float64(scale)))
		gap = int32(math.Round(wsOverflowGap * float64(scale)))
	}
	if info.Selected < 0 {
		activeW = dotW
	}
	padNow := pad
	innerFor := func(p int32) (int32, int32, int32) {
		left := pillX + p
		right := pillX + rowW - p
		if frame.Recording && right > primaryEnd {
			right = primaryEnd
		}
		inner := right - left
		if inner < 0 {
			inner = 0
		}
		return left, right, inner
	}
	left, right, inner := innerFor(padNow)
	if overflow && info.Selected >= 0 && inner < activeW {
		// Narrow entry: keep the plain 14x6 active capsule alone until the
		// 34 px numbered capsule fits.
		drawPlainActiveCapsule(canvas, scale, physicalPill, rowW, primaryEnd, frame.Recording, pad)
		return
	}
	if inner < activeW {
		// Pathological widths: reduce horizontal padding before shrinking the
		// active mark.
		for padNow > 0 && inner < activeW {
			padNow--
			left, right, inner = innerFor(padNow)
		}
		if activeW > inner {
			activeW = inner
		}
		if activeW <= 0 || inner <= 0 {
			return
		}
	}

	capacity := 1
	if activeW > 0 {
		if extra := (inner - activeW) / (dotW + gap); extra > 0 {
			capacity += int(extra)
		}
	}
	if capacity > count {
		capacity = count
	}
	if capacity < 1 {
		capacity = 1
	}

	first, last := 0, count
	anchor := info.Selected
	if anchor < 0 || anchor >= count {
		anchor = first
	}
	for last-first > capacity {
		leftDistance := anchor - first
		rightDistance := (last - 1) - anchor
		if rightDistance >= leftDistance {
			last--
		} else {
			first++
		}
	}
	// If animation became constrained mid-morph, snap the visible row to its
	// settled targets before fitting.
	if windowReady && frame.WorkspaceDotCount != 0 && capacity < count {
		for i := 0; i < count; i++ {
			dots[i] = workspaceDotTargetForLayout(window[i], i == info.Selected, overflow, true)
		}
	}

	leftHidden := overflow && info.Start+first > 0
	rightHidden := overflow && info.Start+last < info.Total
	leftMarker := leftHidden && first < last
	rightMarker := rightHidden && first < last
	if leftMarker && windowReady {
		if first == info.Selected || dots[first].Color == theme.WorkspaceUrgentForeground {
			leftMarker = false
		}
	}
	if rightMarker && windowReady {
		lastIndex := last - 1
		if lastIndex == info.Selected || dots[lastIndex].Color == theme.WorkspaceUrgentForeground {
			rightMarker = false
		}
	}
	if leftMarker && rightMarker && last-first == 1 {
		leftMarker, rightMarker = false, false
	}

	// Clip to the actual interior used for layout.
	canvas.SetClip(left, physicalPill.Y, right-left, physicalPill.Height)

	visibleGaps := last - first - 1
	totalLogical := 0.0
	for i := first; i < last; i++ {
		totalLogical += dots[i].W
	}
	if visibleGaps > 0 {
		gapLogical := wsDotGap
		if overflow {
			gapLogical = wsOverflowGap
		}
		totalLogical += gapLogical * float64(visibleGaps)
	}
	totalPhysical := int32(math.Round(totalLogical * float64(scale)))
	startPhysical := left + (inner-totalPhysical)/2
	if startPhysical < left {
		startPhysical = left
	}
	gapLogical := wsDotGap
	if overflow {
		gapLogical = wsOverflowGap
	}
	centerY := physicalPill.Y + physicalPill.Height/2
	cumulative := 0.0
	for i := first; i < last; i++ {
		dot := dots[i]
		before := cumulative
		after := cumulative + dot.W
		edgeBefore := startPhysical + int32(math.Round(before*float64(scale)))
		edgeAfter := startPhysical + int32(math.Round(after*float64(scale)))
		widthPx := edgeAfter - edgeBefore
		heightPx := int32(math.Round(dot.H * float64(scale)))
		if widthPx > 0 && heightPx > 0 {
			y := centerY - heightPx/2
			replaced := (leftMarker && i == first) || (rightMarker && i == last-1)
			if replaced {
				markerW := int32(math.Round(wsOverflowDot * float64(scale)))
				markerH := markerW
				if markerW < 1 {
					markerW = 1
				}
				if markerH < 1 {
					markerH = 1
				}
				slotCenterX := edgeBefore + widthPx/2
				mx := slotCenterX - markerW/2
				my := centerY - markerH/2
				radius := markerW / 2
				if radius > markerH/2 {
					radius = markerH / 2
				}
				canvas.FillRoundRect(mx, my, markerW, markerH, radius, workspaceInactiveDotColor)
			} else {
				radius := heightPx / 2
				if overflow && i == info.Selected {
					radius = int32(math.Round(theme.IslandWorkspaceOverflowRadius * float64(scale)))
				}
				if radius > heightPx/2 {
					radius = heightPx / 2
				}
				if radius > widthPx/2 {
					radius = widthPx / 2
				}
				canvas.FillRoundRect(edgeBefore, y, widthPx, heightPx, radius, dot.Color)
				if overflow && i == info.Selected && info.SelectedIdx > 0 {
					label := frame.PreparedWorkspaceIndex
					if label != "" {
						maxWidth := int32(theme.IslandCompactMaxElapsedIndexW) * scale
						if int32(faces.MeasureStringBold(label)) <= maxWidth {
							baseline := centeredBaseline(faces, y, heightPx, "0123456789")
							labelWidth := int32(faces.MeasureStringBold(label))
							textX := edgeBefore + (widthPx-labelWidth)/2
							canvas.DrawStringBold(faces, textX, baseline, label, theme.AccentOnStrong)
						}
					}
				}
			}
		}
		cumulative = after + gapLogical
	}
}

func workspaceIsActive(workspace Workspace) bool {
	return workspace.Focused || workspace.Active
}

func drawCompactMedia(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	layout := layoutCompactMedia(m)
	if layout.showArtwork {
		drawArtworkView(canvas, faces, scale, layout.art, frame.Artwork, theme.IslandCompactArtSize, theme.IslandCompactArtRadius, true)
	}
	if layout.showTitle {
		title := frame.PreparedCompactTitle
		truncated := frame.PreparedCompactTruncated
		titleColor := theme.MediaForeground
		if frame.PreparedTitleEmpty {
			titleColor = theme.MenuDimForeground
		} else if frame.Media.Paused {
			titleColor = theme.MenuSecondaryForeground
		}
		if title != "" || truncated {
			titleW := int32(faces.MeasureStringBold(title))
			var ellipsisW int32
			if truncated {
				ellipsisW = int32(faces.MeasureStringBold("…"))
			}
			totalW := titleW + ellipsisW
			centerX := px(layout.title.x+layout.title.w/2, scale)
			top := px(layout.title.y, scale)
			height := px(layout.title.h, scale)
			sample := title
			if sample == "" {
				sample = "…"
			}
			baseline := centeredBaseline(faces, top, height, sample)
			x := centerX - totalW/2
			if title != "" {
				canvas.DrawStringBold(faces, x, baseline, title, titleColor)
				x += titleW
			}
			if truncated {
				canvas.DrawStringBold(faces, x, baseline, "…", titleColor)
			}
		}
	}
	if layout.showEQ {
		playing := frame.Media.Playing && !frame.Media.Paused
		heights := eqHeights(frame.EQElapsed, false, playing)
		drawEqualizer(canvas, scale, layout.eq, heights, theme.IslandEQBarGapCompact, playing)
	}
}

func drawArtworkView(canvas *render.Canvas, faces *render.FaceSet, scale int32, box floatRect, art *Artwork, logicalSize, logicalRadius int32, compact bool) {
	physical := box.physical(scale)
	radius := px(float64(logicalRadius), scale)
	view := (*image.NRGBA)(nil)
	if art != nil {
		if compact {
			view = art.Small
		} else {
			view = art.Large
		}
	}
	if view != nil && view.Bounds().Dx() == int(physical.Width) && view.Bounds().Dy() == int(physical.Height) {
		canvas.DrawImage(view, physical.X, physical.Y)
		return
	}
	canvas.FillRoundRect(physical.X, physical.Y, physical.Width, physical.Height, radius, theme.MenuArtPlaceholder)
	drawGlyphCenteredIcon(canvas, faces, physical, musicNoteGlyph, theme.MenuArtGlyph)
}

func drawEqualizer(canvas *render.Canvas, scale int32, box floatRect, heights [5]float64, gap int32, playing bool) {
	foreground := theme.MenuDimForeground
	if playing {
		foreground = theme.AccentForeground
	}
	barWidth := theme.IslandEQBarWidth
	pitch := barWidth + gap
	centerY := (box.y + box.h/2) * float64(scale)
	radius := float64(theme.IslandEQBarRadius) * float64(scale)
	for index, height := range heights {
		logicalX := box.x + float64(int32(index)*pitch)
		x0 := int32(math.Round(logicalX * float64(scale)))
		x1 := int32(math.Round((logicalX + float64(barWidth)) * float64(scale)))
		if x1 <= x0 {
			continue
		}
		if height < 0 {
			height = 0
		}
		physicalHeight := height * float64(scale)
		canvas.FillVerticalCapsuleF(float64(x0), centerY-physicalHeight/2, centerY+physicalHeight/2,
			float64(x1-x0), radius, foreground)
	}
}

func osdPalette(level OSDLevel) (fill, foreground color.RGBA) {
	fill = theme.AccentForeground
	foreground = theme.OSDForeground
	switch {
	case level.Muted:
		fill = theme.OSDForegroundMuted
		foreground = theme.OSDForegroundMuted
	case level.Percent > 100:
		fill = theme.OSDAmplifiedForeground
		foreground = theme.OSDAmplifiedForeground
	}
	return fill, foreground
}

func drawCompactOSD(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	level := frame.OSD.clamped()
	fillColor, foreground := osdPalette(level)
	trackHeight := theme.OSDTrackHeight * scale
	label := frame.PreparedOSDText
	if label == "" {
		label = formatPercent(level.Percent)
	}
	textWidth := int32(faces.MeasureStringBold(label))
	rightInset := float64(theme.IslandCompactRecordingInset)
	if frame.Recording {
		rightInset = float64(theme.IslandCompactPrimaryClearance)
	}
	contentRight := m.pillX + m.pillW - rightInset
	contentRightPixel := px(contentRight, scale)

	glyph := osdBrightnessGlyph
	if level.Kind == OSDVolume {
		if level.Muted {
			glyph = osdMuteGlyph
		} else {
			glyph = osdVolumeGlyph
		}
	}
	iconLeft := px(m.pillX+float64(theme.OSDTrackInset), scale)
	iconRight := iconLeft
	if bounds, ok := faces.IconBounds(glyph.r); ok {
		iconW := int32(bounds.Dx())
		if iconLeft+iconW <= contentRightPixel {
			iconX := iconLeft - int32(bounds.Min.X)
			iconY := px(m.pillY+m.pillH/2, scale) - int32(bounds.Min.Y+bounds.Max.Y)/2
			canvas.DrawStringIcon(faces, iconX, iconY, glyph.s, foreground)
			iconRight = iconLeft + iconW
		}
	}

	gapPixel := int32(theme.OSDTrackTextGap) * scale
	textX := contentRightPixel - textWidth
	minLabelX := iconRight + gapPixel
	if textX >= minLabelX {
		trackXPixel := px(m.pillX+float64(theme.OSDTrackLeftInset), scale)
		maxTrackWidth := textX - gapPixel - trackXPixel
		trackWidthPixel := px(float64(theme.OSDTrackWidth), scale)
		if trackWidthPixel > maxTrackWidth {
			trackWidthPixel = maxTrackWidth
		}
		if minimum := px(16, scale); trackWidthPixel >= minimum {
			trackY := px(m.pillY+m.pillH/2, scale) - trackHeight/2
			canvas.FillRoundRect(trackXPixel, trackY, trackWidthPixel, trackHeight, trackHeight/2, theme.OSDTrackBackground)
			percent := level.Percent
			if percent < 0 {
				percent = 0
			} else if percent > 100 {
				percent = 100
			}
			fillWidth := int32(math.Round(float64(trackWidthPixel) * float64(percent) / 100))
			if fillWidth > 0 {
				canvas.FillRoundRectCorners(trackXPixel, trackY, fillWidth, trackHeight,
					trackHeight/2, 0, 0, trackHeight/2, fillColor)
			}
		}
		baseline := centeredBaseline(faces, px(m.pillY, scale), px(m.pillH, scale), label)
		canvas.DrawStringBold(faces, textX, baseline, label, foreground)
	}
}

func panelPlaceholderTitle(panel PanelKind) string {
	switch panel {
	case PanelQuick:
		return "Quick"
	case PanelWallpaper:
		return "Wallpaper"
	case PanelNotifications:
		return "Notifications"
	default:
		return ""
	}
}

// drawPlaceholderPanel paints the minimal shared card for panels that are not
// enabled yet: the clock top-left plus a centered title, with no transport hit
// rects so clicks cannot reach unimplemented controls.
func drawPlaceholderPanel(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame, panel PanelKind) {
	top := px(m.pillY+expandedTopInset, scale)
	rowHeight := px(expandedTopRowHeight, scale)
	clock := frame.PreparedClockText
	if clock == "" {
		clock = clockText(frame.Now)
	}
	clockX := px(m.pillX+expandedPadX, scale)
	clockBaseline := centeredBaseline(faces, top, rowHeight, clock)
	canvas.DrawStringBold(faces, clockX, clockBaseline, clock, theme.ClockForeground)

	title := panelPlaceholderTitle(panel)
	maxWidth := px(m.pillW-2*expandedPadX, scale)
	title = ellipsizeBold(faces, title, maxWidth)
	centerX := px(m.pillX+m.pillW/2, scale)
	titleWidth := int32(faces.MeasureStringBold(title))
	baseline := centeredBaseline(faces, px(m.pillY, scale), px(m.pillH, scale), title)
	canvas.DrawStringBold(faces, centerX-titleWidth/2, baseline, title, theme.MenuSecondaryForeground)
}

func drawExpandedMedia(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame, content mediaFrameContent) {
	if !content.hasLayout {
		content = computeMediaFrameContent(faces, frame, m, scale)
	}
	layout := content.layout
	if !layout.fits {
		insetX := px(6, scale)
		insetY := px(4, scale)
		pill := pillPhysicalRect(m.pillW, m.pillH, canvas.W, canvas.H, scale)
		if pill.Width <= 2*insetX || pill.Height <= 2*insetY {
			return
		}
		canvas.SetClip(pill.X+insetX, pill.Y+insetY, pill.Width-2*insetX, pill.Height-2*insetY)
	}
	if !frame.Media.Visible {
		drawDateInfo(canvas, faces, scale, layout, frame)
		return
	}

	drawArtworkView(canvas, faces, scale, layout.art, frame.Artwork, theme.IslandMediaArtSize, theme.IslandMediaArtRadius, false)

	title := frame.PreparedCardTitle
	titleColor := theme.MediaForeground
	if frame.PreparedTitleEmpty {
		titleColor = theme.MenuDimForeground
	}
	subtitle := frame.PreparedCardSubtitle
	titleSet := titleFaceSet(faces)
	if title != "" {
		titleBox := layout.title
		if subtitle == "" {
			// Center the lone title vertically in the 52 px artwork row.
			titleBox.y = layout.art.y
			titleBox.h = layout.art.h
		}
		baseline := centeredBaselineSet(titleSet, px(titleBox.y, scale), px(titleBox.h, scale), title)
		canvas.DrawString(titleSet, px(layout.title.x, scale), baseline, title, titleColor)
	}
	if subtitle != "" {
		subtitleSet := primaryFaceSet(faces)
		baseline := centeredBaselineSet(subtitleSet, px(layout.subtitle.y, scale), px(layout.subtitle.h, scale), subtitle)
		canvas.DrawString(subtitleSet, px(layout.subtitle.x, scale), baseline, subtitle, theme.MenuSecondaryForeground)
	}

	playing := frame.Media.Playing && !frame.Media.Paused
	heights := eqHeights(frame.EQElapsed, true, playing)
	drawEqualizer(canvas, scale, layout.eq, heights, theme.IslandEQBarGapExpanded, playing)

	drawMediaTimeline(canvas, faces, scale, layout, frame, content.elapsedText, content.totalText)
	drawTransportButton(canvas, faces, scale, layout.prev, prevGlyph, HitPrev, frame)
	playPauseGlyph := playGlyph
	if frame.Media.Playing {
		playPauseGlyph = pauseGlyph
	}
	drawTransportButton(canvas, faces, scale, layout.playPause, playPauseGlyph, HitPlayPause, frame)
	drawTransportButton(canvas, faces, scale, layout.next, nextGlyph, HitNext, frame)

}

func drawDateInfo(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout mediaCardLayout, frame Frame) {
	timeText := frame.PreparedClockText
	if timeText == "" {
		timeText = clockText(frame.Now)
	}
	timeSet := titleFaceSet(faces)
	centerTextInRect(canvas, timeSet, scale, floatRect{
		x: layout.art.x + float64(theme.IslandDateInfoTimeX-theme.IslandMediaArtX),
		y: layout.art.y + float64(theme.IslandDateInfoTimeY-theme.IslandMediaArtY),
		w: float64(theme.IslandDateInfoTimeWidth),
		h: float64(theme.IslandDateInfoTimeHeight),
	}, timeText, theme.MediaForeground)

	dateText := frame.PreparedDateText
	if dateText == "" {
		dateText = frame.Now.Weekday().String() + ", " + strconv.Itoa(frame.Now.Day()) + " " + frame.Now.Month().String() + " " + strconv.Itoa(frame.Now.Year())
	}
	dateSet := primaryFaceSet(faces)
	dateBox := floatRect{
		x: layout.art.x + float64(theme.IslandDateInfoTimeX-theme.IslandMediaArtX),
		y: layout.art.y + float64(theme.IslandDateInfoDateY-theme.IslandMediaArtY),
		w: float64(theme.IslandDateInfoTimeWidth),
		h: float64(theme.IslandDateInfoDateHeight),
	}
	dateText = ellipsizeFace(dateSet, dateText, px(dateBox.w, scale))
	centerTextInRect(canvas, dateSet, scale, dateBox, dateText, theme.MenuSecondaryForeground)

	subtitleSet := smallFaceSet(faces)
	centerTextInRect(canvas, subtitleSet, scale, floatRect{
		x: dateBox.x,
		y: layout.art.y + float64(theme.IslandDateInfoSubtitleY-theme.IslandMediaArtY),
		w: dateBox.w,
		h: float64(theme.IslandDateInfoSubtitleH),
	}, "No media playing", theme.MenuSecondaryForeground)
}

func drawMediaTimeline(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout mediaCardLayout, frame Frame, elapsedText, totalText string) {
	timeSet := smallFaceSet(faces)

	if elapsedText != "" {
		baseline := centeredBaselineSet(timeSet, px(layout.elapsed.y, scale), px(layout.elapsed.h, scale), elapsedText)
		canvas.DrawString(timeSet, px(layout.elapsed.x, scale), baseline, elapsedText, theme.MenuSecondaryForeground)
	}
	if totalText != "" {
		width := int32(timeSet.MeasureString(totalText))
		right := px(layout.total.x+layout.total.w, scale)
		baseline := centeredBaselineSet(timeSet, px(layout.total.y, scale), px(layout.total.h, scale), totalText)
		canvas.DrawString(timeSet, right-width, baseline, totalText, theme.MenuSecondaryForeground)
	}

	track := layout.track.physical(scale)
	radius := int32(math.Round(float64(theme.IslandMediaTrackHeight) / 2 * float64(scale)))
	if radius < 1 {
		radius = 1
	}
	canvas.FillRoundRect(track.X, track.Y, track.Width, track.Height, radius, theme.MenuMeterTrack)

	knownLength := frame.Media.Length > 0
	seekEnabled := mediaSeekEnabled(frame.Media)
	var fraction float64
	if knownLength && (frame.MediaPosKnown || frame.MediaScrubbing) {
		fraction = mediaFraction(frame.MediaPosition, frame.Media.Length)
		if fraction := mediaFraction(frame.MediaPosition, frame.Media.Length); fraction > 0 {
			fillWidth := int32(math.Round(fraction * float64(track.Width)))
			if fillWidth > track.Width {
				fillWidth = track.Width
			}
			if fillWidth > 0 {
				fillColor := theme.MenuDimForeground
				if seekEnabled {
					fillColor = theme.AccentForeground
				}
				// Clip the full rounded track horizontally to the filled
				// segment so both ends follow the rounded track geometry.
				canvas.FillRoundRectSegment(track.X, track.Y, track.Width, track.Height,
					radius, radius, radius, radius, track.X, track.Y, fillWidth, track.Height, fillColor)
			}
		}
	}

	if seekEnabled && (frame.MediaScrubbing || frame.Hover == HitSeek) && knownLength {
		thumbRadius := float64(theme.IslandMediaThumbRadius)
		centerX := layout.track.x + fraction*layout.track.w
		minX := layout.track.x + thumbRadius
		maxX := layout.track.x + layout.track.w - thumbRadius
		if maxX < minX {
			minX, maxX = layout.track.x+layout.track.w/2, layout.track.x+layout.track.w/2
		}
		if centerX < minX {
			centerX = minX
		} else if centerX > maxX {
			centerX = maxX
		}
		centerY := layout.track.y + layout.track.h/2
		circleRadius := px(thumbRadius, scale)
		if circleRadius < 1 {
			circleRadius = 1
		}
		canvas.FillCircle(px(centerX, scale), px(centerY, scale), circleRadius, theme.AccentForeground)
	}
}

func centerTextInRect(canvas *render.Canvas, set *render.FaceSet, scale int32, box floatRect, text string, fg color.RGBA) {
	if text == "" {
		return
	}
	width := int32(set.MeasureString(text))
	centerX := px(box.x+box.w/2, scale)
	baseline := centeredBaselineSet(set, px(box.y, scale), px(box.h, scale), text)
	canvas.DrawString(set, centerX-width/2, baseline, text, fg)
}

func drawTransportButton(canvas *render.Canvas, faces *render.FaceSet, scale int32, box floatRect, glyph glyphDef, target HitTarget, frame Frame) {
	physical := box.physical(scale)
	enabled := mediaTransportEnabled(frame.Media, target)
	hovered := enabled && frame.Hover == target
	if hovered {
		canvas.FillRoundRect(physical.X, physical.Y, physical.Width, physical.Height, px(8, scale), theme.AccentSurface)
	}
	foreground := theme.MenuDimForeground
	if enabled {
		foreground = theme.MediaForeground
	}
	if hovered {
		foreground = theme.MenuHoverForeground
	}
	drawGlyphCenteredLarge(canvas, faces, physical, glyph, foreground)
}

// drawGlyphCenteredIcon draws the compact placeholder music note with the
// loaded 13 px icon face, falling back to the existing primary/bold/icon faces.
func drawGlyphCenteredIcon(canvas *render.Canvas, faces *render.FaceSet, box wl.InputRect, glyph glyphDef, foreground color.RGBA) {
	bounds, ok := faces.IconBounds(glyph.r)
	if !ok {
		return
	}
	penX := box.X + (box.Width-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
	penY := box.Y + (box.Height-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
	canvas.DrawStringIcon(faces, penX, penY, glyph.s, foreground)
}

// drawGlyphCenteredLarge draws a 16 px transport glyph centered by its actual
// ink bounds, matching the previous centered glyph-bounds positioning.
func drawGlyphCenteredLarge(canvas *render.Canvas, faces *render.FaceSet, box wl.InputRect, glyph glyphDef, foreground color.RGBA) {
	set := largeFaceSet(faces)
	if set == nil {
		return
	}
	bounds, ok := set.InkBounds(glyph.r)
	if !ok {
		return
	}
	penX := box.X + (box.Width-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
	penY := box.Y + (box.Height-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
	canvas.DrawString(set, penX, penY, glyph.s, foreground)
}

func titleFaceSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	primary := faces.Title
	if primary == nil {
		primary = faces.Bold
	}
	if primary == nil {
		primary = faces.Primary
	}
	return &render.FaceSet{Primary: primary, Fallback: faces.Fallback}
}

func primaryFaceSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	return &render.FaceSet{Primary: faces.Primary, Fallback: faces.Fallback}
}

func timestampFaceSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	primary := faces.Small
	if primary == nil {
		primary = faces.Primary
	}
	return &render.FaceSet{Primary: primary, Fallback: faces.Fallback}
}

func smallFaceSet(faces *render.FaceSet) *render.FaceSet {
	return timestampFaceSet(faces)
}

func largeFaceSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	primary := faces.Large
	if primary == nil {
		primary = faces.Icon
	}
	if primary == nil {
		primary = faces.Bold
	}
	if primary == nil {
		primary = faces.Primary
	}
	return &render.FaceSet{Primary: primary, Fallback: faces.Fallback}
}

func centeredBaselineSet(set *render.FaceSet, top, height int32, sample string) int32 {
	if set == nil || set.Primary == nil {
		return top + height/2
	}
	if minY, maxY, ok := set.InkExtent(sample); ok {
		return top + (height-int32(maxY-minY))/2 - int32(minY)
	}
	ascent, descent, _ := set.Primary.Metrics()
	return top + (height+int32(ascent)-int32(descent))/2
}

func centeredBaseline(faces *render.FaceSet, top, height int32, sample string) int32 {
	if minY, maxY, ok := faces.InkExtent(sample); ok {
		return top + (height-int32(maxY-minY))/2 - int32(minY)
	}
	ascent, descent, _ := faces.Metrics()
	return top + (height+int32(ascent)-int32(descent))/2
}

func px(logical float64, scale int32) int32 {
	return int32(math.Round(logical * float64(scale)))
}

func clockText(now time.Time) string {
	index := now.Hour()*60 + now.Minute()
	if index >= 0 && index < len(clockTextTable) {
		return clockTextTable[index]
	}
	return clockTextTable[0]
}

func formatPercent(percent int) string {
	if percent >= 0 && percent < len(percentTextTable) {
		return percentTextTable[percent]
	}
	var buf [8]byte
	out := strconv.AppendInt(buf[:0], int64(percent), 10)
	out = append(out, '%')
	return string(out)
}

func measureRuneBold(faces *render.FaceSet, r rune) int32 {
	if faces.Bold != nil {
		if advance := faces.Bold.Advance(r); advance > 0 {
			return int32(advance)
		}
	}
	if faces.Primary != nil {
		if advance := faces.Primary.Advance(r); advance > 0 {
			return int32(advance)
		}
	}
	if faces.Fallback != nil {
		if advance := faces.Fallback.Advance(r); advance > 0 {
			return int32(advance)
		}
	}
	return 0
}

func ellipsizeBoldParts(faces *render.FaceSet, text string, maxWidth int32) (string, bool) {
	if text == "" || maxWidth <= 0 {
		return "", false
	}
	const ellipsis = "…"
	ellipsisWidth := int32(faces.MeasureStringBold(ellipsis))
	if ellipsisWidth > maxWidth {
		return "", false
	}
	total := int32(0)
	cut := 0
	for index, r := range text {
		runeWidth := measureRuneBold(faces, r)
		if total+runeWidth > maxWidth {
			return text[:cut], true
		}
		total += runeWidth
		end := index + utf8.RuneLen(r)
		if total+ellipsisWidth <= maxWidth {
			cut = end
		}
	}
	return text, false
}

func ellipsizeBold(faces *render.FaceSet, text string, maxWidth int32) string {
	prefix, truncated := ellipsizeBoldParts(faces, text, maxWidth)
	if truncated {
		return prefix + "…"
	}
	return prefix
}

// ellipsizeFace truncates text rune-safely using the exact face set that will
// draw it, including its fallback face.
func ellipsizeFace(set *render.FaceSet, text string, maxWidth int32) string {
	if set == nil || set.Primary == nil || text == "" || maxWidth <= 0 {
		return ""
	}
	const ellipsis = "…"
	ellipsisWidth := int32(set.MeasureString(ellipsis))
	if ellipsisWidth > maxWidth {
		return ""
	}
	total := int32(0)
	cut := 0
	for index, r := range text {
		runeWidth := int32(set.Primary.Advance(r))
		if runeWidth == 0 && set.Fallback != nil {
			runeWidth = int32(set.Fallback.Advance(r))
		}
		if total+runeWidth > maxWidth {
			return text[:cut] + ellipsis
		}
		total += runeWidth
		end := index + utf8.RuneLen(r)
		if total+ellipsisWidth <= maxWidth {
			cut = end
		}
	}
	return text
}
