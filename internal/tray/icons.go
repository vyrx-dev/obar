package tray

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/vyrx-dev/obar/internal/svgicon"
)

// iconSizes is the search order for raster icons, largest first so a 2x output
// still gets a sharp 12 px sprite.
var iconSizes = []string{"256x256", "128x128", "64x64", "48x48", "32x32", "24x24", "22x22", "16x16"}

var iconContexts = []string{"apps", "status", "panel"}

var iconThemes = []string{"hicolor", "Adwaita", "breeze", "breeze-dark", "Papirus", "Papirus-Dark"}

// iconCacheLimit bounds the ready sprites and the remembered misses together.
// Tray applications can churn icon names over a long session, so the cache
// evicts the oldest key instead of growing without limit.
const iconCacheLimit = 128

// maxTrayIconPixels bounds a decoded raster icon's area (2048x2048) and
// maxTrayIconBytes bounds an icon file's size, so a hostile item cannot force
// a multi-gigabyte decode.
const (
	maxTrayIconPixels = 2048 * 2048
	maxTrayIconBytes  = 4 << 20
)

// iconCache maps an item's icon signature plus output scale to a ready 12 px
// sprite. A nil entry is a remembered miss, so a draw does not retry the disk
// every frame. One FIFO order enforces the total budget across hits and misses.
type iconCache struct {
	mu        sync.Mutex
	entries   map[string]*image.NRGBA
	order     []string
	search    iconSearch
	inFlight  map[string]struct{}
	loadSlots chan struct{}
}

func newIconCache() iconCache {
	return iconCache{
		entries:   make(map[string]*image.NRGBA),
		inFlight:  make(map[string]struct{}),
		loadSlots: make(chan struct{}, 2),
		search:    newIconSearch(),
	}
}

func (c *iconCache) named(name string, size int32) (*image.NRGBA, bool) {
	key := "name:" + name + "@" + fmt.Sprint(size)
	c.mu.Lock()
	if sprite, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return sprite, sprite == nil
	}
	c.mu.Unlock()

	sprite := c.search.loadNamed(name, int(size))
	c.mu.Lock()
	got := c.rememberLocked(key, sprite)
	c.mu.Unlock()
	return got, got == nil
}

// icon returns a ready sprite for an item at a pixel size, plus whether the
// caller should draw the placeholder instead. When onReady is non-nil (the bar
// paint path) a disk miss is loaded off the paint path and onReady is invoked
// once the sprite (or a confirmed miss) is cached, so the next paint picks it
// up without touching disk.
func (c *iconCache) icon(it *item, size int32, onReady func()) (*image.NRGBA, bool) {
	key := it.iconKey + "@" + fmt.Sprint(size)
	c.mu.Lock()
	if sprite, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return sprite, sprite == nil
	}
	c.mu.Unlock()

	pixmaps, name, themePath := it.chosenIcon()
	if len(pixmaps) > 0 {
		sprite := scalePixmap(largestPixmap(pixmaps), int(size))
		c.mu.Lock()
		got := c.rememberLocked(key, sprite)
		c.mu.Unlock()
		return got, got == nil
	}
	if name == "" {
		c.mu.Lock()
		c.rememberLocked(key, nil)
		c.mu.Unlock()
		return nil, true
	}

	if onReady == nil {
		sprite := c.search.loadFromDisk(name, themePath, int(size))
		c.mu.Lock()
		got := c.rememberLocked(key, sprite)
		c.mu.Unlock()
		return got, got == nil
	}

	c.mu.Lock()
	if sprite, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return sprite, sprite == nil
	}
	if _, inFlight := c.inFlight[key]; inFlight {
		c.mu.Unlock()
		return nil, true
	}
	select {
	case c.loadSlots <- struct{}{}:
	default:
		c.mu.Unlock()
		return nil, true
	}
	c.inFlight[key] = struct{}{}
	search := c.search
	c.mu.Unlock()

	nameCopy, themeCopy := name, themePath
	go func() {
		sprite := search.loadFromDisk(nameCopy, themeCopy, int(size))
		c.mu.Lock()
		c.rememberLocked(key, sprite)
		delete(c.inFlight, key)
		c.mu.Unlock()
		<-c.loadSlots
		onReady()
	}()
	return nil, true
}

// rememberLocked stores one entry (a sprite, or nil for a miss) and evicts the
// oldest key when the cache is full. A raced duplicate keeps the first value so
// the order slice stays one key per entry.
func (c *iconCache) rememberLocked(key string, sprite *image.NRGBA) *image.NRGBA {
	if existing, ok := c.entries[key]; ok {
		return existing
	}
	c.entries[key] = sprite
	c.order = append(c.order, key)
	for len(c.entries) > iconCacheLimit && len(c.order) > 0 {
		oldest := c.order[0]
		copy(c.order, c.order[1:])
		c.order[len(c.order)-1] = ""
		c.order = c.order[:len(c.order)-1]
		delete(c.entries, oldest)
	}
	return sprite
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
	return s.loadFromDisk(name, "", size)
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
	return s.loadFromDisk(name, themePath, size)
}

// loadFromDisk searches the icon theme for name and decodes the first usable
// candidate. All reads go through readRegularIconFile, so a FIFO, device or
// socket on the search path is skipped instead of blocking or being decoded.
func (s iconSearch) loadFromDisk(name, themePath string, size int) *image.NRGBA {
	if name == "" {
		return nil
	}
	for _, ext := range []string{".png", ".svg"} {
		for _, path := range s.candidates(name, themePath, ext) {
			data, err := readRegularIconFile(path)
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

// readRegularIconFile opens path without blocking on a FIFO/device and reads at
// most maxTrayIconBytes+1 bytes. It rejects non-regular files and oversized
// icons before they reach the decoder.
func readRegularIconFile(path string) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("%s: invalid file", path)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTrayIconBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTrayIconBytes {
		return nil, fmt.Errorf("%s: icon exceeds %d bytes", path, maxTrayIconBytes)
	}
	return data, nil
}

// validPixmap reports whether an inline ARGB32 pixmap is usable: positive
// dimensions within the pixel budget and a byte slice that can hold
// width*height*4 bytes. The arithmetic is done in int64 so an int32 width and
// height can never overflow.
func validPixmap(pixmap Pixmap) bool {
	return pixmap.Width > 0 && pixmap.Height > 0 &&
		int64(pixmap.Width) <= maxTrayIconPixels/int64(pixmap.Height) &&
		int64(len(pixmap.Data)) >= int64(pixmap.Width)*int64(pixmap.Height)*4
}

func largestPixmap(pixmaps []Pixmap) Pixmap {
	best := Pixmap{}
	var bestArea int64
	for _, pixmap := range pixmaps {
		if !validPixmap(pixmap) {
			continue
		}
		area := int64(pixmap.Width) * int64(pixmap.Height)
		if area > bestArea {
			best = pixmap
			bestArea = area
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
		// Read the header first so an oversized or corrupt image is rejected
		// before the full decode allocates width*height pixels.
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width <= 0 || config.Height <= 0 ||
			int64(config.Width) > maxTrayIconPixels/int64(config.Height) {
			return nil
		}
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
	if !validPixmap(pixmap) {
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
