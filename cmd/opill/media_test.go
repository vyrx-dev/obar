package main

import (
	"context"
	"errors"
	"image/color"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/mpris"
)

type fakeMediaClient struct {
	mu                  sync.Mutex
	track               mpris.NowPlaying
	ok                  bool
	owner               string
	position            time.Duration
	positionOK          bool
	callErr             error
	blockCall           chan struct{}
	onCallEnter         chan struct{}
	blockPosition       chan struct{}
	bumpGenerationAfter bool
	applySeek           bool
	selectCalls         int
	onSelect            func(*fakeMediaClient, int)
	onPosition          func(*fakeMediaClient, int)
	calls               []fakeMediaCall
	positionCalls       int
	inFlight            int32
	maxInFlight         int32
	lastSeekPos         time.Duration
	lastSeekAt          time.Time
	hasSeek             bool
}

type fakeMediaCall struct {
	owner  string
	method string
	args   []any
}

func (f *fakeMediaClient) setTrack(track mpris.NowPlaying, ok bool, owner string) {
	f.mu.Lock()
	f.track = track
	f.ok = ok
	f.owner = owner
	f.mu.Unlock()
}

func (f *fakeMediaClient) setSeeked(pos time.Duration, at time.Time) {
	f.mu.Lock()
	f.position = pos
	f.lastSeekPos = pos
	f.lastSeekAt = at
	f.hasSeek = true
	f.mu.Unlock()
}

func (f *fakeMediaClient) LastSeek() (time.Duration, time.Time, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.hasSeek {
		return 0, time.Time{}, false
	}
	return f.lastSeekPos, f.lastSeekAt, true
}

func (f *fakeMediaClient) SelectedForGeneration(generation uint64) (mpris.NowPlaying, string, error) {
	f.mu.Lock()
	f.selectCalls++
	call := f.selectCalls
	if !f.ok {
		f.mu.Unlock()
		return mpris.NowPlaying{}, "", mpris.ErrNoPlayer
	}
	if f.track.TrackGeneration != generation {
		f.mu.Unlock()
		return mpris.NowPlaying{}, "", mpris.ErrStaleTrack
	}
	track := f.track
	owner := f.owner
	hook := f.onSelect
	f.mu.Unlock()
	if hook != nil {
		hook(f, call)
	}
	return track, owner, nil
}

func (f *fakeMediaClient) PositionForGeneration(ctx context.Context, generation uint64) (time.Duration, bool) {
	current := atomic.AddInt32(&f.inFlight, 1)
	for {
		max := atomic.LoadInt32(&f.maxInFlight)
		if current <= max || atomic.CompareAndSwapInt32(&f.maxInFlight, max, current) {
			break
		}
	}
	defer atomic.AddInt32(&f.inFlight, -1)
	f.mu.Lock()
	f.positionCalls++
	call := f.positionCalls
	block := f.blockPosition
	hook := f.onPosition
	ok := f.ok && f.track.TrackGeneration == generation
	position, positionOK := f.position, f.positionOK
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return 0, false
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, false
	}
	if hook != nil {
		hook(f, call)
	}
	f.mu.Lock()
	if f.bumpGenerationAfter {
		f.track.TrackGeneration++
		f.bumpGenerationAfter = false
	}
	f.mu.Unlock()
	return position, ok && positionOK
}

func (f *fakeMediaClient) CallOwner(ctx context.Context, owner, method string, args ...any) error {
	f.mu.Lock()
	f.calls = append(f.calls, fakeMediaCall{owner: owner, method: method, args: append([]any(nil), args...)})
	err := f.callErr
	block := f.blockCall
	enter := f.onCallEnter
	applySeek := f.applySeek
	if err == nil && applySeek && len(args) > 0 {
		switch method {
		case "Seek":
			if delta, ok := args[0].(int64); ok {
				f.position += time.Duration(delta) * time.Microsecond
			}
		case "SetPosition":
			if target, ok := args[1].(int64); ok {
				f.position = time.Duration(target) * time.Microsecond
			}
		}
	}
	f.mu.Unlock()
	if enter != nil {
		select {
		case enter <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return err
}

func (f *fakeMediaClient) snapshotCalls() []fakeMediaCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeMediaCall(nil), f.calls...)
}

func (f *fakeMediaClient) positionCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.positionCalls
}

func baseMediaTrack() mpris.NowPlaying {
	return mpris.NowPlaying{
		Title: "Track", Artists: []string{"Artist"}, Album: "Album", TrackID: "/org/test/Track/1",
		Length: 100 * time.Second, Playing: true, CanControl: true, CanPlay: true, CanPause: true,
		CanGoNext: true, CanGoPrevious: true, CanSeek: true, Rate: 1, TrackGeneration: 9,
	}
}

func runMediaWorkerJob(t *testing.T, client mediaClient, timeout time.Duration, job mediaJob) (string, *mediaSeekOutcome) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	outcomes := make(chan mediaSeekOutcome, 2)
	worker := newMediaWorker(client, timeout, outcomes)
	jobs := make(chan mediaJob, 1)
	done := make(chan struct{})
	go func() {
		worker.Run(ctx, jobs)
		close(done)
	}()
	if job.reply == nil {
		job.reply = make(chan string, 1)
	}
	if job.deadline.IsZero() {
		job.deadline = newMediaJobDeadline(timeout)
	}
	jobs <- job
	close(jobs)
	var reply string
	select {
	case reply = <-job.reply:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not reply")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not exit")
	}
	if isSeekJob(job.kind) {
		select {
		case outcome := <-outcomes:
			return reply, &outcome
		default:
			t.Fatal("seek job produced no outcome")
		}
	}
	return reply, nil
}

func TestMediaWorkerSeekSecondsPercentAbsoluteAndTrackIDFallback(t *testing.T) {
	t.Run("relative signed seconds including lengthless stream", func(t *testing.T) {
		client := &fakeMediaClient{owner: ":1.7"}
		track := baseMediaTrack()
		track.Length = 0
		track.Playing = false
		track.Paused = true
		client.setTrack(track, true, ":1.7")
		anchor := island.MediaAnchor{Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(), Known: true, Playing: false, Rate: 1}
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekSeconds, verb: "seek", generation: 9, seconds: -10 * time.Second,
			anchor: anchor, hasAnchor: true,
		})
		if reply != "ok seek" || outcome == nil || outcome.err != nil {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		if !outcome.hasTarget || outcome.target != 10*time.Second {
			t.Fatalf("outcome target = %v has=%v, want 10s", outcome.target, outcome.hasTarget)
		}
		calls := client.snapshotCalls()
		if len(calls) != 1 || calls[0].owner != ":1.7" || calls[0].method != "Seek" || calls[0].args[0] != int64(-10_000_000) {
			t.Fatalf("calls = %+v, want one owner-bound Seek(-10s)", calls)
		}
	})

	t.Run("percent uses SetPosition with valid track id", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.8")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		})
		if reply != "ok seek" || outcome == nil || outcome.err != nil || outcome.target != 50*time.Second {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		calls := client.snapshotCalls()
		if len(calls) != 1 || calls[0].method != "SetPosition" || calls[0].owner != ":1.8" {
			t.Fatalf("calls = %+v", calls)
		}
		if calls[0].args[0] != dbus.ObjectPath("/org/test/Track/1") || calls[0].args[1] != int64(50_000_000) {
			t.Fatalf("SetPosition args = %#v", calls[0].args)
		}
	})

	t.Run("absolute scrub target uses SetPosition", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.8")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, target: 33 * time.Second,
		})
		if reply != "ok seek" || outcome == nil || outcome.err != nil || outcome.target != 33*time.Second || !outcome.hasTarget {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		calls := client.snapshotCalls()
		if len(calls) != 1 || calls[0].method != "SetPosition" || calls[0].args[1] != int64(33_000_000) {
			t.Fatalf("calls = %+v", calls)
		}
	})

	for _, tc := range []struct {
		name    string
		trackID string
	}{
		{"empty track id", ""},
		{"NoTrack sentinel", "/org/mpris/MediaPlayer2/TrackList/NoTrack"},
		{"invalid object path", "not a path"},
	} {
		t.Run("fallback Seek from anchor "+tc.name, func(t *testing.T) {
			client := &fakeMediaClient{}
			track := baseMediaTrack()
			track.TrackID = tc.trackID
			track.Playing = false
			track.Paused = true
			client.setTrack(track, true, ":1.9")
			anchor := island.MediaAnchor{Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(), Known: true, Playing: false, Rate: 1, Length: track.Length}
			reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
				kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
				anchor: anchor, hasAnchor: true,
			})
			if reply != "ok seek" || outcome == nil || outcome.err != nil {
				t.Fatalf("reply=%q outcome=%+v", reply, outcome)
			}
			calls := client.snapshotCalls()
			if len(calls) != 1 || calls[0].method != "Seek" || calls[0].args[0] != int64(30_000_000) {
				t.Fatalf("fallback calls = %+v, want Seek(+30s)", calls)
			}
			if client.positionCount() != 0 {
				t.Fatalf("fallback read Position %d times despite valid anchor", client.positionCount())
			}
		})
	}

	t.Run("fallback seeks from fresh Position sample", func(t *testing.T) {
		client := &fakeMediaClient{position: 25 * time.Second, positionOK: true}
		track := baseMediaTrack()
		track.TrackID = ""
		client.setTrack(track, true, ":1.9")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		})
		if reply != "ok seek" || outcome == nil || outcome.err != nil {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		if client.positionCount() != 1 {
			t.Fatalf("Position calls = %d, want 1", client.positionCount())
		}
		calls := client.snapshotCalls()
		if len(calls) != 1 || calls[0].method != "Seek" || calls[0].args[0] != int64(25_000_000) {
			t.Fatalf("calls = %+v, want Seek(+25s)", calls)
		}
	})

	t.Run("fresh Position unavailable fails clearly", func(t *testing.T) {
		client := &fakeMediaClient{positionOK: false}
		track := baseMediaTrack()
		track.TrackID = ""
		client.setTrack(track, true, ":1.9")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		})
		if reply != "error position unavailable" || outcome == nil || !errors.Is(outcome.err, errMediaPositionUnavailable) {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		if len(client.snapshotCalls()) != 0 {
			t.Fatalf("unavailable position still dispatched %+v", client.snapshotCalls())
		}
	})
}

