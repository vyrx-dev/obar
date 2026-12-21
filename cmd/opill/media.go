package main

import (
	"context"
	"errors"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/mpris"
)

const (
	// mediaWorkerTimeout stays below the 3 s IPC reply timeout, including any
	// extra position lookup required for an ID-less relative seek.
	mediaWorkerTimeout = 2500 * time.Millisecond

	// mediaIPCMargin reserves time for the worker to reply before the IPC
	// handler's own timeout fires.
	mediaIPCMargin = 250 * time.Millisecond
)

var (
	errMediaControlUnsupported  = errors.New("media: control not supported")
	errMediaSeekingUnsupported  = errors.New("media: seeking not supported")
	errMediaDurationUnavailable = errors.New("media: duration unavailable")
	errMediaPositionUnavailable = errors.New("media: position unavailable")
)

// mediaClient is the subset of mpris.Client used by opill's bounded worker.
// Generation/owner-aware methods keep asynchronous work pinned to the captured
// selected track and unique D-Bus owner.
type mediaClient interface {
	SelectedForGeneration(generation uint64) (mpris.NowPlaying, string, error)
	PositionForGeneration(ctx context.Context, generation uint64) (time.Duration, bool)
	CallOwner(ctx context.Context, owner, method string, args ...any) error
}

type mediaJobKind uint8

const (
	mediaJobPlayPause mediaJobKind = iota
	mediaJobPrevious
	mediaJobNext
	mediaJobSeekSeconds
	mediaJobSeekPercent
	mediaJobSeekAbsolute
)

type mediaJob struct {
	kind        mediaJobKind
	verb        string
	generation  uint64
	issuedAt    time.Time
	seekOpID    uint64
	anchorEpoch uint64
	seconds     time.Duration
	percent     int
	target      time.Duration
	anchor      island.MediaAnchor
	hasAnchor   bool
	reply       chan string
	deadline    time.Time
	ctx         context.Context
}

type mediaSeekOutcome struct {
	kind         mediaJobKind
	generation   uint64
	seekOpID     uint64
	seekEpoch    uint64
	target       time.Duration
	hasTarget    bool
	dispatchedAt time.Time
	issuedAt     time.Time
	err          error
}

const (
	localSeekEchoWindow    = 500 * time.Millisecond
	localSeekEchoTolerance = 2 * time.Second
	maxLocalSeekRecords    = 8
)

type localSeekRecord struct {
	id           uint64
	generation   uint64
	issuedAt     time.Time
	dispatchedAt time.Time
	finishedAt   time.Time
	target       time.Duration
	inFlight     bool
	consumed     bool
}

type mediaWorker struct {
	client        mediaClient
	timeout       time.Duration
	outcomes      chan<- mediaSeekOutcome
	timelineRevFn func() uint64
	seekEpoch     atomic.Uint64

	seekMu           sync.Mutex
	nextLocalSeekID  uint64
	recentLocalSeeks []localSeekRecord
}

// SetTimelineRevSource configures the monotonic Island timeline revision reader
// checked before reusing a captured seek anchor. Must be called before Run.
func (w *mediaWorker) SetTimelineRevSource(fn func() uint64) {
	if w == nil {
		return
	}
	w.timelineRevFn = fn
}

// SeekEpoch returns the current monotonic seek-operation epoch so callers can
// tag captured timeline anchors before queueing seek jobs. Odd values indicate
// a seek is currently in flight.
func (w *mediaWorker) SeekEpoch() uint64 {
	if w == nil {
		return 0
	}
	return w.seekEpoch.Load()
}

func (w *mediaWorker) pruneLocalSeeksLocked(now time.Time) {
	kept := w.recentLocalSeeks[:0]
	for _, rec := range w.recentLocalSeeks {
		if rec.consumed {
			continue
		}
		if !rec.inFlight && !now.IsZero() && !rec.finishedAt.IsZero() && now.Sub(rec.finishedAt) > localSeekEchoWindow {
			continue
		}
		kept = append(kept, rec)
	}
	if len(kept) > maxLocalSeekRecords {
		kept = kept[len(kept)-maxLocalSeekRecords:]
	}
	w.recentLocalSeeks = kept
}

