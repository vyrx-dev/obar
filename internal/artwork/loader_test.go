package artwork

import (
	"context"
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type loaderClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *loaderClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *loaderClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type loaderDelivery struct {
	uri   string
	cover *image.NRGBA
	ok    bool
}

func awaitDelivery(t *testing.T, deliveries <-chan loaderDelivery) loaderDelivery {
	t.Helper()
	select {
	case d := <-deliveries:
		return d
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for loader callback")
		return loaderDelivery{}
	}
}

func expectNoDelivery(t *testing.T, deliveries <-chan loaderDelivery, wait time.Duration) {
	t.Helper()
	select {
	case d := <-deliveries:
		t.Fatalf("unexpected loader delivery %+v", d)
	case <-time.After(wait):
	}
}

func newFakeLoader(fetch func(context.Context, string) ([]byte, error)) (*Loader, *loaderClock) {
	clock := &loaderClock{t: time.Unix(1_700_000_000, 0)}
	loader := NewLoader()
	loader.fetch = fetch
	loader.now = clock.Now
	return loader, clock
}

func TestLoaderCachesOneEntryReturnsOriginalURIAndNormalizesSpotify(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	var fetched []string
	var mu sync.Mutex
	loader, _ := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		mu.Lock()
		fetched = append(fetched, uri)
		mu.Unlock()
		return pngData, nil
	})
	legacyURL := "https://open.spotify.com/image/ab67616d00001e02d56e829cb8db19f77b1c79d1"
	cdnURL := "https://i.scdn.co/image/ab67616d00001e02d56e829cb8db19f77b1c79d1"

	deliveries := make(chan loaderDelivery, 4)
	loader.Request(legacyURL, 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	first := awaitDelivery(t, deliveries)
	if !first.ok || first.cover == nil || first.uri != legacyURL {
		t.Fatalf("first delivery = %+v, want original legacy URL with cover", first)
	}
	mu.Lock()
	if len(fetched) != 1 || fetched[0] != cdnURL {
		mu.Unlock()
		t.Fatalf("fetched = %v, want rewritten CDN URL", fetched)
	}
	mu.Unlock()

	// Direct CDN URL and explicit :443 Spotify URL map to the same normalized
	// key and return synchronously.
	for _, cachedURL := range []string{cdnURL, "https://open.spotify.com:443/image/ab67616d00001e02d56e829cb8db19f77b1c79d1"} {
		syncHit := false
		loader.Request(cachedURL, 96, func(uri string, cover *image.NRGBA, ok bool) {
			syncHit = true
			if !ok || cover == nil || uri != cachedURL {
				t.Fatalf("cache hit callback uri=%q ok=%v cover=%v", uri, ok, cover)
			}
		})
		if !syncHit {
			t.Fatalf("normalized cache hit (%s) did not complete synchronously", cachedURL)
		}
	}
	mu.Lock()
	if len(fetched) != 1 {
		t.Fatalf("cache hit fetched again: %v", fetched)
	}
	mu.Unlock()

	// Only one positive entry is retained: a different size replaces it.
	loader.Request(cdnURL, 48, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	second := awaitDelivery(t, deliveries)
	if !second.ok || second.uri != cdnURL {
		t.Fatalf("second size delivery = %+v", second)
	}
	if second.cover.Bounds().Dx() != 48 {
		t.Fatalf("second size cover = %v", second.cover.Bounds())
	}
	// Old key is no longer cached and must fetch again.
	fetchCountBefore := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(fetched)
	}()
	loader.Request(cdnURL, 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	third := awaitDelivery(t, deliveries)
	if !third.ok || fetchCountBefore != 2 || func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(fetched)
	}() != 3 {
		t.Fatalf("evicted key did not refetch: deliveries=%+v fetched=%v", third, fetched)
	}
}