func TestMediaWorkerStaleGenerationDurationCapabilitiesAndBackendErrors(t *testing.T) {
	t.Run("stale track generation", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 8, percent: 50,
		})
		if reply != "error changed track" || outcome == nil || !errors.Is(outcome.err, mpris.ErrStaleTrack) {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
		if len(client.snapshotCalls()) != 0 {
			t.Fatal("stale generation dispatched a backend call")
		}
	})

	t.Run("generation changes during fresh position lookup", func(t *testing.T) {
		client := &fakeMediaClient{position: 20 * time.Second, positionOK: true, bumpGenerationAfter: true}
		track := baseMediaTrack()
		track.TrackID = ""
		client.setTrack(track, true, ":1.7")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		})
		if reply != "error changed track" || outcome == nil || !errors.Is(outcome.err, mpris.ErrStaleTrack) {
			t.Fatalf("generation changed during lookup = %q/%+v", reply, outcome)
		}
		if len(client.snapshotCalls()) != 0 {
			t.Fatalf("changed generation after position lookup still dispatched %+v", client.snapshotCalls())
		}
	})

	t.Run("positive duration required for percent/absolute", func(t *testing.T) {
		for _, kind := range []mediaJobKind{mediaJobSeekPercent, mediaJobSeekAbsolute} {
			client := &fakeMediaClient{}
			track := baseMediaTrack()
			track.Length = 0
			client.setTrack(track, true, ":1.7")
			reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
				kind: kind, verb: "seek", generation: 9, percent: 50, target: 30 * time.Second,
			})
			if reply != "error duration unavailable" || outcome == nil || !errors.Is(outcome.err, errMediaDurationUnavailable) {
				t.Fatalf("kind %v reply=%q outcome=%+v", kind, reply, outcome)
			}
			if len(client.snapshotCalls()) != 0 {
				t.Fatal("missing duration dispatched a call")
			}
		}
	})

	t.Run("seek capability disabled", func(t *testing.T) {
		client := &fakeMediaClient{}
		track := baseMediaTrack()
		track.CanSeek = false
		client.setTrack(track, true, ":1.7")
		reply, outcome := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobSeekSeconds, verb: "seek", generation: 9, seconds: 5 * time.Second,
		})
		if reply != "error seeking not supported" || outcome == nil || !errors.Is(outcome.err, errMediaSeekingUnsupported) {
			t.Fatalf("reply=%q outcome=%+v", reply, outcome)
		}
	})

	t.Run("transport revalidates capability and owner", func(t *testing.T) {
		client := &fakeMediaClient{}
		track := baseMediaTrack()
		track.CanGoPrevious = false
		client.setTrack(track, true, ":1.7")
		reply, _ := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobPrevious, verb: "prev", generation: 9,
		})
		if reply != "error control not supported" || len(client.snapshotCalls()) != 0 {
			t.Fatalf("disabled prev reply=%q calls=%+v", reply, client.snapshotCalls())
		}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		reply, _ = runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobNext, verb: "next", generation: 9,
		})
		if reply != "ok next" {
			t.Fatalf("next reply = %q, want ok next", reply)
		}
		calls := client.snapshotCalls()
		if len(calls) != 1 || calls[0].owner != ":1.7" || calls[0].method != "Next" {
			t.Fatalf("owner-bound next calls = %+v", calls)
		}
	})

	t.Run("backend error and no player", func(t *testing.T) {
		client := &fakeMediaClient{callErr: errors.New("backend exploded")}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		reply, _ := runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobPlayPause, verb: "play-pause", generation: 9,
		})
		if reply != "error backend exploded" {
			t.Fatalf("backend error reply = %q", reply)
		}
		client.setTrack(mpris.NowPlaying{}, false, "")
		reply, _ = runMediaWorkerJob(t, client, time.Second, mediaJob{
			kind: mediaJobPlayPause, verb: "play-pause", generation: 9,
		})
		if reply != "error no media player" {
			t.Fatalf("no player reply = %q", reply)
		}
	})
}

func TestMediaWorkerTimeoutCanceledExpiredAndSaturatedQueue(t *testing.T) {
	t.Run("slow backend times out", func(t *testing.T) {
		client := &fakeMediaClient{blockCall: make(chan struct{})}
		defer close(client.blockCall)
		client.setTrack(baseMediaTrack(), true, ":1.7")
		reply, _ := runMediaWorkerJob(t, client, 25*time.Millisecond, mediaJob{
			kind: mediaJobPlayPause, verb: "play-pause", generation: 9,
		})
		if reply != "error timeout" {
			t.Fatalf("timeout reply = %q, want error timeout", reply)
		}
	})

	t.Run("expired queued seek never dispatches", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		job := mediaJob{
			kind: mediaJobSeekSeconds, verb: "seek", generation: 9, seconds: 5 * time.Second,
			reply: make(chan string, 1), deadline: time.Now().Add(-time.Second),
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		outcomes := make(chan mediaSeekOutcome, 1)
		worker := newMediaWorker(client, time.Second, outcomes)
		worker.handle(ctx, job)
		if reply := <-job.reply; reply != "error timeout" {
			t.Fatalf("expired reply = %q, want error timeout", reply)
		}
		if len(client.snapshotCalls()) != 0 {
			t.Fatalf("expired job dispatched %+v", client.snapshotCalls())
		}
	})

	t.Run("canceled context never begins queued job", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		worker := newMediaWorker(client, time.Second, nil)
		jobs := make(chan mediaJob, 1)
		job := mediaJob{kind: mediaJobNext, verb: "next", generation: 9, reply: make(chan string, 1)}
		jobs <- job
		done := make(chan struct{})
		go func() {
			worker.Run(ctx, jobs)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("canceled worker did not exit")
		}
		if len(client.snapshotCalls()) != 0 {
			t.Fatal("canceled worker dispatched a job")
		}
	})

	t.Run("saturated queue rejects job", func(t *testing.T) {
		jobs := make(chan mediaJob, 1)
		first := mediaJob{kind: mediaJobNext, verb: "next"}
		if !postMediaJob(jobs, first) {
			t.Fatal("empty queue rejected first job")
		}
		if postMediaJob(jobs, mediaJob{kind: mediaJobPlayPause, verb: "play-pause"}) {
			t.Fatal("saturated queue accepted another job")
		}
	})
}

func TestMediaPositionSamplerSingleFlightCoalescesLatestPending(t *testing.T) {
	block := make(chan struct{})
	client := &fakeMediaClient{position: 12 * time.Second, positionOK: true, blockPosition: block}
	client.setTrack(baseMediaTrack(), true, ":1.7")

	var mu sync.Mutex
	var results []mediaPositionResult
	collected := make(chan struct{}, 8)
	sampler := newMediaPositionSampler(client, time.Second, func(result mediaPositionResult) {
		mu.Lock()
		results = append(results, result)
		mu.Unlock()
		select {
		case collected <- struct{}{}:
		default:
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		sampler.Run(ctx)
		close(done)
	}()

	sampler.Request(mediaPositionRequest{generation: 9, session: 1, startedAt: time.Now()})
	deadline := time.Now().Add(time.Second)
	for client.positionCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("first position read did not start")
		}
		time.Sleep(time.Millisecond)
	}
	// While the first read is in flight, newer requests coalesce into only the
	// latest pending refresh.
	sampler.Request(mediaPositionRequest{generation: 9, session: 1, startedAt: time.Now()})
	sampler.Request(mediaPositionRequest{generation: 9, session: 1, startedAt: time.Now()})
	close(block)
	<-collected
	<-collected
	// Allow any accidental extra result to arrive.
	select {
	case <-collected:
		t.Fatal("sampler produced more than one in-flight plus latest pending read")
	case <-time.After(30 * time.Millisecond):
	}
	if got := atomic.LoadInt32(&client.maxInFlight); got != 1 {
		t.Fatalf("max concurrent Position reads = %d, want 1", got)
	}
	if calls := client.positionCount(); calls != 2 {
		t.Fatalf("Position reads = %d, want 2 (first + coalesced latest)", calls)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sampler did not stop on cancel")
	}
}

