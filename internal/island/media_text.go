package island

import (
	"strconv"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// mediaTextKey captures the mutable presentation inputs that affect prepared
// media strings. It is compared without allocation; the single-entry cache is
// bounded to the current visible view and holds no per-track history. Compact
// text keys on its effective title width and displayed source strings; timeline
// seconds only participate for the expanded media card.
type mediaTextKey struct {
	mode        Mode
	panel       PanelKind
	scale       int32
	faces       *render.FaceSet
	clockMinute int64
	titleWidth  float64
	title       string
	artist      string
	album       string
	length      time.Duration
	positionSec int64
	positionOK  bool
	visible     bool

	recordingElapsedKey   int64
	recordingElapsedKnown bool
	osdPercent            int
	workspaceSelectedIdx  int
	timerPhase            TimerPhase
	timerSeconds          int64
	timerDone             bool
	timerAvail            int32
}

type mediaTextCache struct {
	valid               bool
	key                 mediaTextKey
	clockText           string
	compactTitle        string
	compactTruncated    bool
	cardTitle           string
	cardSub             string
	elapsed             string
	total               string
	recordingElapsedBuf [20]byte
	recordingElapsedLen uint8
	workspaceIdx        string
	osdText             string
	dateText            string
	titleEmpty          bool
	timerBuf            [20]byte
	timerLen            uint8
	timerPauseBars      bool
}

var (
	clockTextTable     [24 * 60]string
	percentTextTable   [201]string
	workspaceIdxTable  [100]string
	asciiGlyphStrings  [128]string
	timerPrefixRunning = [...]byte{'T', 'i', 'm', 'e', 'r', ' '}
	timerPrefixPaused  = [...]byte{'P', 'a', 'u', 's', 'e', 'd', ' '}
	timerIdleBytes     = [...]byte{'T', 'i', 'm', 'e', 'r'}
	timerIdleShort     = [...]byte{'T', 'm', 'r'}
	timerIdleTiny      = [...]byte{'T'}
	timerDoneBytes     = [...]byte{'T', 'i', 'm', 'e', 'r', ' ', 'd', 'o', 'n', 'e'}
	timerHeaderDone    = [...]byte{'D', 'o', 'n', 'e'}
	timerDoneShort     = [...]byte{'E', 'n', 'd'}
	timerDoneTiny      = [...]byte{'!'}
)

func init() {
	for minuteOfDay := range clockTextTable {
		hour := minuteOfDay / 60
		minute := minuteOfDay % 60
		var buf [5]byte
		buf[0] = byte('0' + hour/10)
		buf[1] = byte('0' + hour%10)
		buf[2] = ':'
		buf[3] = byte('0' + minute/10)
		buf[4] = byte('0' + minute%10)
		clockTextTable[minuteOfDay] = string(buf[:])
	}
	for p := range percentTextTable {
		percentTextTable[p] = strconv.Itoa(p) + "%"
	}
	for idx := range workspaceIdxTable {
		workspaceIdxTable[idx] = strconv.Itoa(idx)
	}
	for b := range asciiGlyphStrings {
		asciiGlyphStrings[b] = string([]byte{byte(b)})
	}
}

func formatWorkspaceIndex(idx int) string {
	if idx >= 0 && idx < len(workspaceIdxTable) {
		return workspaceIdxTable[idx]
	}
	return strconv.Itoa(idx)
}

func recordingElapsedDisplayKey(elapsed time.Duration) int64 {
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := int64(elapsed / time.Second)
	if seconds >= 100*3600 {
		return 100*3600 + (seconds / 3600)
	}
	return seconds
}

// prepareFrameTextLocked fills the presentation-ready, allocation-free strings
// on frame for the current view.
func (i *Island) prepareFrameTextLocked(frame *Frame, width, scale int32) {
	prepareMediaFrameText(&i.mediaText, i.faces, frame, width, scale)
}

func prepareMediaFrameText(cache *mediaTextCache, faces *render.FaceSet, frame *Frame, width, scale int32) {
	if frame == nil || cache == nil {
		return
	}
	if scale < 1 {
		scale = 1
	}
	panel := effectivePanel(*frame)
	compact := frame.Mode == ModeMedia
	expandedMedia := frame.Mode == ModeExpanded && panel == PanelMedia
	m := metricsFor(*frame, width, scale)
	titleWidth := float64(theme.IslandMediaTitleWidth)
	if compact {
		layout := compactLayoutForMetrics(frame.Mode, m, frameCompactStatus(*frame))
		primaryM := m
		primaryM.pillW = layout.primaryWidth
		titleWidth = layoutCompactMedia(primaryM).title.w
	}
	positionSec := int64(0)
	if expandedMedia && frame.MediaPosKnown && frame.MediaPosition > 0 {
		positionSec = int64(frame.MediaPosition / time.Second)
	}
	if frame.WorkspaceWindow.Count == 0 || frame.WorkspaceWindow.Total == 0 {
		if len(frame.Workspaces) > 0 {
			frame.WorkspaceWindow = workspaceWindowInfoFor(frame.Workspaces)
		}
	}
	timerFrame := frame.Mode == ModeTimer || (frame.Mode == ModeExpanded && panel == PanelTimer)
	var timerAvail int32
	if timerFrame {
		if frame.Mode == ModeTimer {
			layout := compactLayoutForMetrics(frame.Mode, m, frameCompactStatus(*frame))
			leftLimit, rightLimit := compactTimerBounds(m, layout, scale)
			if rightLimit > leftLimit {
				timerAvail = rightLimit - leftLimit
			}
		} else {
			availLogical := float64(theme.IslandTimerCardWidth) - 2*float64(theme.IslandTimerButtonMarginX)
			timerAvail = px(availLogical, scale)
		}
	}
	key := mediaTextKey{
		mode:       frame.Mode,
		panel:      panel,
		scale:      scale,
		faces:      faces,
		titleWidth: titleWidth,
	}
	if timerFrame {
		key.timerPhase = frame.Timer.Phase
		key.timerSeconds = timerDisplaySeconds(frame.Timer.Remaining)
		key.timerDone = frame.TimerDone
		key.timerAvail = timerAvail
	}
	if !frame.Now.IsZero() && (frame.Mode == ModeClock || frame.Mode == ModeExpanded) {
		key.clockMinute = frame.Now.Unix() / 60
	}
	if frame.Mode == ModeClock && frame.Recording && frame.RecordingElapsedKnown {
		key.recordingElapsedKey = recordingElapsedDisplayKey(frame.RecordingElapsed)
		key.recordingElapsedKnown = true
	}
	if frame.Mode == ModeOSD {
		key.osdPercent = frame.OSD.clamped().Percent
	}
	if frame.Mode == ModeWorkspace {
		key.workspaceSelectedIdx = frame.WorkspaceWindow.SelectedIdx
	}
	switch {
	case compact:
		key.title = frame.Media.Title
		key.artist = frame.Media.Artist
	case expandedMedia:
		key.visible = frame.Media.Visible
		key.title = frame.Media.Title
		key.artist = frame.Media.Artist
		key.album = frame.Media.Album
		key.length = frame.Media.Length
		key.positionSec = positionSec
		key.positionOK = frame.MediaPosKnown
	}
	if !cache.valid || cache.key != key {
		next := mediaTextCache{valid: true, key: key}
		if frame.Mode == ModeClock || frame.Mode == ModeExpanded {
			next.clockText = clockText(frame.Now)
		}
		if key.recordingElapsedKnown {
			next.recordingElapsedBuf, next.recordingElapsedLen = formatRecordingElapsedBuf(frame.RecordingElapsed)
		}
		if frame.Mode == ModeOSD {
			next.osdText = formatPercent(key.osdPercent)
		}
		if frame.Mode == ModeWorkspace && frame.WorkspaceWindow.SelectedIdx > 0 {
			next.workspaceIdx = formatWorkspaceIndex(frame.WorkspaceWindow.SelectedIdx)
		}
		if expandedMedia && !frame.Media.Visible {
			next.dateText = formatDateText(frame.Now)
		}
		if timerFrame {
			if faces != nil && (faces.Primary != nil || faces.Bold != nil) {
				next.timerBuf, next.timerLen, next.timerPauseBars = formatTimerText(faces, frame, panel == PanelTimer, timerAvail, scale)
			}
		}
		if faces != nil && (faces.Primary != nil || faces.Bold != nil) {
			if compact {
				compactLayout := compactLayoutForMetrics(frame.Mode, m, frameCompactStatus(*frame))
				primaryM := m
				primaryM.pillW = compactLayout.primaryWidth
				layout := layoutCompactMedia(primaryM)
				raw := mediaPrimaryLabel(frame.Media)
				next.titleEmpty = raw == ""
				if raw == "" {
					raw = "No media"
				}
				next.compactTitle, next.compactTruncated = ellipsizeBoldParts(faces, raw, px(layout.title.w, scale))
			}
			if expandedMedia && frame.Media.Visible {
				rawElapsed, rawTotal := mediaTimelineTextsFor(frame.Media.Length, frame.MediaPosition, frame.MediaPosKnown)
				slot := mediaTimestampSlot(faces, rawElapsed, rawTotal, scale)
				layout := layoutMediaCard(m, slot)
				rawTitle := mediaPrimaryLabel(frame.Media)
				next.titleEmpty = rawTitle == ""
				if rawTitle == "" {
					rawTitle = "No media"
				}
				next.cardTitle = ellipsizeFace(titleFaceSet(faces), rawTitle, px(layout.title.w, scale))
				next.cardSub = ellipsizeFace(primaryFaceSet(faces), mediaSubtitle(frame.Media), px(layout.subtitle.w, scale))
				timeSet := smallFaceSet(faces)
				maxTimeWidth := px(layout.slotWidth, scale)
				next.elapsed = ellipsizeFace(timeSet, rawElapsed, maxTimeWidth)
				next.total = ellipsizeFace(timeSet, rawTotal, maxTimeWidth)
			}
		}
		*cache = next
	}
	frame.PreparedMediaText = true
	frame.PreparedClockText = cache.clockText
	frame.PreparedCompactTitle = cache.compactTitle
	frame.PreparedCompactTruncated = cache.compactTruncated
	frame.PreparedCardTitle = cache.cardTitle
	frame.PreparedCardSubtitle = cache.cardSub
	frame.PreparedElapsedText = cache.elapsed
	frame.PreparedTotalText = cache.total
	frame.PreparedRecordingElapsedBuf = cache.recordingElapsedBuf
	frame.PreparedRecordingElapsedLen = cache.recordingElapsedLen
	frame.PreparedWorkspaceIndex = cache.workspaceIdx
	frame.PreparedOSDText = cache.osdText
	frame.PreparedDateText = cache.dateText
	frame.PreparedTitleEmpty = cache.titleEmpty
	frame.PreparedTimerTextBuf = cache.timerBuf
	frame.PreparedTimerTextLen = cache.timerLen
	frame.PreparedTimerPauseBars = cache.timerPauseBars
}

func timerDisplaySeconds(remaining time.Duration) int64 {
	if remaining <= 0 {
		return 0
	}
	seconds := int64(remaining / time.Second)
	if remaining%time.Second != 0 {
		seconds++
	}
	return seconds
}

func formatTimerClockBuf(seconds int64) ([20]byte, uint8) {
	var buf [20]byte
	if seconds < 0 {
		seconds = 0
	}
	pos := 0
	if seconds >= 3600 {
		hours := seconds / 3600
		minutes := (seconds % 3600) / 60
		secs := seconds % 60
		if hours >= 10 {
			buf[pos] = byte('0' + hours/10)
			pos++
		}
		buf[pos] = byte('0' + hours%10)
		pos++
		buf[pos] = ':'
		pos++
		buf[pos] = byte('0' + minutes/10)
		buf[pos+1] = byte('0' + minutes%10)
		pos += 2
		buf[pos] = ':'
		pos++
		buf[pos] = byte('0' + secs/10)
		buf[pos+1] = byte('0' + secs%10)
		pos += 2
		return buf, uint8(pos)
	}
	minutes := seconds / 60
	secs := seconds % 60
	buf[pos] = byte('0' + minutes/10)
	buf[pos+1] = byte('0' + minutes%10)
	buf[pos+2] = ':'
	buf[pos+3] = byte('0' + secs/10)
	buf[pos+4] = byte('0' + secs%10)
	return buf, 5
}

func copyTimerBytes(dst *[20]byte, pos int, src []byte) int {
	for index := 0; index < len(src) && pos < len(dst); index++ {
		dst[pos] = src[index]
		pos++
	}
	return pos
}

func formatTimerShortBuf(seconds int64) ([20]byte, uint8) {
	var buf [20]byte
	if seconds < 0 {
		seconds = 0
	}
	var value int64
	var unit byte
	switch {
	case seconds >= 3600:
		value = seconds / 3600
		unit = 'h'
	case seconds >= 60:
		value = seconds / 60
		unit = 'm'
	default:
		value = seconds
		unit = 's'
	}
	pos := 0
	if value >= 10 {
		buf[pos] = byte('0' + value/10)
		pos++
	}
	buf[pos] = byte('0' + value%10)
	pos++
	buf[pos] = unit
	pos++
	return buf, uint8(pos)
}

func formatTimerText(faces *render.FaceSet, frame *Frame, panelTimer bool, availPx, scale int32) ([20]byte, uint8, bool) {
	var out [20]byte
	if frame == nil {
		return out, 0, false
	}
	cell := tabularDigitCell(faces)
	if frame.TimerDone {
		if panelTimer {
			pos := copyTimerBytes(&out, 0, timerHeaderDone[:])
			return out, uint8(pos), false
		}
		pos := copyTimerBytes(&out, 0, timerDoneBytes[:])
		if availPx <= 0 || tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		pos = copyTimerBytes(&out, 0, timerHeaderDone[:])
		if tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		pos = copyTimerBytes(&out, 0, timerDoneShort[:])
		if tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		pos = copyTimerBytes(&out, 0, timerDoneTiny[:])
		return out, uint8(pos), false
	}
	seconds := timerDisplaySeconds(frame.Timer.Remaining)
	clockBuf, clockLen := formatTimerClockBuf(seconds)
	clock := clockBuf[:clockLen]
	if panelTimer {
		if frame.Timer.Phase == TimerIdle {
			pos := copyTimerBytes(&out, 0, timerIdleBytes[:])
			return out, uint8(pos), false
		}
		if frame.Timer.Phase == TimerPaused {
			pos := copyTimerBytes(&out, 0, clock)
			return out, uint8(pos), true
		}
		pos := copyTimerBytes(&out, 0, clock)
		return out, uint8(pos), false
	}
	if frame.Timer.Phase == TimerIdle {
		pos := copyTimerBytes(&out, 0, timerIdleBytes[:])
		if availPx <= 0 || tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		pos = copyTimerBytes(&out, 0, timerIdleShort[:])
		if tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		pos = copyTimerBytes(&out, 0, timerIdleTiny[:])
		return out, uint8(pos), false
	}
	if frame.Timer.Phase == TimerPaused {
		pos := copyTimerBytes(&out, 0, timerPrefixPaused[:])
		pos = copyTimerBytes(&out, pos, clock)
		if availPx > 0 && tabularBytesWidth(faces, out[:pos], cell) <= availPx {
			return out, uint8(pos), false
		}
		barsAndGap := timerPauseBarsWidth(scale) + px(float64(theme.IslandTimerPauseTextGap), scale)
		clockW := tabularBytesWidth(faces, clock, cell)
		if availPx <= 0 || barsAndGap+clockW <= availPx {
			pos = copyTimerBytes(&out, 0, clock)
			return out, uint8(pos), true
		}
		if clockW <= availPx {
			pos = copyTimerBytes(&out, 0, clock)
			return out, uint8(pos), false
		}
		shortBuf, shortLen := formatTimerShortBuf(seconds)
		short := shortBuf[:shortLen]
		shortW := tabularBytesWidth(faces, short, cell)
		if barsAndGap+shortW <= availPx {
			pos = copyTimerBytes(&out, 0, short)
			return out, uint8(pos), true
		}
		if shortW <= availPx {
			pos = copyTimerBytes(&out, 0, short)
			return out, uint8(pos), false
		}
		return out, 0, true
	}
	pos := copyTimerBytes(&out, 0, timerPrefixRunning[:])
	pos = copyTimerBytes(&out, pos, clock)
	if availPx > 0 && tabularBytesWidth(faces, out[:pos], cell) <= availPx {
		return out, uint8(pos), false
	}
	clockW := tabularBytesWidth(faces, clock, cell)
	if availPx <= 0 || clockW <= availPx {
		pos = copyTimerBytes(&out, 0, clock)
		return out, uint8(pos), false
	}
	shortBuf, shortLen := formatTimerShortBuf(seconds)
	short := shortBuf[:shortLen]
	if tabularBytesWidth(faces, short, cell) <= availPx {
		pos = copyTimerBytes(&out, 0, short)
		return out, uint8(pos), false
	}
	pos = copyTimerBytes(&out, 0, timerIdleTiny[:])
	return out, uint8(pos), false
}

func formatRecordingElapsedBuf(elapsed time.Duration) ([20]byte, uint8) {
	var buf [20]byte
	if elapsed < 0 {
		elapsed = 0
	}
	total := int64(elapsed / time.Second)
	if total >= 100*3600 {
		hours := total / 3600
		out := strconv.AppendInt(buf[:0], hours, 10)
		out = append(out, 'h')
		return buf, uint8(len(out))
	}
	out := buf[:0]
	if total >= 3600 {
		hours := total / 3600
		minutes := (total % 3600) / 60
		seconds := total % 60
		out = strconv.AppendInt(out, hours, 10)
		out = append(out, ':')
		out = append(out, byte('0'+minutes/10), byte('0'+minutes%10))
		out = append(out, ':')
		out = append(out, byte('0'+seconds/10), byte('0'+seconds%10))
		return buf, uint8(len(out))
	}
	minutes := total / 60
	seconds := total % 60
	out = append(out, byte('0'+minutes/10), byte('0'+minutes%10))
	out = append(out, ':')
	out = append(out, byte('0'+seconds/10), byte('0'+seconds%10))
	return buf, uint8(len(out))
}

// formatRecordingElapsed formats a floor-second recording age as mm:ss below
// one hour, h:mm:ss at 1..99 hours, and whole hours from 100 hours onward.
func formatRecordingElapsed(elapsed time.Duration) string {
	buf, n := formatRecordingElapsedBuf(elapsed)
	return string(buf[:n])
}

func formatDateText(now time.Time) string {
	return now.Weekday().String() + ", " + strconv.Itoa(now.Day()) + " " + now.Month().String() + " " + strconv.Itoa(now.Year())
}
