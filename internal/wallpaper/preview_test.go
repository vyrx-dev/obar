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
	if tool == nil || tool.Name() != "magick" {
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
