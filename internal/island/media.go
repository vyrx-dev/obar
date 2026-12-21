package island

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Artwork is one immutable prepared current-track cover: a tightly packed
// physical-size large view and compact view sharing one backing allocation.
// Draw only composites these native-size views; it never decodes, scales or
// allocates.
type Artwork struct {
	Large *image.NRGBA
	Small *image.NRGBA
}

// eqPausedExpanded is the static expanded paused waveform. Compact paused
// media rests on the clock instead.
var eqPausedExpanded = theme.IslandEQPausedExpanded

// mediaVisibleFor reports whether mode/panel can display media artwork, EQ or
// the media card. This is intentionally independent of Panel() alone: Phase 1
// keeps the underlying panel open while OSD or workspace holds cover it.
func mediaVisibleFor(mode Mode, panel PanelKind) bool {
	return mode == ModeMedia || (mode == ModeExpanded && panel == PanelMedia)
}

// mediaAnimationAllowed is the sole recurring animation permission for the
// five-bar EQ and timeline updates. Paused media never animates.
func mediaAnimationAllowed(state *State, closed, externalPacing bool) bool {
	return state != nil &&
		!closed &&
		!externalPacing &&
		mediaVisibleFor(state.Mode, state.Panel()) &&
		state.Media.Visible &&
		state.Media.Playing &&
		!state.Media.Paused
}

// mediaCardVisible reports whether the expanded media card is effectively
// visible (not covered by OSD, workspace or another panel).
func mediaCardVisible(state *State) bool {
	return state != nil && state.Mode == ModeExpanded && state.Panel() == PanelMedia
}

// mediaArtworkVisible reports whether either compact or expanded artwork is
// currently on screen.
func mediaArtworkVisible(state *State) bool {
	return state != nil && mediaVisibleFor(state.Mode, state.Panel()) && state.Media.Visible
}

// mediaPrimaryLabel returns the compact/expanded primary label. Playing media
// with an empty title falls back to the cleaned artist string.
func mediaPrimaryLabel(media MediaInfo) string {
	if title := strings.TrimSpace(media.Title); title != "" {
		return title
	}
	return cleanMediaArtist(media.Artist)
}

func cleanMediaArtist(artist string) string {
	parts := strings.Split(artist, ",")
	clean := parts[:0]
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			clean = append(clean, part)
		}
	}
	return strings.Join(clean, ", ")
}

// mediaSubtitle joins nonempty artists with ", " and appends " · " plus the
// album only when both are present. When the artist substitutes for a missing
// title it is not repeated in the subtitle.
func mediaSubtitle(media MediaInfo) string {
	artist := cleanMediaArtist(media.Artist)
	album := strings.TrimSpace(media.Album)
	title := strings.TrimSpace(media.Title)
	if title == "" {
		artist = ""
	}
	switch {
	case artist != "" && album != "":
		return artist + " · " + album
	case artist != "":
		return artist
	default:
		return album
	}
}

// eqHeights samples the five continuous equalizer bar heights for elapsed
// monotonic time. The primary travelling sine keeps visual continuity across
// the bars; each bar adds a slower independent secondary sine. Expanded
// playing bars add 2 px; paused expanded media draws its static waveform.
func eqHeights(elapsed time.Duration, expanded, playing bool) [5]float64 {
	if !playing {
		return eqPausedExpanded
	}
	t := elapsed.Seconds()
	if t < 0 {
		t = 0
	}
	var heights [5]float64
	for i := range heights {
		primary := 2*math.Pi*t/theme.IslandEQPrimaryPeriod +
			theme.IslandEQPrimaryOffset - theme.IslandEQPrimarySlope*float64(i)
		secondary := 2*math.Pi*t/theme.IslandEQPeriods[i] + theme.IslandEQPhases[i]
		h := theme.IslandEQBaseHeight + theme.IslandEQPrimaryAmp*math.Sin(primary) +
			theme.IslandEQSecondaryAmp*math.Sin(secondary)
		if expanded {
			h += theme.IslandEQExpandedOffset
		}
		heights[i] = h
	}
	return heights
}

// eqElapsed returns non-negative monotonic elapsed time since the animation
// epoch. A delayed compositor callback samples the current time directly, so
// missed frames are never replayed.
func eqElapsed(origin, now time.Time) time.Duration {
	if origin.IsZero() || now.Before(origin) {
		return 0
	}
	return now.Sub(origin)
}

