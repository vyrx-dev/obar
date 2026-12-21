package wallpaper

import (
	"bytes"
	"context"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheWritesReadsAndInvalidates(t *testing.T) {
	cacheDir := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 200, 100, color.Black)
	cache := NewCacheAt(cacheDir)
	cache.logf = t.Logf
	thumb, err := cache.Preview(context.Background(), source, 160, 90, nil)
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Bounds().Dx() != 160 || thumb.Bounds().Dy() != 90 {
		t.Fatalf("bounds = %v", thumb.Bounds())
	}
	entries := cacheEntries(t, cacheDir)
	if len(entries) != 1 || !strings.HasSuffix(entries[0], ".jpg") {
		t.Fatalf("cache entries = %v", entries)
	}
	file, err := os.Open(filepath.Join(cacheDir, entries[0]))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 160 || decoded.Bounds().Dy() != 90 {
		t.Fatalf("cached JPEG bounds = %v", decoded.Bounds())
	}

	if _, err := cache.Preview(context.Background(), source, 160, 90, nil); err != nil {
		t.Fatal(err)
	}
	if entries := cacheEntries(t, cacheDir); len(entries) != 1 {
		t.Fatalf("cache hit wrote a second entry: %v", entries)
	}

	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(source, future, future); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Preview(context.Background(), source, 160, 90, nil); err != nil {
		t.Fatal(err)
	}
	if entries := cacheEntries(t, cacheDir); len(entries) != 2 {
		t.Fatalf("changed mtime did not miss: %v", entries)
	}
}

func TestCacheUnwritableFallsBackToMemory(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 40, 30, color.Black)
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := NewCacheAt(filepath.Join(blocker, "wallpapers"))
	logged := 0
	cache.logf = func(string, ...any) { logged++ }
	for i := 0; i < 2; i++ {
		if _, err := cache.Preview(context.Background(), source, 80, 45, nil); err != nil {
			t.Fatal(err)
		}
	}
	if logged != 1 {
		t.Fatalf("logged %d times, want once", logged)
	}
}

func TestCacheClearMemoryKeepsDisk(t *testing.T) {
	cacheDir := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 40, 30, color.Black)
	cache := NewCacheAt(cacheDir)
	if _, err := cache.Preview(context.Background(), source, 20, 15, nil); err != nil {
		t.Fatal(err)
	}
	cache.ClearMemory()
	cache.mu.Lock()
	entries := len(cache.memory)
	cache.mu.Unlock()
	if entries != 0 {
		t.Fatalf("ClearMemory left %d entries", entries)
	}
	if got := cacheEntries(t, cacheDir); len(got) != 1 {
		t.Fatalf("ClearMemory removed the disk cache: %v", got)
	}
}

func TestCacheMemoryIsBoundedLRU(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 80, 45, color.Black)
	cache := NewCacheAt(t.TempDir())
	for width := 10; width < 10+cacheCapacity+4; width++ {
		if _, err := cache.Preview(context.Background(), source, width, 45, nil); err != nil {
			t.Fatal(err)
		}
	}
	cache.mu.Lock()
	entries, order := len(cache.memory), cache.order.Len()
	cache.mu.Unlock()
	if entries != cacheCapacity || order != cacheCapacity {
		t.Fatalf("memory entries = %d (order %d), want the %d-entry cap", entries, order, cacheCapacity)
	}
	// A hit moves the entry to the front instead of growing the set.
	cache.mu.Lock()
	front := cache.order.Front().Value.(*cacheEntry).key
	cache.mu.Unlock()
	if _, err := cache.Preview(context.Background(), source, 20, 45, nil); err != nil {
		t.Fatal(err)
	}
	cache.mu.Lock()
	newFront := cache.order.Front().Value.(*cacheEntry).key
	entries = len(cache.memory)
	cache.mu.Unlock()
	if newFront == front {
		t.Fatal("a cache hit did not move the entry to the LRU front")
	}
	if entries != cacheCapacity {
		t.Fatalf("hit grew the cache to %d entries", entries)
	}
}

func cacheEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestCacheRejectsDimensionMismatch(t *testing.T) {
	cacheDir := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 200, 100, color.Black)
	cache := NewCacheAt(cacheDir)

	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	key := cacheKey(source, info.ModTime().UnixNano(), info.Size(), 160, 90)
	// A stale cache file with the wrong dimensions must be regenerated, not
	// trusted.
	writeJPEG(t, filepath.Join(cacheDir, key+".jpg"), 40, 20)

	thumb, err := cache.Preview(context.Background(), source, 160, 90, nil)
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Bounds().Dx() != 160 || thumb.Bounds().Dy() != 90 {
		t.Fatalf("preview bounds = %v, want 160x90", thumb.Bounds())
	}
	data, err := os.ReadFile(filepath.Join(cacheDir, key+".jpg"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 160 || cfg.Height != 90 {
		t.Fatalf("cached file after regenerate = %dx%d, want 160x90", cfg.Width, cfg.Height)
	}
}

func TestCachePreviewCanonicalCheckedRejectsChangedSources(t *testing.T) {
	cacheDir := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 80, 45, color.Black)
	info, err := os.Lstat(source)
	if err != nil {
		t.Fatal(err)
	}
	cache := NewCacheAt(cacheDir)
	if _, err := cache.PreviewCanonicalChecked(context.Background(), source, info.Size(), info.ModTime().UnixNano(), nil); err != nil {
		t.Fatalf("matching source rejected: %v", err)
	}
	if _, err := cache.PreviewCanonicalChecked(context.Background(), source, info.Size()+1, info.ModTime().UnixNano(), nil); err == nil {
		t.Fatal("changed size was not rejected")
	}
	if _, err := cache.PreviewCanonicalChecked(context.Background(), source, info.Size(), info.ModTime().UnixNano()+1, nil); err == nil {
		t.Fatal("changed mtime was not rejected")
	}
	link := filepath.Join(filepath.Dir(source), "link.png")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	linkInfo, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cache.PreviewCanonicalChecked(context.Background(), link, linkInfo.Size(), linkInfo.ModTime().UnixNano(), nil); err == nil {
		t.Fatal("symlink preview source was accepted")
	}
}

func TestCachePruneDropsUnkeptFiles(t *testing.T) {
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	for _, name := range []string{"aaa", "bbb", "ccc"} {
		if err := os.WriteFile(filepath.Join(cacheDir, name+".jpg"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A non-.jpg file must be left alone.
	if err := os.WriteFile(filepath.Join(cacheDir, "keep.tmp"), []byte("tmp"), 0o644); err != nil {
		t.Fatal(err)
	}

	cache.Prune(map[string]struct{}{"ccc": {}}, maxDiskCacheBytes)

	entries := cacheEntries(t, cacheDir)
	if len(entries) != 2 {
		t.Fatalf("entries after prune = %v, want ccc.jpg and keep.tmp", entries)
	}
	for _, entry := range entries {
		if entry != "ccc.jpg" && entry != "keep.tmp" {
			t.Fatalf("unexpected entry %q after prune", entry)
		}
	}
}

func TestCachePruneDeletesOldestUntilUnderBudget(t *testing.T) {
	cacheDir := t.TempDir()
	cache := NewCacheAt(cacheDir)
	now := time.Now()
	// aaa is oldest, ccc newest; each is 4 bytes.
	for i, name := range []string{"aaa", "bbb", "ccc"} {
		path := filepath.Join(cacheDir, name+".jpg")
		if err := os.WriteFile(path, []byte("1234"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	// Budget of 8 bytes keeps only the two newest files.
	cache.Prune(nil, 8)

	entries := cacheEntries(t, cacheDir)
	if len(entries) != 2 || entries[0] != "bbb.jpg" || entries[1] != "ccc.jpg" {
		t.Fatalf("entries after size prune = %v, want [bbb.jpg ccc.jpg]", entries)
	}
}
