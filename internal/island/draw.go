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
)

// Aliases keep the search field target name readable at call sites.
const HitWallpaperSearch = HitWallpaperField

// HitRects holds the exact surface-local logical hit rectangles computed by
// the last Draw call. It is returned by value so the hot draw loop allocates
// nothing for hit testing.
type HitRects struct {
	Pill                 wl.InputRect
	Mode                 Mode
	Panel                PanelKind
	Recording            wl.InputRect
	HasRecording         bool
	RecordingStopEnabled bool
	RecordingPID         int
	RecordingStartTicks  uint64
	Seek                 wl.InputRect
	Track                wl.InputRect
	HasSeek              bool
	SeekEnabled          bool
	MediaGeneration      uint64
	Prev                 wl.InputRect
	PlayPause            wl.InputRect
	Next                 wl.InputRect
	HasTransport         bool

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
}

// TargetAt resolves one surface-local logical point to its interactive target.
// Priority is recording, seek, transport, then the pill itself.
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
	Mode                     Mode
	Panel                    PanelKind
	Now                      time.Time
	Recording                bool
	OSD                      OSDLevel
	Workspaces               []Workspace
	WorkspaceDots            [maxCompactWorkspaces]WorkspaceDot
	WorkspaceDotCount        int
	Media                    MediaInfo
	Artwork                  *Artwork
	PreparedMediaText        bool
	PreparedClockText        string
	PreparedCompactTitle     string
	PreparedCardTitle        string
	PreparedCardSubtitle     string
	PreparedElapsedText      string
	PreparedTotalText        string
	PreparedRecordingText    string
	PreparedRecordingBounded string
	PreparedTitleEmpty       bool
	EQElapsed                time.Duration
	// EQPhase is retained for older callers that still pass a quantized phase
	// in theme.IslandEQInterval units; new callers pass EQElapsed directly.
	EQPhase             int64
	RecordingElapsed    time.Duration
	RecordingKnown      bool
	RecordingBusy       bool
	RecordingPID        int
	RecordingStartTicks uint64
	MediaPosition       time.Duration
	MediaPosKnown       bool
	MediaScrubbing      bool
	Hover               HitTarget
	PillW               float64
	PillH               float64
	PillRadius          float64
	Wallpaper           wallpaperFrame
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
	compactPadX = 12.0

	expandedPadX         = 20.0
	expandedTopInset     = 10.0
	expandedTopRowHeight = 22.0
	expandedStopWidth    = 64.0
	expandedStopHeight   = 22.0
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

func compactContentRight(m pillMetrics, recording bool) float64 {
	_ = recording
	return m.pillX + m.pillW - compactPadX
}

