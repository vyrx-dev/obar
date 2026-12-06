package notify

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/theme"
)

func imageData(width, height, stride, channels int32, hasAlpha bool, data []byte) []any {
	return []any{int32(width), int32(height), int32(stride), hasAlpha, int32(8), int32(channels), data}
}

func TestDecodeImageDataChannelsFour(t *testing.T) {
	data := []byte{
		0xff, 0x10, 0x20, 0x30,
		0xff, 0x10, 0x20, 0x30,
		0xff, 0x10, 0x20, 0x30,
		0xff, 0x10, 0x20, 0x30,
	}
	thumb := decodeImageDataAt(imageData(2, 2, 8, 4, true, data), 80)
	if thumb == nil {
		t.Fatal("decoded nil")
	}
	if got := thumb.Bounds().Dx(); got != int(80) {
		t.Fatalf("width = %d", got)
	}
	pixel := thumb.NRGBAAt(int(80/2), int(80/2))
	if pixel.R != 0x10 || pixel.G != 0x20 || pixel.B != 0x30 || pixel.A != 0xff {
		t.Fatalf("pixel = %+v", pixel)
	}
}

func TestDecodeImageDataChannelsThreeIsOpaque(t *testing.T) {
	data := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	thumb := decodeImageDataAt(imageData(2, 2, 6, 3, false, data), 80)
	if thumb == nil {
		t.Fatal("decoded nil")
	}
	if pixel := thumb.NRGBAAt(int(80/2), int(80/2)); pixel.A != 0xff {
		t.Fatalf("alpha = %d", pixel.A)
	}
}

func TestDecodeImageDataForcesOpaqueWhenHasAlphaFalse(t *testing.T) {
	data := []byte{
		0x00, 0xaa, 0xbb, 0xcc,
		0x00, 0xaa, 0xbb, 0xcc,
		0x00, 0xaa, 0xbb, 0xcc,
		0x00, 0xaa, 0xbb, 0xcc,
	}
	thumb := decodeImageDataAt(imageData(2, 2, 8, 4, false, data), 80)
	if thumb == nil {
		t.Fatal("decoded nil")
	}
	if pixel := thumb.NRGBAAt(int(80/2), int(80/2)); pixel.A != 0xff {
		t.Fatalf("alpha = %d", pixel.A)
	}
}

func TestDecodeImageDataRejectsMalformed(t *testing.T) {
	valid := imageData(2, 2, 8, 4, true, make([]byte, 16))
	cases := map[string]any{
		"not a struct":     "image",
		"short fields":     []any{int32(2)},
		"zero width":       imageData(0, 2, 8, 4, true, make([]byte, 16)),
		"bad stride":       imageData(2, 2, 4, 4, true, make([]byte, 16)),
		"truncated":        imageData(2, 2, 8, 4, true, make([]byte, 15)),
		"bad channels":     imageData(2, 2, 4, 2, true, make([]byte, 16)),
		"oversized pixels": imageData(4000, 3000, 16000, 4, true, make([]byte, 4)),
	}
	for name, value := range cases {
		if thumb := decodeImageDataAt(value, 80); thumb != nil {
			t.Errorf("%s decoded a thumbnail", name)
		}
	}
	if thumb := decodeImageDataAt(valid, 80); thumb == nil {
		t.Fatal("valid image rejected")
	}
}

func TestIntFieldAcceptsOnlyInt32(t *testing.T) {
	for name, value := range map[string]any{
		"int64":  int64(2),
		"uint64": uint64(2),
		"uint32": uint32(2),
		"int":    2,
	} {
		if _, ok := intField(value); ok {
			t.Errorf("%s accepted by intField", name)
		}
	}
	if width, ok := intField(int32(2)); !ok || width != 2 {
		t.Fatalf("int32 rejected: %d %v", width, ok)
	}
}

func TestDecodeImageDataRejectsNonInt32Fields(t *testing.T) {
	makeFields := func(w, h, stride, bits, channels any) []any {
		return []any{w, h, stride, true, bits, channels, make([]byte, 16)}
	}
	cases := map[string]any{
		"int64 width":    makeFields(int64(2), int32(2), int32(8), int32(8), int32(4)),
		"uint64 width":   makeFields(uint64(2), int32(2), int32(8), int32(8), int32(4)),
		"int width":      makeFields(2, int32(2), int32(8), int32(8), int32(4)),
		"uint32 bits":    makeFields(int32(2), int32(2), int32(8), uint32(8), int32(4)),
		"int64 channels": makeFields(int32(2), int32(2), int32(8), int32(8), int64(4)),
	}
	for name, value := range cases {
		if thumb := decodeImageDataAt(value, 80); thumb != nil {
			t.Errorf("%s decoded a thumbnail", name)
		}
	}
}

