package wallpaper

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestThumbnailCentreCropsToSixteenByNine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wide.png")
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if x < 100 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	writeImagePNG(t, path, img)

	thumb, err := Thumbnail(path, 160, 90)
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Bounds() != image.Rect(0, 0, 160, 90) {
		t.Fatalf("bounds = %v", thumb.Bounds())
	}
	left := thumb.RGBAAt(10, 45)
	right := thumb.RGBAAt(150, 45)
	if left.R < 200 || left.B > 30 {
		t.Fatalf("left pixel = %+v", left)
	}
	if right.B < 200 || right.R > 30 {
		t.Fatalf("right pixel = %+v", right)
	}
}

func TestThumbnailCropsPortrait(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portrait.png")
	img := image.NewRGBA(image.Rect(0, 0, 100, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, color.RGBA{G: 255, A: 255})
		}
	}
	writeImagePNG(t, path, img)
	thumb, err := Thumbnail(path, 320, 180)
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Bounds() != image.Rect(0, 0, 320, 180) {
		t.Fatalf("bounds = %v", thumb.Bounds())
	}
}

func TestThumbnailErrors(t *testing.T) {
	if _, err := Thumbnail("missing.png", 160, 90); err == nil {
		t.Fatal("expected a missing-file error")
	}
	path := filepath.Join(t.TempDir(), "tiny.png")
	writeTestPNG(t, path, 4, 4, color.Black)
	if _, err := Thumbnail(path, 0, 90); err == nil {
		t.Fatal("expected a bad-size error")
	}
}

func writeImagePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
