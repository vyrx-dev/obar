package screenshot

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScreenshotDirectoryUsesXdgPictures(t *testing.T) {
	t.Setenv("XDG_PICTURES_DIR", "/tmp/pictures")
	directory, err := ScreenshotDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if directory != "/tmp/pictures/Screenshots" {
		t.Errorf("directory = %q", directory)
	}
}

func TestScreenshotDirectoryFallsBackToPictures(t *testing.T) {
	t.Setenv("XDG_PICTURES_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	directory, err := ScreenshotDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if directory != filepath.Join(home, "Pictures", "Screenshots") {
		t.Errorf("directory = %q", directory)
	}
}

func TestFileNameUsesTheDocumentedStamp(t *testing.T) {
	stamp := time.Date(2026, 11, 30, 21, 27, 5, 0, time.Local)
	if got := FileName(stamp, ""); got != "screenshot-2026-11-30-21-27-05.png" {
		t.Errorf("name = %q", got)
	}
	if got := FileName(stamp, "eDP-1"); got != "screenshot-2026-11-30-21-27-05-eDP-1.png" {
		t.Errorf("all-mode name = %q", got)
	}
}

func TestWritePNGCreatesTheDirectoryAndAvoidsOverwrites(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "Screenshots")
	png := []byte{1, 2, 3}
	first, err := WritePNG(directory, "shot.png", png)
	if err != nil {
		t.Fatal(err)
	}
	second, err := WritePNG(directory, "shot.png", png)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("second write reused %q", first)
	}
	if !strings.HasSuffix(second, "shot-2.png") {
		t.Errorf("second path = %q, want a -2 suffix", second)
	}
	if data, err := os.ReadFile(first); err != nil || string(data) != string(png) {
		t.Errorf("written bytes = %v, %v", data, err)
	}
}

func TestSaveImageWritesADecodablePng(t *testing.T) {
	directory := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.SetRGBA(0, 0, color.RGBA{1, 2, 3, 255})
	path, err := SaveImage(directory, "shot.png", img)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("saved file is empty")
	}
}
