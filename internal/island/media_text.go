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
}

var (
	clockTextTable    [24 * 60]string
	percentTextTable  [201]string
	workspaceIdxTable [100]string
	asciiGlyphStrings [128]string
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
	key := mediaTextKey{
		mode:       frame.Mode,
		panel:      panel,
		scale:      scale,
		faces:      faces,
		titleWidth: titleWidth,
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
