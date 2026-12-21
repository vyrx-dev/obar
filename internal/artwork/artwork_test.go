package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func loadTest(t *testing.T, uri string, size int) (*image.NRGBA, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return load(ctx, uri, size)
}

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

	cover, err := loadTest(t, "file://"+path, 96)
	if err != nil || cover == nil {
		t.Fatalf("file:// cover did not load: %v", err)
	}
	if bounds := cover.Bounds(); bounds.Dx() != 96 || bounds.Dy() != 96 {
		t.Fatalf("cover bounds = %v, want 96x96", bounds)
	}
}

func TestLoadDataURI(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(encodePNG(t, 64, 64))
	cover, err := loadTest(t, "data:image/png;base64,"+payload, 96)
	if err != nil || cover == nil || cover.Bounds().Dx() != 96 {
		t.Fatalf("data URI cover = %v (err=%v)", cover, err)
	}
}

func TestLoadAcceptsAnEmptyDataURIHeader(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(encodePNG(t, 32, 32))
	cover, err := loadTest(t, "data:;base64,"+payload, 96)
	if err != nil || cover == nil {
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

	tests := []struct {
		name string
		uri  string
	}{
		{"empty", ""},
		{"missing file", "file://" + filepath.Join(directory, "absent.png")},
		{"broken file", "file://" + broken},
		{"over the pixel cap", "file://" + oversized},
		{"unsupported scheme", "ftp://example.invalid/cover.png"},
		{"insecure http", "http://example.invalid/cover.png"},
		{"remote localhost", "https://localhost/cover.png"},
		{"empty data", "data:image/png;base64,"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cover, err := loadTest(t, test.uri, 96)
			if err == nil || cover != nil {
				t.Fatalf("load(%q) = %v (err=%v), want the placeholder", test.uri, cover, err)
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
	cover := thumbnail(source, 96)
	if bounds := cover.Bounds(); bounds.Dx() != 96 || bounds.Dy() != 96 {
		t.Fatalf("thumbnail bounds = %v", bounds)
	}
	if pixel := cover.NRGBAAt(52, 52); pixel.R != 0xff || pixel.G != 0 {
		t.Fatalf("centre pixel = %+v, want the source red", pixel)
	}
}

func encodeSolidPNG(t *testing.T, fill color.NRGBA) []byte {
	t.Helper()
	source := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			source.SetNRGBA(x, y, fill)
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func TestLoaderCachesUntilRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	if err := os.WriteFile(path, encodeSolidPNG(t, color.NRGBA{R: 0xff, A: 0xff}), 0o600); err != nil {
		t.Fatalf("write red cover: %v", err)
	}
	uri := "file://" + path
	loader := NewLoader()
	request := func() *image.NRGBA {
		t.Helper()
		done := make(chan *image.NRGBA, 1)
		loader.Request(uri, 96, func(_ string, cover *image.NRGBA, ok bool) {
			if !ok {
				done <- nil
				return
			}
			done <- cover
		})
		select {
		case cover := <-done:
			if cover == nil {
				t.Fatal("cover did not load")
			}
			return cover
		case <-time.After(2 * time.Second):
			t.Fatal("request never completed")
			return nil
		}
	}
	first := request()
	if pixel := first.NRGBAAt(48, 48); pixel.R != 0xff || pixel.B != 0 {
		t.Fatalf("first cover pixel = %+v, want red", pixel)
	}

	// The cache wins even though the file on disk changed.
	if err := os.WriteFile(path, encodeSolidPNG(t, color.NRGBA{B: 0xff, A: 0xff}), 0o600); err != nil {
		t.Fatalf("write blue cover: %v", err)
	}
	cached := request()
	if cached != first {
		t.Fatal("a cache hit read the file again")
	}

	loader.Release()
	reloaded := request()
	if pixel := reloaded.NRGBAAt(48, 48); pixel.B != 0xff || pixel.R != 0 {
		t.Fatalf("cover after Release = %+v, want the new blue file", pixel)
	}
}

func TestLoaderRejectsAnOversizedLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.png")
	if err := os.WriteFile(path, bytes.Repeat([]byte{0xff}, maxSourceBytes+1), 0o600); err != nil {
		t.Fatalf("write huge file: %v", err)
	}
	if cover, err := loadTest(t, "file://"+path, 96); err == nil || cover != nil {
		t.Fatal("an oversized local file produced a cover")
	}
}

func TestDataURIEncodedLengthIsRejectedBeforeDecoding(t *testing.T) {
	payload := strings.Repeat("A", maxEncodedDataBytes+1)
	if cover, err := loadTest(t, "data:image/png;base64,"+payload, 96); err == nil || cover != nil {
		t.Fatal("an oversized encoded data URI produced a cover")
	}
}

func TestLoadRejectsFIFOQuickly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	started := time.Now()
	cover, err := loadTest(t, "file://"+path, 96)
	if err == nil || cover != nil {
		t.Fatal("a FIFO produced a cover")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("FIFO load took %s, want a prompt rejection", elapsed)
	}
}

func writeCover(t *testing.T, dir, name string, fill color.NRGBA) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, encodeSolidPNG(t, fill), 0o600); err != nil {
		t.Fatalf("write cover: %v", err)
	}
	return "file://" + path
}

