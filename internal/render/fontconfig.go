package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ResolveFacePath resolves a fontconfig pattern to its on-disk face path and
// collection index without opening the face, so callers can verify the exact
// file a pattern selects.
func ResolveFacePath(pattern string, sizePx float64) (string, int, error) {
	if looksLikePath(pattern) {
		return pattern, 0, nil
	}
	if path, index := fontOverride(pattern); path != "" {
		return path, index, nil
	}
	return resolveFontConfigName(pattern, sizePx)
}

// The development shell points at the pinned Nix packages. Also accept
// standalone files directly under the override directory.
func fontOverride(pattern string) (string, int) {
	family, _, _ := strings.Cut(strings.ToLower(pattern), ":")
	var dir, file, subdir string
	index := 0
	switch family {
	case "inter":
		dir = os.Getenv("OBAR_INTER_FONT_DIR")
		file = "Inter-Regular.ttf"
		if semibold(pattern) {
			file, index = "Inter-SemiBold.ttf", 12 // Inter 4.1 collection
		}
		subdir = "truetype"
	case "caskaydiacove nerd font":
		dir = os.Getenv("OBAR_NERD_FONT_DIR")
		file = "CaskaydiaCoveNerdFont-SemiBold.ttf"
		subdir = "truetype/NerdFonts/CaskaydiaCove"
	}
	if dir != "" {
		for _, base := range []string{dir, filepath.Join(dir, subdir)} {
			if path := filepath.Join(base, file); regularFile(path) {
				return path, 0
			}
			if path := filepath.Join(base, "Inter.ttc"); family == "inter" && regularFile(path) {
				return path, index
			}
		}
	}
	return "", 0
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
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
	cmd := exec.CommandContext(ctx, "fc-match", "-f", "%{file}\t%{index}\t%{family}", q)
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return "", 0, fmt.Errorf("fc-match %q: %w", q, err)
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "\t", 3)
	if len(parts) != 3 || parts[0] == "" {
		return "", 0, fmt.Errorf("invalid fc-match result for %q", q)
	}
	family, _, _ := strings.Cut(pattern, ":")
	if bundledFont(pattern) != "" && !matchesFamily(family, parts[2]) {
		return "", 0, fmt.Errorf("fc-match substituted %q for %q", parts[2], family)
	}
	path := parts[0]
	index, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", 0, fmt.Errorf("fc-match face index for %q: %w", q, err)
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

func matchesFamily(want, families string) bool {
	for name := range strings.SplitSeq(families, ",") {
		if strings.EqualFold(strings.TrimSpace(name), want) {
			return true
		}
	}
	return false
}