func (w *mediaWorker) beginSeekDispatch(generation uint64, issuedAt, dispatchedAt time.Time, target time.Duration, hasTarget bool) uint64 {
	w.seekEpoch.Add(1)
	if !hasTarget || issuedAt.IsZero() {
		return 0
	}
	w.seekMu.Lock()
	w.pruneLocalSeeksLocked(dispatchedAt)
	w.nextLocalSeekID++
	id := w.nextLocalSeekID
	w.recentLocalSeeks = append(w.recentLocalSeeks, localSeekRecord{
		id:           id,
		generation:   generation,
		issuedAt:     issuedAt,
		dispatchedAt: dispatchedAt,
		target:       target,
		inFlight:     true,
	})
	if len(w.recentLocalSeeks) > maxLocalSeekRecords {
		w.recentLocalSeeks = w.recentLocalSeeks[len(w.recentLocalSeeks)-maxLocalSeekRecords:]
	}
	w.seekMu.Unlock()
	return id
}

func (w *mediaWorker) finishSeekDispatch(localID uint64, err error) uint64 {
	finishedAt := time.Now()
	epoch := w.seekEpoch.Add(1)
	if localID == 0 {
		return epoch
	}
	w.seekMu.Lock()
	for idx := range w.recentLocalSeeks {
		if w.recentLocalSeeks[idx].id != localID {
			continue
		}
		if err != nil {
			w.recentLocalSeeks[idx].consumed = true
		} else {
			w.recentLocalSeeks[idx].inFlight = false
			w.recentLocalSeeks[idx].finishedAt = finishedAt
		}
		break
	}
	w.pruneLocalSeeksLocked(finishedAt)
	w.seekMu.Unlock()
	return epoch
}

// SeekedIntentTime correlates an incoming MPRIS Seeked signal against recent
// dispatched local seeks on the same track generation with a known target
// position. When the signal matches a local seek echo, it consumes that entry
// and returns the seek's original issuedAt so queued seeks cannot undo a newer
// Clock preference; unmatched and unanchored signals keep signalAt.
func (w *mediaWorker) SeekedIntentTime(generation uint64, position time.Duration, signalAt time.Time) time.Time {
	if w == nil {
		return signalAt
	}
	w.seekMu.Lock()
	defer w.seekMu.Unlock()
	w.pruneLocalSeeksLocked(signalAt)
	for idx := range w.recentLocalSeeks {
		rec := &w.recentLocalSeeks[idx]
		if rec.consumed || rec.generation != generation || rec.issuedAt.IsZero() {
			continue
		}
		if !signalAt.IsZero() && !rec.dispatchedAt.IsZero() && signalAt.Before(rec.dispatchedAt) {
			continue
		}
		if !rec.inFlight && !signalAt.IsZero() && !rec.finishedAt.IsZero() && signalAt.Sub(rec.finishedAt) > localSeekEchoWindow {
			continue
		}
		diff := position - rec.target
		if diff < 0 {
			diff = -diff
		}
		if diff > localSeekEchoTolerance {
			continue
		}
		rec.consumed = true
		return rec.issuedAt
	}
	return signalAt
}

func newMediaWorker(client mediaClient, timeout time.Duration, outcomes chan<- mediaSeekOutcome) *mediaWorker {
	if timeout <= 0 {
		timeout = mediaWorkerTimeout
	}
	return &mediaWorker{client: client, timeout: timeout, outcomes: outcomes}
}

func (w *mediaWorker) Run(ctx context.Context, jobs <-chan mediaJob) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		select {
		case <-ctx.Done():
			return
		case job, ok := <-jobs:
			if !ok {
				return
			}
			w.handle(ctx, job)
		}
	}
}

func (w *mediaWorker) handle(ctx context.Context, job mediaJob) {
	now := time.Now()
	deadline := job.deadline
	if deadline.IsZero() {
		deadline = now.Add(w.timeout)
	} else if capDeadline := now.Add(w.timeout); capDeadline.Before(deadline) {
		deadline = capDeadline
	}
	if ctx.Err() != nil {
		return
	}
	if job.ctx != nil {
		if err := job.ctx.Err(); err != nil {
			w.rejectJob(ctx, job, err)
			return
		}
		if jobDeadline, ok := job.ctx.Deadline(); ok && jobDeadline.Before(deadline) {
			deadline = jobDeadline
		}
	}
	if !now.Before(deadline) {
		w.rejectJob(ctx, job, context.DeadlineExceeded)
		return
	}

	jobCtx, cancelDeadline := context.WithDeadline(ctx, deadline)
	defer cancelDeadline()
	if job.ctx != nil {
		merged, mergedCancel := context.WithCancel(jobCtx)
		stopWatch := context.AfterFunc(job.ctx, mergedCancel)
		defer func() {
			stopWatch()
			mergedCancel()
		}()
		jobCtx = merged
	}

	switch job.kind {
	case mediaJobPlayPause, mediaJobPrevious, mediaJobNext:
		err := w.runTransport(jobCtx, job)
		if err == nil && job.kind != mediaJobPlayPause {
			issuedAt := job.issuedAt
			if issuedAt.IsZero() {
				issuedAt = time.Now()
			}
			w.leftoverOutcome(ctx, mediaSeekOutcome{
				kind: job.kind, generation: job.generation, issuedAt: issuedAt,
			})
		}
		w.finishJob(job, err)
	case mediaJobSeekSeconds, mediaJobSeekPercent, mediaJobSeekAbsolute:
		outcome := w.runSeek(jobCtx, job)
		w.finishJob(job, outcome.err)
		w.leftoverOutcome(ctx, outcome)
	}
}

