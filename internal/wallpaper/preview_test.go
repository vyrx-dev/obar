package wallpaper

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeJPEG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 0x30, G: 0x60, B: 0x90, A: 0xff})
		}
	}
	if err := jpeg.Encode(file, img, &jpeg.Options{Quality: 80}); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewToolArgs(t *testing.T) {
	got := previewArgs("/w/a.jpg", 204, 115)
	want := []string{
		"-limit", "memory", "128MiB", "-limit", "map", "256MiB",
		"-define", "jpeg:size=408x230",
		"/w/a.jpg", "-auto-orient", "-thumbnail", "204x115^", "-gravity", "center",
		"-extent", "204x115", "-quality", "80", "jpg:-",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestPreviewArgsMakesTheSourceAbsolute(t *testing.T) {
	abs, err := safePreviewSource("-danger:name.png")
	if err != nil {
		t.Fatalf("safePreviewSource() = %v", err)
	}
	got := previewArgs(abs, 204, 115)
	source := got[8]
	if !filepath.IsAbs(source) {
		t.Fatalf("source = %q, want an absolute path", source)
	}
	if strings.HasPrefix(source, "-") {
		t.Fatalf("source = %q, still looks like an option", source)
	}
}

func TestSafePreviewSourceFailsClosed(t *testing.T) {
	if _, err := safePreviewSource(""); err == nil {
		t.Fatal("safePreviewSource(\"\") accepted an empty source")
	}
	if _, err := safePreviewSource("   "); err == nil {
		t.Fatal("safePreviewSource accepted a blank source")
	}
}

func TestPreviewToolChildCachesOnDisk(t *testing.T) {
	shimDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "calls.log")
	fixture := filepath.Join(t.TempDir(), "fixture.jpg")
	writeJPEG(t, fixture, 204, 115)
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$PREVIEW_LOG\"\n" +
		"cat \"$PREVIEW_FIXTURE\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "magick"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+":"+os.Getenv("PATH"))
	t.Setenv("PREVIEW_LOG", logPath)
	t.Setenv("PREVIEW_FIXTURE", fixture)

	tool := NewPreviewTool()
	if tool == nil || tool.name != "magick" {
		t.Fatalf("tool = %+v, want magick", tool)
	}
	source := filepath.Join(t.TempDir(), "source.png")
	writeTestPNG(t, source, 4000, 3000, color.Black)
	cache := NewCacheAt(t.TempDir())
	for i := 0; i < 2; i++ {
		thumb, err := cache.Preview(context.Background(), source, 204, 115, tool)
		if err != nil {
			t.Fatal(err)
		}
		if bounds := thumb.Bounds(); bounds.Dx() != 204 || bounds.Dy() != 115 {
			t.Fatalf("preview = %dx%d", bounds.Dx(), bounds.Dy())
		}
	}
	// The second call is a memory hit; after clearing it, the disk copy is
	// still a hit, so the child runs exactly once.
	cache.ClearMemory()
	if _, err := cache.Preview(context.Background(), source, 204, 115, tool); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("child calls = %d (%q), want one", len(lines), lines)
	}
	for _, want := range []string{"-define jpeg:size=408x230", source, "-auto-orient", "-thumbnail 204x115^", "-quality 80", "jpg:-"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("child args %q missing %q", lines[0], want)
		}
	}
}

func TestPreviewFallbackDecodesOnlySmallSources(t *testing.T) {
	small := filepath.Join(t.TempDir(), "small.png")
	writeTestPNG(t, small, 320, 180, color.Black)
	cache := NewCacheAt(t.TempDir())
	if _, err := cache.Preview(context.Background(), small, 204, 115, nil); err != nil {
		t.Fatalf("small fallback = %v", err)
	}

	large := filepath.Join(t.TempDir(), "large.png")
	writeLargePNG(t, large, 3000, 3000)
	if _, err := cache.Preview(context.Background(), large, 204, 115, nil); !errors.Is(err, ErrSourceTooLarge) {
		t.Fatalf("large fallback error = %v, want ErrSourceTooLarge", err)
	}
}

func writeLargePNG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewGray(image.Rect(0, 0, width, height))
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

// previewShim installs a fake `magick` that runs the given body with
// $PREVIEW_LOG, $PREVIEW_LOCK and $PREVIEW_FIXTURE set, then echoes a real
// 204x115 JPEG so Render's decode succeeds.
func previewShim(t *testing.T, body string) (tool *PreviewTool, logPath string) {
	t.Helper()
	shimDir := t.TempDir()
	logPath = filepath.Join(t.TempDir(), "calls.log")
	lockPath := filepath.Join(t.TempDir(), "lock")
	fixture := filepath.Join(t.TempDir(), "fixture.jpg")
	writeJPEG(t, fixture, 204, 115)
	script := "#!/bin/sh\n" + body + "\ncat \"$PREVIEW_FIXTURE\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "magick"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+":"+os.Getenv("PATH"))
	t.Setenv("PREVIEW_LOG", logPath)
	t.Setenv("PREVIEW_LOCK", lockPath)
	t.Setenv("PREVIEW_FIXTURE", fixture)
	tool = NewPreviewTool()
	if tool == nil || tool.name != "magick" {
		t.Fatalf("tool = %+v, want the fake magick", tool)
	}
	return tool, logPath
}

func TestPreviewToolRunsOneChildAtATime(t *testing.T) {
	tool, logPath := previewShim(t, "if ! mkdir \"$PREVIEW_LOCK\" 2>/dev/null; then printf 'overlap\\n' >> \"$PREVIEW_LOG\"; fi\n"+
		"printf 'call\\n' >> \"$PREVIEW_LOG\"\nsleep 0.2\nrmdir \"$PREVIEW_LOCK\"")
	first := filepath.Join(t.TempDir(), "first.png")
	second := filepath.Join(t.TempDir(), "second.png")
	writeTestPNG(t, first, 320, 180, color.Black)
	writeTestPNG(t, second, 320, 180, color.Black)

	done := make(chan error, 2)
	for _, source := range []string{first, second} {
		go func(source string) {
			_, err := tool.Render(context.Background(), source, 204, 115)
			done <- err
		}(source)
	}
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "overlap") {
		t.Fatalf("two children overlapped: %q", data)
	}
	if calls := countCalls(t, logPath); calls != 2 {
		t.Fatalf("child calls = %d, want two serialised runs", calls)
	}
}

func TestPreviewToolCancelledWaitReturns(t *testing.T) {
	tool, logPath := previewShim(t, "printf 'call\\n' >> \"$PREVIEW_LOG\"\nsleep 0.6")
	first := filepath.Join(t.TempDir(), "first.png")
	second := filepath.Join(t.TempDir(), "second.png")
	writeTestPNG(t, first, 320, 180, color.Black)
	writeTestPNG(t, second, 320, 180, color.Black)

	firstDone := make(chan error, 1)
	go func() {
		_, err := tool.Render(context.Background(), first, 204, 115)
		firstDone <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for countCalls(t, logPath) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if _, err := tool.Render(ctx, second, 204, 115); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(started); elapsed > 300*time.Millisecond {
		t.Fatalf("cancelled wait took %s, want a prompt return", elapsed)
	}
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
}