func mediaRate(rate float64) float64 {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 1.0
	}
	return rate
}

// mediaPosition is the timeline anchor under Island.mu.
type mediaPosition struct {
	generation uint64
	position   time.Duration
	sampledAt  time.Time
	known      bool
	seekEpoch  uint64
}

// elapsed extrapolates a known anchor from monotonic elapsed time scaled by
// rate, clamping to [0, Length] when a length is known and guarding duration
// conversion against overflow.
func (p mediaPosition) elapsed(now time.Time, playing bool, rate float64, length time.Duration) time.Duration {
	if !p.known {
		return 0
	}
	current := p.position
	if playing && !p.sampledAt.IsZero() {
		elapsed := now.Sub(p.sampledAt)
		if elapsed > 0 {
			advance := float64(elapsed) * mediaRate(rate)
			total := float64(current) + advance
			if length > 0 && total >= float64(length) {
				return length
			}
			if total <= 0 {
				return 0
			}
			const maxSeconds = float64(math.MaxInt64-4096) / float64(time.Second)
			if total/float64(time.Second) >= maxSeconds {
				return time.Duration(math.MaxInt64 - 4096)
			}
			return time.Duration(total)
		}
	}
	if current < 0 {
		return 0
	}
	if length > 0 && current > length {
		return length
	}
	return current
}

// MediaInteractionKind identifies one successful manual media action whose
// completion may clear a compact Clock preference.
type MediaInteractionKind uint8

const (
	MediaInteractionPrev MediaInteractionKind = iota
	MediaInteractionPlayPause
	MediaInteractionNext
	MediaInteractionSeek
)

// MediaAnchor is a snapshot of the island's current timeline anchor plus the
// metadata needed by seek dispatch to compute a relative offset without
// holding Island.mu across a D-Bus call.
type MediaAnchor struct {
	Generation  uint64
	Position    time.Duration
	SampledAt   time.Time
	Known       bool
	SeekEpoch   uint64
	TimelineRev uint64
	Playing     bool
	Rate        float64
	Length      time.Duration
}

// Elapsed resolves the anchor at now using the same arithmetic as the island
// renderer.
func (a MediaAnchor) Elapsed(now time.Time) (time.Duration, bool) {
	if !a.Known {
		return 0, false
	}
	position := mediaPosition{
		generation: a.Generation,
		position:   a.Position,
		sampledAt:  a.SampledAt,
		known:      true,
	}
	return position.elapsed(now, a.Playing, a.Rate, a.Length), true
}

func mediaSeekEnabled(media MediaInfo) bool {
	return media.Visible && media.CanControl && media.CanSeek && media.Length > 0
}

func mediaPrevEnabled(media MediaInfo) bool {
	return media.Visible && media.CanControl && media.CanGoPrevious
}

func mediaPlayPauseEnabled(media MediaInfo) bool {
	if !media.Visible || !media.CanControl {
		return false
	}
	if media.Playing && !media.Paused {
		return media.CanPause
	}
	return media.CanPlay
}

func mediaNextEnabled(media MediaInfo) bool {
	return media.Visible && media.CanControl && media.CanGoNext
}

func mediaTransportEnabled(media MediaInfo, target HitTarget) bool {
	switch target {
	case HitPrev:
		return mediaPrevEnabled(media)
	case HitPlayPause:
		return mediaPlayPauseEnabled(media)
	case HitNext:
		return mediaNextEnabled(media)
	default:
		return false
	}
}

// formatMediaTime formats m:ss below one hour and h:mm:ss at or above it.
func formatMediaTime(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	seconds := int64(duration / time.Second)
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	remaining := seconds % 60
	var buf [24]byte
	out := buf[:0]
	if hours > 0 {
		out = strconv.AppendInt(out, hours, 10)
		out = append(out, ':')
		out = appendTwo(out, minutes)
	} else {
		out = strconv.AppendInt(out, minutes, 10)
	}
	out = append(out, ':')
	out = appendTwo(out, remaining)
	return string(out)
}

func appendTwo(dst []byte, value int64) []byte {
	dst = append(dst, byte('0'+value/10%10), byte('0'+value%10))
	return dst
}

// compactMediaLayout is the compact shell's slot geometry in logical pixels.
type compactMediaLayout struct {
	art          floatRect
	title        floatRect
	eq           floatRect
	fits         bool
	titleMaxPx   float64
	showArtwork  bool
	showEQ       bool
	showTitle    bool
	contentWidth float64
}