func (w *mediaWorker) rejectJob(ctx context.Context, job mediaJob, err error) {
	if job.reply != nil {
		select {
		case job.reply <- mediaReply(job.verb, err):
		default:
		}
	}
	if isSeekJob(job.kind) {
		w.leftoverOutcome(ctx, mediaSeekOutcome{
			kind:         job.kind,
			generation:   job.generation,
			seekOpID:     job.seekOpID,
			dispatchedAt: time.Time{},
			issuedAt:     job.issuedAt,
			err:          err,
		})
	}
}

func isSeekJob(kind mediaJobKind) bool {
	return kind == mediaJobSeekSeconds || kind == mediaJobSeekPercent || kind == mediaJobSeekAbsolute
}

func (w *mediaWorker) leftoverOutcome(ctx context.Context, outcome mediaSeekOutcome) {
	if w.outcomes == nil {
		return
	}
	select {
	case w.outcomes <- outcome:
	case <-ctx.Done():
	}
}

func (w *mediaWorker) finishJob(job mediaJob, err error) {
	if job.reply != nil {
		reply := mediaReply(job.verb, err)
		select {
		case job.reply <- reply:
		default:
		}
		return
	}
	if err != nil && !errors.Is(err, mpris.ErrNoPlayer) && !errors.Is(err, mpris.ErrStaleTrack) {
		log.Printf("opill: media %s: %v", job.verb, err)
	}
}

func mediaReply(verb string, err error) string {
	if err == nil {
		if verb == "" {
			verb = "seek"
		}
		return "ok " + verb
	}
	switch {
	case errors.Is(err, mpris.ErrNoPlayer):
		return "error no media player"
	case errors.Is(err, mpris.ErrStaleTrack):
		return "error changed track"
	case errors.Is(err, errMediaSeekingUnsupported):
		return "error seeking not supported"
	case errors.Is(err, errMediaControlUnsupported):
		return "error control not supported"
	case errors.Is(err, errMediaDurationUnavailable):
		return "error duration unavailable"
	case errors.Is(err, errMediaPositionUnavailable):
		return "error position unavailable"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "error timeout"
	default:
		return "error " + err.Error()
	}
}

func transportMethod(nowPlaying mpris.NowPlaying, kind mediaJobKind) (string, error) {
	switch kind {
	case mediaJobPlayPause:
		if !nowPlaying.CanControl {
			return "", errMediaControlUnsupported
		}
		if nowPlaying.Playing && !nowPlaying.Paused {
			if !nowPlaying.CanPause {
				return "", errMediaControlUnsupported
			}
		} else if !nowPlaying.CanPlay {
			return "", errMediaControlUnsupported
		}
		return "PlayPause", nil
	case mediaJobPrevious:
		if !nowPlaying.CanControl || !nowPlaying.CanGoPrevious {
			return "", errMediaControlUnsupported
		}
		return "Previous", nil
	case mediaJobNext:
		if !nowPlaying.CanControl || !nowPlaying.CanGoNext {
			return "", errMediaControlUnsupported
		}
		return "Next", nil
	default:
		return "", errMediaControlUnsupported
	}
}

func (w *mediaWorker) runTransport(ctx context.Context, job mediaJob) error {
	nowPlaying, _, err := w.client.SelectedForGeneration(job.generation)
	if err != nil {
		return err
	}
	if _, err := transportMethod(nowPlaying, job.kind); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Revalidate the selected generation, owner and exact capability predicate
	// against the final snapshot immediately before dispatch.
	current, owner, err := w.client.SelectedForGeneration(job.generation)
	if err != nil {
		return err
	}
	method, err := transportMethod(current, job.kind)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.client.CallOwner(ctx, owner, method)
}

func percentOfDuration(length time.Duration, percent int) time.Duration {
	if length <= 0 || percent <= 0 {
		return 0
	}
	if percent >= 100 {
		return length
	}
	whole := int64(length) / 100 * int64(percent)
	remainder := int64(length) % 100 * int64(percent) / 100
	return time.Duration(whole + remainder)
}

