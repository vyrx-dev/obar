package notify

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
	xdraw "golang.org/x/image/draw"

	"github.com/vyrx-dev/obar/internal/theme"
)

// IconResolver loads a named freedesktop icon at a pixel size. Production
// injects internal/tray.NamedIcon so the notification icon path shares the
// tray's theme search and rasteriser; tests inject a fixture.
type IconResolver func(name string, size int32) (*image.NRGBA, bool)

const (
	maxImagePixels = 8_000_000
	maxImageBytes  = 16 << 20
)

type hintValues struct {
	Urgency      Urgency
	Category     string
	Resident     bool
	Transient    bool
	ImagePath    string
	DesktopEntry string
	ImageData    *image.NRGBA
}

// hintsFrom decodes the freedesktop hints obar understands. Unknown hints,
// sounds and markup are ignored on purpose.
func hintsFrom(raw map[string]dbus.Variant) hintValues {
	hints := hintValues{Urgency: UrgencyNormal}
	if raw == nil {
		return hints
	}
	if variant, ok := raw["urgency"]; ok {
		hints.Urgency = urgencyValue(variant.Value())
	}
	if variant, ok := raw["category"]; ok {
		hints.Category, _ = variantValue(variant).(string)
	}
	if variant, ok := raw["resident"]; ok {
		hints.Resident, _ = variantValue(variant).(bool)
	}
	if variant, ok := raw["transient"]; ok {
		hints.Transient, _ = variantValue(variant).(bool)
	}
	if variant, ok := raw["image-path"]; ok {
		hints.ImagePath, _ = variantValue(variant).(string)
	}
	if hints.ImagePath == "" {
		if variant, ok := raw["image_path"]; ok {
			hints.ImagePath, _ = variantValue(variant).(string)
		}
	}
	if variant, ok := raw["desktop-entry"]; ok {
		hints.DesktopEntry, _ = variantValue(variant).(string)
	}
	if variant, ok := raw["image-data"]; ok {
		hints.ImageData = decodeImageData(variantValue(variant))
	}
	if hints.ImageData == nil {
		if variant, ok := raw["icon_data"]; ok {
			hints.ImageData = decodeImageData(variantValue(variant))
		}
	}
	return hints
}

func variantValue(variant dbus.Variant) any {
	return variant.Value()
}

func urgencyValue(value any) Urgency {
	switch typed := value.(type) {
	case byte:
		return clampUrgency(Urgency(typed))
	case uint32:
		return clampUrgency(Urgency(typed))
	case uint64:
		return clampUrgency(Urgency(uint8(typed)))
	case int32:
		return clampUrgency(Urgency(int8(typed)))
	case int64:
		return clampUrgency(Urgency(int8(typed)))
	}
	return UrgencyNormal
}

func clampUrgency(urgency Urgency) Urgency {
	if urgency > UrgencyCritical {
		return UrgencyCritical
	}
	return urgency
}

// decodeImageData reads the (iiibiiay) image-data hint. Channels 4 keep the
// ARGB32 byte order from the specification; channels 3 are opaque RGB. A
// malformed stride, a truncated buffer or an oversized image yields nil rather
// than a corrupt toast.
func decodeImageData(value any) *image.NRGBA {
	fields, ok := value.([]any)
	if !ok || len(fields) != 7 {
		return nil
	}
	width, okWidth := intField(fields[0])
	height, okHeight := intField(fields[1])
	stride, okStride := intField(fields[2])
	hasAlpha, _ := fields[3].(bool)
	bitsPerSample, okBits := intField(fields[4])
	channels, okChannels := intField(fields[5])
	data, okData := fields[6].([]byte)
	if !okWidth || !okHeight || !okStride || !okBits || !okChannels || !okData {
		return nil
	}
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxImagePixels {
		return nil
	}
	if bitsPerSample != 8 || (channels != 3 && channels != 4) {
		return nil
	}
	if stride < width*channels || int64(stride)*int64(height) > int64(len(data)) || len(data) > maxImageBytes {
		return nil
	}
	source := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		row := data[y*stride:]
		for x := 0; x < width; x++ {
			pixel := row[x*channels:]
			var red, green, blue, alpha byte
			if channels == 4 {
				alpha, red, green, blue = pixel[0], pixel[1], pixel[2], pixel[3]
				if !hasAlpha {
					alpha = 0xff
				}
			} else {
				red, green, blue, alpha = pixel[0], pixel[1], pixel[2], 0xff
			}
			source.SetNRGBA(x, y, color.NRGBA{R: red, G: green, B: blue, A: alpha})
		}
	}
	return squareThumbnail(source)
}

