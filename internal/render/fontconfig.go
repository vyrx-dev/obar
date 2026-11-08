package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../wl/LICENSE.wlbar.

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// resolveFontConfigName resolves a fontconfig pattern such as "Inter" to an
// on-disk file path through fc-match.
func resolveFontConfigName(pattern string, sizePx float64) (string, error) {
	q := pattern
	if sizePx > 0 && !patternHasSize(q) {
		q = fmt.Sprintf("%s:pixelsize=%d", q, int(sizePx+0.5))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-match", "-f", "%{file}", q).Output()
	if err != nil {
		return "", fmt.Errorf("fc-match %q: %w", q, err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", fmt.Errorf("fc-match returned empty result for %q", q)
	}
	return path, nil
}

func patternHasSize(p string) bool {
	low := strings.ToLower(p)
	return strings.Contains(low, ":size=") || strings.Contains(low, ":pixelsize=")
}

func looksLikePath(s string) bool {
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "~") {
		return true
	}
	low := strings.ToLower(s)
	for _, ext := range []string{".ttf", ".otf", ".ttc"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}