func TestLoaderCoalescesSameKeyReplacesSubscriberAndSupersedesDifferentKeys(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	startedA := make(chan struct{})
	releaseA := make(chan struct{})
	startedB := make(chan struct{})
	var fetches atomic.Int32
	loader, _ := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		switch uri {
		case "https://example.com/a.png":
			close(startedA)
			select {
			case <-releaseA:
				return pngData, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case "https://example.com/b.png":
			close(startedB)
			return pngData, nil
		default:
			return pngData, nil
		}
	})
	deliveries := make(chan loaderDelivery, 8)

	// Same normalized key requested twice while active: one fetch, latest
	// subscriber and original URI win.
	loader.Request("https://example.com/a.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	select {
	case <-startedA:
	case <-time.After(time.Second):
		t.Fatal("A fetch did not start")
	}
	loader.Request("https://example.com/a.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	close(releaseA)
	only := awaitDelivery(t, deliveries)
	if !only.ok || only.uri != "https://example.com/a.png" {
		t.Fatalf("coalesced delivery = %+v", only)
	}
	if fetches.Load() != 1 {
		t.Fatalf("same-key coalescing fetched %d times, want 1", fetches.Load())
	}
	expectNoDelivery(t, deliveries, 100*time.Millisecond)

	// Different key supersedes active work: A's callback is suppressed and
	// only B installs.
	loader.mu.Lock()
	loader.cache = nil
	loader.mu.Unlock()
	startedA2 := make(chan struct{})
	releaseA2 := make(chan struct{})
	loader.fetch = func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		if uri == "https://example.com/a2.png" {
			close(startedA2)
			select {
			case <-releaseA2:
				return pngData, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if uri == "https://example.com/b.png" {
			close(startedB)
		}
		return pngData, nil
	}
	loader.Request("https://example.com/a2.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	select {
	case <-startedA2:
	case <-time.After(time.Second):
		t.Fatal("A2 fetch did not start")
	}
	loader.Request("https://example.com/b.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	close(releaseA2)
	got := awaitDelivery(t, deliveries)
	if !got.ok || got.uri != "https://example.com/b.png" {
		t.Fatalf("superseding delivery = %+v, want only B", got)
	}
	expectNoDelivery(t, deliveries, 100*time.Millisecond)
}

func TestLoaderCancelPreservesCacheAndReleaseClearsIt(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	started := make(chan string, 4)
	release := make(chan struct{})
	var fetches atomic.Int32
	loader, _ := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		started <- uri
		if uri == "https://example.com/hold.png" {
			select {
			case <-release:
				return pngData, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return pngData, nil
	})
	deliveries := make(chan loaderDelivery, 8)
	loader.Request("https://example.com/cache.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); !got.ok {
		t.Fatalf("initial load failed: %+v", got)
	}
	// Cancel while another key is in flight preserves the completed cache.
	loader.Request("https://example.com/hold.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	<-started
	loader.Cancel()
	expectNoDelivery(t, deliveries, 100*time.Millisecond)
	syncHit := false
	loader.Request("https://example.com/cache.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		syncHit = ok && cover != nil
	})
	if !syncHit {
		t.Fatal("Cancel discarded completed cache entry")
	}

	// Release clears the cache and suppresses late in-flight completion.
	loader.Request("https://example.com/hold.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	<-started
	loader.Release()
	close(release)
	expectNoDelivery(t, deliveries, 100*time.Millisecond)
	loader.mu.Lock()
	hasCache := loader.cache != nil
	loader.mu.Unlock()
	if hasCache {
		t.Fatal("Release retained cache entry")
	}
	before := fetches.Load()
	loader.Request("https://example.com/cache.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); !got.ok {
		t.Fatalf("reload after Release failed: %+v", got)
	}
	if fetches.Load() != before+1 {
		t.Fatalf("fetch after Release = %d, want %d", fetches.Load(), before+1)
	}
}

func TestLoaderCacheHitCancelsOtherActiveAndCancellationIsNotCached(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	started := make(chan struct{})
	loader, clock := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		if uri == "https://example.com/cached.png" {
			return pngData, nil
		}
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	deliveries := make(chan loaderDelivery, 8)
	loader.Request("https://example.com/cached.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); !got.ok {
		t.Fatalf("cache prime failed: %+v", got)
	}
	loader.Request("https://example.com/slow.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("slow fetch did not start")
	}
	// A cached key requested while another loads cancels the other request.
	loader.Request("https://example.com/cached.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); !got.ok || got.uri != "https://example.com/cached.png" {
		t.Fatalf("cache hit delivery = %+v", got)
	}
	expectNoDelivery(t, deliveries, 100*time.Millisecond)
	if deadline := loader.RetryAt("https://example.com/slow.png", 96); !deadline.IsZero() {
		t.Fatalf("cancelled request cached failure until %v", deadline)
	}
	_ = clock
}

func TestLoaderNegativeCooldownsNetworkCooldownAndRetryAt(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	var fetches atomic.Int32
	var mu sync.Mutex
	statusByURI := map[string]error{}
	loader, clock := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		mu.Lock()
		err := statusByURI[uri]
		mu.Unlock()
		if err != nil {
			return nil, err
		}
		return pngData, nil
	})
	deliveries := make(chan loaderDelivery, 8)
	request := func(uri string) loaderDelivery {
		t.Helper()
		loader.Request(uri, 96, func(uri string, cover *image.NRGBA, ok bool) {
			deliveries <- loaderDelivery{uri, cover, ok}
		})
		return awaitDelivery(t, deliveries)
	}

	notFound := "https://example.com/404.png"
	mu.Lock()
	statusByURI[notFound] = &httpStatusError{code: 404}
	mu.Unlock()
	if got := request(notFound); got.ok {
		t.Fatalf("404 delivery ok: %+v", got)
	}
	if deadline := loader.RetryAt(notFound, 96); !deadline.Equal(clock.Now().Add(5 * time.Minute)) {
		t.Fatalf("404 retryAt = %v, want %v", deadline, clock.Now().Add(5*time.Minute))
	}
	if deadline := loader.RetryAt("https://example.com/other.png", 96); !deadline.IsZero() {
		t.Fatalf("individual 404 triggered global network cooldown until %v", deadline)
	}
	before := fetches.Load()
	if got := request(notFound); got.ok || fetches.Load() != before {
		t.Fatalf("cooldown retried fetch: ok=%v fetches=%d->%d", got.ok, before, fetches.Load())
	}
	clock.Advance(5 * time.Minute)
	mu.Lock()
	delete(statusByURI, notFound)
	mu.Unlock()
	if got := request(notFound); !got.ok {
		t.Fatalf("expired cooldown did not retry: %+v", got)
	}

	// 429 honors bounded Retry-After; 500 gets 30 s without global cooldown.
	limited := "https://example.com/429.png"
	mu.Lock()
	statusByURI[limited] = &httpStatusError{code: 429, retryAfter: 7 * time.Second}
	mu.Unlock()
	if got := request(limited); got.ok {
		t.Fatal("429 load reported ok")
	}
	if deadline := loader.RetryAt(limited, 96); !deadline.Equal(clock.Now().Add(7 * time.Second)) {
		t.Fatalf("429 retryAt = %v, want +7s", deadline)
	}
	serverErr := "https://example.com/500.png"
	mu.Lock()
	statusByURI[serverErr] = &httpStatusError{code: 500}
	mu.Unlock()
	request(serverErr)
	if deadline := loader.RetryAt(serverErr, 96); !deadline.Equal(clock.Now().Add(30 * time.Second)) {
		t.Fatalf("500 retryAt = %v, want +30s", deadline)
	}
	if deadline := loader.RetryAt("https://example.com/fresh.png", 96); !deadline.IsZero() {
		t.Fatalf("500 triggered global cooldown until %v", deadline)
	}

	// Genuine connectivity failure adds a 30 s entry plus the 10 s
	// loader-wide network cooldown for other URLs.
	offline := "https://example.com/offline.png"
	mu.Lock()
	statusByURI[offline] = &networkFailureError{err: errors.New("network is unreachable")}
	mu.Unlock()
	if got := request(offline); got.ok {
		t.Fatal("offline load reported ok")
	}
	if deadline := loader.RetryAt(offline, 96); !deadline.Equal(clock.Now().Add(30 * time.Second)) {
		t.Fatalf("offline retryAt = %v, want +30s", deadline)
	}
	other := "https://example.com/other.png"
	if deadline := loader.RetryAt(other, 96); !deadline.Equal(clock.Now().Add(10 * time.Second)) {
		t.Fatalf("other retryAt during network cooldown = %v, want +10s", deadline)
	}
	before = fetches.Load()
	if got := request(other); got.ok || fetches.Load() != before {
		t.Fatalf("network cooldown allowed another fetch: ok=%v fetches %d->%d", got.ok, before, fetches.Load())
	}
	clock.Advance(10 * time.Second)
	if deadline := loader.RetryAt(other, 96); !deadline.IsZero() {
		t.Fatalf("network cooldown did not expire: %v", deadline)
	}
	if got := request(other); !got.ok {
		t.Fatalf("fetch after network cooldown failed: %+v", got)
	}
	if deadline := loader.RetryAt(offline, 96); deadline.IsZero() {
		t.Fatal("per-URL offline cooldown expired too early")
	}

	// Max four HTTPS failure entries: adding a fifth evicts the oldest.
	for i := 0; i < 5; i++ {
		uri := "https://example.com/fail" + string(rune('a'+i)) + ".png"
		mu.Lock()
		statusByURI[uri] = &httpStatusError{code: 403}
		mu.Unlock()
		request(uri)
	}
	loader.mu.Lock()
	failures := len(loader.failures)
	loader.mu.Unlock()
	if failures > 4 {
		t.Fatalf("failure entries = %d, want <= 4", failures)
	}
	if deadline := loader.RetryAt("https://example.com/faila.png", 96); !deadline.IsZero() {
		t.Fatalf("evicted oldest failure still cached until %v", deadline)
	}
	if deadline := loader.RetryAt("https://example.com/faile.png", 96); deadline.IsZero() {
		t.Fatal("newest failure was not cached")
	}
}

func TestLoaderDecodesWebPAndCachesContentErrors(t *testing.T) {
	webpData := testWebP(t)
	var fetches atomic.Int32
	loader, clock := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		switch uri {
		case "https://example.com/cover.webp":
			return webpData, nil
		case "https://example.com/broken.webp":
			return []byte("RIFF0000WEBPbad"), nil
		case "https://example.com/huge.png":
			return pngHeaderOnly(5000, 5000), nil
		default:
			return nil, errUnsupported
		}
	})
	deliveries := make(chan loaderDelivery, 8)
	loader.Request("https://example.com/cover.webp", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	got := awaitDelivery(t, deliveries)
	if !got.ok || got.cover == nil || got.cover.Bounds().Dx() != 96 {
		t.Fatalf("WebP delivery = %+v", got)
	}
	// Warmed cache hit avoids another fetch.
	syncHit := false
	loader.Request("https://example.com/cover.webp", 96, func(uri string, cover *image.NRGBA, ok bool) {
		syncHit = ok && cover != nil
	})
	if !syncHit || fetches.Load() != 1 {
		t.Fatalf("WebP cache hit sync=%v fetches=%d", syncHit, fetches.Load())
	}
	for _, uri := range []string{"https://example.com/broken.webp", "https://example.com/huge.png"} {
		loader.Request(uri, 96, func(uri string, cover *image.NRGBA, ok bool) {
			deliveries <- loaderDelivery{uri, cover, ok}
		})
		if result := awaitDelivery(t, deliveries); result.ok {
			t.Fatalf("%s unexpectedly decoded: %+v", uri, result)
		}
		if deadline := loader.RetryAt(uri, 96); !deadline.Equal(clock.Now().Add(5 * time.Minute)) {
			t.Fatalf("%s content failure retryAt = %v, want +5min", uri, deadline)
		}
	}
}

