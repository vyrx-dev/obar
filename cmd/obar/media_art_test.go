package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

func writeObarTestPNG(t *testing.T, path string, fill color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func takeObarArtResult(t *testing.T, state *mediaArtState) mediaArtCompletion {
	t.Helper()
	select {
	case <-state.Wake():
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for obar artwork wake")
	}
	result, ok := state.Take()
	if !ok {
		t.Fatal("artwork wake had no latest result")
	}
	return result
}

func TestMediaArtStateLocalReloadOnTrackGenerationChangeScaleAndHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0xd0, G: 0x20, B: 0x20, A: 0xff})
	state := newMediaArtState(artwork.NewLoader())
	defer state.Release()
	uri := "file://" + path
	track1 := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 1}

	if !state.Request(track1, 1, true) {
		t.Fatal("initial request reported unchanged")
	}
	comp1 := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp1, 1, 1, true); !accepted || !changed {
		t.Fatalf("initial Accept = accepted:%v changed:%v", accepted, changed)
	}
	if got := state.Art().NRGBAAt(16, 16); got.R != 0xd0 {
		t.Fatalf("initial artwork colour = %+v, want red", got)
	}
	// Same generation/scale/URI keeps the current request without work.
	if state.Request(track1, 1, true) {
		t.Fatal("unchanged request re-issued artwork load")
	}
	select {
	case <-state.Wake():
		t.Fatal("unchanged request produced a completion")
	default:
	}

	// MPD-style overwritten temp file at the same URL reloads on the next
	// track generation.
	writeObarTestPNG(t, path, color.NRGBA{R: 0x20, G: 0x20, B: 0xd0, A: 0xff})
	track2 := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 2}
	if !state.Request(track2, 1, true) {
		t.Fatal("track generation change did not reload local artwork")
	}
	comp2 := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp2, 2, 1, true); !accepted || !changed {
		t.Fatalf("reload Accept = accepted:%v changed:%v", accepted, changed)
	}
	if got := state.Art().NRGBAAt(16, 16); got.B != 0xd0 || got.R != 0x20 {
		t.Fatalf("reloaded artwork colour = %+v, want blue", got)
	}

	// Scale change invalidates stale completions and checks the current scale.
	if !state.Request(track2, 2, true) {
		t.Fatal("scale change did not issue a new request")
	}
	compScale := takeObarArtResult(t, state)
	if accepted, _ := state.Accept(compScale, 2, 1, true); accepted {
		t.Fatal("scale-2 completion accepted at scale 1")
	}
	if accepted, changed := state.Accept(compScale, 2, 2, true); !accepted || !changed {
		t.Fatalf("scale-2 Accept = accepted:%v changed:%v", accepted, changed)
	}
	if bounds := state.Art().Bounds(); bounds.Dx() != 2*int(theme.MediaArtSize) {
		t.Fatalf("scale-2 artwork bounds = %v", bounds)
	}

	// Hidden visibility cancels work: a new hidden key clears the old cover
	// without starting a decode, and the visible restore starts it.
	hiddenTrack := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 3}
	if !state.Request(hiddenTrack, 2, false) {
		t.Fatal("hidden new key did not report a clear")
	}
	if state.Art() != nil {
		t.Fatal("hidden new track kept the old cover")
	}
	select {
	case <-state.Wake():
		t.Fatal("hidden request produced a completion")
	case <-time.After(30 * time.Millisecond):
	}
	if state.Request(hiddenTrack, 2, true) {
		t.Fatal("visible restore reported a clear")
	}
	compHidden := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(compHidden, 3, 2, true); !accepted || !changed {
		t.Fatalf("revealed track Accept = accepted:%v changed:%v", accepted, changed)
	}
}

