package wallpaper

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os/exec"
	"strings"
)

// FallbackMaxPixels is the largest source the bar decodes in-process when no
// ImageMagick tool is installed. Larger files are skipped rather than holding a
// full-size 24 MP decode in the bar.
const FallbackMaxPixels = 8 << 20

// PreviewTool renders one 16:9 JPEG preview out of process. The child owns the
// full-size decode, so the bar only ever decodes the small JPEG.
type PreviewTool struct {
	path string
	name string
}

// NewPreviewTool finds ImageMagick 7 (`magick`) or 6 (`convert`). A missing
// tool is not an error; the cache falls back to small in-process decodes.
func NewPreviewTool() *PreviewTool {
	if path, err := exec.LookPath("magick"); err == nil {
		return &PreviewTool{path: path, name: "magick"}
	}
	if path, err := exec.LookPath("convert"); err == nil {
		return &PreviewTool{path: path, name: "convert"}
	}
	return nil
}

// Name is the detected binary name, for the startup log.
func (t *PreviewTool) Name() string {
	if t == nil {
		return ""
	}
	return t.name
}

// previewArgs is the ImageMagick 7 and 6 argument form. The child decodes the
// source at DCT scale for JPEG, uses -thumbnail (about twice as fast as
// -resize for the same small output), and caps its own memory so a huge PNG
// spills to disk instead of holding ~0.9 GB.
func previewArgs(source string, width, height int) []string {
	size := fmt.Sprintf("%dx%d", width, height)
	return []string{
		"-limit", "memory", "128MiB",
		"-limit", "map", "256MiB",
		"-define", fmt.Sprintf("jpeg:size=%dx%d", width*2, height*2),
		source,
		"-auto-orient",
		"-thumbnail", size + "^",
		"-gravity", "center",
		"-extent", size,
		"-quality", "80",
		"jpg:-",
	}
}

// Render runs the child once and decodes only its small JPEG stdout.
func (t *PreviewTool) Render(ctx context.Context, source string, width, height int) (*image.RGBA, error) {
	if t == nil {
		return nil, ErrPreviewToolUnavailable
	}
	out, err := func() ([]byte, error) {
		cmd := exec.CommandContext(ctx, t.path, previewArgs(source, width, height)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				return nil, fmt.Errorf("wallpaper: %s: %w", t.name, err)
			}
			return nil, fmt.Errorf("wallpaper: %s: %w: %s", t.name, err, message)
		}
		return out, nil
	}()
	if err != nil {
		return nil, err
	}
	decoded, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, fmt.Errorf("wallpaper: decode %s preview: %w", t.name, err)
	}
	return toRGBA(decoded), nil
}
