package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

func tinyPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x), G: uint8(30 + y), B: 0x80, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func writeTinyPNG(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func nextCoordinatorUpdate(t *testing.T, c *wallpaperCoordinator, timeout time.Duration, match func(wallpaperUpdate) bool) wallpaperUpdate {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		if update, ok := c.TakeUpdate(); ok {
			if match == nil || match(update) {
				return update
			}
			continue
		}
		select {
		case <-c.Wake():
		case <-deadline.C:
			t.Fatal("timed out waiting for coordinator update")
		}
	}
}

func syntheticWallpaperPreview() *island.WallpaperPreview {
	large := image.NewNRGBA(image.Rect(0, 0, int(theme.IslandWallpaperFocalWidth), int(theme.IslandWallpaperFocalHeight)))
	small := image.NewNRGBA(image.Rect(0, 0, int(theme.IslandWallpaperSideWidth), int(theme.IslandWallpaperSideHeight)))
	large.Pix[3] = 0xff
	small.Pix[3] = 0xff
	return &island.WallpaperPreview{Large: large, Small: small}
}

func openDemand(session, revision uint64, scale int32, keys ...island.WallpaperKey) island.WallpaperDemand {
	demand := island.WallpaperDemand{
		Session:  session,
		Revision: revision,
		Open:     true,
		Visible:  true,
		Scale:    scale,
		Count:    len(keys),
	}
	for i, key := range keys {
		if i >= len(demand.Keys) {
			break
		}
		demand.Keys[i] = key
		demand.Present[i] = true
	}
	return demand
}

func openMissingDemand(session, revision uint64, scale int32, keys ...island.WallpaperKey) island.WallpaperDemand {
	demand := openDemand(session, revision, scale, keys...)
	for i := range demand.Present {
		demand.Present[i] = false
	}
	return demand
}

func TestWallpaperCoordinatorColdIdleLazyInitAndScan(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 16, 9)
	writeTinyPNG(t, filepath.Join(dir, "a.png"), data)
	writeTinyPNG(t, filepath.Join(dir, "b.png"), data)
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: filepath.Join(dir, "b.png")}); err != nil {
		t.Fatal(err)
	}
	var cacheCount, toolCount int32
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: statePath,
		scale:     1,
		newCache: func() *wallpaper.Cache {
			atomic.AddInt32(&cacheCount, 1)
			return wallpaper.NewCacheAt(t.TempDir())
		},
		newTool: func() *wallpaper.PreviewTool {
			atomic.AddInt32(&toolCount, 1)
			return nil
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()

	// Before any open there is no cache, preview tool, scan or goroutine work.
	coordinator.Reconcile(island.WallpaperDemand{Scale: 1})
	coordinator.mu.Lock()
	if coordinator.session != nil || coordinator.cacheCreations != 0 || coordinator.scanStarts != 0 {
		coordinator.mu.Unlock()
		t.Fatalf("cold idle initialized picker resources: session=%v caches=%d scans=%d",
			coordinator.session != nil, coordinator.cacheCreations, coordinator.scanStarts)
	}
	coordinator.mu.Unlock()
	if atomic.LoadInt32(&cacheCount) != 0 || atomic.LoadInt32(&toolCount) != 0 {
		t.Fatalf("cold idle factories called: cache=%d tool=%d", cacheCount, toolCount)
	}

	coordinator.Reconcile(openDemand(1, 1, 1))
	update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if update.session != 1 || update.err != nil || len(update.files) != 2 {
		t.Fatalf("scan update = %+v", update)
	}
	if update.files[0].Name != "a.png" || update.files[1].Name != "b.png" {
		t.Fatalf("scan order = %+v", update.files)
	}
	if update.rememberedPath != filepath.Join(dir, "b.png") {
		t.Fatalf("remembered path = %q", update.rememberedPath)
	}
	if atomic.LoadInt32(&cacheCount) != 1 || atomic.LoadInt32(&toolCount) != 1 {
		t.Fatalf("lazy factories = cache %d tool %d, want 1 each", cacheCount, toolCount)
	}
}