func TestMediaTimelineStateRequestsOnVisibleTrackPlaybackAndCapabilityOnly(t *testing.T) {
	client := &fakeMediaClient{position: 10 * time.Second, positionOK: true}
	client.setTrack(baseMediaTrack(), true, ":1.7")
	mailbox := newMediaPositionMailbox()
	sampler := newMediaPositionSampler(client, time.Second, mailbox.Publish)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sampler.Run(ctx)
	var timeline mediaTimelineState
	base := time.Now()
	media := island.MediaInfo{
		Title: "Track", Playing: true, Visible: true, Length: 100 * time.Second,
		CanControl: true, CanPlay: true, CanPause: true, TrackGeneration: 9,
	}
	// Compact visibility does not start timeline reads.
	timeline.OnView(island.MediaView{Compact: true}, 9, 1, false, base, sampler)
	timeline.OnMedia(media, false, 9, 1, base, sampler)
	time.Sleep(20 * time.Millisecond)
	if client.positionCount() != 0 {
		t.Fatal("compact media started a Position read")
	}
	// Effective card visibility starts one read.
	timeline.OnView(island.MediaView{Card: true}, 9, 1, true, base, sampler)
	deadline := time.Now().Add(time.Second)
	for client.positionCount() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("card visibility did not start a Position read")
		}
		time.Sleep(time.Millisecond)
	}
	// Capability-only update does not start another read.
	capOnly := media
	capOnly.CanSeek = true
	timeline.OnMedia(capOnly, true, 9, 1, base, sampler)
	time.Sleep(20 * time.Millisecond)
	if client.positionCount() != 1 {
		t.Fatalf("capability-only update started Position reads: %d", client.positionCount())
	}
	// Playback change starts a synchronizing read.
	changed := media
	changed.Playing = false
	changed.Paused = true
	timeline.OnMedia(changed, true, 9, 1, base, sampler)
	deadline = time.Now().Add(time.Second)
	for client.positionCount() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("playback change did not synchronize timeline")
		}
		time.Sleep(time.Millisecond)
	}
	// Hidden card disarms reads.
	timeline.OnView(island.MediaView{}, 9, 2, false, base, sampler)
	time.Sleep(20 * time.Millisecond)
	if client.positionCount() != 2 {
		t.Fatalf("hidden card kept reading Position: %d", client.positionCount())
	}
}

func TestMediaInfoFromMapsComparableSnapshot(t *testing.T) {
	track := baseMediaTrack()
	track.Title = "  Title  "
	track.Artists = []string{" A ", "", "B"}
	track.Album = " Album "
	track.Rate = 0
	media := mediaInfoFrom(track)
	want := island.MediaInfo{
		Title: "Title", Artist: "A, B", Album: "Album", Playing: true, Visible: true,
		Length: track.Length, Rate: 1, CanControl: true, CanPlay: true, CanPause: true,
		CanGoNext: true, CanGoPrevious: true, CanSeek: true, TrackGeneration: 9,
	}
	if media != want {
		t.Fatalf("mediaInfoFrom = %+v, want %+v", media, want)
	}
}

func TestMediaWorkerQueuedIDLessPercentSeeksResolveCurrentPositionAtExecution(t *testing.T) {
	client := &fakeMediaClient{position: 20 * time.Second, positionOK: true, applySeek: true}
	track := baseMediaTrack()
	track.TrackID = ""
	track.Playing = false
	track.Paused = true
	client.setTrack(track, true, ":1.7")
	anchor := island.MediaAnchor{
		Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(),
		Known: true, Playing: false, Rate: 1, Length: 100 * time.Second,
	}
	outcomes := make(chan mediaSeekOutcome, 4)
	worker := newMediaWorker(client, time.Second, outcomes)
	jobs := make(chan mediaJob, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		worker.Run(ctx, jobs)
		close(done)
	}()
	firstReply := make(chan string, 1)
	secondReply := make(chan string, 1)
	anchorEpoch := worker.SeekEpoch()
	jobs <- mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		anchor: anchor, hasAnchor: true, anchorEpoch: anchorEpoch,
		reply: firstReply, deadline: time.Now().Add(time.Second),
	}
	jobs <- mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
		anchor: anchor, hasAnchor: true, anchorEpoch: anchorEpoch,
		reply: secondReply, deadline: time.Now().Add(time.Second),
	}
	close(jobs)
	if reply := <-firstReply; reply != "ok seek" {
		t.Fatalf("first reply = %q, want ok seek", reply)
	}
	if reply := <-secondReply; reply != "ok seek" {
		t.Fatalf("second reply = %q, want ok seek", reply)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not exit")
	}
	calls := client.snapshotCalls()
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want two relative Seeks", calls)
	}
	for index, call := range calls {
		if call.method != "Seek" || call.args[0] != int64(30_000_000) {
			t.Fatalf("call %d = %+v, want Seek(+30s) from current position", index, call)
		}
	}
	if client.positionCount() != 1 {
		t.Fatalf("fresh Position reads = %d, want 1 for second queued seek", client.positionCount())
	}
	firstOutcome := <-outcomes
	secondOutcome := <-outcomes
	if firstOutcome.target != 50*time.Second || secondOutcome.target != 80*time.Second {
		t.Fatalf("outcome targets = %v/%v, want 50s/80s", firstOutcome.target, secondOutcome.target)
	}
}

func TestMediaWorkerTransportRevalidatesCapabilityOnFinalSnapshot(t *testing.T) {
	cases := []struct {
		name      string
		kind      mediaJobKind
		verb      string
		mutate    func(*mpris.NowPlaying)
		wantReply string
	}{
		{
			name: "next capability drops", kind: mediaJobNext, verb: "next",
			mutate:    func(track *mpris.NowPlaying) { track.CanGoNext = false },
			wantReply: "error control not supported",
		},
		{
			name: "prev capability drops", kind: mediaJobPrevious, verb: "prev",
			mutate:    func(track *mpris.NowPlaying) { track.CanGoPrevious = false },
			wantReply: "error control not supported",
		},
		{
			name: "play-pause capability drops", kind: mediaJobPlayPause, verb: "play-pause",
			mutate:    func(track *mpris.NowPlaying) { track.CanPlay = false; track.CanPause = false },
			wantReply: "error control not supported",
		},
		{
			name: "playing drops CanPause while keeping CanPlay", kind: mediaJobPlayPause, verb: "play-pause",
			mutate: func(track *mpris.NowPlaying) {
				track.Playing = true
				track.Paused = false
				track.CanPlay = true
				track.CanPause = false
			},
			wantReply: "error control not supported",
		},
		{
			name: "paused drops CanPlay while keeping CanPause", kind: mediaJobPlayPause, verb: "play-pause",
			mutate: func(track *mpris.NowPlaying) {
				track.Playing = false
				track.Paused = true
				track.CanPlay = false
				track.CanPause = true
			},
			wantReply: "error control not supported",
		},
		{
			name: "control drops", kind: mediaJobNext, verb: "next",
			mutate:    func(track *mpris.NowPlaying) { track.CanControl = false },
			wantReply: "error control not supported",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeMediaClient{}
			track := baseMediaTrack()
			client.setTrack(track, true, ":1.7")
			client.mu.Lock()
			client.onSelect = func(c *fakeMediaClient, call int) {
				if call != 1 {
					return
				}
				changed := baseMediaTrack()
				tc.mutate(&changed)
				c.setTrack(changed, true, ":1.7")
			}
			client.mu.Unlock()
			reply, _ := runMediaWorkerJob(t, client, time.Second, mediaJob{
				kind: tc.kind, verb: tc.verb, generation: 9,
			})
			if reply != tc.wantReply {
				t.Fatalf("reply = %q, want %q", reply, tc.wantReply)
			}
			if calls := client.snapshotCalls(); len(calls) != 0 {
				t.Fatalf("dropped capability still dispatched %+v", calls)
			}
		})
	}
}

