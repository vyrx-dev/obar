package wallpaper

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// warmShim installs a fake `magick` that logs each call and echoes a
// configurable payload, so a test never needs ImageMagick installed.
func warmShim(t *testing.T, payload string) (tool *PreviewTool, logPath string) {
	t.Helper()
	shimDir := t.TempDir()
	logPath = filepath.Join(t.TempDir(), "calls.log")
	fixture := filepath.Join(t.TempDir(), "fixture.jpg")
	if err := os.WriteFile(fixture, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$PREVIEW_LOG\"\n" +
		"case \"$*\" in *bad*) exit 1;; esac\n" +
		"cat \"$PREVIEW_FIXTURE\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "magick"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+":"+os.Getenv("PATH"))
	t.Setenv("PREVIEW_LOG", logPath)
	t.Setenv("PREVIEW_FIXTURE", fixture)
	tool = NewPreviewTool()
	if tool == nil || tool.name != "magick" {
		t.Fatalf("tool = %+v, want the fake magick", tool)
	}
	return tool, logPath
}

func countCalls(t *testing.T, logPath string) int {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "\n"))
}

func warmSource(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	writeTestPNG(t, path, 320, 180, color.Black)
	return path
}

func TestWarmSkipsCachedAndWritesNewEntries(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	cached := warmSource(t, dir, "cached.png")
	warmSource(t, dir, "first.png")
	warmSource(t, dir, "second.png")

	info, err := os.Stat(cached)
	if err != nil {
		t.Fatal(err)
	}
	key := cacheKey(cached, info.ModTime().UnixNano(), info.Size(), WarmWidth, WarmHeight)
	if err := os.WriteFile(filepath.Join(cacheDir, key+".jpg"), []byte("already-there"), 0o644); err != nil {
		t.Fatal(err)
	}

	var lines []string
	stats := Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Cache: cache,
		Tool:  shim,
		Gap:   time.Millisecond,
		Logf:  func(format string, args ...any) { lines = append(lines, format) },
	})
	if stats.Files != 3 || stats.Cached != 1 || stats.Warmed != 2 || stats.Failed != 0 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if calls := countCalls(t, logPath); calls != 2 {
		t.Fatalf("child calls = %d, want one per uncached file", calls)
	}
	entries := cacheEntries(t, cacheDir)
	if len(entries) != 3 {
		t.Fatalf("cache entries = %v, want the prefilled plus two new", entries)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "preview cache warm") {
		t.Fatalf("summary lines = %v, want one summary", lines)
	}
}

func TestWarmWritesChildBytesWithoutDecoding(t *testing.T) {
	shim, _ := warmShim(t, "this is not a jpeg")
	dir := t.TempDir()
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	source := warmSource(t, dir, "source.png")

	stats := Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Cache: cache,
		Tool:  shim,
		Gap:   time.Millisecond,
		Logf:  func(string, ...any) {},
	})
	if stats.Warmed != 1 || stats.Failed != 0 {
		t.Fatalf("stats = %+v, want one warmed file", stats)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	key := cacheKey(source, info.ModTime().UnixNano(), info.Size(), WarmWidth, WarmHeight)
	data, err := os.ReadFile(filepath.Join(cacheDir, key+".jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "this is not a jpeg" {
		t.Fatalf("cache bytes = %q, want the child output untouched", data)
	}
}

func TestWarmPausesWhilePickerIsOpen(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	warmSource(t, dir, "one.png")

	gate := NewPauseGate()
	gate.SetPaused(true)
	if !gate.Paused() {
		t.Fatal("PauseGate.Paused() = false after SetPaused(true)")
	}
	done := make(chan WarmStats, 1)
	go func() {
		done <- Warm(context.Background(), WarmOptions{
			Dirs:  []string{dir},
			Cache: NewCacheAt(t.TempDir()),
			Tool:  shim,
			Pause: gate,
			Gap:   time.Millisecond,
			Logf:  func(string, ...any) {},
		})
	}()

	time.Sleep(150 * time.Millisecond)
	if calls := countCalls(t, logPath); calls != 0 {
		t.Fatalf("child calls while paused = %d, want none", calls)
	}
	gate.SetPaused(false)
	if gate.Paused() {
		t.Fatal("PauseGate.Paused() = true after SetPaused(false)")
	}
	select {
	case stats := <-done:
		if stats.Warmed != 1 {
			t.Fatalf("stats = %+v after resume", stats)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("warm did not resume after the picker closed")
	}
	if calls := countCalls(t, logPath); calls != 1 {
		t.Fatalf("child calls = %d, want one after resume", calls)
	}
}

func TestPauseGateWaitWakesImmediatelyOnReopen(t *testing.T) {
	gate := NewPauseGate()
	gate.SetPaused(false) // idempotent on an already open gate
	gate.SetPaused(true)
	done := make(chan bool, 1)
	go func() {
		done <- gate.Wait(context.Background())
	}()
	time.Sleep(20 * time.Millisecond)
	gate.SetPaused(false)
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("Wait returned false after SetPaused(false)")
		}
	case <-time.After(time.Second):
		t.Fatal("Wait did not wake when the gate reopened")
	}
	gate.SetPaused(false) // repeated close must stay a no-op
	if !gate.Wait(context.Background()) {
		t.Fatal("Wait returned false on an open gate")
	}
}