func TestWallpaperCoordinatorInitialWindowWithRealScan(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 8, 5)
	var files []string
	for i := 0; i < 500; i++ {
		name := filepath.Join(dir, "img-"+time.Duration(i+1000).String()+".png")
		writeTinyPNG(t, name, data)
		files = append(files, name)
	}
	var mu sync.Mutex
	decodeCalls := 0
	active := 0
	maxConcurrent := 0
	var order []string
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		decodeFn: func(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, key island.WallpaperKey) (*island.WallpaperPreview, error) {
			mu.Lock()
			decodeCalls++
			active++
			if active > maxConcurrent {
				maxConcurrent = active
			}
			order = append(order, key.Path)
			mu.Unlock()
			select {
			case <-ctx.Done():
				mu.Lock()
				active--
				mu.Unlock()
				return nil, ctx.Err()
			case <-time.After(2 * time.Millisecond):
			}
			mu.Lock()
			active--
			mu.Unlock()
			return syntheticWallpaperPreview(), nil
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()
	coordinator.Reconcile(openDemand(1, 1, 1))
	scanUpdate := nextCoordinatorUpdate(t, coordinator, 5*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if len(scanUpdate.files) != len(files) {
		t.Fatalf("scan files = %d, want %d", len(scanUpdate.files), len(files))
	}
	// Demand the steady window around index 10.
	keys := make([]island.WallpaperKey, 0, 7)
	offsets := []int{0, -1, 1, -2, 2, -3, 3}
	for _, off := range offsets {
		item := scanUpdate.files[10+off]
		keys = append(keys, island.WallpaperKey{Path: item.Path, Size: item.Size, ModTime: item.ModTime, Scale: 1})
	}
	coordinator.Reconcile(openDemand(1, 2, 1, keys...))
	got := 0
	deadline := time.Now().Add(5 * time.Second)
	for got < 7 && time.Now().Before(deadline) {
		update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
			return u.kind == wallpaperUpdatePreview
		})
		if update.failed || update.preview == nil || update.revision != 2 {
			t.Fatalf("preview update = %+v", update)
		}
		got++
	}
	if got != 7 {
		t.Fatalf("initial preview requests = %d, want 7", got)
	}
	mu.Lock()
	if decodeCalls != 7 || maxConcurrent != 1 {
		t.Fatalf("decode calls=%d maxConcurrent=%d, want 7/1", decodeCalls, maxConcurrent)
	}
	if strings.Join(order, ",") != keys[0].Path+","+keys[1].Path+","+keys[2].Path+","+keys[3].Path+","+keys[4].Path+","+keys[5].Path+","+keys[6].Path {
		t.Fatalf("decode order = %v, want priority order", order)
	}
	mu.Unlock()
	// Revision-only change with the same relevant keys retains prepared views.
	coordinator.Reconcile(openDemand(1, 3, 1, keys...))
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	if decodeCalls != 7 {
		t.Fatalf("revision-only change retriggered decodes: %d", decodeCalls)
	}
	mu.Unlock()
	// Shifting the window by one requests only the newly entered key.
	shifted := make([]island.WallpaperKey, 0, 7)
	for _, off := range offsets {
		item := scanUpdate.files[11+off]
		shifted = append(shifted, island.WallpaperKey{Path: item.Path, Size: item.Size, ModTime: item.ModTime, Scale: 1})
	}
	coordinator.Reconcile(openDemand(1, 4, 1, shifted...))
	update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdatePreview
	})
	if update.key.Path != shifted[6].Path || update.revision != 4 {
		t.Fatalf("shift update = key %q rev %d, want new key %q rev 4", update.key.Path, update.revision, shifted[6].Path)
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	if decodeCalls != 8 {
		t.Fatalf("shifted window decode calls = %d, want 8", decodeCalls)
	}
	mu.Unlock()
}