func TestExpiredOrCanceledQueuedIPCMediaJobNeverDispatches(t *testing.T) {
	t.Run("expired ingress deadline", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		request, problem := parseIPCRequest("media next")
		if problem != "" {
			t.Fatalf("parseIPCRequest = %q", problem)
		}
		request.deadline = time.Now().Add(-time.Second)
		job, err := mediaJobForIPC(request, time.Second, island.MediaAnchor{}, false)
		if err != nil {
			t.Fatalf("mediaJobForIPC: %v", err)
		}
		if job.deadline.IsZero() {
			t.Fatal("job deadline not propagated from IPC ingress")
		}
		worker := newMediaWorker(client, time.Second, nil)
		worker.handle(context.Background(), job)
		select {
		case reply := <-request.reply:
			if reply != "error timeout" {
				t.Fatalf("reply = %q, want error timeout", reply)
			}
		case <-time.After(time.Second):
			t.Fatal("expired job produced no reply")
		}
		if calls := client.snapshotCalls(); len(calls) != 0 {
			t.Fatalf("expired queued job dispatched %+v", calls)
		}
	})

	t.Run("canceled ingress context", func(t *testing.T) {
		client := &fakeMediaClient{}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		request, problem := parseIPCRequest("media next")
		if problem != "" {
			t.Fatalf("parseIPCRequest = %q", problem)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		request.ctx = ctx
		request.deadline = time.Now().Add(3 * time.Second)
		job, err := mediaJobForIPC(request, time.Second, island.MediaAnchor{}, false)
		if err != nil {
			t.Fatalf("mediaJobForIPC: %v", err)
		}
		worker := newMediaWorker(client, time.Second, nil)
		worker.handle(context.Background(), job)
		select {
		case reply := <-request.reply:
			if reply != "error timeout" {
				t.Fatalf("reply = %q, want error timeout", reply)
			}
		case <-time.After(time.Second):
			t.Fatal("canceled job produced no reply")
		}
		if calls := client.snapshotCalls(); len(calls) != 0 {
			t.Fatalf("canceled queued job dispatched %+v", calls)
		}
	})

	t.Run("job deadline preserves absolute ingress bound", func(t *testing.T) {
		request, problem := parseIPCRequest("media next")
		if problem != "" {
			t.Fatalf("parseIPCRequest = %q", problem)
		}
		request.deadline = time.Now().Add(3 * time.Second)
		job, err := mediaJobForIPC(request, mediaWorkerTimeout, island.MediaAnchor{}, false)
		if err != nil {
			t.Fatalf("mediaJobForIPC: %v", err)
		}
		if job.deadline.After(request.deadline) || !job.deadline.Equal(request.deadline.Add(-mediaIPCMargin)) {
			t.Fatalf("job deadline = %v, want %v (request %v)", job.deadline, request.deadline.Add(-mediaIPCMargin), request.deadline)
		}
		if job.ctx != request.ctx {
			t.Fatal("job context was not propagated from IPC ingress")
		}
	})
}