func layoutCompactMedia(m pillMetrics) compactMediaLayout {
	art := floatRect{
		x: m.pillX + float64(theme.IslandCompactArtX),
		y: m.pillY + float64(theme.IslandCompactArtY),
		w: float64(theme.IslandCompactArtSize),
		h: float64(theme.IslandCompactArtSize),
	}
	eq := floatRect{
		x: m.pillX + float64(theme.IslandCompactEQX),
		y: m.pillY + float64(theme.IslandCompactEQY),
		w: float64(theme.IslandCompactEQWidth),
		h: float64(theme.IslandCompactEQHeight),
	}
	titleX := m.pillX + float64(theme.IslandCompactTitleX)
	titleW := float64(theme.IslandCompactTitleWidth)
	// During intermediate shell widths derive the title slot from the space
	// actually available before the EQ column; suppress text when exhausted.
	if available := m.pillW - float64(theme.IslandCompactTitleX) - 8; available < titleW {
		titleW = available
	}
	if titleW < 0 {
		titleW = 0
	}
	title := floatRect{
		x: titleX,
		y: m.pillY,
		w: titleW,
		h: float64(theme.IslandCompactTitleHeight),
	}
	fits := m.pillW >= float64(theme.IslandCompactEQX+theme.IslandCompactEQWidth) &&
		m.pillH >= float64(theme.IslandCompactArtY+theme.IslandCompactArtSize)
	layout := compactMediaLayout{
		art:          art,
		title:        title,
		eq:           eq,
		fits:         fits,
		titleMaxPx:   titleW,
		contentWidth: m.pillW,
		showArtwork:  art.x+art.w <= m.pillX+m.pillW && art.y+art.h <= m.pillY+m.pillH,
		showEQ:       eq.x+eq.w <= m.pillX+m.pillW && eq.y+eq.h <= m.pillY+m.pillH,
		showTitle:    title.w >= 8 && m.pillH >= float64(theme.IslandCompactArtY+theme.IslandCompactArtSize),
	}
	return layout
}

// mediaCardLayout is both the expanded media card geometry and the shared hit
// geometry. Origin is centered horizontally inside the current shell so the
// card never jumps during cross-tier or width morphs.
type mediaCardLayout struct {
	art       floatRect
	title     floatRect
	subtitle  floatRect
	eq        floatRect
	elapsed   floatRect
	track     floatRect
	seek      floatRect
	total     floatRect
	prev      floatRect
	playPause floatRect
	next      floatRect
	stop      floatRect
	recording floatRect
	fits      bool
	slotWidth float64
}

func mediaCardTargetOrigin(m pillMetrics) (float64, float64) {
	return m.pillX + (m.pillW-float64(theme.IslandMediaWidth))/2, m.pillY
}