func TestMediaArtStateRapidBurstsStaleTokensAndHiddenCompletion(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png"), filepath.Join(dir, "c.png")}
	for i, fill := range []color.NRGBA{
		{R: 0xd0, G: 0x20, B: 0x20, A: 0xff},
		{R: 0x20, G: 0xd0, B: 0x20, A: 0xff},
		{R: 0x20, G: 0x20, B: 0xd0, A: 0xff},
	} {
		writeObarTestPNG(t, paths[i], fill)
	}
	state := newMediaArtState(artwork.NewLoader())
	defer state.Release()
	// Rapid A -> B -> C burst: only the latest request's completion is current.
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 1}, 1, true) {
		t.Fatal("burst A not accepted")
	}
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[1], TrackGeneration: 2}, 1, true) {
		t.Fatal("burst B not accepted")
	}
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[2], TrackGeneration: 3}, 1, true) {
		t.Fatal("burst C not accepted")
	}
	comp := takeObarArtResult(t, state)
	if accepted, _ := state.Accept(comp, 1, 1, true); accepted {
		t.Fatal("stale track-1 completion accepted after burst")
	}
	for !strings.Contains(paths[2], "c.png") {
		t.Fatal("test setup path error")
	}
	// The latest completion belongs to track 3; if a stale wake was coalesced
	// into the latest slot, Accept rejects any mismatched generation/key.
	if comp.key.TrackGeneration != 3 {
		t.Fatalf("latest result key = %+v, want track 3", comp.key)
	}
	if accepted, changed := state.Accept(comp, 3, 1, true); !accepted || !changed {
		t.Fatalf("latest burst Accept = accepted:%v changed:%v", accepted, changed)
	}
	if got := state.Art().NRGBAAt(16, 16); got.B != 0xd0 || got.R != 0x20 {
		t.Fatalf("burst artwork colour = %+v, want blue", got)
	}

	// Hidden completion: a completed queued result is moved to retained art
	// while hidden, then republished on reveal without a new request.
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 4}, 1, true) {
		t.Fatal("hidden-completion setup rejected")
	}
	// Wait for completion to queue, then hide before taking it.
	select {
	case <-state.Wake():
	case <-time.After(3 * time.Second):
		t.Fatal("setup completion did not wake")
	}
	if state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 4}, 1, false) {
		t.Fatal("hiding completion reported key change")
	}
	retained := state.Art()
	if retained == nil || retained.NRGBAAt(16, 16).R != 0xd0 {
		t.Fatalf("hidden queued completion was not retained: %v", retained)
	}
	select {
	case <-state.Wake():
		t.Fatal("hidden retention left a wake pending")
	default:
	}
	if state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 4}, 1, true) {
		t.Fatal("reveal of retained art reported clear")
	}
	if state.Art() != retained {
		t.Fatal("reveal did not retain completed art")
	}
	// Cancellation while hidden drops the late completion.
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 5}, 1, true) {
		t.Fatal("pending-hidden setup rejected")
	}
	if state.Request(mpris.NowPlaying{ArtURL: "file://" + paths[0], TrackGeneration: 5}, 1, false) {
		t.Fatal("hidden cancel reported clear")
	}
	select {
	case <-state.Wake():
		comp, ok := state.Take()
		if !ok {
			t.Fatal("wake with no result")
		}
		if comp.key.TrackGeneration == 5 {
			if accepted, _ := state.Accept(comp, 5, 1, false); accepted {
				t.Fatal("hidden completion accepted")
			}
		}
	case <-time.After(30 * time.Millisecond):
	}
}