func waitForPositionCalls(t *testing.T, client *fakeMediaClient, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for client.positionCount() < want {
		if time.Now().After(deadline) {
			t.Fatalf("Position calls = %d, want at least %d", client.positionCount(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestMediaTimelineCoalescedHideReopenAndPlayerAppearsOnce(t *testing.T) {
	base := time.Now()
	media := island.MediaInfo{
		Title: "Track", Playing: true, Visible: true, Length: 100 * time.Second,
		CanControl: true, CanPlay: true, CanPause: true, TrackGeneration: 9,
	}

	t.Run("coalesced hide reopen session triggers fresh read", func(t *testing.T) {
		client := &fakeMediaClient{position: 10 * time.Second, positionOK: true}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		mailbox := newMediaPositionMailbox()
		sampler := newMediaPositionSampler(client, time.Second, mailbox.Publish)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go sampler.Run(ctx)
		var timeline mediaTimelineState
		timeline.OnView(island.MediaView{Card: true}, 9, 1, true, base, sampler)
		timeline.OnMedia(media, true, 9, 1, base, sampler)
		waitForPositionCalls(t, client, 1)
		time.Sleep(20 * time.Millisecond)
		if got := client.positionCount(); got != 1 {
			t.Fatalf("initial visible session reads = %d, want 1", got)
		}
		// Hide and reopen coalesced into one visible session increment.
		timeline.OnView(island.MediaView{Card: true}, 9, 3, true, base, sampler)
		waitForPositionCalls(t, client, 2)
		capOnly := media
		capOnly.CanSeek = true
		timeline.OnMedia(capOnly, true, 9, 3, base, sampler)
		time.Sleep(20 * time.Millisecond)
		if got := client.positionCount(); got != 2 {
			t.Fatalf("reads after coalesced reopen = %d, want 2", got)
		}
	})

	t.Run("player appears while open issues one read", func(t *testing.T) {
		client := &fakeMediaClient{position: 10 * time.Second, positionOK: true}
		client.setTrack(baseMediaTrack(), true, ":1.7")
		mailbox := newMediaPositionMailbox()
		sampler := newMediaPositionSampler(client, time.Second, mailbox.Publish)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go sampler.Run(ctx)
		var timeline mediaTimelineState
		timeline.OnView(island.MediaView{Card: true}, 9, 1, true, base, sampler)
		time.Sleep(20 * time.Millisecond)
		if got := client.positionCount(); got != 0 {
			t.Fatalf("view without media key read Position %d times", got)
		}
		timeline.OnMedia(media, true, 9, 1, base, sampler)
		waitForPositionCalls(t, client, 1)
		timeline.OnView(island.MediaView{Card: true}, 9, 1, true, base, sampler)
		capOnly := media
		capOnly.CanSeek = true
		timeline.OnMedia(capOnly, true, 9, 1, base, sampler)
		time.Sleep(20 * time.Millisecond)
		if got := client.positionCount(); got != 1 {
			t.Fatalf("player appearing while open caused %d reads, want 1", got)
		}
	})
}

func TestMediaWorkerQueuedIDLessSeekCapturedDuringInFlightDispatch(t *testing.T) {
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	client := &fakeMediaClient{
		position:    20 * time.Second,
		positionOK:  true,
		applySeek:   true,
		onCallEnter: entered,
		blockCall:   release,
	}
	track := baseMediaTrack()
	track.TrackID = ""
	track.Playing = false
	track.Paused = true
	client.setTrack(track, true, ":1.7")
	oldAnchor := island.MediaAnchor{
		Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(),
		Known: true, Playing: false, Rate: 1, Length: 100 * time.Second,
	}
	outcomes := make(chan mediaSeekOutcome, 8)
	worker := newMediaWorker(client, time.Second, outcomes)
	jobs := make(chan mediaJob, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		worker.Run(ctx, jobs)
		close(done)
	}()

	firstReply := make(chan string, 1)
	jobs <- mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
		anchor: oldAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
		reply: firstReply, deadline: time.Now().Add(time.Second),
	}

	// Wait until the first seek is blocked inside CallOwner, then capture the
	// worker's seek epoch alongside the old pre-seek anchor just as a second
	// IPC request arriving mid-dispatch would.
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first seek did not enter CallOwner")
	}
	midDispatchEpoch := worker.SeekEpoch()
	if midDispatchEpoch%2 == 0 {
		t.Fatalf("mid-dispatch seekEpoch = %d, want odd in-flight epoch", midDispatchEpoch)
	}
	secondReply := make(chan string, 1)
	jobs <- mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
		anchor: oldAnchor, hasAnchor: true, anchorEpoch: midDispatchEpoch,
		reply: secondReply, deadline: time.Now().Add(time.Second),
	}

	// Release CallOwner so both seeks complete.
	close(release)
	if reply := <-firstReply; reply != "ok seek" {
		t.Fatalf("first reply = %q, want ok seek", reply)
	}
	if reply := <-secondReply; reply != "ok seek" {
		t.Fatalf("second reply = %q, want ok seek", reply)
	}

	// Also verify a third seek queued after CallOwner returns (even epoch)
	// whose anchor predates the completed seek still refreshes Position().
	thirdReply := make(chan string, 1)
	jobs <- mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 90,
		anchor: oldAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
		reply: thirdReply, deadline: time.Now().Add(time.Second),
	}
	close(jobs)
	if reply := <-thirdReply; reply != "ok seek" {
		t.Fatalf("third reply = %q, want ok seek", reply)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not exit")
	}

	calls := client.snapshotCalls()
	if len(calls) != 3 {
		t.Fatalf("calls = %+v, want 3 relative Seeks", calls)
	}
	wantDeltas := []int64{30_000_000, 30_000_000, 10_000_000}
	for i, want := range wantDeltas {
		if calls[i].method != "Seek" || calls[i].args[0] != want {
			t.Fatalf("call %d = %+v, want Seek(%d)", i, calls[i], want)
		}
	}
	if client.positionCount() != 2 {
		t.Fatalf("fresh Position reads = %d, want 2 (second and third seeks)", client.positionCount())
	}
}

type fakeMediaSyncTarget struct {
	mu          sync.Mutex
	media       island.MediaInfo
	view        island.MediaView
	session     uint64
	cardVisible bool
	artwork     *island.Artwork
	artHistory  []*island.Artwork
}

func (f *fakeMediaSyncTarget) SetMedia(media island.MediaInfo, _ time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.media.TrackGeneration != media.TrackGeneration || !media.Visible {
		f.artwork = nil
		f.artHistory = append(f.artHistory, nil)
	}
	f.media = media
	return true
}

func (f *fakeMediaSyncTarget) MediaView() island.MediaView {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.view
}

func (f *fakeMediaSyncTarget) PositionSyncState() (generation, session uint64, cardVisible bool, stamp time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.media.TrackGeneration, f.session, f.cardVisible, time.Time{}
}

func (f *fakeMediaSyncTarget) SetArtwork(art *island.Artwork, _ time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.artwork = art
	f.artHistory = append(f.artHistory, art)
	return true
}

func TestMediaSyncStateArtworkGenerationAlignment(t *testing.T) {
	target := &fakeMediaSyncTarget{view: island.MediaView{Card: true}, session: 1, cardVisible: true}
	coordinator := newMediaArtCoordinator(1)
	defer coordinator.Close()
	syncState := newMediaSyncState(target, coordinator, nil)
	base := time.Now()

	track1 := baseMediaTrack()
	track1.TrackGeneration = 1
	track1.ArtURL = testDataPNG(t, 24, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
	syncState.SyncMedia(track1, true, base)
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	syncState.OnArtworkWake(base.Add(time.Millisecond))
	if target.artwork == nil {
		t.Fatal("track 1 artwork was not installed")
	}

	// Simulate MPRIS already advancing to track 2 while MediaViewChanges and
	// Wake fire before SyncMedia(track2) runs: mediaSyncState must stay pinned
	// to installed track 1 until SyncMedia(track2) runs, so SetMedia(track2)
	// never wipes track 2's already-accepted artwork.
	track2 := baseMediaTrack()
	track2.TrackGeneration = 2
	track2.ArtURL = testDataPNG(t, 24, color.NRGBA{R: 40, G: 180, B: 80, A: 255})
	syncState.OnViewChange(base.Add(2 * time.Millisecond))
	syncState.OnArtworkWake(base.Add(3 * time.Millisecond))

	// Now SyncMedia delivers track 2: SetMedia clears track 1 art, coordinator
	// starts decoding track 2, and OnArtworkWake installs track 2 art.
	syncState.SyncMedia(track2, true, base.Add(4*time.Millisecond))
	if target.artwork != nil {
		t.Fatal("track 1 artwork remained after switching to track 2")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	syncState.OnArtworkWake(base.Add(5 * time.Millisecond))
	if target.artwork == nil {
		t.Fatal("track 2 artwork was lost after SetMedia")
	}
}

func TestMediaSyncStateSingleTimelineReadOnSimultaneousSessionAndPlaybackChange(t *testing.T) {
	client := &fakeMediaClient{position: 10 * time.Second, positionOK: true}
	track1 := baseMediaTrack()
	track1.TrackGeneration = 1
	client.setTrack(track1, true, ":1.7")

	mailbox := newMediaPositionMailbox()
	sampler := newMediaPositionSampler(client, time.Second, mailbox.Publish)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sampler.Run(ctx)

	target := &fakeMediaSyncTarget{view: island.MediaView{Card: true}, session: 1, cardVisible: true}
	syncState := newMediaSyncState(target, nil, sampler)
	base := time.Now()

	syncState.SyncMedia(track1, true, base)
	waitForPositionCalls(t, client, 1)
	time.Sleep(20 * time.Millisecond)
	if got := client.positionCount(); got != 1 {
		t.Fatalf("initial SyncMedia reads = %d, want 1", got)
	}

	// Change both visibility session and playback identity simultaneously
	// before calling SyncMedia: reconciliation must enqueue exactly one read.
	track2 := baseMediaTrack()
	track2.TrackGeneration = 2
	track2.Playing = false
	track2.Paused = true
	client.setTrack(track2, true, ":1.7")
	target.mu.Lock()
	target.session = 3
	target.mu.Unlock()

	syncState.SyncMedia(track2, true, base.Add(10*time.Millisecond))
	waitForPositionCalls(t, client, 2)
	time.Sleep(25 * time.Millisecond)
	if got := client.positionCount(); got != 2 {
		t.Fatalf("simultaneous session + playback change reads = %d, want 2 total (1 new)", got)
	}
}

func TestMediaWorkerDelayedOutcomeAndRebasedAnchorRejectStaleSeekEpoch(t *testing.T) {
	t.Run("delayed first outcome after second seek does not fool third seek", func(t *testing.T) {
		client := &fakeMediaClient{position: 20 * time.Second, positionOK: true, applySeek: true}
		track := baseMediaTrack()
		track.TrackID = ""
		track.Playing = false
		track.Paused = true
		client.setTrack(track, true, ":1.7")

		outcomes := make(chan mediaSeekOutcome, 8)
		worker := newMediaWorker(client, time.Second, outcomes)
		jobs := make(chan mediaJob, 4)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			worker.Run(ctx, jobs)
			close(done)
		}()

		initialAnchor := island.MediaAnchor{
			Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(),
			Known: true, SeekEpoch: 0, Playing: false, Rate: 1, Length: 100 * time.Second,
		}
		r1 := make(chan string, 1)
		r2 := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
			anchor: initialAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r1, deadline: time.Now().Add(time.Second),
		}
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
			anchor: initialAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r2, deadline: time.Now().Add(time.Second),
		}
		if reply := <-r1; reply != "ok seek" {
			t.Fatalf("first reply = %q, want ok seek", reply)
		}
		if reply := <-r2; reply != "ok seek" {
			t.Fatalf("second reply = %q, want ok seek", reply)
		}
		firstOutcome := <-outcomes
		secondOutcome := <-outcomes
		if firstOutcome.seekEpoch == 0 || secondOutcome.seekEpoch <= firstOutcome.seekEpoch {
			t.Fatalf("outcome epochs = %d, %d, want strictly increasing even epochs", firstOutcome.seekEpoch, secondOutcome.seekEpoch)
		}

		// Apply ONLY the first outcome (50s, firstOutcome.seekEpoch) at a fresh
		// SampledAt after both seeks finished, then enqueue 90%.
		delayedFirstAnchor := island.MediaAnchor{
			Generation: 9, Position: firstOutcome.target, SampledAt: time.Now(),
			Known: true, SeekEpoch: firstOutcome.seekEpoch, Playing: false, Rate: 1, Length: 100 * time.Second,
		}
		r3 := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 90,
			anchor: delayedFirstAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r3, deadline: time.Now().Add(time.Second),
		}
		close(jobs)
		if reply := <-r3; reply != "ok seek" {
			t.Fatalf("third reply = %q, want ok seek", reply)
		}
		<-done

		calls := client.snapshotCalls()
		if len(calls) != 3 {
			t.Fatalf("calls = %+v, want 3 Seeks", calls)
		}
		wantDeltas := []int64{30_000_000, 30_000_000, 10_000_000}
		for i, want := range wantDeltas {
			if calls[i].method != "Seek" || calls[i].args[0] != want {
				t.Fatalf("call %d = %+v, want Seek(%d)", i, calls[i], want)
			}
		}
		if client.positionCount() != 2 {
			t.Fatalf("Position reads = %d, want 2 (second and third seeks)", client.positionCount())
		}
	})

	t.Run("rebased pre-seek anchor with fresh SampledAt does not fool second seek", func(t *testing.T) {
		client := &fakeMediaClient{position: 20 * time.Second, positionOK: true, applySeek: true}
		track := baseMediaTrack()
		track.TrackID = ""
		track.Playing = false
		track.Paused = true
		client.setTrack(track, true, ":1.7")

		outcomes := make(chan mediaSeekOutcome, 8)
		worker := newMediaWorker(client, time.Second, outcomes)
		jobs := make(chan mediaJob, 4)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			worker.Run(ctx, jobs)
			close(done)
		}()

		initialAnchor := island.MediaAnchor{
			Generation: 9, Position: 20 * time.Second, SampledAt: time.Now(),
			Known: true, SeekEpoch: 0, Playing: false, Rate: 1, Length: 100 * time.Second,
		}
		r1 := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 50,
			anchor: initialAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r1, deadline: time.Now().Add(time.Second),
		}
		if reply := <-r1; reply != "ok seek" {
			t.Fatalf("first reply = %q, want ok seek", reply)
		}
		firstOutcome := <-outcomes

		// Rebase the previous 20s anchor at time.Now() before applying the
		// 50% outcome: SampledAt advances, but SeekEpoch stays 0.
		rebasedStaleAnchor := initialAnchor
		rebasedStaleAnchor.SampledAt = time.Now()
		r2 := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
			anchor: rebasedStaleAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r2, deadline: time.Now().Add(time.Second),
		}
		if reply := <-r2; reply != "ok seek" {
			t.Fatalf("second reply = %q, want ok seek", reply)
		}
		secondOutcome := <-outcomes

		// Now apply the latest outcome (80s, secondOutcome.seekEpoch) and verify
		// a subsequent seek reuses the fresh anchor without an extra Position() read.
		freshAnchor := island.MediaAnchor{
			Generation: 9, Position: secondOutcome.target, SampledAt: time.Now(),
			Known: true, SeekEpoch: secondOutcome.seekEpoch, Playing: false, Rate: 1, Length: 100 * time.Second,
		}
		r3 := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 90,
			anchor: freshAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: r3, deadline: time.Now().Add(time.Second),
		}
		close(jobs)
		if reply := <-r3; reply != "ok seek" {
			t.Fatalf("third reply = %q, want ok seek", reply)
		}
		<-done
		_ = firstOutcome

		calls := client.snapshotCalls()
		if len(calls) != 3 {
			t.Fatalf("calls = %+v, want 3 Seeks", calls)
		}
		wantDeltas := []int64{30_000_000, 30_000_000, 10_000_000}
		for i, want := range wantDeltas {
			if calls[i].method != "Seek" || calls[i].args[0] != want {
				t.Fatalf("call %d = %+v, want Seek(%d)", i, calls[i], want)
			}
		}
		if client.positionCount() != 1 {
			t.Fatalf("Position reads = %d, want 1 (only for rebased stale anchor; fresh epoch anchor reused)", client.positionCount())
		}
	})
}