func layoutMediaCard(m pillMetrics, timestampSlot float64) mediaCardLayout {
	originX, originY := mediaCardTargetOrigin(m)
	if timestampSlot < float64(theme.IslandMediaTimeWidth) {
		timestampSlot = float64(theme.IslandMediaTimeWidth)
	}
	maxSlot := float64(float64(352-32-8-float64(theme.IslandMediaTrackMinWidth)) / 2)
	if timestampSlot > maxSlot {
		timestampSlot = maxSlot
	}
	trackX := originX + float64(theme.IslandMediaElapsedX) + timestampSlot + float64(theme.IslandMediaTimestampGap)
	trackW := float64(theme.IslandMediaWidth-theme.IslandMediaElapsedX*2-8) - 2*timestampSlot
	if trackW < float64(theme.IslandMediaTrackMinWidth) {
		trackW = float64(theme.IslandMediaTrackMinWidth)
	}
	totalX := originX + float64(theme.IslandMediaWidth) - float64(theme.IslandMediaElapsedX) - timestampSlot
	transportY := originY + float64(theme.IslandMediaTransportY)
	return mediaCardLayout{
		art: floatRect{
			x: originX + float64(theme.IslandMediaArtX),
			y: originY + float64(theme.IslandMediaArtY),
			w: float64(theme.IslandMediaArtSize),
			h: float64(theme.IslandMediaArtSize),
		},
		title: floatRect{
			x: originX + float64(theme.IslandMediaTitleX),
			y: originY + float64(theme.IslandMediaTitleY),
			w: float64(theme.IslandMediaTitleWidth),
			h: float64(theme.IslandMediaTitleHeight),
		},
		subtitle: floatRect{
			x: originX + float64(theme.IslandMediaTitleX),
			y: originY + float64(theme.IslandMediaSubtitleY),
			w: float64(theme.IslandMediaTitleWidth),
			h: float64(theme.IslandMediaSubtitleHeight),
		},
		eq: floatRect{
			x: originX + float64(theme.IslandMediaEQX),
			y: originY + float64(theme.IslandMediaEQY),
			w: float64(theme.IslandMediaEQWidth),
			h: float64(theme.IslandMediaEQHeight),
		},
		elapsed: floatRect{
			x: originX + float64(theme.IslandMediaElapsedX),
			y: originY + float64(theme.IslandMediaTimeY),
			w: timestampSlot,
			h: float64(theme.IslandMediaTimeHeight),
		},
		track: floatRect{
			x: trackX,
			y: originY + float64(theme.IslandMediaTrackY),
			w: trackW,
			h: float64(theme.IslandMediaTrackHeight),
		},
		seek: floatRect{
			x: trackX,
			y: originY + float64(theme.IslandMediaSeekY),
			w: trackW,
			h: float64(theme.IslandMediaSeekHeight),
		},
		total: floatRect{
			x: totalX,
			y: originY + float64(theme.IslandMediaTimeY),
			w: timestampSlot,
			h: float64(theme.IslandMediaTimeHeight),
		},
		prev: floatRect{
			x: originX + float64(theme.IslandMediaPrevX),
			y: transportY,
			w: float64(theme.IslandMediaTransportWidth),
			h: float64(theme.IslandMediaTransportHeight),
		},
		playPause: floatRect{
			x: originX + float64(theme.IslandMediaPlayPauseX),
			y: transportY,
			w: float64(theme.IslandMediaTransportWidth),
			h: float64(theme.IslandMediaTransportHeight),
		},
		next: floatRect{
			x: originX + float64(theme.IslandMediaNextX),
			y: transportY,
			w: float64(theme.IslandMediaTransportWidth),
			h: float64(theme.IslandMediaTransportHeight),
		},
		stop: floatRect{
			x: originX + float64(theme.IslandMediaStopX),
			y: originY + float64(theme.IslandMediaStopY),
			w: float64(theme.IslandMediaStopWidth),
			h: float64(theme.IslandMediaStopHeight),
		},
		recording: floatRect{
			x: originX + float64(theme.IslandRecordingInfoX),
			y: originY + float64(theme.IslandRecordingInfoY),
			w: float64(theme.IslandRecordingInfoWidth),
			h: float64(theme.IslandRecordingInfoHeight),
		},
		fits:      m.pillW+0.001 >= float64(theme.IslandMediaWidth) && m.pillH+0.001 >= float64(theme.IslandMediaHeight),
		slotWidth: timestampSlot,
	}
}

// mediaTimestampSlot computes the shared timestamp slot width from the actual
// measured elapsed and total strings. If either exceeds the base 44 px slot
// both slots enlarge equally and the track shortens symmetrically, clamped so
// the track never drops below 120 px.
func mediaTimestampSlot(faces *render.FaceSet, elapsedText, totalText string, scale int32) float64 {
	if scale < 1 {
		scale = 1
	}
	slot := float64(theme.IslandMediaTimeWidth)
	if faces == nil {
		return slot
	}
	faceSet := timestampFaceSet(faces)
	measure := func(text string) float64 {
		if faceSet == nil || text == "" {
			return 0
		}
		return float64(faceSet.MeasureString(text)) / float64(scale)
	}
	needed := math.Max(measure(elapsedText), measure(totalText))
	if needed > slot {
		slot = math.Ceil(needed)
	}
	maxSlot := float64(float64(352-32-8-float64(theme.IslandMediaTrackMinWidth)) / 2)
	if slot > maxSlot {
		slot = maxSlot
	}
	return slot
}

// mediaSeekFraction maps a pointer x into [0,1] so both track endpoints are
// reachable: clamp(x-track.X, 0, track.Width-1) / (track.Width-1).
func mediaSeekFraction(x int32, track wl.InputRect) float64 {
	if track.Width <= 1 {
		return 0
	}
	offset := x - track.X
	if offset < 0 {
		offset = 0
	}
	if offset > track.Width-1 {
		offset = track.Width - 1
	}
	return float64(offset) / float64(track.Width-1)
}

