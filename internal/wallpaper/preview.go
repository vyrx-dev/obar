package wallpaper

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os/exec"
	"path/filepath"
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
	nice string
	// children is a one-slot semaphore shared by the picker and the startup
	// warm, so one child runs at a time across both while a cancelled waiter
	// returns without waiting for the running child.
	children chan struct{}
}

// NewPreviewTool finds ImageMagick 7 (`magick`) or 6 (`convert`). A missing
// tool is not an error; the cache falls back to small in-process decodes.
func NewPreviewTool() *PreviewTool {
	if path, err := exec.LookPath("magick"); err == nil {
		return &PreviewTool{path: path, name: "magick", nice: nicePath(), children: make(chan struct{}, 1)}
	}
	if path, err := exec.LookPath("convert"); err == nil {
		return &PreviewTool{path: path, name: "convert", nice: nicePath(), children: make(chan struct{}, 1)}
	}
	return nil
}

// nicePath is the optional `nice` binary the warm pass prefixes its children
// with. A missing binary leaves the child at the default priority.
func nicePath() string {
	if path, err := exec.LookPath("nice"); err == nil {
		return path
	}
	return ""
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
		safePreviewSource(source),
		"-auto-orient",
		"-thumbnail", size + "^",
		"-gravity", "center",
		"-extent", size,
		"-quality", "80",
		"jpg:-",
	}
}

// safePreviewSource makes the path absolute, so ImageMagick never reads a
// leading "-" as an option and a relative "coder:name" cannot select a special
// coder. The cache already resolves absolute paths; this keeps the argument
// builder safe on its own.
func safePreviewSource(source string) string {
	if abs, err := filepath.Abs(source); err == nil {
		return abs
	}
	return filepath.Clean(source)
}

// Render runs the child once and decodes only its small JPEG stdout.
func (t *PreviewTool) Render(ctx context.Context, source string, width, height int) (*image.RGBA, error) {
	out, err := t.render(ctx, source, width, height, false)
	if err != nil {
		return nil, err
	}
	decoded, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, fmt.Errorf("wallpaper: decode %s preview: %w", t.name, err)
	}
	return toRGBA(decoded), nil
}

// RenderJPEG runs the child once at a lower priority and returns its JPEG
// stdout without decoding it. The startup warm writes these bytes straight to
// the disk cache, so a pre-warmed file never enters the bar's memory.
func (t *PreviewTool) RenderJPEG(ctx context.Context, source string, width, height int) ([]byte, error) {
	return t.render(ctx, source, width, height, true)
}

func (t *PreviewTool) render(ctx context.Context, source string, width, height int, lowPriority bool) ([]byte, error) {
	if t == nil {
		return nil, ErrPreviewToolUnavailable
	}
	path := t.path
	args := previewArgs(source, width, height)
	if lowPriority && t.nice != "" {
		path = t.nice
		args = append([]string{"-n", "10", t.path}, args...)
	}

	if err := t.acquire(ctx); err != nil {
		return nil, err
	}
	defer t.release()

	cmd := exec.CommandContext(ctx, path, args...)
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
}

// acquire waits for the single child slot or the caller's context, whichever
// comes first, so a cancelled picker request never blocks on the warm child.
func (t *PreviewTool) acquire(ctx context.Context) error {
	select {
	case t.children <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *PreviewTool) release() {
	<-t.children
}