func TestMediaWorkerSameEpochMutationsRejectStaleAnchors(t *testing.T) {
	t.Run("external Seeked while queued invalidates captured anchor via timelineRev and LastSeek", func(t *testing.T) {
		for _, withTimelineRev := range []bool{true, false} {
			name := "LastSeek_only"
			if withTimelineRev {
				name = "timelineRev_and_LastSeek"
			}
			t.Run(name, func(t *testing.T) {
				entered := make(chan struct{}, 1)
				release := make(chan struct{})
				client := &fakeMediaClient{
					position:    20 * time.Second,
					positionOK:  true,
					applySeek:   true,
					onCallEnter: entered,
					blockCall:   release,
				}
				track := baseMediaTrack()
				track.TrackID = ""
				track.Playing = false
				track.Paused = true
				client.setTrack(track, true, ":1.7")

				var timelineRev atomic.Uint64
				timelineRev.Store(1)

				outcomes := make(chan mediaSeekOutcome, 4)
				worker := newMediaWorker(client, time.Second, outcomes)
				if withTimelineRev {
					worker.SetTimelineRevSource(timelineRev.Load)
				}
				jobs := make(chan mediaJob, 4)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan struct{})
				go func() {
					worker.Run(ctx, jobs)
					close(done)
				}()

				// Block worker with a non-seek transport job so the 80% seek waits
				// in the queue within seekEpoch=0.
				rTransport := make(chan string, 1)
				jobs <- mediaJob{
					kind: mediaJobPlayPause, verb: "play-pause", generation: 9,
					reply: rTransport, deadline: time.Now().Add(time.Second),
				}
				<-entered

				sampledAt := time.Now().Add(-50 * time.Millisecond)
				staleAnchor := island.MediaAnchor{
					Generation: 9, Position: 20 * time.Second, SampledAt: sampledAt,
					Known: true, SeekEpoch: 0, TimelineRev: timelineRev.Load(),
					Playing: false, Rate: 1, Length: 100 * time.Second,
				}
				rSeek := make(chan string, 1)
				jobs <- mediaJob{
					kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
					anchor: staleAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
					reply: rSeek, deadline: time.Now().Add(time.Second),
				}

				// External Seeked moves the player from 20s to 40s while the 80%
				// seek is still queued in the same seekEpoch (0).
				client.setSeeked(40*time.Second, time.Now())
				if withTimelineRev {
					timelineRev.Add(1)
				}
				close(release)
				close(jobs)

				if reply := <-rTransport; reply != "ok play-pause" {
					t.Fatalf("transport reply = %q", reply)
				}
				if reply := <-rSeek; reply != "ok seek" {
					t.Fatalf("seek reply = %q, want ok seek", reply)
				}
				<-done

				client.mu.Lock()
				finalPos := client.position
				client.mu.Unlock()
				if finalPos != 80*time.Second {
					t.Fatalf("final position = %v, want 80s (stale anchor would seek to 100s)", finalPos)
				}
				if client.positionCount() != 1 {
					t.Fatalf("Position reads = %d, want 1", client.positionCount())
				}
			})
		}
	})

	t.Run("playback rebase while queued invalidates captured anchor", func(t *testing.T) {
		for _, bounceBackToPlaying := range []bool{false, true} {
			name := "playing_to_paused"
			if bounceBackToPlaying {
				name = "pause_resume_bounce_via_timelineRev"
			}
			t.Run(name, func(t *testing.T) {
				entered := make(chan struct{}, 1)
				release := make(chan struct{})
				client := &fakeMediaClient{
					position:    42 * time.Second,
					positionOK:  true,
					applySeek:   true,
					onCallEnter: entered,
					blockCall:   release,
				}
				track := baseMediaTrack()
				track.TrackID = ""
				track.Playing = true
				track.Paused = false
				client.setTrack(track, true, ":1.7")

				var timelineRev atomic.Uint64
				timelineRev.Store(5)

				outcomes := make(chan mediaSeekOutcome, 4)
				worker := newMediaWorker(client, time.Second, outcomes)
				if bounceBackToPlaying {
					worker.SetTimelineRevSource(timelineRev.Load)
				}
				jobs := make(chan mediaJob, 4)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan struct{})
				go func() {
					worker.Run(ctx, jobs)
					close(done)
				}()

				rTransport := make(chan string, 1)
				jobs <- mediaJob{
					kind: mediaJobNext, verb: "next", generation: 9,
					reply: rTransport, deadline: time.Now().Add(time.Second),
				}
				<-entered

				// Anchor captured 2s ago while Playing=true at 40s (extrapolating
				// to ~42s, or if paused at 40s it would drift by +2s).
				staleAnchor := island.MediaAnchor{
					Generation: 9, Position: 40 * time.Second, SampledAt: time.Now().Add(-2 * time.Second),
					Known: true, SeekEpoch: 0, TimelineRev: timelineRev.Load(),
					Playing: true, Rate: 1, Length: 100 * time.Second,
				}
				rSeek := make(chan string, 1)
				jobs <- mediaJob{
					kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
					anchor: staleAnchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
					reply: rSeek, deadline: time.Now().Add(time.Second),
				}

				// Playback state rebases while queued: player is actually at 40s,
				// not the 42s extrapolated from the stale Playing=true anchor.
				client.mu.Lock()
				client.position = 40 * time.Second
				if !bounceBackToPlaying {
					track.Playing = false
					track.Paused = true
					client.track = track
				}
				client.mu.Unlock()
				timelineRev.Add(1)

				close(release)
				close(jobs)

				if reply := <-rTransport; reply != "ok next" {
					t.Fatalf("transport reply = %q", reply)
				}
				if reply := <-rSeek; reply != "ok seek" {
					t.Fatalf("seek reply = %q, want ok seek", reply)
				}
				<-done

				client.mu.Lock()
				finalPos := client.position
				client.mu.Unlock()
				if finalPos != 80*time.Second {
					t.Fatalf("final position = %v, want 80s (stale extrapolated anchor would drift)", finalPos)
				}
				if client.positionCount() != 1 {
					t.Fatalf("Position reads = %d, want 1", client.positionCount())
				}
			})
		}
	})

	t.Run("external Seeked during fallback Position lookup re-reads before Seek", func(t *testing.T) {
		var timelineRev atomic.Uint64
		timelineRev.Store(1)
		client := &fakeMediaClient{
			position:   20 * time.Second,
			positionOK: true,
			applySeek:  true,
		}
		client.onPosition = func(c *fakeMediaClient, call int) {
			if call == 1 {
				// First Position() read captured stale 20s just before an
				// external Seeked jumped the player to 40s.
				c.setSeeked(40*time.Second, time.Now())
				timelineRev.Add(1)
			}
		}
		track := baseMediaTrack()
		track.TrackID = ""
		track.Playing = false
		track.Paused = true
		client.setTrack(track, true, ":1.7")

		outcomes := make(chan mediaSeekOutcome, 2)
		worker := newMediaWorker(client, time.Second, outcomes)
		worker.SetTimelineRevSource(timelineRev.Load)
		jobs := make(chan mediaJob, 1)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			worker.Run(ctx, jobs)
			close(done)
		}()

		reply := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
			reply: reply, deadline: time.Now().Add(time.Second),
		}
		close(jobs)
		if got := <-reply; got != "ok seek" {
			t.Fatalf("reply = %q, want ok seek", got)
		}
		<-done

		client.mu.Lock()
		finalPos := client.position
		client.mu.Unlock()
		if finalPos != 80*time.Second {
			t.Fatalf("final position = %v, want 80s (stale fallback Position would seek to 100s)", finalPos)
		}
		if client.positionCount() != 2 {
			t.Fatalf("Position reads = %d, want 2 (initial stale + post-Seeked re-read)", client.positionCount())
		}
	})

	t.Run("external Seeked during final seek revalidation invalidates anchor and re-reads", func(t *testing.T) {
		var timelineRev atomic.Uint64
		timelineRev.Store(1)
		client := &fakeMediaClient{
			position:   20 * time.Second,
			positionOK: true,
			applySeek:  true,
		}
		client.onSelect = func(c *fakeMediaClient, call int) {
			if call == 2 {
				// External Seeked arrives during final seek revalidation after
				// the captured anchor already passed initial validation.
				c.setSeeked(40*time.Second, time.Now())
				timelineRev.Add(1)
			}
		}
		track := baseMediaTrack()
		track.TrackID = ""
		track.Playing = false
		track.Paused = true
		client.setTrack(track, true, ":1.7")

		outcomes := make(chan mediaSeekOutcome, 2)
		worker := newMediaWorker(client, time.Second, outcomes)
		worker.SetTimelineRevSource(timelineRev.Load)
		jobs := make(chan mediaJob, 1)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			worker.Run(ctx, jobs)
			close(done)
		}()

		anchor := island.MediaAnchor{
			Generation: 9, Position: 20 * time.Second, SampledAt: time.Now().Add(-10 * time.Millisecond),
			Known: true, SeekEpoch: 0, TimelineRev: timelineRev.Load(),
			Playing: false, Rate: 1, Length: 100 * time.Second,
		}
		reply := make(chan string, 1)
		jobs <- mediaJob{
			kind: mediaJobSeekPercent, verb: "seek", generation: 9, percent: 80,
			anchor: anchor, hasAnchor: true, anchorEpoch: worker.SeekEpoch(),
			reply: reply, deadline: time.Now().Add(time.Second),
		}
		close(jobs)
		if got := <-reply; got != "ok seek" {
			t.Fatalf("reply = %q, want ok seek", got)
		}
		<-done

		client.mu.Lock()
		finalPos := client.position
		client.mu.Unlock()
		if finalPos != 80*time.Second {
			t.Fatalf("final position = %v, want 80s (stale anchor would seek to 100s)", finalPos)
		}
		if client.positionCount() != 1 {
			t.Fatalf("Position reads = %d, want 1", client.positionCount())
		}
	})
}