func TestLoaderRequestCoalescesRapidCalls(t *testing.T) {
	uriA := "https://example.com/a.jpg"
	uriB := "https://example.com/b.jpg"
	uriC := "https://example.com/c.jpg"
	coverA := encodeSolidPNG(t, color.NRGBA{R: 0xff, A: 0xff})
	coverC := encodeSolidPNG(t, color.NRGBA{B: 0xff, A: 0xff})
	startedA := make(chan struct{})
	releaseA := make(chan struct{})

	loader := NewLoader()
	loader.fetch = func(ctx context.Context, uri string) ([]byte, error) {
		switch uri {
		case uriA:
			close(startedA)
			select {
			case <-releaseA:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return coverA, nil
		case uriC:
			return coverC, nil
		default:
			return coverA, nil
		}
	}
	delivered := make(chan string, 4)
	onDone := func(uri string, cover *image.NRGBA, ok bool) {
		if ok && cover != nil {
			delivered <- uri
		}
	}

	// A burst while A is blocked: B and C overwrite the single pending slot,
	// and superseding A cancels its context so stale A never delivers.
	loader.Request(uriA, 96, onDone)
	select {
	case <-startedA:
	case <-time.After(time.Second):
		t.Fatal("first fetch did not start")
	}
	loader.Request(uriB, 96, onDone)
	loader.Request(uriC, 96, onDone)
	close(releaseA)

	select {
	case uri := <-delivered:
		if uri != uriC {
			t.Fatalf("delivered %q, want only %q", uri, uriC)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no coalesced delivery")
	}
	select {
	case uri := <-delivered:
		t.Fatalf("unexpected extra delivery %q (superseded requests must be suppressed)", uri)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLoaderRequestDeliversCachedResult(t *testing.T) {
	dir := t.TempDir()
	uri := writeCover(t, dir, "a.png", color.NRGBA{R: 0xff, A: 0xff})

	loader := NewLoader()
	done := make(chan *image.NRGBA, 2)
	loader.Request(uri, 96, func(_ string, cover *image.NRGBA, ok bool) { done <- cover })

	select {
	case cover := <-done:
		if cover == nil {
			t.Fatal("first request returned no cover")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first request never completed")
	}

	// A second Request for the same key hits the cache and returns synchronously.
	sync := false
	loader.Request(uri, 96, func(_ string, cover *image.NRGBA, ok bool) {
		if !ok || cover == nil {
			t.Fatal("cached request returned no cover")
		}
		sync = true
	})
	if !sync {
		t.Fatal("a cached Request did not call back synchronously")
	}
}
