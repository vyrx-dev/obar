package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

func writeTestPNG(t testing.TB, path string, side int, fill color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func testDataPNG(t testing.TB, side int, fill color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func waitCoordinatorResult(t *testing.T, coordinator *mediaArtCoordinator, timeout time.Duration) {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	select {
	case <-coordinator.Wake():
	case <-deadline.C:
		t.Fatal("timed out waiting for prepared artwork")
	}
}

func testIslandArtKey(generation uint64, uri string, scale int32) artwork.RequestKey {
	return artwork.NewRequestKey(generation, uri, int(theme.IslandMediaArtSize), int(scale))
}

func TestMediaArtCoordinatorLocalFileDataRoundedMaskAndDimensions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cover.png")
	writeTestPNG(t, path, 128, color.NRGBA{R: 0xd4, G: 0x90, B: 0x60, A: 0xff})
	uri := "file://" + path

	coordinator := newMediaArtCoordinator(1)
	defer coordinator.Close()
	if !coordinator.Sync(1, uri, true) {
		t.Fatal("first key did not report a clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	art, accepted, ok := coordinator.Accept(1)
	if !accepted || !ok || art == nil || art.Large == nil || art.Small == nil {
		t.Fatalf("Accept = (%v, %v, %v), want prepared artwork", art, accepted, ok)
	}
	largeSide := int(theme.IslandMediaArtSize)
	smallSide := int(theme.IslandCompactArtSize)
	if art.Large.Bounds().Dx() != largeSide || art.Large.Bounds().Dy() != largeSide ||
		art.Large.Stride != largeSide*4 {
		t.Fatalf("large view bounds=%v stride=%d, want %dx%d tightly packed", art.Large.Bounds(), art.Large.Stride, largeSide, largeSide)
	}
	if art.Small.Bounds().Dx() != smallSide || art.Small.Bounds().Dy() != smallSide ||
		art.Small.Stride != smallSide*4 {
		t.Fatalf("small view bounds=%v stride=%d, want %dx%d tightly packed", art.Small.Bounds(), art.Small.Stride, smallSide, smallSide)
	}
	for name, view := range map[string]*image.NRGBA{"large": art.Large, "small": art.Small} {
		side := view.Bounds().Dx()
		if alpha := view.Pix[3]; alpha != 0 {
			t.Fatalf("%s corner alpha = %d, want 0", name, alpha)
		}
		center := ((side/2)*view.Stride + (side/2)*4) + 3
		if view.Pix[center] != 0xff {
			t.Fatalf("%s centre alpha = %d, want 255", name, view.Pix[center])
		}
		midEdge := ((side/2)*view.Stride + 0*4) + 3
		if view.Pix[midEdge] != 0xff {
			t.Fatalf("%s left edge midpoint alpha = %d, want 255", name, view.Pix[midEdge])
		}
		if view.Pix[0] != 0xd4 || view.Pix[1] != 0x90 || view.Pix[2] != 0x60 {
			t.Fatalf("%s RGB = %v, want source colour", name, view.Pix[:3])
		}
	}

	// Retaining the current key across pause/collapse keeps the completed cover
	// without scheduling a second decode; revealing republishes it for reinstall.
	if coordinator.Sync(1, uri, false) {
		t.Fatal("visibility loss changed the key and cleared artwork")
	}
	coordinator.mu.Lock()
	if coordinator.current != art || coordinator.latest != nil {
		coordinator.mu.Unlock()
		t.Fatal("visibility loss dropped completed art or published while hidden")
	}
	coordinator.mu.Unlock()
	if coordinator.Sync(1, uri, true) {
		t.Fatal("visibility restore reported a key clear")
	}
	waitCoordinatorResult(t, coordinator, time.Second)
	reinstalled, accepted, ok := coordinator.Accept(1)
	if !accepted || !ok || reinstalled != art {
		t.Fatalf("reveal republish = (%p, %v, %v), want same art %p", reinstalled, accepted, ok, art)
	}

	// Data URI success with a different colour and generation.
	dataURI := testDataPNG(t, 64, color.NRGBA{R: 0x20, G: 0x90, B: 0xd4, A: 0xff})
	if !coordinator.Sync(2, dataURI, true) {
		t.Fatal("data URI key change did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	art2, accepted, ok := coordinator.Accept(2)
	if !accepted || !ok || art2 == nil || art2.Large == nil {
		t.Fatalf("data URI Accept = %v/%v/%v", art2, accepted, ok)
	}
	center := ((largeSide / 2) * art2.Large.Stride) + (largeSide/2)*4
	if art2.Large.Pix[center] != 0x20 || art2.Large.Pix[center+2] != 0xd4 {
		t.Fatalf("data URI artwork colour = %v, want source RGB", art2.Large.Pix[center:center+3])
	}
}

func TestMediaArtCoordinatorRejectsInvalidURIsAndTerminalFailure(t *testing.T) {
	for _, uri := range []string{
		"http://example.com/cover.jpg",
		"https://localhost/cover.jpg",
		"https://example.com:8443/cover.jpg",
		"file://remotehost/cover.png",
		"ftp://host/cover.png",
		"data:" + strings.Repeat("a", 3<<20),
		"file://" + strings.Repeat("a", 9<<10),
	} {
		if _, ok := artwork.NormalizeURI(uri); ok {
			t.Fatalf("NormalizeURI accepted %q", uri)
		}
	}
	if _, ok := artwork.NormalizeURI("data:image/png;base64,AAAA"); !ok {
		t.Fatal("NormalizeURI rejected data URI")
	}
	if _, ok := artwork.NormalizeURI("file:///tmp/a.png"); !ok {
		t.Fatal("NormalizeURI rejected file URI")
	}
	if _, ok := artwork.NormalizeURI("file://localhost/tmp/a.png"); !ok {
		t.Fatal("NormalizeURI rejected localhost file URI")
	}
	if got, ok := artwork.NormalizeURI("https://open.spotify.com/image/ab67616d00001e02d56e829cb8db19f77b1c79d1"); !ok ||
		got != "https://i.scdn.co/image/ab67616d00001e02d56e829cb8db19f77b1c79d1" {
		t.Fatalf("Spotify rewrite = %q ok=%v", got, ok)
	}

	coordinator := newMediaArtCoordinator(2)
	defer coordinator.Close()
	badURI := "http://example.com/cover.jpg"
	if !coordinator.Sync(5, badURI, true) {
		t.Fatal("unsupported URI key did not clear")
	}
	select {
	case <-coordinator.Wake():
		t.Fatal("unsupported remote URI produced a loader result")
	case <-time.After(30 * time.Millisecond):
	}
	coordinator.mu.Lock()
	if !coordinator.failed || coordinator.pending || coordinator.current != nil ||
		!coordinator.retryAt.IsZero() || coordinator.key.URI != "" {
		coordinator.mu.Unlock()
		t.Fatalf("unsupported URI state = failed:%v pending:%v current:%v retryAt:%v key:%+v",
			coordinator.failed, coordinator.pending, coordinator.current, coordinator.retryAt, coordinator.key)
	}
	token := coordinator.token
	coordinator.mu.Unlock()
	// Terminal local failure is not retried on every visible refresh.
	if coordinator.Sync(5, badURI, true) {
		t.Fatal("failed current key was cleared on retry")
	}
	coordinator.mu.Lock()
	after := coordinator.token
	coordinator.mu.Unlock()
	if after != token {
		t.Fatalf("terminal failure retried: token %d -> %d", token, after)
	}

	// A key change retries and succeeds with a local file.
	dir := t.TempDir()
	path := filepath.Join(dir, "ok.png")
	writeTestPNG(t, path, 64, color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff})
	uri := "file://" + path
	if !coordinator.Sync(6, uri, true) {
		t.Fatal("new key after failure did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	if art, accepted, ok := coordinator.Accept(6); !accepted || !ok || art == nil {
		t.Fatalf("recovered Accept = %v/%v/%v", art, accepted, ok)
	}

	// Missing local file is a terminal failure too.
	missing := "file://" + filepath.Join(dir, "missing.png")
	if !coordinator.Sync(7, missing, true) {
		t.Fatal("missing file key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	if art, accepted, ok := coordinator.Accept(7); !accepted || ok || art != nil {
		t.Fatalf("missing file Accept = (%v, %v, %v), want accepted failure", art, accepted, ok)
	}
}

func TestMediaArtCoordinatorRapidReplacementStaleCompletionAndShutdown(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.png")
	secondPath := filepath.Join(dir, "second.png")
	writeTestPNG(t, firstPath, 256, color.NRGBA{R: 0xd4, G: 0x20, B: 0x20, A: 0xff})
	writeTestPNG(t, secondPath, 256, color.NRGBA{R: 0x20, G: 0x20, B: 0xd4, A: 0xff})
	firstURI := "file://" + firstPath
	secondURI := "file://" + secondPath

	coordinator := newMediaArtCoordinator(1)
	if !coordinator.Sync(1, firstURI, true) {
		t.Fatal("first rapid key did not clear")
	}
	if !coordinator.Sync(2, secondURI, true) {
		t.Fatal("second rapid key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	if _, accepted, _ := coordinator.Accept(1); accepted {
		t.Fatal("stale track generation accepted")
	}
	art, accepted, ok := coordinator.Accept(2)
	if !accepted {
		waitCoordinatorResult(t, coordinator, 2*time.Second)
		art, accepted, ok = coordinator.Accept(2)
	}
	if !accepted || !ok || art == nil || art.Large == nil {
		t.Fatalf("latest rapid artwork = (%v, %v, %v)", art, accepted, ok)
	}
	center := ((int(theme.IslandMediaArtSize) / 2) * art.Large.Stride) + (int(theme.IslandMediaArtSize)/2)*4
	if art.Large.Pix[center+2] <= art.Large.Pix[center] {
		t.Fatalf("latest artwork colour = %v, want blue-dominant second image", art.Large.Pix[center:center+3])
	}

	// A completed generation A cover is reused through A→B→A without a new
	// decode while the token stays monotonic.
	coordinator.mu.Lock()
	tokenBefore := coordinator.token
	coordinator.mu.Unlock()
	if !coordinator.Sync(3, firstURI, true) {
		t.Fatal("third key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	coordinator.mu.Lock()
	tokenAfter := coordinator.token
	coordinator.mu.Unlock()
	if tokenAfter <= tokenBefore {
		t.Fatalf("A→B→A token did not advance: %d -> %d", tokenBefore, tokenAfter)
	}
	if _, accepted, _ := coordinator.Accept(3); !accepted {
		t.Fatal("third key result rejected")
	}

	// A completion after Reset is discarded.
	if !coordinator.Sync(4, secondURI, true) {
		t.Fatal("pre-reset key did not clear")
	}
	coordinator.Reset()
	if _, accepted, _ := coordinator.Accept(4); accepted {
		t.Fatal("result accepted after Reset")
	}
	select {
	case <-coordinator.Wake():
		if _, accepted, _ := coordinator.Accept(4); accepted {
			t.Fatal("stale completion accepted after Reset")
		}
	case <-time.After(50 * time.Millisecond):
	}

	// Shutdown invalidates requests and rejects later Sync/Accept calls.
	if !coordinator.Sync(5, firstURI, true) {
		t.Fatal("pre-shutdown key did not clear")
	}
	coordinator.Close()
	if coordinator.Sync(6, secondURI, true) {
		t.Fatal("Sync after Close reported a clear")
	}
	if _, accepted, _ := coordinator.Accept(5); accepted {
		t.Fatal("Accept after Close accepted a result")
	}
	select {
	case <-coordinator.Wake():
		if _, accepted, _ := coordinator.Accept(5); accepted {
			t.Fatal("stale result accepted after Close")
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func BenchmarkMediaArtCoordinatorLargeSourceRecovery(b *testing.B) {
	path := filepath.Join(b.TempDir(), "large.png")
	writeTestPNG(b, path, 2048, color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff})
	uri := "file://" + path
	b.ReportAllocs()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		coordinator := newMediaArtCoordinator(2)
		coordinator.Sync(uint64(iteration+1), uri, true)
		select {
		case <-coordinator.Wake():
		case <-time.After(5 * time.Second):
			b.Fatal("large source artwork did not complete")
		}
		coordinator.Accept(uint64(iteration + 1))
		coordinator.Close()
	}
}

func TestPrepareArtworkAllocatesTightlyPackedSharedViewsAtAllScales(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		side := int(theme.IslandMediaArtSize * scale)
		source := image.NewNRGBA(image.Rect(0, 0, side, side))
		for i := 0; i < len(source.Pix); i += 4 {
			source.Pix[i] = 0xaa
			source.Pix[i+1] = 0xbb
			source.Pix[i+2] = 0xcc
			source.Pix[i+3] = 0xff
		}
		art, ok := prepareArtwork(source, scale)
		if !ok || art == nil || art.Large == nil || art.Small == nil {
			t.Fatalf("scale %d prepareArtwork failed", scale)
		}
		wantLarge := int(theme.IslandMediaArtSize * scale)
		wantSmall := int(theme.IslandCompactArtSize * scale)
		if art.Large.Stride != wantLarge*4 || art.Small.Stride != wantSmall*4 {
			t.Fatalf("scale %d strides = %d/%d", scale, art.Large.Stride, art.Small.Stride)
		}
		if len(art.Large.Pix) != wantLarge*wantLarge*4 || len(art.Small.Pix) != wantSmall*wantSmall*4 {
			t.Fatalf("scale %d view sizes wrong: %d/%d", scale, len(art.Large.Pix), len(art.Small.Pix))
		}
		if cap(art.Large.Pix) < len(art.Large.Pix)+len(art.Small.Pix) {
			t.Fatalf("scale %d views do not share one backing allocation", scale)
		}
		backing := art.Large.Pix[:len(art.Large.Pix)+len(art.Small.Pix)]
		if &backing[len(art.Large.Pix)] != &art.Small.Pix[0] {
			t.Fatalf("scale %d small view is not tightly adjacent in shared backing", scale)
		}
		if art.Large.Pix[3] != 0 {
			t.Fatalf("scale %d large corner alpha = %d, want 0", scale, art.Large.Pix[3])
		}
		if art.Small.Pix[3] != 0 {
			t.Fatalf("scale %d small corner alpha = %d, want 0", scale, art.Small.Pix[3])
		}
		if alpha := art.Large.Pix[((wantLarge/2)*art.Large.Stride+(wantLarge/2)*4)+3]; alpha != 0xff {
			t.Fatalf("scale %d large center alpha = %d, want 255", scale, alpha)
		}
	}
}

func TestMediaArtCoordinatorBoundsOversizedURIAndClearsStateOnClose(t *testing.T) {
	coordinator := newMediaArtCoordinator(1)
	oversized := "file://" + strings.Repeat("a", 3<<20)
	if !coordinator.Sync(1, oversized, true) {
		t.Fatal("oversized URI key change did not clear")
	}
	coordinator.mu.Lock()
	if coordinator.key.URI != "" {
		coordinator.mu.Unlock()
		t.Fatalf("oversized URI retained in key (len=%d)", len(coordinator.key.URI))
	}
	if !coordinator.hasKey || !coordinator.failed || coordinator.pending || coordinator.latest != nil {
		coordinator.mu.Unlock()
		t.Fatalf("oversized URI state hasKey=%v failed=%v pending=%v", coordinator.hasKey, coordinator.failed, coordinator.pending)
	}
	coordinator.mu.Unlock()
	select {
	case <-coordinator.Wake():
		t.Fatal("oversized URI started a loader result")
	case <-time.After(30 * time.Millisecond):
	}

	uri := testDataPNG(t, 32, color.NRGBA{R: 0x40, G: 0xa0, B: 0x60, A: 0xff})
	if !coordinator.Sync(2, uri, true) {
		t.Fatal("valid key change did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	coordinator.mu.Lock()
	if coordinator.latest == nil {
		coordinator.mu.Unlock()
		t.Fatal("expected a queued result before Close")
	}
	coordinator.mu.Unlock()

	coordinator.Close()
	coordinator.mu.Lock()
	if !coordinator.closed || coordinator.hasKey || coordinator.key != (artwork.RequestKey{}) ||
		coordinator.latest != nil || coordinator.pending || coordinator.failed || coordinator.current != nil {
		coordinator.mu.Unlock()
		t.Fatalf("Close left coordinator state: closed=%v hasKey=%v key=%+v latest=%+v pending=%v failed=%v current=%v",
			coordinator.closed, coordinator.hasKey, coordinator.key, coordinator.latest,
			coordinator.pending, coordinator.failed, coordinator.current)
	}
	coordinator.mu.Unlock()
	if _, accepted, _ := coordinator.Accept(2); accepted {
		t.Fatal("Accept returned a result after Close")
	}
}

func TestSyncMediaArtworkLoadsOnVisibilityTransitions(t *testing.T) {
	t.Run("paused at clock then expand card", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		track := mpris.NowPlaying{
			Title: "Paused", Paused: true, TrackGeneration: 21,
			ArtURL: testDataPNG(t, 32, color.NRGBA{R: 0xd0, G: 0x60, B: 0x20, A: 0xff}),
		}
		now := time.Now()
		var applied []*island.Artwork
		apply := func(art *island.Artwork, _ time.Time) bool {
			applied = append(applied, art)
			return true
		}
		syncMediaArtwork(coordinator, track, true, island.MediaView{}, now, apply)
		if len(applied) != 1 || applied[0] != nil {
			t.Fatalf("clock transition apply = %+v, want one nil clear", applied)
		}
		select {
		case <-coordinator.Wake():
			t.Fatal("paused-at-clock transition started an artwork decode")
		case <-time.After(30 * time.Millisecond):
		}

		syncMediaArtwork(coordinator, track, true, island.MediaView{Card: true}, now.Add(time.Second), apply)
		waitCoordinatorResult(t, coordinator, 2*time.Second)
		art, accepted, ok := coordinator.Accept(21)
		if !accepted || !ok || art == nil {
			t.Fatalf("expanded card Accept = (%v, %v, %v), want prepared artwork", art, accepted, ok)
		}
	})

	t.Run("track change under OSD then restore media", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		first := mpris.NowPlaying{
			Title: "First", Playing: true, TrackGeneration: 30,
			ArtURL: testDataPNG(t, 32, color.NRGBA{R: 0xd0, G: 0x20, B: 0x20, A: 0xff}),
		}
		second := mpris.NowPlaying{
			Title: "Second", Playing: true, TrackGeneration: 31,
			ArtURL: testDataPNG(t, 32, color.NRGBA{R: 0x20, G: 0x20, B: 0xd0, A: 0xff}),
		}
		now := time.Now()
		var applied []*island.Artwork
		apply := func(art *island.Artwork, _ time.Time) bool {
			applied = append(applied, art)
			return true
		}
		syncMediaArtwork(coordinator, first, true, island.MediaView{Card: true}, now, apply)
		waitCoordinatorResult(t, coordinator, 2*time.Second)
		if art, accepted, ok := coordinator.Accept(30); !accepted || !ok || art == nil {
			t.Fatalf("first track Accept = (%v, %v, %v)", art, accepted, ok)
		}

		syncMediaArtwork(coordinator, second, true, island.MediaView{}, now.Add(time.Second), apply)
		if len(applied) != 2 || applied[1] != nil {
			t.Fatalf("covered track change apply = %+v, want nil clear", applied)
		}
		select {
		case <-coordinator.Wake():
			t.Fatal("covered track change started an artwork decode")
		case <-time.After(30 * time.Millisecond):
		}

		syncMediaArtwork(coordinator, second, true, island.MediaView{Card: true}, now.Add(2*time.Second), apply)
		waitCoordinatorResult(t, coordinator, 2*time.Second)
		art, accepted, ok := coordinator.Accept(31)
		if !accepted || !ok || art == nil {
			t.Fatalf("restored track Accept = (%v, %v, %v), want prepared artwork", art, accepted, ok)
		}
	})
}

func TestMediaArtCoordinatorSameRemoteURITrackReusesPreparedCover(t *testing.T) {
	makePrepared := func() *island.Artwork {
		source := image.NewNRGBA(image.Rect(0, 0, 52, 52))
		for i := range source.Pix {
			source.Pix[i] = 0xff
		}
		prepared, ok := prepareArtwork(source, 1)
		if !ok {
			t.Fatal("prepareArtwork failed")
		}
		return prepared
	}
	uri := "https://i.scdn.co/image/abcdef123"

	t.Run("completed current cover", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		prepared := makePrepared()
		coordinator.mu.Lock()
		coordinator.key = testIslandArtKey(1, uri, 1)
		coordinator.hasKey = true
		coordinator.visible = true
		coordinator.token = 7
		coordinator.current = prepared
		coordinator.mu.Unlock()

		if !coordinator.Sync(2, uri, true) {
			t.Fatal("track generation change did not report clear for rebinding")
		}
		waitCoordinatorResult(t, coordinator, time.Second)
		art, accepted, ok := coordinator.Accept(2)
		if !accepted || !ok || art != prepared {
			t.Fatalf("Accept reused art = (%v, %v, %v), want same prepared art", art, accepted, ok)
		}
		coordinator.mu.Lock()
		key := coordinator.key
		pending := coordinator.pending
		current := coordinator.current
		coordinator.mu.Unlock()
		if key.TrackGeneration != 2 || key.URI != uri || pending || current != prepared {
			t.Fatalf("after reuse key=%+v pending=%v current=%v", key, pending, current)
		}
	})

	t.Run("queued valid result", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		prepared := makePrepared()
		coordinator.mu.Lock()
		coordinator.key = testIslandArtKey(1, uri, 1)
		coordinator.hasKey = true
		coordinator.visible = true
		coordinator.token = 3
		coordinator.latest = &mediaArtResult{token: 3, key: coordinator.key, artwork: prepared, ok: true}
		coordinator.mu.Unlock()

		if !coordinator.Sync(2, uri, true) {
			t.Fatal("queued result reuse did not report clear")
		}
		waitCoordinatorResult(t, coordinator, time.Second)
		art, accepted, ok := coordinator.Accept(2)
		if !accepted || !ok || art != prepared {
			t.Fatalf("queued reuse Accept = (%v, %v, %v), want same art", art, accepted, ok)
		}
	})
}

func TestMediaArtCoordinatorHiddenCancelsRebindAndRepublishesRetainedCover(t *testing.T) {
	uri := "https://i.scdn.co/image/abcdef123"
	makePrepared := func() *island.Artwork {
		source := image.NewNRGBA(image.Rect(0, 0, 52, 52))
		for i := range source.Pix {
			source.Pix[i] = 0xff
		}
		prepared, ok := prepareArtwork(source, 1)
		if !ok {
			t.Fatal("prepareArtwork failed")
		}
		return prepared
	}

	t.Run("hidden oversized/change cancels pending instead of rebinding", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		oldKey := testIslandArtKey(1, uri, 1)
		coordinator.mu.Lock()
		coordinator.key = oldKey
		coordinator.hasKey = true
		coordinator.visible = true
		coordinator.pending = true
		coordinator.token = 9
		coordinator.mu.Unlock()

		if !coordinator.Sync(2, uri, false) {
			t.Fatal("hidden track change did not report key clear")
		}
		coordinator.mu.Lock()
		pending := coordinator.pending
		token := coordinator.token
		latest := coordinator.latest
		coordinator.mu.Unlock()
		if pending {
			t.Fatal("hidden in-flight same-remote change left pending")
		}
		if token <= 9 {
			t.Fatalf("hidden cancel did not invalidate request token: %d", token)
		}
		if latest != nil {
			t.Fatalf("hidden key change published result %+v", latest)
		}
		select {
		case <-coordinator.Wake():
			t.Fatal("hidden in-flight track change woke the main loop")
		case <-time.After(30 * time.Millisecond):
		}
		coordinator.publishResult(9, oldKey, makePrepared(), true)
		coordinator.mu.Lock()
		late := coordinator.latest
		coordinator.mu.Unlock()
		if late != nil {
			t.Fatalf("late completion accepted after hidden cancel: %+v", late)
		}
	})

	t.Run("visibility loss moves queued completion to retained cover and drops stale results", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		key := testIslandArtKey(5, uri, 1)
		prepared := makePrepared()
		coordinator.mu.Lock()
		coordinator.key = key
		coordinator.hasKey = true
		coordinator.visible = true
		coordinator.pending = true
		coordinator.token = 14
		coordinator.latest = &mediaArtResult{token: 14, key: key, artwork: prepared, ok: true}
		coordinator.mu.Unlock()

		if coordinator.Sync(5, uri, false) {
			t.Fatal("same-key visibility loss reported key clear")
		}
		coordinator.mu.Lock()
		pending := coordinator.pending
		token := coordinator.token
		latest := coordinator.latest
		current := coordinator.current
		coordinator.mu.Unlock()
		if pending || latest != nil {
			t.Fatalf("visibility loss left pending=%v latest=%+v", pending, latest)
		}
		if token <= 14 {
			t.Fatalf("visibility loss did not invalidate pending token: %d", token)
		}
		if current != prepared {
			t.Fatalf("visibility loss retained current=%v, want completed prepared cover", current)
		}
		select {
		case <-coordinator.Wake():
			t.Fatal("visibility loss woke main loop with a late completion")
		case <-time.After(30 * time.Millisecond):
		}
		coordinator.publishResult(14, key, nil, false)
		coordinator.mu.Lock()
		late := coordinator.latest
		coordinator.mu.Unlock()
		if late != nil {
			t.Fatalf("stale failure accepted after hidden cancel: %+v", late)
		}

		if coordinator.Sync(5, uri, true) {
			t.Fatal("visible restore reported key clear")
		}
		waitCoordinatorResult(t, coordinator, time.Second)
		art, accepted, ok := coordinator.Accept(5)
		if !accepted || !ok || art != prepared {
			t.Fatalf("Accept after restore = (%v, %v, %v), want retained prepared cover", art, accepted, ok)
		}
	})

	t.Run("hidden same-remote completed cover retained without wake", func(t *testing.T) {
		coordinator := newMediaArtCoordinator(1)
		defer coordinator.Close()
		prepared := makePrepared()
		coordinator.mu.Lock()
		coordinator.key = testIslandArtKey(10, uri, 1)
		coordinator.hasKey = true
		coordinator.visible = true
		coordinator.token = 20
		coordinator.current = prepared
		coordinator.mu.Unlock()

		if !coordinator.Sync(11, uri, false) {
			t.Fatal("hidden same-remote new generation did not report key change")
		}
		if !coordinator.Sync(12, uri, false) {
			t.Fatal("second consecutive hidden same-remote generation did not report key change")
		}
		coordinator.mu.Lock()
		current := coordinator.current
		latest := coordinator.latest
		coordinator.mu.Unlock()
		if current != prepared || latest != nil {
			t.Fatalf("hidden reuse state current=%v latest=%+v", current, latest)
		}
		select {
		case <-coordinator.Wake():
			t.Fatal("hidden same-remote track change woke main loop")
		case <-time.After(30 * time.Millisecond):
		}
		if coordinator.Sync(12, uri, true) {
			t.Fatal("visible restore reported key clear")
		}
		waitCoordinatorResult(t, coordinator, time.Second)
		art, accepted, ok := coordinator.Accept(12)
		if !accepted || !ok || art != prepared {
			t.Fatalf("Accept = (%v, %v, %v), want retained cover", art, accepted, ok)
		}
	})
}

func TestMediaArtCoordinatorRemoteCooldownWaitsThenRetriesOnVisibleRefresh(t *testing.T) {
	coordinator := newMediaArtCoordinator(1)
	defer coordinator.Close()
	uri := "https://203.0.113.1/blocked.png"
	if !coordinator.Sync(1, uri, true) {
		t.Fatal("blocked remote key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	if _, accepted, ok := coordinator.Accept(1); !accepted || ok {
		t.Fatalf("blocked remote Accept accepted=%v ok=%v, want accepted failure", accepted, ok)
	}
	coordinator.mu.Lock()
	retryAt := coordinator.retryAt
	failed := coordinator.failed
	coordinator.mu.Unlock()
	if !failed || retryAt.IsZero() {
		t.Fatalf("blocked remote failure = failed:%v retryAt:%v, want cooldown deadline", failed, retryAt)
	}
	// Same-key visible refresh before the deadline does not re-request.
	if coordinator.Sync(1, uri, true) {
		t.Fatal("premature retry reported key change")
	}
	select {
	case <-coordinator.Wake():
		t.Fatal("premature retry woke main loop")
	case <-time.After(30 * time.Millisecond):
	}
	// Once the recorded retry deadline has passed, the next visible refresh
	// starts one new request with a fresh token.
	coordinator.mu.Lock()
	before := coordinator.token
	coordinator.retryAt = time.Now().Add(-time.Second)
	coordinator.mu.Unlock()
	if coordinator.Sync(1, uri, true) {
		t.Fatal("retry reported key change")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	coordinator.mu.Lock()
	after := coordinator.token
	coordinator.mu.Unlock()
	if after <= before {
		t.Fatalf("cooldown retry token = %d, want > %d", after, before)
	}
	if _, accepted, ok := coordinator.Accept(1); !accepted || ok {
		t.Fatalf("cooldown retry Accept = accepted:%v ok:%v, want accepted failure", accepted, ok)
	}
	// A remote failure accepted after its loader cooldown already expired
	// records a zero retryAt and must still be eligible on the next refresh.
	coordinator.mu.Lock()
	beforeZero := coordinator.token
	coordinator.retryAt = time.Time{}
	coordinator.mu.Unlock()
	if coordinator.Sync(1, uri, true) {
		t.Fatal("zero retryAt retry reported key change")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	coordinator.mu.Lock()
	afterZero := coordinator.token
	coordinator.mu.Unlock()
	if afterZero <= beforeZero {
		t.Fatalf("remote zero retryAt did not retry: token %d <= %d", afterZero, beforeZero)
	}
	if _, accepted, ok := coordinator.Accept(1); !accepted || ok {
		t.Fatalf("zero retryAt Accept = accepted:%v ok:%v, want accepted failure", accepted, ok)
	}
}

func TestMediaArtCoordinatorReusedLocalPathReloadsAndDataCacheHitIsSynchronous(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reused.png")
	writeTestPNG(t, path, 64, color.NRGBA{R: 0xd0, G: 0x20, B: 0x20, A: 0xff})
	uri := "file://" + path
	coordinator := newMediaArtCoordinator(1)
	defer coordinator.Close()

	if !coordinator.Sync(1, uri, true) {
		t.Fatal("first local key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	art1, accepted, ok := coordinator.Accept(1)
	if !accepted || !ok || art1 == nil {
		t.Fatalf("first local Accept = (%v, %v, %v)", art1, accepted, ok)
	}
	center := ((int(theme.IslandMediaArtSize) / 2) * art1.Large.Stride) + (int(theme.IslandMediaArtSize)/2)*4
	if art1.Large.Pix[center] != 0xd0 || art1.Large.Pix[center+2] != 0x20 {
		t.Fatalf("first local colour = %v, want red", art1.Large.Pix[center:center+3])
	}

	// Overwrite the same local path at a new track generation: the loader
	// cache must be released so the reload sees the new blue pixels.
	writeTestPNG(t, path, 64, color.NRGBA{R: 0x20, G: 0x20, B: 0xd0, A: 0xff})
	if !coordinator.Sync(2, uri, true) {
		t.Fatal("reused local path did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	art2, accepted, ok := coordinator.Accept(2)
	if !accepted || !ok || art2 == nil {
		t.Fatalf("reused local Accept = (%v, %v, %v)", art2, accepted, ok)
	}
	center = ((int(theme.IslandMediaArtSize) / 2) * art2.Large.Stride) + (int(theme.IslandMediaArtSize)/2)*4
	if art2.Large.Pix[center] != 0x20 || art2.Large.Pix[center+2] != 0xd0 {
		t.Fatalf("reused local colour = %v, want blue", art2.Large.Pix[center:center+3])
	}

	// Data URI cache hits complete synchronously from Loader.Request; the
	// coordinator must publish them without deadlocking on its own lock.
	dataURI := testDataPNG(t, 32, color.NRGBA{R: 0x30, G: 0xb0, B: 0x40, A: 0xff})
	if !coordinator.Sync(3, dataURI, true) {
		t.Fatal("first data key did not clear")
	}
	waitCoordinatorResult(t, coordinator, 2*time.Second)
	if _, accepted, ok := coordinator.Accept(3); !accepted || !ok {
		t.Fatal("first data result rejected")
	}
	if !coordinator.Sync(4, dataURI, true) {
		t.Fatal("second data-generation key did not clear")
	}
	coordinator.mu.Lock()
	publishedSynchronously := coordinator.latest != nil
	coordinator.mu.Unlock()
	if !publishedSynchronously {
		t.Fatal("data URI cache hit did not publish synchronously")
	}
	art4, accepted, ok := coordinator.Accept(4)
	if !accepted || !ok || art4 == nil {
		t.Fatalf("synchronous data cache hit Accept = (%v, %v, %v)", art4, accepted, ok)
	}
}
