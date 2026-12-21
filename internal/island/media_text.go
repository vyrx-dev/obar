package island

import (
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
)

// mediaTextKey captures the mutable presentation inputs that affect prepared
// media strings. It is compared without allocation; the single-entry cache is
// bounded to the current visible view and holds no per-track history.
type mediaTextKey struct {
	mode           Mode
	panel          PanelKind
	recording      bool
	recordingSec   int64
	recordingKnown bool
	scale          int32
	media          MediaInfo
	positionSec    int64
	positionOK     bool
	clockMinute    int64
	pillW          float64
	pillH          float64
	workspaces     int
	faces          *render.FaceSet
}

type mediaTextCache struct {
	valid            bool
	key              mediaTextKey
	clockText        string
	compactTitle     string
	cardTitle        string
	cardSub          string
	elapsed          string
	total            string
	recordingText    string
	recordingBounded string
	titleEmpty       bool
}

// prepareFrameTextLocked fills the presentation-ready, allocation-free strings
// on frame for the current view. Standalone Draw callers that do not populate
// these fields still get the deterministic fallback preparation.
func (i *Island) prepareFrameTextLocked(frame *Frame, width, scale int32) {
	prepareMediaFrameText(&i.mediaText, i.faces, frame, width, scale)
}

var (
	standaloneTextMu    sync.Mutex
	standaloneTextCache mediaTextCache
)

func prepareStandaloneFrameText(frame *Frame, faces *render.FaceSet, width, scale int32) {
	standaloneTextMu.Lock()
	prepareMediaFrameText(&standaloneTextCache, faces, frame, width, scale)
	standaloneTextMu.Unlock()
}

func prepareMediaFrameText(cache *mediaTextCache, faces *render.FaceSet, frame *Frame, width, scale int32) {
	if frame == nil {
		return
	}
	if scale < 1 {
		scale = 1
	}
	positionSec := int64(0)
	if frame.MediaPosKnown && frame.MediaPosition > 0 {
		positionSec = int64(frame.MediaPosition / time.Second)
	}
	recordingSec := int64(0)
	if frame.RecordingElapsed > 0 {
		recordingSec = int64(frame.RecordingElapsed / time.Second)
	}
	key := mediaTextKey{
		mode:           frame.Mode,
		panel:          effectivePanel(*frame),
		recording:      frame.Recording,
		recordingSec:   recordingSec,
		recordingKnown: frame.RecordingKnown,
		scale:          scale,
		media:          frame.Media,
		positionSec:    positionSec,
		positionOK:     frame.MediaPosKnown,
		pillW:          frame.PillW,
		pillH:          frame.PillH,
		workspaces:     len(frame.Workspaces),
		faces:          faces,
	}
	if !frame.Now.IsZero() {
		key.clockMinute = frame.Now.Unix() / 60
	}
	if !cache.valid || cache.key != key {
		next := mediaTextCache{valid: true, key: key}
		next.clockText = clockText(frame.Now)
		if frame.Recording && frame.RecordingKnown {
			next.recordingText = formatMediaTime(frame.RecordingElapsed)
			next.recordingBounded = boundedRecordingTime(frame.RecordingElapsed)
		}
		if faces != nil && (faces.Primary != nil || faces.Bold != nil) {
			m := metricsFor(*frame, width, scale)
			if frame.Mode == ModeMedia {
				primaryM := m
				if frame.Recording {
					primaryM.pillW -= compactRecordingReserve(m, *frame)
					if primaryM.pillW < 0 {
						primaryM.pillW = 0
					}
				}
				layout := layoutCompactMedia(primaryM)
				raw := mediaPrimaryLabel(frame.Media)
				next.titleEmpty = raw == ""
				if raw == "" {
					raw = "No media"
				}
				next.compactTitle = ellipsizeBold(faces, raw, px(layout.title.w, scale))
			}
			if frame.Mode == ModeExpanded && effectivePanel(*frame) == PanelMedia && frame.Media.Visible {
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
				next.elapsed = rawElapsed
				next.total = rawTotal
			}
		}
		*cache = next
	}
	frame.PreparedMediaText = true
	frame.PreparedClockText = cache.clockText
	frame.PreparedCompactTitle = cache.compactTitle
	frame.PreparedCardTitle = cache.cardTitle
	frame.PreparedCardSubtitle = cache.cardSub
	frame.PreparedElapsedText = cache.elapsed
	frame.PreparedTotalText = cache.total
	frame.PreparedRecordingText = cache.recordingText
	frame.PreparedRecordingBounded = cache.recordingBounded
	frame.PreparedTitleEmpty = cache.titleEmpty
}