func normalizeMediaRate(rate float64) float64 {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 1.0
	}
	return rate
}

type seekFreshness struct {
	timelineRev uint64
	hasSeek     bool
	seekPos     time.Duration
	seekAt      time.Time
	playing     bool
	rate        float64
}

func (a seekFreshness) equal(b seekFreshness) bool {
	return a.timelineRev == b.timelineRev &&
		a.hasSeek == b.hasSeek &&
		a.seekPos == b.seekPos &&
		a.seekAt.Equal(b.seekAt) &&
		a.playing == b.playing &&
		a.rate == b.rate
}

func (w *mediaWorker) timelineRev() uint64 {
	if w == nil || w.timelineRevFn == nil {
		return 0
	}
	return w.timelineRevFn()
}

func (w *mediaWorker) lastSeek() (time.Duration, time.Time, bool) {
	if w == nil || w.client == nil {
		return 0, time.Time{}, false
	}
	if seeker, ok := w.client.(interface {
		LastSeek() (time.Duration, time.Time, bool)
	}); ok {
		return seeker.LastSeek()
	}
	return 0, time.Time{}, false
}

func (w *mediaWorker) captureFreshness(snapshot mpris.NowPlaying) seekFreshness {
	pos, at, hasSeek := w.lastSeek()
	return seekFreshness{
		timelineRev: w.timelineRev(),
		hasSeek:     hasSeek,
		seekPos:     pos,
		seekAt:      at,
		playing:     snapshot.Playing && !snapshot.Paused,
		rate:        normalizeMediaRate(snapshot.Rate),
	}
}

func (w *mediaWorker) anchorUsable(job mediaJob, current mpris.NowPlaying) bool {
	if !job.hasAnchor || !job.anchor.Known || job.anchor.Generation != job.generation {
		return false
	}
	// Require a settled (even) seek epoch matching both the epoch observed when
	// the job was queued and the originating seek epoch stored on the anchor.
	// Delayed outcomes, playback rebases, and mid-dispatch captures cannot forge
	// the latest completed seek epoch.
	currentEpoch := w.seekEpoch.Load()
	if currentEpoch%2 != 0 || job.anchorEpoch != currentEpoch || job.anchor.SeekEpoch != currentEpoch {
		return false
	}
	// Reject captured anchors invalidated by any same-epoch Island timeline
	// mutation (external Seeked, playback/rate/length rebase, Position()
	// refresh, or prior seek completion) while this job waited in the queue.
	if w.timelineRevFn != nil && w.timelineRevFn() != job.anchor.TimelineRev {
		return false
	}
	// Reject anchors whose playback/rate/length metadata already diverges from
	// the live MPRIS snapshot (even before the UI loop drains CardUpdates).
	currentPlaying := current.Playing && !current.Paused
	if job.anchor.Playing != currentPlaying ||
		normalizeMediaRate(job.anchor.Rate) != normalizeMediaRate(current.Rate) ||
		job.anchor.Length != current.Length {
		return false
	}
	// Reject anchors predating an MPRIS Seeked signal already observed by the
	// client, even before the UI loop drains Seeked().
	if _, seekedAt, hasSeek := w.lastSeek(); hasSeek && !seekedAt.IsZero() &&
		(job.anchor.SampledAt.IsZero() || seekedAt.After(job.anchor.SampledAt)) {
		return false
	}
	return true
}

