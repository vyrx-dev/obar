package island

import (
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
)

// HitRects holds the exact surface-local logical hit rectangles computed by
// the last Draw call. It is returned by value so the hot draw loop allocates
// nothing for hit testing.
type HitRects struct {
	Pill         wl.InputRect
	Mode         Mode
	Panel        PanelKind
	Recording    wl.InputRect
	HasRecording bool
	Prev         wl.InputRect
	PlayPause    wl.InputRect
	Next         wl.InputRect
	HasTransport bool
}

// TargetAt resolves one surface-local logical point to its interactive target.
func (h HitRects) TargetAt(x, y int32) HitTarget {
	if !containsPoint(h.Pill, x, y) {
		return HitNone
	}
	if h.HasRecording && containsPoint(h.Recording, x, y) {
		return HitRecording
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
	Mode              Mode
	Panel             PanelKind
	Now               time.Time
	Recording         bool
	OSD               OSDLevel
	Workspaces        []Workspace
	WorkspaceDots     [maxCompactWorkspaces]WorkspaceDot
	WorkspaceDotCount int
	Media             MediaInfo
	Hover             HitTarget
	PillW             float64
	PillH             float64
	PillRadius        float64
}

// Glyph constants keep the icon strings allocation-free in the hot draw loop.
// Their codepoints mirror the theme and module glyphs.
type glyphDef struct {
	r rune
	s string
}

var (
	mediaGlyph         = glyphDef{'\uF025', "\uF025"}
	osdBrightnessGlyph = glyphDef{'\U000F05A8', "\U000F05A8"}
	osdVolumeGlyph     = glyphDef{'\uF028', "\uF028"}
	osdMuteGlyph       = glyphDef{'\U000F075F', "\U000F075F"}
	prevGlyph          = glyphDef{'\uF048', "\uF048"}
	playGlyph          = glyphDef{'\uF04B', "\uF04B"}
	pauseGlyph         = glyphDef{'\uF04C', "\uF04C"}
	nextGlyph          = glyphDef{'\uF051', "\uF051"}
)

const (
	compactPadX        = 12.0
	compactRecordInset = 12.0
	compactRecordSlot  = 18.0
	recordDotRadius    = 3.0
	recordHitSize      = 20.0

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
	right := m.pillX + m.pillW - compactPadX
	if recording {
		right -= compactRecordSlot
	}
	return right
}

type expandedLayout struct {
	topRowY   float64
	stop      floatRect
	prev      floatRect
	playPause floatRect
	next      floatRect
}

func layoutExpanded(m pillMetrics) expandedLayout {
	topRowY := m.pillY + expandedTopInset
	stop := floatRect{
		x: m.pillX + m.pillW - expandedPadX - expandedStopWidth,
		y: topRowY,
		w: expandedStopWidth,
		h: expandedStopHeight,
	}
	total := 3*expandedButtonWidth + 2*expandedButtonGap
	startX := m.pillX + (m.pillW-total)/2
	y := m.pillY + m.pillH - expandedBottomInset - expandedButtonHeight
	prev := floatRect{x: startX, y: y, w: expandedButtonWidth, h: expandedButtonHeight}
	playPause := floatRect{x: startX + expandedButtonWidth + expandedButtonGap, y: y, w: expandedButtonWidth, h: expandedButtonHeight}
	next := floatRect{x: startX + 2*(expandedButtonWidth+expandedButtonGap), y: y, w: expandedButtonWidth, h: expandedButtonHeight}
	return expandedLayout{topRowY: topRowY, stop: stop, prev: prev, playPause: playPause, next: next}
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
	m := metricsFor(frame, width, scale)
	physicalPill := pillPhysicalRect(frame.PillW, frame.PillH, width, height, scale)
	hits := computeHits(m, frame, physicalPill, scale)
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
	switch frame.Mode {
	case ModeWorkspace:
		drawCompactWorkspaces(canvas, faces, scale, m, frame)
	case ModeMedia:
		drawCompactMedia(canvas, faces, scale, m, frame)
	case ModeOSD:
		drawCompactOSD(canvas, faces, scale, m, frame)
	case ModeExpanded:
		panel := effectivePanel(frame)
		switch panel {
		case PanelQuick, PanelWallpaper, PanelNotifications:
			drawPlaceholderPanel(canvas, faces, scale, m, frame, panel)
		default:
			drawExpanded(canvas, faces, scale, m, frame)
		}
	default:
		drawCompactClock(canvas, faces, scale, m, frame)
	}
	if frame.Mode != ModeExpanded && frame.Recording {
		drawRecordingDot(canvas, scale, m)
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

func computeHits(m pillMetrics, frame Frame, physicalPill wl.InputRect, scale int32) HitRects {
	hits := HitRects{Mode: frame.Mode, Panel: frame.Panel}
	if pill, ok := wl.OutwardLogicalRect(physicalPill.X, physicalPill.Y, physicalPill.Width, physicalPill.Height, scale); ok {
		hits.Pill = pill
	}
	if frame.Mode == ModeExpanded {
		if effectivePanel(frame) == PanelMedia {
			layout := layoutExpanded(m)
			hits.HasTransport = true
			hits.Prev = layout.prev.logical()
			hits.PlayPause = layout.playPause.logical()
			hits.Next = layout.next.logical()
			if frame.Recording {
				hits.HasRecording = true
				hits.Recording = layout.stop.logical()
			}
		}
		return hits
	}
	if frame.Recording {
		centerX := m.pillX + m.pillW - compactRecordInset
		centerY := m.pillY + m.pillH/2
		hits.HasRecording = true
		hits.Recording = (floatRect{
			x: centerX - recordHitSize/2,
			y: centerY - recordHitSize/2,
			w: recordHitSize,
			h: recordHitSize,
		}).logical()
	}
	return hits
}

func drawRecordingDot(canvas *render.Canvas, scale int32, m pillMetrics) {
	centerX := px(m.pillX+m.pillW-compactRecordInset, scale)
	centerY := px(m.pillY+m.pillH/2, scale)
	radius := int32(math.Round(recordDotRadius * float64(scale)))
	if radius < 1 {
		radius = 1
	}
	canvas.FillCircle(centerX, centerY, radius, theme.RecordingDot)
}

func drawCompactClock(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	text := clockText(frame.Now)
	width := int32(faces.MeasureStringBold(text))
	centerLogical := m.pillX + m.pillW/2
	if frame.Recording {
		left := m.pillX + compactPadX
		right := compactContentRight(m, true)
		centerLogical = (left + right) / 2
	}
	centerX := px(centerLogical, scale) - width/2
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
	iconColor := theme.AccentForeground
	titleColor := theme.MediaForeground
	if frame.Media.Paused {
		iconColor = theme.MediaPausedForeground
		titleColor = theme.MenuSecondaryForeground
	}
	iconX := px(m.pillX+compactPadX, scale)
	centerY := px(m.pillY+m.pillH/2, scale)
	textStart := iconX
	if bounds, ok := faces.IconBounds(mediaGlyph.r); ok {
		penX := iconX - int32(bounds.Min.X)
		penY := centerY - int32(bounds.Min.Y+bounds.Max.Y)/2
		canvas.DrawStringIcon(faces, penX, penY, mediaGlyph.s, iconColor)
		textStart = iconX + int32(bounds.Dx()) + px(8, scale)
	}
	title := frame.Media.Title
	if title == "" {
		title = "No media"
		titleColor = theme.MenuDimForeground
	}
	maxWidth := px(compactContentRight(m, frame.Recording), scale) - textStart
	title = ellipsizeBold(faces, title, maxWidth)
	top := px(m.pillY, scale)
	height := px(m.pillH, scale)
	baseline := centeredBaseline(faces, top, height, title)
	canvas.DrawStringBold(faces, textStart, baseline, title, titleColor)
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
	clock := clockText(frame.Now)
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

func drawExpanded(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	layout := layoutExpanded(m)
	top := px(layout.topRowY, scale)
	rowHeight := px(expandedTopRowHeight, scale)
	clock := clockText(frame.Now)
	clockColor := theme.ClockForeground
	clockX := px(m.pillX+expandedPadX, scale)
	clockBaseline := centeredBaseline(faces, top, rowHeight, clock)
	canvas.DrawStringBold(faces, clockX, clockBaseline, clock, clockColor)

	centerX := px(m.pillX+m.pillW/2, scale)
	maxWidth := px(m.pillW-2*expandedPadX, scale)
	hasMedia := frame.Media.Visible && frame.Media.Title != ""
	title := frame.Media.Title
	titleColor := theme.MediaForeground
	if !hasMedia || title == "" {
		title = "No media"
		titleColor = theme.MenuDimForeground
	} else if frame.Media.Paused {
		titleColor = theme.MenuSecondaryForeground
	}
	title = ellipsizeBold(faces, title, maxWidth)
	titleTop := px(m.pillY+expandedTitleTop, scale)
	titleHeight := px(expandedTitleHeight, scale)
	titleBaseline := centeredBaseline(faces, titleTop, titleHeight, title)
	titleWidth := int32(faces.MeasureStringBold(title))
	canvas.DrawStringBold(faces, centerX-titleWidth/2, titleBaseline, title, titleColor)

	if hasMedia && frame.Media.Artist != "" {
		artist := ellipsizeRegular(faces, frame.Media.Artist, maxWidth)
		artistTop := px(m.pillY+expandedArtistTop, scale)
		artistHeight := px(expandedArtistHeight, scale)
		artistBaseline := centeredBaseline(faces, artistTop, artistHeight, artist)
		artistWidth := int32(faces.MeasureString(artist))
		canvas.DrawString(faces, centerX-artistWidth/2, artistBaseline, artist, theme.MenuSecondaryForeground)
	}

	drawTransportButton(canvas, faces, scale, layout.prev, prevGlyph, HitPrev, frame)
	playPauseGlyph := playGlyph
	if frame.Media.Playing {
		playPauseGlyph = pauseGlyph
	}
	drawTransportButton(canvas, faces, scale, layout.playPause, playPauseGlyph, HitPlayPause, frame)
	drawTransportButton(canvas, faces, scale, layout.next, nextGlyph, HitNext, frame)

	if frame.Recording {
		drawRecordingStop(canvas, faces, scale, layout.stop, frame.Hover == HitRecording)
	}
}

func drawTransportButton(canvas *render.Canvas, faces *render.FaceSet, scale int32, box floatRect, glyph glyphDef, target HitTarget, frame Frame) {
	physical := box.physical(scale)
	hovered := frame.Hover == target
	if hovered {
		canvas.FillRoundRect(physical.X, physical.Y, physical.Width, physical.Height, px(8, scale), theme.AccentSurface)
	}
	hasMedia := frame.Media.Visible
	foreground := theme.MenuSecondaryForeground
	if !hasMedia {
		foreground = theme.MenuDimForeground
	} else if target == HitPlayPause && frame.Media.Playing {
		foreground = theme.AccentForeground
	}
	if hovered {
		foreground = theme.MenuHoverForeground
	}
	drawGlyphCentered(canvas, faces, physical, glyph, foreground)
}

func drawRecordingStop(canvas *render.Canvas, faces *render.FaceSet, scale int32, box floatRect, hovered bool) {
	physical := box.physical(scale)
	fill := theme.MenuSelectedBackground
	if hovered {
		fill = theme.MenuHoverBackground
	}
	radius := int32(math.Round(expandedStopHeight / 2 * float64(scale)))
	canvas.FillAndStrokeRoundRect(physical.X, physical.Y, physical.Width, physical.Height,
		radius, radius, radius, radius, scale, fill, theme.RecordingDot)
	label := "Stop"
	width := int32(faces.MeasureStringBold(label))
	centerX := physical.X + (physical.Width-width)/2
	baseline := centeredBaseline(faces, physical.Y, physical.Height, label)
	canvas.DrawStringBold(faces, centerX, baseline, label, theme.RecordingDot)
}

func drawGlyphCentered(canvas *render.Canvas, faces *render.FaceSet, box wl.InputRect, glyph glyphDef, foreground color.RGBA) {
	bounds, ok := faces.IconBounds(glyph.r)
	if !ok {
		return
	}
	penX := box.X + (box.Width-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
	penY := box.Y + (box.Height-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
	canvas.DrawStringIcon(faces, penX, penY, glyph.s, foreground)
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

func ellipsizeRegular(faces *render.FaceSet, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	const ellipsis = "…"
	ellipsisWidth := int32(faces.MeasureString(ellipsis))
	if ellipsisWidth > maxWidth {
		return ""
	}
	total := int32(0)
	cut := 0
	for index, r := range text {
		runeWidth := int32(0)
		if faces.Primary != nil {
			runeWidth = int32(faces.Primary.Advance(r))
		}
		if runeWidth == 0 && faces.Fallback != nil {
			runeWidth = int32(faces.Fallback.Advance(r))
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