func TestMediaArtStateSameRemoteRebindingCloseReopenAndTokenMonotonic(t *testing.T) {
	uri := "https://i.scdn.co/image/abcdef123"
	cover := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := range cover.Pix {
		cover.Pix[i] = 0xff
	}
	state := newMediaArtState(artwork.NewLoader())
	defer state.Release()
	oldKey := artwork.NewRequestKey(1, uri, int(theme.MediaArtSize), 1)
	state.mu.Lock()
	state.key = oldKey
	state.hasKey = true
	state.token = 7
	state.art = cover
	state.mu.Unlock()

	// Same album URI on a new generation reuses the cover without fetching and
	// advances the separate request token.
	track2 := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 2}
	if state.Request(track2, 1, true) {
		t.Fatal("same-remote generation reuse reported a clear")
	}
	state.mu.Lock()
	afterReuse := state.token
	key := state.key
	state.mu.Unlock()
	if afterReuse <= 7 || key.TrackGeneration != 2 || key.URI != "https://i.scdn.co/image/abcdef123" {
		t.Fatalf("same-remote rebinding token=%d key=%+v", afterReuse, key)
	}
	if state.Art() != cover {
		t.Fatal("same-remote rebinding dropped retained cover")
	}
	select {
	case <-state.Wake():
		t.Fatal("same-remote retained cover woke with a redundant completion")
	default:
	}

	// Release acts as the close teardown: invalidates queued results and art;
	// reopen uses a strictly larger token and rejects the old completion.
	state.mu.Lock()
	oldToken := state.token
	state.latest = &mediaArtCompletion{token: oldToken, key: state.key, cover: cover, ok: true}
	state.mu.Unlock()
	state.Release()
	if state.Art() != nil {
		t.Fatal("Release kept artwork")
	}
	state.mu.Lock()
	releasedToken := state.token
	if state.hasKey || state.latest != nil {
		state.mu.Unlock()
		t.Fatal("Release left key/latest state")
	}
	state.mu.Unlock()
	if releasedToken <= oldToken {
		t.Fatalf("Release token = %d, want > %d", releasedToken, oldToken)
	}
	// Reopen with a local file and ensure the stale completion is rejected.
	dir := t.TempDir()
	path := filepath.Join(dir, "reopen.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
	reopenTrack := mpris.NowPlaying{ArtURL: "file://" + path, TrackGeneration: 3}
	if !state.Request(reopenTrack, 1, true) {
		t.Fatal("reopen request rejected")
	}
	comp := takeObarArtResult(t, state)
	state.mu.Lock()
	reopenToken := state.token
	state.mu.Unlock()
	if reopenToken <= releasedToken {
		t.Fatalf("reopen token = %d, want > %d", reopenToken, releasedToken)
	}
	if accepted, _ := state.Accept(mediaArtCompletion{token: oldToken, key: oldKey, cover: cover, ok: true}, 3, 1, true); accepted {
		t.Fatal("pre-close completion accepted after reopen")
	}
	if accepted, changed := state.Accept(comp, 3, 1, true); !accepted || !changed {
		t.Fatalf("reopened Accept = accepted:%v changed:%v", accepted, changed)
	}
	if got := state.Art().NRGBAAt(16, 16); got.B != 0xc0 || got.R != 0x40 {
		t.Fatalf("reopened artwork colour = %+v", got)
	}
	// A→B→A uses a new token even when returning to an earlier key.
	state.mu.Lock()
	beforeABA := state.token
	state.mu.Unlock()
	if !state.Request(mpris.NowPlaying{ArtURL: "file://" + path, TrackGeneration: 4}, 1, true) {
		t.Fatal("A->B request rejected")
	}
	if !state.Request(mpris.NowPlaying{ArtURL: uri, TrackGeneration: 3}, 1, true) {
		t.Fatal("B->A request rejected")
	}
	state.mu.Lock()
	afterABA := state.token
	state.mu.Unlock()
	if afterABA <= beforeABA {
		t.Fatalf("A→B→A token did not advance: %d -> %d", beforeABA, afterABA)
	}
}