func (w *mediaWorker) runSeek(ctx context.Context, job mediaJob) mediaSeekOutcome {
	outcome := mediaSeekOutcome{kind: job.kind, generation: job.generation, seekOpID: job.seekOpID, issuedAt: job.issuedAt}
	current, _, err := w.client.SelectedForGeneration(job.generation)
	if err != nil {
		outcome.err = err
		return outcome
	}
	var owner string
	if !current.CanControl || !current.CanSeek {
		outcome.err = errMediaSeekingUnsupported
		return outcome
	}
	if job.kind != mediaJobSeekSeconds && current.Length <= 0 {
		outcome.err = errMediaDurationUnavailable
		return outcome
	}

	switch job.kind {
	case mediaJobSeekSeconds:
		current, owner, err = w.revalidateSeek(job.generation)
		if err != nil {
			outcome.err = err
			return outcome
		}
		if w.anchorUsable(job, current) {
			if elapsed, ok := job.anchor.Elapsed(time.Now()); ok {
				target := addDurationClamp(elapsed, job.seconds)
				if target < 0 {
					target = 0
				}
				if current.Length > 0 && target > current.Length {
					target = current.Length
				}
				outcome.target = target
				outcome.hasTarget = true
			}
		}
		if err := ctx.Err(); err != nil {
			outcome.err = err
			return outcome
		}
		outcome.dispatchedAt = time.Now()
		localID := w.beginSeekDispatch(job.generation, job.issuedAt, outcome.dispatchedAt, outcome.target, outcome.hasTarget)
		err = w.client.CallOwner(ctx, owner, "Seek", job.seconds.Microseconds())
		outcome.seekEpoch = w.finishSeekDispatch(localID, err)
		outcome.err = err
		return outcome

	case mediaJobSeekPercent, mediaJobSeekAbsolute:
		target := job.target
		if job.kind == mediaJobSeekPercent {
			target = percentOfDuration(current.Length, job.percent)
		}
		target = clampDuration(target, current.Length)

		// Without a usable track id, get a current position from a valid
		// matching anchor or a fresh bounded Position() read, then reverify
		// timeline freshness after final seek revalidation so an external
		// Seeked or playback rebase during lookup or revalidation cannot
		// compute a stale relative offset.
		const maxFreshnessAttempts = 3
		var currentPosition time.Duration
		var positionKnown bool
		var fromAnchor bool
		var posFreshness seekFreshness

		if !mpris.ValidTrackID(current.TrackID) && w.anchorUsable(job, current) {
			currentPosition, positionKnown = job.anchor.Elapsed(time.Now())
			fromAnchor = positionKnown
		}

		for attempt := 0; attempt < maxFreshnessAttempts; attempt++ {
			if !mpris.ValidTrackID(current.TrackID) && !positionKnown {
				if err := ctx.Err(); err != nil {
					outcome.err = err
					return outcome
				}
				posFreshness = w.captureFreshness(current)
				position, ok := w.client.PositionForGeneration(ctx, job.generation)
				if !ok || ctx.Err() != nil {
					if ctx.Err() != nil {
						outcome.err = ctx.Err()
					} else {
						outcome.err = errMediaPositionUnavailable
					}
					return outcome
				}
				currentPosition = position
				positionKnown = true
				fromAnchor = false
			}

			// Revalidate selection, generation and capabilities immediately before
			// dispatch and recompute against the fresh length/track id snapshot.
			current, owner, err = w.revalidateSeek(job.generation)
			if err != nil {
				outcome.err = err
				return outcome
			}
			if current.Length <= 0 {
				outcome.err = errMediaDurationUnavailable
				return outcome
			}
			if job.kind == mediaJobSeekPercent {
				target = percentOfDuration(current.Length, job.percent)
			}
			target = clampDuration(target, current.Length)
			if err := ctx.Err(); err != nil {
				outcome.err = err
				return outcome
			}
			if mpris.ValidTrackID(current.TrackID) {
				break
			}
			if !positionKnown {
				continue
			}
			if fromAnchor {
				if w.anchorUsable(job, current) {
					currentPosition, positionKnown = job.anchor.Elapsed(time.Now())
					if positionKnown {
						break
					}
				}
				positionKnown = false
				fromAnchor = false
				continue
			}
			if w.captureFreshness(current).equal(posFreshness) {
				break
			}
			positionKnown = false
		}
		if mpris.ValidTrackID(current.TrackID) {
			outcome.dispatchedAt = time.Now()
			localID := w.beginSeekDispatch(job.generation, job.issuedAt, outcome.dispatchedAt, target, true)
			err = w.client.CallOwner(ctx, owner, "SetPosition", dbus.ObjectPath(current.TrackID), target.Microseconds())
			outcome.seekEpoch = w.finishSeekDispatch(localID, err)
		} else {
			if !positionKnown {
				outcome.err = errMediaPositionUnavailable
				return outcome
			}
			outcome.dispatchedAt = time.Now()
			localID := w.beginSeekDispatch(job.generation, job.issuedAt, outcome.dispatchedAt, target, true)
			err = w.client.CallOwner(ctx, owner, "Seek", (target - currentPosition).Microseconds())
			outcome.seekEpoch = w.finishSeekDispatch(localID, err)
		}
		if err == nil {
			outcome.target = target
			outcome.hasTarget = true
		}
		outcome.err = err
		return outcome
	}
	outcome.err = errMediaSeekingUnsupported
	return outcome
}

func (w *mediaWorker) revalidateSeek(generation uint64) (mpris.NowPlaying, string, error) {
	current, owner, err := w.client.SelectedForGeneration(generation)
	if err != nil {
		return current, "", err
	}
	if !current.CanControl || !current.CanSeek {
		return current, "", errMediaSeekingUnsupported
	}
	return current, owner, nil
}

func clampDuration(value, length time.Duration) time.Duration {
	if value < 0 {
		value = 0
	}
	if length > 0 && value > length {
		return length
	}
	return value
}