func TestLoaderNegativeCacheHitSupersedesOutstandingWork(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	startedB := make(chan struct{})
	var fetches atomic.Int32
	var mu sync.Mutex
	fetchA404 := true
	loader, _ := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		switch uri {
		case "https://example.com/a404.png":
			mu.Lock()
			fail := fetchA404
			mu.Unlock()
			if fail {
				return nil, &httpStatusError{code: 404}
			}
			return pngData, nil
		case "https://example.com/bblocked.png":
			close(startedB)
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			return pngData, nil
		}
	})
	deliveriesA := make(chan loaderDelivery, 4)
	deliveriesB := make(chan loaderDelivery, 4)
	loader.Request("https://example.com/a404.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveriesA <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveriesA); got.ok {
		t.Fatalf("A 404 reported ok: %+v", got)
	}
	loader.Request("https://example.com/bblocked.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveriesB <- loaderDelivery{uri, cover, ok}
	})
	select {
	case <-startedB:
	case <-time.After(time.Second):
		t.Fatal("B fetch did not start")
	}
	// Requesting A again must return the cached failure synchronously AND
	// cancel the unrelated outstanding B fetch, suppressing its callback.
	start := time.Now()
	syncReturned := false
	loader.Request("https://example.com/a404.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		syncReturned = true
		if uri != "https://example.com/a404.png" || ok || cover != nil {
			t.Fatalf("cached failure callback = %q %v %v", uri, ok, cover)
		}
	})
	if !syncReturned || time.Since(start) > 200*time.Millisecond {
		t.Fatal("cached failure did not return synchronously")
	}
	expectNoDelivery(t, deliveriesB, 150*time.Millisecond)
	if deadline := loader.RetryAt("https://example.com/bblocked.png", 96); !deadline.IsZero() {
		t.Fatalf("superseded B cached a failure until %v", deadline)
	}
	// B's cancellation must not have populated the positive cache either.
	loader.mu.Lock()
	cache := loader.cache
	loader.mu.Unlock()
	if cache != nil && cache.key.uri == "https://example.com/bblocked.png" {
		t.Fatal("superseded B populated the positive cache")
	}
	// Confirm B's worker eventually exited cleanly and A's failure remains
	// cached without retrying during its cooldown.
	if deadline := loader.RetryAt("https://example.com/a404.png", 96); deadline.IsZero() {
		t.Fatal("A failure cooldown disappeared")
	}
}

