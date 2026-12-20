package tray

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func isolateIconDirs(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_DATA_DIRS", filepath.Join(home, "data"))
	return filepath.Join(home, ".local", "share", "icons")
}

func writeTestPNG(t *testing.T, path string, col color.NRGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, col)
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func writeTestSVG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12">
<rect x="1" y="1" width="10" height="10" fill="#00ff00"/></svg>`
	if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNamedPNGIcon(t *testing.T) {
	icons := isolateIconDirs(t)
	writeTestPNG(t, filepath.Join(icons, "hicolor", "48x48", "apps", "test-icon.png"), color.NRGBA{R: 255, A: 255})

	search := newIconSearch()
	sprite := search.loadNamed("test-icon", 12)
	if sprite == nil {
		t.Fatal("named PNG icon did not load")
	}
	if sprite.Bounds().Dx() != 12 || sprite.Bounds().Dy() != 12 {
		t.Fatalf("sprite size = %v", sprite.Bounds())
	}
	if _, _, _, alpha := sprite.At(6, 6).RGBA(); alpha == 0 {
		t.Fatal("sprite is transparent")
	}
}

func TestNamedSVGIcon(t *testing.T) {
	icons := isolateIconDirs(t)
	writeTestSVG(t, filepath.Join(icons, "hicolor", "scalable", "apps", "test-svg.svg"))

	search := newIconSearch()
	sprite := search.loadNamed("test-svg", 12)
	if sprite == nil {
		t.Fatal("named SVG icon did not load")
	}
	if _, _, _, alpha := sprite.At(6, 6).RGBA(); alpha == 0 {
		t.Fatal("rasterised SVG is transparent")
	}
}

func TestIconPixmapWinsOverName(t *testing.T) {
	icons := isolateIconDirs(t)
	writeTestPNG(t, filepath.Join(icons, "hicolor", "48x48", "apps", "blue.png"), color.NRGBA{B: 255, A: 255})

	red := make([]byte, 8*8*4)
	for index := 0; index < len(red); index += 4 {
		red[index+0] = 255
		red[index+1] = 255
	}
	cache := newIconCache()
	it := &item{
		iconName:   "blue",
		iconPixmap: []Pixmap{{Width: 8, Height: 8, Data: red}},
	}
	it.iconKey = it.computeIconKey()
	sprite, placeholder := cache.icon(it, 12, nil)
	if sprite == nil || placeholder {
		t.Fatal("pixmap icon did not load")
	}
	redValue, _, blueValue, _ := sprite.At(6, 6).RGBA()
	if redValue <= blueValue {
		t.Fatalf("pixmap did not win: red=%d blue=%d", redValue, blueValue)
	}
}

func TestIconThemePathAndMissingIcon(t *testing.T) {
	isolateIconDirs(t)
	themePath := t.TempDir()
	writeTestPNG(t, filepath.Join(themePath, "48x48", "apps", "private.png"), color.NRGBA{G: 255, A: 255})

	search := newIconSearch()
	if sprite := search.loadFromDisk("private", themePath, 12); sprite == nil {
		t.Fatal("IconThemePath icon did not load")
	}
	if sprite := search.loadFromDisk("does-not-exist", "", 12); sprite != nil {
		t.Fatal("missing icon returned a sprite")
	}
}

func TestSpriteCacheStaysBounded(t *testing.T) {
	icons := isolateIconDirs(t)
	cache := newIconCache()
	apps := filepath.Join(icons, "hicolor", "48x48", "apps")
	for index := 0; index < iconCacheLimit+4; index++ {
		name := fmt.Sprintf("churn-%03d", index)
		writeTestPNG(t, filepath.Join(apps, name+".png"), color.NRGBA{R: 255, A: 255})
		if sprite, _ := cache.named(name, 12); sprite == nil {
			t.Fatalf("%s did not load", name)
		}
	}

	cache.mu.Lock()
	entries := len(cache.entries)
	order := len(cache.order)
	cache.mu.Unlock()
	if entries > iconCacheLimit {
		t.Fatalf("cache = %d entries, want <= %d", entries, iconCacheLimit)
	}
	if entries == 0 {
		t.Fatal("the cache evicted every entry")
	}
	if order != entries {
		t.Fatalf("order = %d keys for %d entries, want one each", order, entries)
	}
}

func TestValidPixmapRejectsInt32Overflow(t *testing.T) {
	// width*height overflows int32; the int64 division guard must reject it.
	huge := Pixmap{Width: 1 << 20, Height: 1 << 20, Data: make([]byte, 16)}
	if validPixmap(huge) {
		t.Fatal("overflowing pixmap accepted")
	}
	if got := scalePixmap(huge, 12); got != nil {
		t.Fatal("overflowing pixmap scaled")
	}
	if got := largestPixmap([]Pixmap{huge}); got.Width != 0 {
		t.Fatalf("overflowing pixmap chosen: %+v", got)
	}
	// A valid 2x2 pixmap still passes.
	ok := Pixmap{Width: 2, Height: 2, Data: make([]byte, 2*2*4)}
	if !validPixmap(ok) {
		t.Fatal("valid pixmap rejected")
	}
}

func TestReadRegularIconFileRejectsSpecialFile(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "icon.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	if data, err := readRegularIconFile(fifo); err == nil {
		t.Fatalf("FIFO read returned %d bytes without error", len(data))
	}
}

func pngHeader(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // RGBA
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(ihdr)
	_ = binary.Write(&buf, binary.BigEndian, crc.Sum32())
	return buf.Bytes()
}

func TestDecodeIconRejectsOversizedPNGDimensions(t *testing.T) {
	if got := decodeIcon(pngHeader(70000, 70000), ".png", 12); got != nil {
		t.Fatal("oversized PNG dimensions decoded")
	}
}

func TestIconCacheUnifiedCapAcrossHitsAndMisses(t *testing.T) {
	cache := newIconCache()
	sprite := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	for index := 0; index < iconCacheLimit+8; index++ {
		key := fmt.Sprintf("key-%d@12", index)
		var value *image.NRGBA
		if index%2 == 0 {
			value = sprite
		}
		cache.mu.Lock()
		cache.rememberLocked(key, value)
		cache.mu.Unlock()
	}
	cache.mu.Lock()
	entries := len(cache.entries)
	order := len(cache.order)
	cache.mu.Unlock()
	if entries != iconCacheLimit || order != iconCacheLimit {
		t.Fatalf("entries=%d order=%d, want %d each", entries, order, iconCacheLimit)
	}
	if _, ok := cache.entries["key-0@12"]; ok {
		t.Fatal("oldest key survived the unified eviction")
	}
}

func TestIconAsyncMissTriggersOnReady(t *testing.T) {
	icons := isolateIconDirs(t)
	writeTestPNG(t, filepath.Join(icons, "hicolor", "48x48", "apps", "async.png"), color.NRGBA{R: 255, A: 255})

	cache := newIconCache()
	it := &item{iconName: "async"}
	it.iconKey = it.computeIconKey()

	ready := make(chan struct{}, 1)
	icon, placeholder := cache.icon(it, 12, func() { ready <- struct{}{} })
	if icon != nil || !placeholder {
		t.Fatalf("first call = (%v, %v), want (nil, placeholder)", icon != nil, placeholder)
	}

	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("onReady never fired")
	}

	// The sprite is now cached, so the next call returns it synchronously.
	icon, placeholder = cache.icon(it, 12, nil)
	if icon == nil || placeholder {
		t.Fatalf("cached sprite = (%v, %v)", icon != nil, placeholder)
	}
}

func TestAttentionIconOnlyWhileNeedingAttention(t *testing.T) {
	attention := []Pixmap{{Width: 8, Height: 8, Data: make([]byte, 8*8*4)}}
	normal := []Pixmap{{Width: 8, Height: 8, Data: make([]byte, 8*8*4)}}
	for index := 0; index < len(attention[0].Data); index += 4 {
		attention[0].Data[index] = 255
		attention[0].Data[index+3] = 255
		normal[0].Data[index+1] = 255
		normal[0].Data[index+3] = 255
	}
	active := item{status: "Active", iconPixmap: normal, attentionIconPixmap: attention}
	if pixmaps, _, _ := active.chosenIcon(); len(pixmaps) != 1 || pixmaps[0].Data[1] != 255 {
		t.Fatal("Active item used the attention icon")
	}
	needy := item{status: "NeedsAttention", iconPixmap: normal, attentionIconPixmap: attention}
	if pixmaps, _, _ := needy.chosenIcon(); len(pixmaps) != 1 || pixmaps[0].Data[0] != 255 {
		t.Fatal("NeedsAttention item did not use the attention icon")
	}
}