func TestWallpaperCoordinatorCancelsDepartedPreviewWithoutFailure(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 8, 5)
	writeTinyPNG(t, filepath.Join(dir, "a.png"), data)
	writeTinyPNG(t, filepath.Join(dir, "b.png"), data)
	itemA := island.WallpaperKey{Path: filepath.Join(dir, "a.png"), Size: int64(len(data)), ModTime: 0}
	itemB := island.WallpaperKey{Path: filepath.Join(dir, "b.png"), Size: int64(len(data)), ModTime: 0}
	// Use path-only matching; modtime from the real scan update later.
	startedA := make(chan struct{})
	canceledA := make(chan struct{})
	var sawA int32
	var decodeB int32
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		logf:      func(string, ...any) {},
	})
	defer coordinator.Close()
	// Replace session decode hook after creating because test needs real scan metadata.
	coordinator.decodeHook = func(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, key island.WallpaperKey) (*island.WallpaperPreview, error) {
		if strings.HasSuffix(key.Path, "a.png") {
			if atomic.AddInt32(&sawA, 1) == 1 {
				close(startedA)
			}
			<-ctx.Done()
			close(canceledA)
			return nil, ctx.Err()
		}
		atomic.AddInt32(&decodeB, 1)
		return syntheticWallpaperPreview(), nil
	}
	coordinator.Reconcile(openDemand(1, 1, 1))
	scanUpdate := nextCoordinatorUpdate(t, coordinator, 5*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if len(scanUpdate.files) != 2 {
		t.Fatalf("scan files = %d", len(scanUpdate.files))
	}
	for _, item := range scanUpdate.files {
		if strings.HasSuffix(item.Path, "a.png") {
			itemA.Size, itemA.ModTime = item.Size, item.ModTime
		} else {
			itemB.Size, itemB.ModTime = item.Size, item.ModTime
		}
	}
	coordinator.Reconcile(openDemand(1, 2, 1, itemA))
	select {
	case <-startedA:
	case <-time.After(3 * time.Second):
		t.Fatal("preview A never started")
	}
	// Removing A from the window cancels its context and starts B.
	coordinator.Reconcile(openDemand(1, 3, 1, itemB))
	select {
	case <-canceledA:
	case <-time.After(3 * time.Second):
		t.Fatal("departed preview A was not cancelled")
	}
	update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdatePreview
	})
	if update.key != itemB || update.failed || update.revision != 3 {
		t.Fatalf("after cancellation update = %+v", update)
	}
	// A cancellation must never be recorded as a failed preview.
	coordinator.mu.Lock()
	_, aFailed := coordinator.session.failed[itemA]
	failedCount := len(coordinator.session.failed)
	coordinator.mu.Unlock()
	if aFailed || failedCount != 0 || atomic.LoadInt32(&decodeB) != 1 {
		t.Fatalf("cancellation recorded failed=%v count=%d decodeB=%d", aFailed, failedCount, decodeB)
	}
}

func TestWallpaperCoordinatorGenuineFailureCachedNoRetry(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 8, 5)
	writeTinyPNG(t, filepath.Join(dir, "bad.png"), data)
	var calls int32
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		decodeFn: func(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, key island.WallpaperKey) (*island.WallpaperPreview, error) {
			atomic.AddInt32(&calls, 1)
			return nil, errors.New("corrupt pixels")
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()
	coordinator.Reconcile(openDemand(1, 1, 1))
	scanUpdate := nextCoordinatorUpdate(t, coordinator, 5*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	item := scanUpdate.files[0]
	key := island.WallpaperKey{Path: item.Path, Size: item.Size, ModTime: item.ModTime, Scale: 1}
	coordinator.Reconcile(openDemand(1, 2, 1, key))
	update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdatePreview
	})
	if !update.failed || update.preview != nil || update.key != key {
		t.Fatalf("failed preview update = %+v", update)
	}
	// Repaint/query revision changes do not retry the failed metadata key.
	coordinator.Reconcile(openDemand(1, 3, 1, key))
	time.Sleep(40 * time.Millisecond)
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("failed key retried: %d decode calls", calls)
	}
}

