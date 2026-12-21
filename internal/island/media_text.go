package island

import (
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
}

type mediaTextCache struct {
	valid        bool
	key          mediaTextKey
	clockText    string
	compactTitle string
	cardTitle    string
	cardSub      string
	elapsed      string
	total        string
	titleEmpty   bool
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
		primaryM := compactPrimaryMetrics(m, frame.Recording)
		titleWidth = layoutCompactMedia(primaryM).title.w
	}
	positionSec := int64(0)
	if expandedMedia && frame.MediaPosKnown && frame.MediaPosition > 0 {
		positionSec = int64(frame.MediaPosition / time.Second)
	}
	key := mediaTextKey{
		mode:       frame.Mode,
		panel:      panel,
		scale:      scale,
		faces:      faces,
		titleWidth: titleWidth,
	}
	if !frame.Now.IsZero() {
		key.clockMinute = frame.Now.Unix() / 60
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
		next.clockText = clockText(frame.Now)
		if faces != nil && (faces.Primary != nil || faces.Bold != nil) {
			if compact {
				primaryM := compactPrimaryMetrics(m, frame.Recording)
				layout := layoutCompactMedia(primaryM)
				raw := mediaPrimaryLabel(frame.Media)
				next.titleEmpty = raw == ""
				if raw == "" {
					raw = "No media"
				}
				next.compactTitle = ellipsizeBold(faces, raw, px(layout.title.w, scale))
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
	frame.PreparedCardTitle = cache.cardTitle
	frame.PreparedCardSubtitle = cache.cardSub
	frame.PreparedElapsedText = cache.elapsed
	frame.PreparedTotalText = cache.total
	frame.PreparedTitleEmpty = cache.titleEmpty
}
