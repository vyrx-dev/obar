package screenshot

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"
)

// ScreenshotDirectory is $XDG_PICTURES_DIR/Screenshots, falling back to
// ~/Pictures/Screenshots.
func ScreenshotDirectory() (string, error) {
	if pictures := os.Getenv("XDG_PICTURES_DIR"); pictures != "" {
		return filepath.Join(pictures, "Screenshots"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, "Pictures", "Screenshots"), nil
}

// FileName builds the timestamped PNG name. output is empty for the single
// focused-output modes and the connector name for `all`, so two outputs
// captured in one second never overwrite each other.
func FileName(t time.Time, output string) string {
	name := "screenshot-" + t.Format("2006-01-02-15-04-05")
	if output != "" {
		name += "-" + output
	}
	return name + ".png"
}

// WritePNG creates the directory and writes the encoded image, returning the
// full path. An existing name gets a numeric suffix instead of being
// overwritten.
func WritePNG(directory, name string, png []byte) (string, error) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", fmt.Errorf("create screenshot directory: %w", err)
	}
	path := uniquePath(directory, name)
	if err := os.WriteFile(path, png, 0o644); err != nil {
		return "", fmt.Errorf("write screenshot: %w", err)
	}
	return path, nil
}

func uniquePath(directory, name string) string {
	path := filepath.Join(directory, name)
	if _, err := os.Stat(path); err != nil {
		return path
	}
	extension := filepath.Ext(name)
	stem := name[:len(name)-len(extension)]
	for i := 2; ; i++ {
		candidate := filepath.Join(directory, fmt.Sprintf("%s-%d%s", stem, i, extension))
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
}

// SaveImage encodes and writes one captured image.
func SaveImage(directory, name string, img image.Image) (string, error) {
	encoded, err := EncodePNG(img)
	if err != nil {
		return "", err
	}
	return WritePNG(directory, name, encoded)
}