func TestMediaArtStateCooldownRecoveryAndSynchronousFailureSafety(t *testing.T) {
	state := newMediaArtState(artwork.NewLoader())
	defer state.Release()
	uri := "https://203.0.113.1/blocked.png"
	track := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 1}
	if !state.Request(track, 1, true) {
		t.Fatal("blocked remote key did not clear")
	}
	comp := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp, 1, 1, true); !accepted || changed {
		t.Fatalf("blocked remote Accept = accepted:%v changed:%v, want accepted failure", accepted, changed)
	}
	state.mu.Lock()
	retryAt := state.retryAt
	failed := state.failed
	token := state.token
	state.mu.Unlock()
	if !failed || retryAt.IsZero() {
		t.Fatalf("blocked remote failure = failed:%v retryAt:%v", failed, retryAt)
	}
	// Same-key visible refresh before cooldown does not re-request.
	if state.Request(track, 1, true) {
		t.Fatal("premature cooldown retry reported clear")
	}
	select {
	case <-state.Wake():
		t.Fatal("premature cooldown retry woke")
	case <-time.After(30 * time.Millisecond):
	}
	state.mu.Lock()
	if state.token != token {
		state.mu.Unlock()
		t.Fatalf("premature cooldown retry changed token %d -> %d", token, state.token)
	}
	state.retryAt = time.Now().Add(-time.Second)
	state.mu.Unlock()
	// Once the recorded deadline passes, the next visible refresh starts a new
	// request; the loader cooldown callback is synchronous and must not deadlock.
	if state.Request(track, 1, true) {
		t.Fatal("cooldown retry reported key clear")
	}
	compRetry := takeObarArtResult(t, state)
	state.mu.Lock()
	after := state.token
	state.mu.Unlock()
	if after <= token {
		t.Fatalf("cooldown retry token = %d, want > %d", after, token)
	}
	if accepted, changed := state.Accept(compRetry, 1, 1, true); !accepted || changed {
		t.Fatalf("cooldown retry Accept = accepted:%v changed:%v", accepted, changed)
	}
}

func TestMediaArtStatePositiveCacheHitPublishesSynchronously(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prime.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0x30, G: 0x80, B: 0xc0, A: 0xff})
	// Use a data URI so the state's file:// release path does not clear the
	// loader's positive cache before the synchronous hit.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
	loader := artwork.NewLoader()
	size := int(theme.MediaArtSize)
	primed := make(chan bool, 1)
	loader.Request(dataURI, size, func(_ string, cover *image.NRGBA, ok bool) {
		primed <- ok && cover != nil
	})
	select {
	case ok := <-primed:
		if !ok {
			t.Fatal("loader prime failed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("loader prime timed out")
	}
	state := newMediaArtState(loader)
	defer state.Release()
	track := mpris.NowPlaying{ArtURL: dataURI, TrackGeneration: 1}
	if !state.Request(track, 1, true) {
		t.Fatal("cached data request reported unchanged")
	}
	// The positive cache hit callback runs synchronously inside Request; the
	// latest slot must already hold it and Take must succeed without blocking.
	result, ok := state.Take()
	if !ok {
		t.Fatal("synchronous positive cache hit was not published")
	}
	if accepted, changed := state.Accept(result, 1, 1, true); !accepted || !changed {
		t.Fatalf("synchronous hit Accept = accepted:%v changed:%v", accepted, changed)
	}
	if got := state.Art().NRGBAAt(int(theme.MediaArtSize)/2, int(theme.MediaArtSize)/2); got.B != 0xc0 {
		t.Fatalf("synchronous hit colour = %+v, want blue", got)
	}
	// The wake signal is coalesced and harmless to consume.
	select {
	case <-state.Wake():
	default:
	}
}

func TestMediaArtStateRemoteZeroRetryAtAndCappedHighScaleAccept(t *testing.T) {
	state := newMediaArtState(artwork.NewLoader())
	defer state.Release()

	// Finding #6: a failed remote key whose cooldown already expired (zero
	// retryAt) must retry on the next visible refresh; a failed local key with
	// zero retryAt remains terminal.
	remoteTrack := mpris.NowPlaying{TrackGeneration: 1, ArtURL: "https://203.0.113.1/blocked.png"}
	state.Request(remoteTrack, 1, true)
	res := takeObarArtResult(t, state)
	if accepted, _ := state.Accept(res, 1, 1, true); !accepted {
		t.Fatal("blocked remote completion not accepted")
	}
	state.mu.Lock()
	state.retryAt = time.Time{} // simulate acceptance after loader cooldown expired
	beforeToken := state.token
	state.mu.Unlock()
	state.Request(remoteTrack, 1, true)
	res = takeObarArtResult(t, state)
	state.mu.Lock()
	afterToken := state.token
	state.mu.Unlock()
	if afterToken <= beforeToken {
		t.Fatalf("remote zero retryAt did not retry: token %d <= %d", afterToken, beforeToken)
	}
	state.Accept(res, 1, 1, true)

	// Finding #7: at scale 6x (96*6=576 -> capped at 512 px), Accept must match
	// NewRequestKey's normalized size and clear pending.
	coverPath := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, coverPath, color.NRGBA{R: 0x30, G: 0xa0, B: 0x50, A: 0xff})
	localTrack := mpris.NowPlaying{TrackGeneration: 2, ArtURL: "file://" + coverPath}
	state.Request(localTrack, 6, true)
	res = takeObarArtResult(t, state)
	accepted, changed := state.Accept(res, 2, 6, true)
	if !accepted || !changed || state.Art() == nil {
		t.Fatalf("6x Accept = (accepted=%v, changed=%v, art=%v), want accepted cover", accepted, changed, state.Art())
	}
	state.mu.Lock()
	stillPending := state.pending
	state.mu.Unlock()
	if stillPending {
		t.Fatal("6x Accept left pending=true")
	}
}