// Draw paints one floating-pill island frame into an ARGB8888 buffer and
// returns its exact hit rectangles. The buffer is cleared first so a shrinking
// pill leaves zero ghost pixels, and content is clipped to the morphing pill
// rectangle.
func Draw(pixels []byte, width, height, stride, scale int32, frame Frame, faces *render.FaceSet) HitRects {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Clear()
	if scale < 1 {
		scale = 1
	}
	if frame.PillW <= 0 || frame.PillH <= 0 {
		target := targetPillForPanel(frame.Mode, effectivePanel(frame), len(frame.Workspaces), frame.Recording, 0)
		frame.PillW, frame.PillH, frame.PillRadius = target.w, target.h, target.r
	}
	if !frame.PreparedMediaText || frame.PreparedClockText == "" {
		prepareStandaloneFrameText(&frame, faces, width, scale)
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
	primaryM := m
	if frame.Mode != ModeExpanded && frame.Recording {
		primaryM.pillW -= compactRecordingReserve(m, frame)
		if primaryM.pillW < 0 {
			primaryM.pillW = 0
		}
	}
	switch frame.Mode {
	case ModeWorkspace:
		drawCompactWorkspaces(canvas, faces, scale, primaryM, frame)
	case ModeMedia:
		drawCompactMedia(canvas, faces, scale, primaryM, frame)
	case ModeOSD:
		drawCompactOSD(canvas, faces, scale, primaryM, frame)
	case ModeExpanded:
		panel := effectivePanel(frame)
		switch panel {
		case PanelWallpaper:
			drawWallpaperPanel(canvas, faces, scale, m, frame, width, height)
		case PanelQuick, PanelNotifications:
			drawPlaceholderPanel(canvas, faces, scale, m, frame, panel)
		default:
			drawExpandedMedia(canvas, faces, scale, m, frame, content)
		}
	default:
		drawCompactClock(canvas, faces, scale, primaryM, frame)
	}
	if frame.Mode != ModeExpanded && frame.Recording {
		drawCompactRecording(canvas, faces, scale, m, frame)
	}
	return hits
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
	target := targetPillForPanel(frame.Mode, effectivePanel(frame), len(frame.Workspaces), frame.Recording, 0)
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
			if frame.Recording && layout.fits && settled {
				hits.HasRecording = true
				hits.Recording = layout.stop.logical()
				hits.RecordingPID = frame.RecordingPID
				hits.RecordingStartTicks = frame.RecordingStartTicks
				hits.RecordingStopEnabled = frame.RecordingKnown &&
					frame.RecordingPID > 0 && frame.RecordingStartTicks > 0 &&
					!frame.RecordingBusy
			}
		case PanelWallpaper:
			surfaceLogical := float64(width) / float64(maxInt32(scale, 1))
			computeWallpaperHits(&hits, frame, surfaceLogical, scale)
		}
		return hits
	}
	// Compact recording is status-only and exposes no direct stop hit target.
	return hits
}

func drawCompactClock(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	text := frame.PreparedClockText
	if text == "" {
		text = clockText(frame.Now)
	}
	width := int32(faces.MeasureStringBold(text))
	centerX := px(m.pillX+m.pillW/2, scale) - width/2
	top := px(m.pillY, scale)
	height := px(m.pillH, scale)
	baseline := centeredBaseline(faces, top, height, text)
	canvas.DrawStringBold(faces, centerX, baseline, text, theme.ClockForeground)
}