func intField(value any) (int, bool) {
	switch typed := value.(type) {
	case int32:
		return int(typed), true
	case uint32:
		return int(typed), true
	case int64:
		return int(typed), true
	case uint64:
		return int(typed), true
	case int:
		return typed, true
	}
	return 0, false
}

// squareThumbnail centre-crops the largest square and scales it to the 48 px
// icon budget once, so a repaint never touches the source image again.
func squareThumbnail(source image.Image) *image.NRGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil
	}
	side := width
	if height < side {
		side = height
	}
	cropX := bounds.Min.X + (width-side)/2
	cropY := bounds.Min.Y + (height-side)/2
	target := image.NewNRGBA(image.Rect(0, 0, theme.NotifyIconSize, theme.NotifyIconSize))
	xdraw.ApproxBiLinear.Scale(target, target.Bounds(), source,
		image.Rect(cropX, cropY, cropX+side, cropY+side), xdraw.Src, nil)
	return target
}

// loadImageFile decodes a local image path with a pixel and byte cap. Remote
// URLs are never fetched: image-path is a file URI, an absolute path or an icon
// name in v1.
func loadImageFile(path string) *image.NRGBA {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxImageBytes {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil || config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > maxImagePixels {
		return nil
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil
	}
	decoded, _, err := image.Decode(file)
	if err != nil {
		return nil
	}
	return squareThumbnail(decoded)
}

// imagePathImage resolves the image-path hint: a file URI, an absolute path or
// an icon name.
func imagePathImage(value string, resolver IconResolver, cache *iconCache) *image.NRGBA {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "file://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Path == "" {
			return nil
		}
		return loadImageFile(parsed.Path)
	}
	if strings.HasPrefix(value, "/") {
		return loadImageFile(value)
	}
	return cachedIcon(resolver, cache, value)
}

// appIconImage follows the fallback order app_icon, then the desktop-entry
// base name. Both are icon names, never paths.
func appIconImage(appIcon, desktopEntry string, resolver IconResolver, cache *iconCache) *image.NRGBA {
	for _, name := range []string{appIcon, desktopEntryName(desktopEntry)} {
		if icon := cachedIcon(resolver, cache, name); icon != nil {
			return icon
		}
	}
	return nil
}

func desktopEntryName(entry string) string {
	entry = strings.TrimSpace(entry)
	entry = strings.TrimSuffix(entry, ".desktop")
	return entry
}

func cachedIcon(resolver IconResolver, cache *iconCache, name string) *image.NRGBA {
	name = strings.TrimSpace(name)
	if name == "" || resolver == nil {
		return nil
	}
	if cache != nil {
		if icon, ok := cache.get(name); ok {
			return icon
		}
	}
	icon, ok := resolver(name, theme.NotifyIconSize)
	if !ok || icon == nil {
		return nil
	}
	thumb := squareThumbnail(icon)
	if thumb != nil && cache != nil {
		cache.put(name, thumb)
	}
	return thumb
}

// iconCache is a small FIFO of resolved app icons. Eight 48x48 NRGBA sprites
// cost 72 kB, so repeated notifications from one application never re-read the
// icon theme.
type iconCache struct {
	mu      sync.Mutex
	order   []string
	sprites map[string]*image.NRGBA
}

func newIconCache() *iconCache {
	return &iconCache{sprites: make(map[string]*image.NRGBA)}
}

func (c *iconCache) get(name string) (*image.NRGBA, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	icon, ok := c.sprites[name]
	return icon, ok
}

func (c *iconCache) put(name string, icon *image.NRGBA) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.sprites[name]; exists {
		return
	}
	if len(c.order) >= theme.NotifyIconCacheSize {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.sprites, oldest)
	}
	c.order = append(c.order, name)
	c.sprites[name] = icon
}

func (c *iconCache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.order)
}