func TestMediaArtStateDismissPreservesRemoteCacheForSynchronousReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0x30, G: 0x80, B: 0xc0, A: 0xff})
	pngData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int32
	loader := artwork.NewLoaderWithFetch(func(context.Context, string) ([]byte, error) {
		fetches.Add(1)
		return pngData, nil
	})
	state := newMediaArtState(loader)
	defer state.Release()
	track := mpris.NowPlaying{ArtURL: "https://i.scdn.co/image/abcdef123", TrackGeneration: 1}
	if !state.Request(track, 1, true) {
		t.Fatal("initial remote request reported unchanged")
	}
	comp := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp, track.TrackGeneration, 1, true); !accepted || !changed {
		t.Fatalf("initial Accept = accepted:%v changed:%v", accepted, changed)
	}
	if fetches.Load() != 1 {
		t.Fatalf("fetches = %d, want 1", fetches.Load())
	}
	state.Dismiss()
	if state.Art() != nil {
		t.Fatal("Dismiss kept displayed artwork")
	}
	state.Request(track, 1, true)
	result, ok := state.Take()
	if !ok {
		t.Fatal("reopen missed synchronous remote cache hit")
	}
	if accepted, changed := state.Accept(result, track.TrackGeneration, 1, true); !accepted || !changed {
		t.Fatalf("reopen Accept = accepted:%v changed:%v", accepted, changed)
	}
	if state.Art() == nil || state.Art().NRGBAAt(16, 16).B != 0xc0 {
		t.Fatalf("reopen artwork = %v, want blue", state.Art())
	}
	if fetches.Load() != 1 {
		t.Fatalf("reopen fetched again: fetches = %d", fetches.Load())
	}
}

func TestMediaArtStateDismissLocalKeyReleasesLoaderCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0xd0, G: 0x20, B: 0x20, A: 0xff})
	loader := artwork.NewLoader()
	state := newMediaArtState(loader)
	defer state.Release()
	uri := "file://" + path
	track := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 1}
	state.Request(track, 1, true)
	comp := takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp, 1, 1, true); !accepted || !changed {
		t.Fatalf("initial Accept = accepted:%v changed:%v", accepted, changed)
	}
	writeObarTestPNG(t, path, color.NRGBA{R: 0x20, G: 0x20, B: 0xd0, A: 0xff})
	state.Dismiss()
	delivered := make(chan *image.NRGBA, 1)
	loader.Request(uri, int(theme.MediaArtSize), func(_ string, cover *image.NRGBA, ok bool) {
		if ok {
			delivered <- cover
		} else {
			delivered <- nil
		}
	})
	select {
	case cover := <-delivered:
		if cover == nil || cover.NRGBAAt(16, 16).B != 0xd0 || cover.NRGBAAt(16, 16).R != 0x20 {
			t.Fatalf("reloaded local artwork = %v, want blue", cover)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for local artwork reload")
	}
}

