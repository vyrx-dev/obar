package screenshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// ErrClipboardUnavailable means wl-copy is not installed. Saving still works;
// the caller logs this once.
var ErrClipboardUnavailable = errors.New("wl-copy is not installed")

// clipboardTimeout stops a stuck clipboard owner from holding the one-shot CLI
// open forever.
const clipboardTimeout = 10 * time.Second

// LookPath is exec.LookPath, injectable so the missing-tool path is testable.
type LookPath func(string) (string, error)

// CopyToClipboard pipes the PNG to one `wl-copy --type image/png` child. The
// real clipboard tool is optional: without it the image is still saved.
func CopyToClipboard(lookPath LookPath, png []byte) error {
	path, err := lookPath("wl-copy")
	if err != nil {
		return ErrClipboardUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, path, "--type", "image/png")
	command.Stdin = bytes.NewReader(png)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("wl-copy timed out")
		}
		if message := stderr.String(); message != "" {
			return fmt.Errorf("wl-copy: %s", message)
		}
		return fmt.Errorf("wl-copy: %w", err)
	}
	return nil
}