func TestMediaWorkerOutcomesCarryKindIssuedAtOnSuccessFailureAndLostPlayer(t *testing.T) {
	client := &fakeMediaClient{}
	track := baseMediaTrack()
	client.setTrack(track, true, ":1.7")
	outcomes := make(chan mediaSeekOutcome, 16)
	worker := newMediaWorker(client, time.Second, outcomes)
	issued := time.Unix(1700000000, 123)

	// Successful next/prev outcomes carry job kind, generation and issue time.
	nextReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobNext, verb: "next", generation: 9, issuedAt: issued, reply: nextReply,
	})
	if reply := <-nextReply; reply != "ok next" {
		t.Fatalf("next reply = %q", reply)
	}
	next := <-outcomes
	if next.kind != mediaJobNext || next.generation != 9 || !next.issuedAt.Equal(issued) || next.err != nil {
		t.Fatalf("next outcome = %+v", next)
	}

	// Play/pause succeeds without publishing an outcome; the authoritative
	// playback snapshot clears any compact preference instead.
	playReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobPlayPause, verb: "play-pause", generation: 9, issuedAt: issued, reply: playReply,
	})
	if reply := <-playReply; reply != "ok play-pause" {
		t.Fatalf("play-pause reply = %q", reply)
	}
	select {
	case outcome := <-outcomes:
		t.Fatalf("play-pause published outcome %+v", outcome)
	default:
	}

	// Unsupported control fails without publishing an outcome.
	disabled := baseMediaTrack()
	disabled.CanGoPrevious = false
	client.setTrack(disabled, true, ":1.7")
	prevReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobPrevious, verb: "prev", generation: 9, issuedAt: issued, reply: prevReply,
	})
	if reply := <-prevReply; reply == "ok prev" {
		t.Fatalf("disabled prev succeeded: %q", reply)
	}
	select {
	case outcome := <-outcomes:
		t.Fatalf("failed transport published outcome %+v", outcome)
	default:
	}

	// Successful seek carries target and issue time; failed seek still carries
	// kind and issue time so the island can clear previews without touching the
	// preference.
	client.setTrack(track, true, ":1.7")
	seekReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, issuedAt: issued,
		target: 30 * time.Second, reply: seekReply,
	})
	if reply := <-seekReply; reply != "ok seek" {
		t.Fatalf("seek reply = %q", reply)
	}
	seek := <-outcomes
	if seek.kind != mediaJobSeekAbsolute || seek.generation != 9 || !seek.issuedAt.Equal(issued) ||
		seek.err != nil || !seek.hasTarget || seek.target != 30*time.Second {
		t.Fatalf("seek outcome = %+v", seek)
	}

	noSeek := baseMediaTrack()
	noSeek.CanSeek = false
	client.setTrack(noSeek, true, ":1.7")
	failReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobSeekPercent, verb: "seek", generation: 9, issuedAt: issued,
		percent: 50, reply: failReply,
	})
	if reply := <-failReply; reply != "error seeking not supported" {
		t.Fatalf("unsupported seek reply = %q", reply)
	}
	failed := <-outcomes
	if failed.kind != mediaJobSeekPercent || failed.generation != 9 ||
		!failed.issuedAt.Equal(issued) || failed.err == nil {
		t.Fatalf("failed seek outcome = %+v", failed)
	}

	// An expired queued seek still reports kind and issue time with an error.
	expiredReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, issuedAt: issued,
		target: 40 * time.Second, deadline: time.Now().Add(-time.Second), reply: expiredReply,
	})
	if reply := <-expiredReply; reply != "error timeout" {
		t.Fatalf("expired seek reply = %q", reply)
	}
	expired := <-outcomes
	if expired.kind != mediaJobSeekAbsolute || expired.generation != 9 ||
		!expired.issuedAt.Equal(issued) || !errors.Is(expired.err, context.DeadlineExceeded) {
		t.Fatalf("expired seek outcome = %+v", expired)
	}

	// A vanished player fails the seek with its issue time intact.
	client.setTrack(mpris.NowPlaying{}, false, "")
	lostReply := make(chan string, 1)
	worker.handle(context.Background(), mediaJob{
		kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, issuedAt: issued,
		target: 50 * time.Second, reply: lostReply,
	})
	if reply := <-lostReply; reply != "error no media player" {
		t.Fatalf("lost-player seek reply = %q", reply)
	}
	lost := <-outcomes
	if lost.kind != mediaJobSeekAbsolute || lost.generation != 9 ||
		!lost.issuedAt.Equal(issued) || !errors.Is(lost.err, mpris.ErrNoPlayer) {
		t.Fatalf("lost-player seek outcome = %+v", lost)
	}
}

func TestLateMediaOutcomeCannotUndoNewerClockChoiceAndFailurePreservesIt(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	islandInstance := island.NewHeadless(base)
	media := island.MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		CanSeek: true, TrackGeneration: 9,
	}
	islandInstance.SetMedia(media, base)
	if islandInstance.Mode() != island.ModeMedia {
		t.Fatalf("initial mode = %v, want media", islandInstance.Mode())
	}
	preferenceAt := base.Add(2 * time.Second)
	if !islandInstance.SelectCompactMode(island.ModeClock, preferenceAt) {
		t.Fatal("Clock preference rejected")
	}
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("mode after Clock choice = %v, want clock", islandInstance.Mode())
	}
	// A seek issued before the Clock choice and completed later must not undo it.
	if islandInstance.ApplyMediaInteraction(9, base.Add(time.Second), base.Add(3*time.Second)) {
		t.Fatal("stale-issued seek completion cleared newer Clock preference")
	}
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("late completion mode = %v, want clock", islandInstance.Mode())
	}
	// A fresh successful seek completion clears the preference; the completion
	// itself applies the target timeline anchor.
	newIssued := base.Add(4 * time.Second)
	if !islandInstance.ApplyMediaInteraction(9, newIssued, base.Add(5*time.Second)) {
		t.Fatal("fresh seek completion did not clear preference")
	}
	if islandInstance.Mode() != island.ModeMedia {
		t.Fatalf("fresh completion mode = %v, want media", islandInstance.Mode())
	}
	if !islandInstance.CompleteMediaSeek(9, island.NextMediaSeekOpID(), 2, 40*time.Second, true, newIssued, base.Add(5*time.Second)) {
		t.Fatal("fresh seek target completion rejected")
	}
	anchor := islandInstance.MediaPositionAnchor()
	if !anchor.Known || anchor.Position != 40*time.Second || anchor.SeekEpoch != 2 {
		t.Fatalf("seek completion anchor = %+v, want 40s epoch 2", anchor)
	}
	// A failed seek outcome clears previews only and must not clear a fresh
	// Clock preference.
	if !islandInstance.SelectCompactMode(island.ModeClock, base.Add(6*time.Second)) {
		t.Fatal("second Clock choice rejected")
	}
	if islandInstance.FailMediaSeek(9, island.NextMediaSeekOpID(), base.Add(7*time.Second)) {
		t.Fatal("FailMediaSeek without a matching preview requested resync")
	}
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("failed seek changed mode to %v, want clock", islandInstance.Mode())
	}
	// A vanished player clears the preference and stale outcomes stay stale.
	islandInstance.SetMedia(island.MediaInfo{}, base.Add(8*time.Second))
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("player loss mode = %v, want clock", islandInstance.Mode())
	}
	if islandInstance.ApplyMediaInteraction(9, base.Add(9*time.Second), base.Add(10*time.Second)) {
		t.Fatal("outcome for lost player cleared state")
	}
}

