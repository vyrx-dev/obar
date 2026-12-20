// Package wallpaper finds wallpapers, renders preview thumbnails and applies a
// chosen file through swaybg. It is deliberately independent of the bar so the
// picker can stay a thin card on top of it.
package wallpaper

import (
	"os"
	"path/filepath"
	"strings"
)

type environment struct {
	home, config, pictures string
}

func systemEnvironment() environment {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	return environment{home: home, config: config, pictures: strings.TrimSpace(os.Getenv("XDG_PICTURES_DIR"))}
}

// DefaultDir returns the wallpaper directory even when it doesn't exist yet.
func DefaultDir() string {
	return defaultDir(systemEnvironment())
}

func defaultDir(env environment) string {
	dir := filepath.Join(picturesDir(env), "Wallpapers")
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// DefaultConfigDir abbreviates paths under the user's home for layout.json.
func DefaultConfigDir() string {
	env := systemEnvironment()
	dir := defaultDir(env)
	if rel, err := filepath.Rel(env.home, dir); err == nil && filepath.IsLocal(rel) {
		return filepath.Join("~", rel)
	}
	return dir
}

// Resolve returns existing, unique absolute directories in the order given.
// Only an absent override selects the default, even if no directories exist.
func Resolve(override []string) []string {
	env := systemEnvironment()
	if len(override) == 0 {
		override = []string{defaultDir(env)}
	}
	return existingDirs(env, override)
}

// XDG uses the home directory to indicate a disabled Pictures directory.
func picturesDir(env environment) string {
	home := filepath.Clean(env.home)
	if env.pictures != "" && filepath.Clean(env.pictures) != home {
		return env.pictures
	}
	if data, err := os.ReadFile(filepath.Join(env.config, "user-dirs.dirs")); err == nil {
		if dir := parseUserDir(data, "XDG_PICTURES_DIR", env.home); dir != "" && filepath.Clean(dir) != home {
			return dir
		}
	}
	return filepath.Join(env.home, "Pictures")
}

// parseUserDir reads one KEY="value" assignment from user-dirs.dirs.
func parseUserDir(data []byte, key, home string) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		return expandUserDir(value, home)
	}
	return ""
}

func expandUserDir(value, home string) string {
	value = strings.TrimSpace(value)
	expand := true
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			expand = first == '"'
			value = value[1 : len(value)-1]
		}
	}
	if expand {
		value = os.Expand(value, func(name string) string {
			if name == "HOME" {
				return home
			}
			return ""
		})
	}
	return expandHome(value, home)
}

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

func existingDirs(env environment, candidates []string) []string {
	dirs := make([]string, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		abs, err := filepath.Abs(expandHome(candidate, env.home))
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			continue
		}
		real := abs
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			real = resolved
		}
		if seen[real] {
			continue
		}
		seen[real] = true
		dirs = append(dirs, abs)
	}
	return dirs
}
