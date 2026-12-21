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

func TestResizePreviewReusesCanonicalAndHandlesSubimageOrigin(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 204, 115))
	for y := 0; y < 115; y++ {
		for x := 0; x < 204; x++ {
			source.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 7, A: 0xff})
		}
	}
	if got := ResizePreview(source, 204, 115); got != source {
		t.Fatal("1x matching dimensions copied the canonical image")
	}
	wide := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 300; x++ {
			wide.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 3, A: 0xff})
		}
	}
	sub := wide.SubImage(image.Rect(40, 30, 40+204, 30+115)).(*image.RGBA)
	resized := ResizePreview(sub, 204, 115)
	if resized == sub {
		t.Fatal("nonzero-origin subimage was returned directly")
	}
	if resized.Bounds() != image.Rect(0, 0, 204, 115) {
		t.Fatalf("resized bounds = %v", resized.Bounds())
	}
	if got := resized.RGBAAt(0, 0); got.R != 40 || got.G != 30 || got.B != 3 {
		t.Fatalf("resized origin pixel = %+v, want source at (40,30)", got)
	}
	if got := resized.RGBAAt(203, 114); got.R != 243 || got.G != 144 {
		t.Fatalf("resized last pixel = %+v, want source at (243,144)", got)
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