func TestMediaWorkerCorrelatesLocalSeekEchoPreservingClockPreference(t *testing.T) {
	base := time.Now()
	islandInstance := island.NewHeadless(base)
	defer islandInstance.Close()
	media := island.MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		CanSeek: true, TrackGeneration: 9,
	}
	islandInstance.SetMedia(media, base)

	client := &fakeMediaClient{
		track: mpris.NowPlaying{
			Title: "Track", Artists: []string{"Artist"}, TrackID: "/track/1",
			Playing: true, Length: 100 * time.Second,
			CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 9,
		},
		ok:    true,
		owner: ":1.55",
	}
	outcomes := make(chan mediaSeekOutcome, 2)
	worker := newMediaWorker(client, time.Second, outcomes)

	// Queue a seek issued BEFORE the user switches to Clock, then dispatch it
	// AFTER the Clock choice. Its MPRIS Seeked echo must correlate to the
	// original issuedAt and preserve Clock; a subsequent external Seeked must
	// switch back to Media.
	oldIssued := base.Add(-2 * time.Second)
	prefAt := base.Add(-time.Second)
	if !islandInstance.SelectCompactMode(island.ModeClock, prefAt) {
		t.Fatal("Clock choice rejected")
	}
	outcome := worker.runSeek(context.Background(), mediaJob{
		kind:       mediaJobSeekAbsolute,
		verb:       "seek",
		generation: 9,
		issuedAt:   oldIssued,
		target:     40 * time.Second,
	})
	if outcome.err != nil {
		t.Fatalf("runSeek error: %v", outcome.err)
	}
	echoAt := time.Now()
	intentAt := worker.SeekedIntentTime(9, 40*time.Second, echoAt)
	if !intentAt.Equal(oldIssued) {
		t.Fatalf("SeekedIntentTime(echo) = %v, want oldIssued %v", intentAt, oldIssued)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 40*time.Second, echoAt, intentAt, echoAt)
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("mode after local seek echo = %v, want clock", islandInstance.Mode())
	}

	// An external Seeked afterwards uses its own receipt time and switches to Media.
	externalAt := echoAt.Add(10 * time.Millisecond)
	extIntent := worker.SeekedIntentTime(9, 65*time.Second, externalAt)
	if !extIntent.Equal(externalAt) {
		t.Fatalf("SeekedIntentTime(external) = %v, want externalAt %v", extIntent, externalAt)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 65*time.Second, externalAt, extIntent, externalAt)
	if islandInstance.Mode() != island.ModeMedia {
		t.Fatalf("mode after external Seeked = %v, want media", islandInstance.Mode())
	}
}

func TestMediaWorkerCorrelatesMultipleQueuedSeeksPreservingClockPreference(t *testing.T) {
	base := time.Now()
	islandInstance := island.NewHeadless(base)
	defer islandInstance.Close()
	media := island.MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		CanSeek: true, TrackGeneration: 9,
	}
	islandInstance.SetMedia(media, base)

	client := &fakeMediaClient{
		track: mpris.NowPlaying{
			Title: "Track", Artists: []string{"Artist"}, TrackID: "/track/1",
			Playing: true, Length: 100 * time.Second,
			CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 9,
		},
		ok:    true,
		owner: ":1.55",
	}
	outcomes := make(chan mediaSeekOutcome, 4)
	worker := newMediaWorker(client, time.Second, outcomes)

	issued1 := base.Add(-3 * time.Second)
	issued2 := base.Add(-2 * time.Second)
	prefAt := base.Add(-time.Second)
	if !islandInstance.SelectCompactMode(island.ModeClock, prefAt) {
		t.Fatal("Clock choice rejected")
	}

	// Both queued seeks dispatch before the first seek's MPRIS Seeked echo arrives.
	if out := worker.runSeek(context.Background(), mediaJob{
		kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, issuedAt: issued1, target: 40 * time.Second,
	}); out.err != nil {
		t.Fatalf("first runSeek error: %v", out.err)
	}
	if out := worker.runSeek(context.Background(), mediaJob{
		kind: mediaJobSeekAbsolute, verb: "seek", generation: 9, issuedAt: issued2, target: 70 * time.Second,
	}); out.err != nil {
		t.Fatalf("second runSeek error: %v", out.err)
	}

	echo1At := time.Now()
	intent1 := worker.SeekedIntentTime(9, 40*time.Second, echo1At)
	if !intent1.Equal(issued1) {
		t.Fatalf("SeekedIntentTime(first echo) = %v, want issued1 %v", intent1, issued1)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 40*time.Second, echo1At, intent1, echo1At)
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("mode after first queued seek echo = %v, want clock", islandInstance.Mode())
	}

	echo2At := echo1At.Add(5 * time.Millisecond)
	intent2 := worker.SeekedIntentTime(9, 70*time.Second, echo2At)
	if !intent2.Equal(issued2) {
		t.Fatalf("SeekedIntentTime(second echo) = %v, want issued2 %v", intent2, issued2)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 70*time.Second, echo2At, intent2, echo2At)
	if islandInstance.Mode() != island.ModeClock {
		t.Fatalf("mode after second queued seek echo = %v, want clock", islandInstance.Mode())
	}

	externalAt := echo2At.Add(10 * time.Millisecond)
	extIntent := worker.SeekedIntentTime(9, 15*time.Second, externalAt)
	if !extIntent.Equal(externalAt) {
		t.Fatalf("SeekedIntentTime(external) = %v, want externalAt %v", extIntent, externalAt)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 15*time.Second, externalAt, extIntent, externalAt)
	if islandInstance.Mode() != island.ModeMedia {
		t.Fatalf("mode after external Seeked = %v, want media", islandInstance.Mode())
	}
}

func TestMediaWorkerUnanchoredRelativeSeekDoesNotMisclassifyExternalSeeked(t *testing.T) {
	base := time.Now()
	islandInstance := island.NewHeadless(base)
	defer islandInstance.Close()
	media := island.MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		CanSeek: true, TrackGeneration: 9,
	}
	islandInstance.SetMedia(media, base)

	blockCall := make(chan struct{})
	onEnter := make(chan struct{}, 1)
	client := &fakeMediaClient{
		track: mpris.NowPlaying{
			Title: "Track", Artists: []string{"Artist"}, TrackID: "/track/1",
			Playing: true, Length: 100 * time.Second,
			CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 9,
		},
		ok:          true,
		owner:       ":1.55",
		blockCall:   blockCall,
		onCallEnter: onEnter,
	}
	outcomes := make(chan mediaSeekOutcome, 2)
	worker := newMediaWorker(client, time.Second, outcomes)

	oldIssued := base.Add(-2 * time.Second)
	prefAt := base.Add(-time.Second)
	if !islandInstance.SelectCompactMode(island.ModeClock, prefAt) {
		t.Fatal("Clock choice rejected")
	}

	done := make(chan mediaSeekOutcome, 1)
	go func() {
		done <- worker.runSeek(context.Background(), mediaJob{
			kind:       mediaJobSeekSeconds,
			verb:       "seek",
			generation: 9,
			issuedAt:   oldIssued,
			seconds:    10 * time.Second,
		})
	}()
	select {
	case <-onEnter:
	case <-time.After(time.Second):
		t.Fatal("relative seek did not enter CallOwner")
	}

	// Independent external Seeked while unanchored relative seek is in flight.
	inFlightExternalAt := time.Now()
	if got := worker.SeekedIntentTime(9, 80*time.Second, inFlightExternalAt); !got.Equal(inFlightExternalAt) {
		t.Fatalf("in-flight external Seeked misclassified: got %v, want %v", got, inFlightExternalAt)
	}

	close(blockCall)
	if out := <-done; out.err != nil {
		t.Fatalf("unanchored relative runSeek error: %v", out.err)
	}

	// Independent external Seeked right after dispatch finishes.
	afterExternalAt := time.Now()
	intent := worker.SeekedIntentTime(9, 82*time.Second, afterExternalAt)
	if !intent.Equal(afterExternalAt) {
		t.Fatalf("post-dispatch external Seeked misclassified: got %v, want %v", intent, afterExternalAt)
	}
	islandInstance.ApplyMediaSeekedWithIntent(9, 82*time.Second, afterExternalAt, intent, afterExternalAt)
	if islandInstance.Mode() != island.ModeMedia {
		t.Fatalf("mode after external Seeked = %v, want media", islandInstance.Mode())
	}
}