func TestWallpaperCoordinatorRapidReopenWaitsForRetiredWorkers(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 8, 5)
	writeTinyPNG(t, filepath.Join(dir, "a.png"), data)
	release := make(chan struct{})
	startedBlocking := make(chan struct{})
	var firstHook int32
	var cachesMu sync.Mutex
	var caches []*wallpaper.Cache
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: "",
		scale:     1,
		newCache: func() *wallpaper.Cache {
			cache := wallpaper.NewCacheAt(t.TempDir())
			cachesMu.Lock()
			caches = append(caches, cache)
			cachesMu.Unlock()
			return cache
		},
		newTool: func() *wallpaper.PreviewTool { return nil },
		decodeFn: func(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, key island.WallpaperKey) (*island.WallpaperPreview, error) {
			if atomic.AddInt32(&firstHook, 1) == 1 {
				close(startedBlocking)
				select {
				case <-ctx.Done():
				case <-time.After(2 * time.Second):
				}
				<-release
				return nil, ctx.Err()
			}
			return syntheticWallpaperPreview(), nil
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()
	coordinator.Reconcile(openDemand(1, 1, 1))
	scanUpdate := nextCoordinatorUpdate(t, coordinator, 5*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	item := scanUpdate.files[0]
	key1 := island.WallpaperKey{Path: item.Path, Size: item.Size, ModTime: item.ModTime, Scale: 1}
	coordinator.Reconcile(openDemand(1, 2, 1, key1))
	<-startedBlocking
	coordinator.mu.Lock()
	firstSession := coordinator.session
	coordinator.mu.Unlock()
	// Close while the decode is blocked, then immediately reopen a new session.
	coordinator.Reconcile(island.WallpaperDemand{Scale: 1})
	coordinator.Reconcile(openDemand(2, 1, 1))
	coordinator.mu.Lock()
	if coordinator.session != nil || coordinator.retiring == 0 {
		coordinator.mu.Unlock()
		t.Fatal("reopen did not wait for the retiring session to drain")
	}
	if coordinator.cacheCreations != 1 {
		coordinator.mu.Unlock()
		t.Fatalf("reopen created replacement resources before drain: %d", coordinator.cacheCreations)
	}
	coordinator.mu.Unlock()
	close(release)
	// Retirement signals the main loop to reconcile pending demand.
	select {
	case <-coordinator.Retired():
	case <-time.After(3 * time.Second):
		t.Fatal("retirement did not signal completion")
	}
	coordinator.Reconcile(openDemand(2, 1, 1))
	coordinator.mu.Lock()
	if coordinator.session == nil || coordinator.session.id != 2 || coordinator.cacheCreations != 2 {
		coordinator.mu.Unlock()
		t.Fatalf("reopened session = %+v creations=%d", coordinator.session, coordinator.cacheCreations)
	}
	coordinator.mu.Unlock()
	// The retired session no longer holds its cache reference, and the new
	// session uses its own cache instance.
	if firstSession == nil || firstSession.cache != nil {
		t.Fatal("retired session kept its cache after drain")
	}
	cachesMu.Lock()
	distinct := len(caches) == 2 && caches[0] != caches[1]
	cachesMu.Unlock()
	if !distinct {
		t.Fatalf("session caches were not session-specific: %d entries", len(caches))
	}
	scan2 := nextCoordinatorUpdate(t, coordinator, 5*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan && u.session == 2
	})
	if scan2.session != 2 {
		t.Fatalf("reopened scan session = %d", scan2.session)
	}
}

func TestWallpaperCoordinatorMissingRootsAndUnwritableCache(t *testing.T) {
	t.Run("missing roots", func(t *testing.T) {
		coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
			rootsFn:   func() []string { return nil },
			statePath: "",
			scale:     1,
			newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
			newTool:   func() *wallpaper.PreviewTool { return nil },
			logf:      func(string, ...any) {},
		})
		defer coordinator.Close()
		coordinator.Reconcile(openDemand(1, 1, 1))
		update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
			return u.kind == wallpaperUpdateScan
		})
		if update.err == nil || !strings.Contains(update.err.Error(), "missing") || len(update.files) != 0 {
			t.Fatalf("missing-root scan update = %+v", update)
		}
	})

	t.Run("unwritable cache falls back in memory", func(t *testing.T) {
		dir := t.TempDir()
		writeTinyPNG(t, filepath.Join(dir, "a.png"), tinyPNGBytes(t, 24, 14))
		blocker := filepath.Join(t.TempDir(), "blocker")
		if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
			rootsFn:   func() []string { return []string{dir} },
			statePath: "",
			scale:     1,
			newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(filepath.Join(blocker, "wallpapers")) },
			newTool:   func() *wallpaper.PreviewTool { return nil },
			logf:      func(string, ...any) {},
		})
		defer coordinator.Close()
		coordinator.Reconcile(openDemand(1, 1, 1))
		scanUpdate := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
			return u.kind == wallpaperUpdateScan
		})
		if len(scanUpdate.files) != 1 {
			t.Fatalf("scan files = %d", len(scanUpdate.files))
		}
		item := scanUpdate.files[0]
		key := island.WallpaperKey{Path: item.Path, Size: item.Size, ModTime: item.ModTime, Scale: 1}
		coordinator.Reconcile(openDemand(1, 2, 1, key))
		update := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
			return u.kind == wallpaperUpdatePreview
		})
		if update.failed || update.preview == nil || update.preview.Large == nil || update.preview.Small == nil {
			t.Fatalf("unwritable-cache preview update = %+v", update)
		}
	})
}