func TestDecodeImageDataRejectsOverflowDimensions(t *testing.T) {
	// width*height would overflow int32; the division-first guard must reject it
	// without ever forming the product.
	fields := []any{int32(100000), int32(100000), int32(400000), true, int32(8), int32(4), make([]byte, 16)}
	if thumb := decodeImageDataAt(fields, 80); thumb != nil {
		t.Fatal("overflow dimensions decoded a thumbnail")
	}
}

// FuzzDecodeImageData keeps the bounds checks honest: no input may panic and a
// returned image is always the fixed thumbnail size.
func FuzzDecodeImageData(f *testing.F) {
	f.Add(int32(2), int32(2), int32(8), int32(4), true, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	f.Add(int32(3), int32(1), int32(9), int32(3), false, make([]byte, 9))
	f.Add(int32(-1), int32(4), int32(8), int32(4), true, make([]byte, 16))
	f.Fuzz(func(t *testing.T, width, height, stride, channels int32, hasAlpha bool, data []byte) {
		thumb := decodeImageDataAt(imageData(width, height, stride, channels, hasAlpha, data), 80)
		if thumb != nil {
			bounds := thumb.Bounds()
			if bounds.Dx() != int(80) || bounds.Dy() != int(80) {
				t.Fatalf("thumbnail = %v", bounds)
			}
		}
	})
}

func TestHintsFromAcceptsAllUrgencyEncodings(t *testing.T) {
	for name, value := range map[string]any{
		"byte":   byte(2),
		"uint32": uint32(2),
		"int32":  int32(2),
	} {
		hints := hintsFrom(map[string]dbus.Variant{"urgency": dbus.MakeVariant(value)})
		if hints.Urgency != UrgencyCritical {
			t.Errorf("%s urgency = %d", name, hints.Urgency)
		}
	}
	if hints := hintsFrom(nil); hints.Urgency != UrgencyNormal {
		t.Fatalf("nil hints urgency = %d", hints.Urgency)
	}
	hints := hintsFrom(map[string]dbus.Variant{
		"category":      dbus.MakeVariant("im"),
		"resident":      dbus.MakeVariant(true),
		"transient":     dbus.MakeVariant(true),
		"image-path":    dbus.MakeVariant("firefox"),
		"desktop-entry": dbus.MakeVariant("org.example.App.desktop"),
	})
	if hints.Category != "im" || !hints.Resident || !hints.Transient ||
		hints.ImagePath != "firefox" || hints.DesktopEntry != "org.example.App.desktop" {
		t.Fatalf("hints = %+v", hints)
	}
}

func TestImagePathLoadsLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "icon.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	source := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 0x40, G: 0x80, B: 0xc0, A: 0xff})
		}
	}
	if err := png.Encode(file, source); err != nil {
		t.Fatal(err)
	}
	file.Close()

	thumb := imagePathImage("file://"+path, nil, nil, 80)
	if thumb == nil {
		t.Fatal("file image nil")
	}
	if pixel := thumb.NRGBAAt(int(80/2), int(80/2)); pixel.R != 0x40 {
		t.Fatalf("pixel = %+v", pixel)
	}
	if thumb := imagePathImage(path, nil, nil, 80); thumb == nil {
		t.Fatal("absolute path image nil")
	}
	if thumb := imagePathImage("missing-relative-name", nil, nil, 80); thumb != nil {
		t.Fatal("icon name without a resolver produced an image")
	}
}

func TestIconCacheIsBounded(t *testing.T) {
	cache := newIconCache()
	for index := 0; index < theme.NotifyIconCacheSize+3; index++ {
		name := string(rune('a' + index))
		cache.put(name, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	}
	if len(cache.order) != theme.NotifyIconCacheSize {
		t.Fatalf("cache len = %d", len(cache.order))
	}
	if _, ok := cache.get("a"); ok {
		t.Fatal("oldest icon was not evicted")
	}
}

func TestAppIconPrefersAppIconThenDesktopEntry(t *testing.T) {
	calls := make([]string, 0, 2)
	resolver := func(name string, size int32) (*image.NRGBA, bool) {
		calls = append(calls, name)
		if name != "fallback" {
			return nil, false
		}
		return image.NewNRGBA(image.Rect(0, 0, 48, 48)), true
	}
	icon := appIconImage("missing", "fallback.desktop", resolver, nil, 80)
	if icon == nil {
		t.Fatal("desktop entry fallback did not resolve")
	}
	if len(calls) != 2 || calls[1] != "fallback" {
		t.Fatalf("calls = %q", calls)
	}
}
