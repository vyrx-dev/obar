package wallpaper

import (
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	// DefaultPageSize is the page size Scan uses when a caller passes zero.
	// The picker asks for its own larger chunks.
	DefaultPageSize = 5
	// MaxSourcePixels rejects a header before a full decode can allocate it.
	// The external renderer can handle larger inputs, but 24 MP skips the 32 MP
	// outliers without ever decoding them in the bar.
	MaxSourcePixels = 24 << 20
)

var supportedExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
	".gif":  true,
	".avif": true,
	".tiff": true,
	".bmp":  true,
}

// File is one scanned wallpaper.
type File struct {
	Path    string
	Name    string
	Size    int64
	ModTime int64
	Width   int
	Height  int
}

// ScanStats reports what a scan looked at.
type ScanStats struct {
	// Candidates are entries with an accepted extension and a regular file.
	Candidates int
	// Skipped counts candidates rejected by a header, an unreadable file or
	// the pixel cap.
	Skipped int
}

// Scan lists the accepted files under dirs (one level, no symlinks), checks
// each header and emits sorted pages of at most pageSize files. It stops when
// emit returns false or ctx is cancelled. The first page is emitted before the
// rest of the directory is validated.
func Scan(ctx context.Context, dirs []string, pageSize int, emit func([]File) bool) (ScanStats, error) {
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	candidates, stats, err := listCandidates(ctx, dirs)
	if err != nil {
		return stats, err
	}
	page := make([]File, 0, pageSize)
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		file, ok := inspect(candidate)
		if !ok {
			stats.Skipped++
			continue
		}
		page = append(page, file)
		if len(page) < pageSize {
			continue
		}
		if !emit(page) {
			return stats, nil
		}
		page = make([]File, 0, pageSize)
	}
	if len(page) > 0 && !emit(page) {
		return stats, nil
	}
	return stats, nil
}

type candidate struct {
	path    string
	size    int64
	modTime int64
}

func listCandidates(ctx context.Context, dirs []string) ([]candidate, ScanStats, error) {
	var stats ScanStats
	var candidates []candidate
	var readErrors []error
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, stats, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			readErrors = append(readErrors, err)
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, stats, err
			}
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if !supportedExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			candidates = append(candidates, candidate{
				path:    filepath.Join(dir, entry.Name()),
				size:    info.Size(),
				modTime: info.ModTime().UnixNano(),
			})
			stats.Candidates++
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].path < candidates[j].path })
	if len(candidates) == 0 && len(readErrors) > 0 {
		return nil, stats, errors.Join(readErrors...)
	}
	return candidates, stats, nil
}

func inspect(c candidate) (File, bool) {
	file, err := os.Open(c.path)
	if err != nil {
		return File{}, false
	}
	config, _, err := image.DecodeConfig(file)
	file.Close()
	if err != nil {
		return File{}, false
	}
	if config.Width <= 0 || config.Height <= 0 {
		return File{}, false
	}
	if int64(config.Width)*int64(config.Height) > MaxSourcePixels {
		return File{}, false
	}
	return File{
		Path:    c.path,
		Name:    filepath.Base(c.path),
		Size:    c.size,
		ModTime: c.modTime,
		Width:   config.Width,
		Height:  config.Height,
	}, true
}