func TestPrepareWallpaperPreviewShapesAndMask(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, wallpaper.WarmWidth, wallpaper.WarmHeight))
	for y := 0; y < wallpaper.WarmHeight; y++ {
		for x := 0; x < wallpaper.WarmWidth; x++ {
			off := y*source.Stride + x*4
			source.Pix[off] = 0xd4
			source.Pix[off+1] = 0x90
			source.Pix[off+2] = 0x60
			source.Pix[off+3] = 0xff
		}
	}
	for _, scale := range []int32{1, 2, 3} {
		preview := prepareWallpaperPreview(source, scale)
		if preview == nil || preview.Large == nil || preview.Small == nil {
			t.Fatalf("scale %d preview nil", scale)
		}
		largeW := int(theme.IslandWallpaperFocalWidth * scale)
		largeH := int(theme.IslandWallpaperFocalHeight * scale)
		smallW := int(theme.IslandWallpaperSideWidth * scale)
		smallH := int(theme.IslandWallpaperSideHeight * scale)
		if preview.Large.Rect != image.Rect(0, 0, largeW, largeH) || preview.Large.Stride != largeW*4 {
			t.Fatalf("scale %d large = %v stride %d", scale, preview.Large.Rect, preview.Large.Stride)
		}
		if preview.Small.Rect != image.Rect(0, 0, smallW, smallH) || preview.Small.Stride != smallW*4 {
			t.Fatalf("scale %d small = %v stride %d", scale, preview.Small.Rect, preview.Small.Stride)
		}
		if preview.Large.Pix[3] != 0 || preview.Small.Pix[3] != 0 {
			t.Fatalf("scale %d rounded corner alpha = %d/%d, want 0", scale, preview.Large.Pix[3], preview.Small.Pix[3])
		}
		centerLarge := (largeH/2)*preview.Large.Stride + (largeW/2)*4
		if preview.Large.Pix[centerLarge+3] != 0xff {
			t.Fatalf("scale %d large center alpha = %d", scale, preview.Large.Pix[centerLarge+3])
		}
		if preview.Small.Pix[4] != 0xd4 || preview.Small.Pix[5] != 0x90 || preview.Small.Pix[6] != 0x60 {
			t.Fatalf("scale %d small RGB = %v", scale, preview.Small.Pix[4:7])
		}
	}
}

func TestWallpaperCoordinatorZeroMatchRecoveryAndRevisionRepublish(t *testing.T) {
	var decodeCalls int32
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{"/virtual"} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		scanFn: func(context.Context, []string, int, func([]wallpaper.File) bool) (wallpaper.ScanStats, error) {
			return wallpaper.ScanStats{}, nil
		},
		decodeFn: func(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, key island.WallpaperKey) (*island.WallpaperPreview, error) {
			atomic.AddInt32(&decodeCalls, 1)
			return syntheticWallpaperPreview(), nil
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()
	key := island.WallpaperKey{Path: "/w/a.png", Size: 10, ModTime: 20, Scale: 1}

	coordinator.Reconcile(openMissingDemand(1, 1, 1, key))
	first := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdatePreview && u.key == key
	})
	if first.failed || first.preview == nil || first.revision != 1 {
		t.Fatalf("first preview update = %+v", first)
	}
	if atomic.LoadInt32(&decodeCalls) != 1 {
		t.Fatalf("initial decode calls = %d, want 1", decodeCalls)
	}

	// A visible zero-match search clears retained prepared previews so clearing
	// the query re-prepares instead of leaving permanent placeholders.
	coordinator.Reconcile(island.WallpaperDemand{Session: 1, Revision: 2, Open: true, Visible: true, Scale: 1})
	coordinator.mu.Lock()
	preparedAfterZero := len(coordinator.session.prepared)
	coordinator.mu.Unlock()
	if preparedAfterZero != 0 {
		t.Fatalf("zero-match search retained %d prepared previews", preparedAfterZero)
	}
	coordinator.Reconcile(openMissingDemand(1, 3, 1, key))
	recovered := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdatePreview && u.key == key && u.revision == 3
	})
	if recovered.failed || recovered.preview == nil {
		t.Fatalf("recovered preview update = %+v", recovered)
	}
	if atomic.LoadInt32(&decodeCalls) != 2 {
		t.Fatalf("decode calls after zero-match recovery = %d, want 2", decodeCalls)
	}

	// Revision change between publication and consumption republishes the
	// retained prepared preview for the new revision without decoding again.
	coordinator.Reconcile(openMissingDemand(1, 4, 1, key))
	deadline := time.Now().Add(3 * time.Second)
	for {
		coordinator.mu.Lock()
		queued := false
		for _, update := range coordinator.pendingUpdates {
			if update.kind == wallpaperUpdatePreview && update.key == key && update.revision == 4 {
				queued = true
				break
			}
		}
		coordinator.mu.Unlock()
		if queued {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for revision 4 preview publication")
		}
		time.Sleep(time.Millisecond)
	}
	coordinator.Reconcile(openMissingDemand(1, 5, 1, key))
	var sawRev4, sawRev5 *island.WallpaperPreview
	deadline = time.Now().Add(3 * time.Second)
	for (sawRev4 == nil || sawRev5 == nil) && time.Now().Before(deadline) {
		update, ok := coordinator.TakeUpdate()
		if !ok {
			time.Sleep(time.Millisecond)
			continue
		}
		if update.kind != wallpaperUpdatePreview || update.key != key {
			continue
		}
		switch update.revision {
		case 4:
			sawRev4 = update.preview
		case 5:
			sawRev5 = update.preview
		}
	}
	if sawRev4 == nil || sawRev5 == nil || sawRev4 != sawRev5 {
		t.Fatalf("revision republish = rev4 %p rev5 %p, want same retained preview", sawRev4, sawRev5)
	}
	if atomic.LoadInt32(&decodeCalls) != 2 {
		t.Fatalf("revision change retriggered decode: %d calls", decodeCalls)
	}
}

