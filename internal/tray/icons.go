package tray

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/vyrx-dev/obar/internal/svgicon"
)

// iconSizes is the search order for raster icons, largest first so a 2x output
// still gets a sharp 12 px sprite.
var iconSizes = []string{"256x256", "128x128", "64x64", "48x48", "32x32", "24x24", "22x22", "16x16"}

var iconContexts = []string{"apps", "status", "panel"}

var iconThemes = []string{"hicolor", "Adwaita", "breeze", "breeze-dark", "Papirus", "Papirus-Dark"}

// iconCacheLimit bounds the ready sprites and the remembered misses. Tray
// applications can churn icon names over a long session, so the cache evicts
// the oldest key instead of growing without limit.
const iconCacheLimit = 128

// iconCache maps an item's icon signature plus output scale to a ready 12 px
// sprite. A failed lookup is remembered for that signature so a draw does not
// retry every frame.
type iconCache struct {
	mu           sync.Mutex
	sprites      map[string]*image.NRGBA
	spriteOrder  []string
	missing      map[string]struct{}
	missingOrder []string
	search       iconSearch
}

func newIconCache() iconCache {
	return iconCache{
		sprites: make(map[string]*image.NRGBA),
		missing: make(map[string]struct{}),
		search:  newIconSearch(),
	}
}

func (c *iconCache) named(name string, size int32) (*image.NRGBA, bool) {
	key := "name:" + name + "@" + fmt.Sprint(size)
	c.mu.Lock()
	if sprite, ok := c.sprites[key]; ok {
		c.mu.Unlock()
		return sprite, false
	}
	if _, missing := c.missing[key]; missing {
		c.mu.Unlock()
		return nil, true
	}
	c.mu.Unlock()

	sprite := c.search.loadNamed(name, int(size))
	c.mu.Lock()
	defer c.mu.Unlock()
	if sprite == nil {
		c.rememberMissingLocked(key)
		return nil, true
	}
	return c.rememberSpriteLocked(key, sprite), false
}

func (c *iconCache) icon(it *item, size int32) (*image.NRGBA, bool) {
	key := it.iconKey + "@" + fmt.Sprint(size)
	c.mu.Lock()
	if sprite, ok := c.sprites[key]; ok {
		c.mu.Unlock()
		return sprite, false
	}
	if _, missing := c.missing[key]; missing {
		c.mu.Unlock()
		return nil, true
	}
	c.mu.Unlock()

	sprite := c.search.load(it, int(size))
	c.mu.Lock()
	defer c.mu.Unlock()
	if sprite == nil {
		c.rememberMissingLocked(key)
		return nil, true
	}
	return c.rememberSpriteLocked(key, sprite), false
}

// rememberSpriteLocked stores a loaded sprite and evicts the oldest key when
// the cache is full. A raced duplicate keeps the first sprite so the order
// slice stays one key per entry.
func (c *iconCache) rememberSpriteLocked(key string, sprite *image.NRGBA) *image.NRGBA {
	if existing, ok := c.sprites[key]; ok {
		return existing
	}
	c.sprites[key] = sprite
	c.spriteOrder = append(c.spriteOrder, key)
	for len(c.sprites) > iconCacheLimit && len(c.spriteOrder) > 0 {
		oldest := c.spriteOrder[0]
		copy(c.spriteOrder, c.spriteOrder[1:])
		c.spriteOrder[len(c.spriteOrder)-1] = ""
		c.spriteOrder = c.spriteOrder[:len(c.spriteOrder)-1]
		delete(c.sprites, oldest)
	}
	return sprite
}

// rememberMissingLocked stores one failed lookup behind the same bound, so
// churning unknown names cannot grow the miss set either.
func (c *iconCache) rememberMissingLocked(key string) {
	if _, ok := c.missing[key]; ok {
		return
	}
	c.missing[key] = struct{}{}
	c.missingOrder = append(c.missingOrder, key)
	for len(c.missing) > iconCacheLimit && len(c.missingOrder) > 0 {
		oldest := c.missingOrder[0]
		copy(c.missingOrder, c.missingOrder[1:])
		c.missingOrder[len(c.missingOrder)-1] = ""
		c.missingOrder = c.missingOrder[:len(c.missingOrder)-1]
		delete(c.missing, oldest)
	}
}

type iconSearch struct {
	bases     []string
	pixmapDir []string
}

func newIconSearch() iconSearch {
	search := iconSearch{}
	home, _ := os.UserHomeDir()
	addBase := func(path string) {
		if path != "" {
			search.bases = append(search.bases, path)
		}
	}
	addPixmap := func(path string) {
		if path != "" {
			search.pixmapDir = append(search.pixmapDir, path)
		}
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		addBase(filepath.Join(dataHome, "icons"))
		addPixmap(filepath.Join(dataHome, "pixmaps"))
	}
	dataDirs := filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))
	if len(dataDirs) == 0 {
		dataDirs = []string{"/usr/local/share", "/usr/share"}
	}
	for _, dir := range dataDirs {
		if dir != "" {
			addBase(filepath.Join(dir, "icons"))
			addPixmap(filepath.Join(dir, "pixmaps"))
		}
	}
	addBase("/run/current-system/sw/share/icons")
	if home != "" {
		addBase(filepath.Join(home, ".local", "share", "icons"))
		addBase(filepath.Join(home, ".icons"))
		// Flatpak exports merge the app's icons into a normal theme tree; the
		// per-app data dir covers apps that keep their own icon theme.
		addBase(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "icons"))
		appIcons, _ := filepath.Glob(filepath.Join(home, ".var", "app", "*", "data", "icons"))
		for _, dir := range appIcons {
			addBase(dir)
		}
	}
	addBase("/var/lib/flatpak/exports/share/icons")
	addPixmap("/usr/share/pixmaps")

	search.bases = dedupePaths(search.bases)
	search.pixmapDir = dedupePaths(search.pixmapDir)
	return search
}

func dedupePaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out
}

// NamedIcon resolves a freedesktop icon name at size pixels through the same
// theme paths as tray icons, with a shared cache. It is used by the audio card
// for application icons; an unknown name is remembered so a draw does not
// retry the filesystem every frame.
var namedIcons struct {
	once  sync.Once
	cache iconCache
}

func NamedIcon(name string, size int32) (*image.NRGBA, bool) {
	if name == "" {
		return nil, false
	}
	namedIcons.once.Do(func() { namedIcons.cache = newIconCache() })
	return namedIcons.cache.named(name, size)
}

func (s iconSearch) loadNamed(name string, size int) *image.NRGBA {
	if name == "" {
		return nil
	}
	for _, ext := range []string{".png", ".svg"} {
		for _, path := range s.candidates(name, "", ext) {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if sprite := decodeIcon(data, filepath.Ext(path), size); sprite != nil {
				return sprite
			}
		}
	}
	return nil
}

func (s iconSearch) load(it *item, size int) *image.NRGBA {
	pixmaps, name, themePath := it.chosenIcon()
	if len(pixmaps) > 0 {
		if sprite := scalePixmap(largestPixmap(pixmaps), size); sprite != nil {
			return sprite
		}
	}
	if name == "" {
		return nil
	}
	for _, ext := range []string{".png", ".svg"} {
		for _, path := range s.candidates(name, themePath, ext) {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if sprite := decodeIcon(data, filepath.Ext(path), size); sprite != nil {
				return sprite
			}
		}
	}
	return nil
}

func largestPixmap(pixmaps []Pixmap) Pixmap {
	best := Pixmap{}
	for _, pixmap := range pixmaps {
		if pixmap.Width <= 0 || pixmap.Height <= 0 || len(pixmap.Data) < int(pixmap.Width*pixmap.Height*4) {
			continue
		}
		if best.Width == 0 || pixmap.Width*pixmap.Height > best.Width*best.Height {
			best = pixmap
		}
	}
	return best
}

func (s iconSearch) candidates(name, themePath, ext string) []string {
	fileName := name
	if filepath.Ext(fileName) == "" {
		fileName += ext
	}
	if filepath.IsAbs(name) {
		if filepath.Ext(name) != "" {
			return []string{name}
		}
		return []string{name + ext}
	}

	var paths []string
	add := func(dir string) {
		if dir != "" {
			paths = append(paths, filepath.Join(dir, fileName))
		}
	}
	addTheme := func(base string) {
		for _, theme := range iconThemes {
			themeDir := filepath.Join(base, theme)
			for _, context := range iconContexts {
				for _, size := range iconSizes {
					add(filepath.Join(themeDir, size, context))
				}
				if ext == ".svg" {
					add(filepath.Join(themeDir, "scalable", context))
				}
			}
			add(themeDir)
		}
	}
	for _, base := range s.bases {
		addTheme(base)
		add(base)
	}
	for _, dir := range s.pixmapDir {
		add(dir)
	}
	if themePath != "" {
		for _, context := range iconContexts {
			for _, size := range iconSizes {
				add(filepath.Join(themePath, size, context))
				add(filepath.Join(themePath, "hicolor", size, context))
			}
			if ext == ".svg" {
				add(filepath.Join(themePath, "scalable", context))
				add(filepath.Join(themePath, "hicolor", "scalable", context))
			}
		}
		add(themePath)
	}
	return paths
}

func decodeIcon(data []byte, extension string, size int) *image.NRGBA {
	switch strings.ToLower(extension) {
	case ".png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		return svgicon.Fit(img, size)
	case ".svg":
		img := svgicon.Rasterize(data, size)
		if img == nil {
			return nil
		}
		return svgicon.Fit(img, size)
	default:
		return nil
	}
}

func scalePixmap(pixmap Pixmap, size int) *image.NRGBA {
	if pixmap.Width <= 0 || pixmap.Height <= 0 ||
		len(pixmap.Data) < int(pixmap.Width*pixmap.Height*4) {
		return nil
	}
	src := image.NewNRGBA(image.Rect(0, 0, int(pixmap.Width), int(pixmap.Height)))
	for index := 0; index < len(src.Pix); index += 4 {
		alpha := pixmap.Data[index]
		src.Pix[index+0] = pixmap.Data[index+1]
		src.Pix[index+1] = pixmap.Data[index+2]
		src.Pix[index+2] = pixmap.Data[index+3]
		src.Pix[index+3] = alpha
	}
	return svgicon.Fit(src, size)
}