func drawCompactWorkspaces(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	var dots [maxCompactWorkspaces]WorkspaceDot
	count := frame.WorkspaceDotCount
	if count > maxCompactWorkspaces {
		count = maxCompactWorkspaces
	}
	if count > 0 {
		dots = frame.WorkspaceDots
	} else {
		count = len(frame.Workspaces)
		if count > maxCompactWorkspaces {
			count = maxCompactWorkspaces
		}
		for i := 0; i < count; i++ {
			dots[i] = workspaceDotTarget(frame.Workspaces[i])
		}
	}
	if count == 0 {
		return
	}
	total := 0.0
	for index := 0; index < count; index++ {
		total += dots[index].W
		if index < count-1 {
			total += wsDotGap
		}
	}
	left := m.pillX + compactPadX
	right := compactContentRight(m, frame.Recording)
	start := left
	if right-left > total {
		start = left + (right-left-total)/2
	}
	centerY := m.pillY + m.pillH/2
	for index := 0; index < count; index++ {
		dot := dots[index]
		rect := (floatRect{x: start, y: centerY - dot.H/2, w: dot.W, h: dot.H}).physical(scale)
		radius := px(dot.H/2, scale)
		if radius > rect.Height/2 {
			radius = rect.Height / 2
		}
		if radius > rect.Width/2 {
			radius = rect.Width / 2
		}
		canvas.FillRoundRect(rect.X, rect.Y, rect.Width, rect.Height, radius, dot.Color)
		start += dot.W + wsDotGap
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
		title := ""
		titleColor := theme.MediaForeground
		if frame.PreparedMediaText {
			title = frame.PreparedCompactTitle
			if frame.PreparedTitleEmpty {
				titleColor = theme.MenuDimForeground
			} else if frame.Media.Paused {
				titleColor = theme.MenuSecondaryForeground
			}
		} else {
			rawTitle := mediaPrimaryLabel(frame.Media)
			title = rawTitle
			if title == "" {
				title = "No media"
				titleColor = theme.MenuDimForeground
			} else if frame.Media.Paused {
				titleColor = theme.MenuSecondaryForeground
			}
			maxWidth := px(layout.title.w, scale)
			title = ellipsizeBold(faces, title, maxWidth)
		}
		if title != "" {
			width := int32(faces.MeasureStringBold(title))
			centerX := px(layout.title.x+layout.title.w/2, scale)
			top := px(layout.title.y, scale)
			height := px(layout.title.h, scale)
			baseline := centeredBaseline(faces, top, height, title)
			canvas.DrawStringBold(faces, centerX-width/2, baseline, title, titleColor)
		}
	}
	if layout.showEQ {
		playing := frame.Media.Playing && !frame.Media.Paused
		heights := eqHeights(frameEQElapsed(frame), false, playing)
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

func frameEQElapsed(frame Frame) time.Duration {
	if frame.EQElapsed > 0 {
		return frame.EQElapsed
	}
	if frame.EQPhase > 0 {
		return time.Duration(frame.EQPhase) * theme.IslandEQInterval
	}
	return 0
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
	trackX := m.pillX + float64(theme.OSDTrackLeftInset)
	contentRight := compactContentRight(m, frame.Recording)
	trackWidth := math.Min(float64(theme.OSDTrackWidth), contentRight-trackX-46)
	if trackWidth < 16 {
		trackWidth = math.Max(contentRight-trackX-46, 0)
	}
	trackY := px(m.pillY+m.pillH/2, scale) - trackHeight/2
	trackXPixel := px(trackX, scale)
	trackWidthPixel := px(trackWidth, scale)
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

	glyph := osdBrightnessGlyph
	if level.Kind == OSDVolume {
		if level.Muted {
			glyph = osdMuteGlyph
		} else {
			glyph = osdVolumeGlyph
		}
	}
	if bounds, ok := faces.IconBounds(glyph.r); ok {
		iconX := px(m.pillX+float64(theme.OSDTrackInset), scale) - int32(bounds.Min.X)
		iconY := px(m.pillY+m.pillH/2, scale) - int32(bounds.Min.Y+bounds.Max.Y)/2
		canvas.DrawStringIcon(faces, iconX, iconY, glyph.s, foreground)
	}
	label := formatPercent(level.Percent)
	textWidth := int32(faces.MeasureStringBold(label))
	textX := px(contentRight, scale) - textWidth
	minimum := trackXPixel + trackWidthPixel + int32(theme.OSDTrackTextGap)*scale
	if textX < minimum {
		textX = minimum
	}
	baseline := centeredBaseline(faces, px(m.pillY, scale), px(m.pillH, scale), label)
	canvas.DrawStringBold(faces, textX, baseline, label, foreground)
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

	title := ""
	titleColor := theme.MediaForeground
	subtitle := ""
	titleSet := titleFaceSet(faces)
	if frame.PreparedMediaText {
		title = frame.PreparedCardTitle
		subtitle = frame.PreparedCardSubtitle
		if frame.PreparedTitleEmpty {
			titleColor = theme.MenuDimForeground
		}
	} else {
		rawTitle := mediaPrimaryLabel(frame.Media)
		title = rawTitle
		if title == "" {
			title = "No media"
			titleColor = theme.MenuDimForeground
		}
		subtitle = mediaSubtitle(frame.Media)
		title = ellipsizeFace(titleSet, title, px(layout.title.w, scale))
	}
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
		if !frame.PreparedMediaText {
			subtitle = ellipsizeFace(subtitleSet, subtitle, px(layout.subtitle.w, scale))
		}
		if subtitle != "" {
			baseline := centeredBaselineSet(subtitleSet, px(layout.subtitle.y, scale), px(layout.subtitle.h, scale), subtitle)
			canvas.DrawString(subtitleSet, px(layout.subtitle.x, scale), baseline, subtitle, theme.MenuSecondaryForeground)
		}
	}

	playing := frame.Media.Playing && !frame.Media.Paused
	heights := eqHeights(frameEQElapsed(frame), true, playing)
	drawEqualizer(canvas, scale, layout.eq, heights, theme.IslandEQBarGapExpanded, playing)

	drawMediaTimeline(canvas, faces, scale, layout, frame, content.elapsedText, content.totalText)
	drawTransportButton(canvas, faces, scale, layout.prev, prevGlyph, HitPrev, frame)
	playPauseGlyph := playGlyph
	if frame.Media.Playing {
		playPauseGlyph = pauseGlyph
	}
	drawTransportButton(canvas, faces, scale, layout.playPause, playPauseGlyph, HitPlayPause, frame)
	drawTransportButton(canvas, faces, scale, layout.next, nextGlyph, HitNext, frame)

	if frame.Recording {
		drawExpandedRecordingInfo(canvas, faces, scale, layout, frame)
		drawRecordingStop(canvas, faces, scale, layout.stop, frame.Hover == HitRecording, recordingStopEnabled(frame))
	}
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

	dateText := frame.Now.Weekday().String() + ", " + strconv.Itoa(frame.Now.Day()) + " " + frame.Now.Month().String() + " " + strconv.Itoa(frame.Now.Year())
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

	if frame.Recording {
		drawExpandedRecordingInfo(canvas, faces, scale, layout, frame)
		drawRecordingStop(canvas, faces, scale, layout.stop, frame.Hover == HitRecording, recordingStopEnabled(frame))
	}
}

func drawMediaTimeline(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout mediaCardLayout, frame Frame, elapsedText, totalText string) {
	timeSet := smallFaceSet(faces)
	maxTimeWidth := px(layout.slotWidth, scale)
	elapsedText = ellipsizeFace(timeSet, elapsedText, maxTimeWidth)
	totalText = ellipsizeFace(timeSet, totalText, maxTimeWidth)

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

func drawRecordingStop(canvas *render.Canvas, faces *render.FaceSet, scale int32, box floatRect, hovered, enabled bool) {
	physical := box.physical(scale)
	fill := theme.MenuSelectedBackground
	if hovered && enabled {
		fill = theme.MenuHoverBackground
	}
	foreground := theme.RecordingDot
	if !enabled {
		foreground = theme.MenuDimForeground
	}
	radius := int32(math.Round(expandedStopHeight / 2 * float64(scale)))
	canvas.FillAndStrokeRoundRect(physical.X, physical.Y, physical.Width, physical.Height,
		radius, radius, radius, radius, scale, fill, foreground)
	label := "Stop"
	width := int32(faces.MeasureStringBold(label))
	centerX := physical.X + (physical.Width-width)/2
	baseline := centeredBaseline(faces, physical.Y, physical.Height, label)
	canvas.DrawStringBold(faces, centerX, baseline, label, foreground)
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
	var buf [5]byte
	hour := now.Hour()
	minute := now.Minute()
	buf[0] = byte('0' + hour/10)
	buf[1] = byte('0' + hour%10)
	buf[2] = ':'
	buf[3] = byte('0' + minute/10)
	buf[4] = byte('0' + minute%10)
	return string(buf[:])
}

func formatPercent(percent int) string {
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

func ellipsizeBold(faces *render.FaceSet, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	const ellipsis = "…"
	ellipsisWidth := int32(faces.MeasureStringBold(ellipsis))
	if ellipsisWidth > maxWidth {
		return ""
	}
	total := int32(0)
	cut := 0
	for index, r := range text {
		runeWidth := measureRuneBold(faces, r)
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
