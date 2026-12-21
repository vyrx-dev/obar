package wallpaper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// FallbackMaxPixels is the largest source the bar decodes in-process when no
// ImageMagick tool is installed. Larger files are skipped rather than holding a
// full-size 24 MP decode in the bar.
const FallbackMaxPixels = 8 << 20

const (
	// previewRenderTimeout bounds one preview child even when the caller's
	// context has no deadline of its own.
	previewRenderTimeout = 15 * time.Second
	// previewWaitDelay is how long the child may linger after its pipes close
	// before Wait kills it, so an inherited stdout can never hang the bar.
	previewWaitDelay = 2 * time.Second
	// maxPreviewJPEGBytes bounds one rendered preview, so a runaway child
	// cannot hand the bar an unbounded JPEG.
	maxPreviewJPEGBytes = 4 << 20
	// maxPreviewStderrBytes bounds the child's diagnostics; the bar only reads
	// it to attach a message to an error.
	maxPreviewStderrBytes = 64 << 10
)

// PreviewCanonical requests the single shared 204x115 disk-cache preview that
// both obar and opill store and reuse across output scales. Callers resize the
// returned canonical image in memory for physical rendering.
func (c *Cache) PreviewCanonical(ctx context.Context, path string, tool *PreviewTool) (*image.RGBA, error) {
	return c.Preview(ctx, path, WarmWidth, WarmHeight, tool)
}

// PreviewCanonicalChecked requests the shared canonical preview only when the
// source still matches the scanned size and modification time, and remains a
// regular non-symlink file.
func (c *Cache) PreviewCanonicalChecked(ctx context.Context, path string, size, modTime int64, tool *PreviewTool) (*image.RGBA, error) {
	return c.preview(ctx, path, WarmWidth, WarmHeight, &sourceMeta{size: size, modTime: modTime}, tool)
}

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
// spills to disk instead of holding ~0.9 GB. source is the already-validated
// absolute path from safePreviewSource.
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

// safePreviewSource makes the path absolute, so ImageMagick never reads a
// leading "-" as an option and a relative "coder:name" cannot select a special
// coder. It fails closed on an empty or unresolvable source rather than ever
// falling back to a relative path.
func safePreviewSource(source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", errors.New("wallpaper: empty preview source")
	}
	abs, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("wallpaper: resolve preview source: %w", err)
	}
	return abs, nil
}

// limitedBuffer is a bounded write sink. Once the limit is reached it keeps
// draining without growing, and records overflow so the caller can decide
// whether to fail.
type limitedBuffer struct {
	limit    int
	buf      bytes.Buffer
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.overflow {
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.limit {
		b.overflow = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }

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
	abs, err := safePreviewSource(source)
	if err != nil {
		return nil, err
	}
	path := t.path
	args := previewArgs(abs, width, height)
	if lowPriority && t.nice != "" {
		path = t.nice
		args = append([]string{"-n", "10", t.path}, args...)
	}

	if err := t.acquire(ctx); err != nil {
		return nil, err
	}
	defer t.release()

	childCtx, cancel := context.WithTimeout(ctx, previewRenderTimeout)
	defer cancel()
	cmd := exec.CommandContext(childCtx, path, args...)
	cmd.WaitDelay = previewWaitDelay
	stdout := &limitedBuffer{limit: maxPreviewJPEGBytes}
	stderr := &limitedBuffer{limit: maxPreviewStderrBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if stdout.overflow {
			return nil, fmt.Errorf("wallpaper: %s: preview over the size cap", t.name)
		}
		message := strings.TrimSpace(string(stderr.Bytes()))
		if message == "" {
			return nil, fmt.Errorf("wallpaper: %s: %w", t.name, err)
		}
		return nil, fmt.Errorf("wallpaper: %s: %w: %s", t.name, err, message)
	}
	if stdout.overflow {
		return nil, fmt.Errorf("wallpaper: %s: preview over the size cap", t.name)
	}
	return stdout.Bytes(), nil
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
