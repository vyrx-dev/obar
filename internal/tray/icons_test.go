package tray

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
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
	sprite := search.load(&item{iconName: "test-icon"}, 12)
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
	sprite := search.load(&item{iconName: "test-svg"}, 12)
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
	search := newIconSearch()
	sprite := search.load(&item{
		iconName:   "blue",
		iconPixmap: []Pixmap{{Width: 8, Height: 8, Data: red}},
	}, 12)
	if sprite == nil {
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
	if sprite := search.load(&item{iconName: "private", iconThemePath: themePath}, 12); sprite == nil {
		t.Fatal("IconThemePath icon did not load")
	}
	if sprite := search.load(&item{iconName: "does-not-exist"}, 12); sprite != nil {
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
	sprites := len(cache.sprites)
	order := len(cache.spriteOrder)
	cache.mu.Unlock()
	if sprites > iconCacheLimit {
		t.Fatalf("sprite cache = %d entries, want <= %d", sprites, iconCacheLimit)
	}
	if sprites == 0 {
		t.Fatal("the cache evicted every sprite")
	}
	if order != sprites {
		t.Fatalf("sprite order = %d keys for %d sprites, want one each", order, sprites)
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