func addDurationClamp(base, delta time.Duration) time.Duration {
	if delta >= 0 {
		if base > time.Duration(math.MaxInt64)-delta {
			return time.Duration(math.MaxInt64)
		}
		return base + delta
	}
	if base < -delta {
		return 0
	}
	return base + delta
}

// mediaPositionRequest identifies one asynchronous Position() read.
type mediaPositionRequest struct {
	generation uint64
	session    uint64
	startedAt  time.Time
}

type mediaPositionResult struct {
	request   mediaPositionRequest
	position  time.Duration
	sampledAt time.Time
	seekEpoch uint64
}

type mediaPositionMailbox struct {
	mu     sync.Mutex
	latest *mediaPositionResult
	wake   chan struct{}
}

func newMediaPositionMailbox() *mediaPositionMailbox {
	return &mediaPositionMailbox{wake: make(chan struct{}, 1)}
}

func (m *mediaPositionMailbox) Wake() <-chan struct{} { return m.wake }

func (m *mediaPositionMailbox) Publish(result mediaPositionResult) {
	m.mu.Lock()
	copyResult := result
	m.latest = &copyResult
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *mediaPositionMailbox) Take() (mediaPositionResult, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.latest == nil {
		return mediaPositionResult{}, false
	}
	result := *m.latest
	m.latest = nil
	return result, true
}

// mediaPositionSampler coalesces timeline reads onto one dedicated single-
// flight worker so a slow Position() call can never block transport dispatch.
type mediaPositionSampler struct {
	client interface {
		PositionForGeneration(ctx context.Context, generation uint64) (time.Duration, bool)
	}
	timeout     time.Duration
	collect     func(mediaPositionResult)
	seekEpochFn func() uint64
	wake        chan struct{}

	mu     sync.Mutex
	latest *mediaPositionRequest
}

func newMediaPositionSampler(client interface {
	PositionForGeneration(ctx context.Context, generation uint64) (time.Duration, bool)
}, timeout time.Duration, collect func(mediaPositionResult)) *mediaPositionSampler {
	if timeout <= 0 {
		timeout = mediaWorkerTimeout
	}
	return &mediaPositionSampler{
		client:  client,
		timeout: timeout,
		collect: collect,
		wake:    make(chan struct{}, 1),
	}
}

// SetSeekEpochSource configures the monotonic seek-epoch reader captured right
// before each Position() call begins. Must be called before Run.
func (s *mediaPositionSampler) SetSeekEpochSource(fn func() uint64) {
	if s == nil {
		return
	}
	s.seekEpochFn = fn
}

func (s *mediaPositionSampler) Request(request mediaPositionRequest) {
	s.mu.Lock()
	copyRequest := request
	s.latest = &copyRequest
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *mediaPositionSampler) Cancel() {
	s.mu.Lock()
	s.latest = nil
	s.mu.Unlock()
}

func (s *mediaPositionSampler) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
		for {
			if ctx.Err() != nil {
				return
			}
			s.mu.Lock()
			request := s.latest
			s.latest = nil
			s.mu.Unlock()
			if request == nil {
				break
			}
			var epoch uint64
			if s.seekEpochFn != nil {
				epoch = s.seekEpochFn()
			}
			readCtx, cancel := context.WithTimeout(ctx, s.timeout)
			position, ok := s.client.PositionForGeneration(readCtx, request.generation)
			cancel()
			if ctx.Err() != nil {
				return
			}
			if !ok {
				continue
			}
			if s.collect != nil {
				s.collect(mediaPositionResult{
					request:   *request,
					position:  position,
					sampledAt: time.Now(),
					seekEpoch: epoch,
				})
			}
		}
	}
}

// mediaTimelineState tracks the last requested playback identity and effective
// visibility session so capability or metadata-only updates do not trigger
// extra position reads, while coalesced hide/reopen transitions still do.
type mediaTimelineState struct {
	key                      mediaPositionRequestKey
	hasKey                   bool
	cardVisible              bool
	lastRequestedViewSession uint64
	hasRequestedViewSession  bool
	lastRequestedKey         mediaPositionRequestKey
	hasRequestedKey          bool
}

type mediaPositionRequestKey struct {
	generation uint64
	playing    bool
	paused     bool
	rate       float64
}

func (t *mediaTimelineState) request(sampler *mediaPositionSampler, generation, session uint64, now time.Time) {
	if sampler == nil {
		return
	}
	sampler.Request(mediaPositionRequest{
		generation: generation,
		session:    session,
		startedAt:  now,
	})
}

