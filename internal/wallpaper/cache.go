package wallpaper

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// cacheCapacity bounds the decoded RGBA previews kept in memory. A picker page
// holds five 204×115 previews; twelve leaves room while the row moves. The
// disk JPEG cache is unbounded.
const cacheCapacity = 12

// Cache renders thumbnails once per source and size. The on-disk copy is a q80
// JPEG keyed by path, mtime, size and requested dimensions; a cache that cannot
// be written degrades to in-memory previews. The in-memory set is an LRU.
type Cache struct {
	mu          sync.Mutex
	dir         string
	memory      map[string]*list.Element
	order       *list.List
	writeFailed bool
	logOnce     sync.Once
	logf        func(string, ...any)
}

type cacheEntry struct {
	key   string
	image *image.RGBA
}

// NewCache uses $XDG_CACHE_HOME/obar/wallpapers, or the platform cache
// directory when XDG_CACHE_HOME is unset.
func NewCache() *Cache {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			base = dir
		}
	}
	if base == "" {
		return NewCacheAt("")
	}
	return NewCacheAt(filepath.Join(base, "obar", "wallpapers"))
}

// NewCacheAt is the test seam and the explicit-directory form.
func NewCacheAt(dir string) *Cache {
	return &Cache{
		dir:    dir,
		memory: make(map[string]*list.Element),
		order:  list.New(),
		logf:   log.Printf,
	}
}

// ClearMemory drops every decoded preview while leaving the disk cache alone.
// The closed picker calls it so its thumbnails return promptly.
func (c *Cache) ClearMemory() {
	c.mu.Lock()
	c.memory = make(map[string]*list.Element)
	c.order = list.New()
	c.mu.Unlock()
}

// Prune removes cached .jpg files that are not in keep (when keep is non-nil)
// and, if the remaining total still exceeds maxBytes, deletes the oldest .jpg
// files until it is under budget. Keys are the cache keys without the ".jpg"
// extension. A cache with no directory is a no-op.
func (c *Cache) Prune(keep map[string]struct{}, maxBytes int64) {
	c.prune(keep, maxBytes, false)
}

// sharedCacheRetention is how long thumbnails outside a warm pass's own keep
// set remain valid for companion shells using different wallpaper directories.
const (
	sharedCacheRetention         = 7 * 24 * time.Hour
	maxSharedCacheUnknownEntries = 2048
)

// PruneShared removes expired stale entries and enforces size/unknown-count
// budgets without deleting recent valid cache entries that another shell
// (such as opill with a different wallpaper directory) wrote to the shared
// cache directory.
func (c *Cache) PruneShared(keep map[string]struct{}, maxBytes int64) {
	c.prune(keep, maxBytes, true)
}

func (c *Cache) prune(keep map[string]struct{}, maxBytes int64, preserveRecentUnknown bool) {
	c.mu.Lock()
	dir := c.dir
	c.mu.Unlock()
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type cachedFile struct {
		name    string
		size    int64
		modTime time.Time
	}
	now := time.Now()
	var files []cachedFile
	var unknown []cachedFile
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jpg") {
			continue
		}
		name := entry.Name()
		key := strings.TrimSuffix(name, ".jpg")
		inKeep := false
		if keep != nil {
			_, inKeep = keep[key]
		}
		if keep != nil && !inKeep {
			if !preserveRecentUnknown {
				_ = os.Remove(filepath.Join(dir, name))
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			if now.Sub(info.ModTime()) > sharedCacheRetention {
				_ = os.Remove(filepath.Join(dir, name))
				continue
			}
			file := cachedFile{name: name, size: info.Size(), modTime: info.ModTime()}
			files = append(files, file)
			unknown = append(unknown, file)
			total += info.Size()
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, cachedFile{name: name, size: info.Size(), modTime: info.ModTime()})
		total += info.Size()
	}
	if preserveRecentUnknown && len(unknown) > maxSharedCacheUnknownEntries {
		sort.Slice(unknown, func(i, j int) bool { return unknown[i].modTime.Before(unknown[j].modTime) })
		removeCount := len(unknown) - maxSharedCacheUnknownEntries
		removed := make(map[string]struct{}, removeCount)
		for _, file := range unknown[:removeCount] {
			if os.Remove(filepath.Join(dir, file.name)) == nil {
				removed[file.name] = struct{}{}
				total -= file.size
			}
		}
		filtered := files[:0]
		for _, file := range files {
			if _, gone := removed[file.name]; gone {
				continue
			}
			filtered = append(filtered, file)
		}
		files = filtered
	}
	if total <= maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.Before(files[j].modTime) })
	for _, file := range files {
		if total <= maxBytes {
			break
		}
		if os.Remove(filepath.Join(dir, file.name)) == nil {
			total -= file.size
		}
	}
}

// Preview returns a cached preview, using the external tool on a miss when it
// is available. Without a tool only sources under FallbackMaxPixels are decoded
// in-process; larger ones return ErrSourceTooLarge.
func (c *Cache) Preview(ctx context.Context, path string, width, height int, tool *PreviewTool) (*image.RGBA, error) {
	return c.preview(ctx, path, width, height, nil, tool)
}

// sourceMeta identifies the scanned regular file a preview request was made
// against. When present, the cache refuses sources whose current metadata no
// longer matches before touching memory or disk.
type sourceMeta struct {
	size    int64
	modTime int64
}

func (c *Cache) preview(ctx context.Context, path string, width, height int, expected *sourceMeta, tool *PreviewTool) (*image.RGBA, error) {
	return c.cached(path, width, height, expected, func(abs string) (*image.RGBA, error) {
		if tool != nil {
			return tool.Render(ctx, abs, width, height)
		}
		file, err := os.Open(abs)
		if err != nil {
			return nil, err
		}
		config, _, err := image.DecodeConfig(file)
		file.Close()
		if err != nil {
			return nil, err
		}
		if int64(config.Width)*int64(config.Height) > FallbackMaxPixels {
			return nil, ErrSourceTooLarge
		}
		return Thumbnail(abs, width, height)
	})
}