func TestWallpaperCoordinatorClearsVacatedReferences(t *testing.T) {
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return nil },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		logf:      func(string, ...any) {},
	})
	preview := syntheticWallpaperPreview()
	files := []island.WallpaperItem{{Path: "/w/a.png", Name: "a.png"}}
	coordinator.mu.Lock()
	coordinator.queueUpdateLocked(wallpaperUpdate{session: 1, kind: wallpaperUpdatePreview, preview: preview})
	coordinator.queueUpdateLocked(wallpaperUpdate{session: 2, kind: wallpaperUpdateScan, files: files})
	coordinator.mu.Unlock()

	first, ok := coordinator.TakeUpdate()
	if !ok || first.preview != preview {
		t.Fatalf("first update = %+v ok=%v", first, ok)
	}
	coordinator.mu.Lock()
	backing := coordinator.pendingUpdates[:cap(coordinator.pendingUpdates)]
	if len(backing) < 2 {
		coordinator.mu.Unlock()
		t.Fatalf("pending slice capacity = %d, want at least 2", len(backing))
	}
	if backing[1].preview != nil || backing[1].files != nil {
		coordinator.mu.Unlock()
		t.Fatalf("vacated update slot retained references: %+v", backing[1])
	}
	coordinator.mu.Unlock()
	second, ok := coordinator.TakeUpdate()
	if !ok || second.session != 2 {
		t.Fatalf("second update = %+v ok=%v", second, ok)
	}
	coordinator.mu.Lock()
	if coordinator.pendingUpdates != nil {
		coordinator.mu.Unlock()
		t.Fatal("empty pending update queue retained backing slice")
	}
	coordinator.mu.Unlock()

	// Retirement clears discarded tail slots and obsolete pending demand when
	// no newer session owns it.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session := &wallpaperSession{
		id:        1,
		ctx:       ctx,
		cancel:    cancel,
		prepared:  map[island.WallpaperKey]*island.WallpaperPreview{{Path: "/w/a.png"}: preview},
		failed:    map[island.WallpaperKey]struct{}{},
		known:     map[string]struct{}{},
		demandSet: true,
		demand:    openMissingDemand(1, 1, 1, island.WallpaperKey{Path: "/w/a.png"}),
	}
	coordinator.mu.Lock()
	coordinator.session = &wallpaperSession{id: 2}
	coordinator.retiring = 1
	coordinator.hasPending = false
	coordinator.pendingDemand = session.demand
	coordinator.retireWG.Add(1)
	coordinator.pendingUpdates = []wallpaperUpdate{
		{session: 1, preview: preview, files: files},
		{session: 2, files: files},
	}
	coordinator.mu.Unlock()
	coordinator.retireSession(session)
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if session.prepared != nil || session.failed != nil || session.known != nil || session.demand.Count != 0 {
		t.Fatalf("retired session retained state: %+v", session)
	}
	if coordinator.pendingDemand.Count != 0 || coordinator.pendingDemand.Session != 0 {
		t.Fatalf("obsolete pending demand retained: %+v", coordinator.pendingDemand)
	}
	if len(coordinator.pendingUpdates) != 1 || coordinator.pendingUpdates[0].session != 2 {
		t.Fatalf("pending updates after retirement = %+v", coordinator.pendingUpdates)
	}
	retireBacking := coordinator.pendingUpdates[:cap(coordinator.pendingUpdates)]
	if len(retireBacking) > 1 && (retireBacking[1].preview != nil || retireBacking[1].files != nil) {
		t.Fatalf("retirement left removed update in backing array: %+v", retireBacking[1])
	}
}