func TestPauseGateWaitAbortsImmediatelyOnCancel(t *testing.T) {
	gate := NewPauseGate()
	gate.SetPaused(true)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool, 1)
	go func() {
		done <- gate.Wait(ctx)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("Wait returned true after cancellation")
		}
	case <-time.After(time.Second):
		t.Fatal("Wait did not exit when the context was cancelled")
	}
	if gate.Wait(ctx) {
		t.Fatal("Wait returned true with an already cancelled context")
	}
}

func TestWarmPausedAbortsOnContextCancel(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	warmSource(t, dir, "one.png")

	gate := NewPauseGate()
	gate.SetPaused(true)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan WarmStats, 1)
	go func() {
		done <- Warm(ctx, WarmOptions{
			Dirs:  []string{dir},
			Cache: NewCacheAt(t.TempDir()),
			Tool:  shim,
			Pause: gate,
			Gap:   time.Millisecond,
			Logf:  func(string, ...any) {},
		})
	}()

	time.Sleep(150 * time.Millisecond)
	if calls := countCalls(t, logPath); calls != 0 {
		t.Fatalf("child calls while paused = %d, want none", calls)
	}
	cancel()
	select {
	case stats := <-done:
		if stats.Warmed != 0 {
			t.Fatalf("stats = %+v, want no warmed files after cancel", stats)
		}
	case <-time.After(time.Second):
		t.Fatal("paused warm ignored the cancelled context")
	}
	if calls := countCalls(t, logPath); calls != 0 {
		t.Fatalf("child calls after cancel = %d, want none", calls)
	}
}

func TestWarmStopsOnContextCancel(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png"} {
		warmSource(t, dir, name)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan WarmStats, 1)
	go func() {
		done <- Warm(ctx, WarmOptions{
			Dirs:  []string{dir},
			Cache: NewCacheAt(t.TempDir()),
			Tool:  shim,
			Gap:   time.Second,
			Logf:  func(string, ...any) {},
		})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for countCalls(t, logPath) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case stats := <-done:
		if stats.Warmed >= stats.Files {
			t.Fatalf("stats = %+v, want a partial pass on cancel", stats)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("warm ignored the cancelled context")
	}
}

func TestWarmCountsFailuresAndSkipsOversize(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	warmSource(t, dir, "good.png")
	warmSource(t, dir, "bad.png")
	writeLargePNG(t, filepath.Join(dir, "huge.png"), 6000, 6000)

	var summary string
	stats := Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Cache: NewCacheAt(t.TempDir()),
		Tool:  shim,
		Gap:   time.Millisecond,
		Logf:  func(format string, args ...any) { summary = format },
	})
	if stats.Files != 3 || stats.Warmed != 1 || stats.Failed != 1 || stats.Skipped != 1 {
		t.Fatalf("stats = %+v, want one warmed, one failed and one skipped", stats)
	}
	if calls := countCalls(t, logPath); calls != 2 {
		t.Fatalf("child calls = %d, want only the two accepted files", calls)
	}
	if !strings.Contains(summary, "preview cache warm") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestWarmWithoutToolIsSilentAndMissingDirectoryLogsOnce(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) { lines = append(lines, format) }
	stats := Warm(context.Background(), WarmOptions{Dirs: []string{t.TempDir()}, Cache: NewCacheAt(t.TempDir()), Logf: logf})
	if stats != (WarmStats{}) || len(lines) != 0 {
		t.Fatalf("nil tool stats = %+v, lines = %v, want silence", stats, lines)
	}
	shim, _ := warmShim(t, "fake-jpeg-bytes")
	stats = Warm(context.Background(), WarmOptions{Cache: NewCacheAt(t.TempDir()), Tool: shim, Logf: logf})
	if stats != (WarmStats{}) || len(lines) != 1 {
		t.Fatalf("missing directory stats = %+v, lines = %v, want one log", stats, lines)
	}
}