// Warm fills the disk cache for one source out of process, skipping the
// in-process decode entirely: the child's JPEG bytes go straight to the cache
// file, so a warmed file never enters the bar's memory. It reports whether it
// rendered anything; a memory or disk hit, or a cache that cannot be written,
// is a no-op.
func (c *Cache) Warm(ctx context.Context, path string, width, height int, tool *PreviewTool) (bool, error) {
	if width <= 0 || height <= 0 {
		return false, errBadSize
	}
	if tool == nil {
		return false, ErrPreviewToolUnavailable
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return false, err
	}
	key := cacheKey(abs, info.ModTime().UnixNano(), info.Size(), width, height)

	c.mu.Lock()
	_, inMemory := c.memory[key]
	dir := c.dir
	enabled := dir != "" && !c.writeFailed
	c.mu.Unlock()
	if inMemory {
		return false, nil
	}
	if !enabled {
		return false, ErrCacheUnavailable
	}
	if _, err := os.Stat(filepath.Join(dir, key+".jpg")); err == nil {
		return false, nil
	}

	data, err := tool.RenderJPEG(ctx, abs, width, height)
	if err != nil {
		return false, err
	}
	if err := c.writeBytes(key, data); err != nil {
		return false, err
	}
	return true, nil
}

// cached resolves the key and the memory/disk layers around one generator.
func (c *Cache) cached(path string, width, height int, expected *sourceMeta, generate func(string) (*image.RGBA, error)) (*image.RGBA, error) {
	if width <= 0 || height <= 0 {
		return nil, errBadSize
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("wallpaper: preview source is not a regular file")
	}
	if expected != nil && (info.Size() != expected.size || info.ModTime().UnixNano() != expected.modTime) {
		return nil, errors.New("wallpaper: preview source changed since it was scanned")
	}
	key := cacheKey(abs, info.ModTime().UnixNano(), info.Size(), width, height)

	c.mu.Lock()
	if element, ok := c.memory[key]; ok {
		c.order.MoveToFront(element)
		cached := element.Value.(*cacheEntry).image
		c.mu.Unlock()
		return cached, nil
	}
	dir := c.dir
	enabled := dir != "" && !c.writeFailed
	c.mu.Unlock()

	if enabled {
		if data, err := os.ReadFile(filepath.Join(dir, key+".jpg")); err == nil {
			if len(data) <= maxPreviewJPEGBytes {
				if config, cfgErr := jpeg.DecodeConfig(bytes.NewReader(data)); cfgErr == nil &&
					config.Width == width && config.Height == height {
					if decoded, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
						rgba, ok := decoded.(*image.RGBA)
						if !ok {
							rgba = toRGBA(decoded)
						}
						c.store(key, rgba)
						return rgba, nil
					}
				}
			}
		}
	}

	thumb, err := generate(abs)
	if err != nil {
		return nil, err
	}
	c.store(key, thumb)
	if enabled {
		c.write(key, thumb)
	}
	return thumb, nil
}

func (c *Cache) store(key string, thumb *image.RGBA) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.memory == nil {
		c.memory = make(map[string]*list.Element)
	}
	if c.order == nil {
		c.order = list.New()
	}
	if element, ok := c.memory[key]; ok {
		element.Value.(*cacheEntry).image = thumb
		c.order.MoveToFront(element)
		return
	}
	element := c.order.PushFront(&cacheEntry{key: key, image: thumb})
	c.memory[key] = element
	for c.order.Len() > cacheCapacity {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		delete(c.memory, oldest.Value.(*cacheEntry).key)
	}
}

func (c *Cache) write(key string, thumb *image.RGBA) {
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, thumb, &jpeg.Options{Quality: 80}); err != nil {
		c.fail(err)
		return
	}
	if err := c.writeBytes(key, buffer.Bytes()); err != nil {
		c.fail(err)
	}
}

// writeBytes stores already-encoded JPEG bytes through the same temp+rename
// path the decoded writes use. A failure disables the disk layer and is
// reported so the warm pass stops rendering entries it cannot keep.
func (c *Cache) writeBytes(key string, data []byte) error {
	c.mu.Lock()
	dir := c.dir
	if c.writeFailed || dir == "" {
		c.mu.Unlock()
		return ErrCacheUnavailable
	}
	c.mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		c.fail(err)
		return err
	}
	temp, err := os.CreateTemp(dir, key+"-*.tmp")
	if err != nil {
		c.fail(err)
		return err
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		os.Remove(tempName)
		c.fail(err)
		return err
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		c.fail(err)
		return err
	}
	if err := os.Rename(tempName, filepath.Join(dir, key+".jpg")); err != nil {
		os.Remove(tempName)
		c.fail(err)
		return err
	}
	return nil
}

func (c *Cache) fail(err error) {
	c.mu.Lock()
	alreadyFailed := c.writeFailed
	c.writeFailed = true
	c.mu.Unlock()
	if alreadyFailed {
		return
	}
	c.logOnce.Do(func() {
		c.logf("wallpaper: cache directory unwritable, keeping previews in memory: %v", err)
	})
}

func cacheKey(path string, modTime, size int64, width, height int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%dx%d", path, modTime, size, width, height)))
	return hex.EncodeToString(sum[:16])
}

func toRGBA(source image.Image) *image.RGBA {
	bounds := source.Bounds()
	target := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			target.Set(x-bounds.Min.X, y-bounds.Min.Y, source.At(x, y))
		}
	}
	return target
}