// reconcile is the single idempotent request decider for view and media
// updates. It requests at most one read per visibility session or playback
// identity change.
func (t *mediaTimelineState) reconcile(generation, session uint64, cardVisible bool, now time.Time, sampler *mediaPositionSampler) {
	if !cardVisible {
		if t.cardVisible && sampler != nil {
			sampler.Cancel()
		}
		t.cardVisible = false
		t.hasRequestedViewSession = false
		t.hasRequestedKey = false
		return
	}
	wasVisible := t.cardVisible
	t.cardVisible = true
	if !t.hasKey {
		return
	}
	needsRequest := !wasVisible ||
		!t.hasRequestedViewSession || t.lastRequestedViewSession != session ||
		!t.hasRequestedKey || t.lastRequestedKey != t.key
	if !needsRequest {
		return
	}
	t.request(sampler, generation, session, now)
	t.lastRequestedViewSession = session
	t.hasRequestedViewSession = true
	t.lastRequestedKey = t.key
	t.hasRequestedKey = true
}

func (t *mediaTimelineState) OnView(view island.MediaView, generation, session uint64, cardVisible bool, now time.Time, sampler *mediaPositionSampler) {
	_ = view
	t.reconcile(generation, session, cardVisible, now, sampler)
}

func (t *mediaTimelineState) OnMedia(media island.MediaInfo, cardVisible bool, generation, session uint64, now time.Time, sampler *mediaPositionSampler) {
	key := mediaPositionRequestKey{
		generation: media.TrackGeneration,
		playing:    media.Playing,
		paused:     media.Paused,
		rate:       normalizeMediaRate(media.Rate),
	}
	t.key = key
	t.hasKey = true
	t.reconcile(generation, session, cardVisible, now, sampler)
}

func (t *mediaTimelineState) Resync(generation, session uint64, now time.Time, sampler *mediaPositionSampler) {
	if sampler == nil {
		return
	}
	t.request(sampler, generation, session, now)
	t.lastRequestedViewSession = session
	t.hasRequestedViewSession = true
	if t.hasKey {
		t.lastRequestedKey = t.key
		t.hasRequestedKey = true
	}
}

func (t *mediaTimelineState) Reset() {
	t.key = mediaPositionRequestKey{}
	t.hasKey = false
	t.hasRequestedViewSession = false
	t.hasRequestedKey = false
}

type mediaSyncTarget interface {
	SetMedia(media island.MediaInfo, now time.Time) bool
	MediaView() island.MediaView
	PositionSyncState() (generation, session uint64, cardVisible bool, stamp time.Time)
	SetArtwork(art *island.Artwork, now time.Time) bool
}

// mediaSyncState owns the single media snapshot installed in Island so media
// updates, MediaViewChanges, and artwork completions always reconcile against
// the exact same track generation, and each media update reconciles the
// timeline at most once.
type mediaSyncState struct {
	installed mpris.NowPlaying
	hasMedia  bool
	target    mediaSyncTarget
	art       *mediaArtCoordinator
	sampler   *mediaPositionSampler
	timeline  mediaTimelineState
}

func newMediaSyncState(target mediaSyncTarget, art *mediaArtCoordinator, sampler *mediaPositionSampler) *mediaSyncState {
	return &mediaSyncState{
		target:  target,
		art:     art,
		sampler: sampler,
	}
}

func (s *mediaSyncState) Installed() (mpris.NowPlaying, bool) {
	return s.installed, s.hasMedia
}

func (s *mediaSyncState) SyncMedia(nowPlaying mpris.NowPlaying, ok bool, now time.Time) {
	media := island.MediaInfo{Visible: ok}
	if ok {
		media = mediaInfoFrom(nowPlaying)
	}
	s.target.SetMedia(media, now)
	s.installed = nowPlaying
	s.hasMedia = ok
	view := s.target.MediaView()
	syncMediaArtwork(s.art, s.installed, s.hasMedia, view, now, s.target.SetArtwork)
	if !ok {
		if s.sampler != nil {
			s.sampler.Cancel()
		}
		s.timeline.Reset()
		gen, session, _, _ := s.target.PositionSyncState()
		s.timeline.OnView(view, gen, session, false, now, s.sampler)
		return
	}
	gen, session, cardVisible, _ := s.target.PositionSyncState()
	s.timeline.OnMedia(media, cardVisible, gen, session, now, s.sampler)
}

func (s *mediaSyncState) OnViewChange(now time.Time) {
	gen, session, cardVisible, _ := s.target.PositionSyncState()
	if !s.hasMedia {
		if s.sampler != nil {
			s.sampler.Cancel()
		}
		s.timeline.Reset()
	}
	view := s.target.MediaView()
	s.timeline.OnView(view, gen, session, cardVisible && s.hasMedia, now, s.sampler)
	syncMediaArtwork(s.art, s.installed, s.hasMedia, view, now, s.target.SetArtwork)
}

