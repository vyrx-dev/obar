package wallpaper

import (
	"context"
	"os"
	"path/filepath"
)

// List returns the complete sorted list the picker draws: the same scan, header
// check and 24 MP cap, collected instead of paged. It is used once per
// next/prev/random command, never on the idle bar.
func List(ctx context.Context, dirs []string) ([]File, error) {
	var files []File
	_, err := Scan(ctx, dirs, DefaultPageSize, func(page []File) bool {
		files = append(files, page...)
		return true
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// InRoots reports whether path still exists as a regular direct child of one of
// the resolved scan directories. The scan is not recursive, so a remembered
// path outside those directories can no longer be listed.
func InRoots(path string, dirs []string) bool {
	if path == "" {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	dir := filepath.Clean(filepath.Dir(path))
	for _, root := range dirs {
		if filepath.Clean(root) == dir {
			return true
		}
	}
	return false
}
