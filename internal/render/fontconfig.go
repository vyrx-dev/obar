package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ResolveFacePath resolves a fontconfig pattern to its on-disk face path and
// collection index without opening the face, so callers can verify the exact
// file a pattern selects.
func ResolveFacePath(pattern string, sizePx float64) (string, int, error) {
	return resolveFontConfigName(pattern, sizePx)
}

// resolveFontConfigName resolves a fontconfig pattern such as "Inter" to an
// on-disk file and the face index inside a collection (.ttc). GTK/Pango picks
// the same face through fontconfig, so weight 600 must load SemiBold rather
// than face 0 (Regular).
func resolveFontConfigName(pattern string, sizePx float64) (string, int, error) {
	q := pattern
	if sizePx > 0 && !patternHasSize(q) {
		q = fmt.Sprintf("%s:pixelsize=%d", q, int(sizePx+0.5))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-match", "-f", "%{file}\t%{index}", q).Output()
	if err != nil {
		return "", 0, fmt.Errorf("fc-match %q: %w", q, err)
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "\t", 2)
	path := parts[0]
	if path == "" {
		return "", 0, fmt.Errorf("fc-match returned empty result for %q", q)
	}
	index := 0
	if len(parts) == 2 {
		index, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			return "", 0, fmt.Errorf("fc-match face index for %q: %w", q, err)
		}
	}
	return path, index, nil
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
