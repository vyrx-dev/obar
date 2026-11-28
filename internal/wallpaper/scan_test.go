package wallpaper

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTestPNG(t *testing.T, path string, width, height int, fill color.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, fill)
		}
	}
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

func writeTestJPEG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func writePNGHeader(t *testing.T, path string, width, height uint32) {
	t.Helper()
	var buffer bytes.Buffer
	buffer.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], width)
	binary.BigEndian.PutUint32(ihdr[4:], height)
	ihdr[8] = 8
	ihdr[9] = 6
	writePNGChunk(&buffer, "IHDR", ihdr)
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writePNGChunk(buffer *bytes.Buffer, kind string, data []byte) {
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(data)))
	buffer.Write(length[:])
	buffer.WriteString(kind)
	buffer.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(kind))
	crc.Write(data)
	var sum [4]byte
	binary.BigEndian.PutUint32(sum[:], crc.Sum32())
	buffer.Write(sum[:])
}

func TestScanFiltersSortsAndPages(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "b.png"), 4, 4, color.Black)
	writeTestJPEG(t, filepath.Join(dir, "a.jpg"))
	if err := os.WriteFile(filepath.Join(dir, "c.webp"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, filepath.Join(dir, "D.PNG"), 4, 4, color.White)
	writeTestPNG(t, filepath.Join(dir, "huge.png"), 4, 4, color.Black)
	writePNGHeader(t, filepath.Join(dir, "huge.png"), 10000, 6000)
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.png"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, filepath.Join(subdir, "nested.png"), 4, 4, color.Black)
	if err := os.Symlink(filepath.Join(dir, "a.jpg"), filepath.Join(dir, "link.jpg")); err != nil {
		t.Fatal(err)
	}

	var pages [][]File
	stats, err := Scan(context.Background(), []string{dir}, 2, func(page []File) bool {
		pages = append(pages, append([]File(nil), page...))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Candidates != 6 || stats.Skipped != 3 {
		t.Fatalf("stats = %+v", stats)
	}
	var got []string
	for _, page := range pages {
		for _, file := range page {
			got = append(got, filepath.Base(file.Path))
		}
	}
	want := []string{"D.PNG", "a.jpg", "b.png"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	if len(pages) != 2 || len(pages[0]) != 2 || len(pages[1]) != 1 {
		t.Fatalf("page shape = %v", pages)
	}
}

func TestScanRejectsOverTwentyFourMegapixels(t *testing.T) {
	dir := t.TempDir()
	writePNGHeader(t, filepath.Join(dir, "big.png"), 10000, 6000)
	writePNGHeader(t, filepath.Join(dir, "allowed.png"), 6000, 4000)
	var files []File
	stats, err := Scan(context.Background(), []string{dir}, 5, func(page []File) bool {
		files = append(files, page...)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Skipped != 1 || len(files) != 1 || filepath.Base(files[0].Path) != "allowed.png" {
		t.Fatalf("stats = %+v, files = %v", stats, files)
	}
}

func TestScanIsCancellable(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "a.png"), 4, 4, color.Black)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	emitted := false
	_, err := Scan(ctx, []string{dir}, 5, func([]File) bool {
		emitted = true
		return true
	})
	if err != context.Canceled {
		t.Fatalf("err = %v", err)
	}
	if emitted {
		t.Fatal("emitted after cancellation")
	}
}

func TestScanReturnsReadErrorForMissingDirectory(t *testing.T) {
	_, err := Scan(context.Background(), []string{filepath.Join(t.TempDir(), "missing")}, 5, func([]File) bool {
		return true
	})
	if err == nil {
		t.Fatal("expected an error")
	}
}
