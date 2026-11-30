package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/screenshot"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestRegionKeyAction(t *testing.T) {
	cases := []struct {
		event wl.KeyEvent
		want  screenshot.RegionAction
	}{
		{wl.KeyEvent{Key: wl.KeyEscape}, screenshot.RegionActionCancel},
		{wl.KeyEvent{Key: wl.KeyEnter}, screenshot.RegionActionSaveAndCopy},
		{wl.KeyEvent{Key: wl.KeyC}, screenshot.RegionActionNone},
		{wl.KeyEvent{Key: wl.KeyC, Ctrl: true}, screenshot.RegionActionCopy},
		{wl.KeyEvent{Key: wl.KeyS}, screenshot.RegionActionNone},
		{wl.KeyEvent{Key: wl.KeyS, Ctrl: true}, screenshot.RegionActionSave},
		{wl.KeyEvent{Key: wl.KeyLeftCtrl, Ctrl: true}, screenshot.RegionActionNone},
		{wl.KeyEvent{Key: wl.KeyRightCtrl, Ctrl: true}, screenshot.RegionActionNone},
		{wl.KeyEvent{Key: wl.KeyBackspace}, screenshot.RegionActionNone},
	}
	for _, tc := range cases {
		if got := regionKeyAction(tc.event); got != tc.want {
			t.Errorf("key %d ctrl=%v = %v, want %v", tc.event.Key, tc.event.Ctrl, got, tc.want)
		}
	}
}

func TestRegionButtonCancels(t *testing.T) {
	if regionButtonCancels(wl.BtnLeft) {
		t.Error("left button cancels the selection")
	}
	if !regionButtonCancels(wl.BtnRight) {
		t.Error("right button does not cancel")
	}
	if !regionButtonCancels(wl.BtnMiddle) {
		t.Error("middle button does not cancel")
	}
}

func TestFinishRegionActions(t *testing.T) {
	frozen := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			frozen.SetRGBA(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	selection := screenshot.Rect{Width: 4, Height: 4}
	logicalWidth, logicalHeight := int32(8), int32(8)

	t.Run("save writes a png and no clipboard", func(t *testing.T) {
		destination := fakeClipboard(t)
		directory := filepath.Join(t.TempDir(), "Screenshots")
		path, err := finishRegion(frozen, selection, logicalWidth, logicalHeight, screenshot.RegionActionSave, directory, os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		if path == "" {
			t.Fatal("save returned no path")
		}
		png, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(png[:8]) != "\x89PNG\r\n\x1a\n" {
			t.Errorf("saved bytes are not a png")
		}
		if _, err := os.Stat(destination); !os.IsNotExist(err) {
			t.Errorf("clipboard was written during a save: %v", err)
		}
	})

	t.Run("copy writes the clipboard and no file", func(t *testing.T) {
		destination := fakeClipboard(t)
		directory := filepath.Join(t.TempDir(), "Screenshots")
		path, err := finishRegion(frozen, selection, logicalWidth, logicalHeight, screenshot.RegionActionCopy, directory, os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		if path != "" {
			t.Errorf("copy returned a path %q", path)
		}
		if _, err := os.Stat(directory); !os.IsNotExist(err) {
			t.Errorf("screenshots directory was created during a copy: %v", err)
		}
		png, err := os.ReadFile(destination)
		if err != nil {
			t.Fatal(err)
		}
		if string(png[:8]) != "\x89PNG\r\n\x1a\n" {
			t.Errorf("clipboard bytes are not a png")
		}
	})

	t.Run("save and copy writes both", func(t *testing.T) {
		destination := fakeClipboard(t)
		directory := filepath.Join(t.TempDir(), "Screenshots")
		path, err := finishRegion(frozen, selection, logicalWidth, logicalHeight, screenshot.RegionActionSaveAndCopy, directory, os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(destination)
		if err != nil {
			t.Fatal(err)
		}
		if string(saved) != string(copied) {
			t.Error("saved and copied bytes differ")
		}
	})

	t.Run("copy failure is an error", func(t *testing.T) {
		dir := t.TempDir()
		script := "#!/bin/sh\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
		if _, err := finishRegion(frozen, selection, logicalWidth, logicalHeight, screenshot.RegionActionCopy, t.TempDir(), os.Stderr); err == nil {
			t.Fatal("copy failure was ignored")
		}
	})

	t.Run("empty selection is an error", func(t *testing.T) {
		if _, err := finishRegion(frozen, screenshot.Rect{}, logicalWidth, logicalHeight, screenshot.RegionActionSave, t.TempDir(), os.Stderr); err == nil {
			t.Fatal("empty selection was accepted")
		}
	})
}

func fakeClipboard(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	destination := filepath.Join(dir, "clipboard.png")
	script := "#!/bin/sh\ncat > \"$FAKE_WL_COPY_OUT\"\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_WL_COPY_OUT", destination)
	return destination
}

func TestDrawRegionBadge(t *testing.T) {
	faces, err := loadRegionBadgeFaces(1)
	if err != nil {
		t.Skipf("badge font unavailable: %v", err)
	}
	const width, height = int32(900), int32(300)

	t.Run("empty selection shows the drag hint", func(t *testing.T) {
		pixels := filledPixels(width, height)
		drawRegionBadge(pixels, width, height, width*4, 1, faces, screenshot.Rect{}, width, height)
		if changedPixels(pixels, width, 0, 0, 500, 60) == 0 {
			t.Fatal("no badge pixels in the top-left")
		}
		if hasBrightPixel(pixels, width, 0, 0, 500, 60) {
			t.Error("empty badge drew a bright size line")
		}
	})

	t.Run("selection shows size and hint near it", func(t *testing.T) {
		pixels := filledPixels(width, height)
		selection := screenshot.Rect{X: 400, Y: 120, Width: 300, Height: 100}
		drawRegionBadge(pixels, width, height, width*4, 1, faces, selection, width, height)
		if changedPixels(pixels, width, 400, 100, 900, 300) == 0 {
			t.Fatal("no badge pixels near the selection")
		}
		if changedPixels(pixels, width, 0, 0, 100, 100) != 0 {
			t.Error("badge drew far from the selection")
		}
		if !hasBrightPixel(pixels, width, 400, 100, 900, 300) {
			t.Error("size line did not draw a bright pixel")
		}
	})

	t.Run("nil faces draw nothing", func(t *testing.T) {
		pixels := filledPixels(width, height)
		drawRegionBadge(pixels, width, height, width*4, 1, nil, screenshot.Rect{}, width, height)
		if changedPixels(pixels, width, 0, 0, width, height) != 0 {
			t.Error("badge drew without faces")
		}
	})
}

func filledPixels(width, height int32) []byte {
	pixels := make([]byte, width*height*4)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i+3] = 0xff
	}
	return pixels
}

func changedPixels(pixels []byte, width, x0, y0, x1, y1 int32) int {
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if pixels[(y*width+x)*4] != 0 {
				count++
			}
		}
	}
	return count
}

func hasBrightPixel(pixels []byte, width, x0, y0, x1, y1 int32) bool {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if pixels[(y*width+x)*4] >= 0xb0 {
				return true
			}
		}
	}
	return false
}