func TestLoaderPositiveCacheHitWinsDuringUnrelatedNetworkCooldown(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	var fetches atomic.Int32
	loader, clock := newFakeLoader(func(ctx context.Context, uri string) ([]byte, error) {
		fetches.Add(1)
		switch uri {
		case "https://example.com/cached.png":
			return pngData, nil
		case "https://example.com/offline.png":
			return nil, &networkFailureError{err: errors.New("network is unreachable")}
		default:
			return pngData, nil
		}
	})
	deliveries := make(chan loaderDelivery, 8)
	loader.Request("https://example.com/cached.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); !got.ok {
		t.Fatalf("cache prime failed: %+v", got)
	}
	loader.Request("https://example.com/offline.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		deliveries <- loaderDelivery{uri, cover, ok}
	})
	if got := awaitDelivery(t, deliveries); got.ok {
		t.Fatalf("offline request reported ok: %+v", got)
	}
	if deadline := loader.RetryAt("https://example.com/other.png", 96); !deadline.Equal(clock.Now().Add(10 * time.Second)) {
		t.Fatalf("network cooldown deadline = %v, want +10s", deadline)
	}
	// Positive cache hit must still return synchronously during the network
	// cooldown instead of being rejected by the cooldown check.
	before := fetches.Load()
	syncHit := false
	loader.Request("https://example.com/cached.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		syncHit = ok && cover != nil && uri == "https://example.com/cached.png"
	})
	if !syncHit || fetches.Load() != before {
		t.Fatalf("cached hit during network cooldown sync=%v fetches=%d->%d", syncHit, before, fetches.Load())
	}
	// An unrelated uncached key remains blocked by the global cooldown.
	blocked := false
	loader.Request("https://example.com/other.png", 96, func(uri string, cover *image.NRGBA, ok bool) {
		blocked = !ok && cover == nil
	})
	if !blocked || fetches.Load() != before {
		t.Fatalf("uncached key during cooldown blocked=%v fetches=%d->%d", blocked, before, fetches.Load())
	}
}
