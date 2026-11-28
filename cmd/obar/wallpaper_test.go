package main

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/wallpaper"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestWallpaperPickerOpensOnlyOnEmptyBackgroundMiddlePress(t *testing.T) {
	if !wallpaperPickerPress(wl.BtnMiddle, true) {
		t.Fatal("middle press on empty background did not open the picker")
	}
	for _, test := range []struct {
		name  string
		btn   uint32
		empty bool
	}{
		{"left empty", wl.BtnLeft, true},
		{"right empty", wl.BtnRight, true},
		{"middle module", wl.BtnMiddle, false},
	} {
		if wallpaperPickerPress(test.btn, test.empty) {
			t.Fatalf("%s opened the picker", test.name)
		}
	}
	// The other empty-background gestures keep their own buttons.
	if !layoutEditorPress(wl.BtnRight, true) {
		t.Fatal("the right-click editor stopped working")
	}
	if layoutEditorPress(wl.BtnMiddle, true) {
		t.Fatal("the middle press opened the editor")
	}
}

func TestOnlyDismissedCardConsumesTheWallpaperPress(t *testing.T) {
	if !onlyDismissedCard(false, false, false, false, false, false, false, false, false, true) {
		t.Fatal("the open picker did not consume the dismissing press")
	}
}

func writeTestWallpaper(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := 0; y < 36; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0x40, A: 0xff})
		}
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatalf("encode %s: %v", name, err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close %s: %v", name, err)
	}
	return path
}

func TestScanWallpapersReportsPagesThenDone(t *testing.T) {
	dir := t.TempDir()
	writeTestWallpaper(t, dir, "b.png")
	writeTestWallpaper(t, dir, "a.png")
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}

	var pages [][]wallpaper.File
	done := false
	scanWallpapers(context.Background(), []string{dir}, 7, func(result wallpaperScanResult) bool {
		if result.generation != 7 {
			t.Fatalf("generation = %d, want 7", result.generation)
		}
		if result.done {
			done = true
			return true
		}
		pages = append(pages, result.files)
		return true
	})
	if !done {
		t.Fatal("the scan never reported a done result")
	}
	if len(pages) != 1 || len(pages[0]) != 2 {
		t.Fatalf("pages = %+v, want one page of two images", pages)
	}
	if pages[0][0].Name != "a.png" || pages[0][1].Name != "b.png" {
		t.Fatalf("page order = %q,%q, want a.png then b.png", pages[0][0].Name, pages[0][1].Name)
	}
}

func TestScanWallpapersStopsWhenTheCardCloses(t *testing.T) {
	dir := t.TempDir()
	writeTestWallpaper(t, dir, "a.png")
	writeTestWallpaper(t, dir, "b.png")
	emitted := 0
	scanWallpapers(context.Background(), []string{dir}, 1, func(wallpaperScanResult) bool {
		emitted++
		return false
	})
	if emitted != 1 {
		t.Fatalf("emitted %d results after emit returned false, want 1", emitted)
	}
}

func TestLoadWallpaperThumbnailUsesTheAskedSize(t *testing.T) {
	dir := t.TempDir()
	path := writeTestWallpaper(t, dir, "wide.png")
	cache := wallpaper.NewCacheAt(t.TempDir())
	thumb, err := decodeWallpaperThumbnail(context.Background(), cache, nil, menu.WallpaperNeed{Path: path, Width: 159, Height: 90})
	if err != nil {
		t.Fatalf("thumbnail = %v", err)
	}
	if thumb == nil {
		t.Fatal("thumbnail is nil")
	}
	if bounds := thumb.Bounds(); bounds.Dx() != 159 || bounds.Dy() != 90 {
		t.Fatalf("thumbnail = %dx%d, want 159x90", bounds.Dx(), bounds.Dy())
	}
}

func TestWallpaperPreviewWorkerDropsSupersededGenerations(t *testing.T) {
	out := make(chan wallpaperThumbResult, 4)
	worker := newWallpaperPreviewWorker(func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error) {
		return nil, nil
	}, out)
	worker.setGeneration(1)
	worker.request(1, menu.WallpaperNeed{Path: "a"})
	select {
	case <-out:
	case <-time.After(2 * time.Second):
		t.Fatal("the current generation was not decoded")
	}

	worker.setGeneration(2)
	worker.request(1, menu.WallpaperNeed{Path: "stale"})
	select {
	case result := <-out:
		t.Fatalf("a stale generation produced %+v", result)
	case <-time.After(100 * time.Millisecond):
	}
	worker.request(2, menu.WallpaperNeed{Path: "fresh"})
	select {
	case result := <-out:
		if result.need.Path != "fresh" {
			t.Fatalf("worker returned %q, want fresh", result.need.Path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the fresh generation was not decoded")
	}
}

func TestWallpaperApplyGateSerialisesPerOutput(t *testing.T) {
	gate := newWallpaperApplyGate()
	if !gate.begin("eDP-1") {
		t.Fatal("the first apply for an output was refused")
	}
	if gate.begin("eDP-1") {
		t.Fatal("a second apply started while the first was in flight")
	}
	if !gate.begin("HDMI-A-1") {
		t.Fatal("another output was blocked by the first apply")
	}
	gate.finish("eDP-1")
	if !gate.begin("eDP-1") {
		t.Fatal("the output stayed blocked after the apply finished")
	}
}

func TestWallpaperMenuCardsKeepScanOrder(t *testing.T) {
	files := []wallpaper.File{
		{Path: "/w/b.jpg", Name: "b.jpg"},
		{Path: "/w/a.jpg", Name: "a.jpg"},
	}
	cards := wallpaperMenuCards(files)
	if len(cards) != 2 || cards[0].Path != "/w/b.jpg" || cards[1].Name != "a.jpg" {
		t.Fatalf("cards = %+v, want the scan order", cards)
	}
}