// mediaSeekTarget converts a fraction into full-precision duration until the
// MPRIS microsecond boundary.
func mediaSeekTarget(fraction float64, length time.Duration) time.Duration {
	if fraction < 0 {
		fraction = 0
	} else if fraction > 1 {
		fraction = 1
	}
	if length <= 0 {
		return 0
	}
	return time.Duration(fraction * float64(length))
}

func mediaFraction(elapsed, length time.Duration) float64 {
	if length <= 0 || elapsed <= 0 {
		return 0
	}
	if elapsed >= length {
		return 1
	}
	return float64(elapsed) / float64(length)
}

// mediaScrub holds local scrub-preview state separate from the comparable
// media metadata and timeline anchor.
type mediaScrub struct {
	active      bool
	pending     bool
	pressID     uint64
	seekOpID    uint64
	generation  uint64
	length      time.Duration
	track       wl.InputRect
	fraction    float64
	elapsed     time.Duration
	previewKey  mediaPreviewKey
	previous    mediaPosition
	hasPrevious bool
}

type mediaPreviewKey struct {
	second int64
	width  int32
}

func mediaScrubPreviewKey(fraction float64, elapsed, length time.Duration, trackPixels int32) mediaPreviewKey {
	if trackPixels < 1 {
		trackPixels = 1
	}
	return mediaPreviewKey{
		second: int64(elapsed / time.Second),
		width:  int32(math.Round(fraction * float64(trackPixels))),
	}
}

// mediaTimelineTextsFor formats the displayed elapsed/total timestamps once
// for both timeline measurement and painting.
func mediaTimelineTextsFor(length, position time.Duration, positionKnown bool) (elapsed, total string) {
	elapsed = "--:--"
	if positionKnown {
		elapsed = formatMediaTime(position)
	}
	total = "--:--"
	if length > 0 {
		total = formatMediaTime(length)
	}
	return elapsed, total
}

// mediaTimelineFillWidth computes the rendered fill width in physical pixels
// using the same timestamp slot and track geometry as the expanded card.
func mediaTimelineFillWidth(faces *render.FaceSet, scale int32, length, position time.Duration, positionKnown bool) int32 {
	if length <= 0 || !positionKnown {
		return 0
	}
	if scale < 1 {
		scale = 1
	}
	elapsedText, totalText := mediaTimelineTextsFor(length, position, true)
	slot := mediaTimestampSlot(faces, elapsedText, totalText, scale)
	layout := layoutMediaCard(pillMetrics{}, slot)
	track := layout.track.physical(scale)
	if track.Width <= 0 {
		return 0
	}
	fraction := mediaFraction(position, length)
	width := int32(math.Round(fraction * float64(track.Width)))
	if width < 0 {
		return 0
	}
	if width > track.Width {
		return track.Width
	}
	return width
}

// mediaTimelineRepaintNeeded compares both the displayed whole second and the
// rendered physical fill width so sub-second paused movement that changes the
// filled segment still repaints.
func mediaTimelineRepaintNeeded(faces *render.FaceSet, scale int32, length time.Duration, oldKnown bool, oldPosition time.Duration, newKnown bool, newPosition time.Duration) bool {
	if mediaSecondChanged(oldKnown, oldPosition, newKnown, newPosition) {
		return true
	}
	if !oldKnown || !newKnown {
		return false
	}
	return mediaTimelineFillWidth(faces, scale, length, oldPosition, true) !=
		mediaTimelineFillWidth(faces, scale, length, newPosition, true)
}

// mediaInvalidationNeeded limits media metadata repaints to visible media
// content. A capability-only update in compact playing media does not repaint;
// the expanded card reflects every field it displays.
func mediaInvalidationNeeded(previous, next MediaInfo, mode Mode, panel PanelKind) bool {
	if !mediaVisibleFor(mode, panel) {
		return false
	}
	if mode == ModeExpanded && panel == PanelMedia {
		return previous != next
	}
	if mode == ModeMedia {
		return previous.Title != next.Title ||
			previous.Artist != next.Artist ||
			previous.Playing != next.Playing ||
			previous.Paused != next.Paused ||
			previous.Visible != next.Visible
	}
	return false
}