func TestWallpaperCoordinatorDiscoversToolOutsideMutexAndScan(t *testing.T) {
	var coordinator *wallpaperCoordinator
	toolCalled := make(chan struct{}, 1)
	var unlockedDuringDiscovery atomic.Bool
	coordinator = newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{"/virtual"} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool: func() *wallpaper.PreviewTool {
			// Calling newTool while the coordinator mutex is held would deadlock.
			coordinator.mu.Lock()
			unlockedDuringDiscovery.Store(true)
			coordinator.mu.Unlock()
			toolCalled <- struct{}{}
			return nil
		},
		scanFn: func(context.Context, []string, int, func([]wallpaper.File) bool) (wallpaper.ScanStats, error) {
			return wallpaper.ScanStats{}, nil
		},
		logf: func(string, ...any) {},
	})
	defer coordinator.Close()
	coordinator.Reconcile(openDemand(1, 1, 1))
	select {
	case <-toolCalled:
	case <-time.After(3 * time.Second):
		t.Fatal("tool discovery did not run off-lock")
	}
	if !unlockedDuringDiscovery.Load() {
		t.Fatal("tool discovery did not observe the unlock probe")
	}
	scan := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if scan.session != 1 {
		t.Fatalf("scan session = %d, want 1", scan.session)
	}
}

func TestWallpaperCoordinatorActivePathOverrideAndEnsureSourceRescan(t *testing.T) {
	dir := t.TempDir()
	data := tinyPNGBytes(t, 8, 5)
	writeTinyPNG(t, filepath.Join(dir, "a.png"), data)
	coordinator := newWallpaperCoordinator(wallpaperCoordinatorOptions{
		rootsFn:   func() []string { return []string{dir} },
		statePath: "",
		scale:     1,
		newCache:  func() *wallpaper.Cache { return wallpaper.NewCacheAt(t.TempDir()) },
		newTool:   func() *wallpaper.PreviewTool { return nil },
		logf:      func(string, ...any) {},
	})
	defer coordinator.Close()
	coordinator.Reconcile(openDemand(1, 1, 1))
	first := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if len(first.files) != 1 {
		t.Fatalf("initial scan files = %d, want 1", len(first.files))
	}
	// A newer successful mutation path wins over an older remembered path.
	newPath := filepath.Join(dir, "new.png")
	coordinator.NoteApplied(newPath)
	if got := coordinator.ActivePath("/old/remembered.png"); got != newPath {
		t.Fatalf("ActivePath = %q, want newer mutation %q", got, newPath)
	}
	// Adding a source absent from the scanned list triggers a coalesced rescan.
	writeTinyPNG(t, newPath, data)
	coordinator.mu.Lock()
	beforeScans := coordinator.scanStarts
	coordinator.mu.Unlock()
	if !coordinator.EnsureSource(1, newPath) {
		t.Fatal("EnsureSource did not request a rescan for an absent source")
	}
	coordinator.mu.Lock()
	afterScans := coordinator.scanStarts
	coordinator.mu.Unlock()
	if afterScans != beforeScans+1 {
		t.Fatalf("rescan starts = %d, want %d", afterScans, beforeScans+1)
	}
	second := nextCoordinatorUpdate(t, coordinator, 3*time.Second, func(u wallpaperUpdate) bool {
		return u.kind == wallpaperUpdateScan
	})
	if len(second.files) != 2 {
		t.Fatalf("rescanned files = %d, want 2", len(second.files))
	}
	// A source already in the listing does not trigger another scan.
	if coordinator.EnsureSource(1, newPath) {
		t.Fatal("EnsureSource requested a rescan for a known source")
	}
}