func TestWarmPreservesRecentOtherDirectoryEntries(t *testing.T) {
	shim, _ := warmShim(t, "fake-jpeg-bytes")
	dirA := t.TempDir()
	dirB := t.TempDir()
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	sourceA := warmSource(t, dirA, "a.png")
	sourceB := warmSource(t, dirB, "b.png")
	infoA, err := os.Stat(sourceA)
	if err != nil {
		t.Fatal(err)
	}
	infoB, err := os.Stat(sourceB)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{dirA, dirB} {
		stats := Warm(context.Background(), WarmOptions{
			Dirs:  []string{dir},
			Cache: cache,
			Tool:  shim,
			Gap:   time.Millisecond,
			Logf:  func(string, ...any) {},
		})
		if stats.Warmed != 1 || stats.Failed != 0 {
			t.Fatalf("warm %s stats = %+v", dir, stats)
		}
	}
	keyA := cacheKey(sourceA, infoA.ModTime().UnixNano(), infoA.Size(), WarmWidth, WarmHeight)
	keyB := cacheKey(sourceB, infoB.ModTime().UnixNano(), infoB.Size(), WarmWidth, WarmHeight)
	if _, err := os.Stat(filepath.Join(cacheDir, keyA+".jpg")); err != nil {
		t.Fatalf("second directory warm pruned earlier directory entry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, keyB+".jpg")); err != nil {
		t.Fatalf("second directory entry missing: %v", err)
	}
	entries := cacheEntries(t, cacheDir)
	if len(entries) != 2 {
		t.Fatalf("cache entries = %v, want both directory entries", entries)
	}
}

func TestWarmFillsEveryScaleAndSkipsCached(t *testing.T) {
	shim, logPath := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	source := warmSource(t, dir, "source.png")
	sizes := []PreviewSize{{Width: 204, Height: 115}, {Width: 408, Height: 230}}

	stats := Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Sizes: sizes,
		Cache: cache,
		Tool:  shim,
		Gap:   time.Millisecond,
		Logf:  func(string, ...any) {},
	})
	if stats.Files != 1 || stats.Warmed != 2 || stats.Cached != 0 || stats.Failed != 0 {
		t.Fatalf("stats = %+v, want one entry per scale", stats)
	}
	if calls := countCalls(t, logPath); calls != 2 {
		t.Fatalf("child calls = %d, want one per scale", calls)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range sizes {
		key := cacheKey(source, info.ModTime().UnixNano(), info.Size(), size.Width, size.Height)
		if _, err := os.Stat(filepath.Join(cacheDir, key+".jpg")); err != nil {
			t.Fatalf("no cache entry for %dx%d: %v", size.Width, size.Height, err)
		}
	}

	stats = Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Sizes: sizes,
		Cache: cache,
		Tool:  shim,
		Gap:   time.Millisecond,
		Logf:  func(string, ...any) {},
	})
	if stats.Cached != 2 || stats.Warmed != 0 {
		t.Fatalf("second pass stats = %+v, want both scales cached", stats)
	}
	if calls := countCalls(t, logPath); calls != 2 {
		t.Fatalf("second pass ran %d children, want none", calls-2)
	}
}

func TestWarmKeepsGapAfterFailedChild(t *testing.T) {
	shim, _ := warmShim(t, "fake-jpeg-bytes")
	dir := t.TempDir()
	warmSource(t, dir, "bad.png")
	warmSource(t, dir, "good.png")
	started := time.Now()
	stats := Warm(context.Background(), WarmOptions{
		Dirs:  []string{dir},
		Cache: NewCacheAt(t.TempDir()),
		Tool:  shim,
		Gap:   150 * time.Millisecond,
		Logf:  func(string, ...any) {},
	})
	if stats.Failed != 1 || stats.Warmed != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	if elapsed := time.Since(started); elapsed < 120*time.Millisecond {
		t.Fatalf("elapsed = %s, want the gap after the failed child too", elapsed)
	}
}

func TestWarmSizeMatchesFocalPreview(t *testing.T) {
	if WarmWidth != int(theme.WallpaperPreviewWidth) || WarmHeight != int(theme.WallpaperPreviewHeight) {
		t.Fatalf("warm size %dx%d, focal preview %dx%d", WarmWidth, WarmHeight, theme.WallpaperPreviewWidth, theme.WallpaperPreviewHeight)
	}
}