func (s *mediaSyncState) OnArtworkWake(now time.Time) {
	if !s.hasMedia || s.art == nil {
		return
	}
	art, accepted, artOK := s.art.Accept(s.installed.TrackGeneration)
	if !accepted {
		return
	}
	if artOK {
		s.target.SetArtwork(art, now)
	} else {
		s.target.SetArtwork(nil, now)
	}
}

func (s *mediaSyncState) ResyncTimeline(now time.Time) {
	if !s.hasMedia {
		return
	}
	gen, session, cardVisible, _ := s.target.PositionSyncState()
	if cardVisible {
		if s.sampler != nil {
			s.sampler.Cancel()
		}
		s.timeline.Resync(gen, session, now, s.sampler)
	}
}

// mediaInfoFrom maps MPRIS card data into the comparable island snapshot.
func mediaInfoFrom(nowPlaying mpris.NowPlaying) island.MediaInfo {
	return island.MediaInfo{
		Title:           strings.TrimSpace(nowPlaying.Title),
		Artist:          strings.Join(mpris.CleanArtists(nowPlaying.Artists), ", "),
		Album:           strings.TrimSpace(nowPlaying.Album),
		Playing:         nowPlaying.Playing,
		Paused:          nowPlaying.Paused,
		Visible:         true,
		Length:          nowPlaying.Length,
		Rate:            normalizeMediaRate(nowPlaying.Rate),
		CanControl:      nowPlaying.CanControl,
		CanPlay:         nowPlaying.CanPlay,
		CanPause:        nowPlaying.CanPause,
		CanGoNext:       nowPlaying.CanGoNext,
		CanGoPrevious:   nowPlaying.CanGoPrevious,
		CanSeek:         nowPlaying.CanSeek,
		TrackGeneration: nowPlaying.TrackGeneration,
	}
}

// postMediaJob enqueues a typed job into the bounded FIFO worker queue without
// blocking the caller. Saturated queues drop pointer jobs and let IPC answer
// busy immediately.
func postMediaJob(jobs chan<- mediaJob, job mediaJob) bool {
	select {
	case jobs <- job:
		return true
	default:
		return false
	}
}

func newMediaJobDeadline(timeout time.Duration) time.Time {
	if timeout <= 0 {
		timeout = mediaWorkerTimeout
	}
	return time.Now().Add(timeout)
}

// mediaJobForIPC converts a parsed media IPC request into a typed job. The
// absolute ingress deadline and cancellation context are propagated so a job
// that timed out while queued can never dispatch later.
func mediaJobForIPC(request ipcRequest, timeout time.Duration, anchor island.MediaAnchor, hasAnchor bool) (mediaJob, error) {
	deadline := request.deadline
	if deadline.IsZero() {
		deadline = newMediaJobDeadline(timeout)
	} else {
		deadline = deadline.Add(-mediaIPCMargin)
	}
	job := mediaJob{
		verb:       request.verb,
		generation: request.generation,
		issuedAt:   request.issuedAt,
		anchor:     anchor,
		hasAnchor:  hasAnchor,
		reply:      request.reply,
		deadline:   deadline,
		ctx:        request.ctx,
		seekOpID:   request.seekOpID,
	}
	switch request.verb {
	case "play-pause":
		job.kind = mediaJobPlayPause
	case "prev":
		job.kind = mediaJobPrevious
	case "next":
		job.kind = mediaJobNext
	case "seek":
		spec, err := parseMediaSeek(request.arg)
		if err != nil {
			return mediaJob{}, err
		}
		job.verb = "seek"
		switch spec.kind {
		case mediaSeekSeconds:
			job.kind = mediaJobSeekSeconds
			job.seconds = spec.seconds
		case mediaSeekPercent:
			job.kind = mediaJobSeekPercent
			job.percent = spec.percent
		}
	default:
		return mediaJob{}, errors.New("unknown media command")
	}
	return job, nil
}

// mediaGenerationSource lets tests and main loop retrieve the current MPRIS
// generation at job creation. It is separate from the worker interface.
type mediaGenerationSource interface {
	NowPlaying() (mpris.NowPlaying, bool)
}

func nextMediaGeneration(source mediaGenerationSource) (uint64, bool) {
	if source == nil {
		return 0, false
	}
	nowPlaying, ok := source.NowPlaying()
	if !ok {
		return 0, false
	}
	return nowPlaying.TrackGeneration, true
}
