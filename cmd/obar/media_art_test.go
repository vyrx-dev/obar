package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/mpris"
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

func awaitMediaArtCompletion(t *testing.T, ch <-chan mediaArtCompletion) mediaArtCompletion {
	t.Helper()
	select {
	case completion := <-ch:
		return completion
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for obar artwork completion")
		return mediaArtCompletion{}
	}
}

func TestMediaArtStateLocalReloadOnTrackGenerationChangeAndHiddenNoRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0xd0, G: 0x20, B: 0x20, A: 0xff})
	state := newMediaArtState(artwork.NewLoader())
	completions := make(chan mediaArtCompletion, 8)
	publish := func(c mediaArtCompletion) { completions <- c }
	uri := "file://" + path
	track1 := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 1}

	if !state.Request(track1, 1, true, publish) {
		t.Fatal("initial request reported unchanged")
	}
	comp1 := awaitMediaArtCompletion(t, completions)
	if !state.Accept(comp1, track1, 1, true) || state.Art() == nil {
		t.Fatal("initial artwork completion rejected")
	}
	if got := state.Art().NRGBAAt(16, 16); got.R != 0xd0 {
		t.Fatalf("initial artwork colour = %+v, want red", got)
	}

	// Same track generation/scale/URL keeps the existing request.
	if state.Request(track1, 1, true, publish) {
		t.Fatal("unchanged request re-issued artwork load")
	}
	select {
	case extra := <-completions:
		t.Fatalf("unchanged request produced completion %+v", extra)
	default:
	}

	// MPD-style overwritten temp file at the same URL must reload on the next
	// track generation.
	writeObarTestPNG(t, path, color.NRGBA{R: 0x20, G: 0x20, B: 0xd0, A: 0xff})
	track2 := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 2}
	if !state.Request(track2, 1, true, publish) {
		t.Fatal("track generation change did not reload local artwork")
	}
	comp2 := awaitMediaArtCompletion(t, completions)
	if !state.Accept(comp2, track2, 1, true) || state.Art() == nil {
		t.Fatal("reloaded local artwork rejected")
	}
	if got := state.Art().NRGBAAt(16, 16); got.B != 0xd0 || got.R != 0x20 {
		t.Fatalf("reloaded artwork colour = %+v, want blue", got)
	}

	// Hidden card visibility starts no new request and preserves current art.
	hiddenTrack := mpris.NowPlaying{ArtURL: uri, TrackGeneration: 3}
	if state.Request(hiddenTrack, 1, false, publish) {
		t.Fatal("hidden request started artwork work")
	}
	if state.Art() == nil {
		t.Fatal("hidden request dropped retained artwork")
	}
	select {
	case extra := <-completions:
		t.Fatalf("hidden request produced completion %+v", extra)
	default:
	}
}

func TestMediaArtStateCompletionGatingByGenerationScaleSessionAndVisibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	writeObarTestPNG(t, path, color.NRGBA{R: 0xc0, G: 0x40, B: 0x40, A: 0xff})
	state := newMediaArtState(artwork.NewLoader())
	completions := make(chan mediaArtCompletion, 8)
	publish := func(c mediaArtCompletion) { completions <- c }
	track1 := mpris.NowPlaying{ArtURL: "file://" + path, TrackGeneration: 1}

	if !state.Request(track1, 1, true, publish) {
		t.Fatal("scale-1 request not issued")
	}
	comp1 := awaitMediaArtCompletion(t, completions)
	// Scale changes before comp1 is accepted: old completion must be rejected
	// and a new physical-size request generated.
	if !state.Request(track1, 2, true, publish) {
		t.Fatal("scale change did not issue a new request")
	}
	if state.Accept(comp1, track1, 2, true) {
		t.Fatal("old-scale completion accepted after scale change")
	}
	if state.Accept(comp1, track1, 1, true) {
		t.Fatal("old-scale completion accepted with stale scale argument")
	}
	comp2 := awaitMediaArtCompletion(t, completions)
	if !state.Accept(comp2, track1, 2, true) || state.Art() == nil {
		t.Fatal("current-scale completion rejected")
	}

	// Card teardown/reopen creates a new session generation: a completion
	// from the old session must never install after reopening.
	state.Release()
	if state.Art() != nil {
		t.Fatal("Release kept artwork")
	}
	if !state.Request(track1, 2, true, publish) {
		t.Fatal("reopen request not issued")
	}
	if state.Accept(comp2, track1, 2, true) {
		t.Fatal("pre-close completion accepted in reopened session")
	}
	comp3 := awaitMediaArtCompletion(t, completions)
	if !state.Accept(comp3, track1, 2, true) {
		t.Fatal("reopened completion rejected")
	}

	// Track generation change rejects completion validated against the old
	// track, hidden acceptance, or wrong scale.
	track2 := mpris.NowPlaying{ArtURL: "file://" + path, TrackGeneration: 2}
	if !state.Request(track2, 2, true, publish) {
		t.Fatal("track 2 request not issued")
	}
	comp4 := awaitMediaArtCompletion(t, completions)
	if state.Accept(comp4, track1, 2, true) {
		t.Fatal("track-2 completion accepted for track 1")
	}
	if state.Accept(comp4, track2, 2, false) {
		t.Fatal("completion accepted while card hidden")
	}
	if state.Accept(comp4, track2, 1, true) {
		t.Fatal("completion accepted at wrong output scale")
	}
	if !state.Accept(comp4, track2, 2, true) {
		t.Fatal("valid track-2 completion rejected")
	}
}