func TestMediaArtStateDismissCancelsInFlightRemoteAndRejectsStale(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	loader := artwork.NewLoaderWithFetch(func(ctx context.Context, _ string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		return nil, ctx.Err()
	})
	state := newMediaArtState(loader)
	defer state.Release()
	track := mpris.NowPlaying{ArtURL: "https://i.scdn.co/image/inflight", TrackGeneration: 1}
	state.Request(track, 1, true)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight remote fetch to start")
	}
	state.mu.Lock()
	oldToken := state.token
	oldKey := state.key
	state.mu.Unlock()
	state.Dismiss()
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("Dismiss did not cancel in-flight remote fetch")
	}
	select {
	case <-state.Wake():
		t.Fatal("cancelled remote fetch woke with a completion")
	case <-time.After(30 * time.Millisecond):
	}
	if accepted, changed := state.Accept(mediaArtCompletion{token: oldToken, key: oldKey, ok: true}, 1, 1, true); accepted || changed {
		t.Fatal("stale completion accepted after Dismiss")
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.hasKey || state.pending || state.latest != nil {
		t.Fatalf("Dismiss left state key:%v pending:%v latest:%v", state.hasKey, state.pending, state.latest != nil)
	}
}

func TestMediaArtStateReleaseDiscardsRemoteCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0x30, G: 0x80, B: 0xc0, A: 0xff})
	pngData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int32
	block := make(chan struct{})
	loader := artwork.NewLoaderWithFetch(func(ctx context.Context, uri string) ([]byte, error) {
		if fetches.Add(1) > 1 {
			select {
			case <-block:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return pngData, nil
	})
	state := newMediaArtState(loader)
	track := mpris.NowPlaying{ArtURL: "https://i.scdn.co/image/release", TrackGeneration: 1}
	state.Request(track, 1, true)
	comp := takeObarArtResult(t, state)
	if accepted, _ := state.Accept(comp, 1, 1, true); !accepted {
		t.Fatal("initial remote Accept rejected")
	}
	state.Release()
	state.Request(track, 1, true)
	if result, ok := state.Take(); ok {
		t.Fatalf("Release preserved remote cache: %+v", result)
	}
	close(block)
	comp = takeObarArtResult(t, state)
	if accepted, changed := state.Accept(comp, 1, 1, true); !accepted || !changed {
		t.Fatalf("post-Release Accept = accepted:%v changed:%v", accepted, changed)
	}
	if fetches.Load() != 2 {
		t.Fatalf("fetches after Release = %d, want 2", fetches.Load())
	}
}

func TestMediaArtStateDismissDoesNotRetainLocalCacheAfterRemoteSwitch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0xe0, G: 0x20, B: 0x20, A: 0xff})
	uri := "file://" + path

	started := make(chan struct{})
	loader := artwork.NewLoaderWithFetch(func(ctx context.Context, _ string) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	state := newMediaArtState(loader)
	defer state.Release()

	localTrack := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 1}
	state.Request(localTrack, 1, true)
	comp := takeObarArtResult(t, state)
	if accepted, _ := state.Accept(comp, 1, 1, true); !accepted {
		t.Fatal("initial local Accept rejected")
	}

	// Switch to a remote track, then dismiss before the remote fetch completes.
	remoteTrack := mpris.NowPlaying{ArtURL: "https://i.scdn.co/image/pending", TrackGeneration: 2}
	state.Request(remoteTrack, 1, true)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for remote fetch to start")
	}
	state.Dismiss()

	// Overwrite the local file and query loader directly (bypassing
	// state.Request's own file:// Release) to prove Dismiss itself evicted the
	// old cached red image instead of retaining it.
	writeObarTestPNG(t, path, color.NRGBA{R: 0x20, G: 0x30, B: 0xd0, A: 0xff})
	reloaded := make(chan *image.NRGBA, 1)
	loader.Request(uri, artwork.NormalizeSize(int(theme.MediaArtSize), 1), func(_ string, cover *image.NRGBA, ok bool) {
		if ok {
			reloaded <- cover
		} else {
			reloaded <- nil
		}
	})
	select {
	case cover := <-reloaded:
		if cover == nil || cover.NRGBAAt(16, 16).B != 0xd0 || cover.NRGBAAt(16, 16).R != 0x20 {
			t.Fatalf("reloaded local cover after Dismiss = %v, want blue", cover)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for local cover reload after Dismiss")
	}
}
