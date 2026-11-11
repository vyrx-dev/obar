package artwork

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	source := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 0x80, A: 0xff})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func TestLoadFileURI(t *testing.T) {
	data := encodePNG(t, 200, 120)
	path := filepath.Join(t.TempDir(), "cover.png")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write cover: %v", err)
	}

	loader := NewLoader()
	cover, ok := loader.Load("file://"+path, 104)
	if !ok || cover == nil {
		t.Fatal("file:// cover did not load")
	}
	if bounds := cover.Bounds(); bounds.Dx() != 104 || bounds.Dy() != 104 {
		t.Fatalf("cover bounds = %v, want 104x104", bounds)
	}
}

func TestLoadDataURI(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(encodePNG(t, 64, 64))
	cover, ok := NewLoader().Load("data:image/png;base64,"+payload, 96)
	if !ok || cover == nil || cover.Bounds().Dx() != 96 {
		t.Fatalf("data URI cover = %v (ok=%v)", cover, ok)
	}
}

func TestLoadAcceptsAnEmptyDataURIHeader(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(encodePNG(t, 32, 32))
	cover, ok := NewLoader().Load("data:;base64,"+payload, 104)
	if !ok || cover == nil {
		t.Fatal("a data URI without a MIME type did not load")
	}
}

func TestBrokenArtFallsBack(t *testing.T) {
	directory := t.TempDir()
	broken := filepath.Join(directory, "broken.png")
	if err := os.WriteFile(broken, []byte("not an image"), 0o600); err != nil {
		t.Fatalf("write broken cover: %v", err)
	}
	oversized := filepath.Join(directory, "huge.png")
	if err := os.WriteFile(oversized, encodePNG(t, 5000, 5000), 0o600); err != nil {
		t.Fatalf("write huge cover: %v", err)
	}

	loader := NewLoader()
	tests := []struct {
		name string
		uri  string
	}{
		{"empty", ""},
		{"missing file", "file://" + filepath.Join(directory, "absent.png")},
		{"broken file", "file://" + broken},
		{"over the pixel cap", "file://" + oversized},
		{"unsupported scheme", "ftp://example.invalid/cover.png"},
		{"deferred http art", "https://example.invalid/cover.png"},
		{"empty data", "data:image/png;base64,"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cover, ok := loader.Load(test.uri, 104)
			if ok || cover != nil {
				t.Fatalf("Load(%q) = %v (ok=%v), want the placeholder", test.uri, cover, ok)
			}
		})
	}
}

func TestThumbnailCentreCrops(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 0xff, G: 0, B: 0, A: 0xff})
		}
	}
	cover := thumbnail(source, 104)
	if bounds := cover.Bounds(); bounds.Dx() != 104 || bounds.Dy() != 104 {
		t.Fatalf("thumbnail bounds = %v", bounds)
	}
	if pixel := cover.NRGBAAt(52, 52); pixel.R != 0xff || pixel.G != 0 {
		t.Fatalf("centre pixel = %+v, want the source red", pixel)
	}
}
