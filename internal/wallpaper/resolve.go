// Package wallpaper finds wallpapers, renders preview thumbnails and applies a
// chosen file through swaybg. It is deliberately independent of the bar so the
// picker can stay a thin card on top of it.
package wallpaper

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// environment holds the small set of host facts the resolver needs. It exists
// so tests can drive the resolution order without touching the real session.
type environment struct {
	getenv       func(string) string
	home         string
	lookPath     func(string) (string, error)
	run          func(string, ...string) ([]byte, error)
	readFile     func(string) ([]byte, error)
	stat         func(string) (os.FileInfo, error)
	evalSymlinks func(string) (string, error)
	// systemFallbacks are the distribution-wide directories. Tests leave them
	// empty so a host that happens to ship wallpaper directories does not
	// change the expected list.
	systemFallbacks []string
}

func systemEnvironment() environment {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	return environment{
		getenv:   os.Getenv,
		home:     home,
		lookPath: exec.LookPath,
		run: func(name string, args ...string) ([]byte, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.WaitDelay = 500 * time.Millisecond
			return cmd.Output()
		},
		readFile:     os.ReadFile,
		stat:         os.Stat,
		evalSymlinks: filepath.EvalSymlinks,
		systemFallbacks: []string{
			"/usr/share/wallpapers",
			"/usr/share/backgrounds",
		},
	}
}

// Resolve returns the absolute, existing, de-duplicated directories to scan.
// Override replaces the whole default list, in the order given.
func Resolve(override []string) []string {
	return resolve(systemEnvironment(), override)
}

func resolve(env environment, override []string) []string {
	if len(override) > 0 {
		return existingDirs(env, override)
	}
	pictures := picturesDir(env)
	for _, name := range []string{"Wallpapers", "wallpapers"} {
		primary := filepath.Join(pictures, name)
		if dirHasWallpaper(primary) {
			return existingDirs(env, []string{primary})
		}
	}
	return existingDirs(env, fallbackDirs(env))
}

// dirHasWallpaper reports whether dir exists and holds at least one accepted
// regular file. Only then does the primary directory win; a missing or empty
// primary falls through to the fallback list.
func dirHasWallpaper(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if supportedExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
			return true
		}
	}
	return false
}

// picturesDir follows the XDG order: environment, xdg-user-dir, user-dirs.dirs,
// then ~/Pictures. A missing helper binary is normal and not an error.
func picturesDir(env environment) string {
	if value := strings.TrimSpace(env.getenv("XDG_PICTURES_DIR")); value != "" {
		return value
	}
	if _, err := env.lookPath("xdg-user-dir"); err == nil {
		if out, err := env.run("xdg-user-dir", "PICTURES"); err == nil {
			// xdg-user-dir returns HOME when PICTURES is unset.
			value := strings.TrimSpace(string(out))
			if value != "" && filepath.Clean(value) != filepath.Clean(env.home) {
				return value
			}
		}
	}
	configPath := filepath.Join(env.home, ".config", "user-dirs.dirs")
	if data, err := env.readFile(configPath); err == nil {
		if value := parseUserDir(data, "XDG_PICTURES_DIR", env.home); value != "" {
			return value
		}
	}
	return filepath.Join(env.home, "Pictures")
}

func fallbackDirs(env environment) []string {
	dataHome := strings.TrimSpace(env.getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		dataHome = filepath.Join(env.home, ".local", "share")
	}
	dirs := []string{
		filepath.Join(dataHome, "wallpapers"),
		filepath.Join(env.home, ".local", "share", "wallpapers"),
	}
	dirs = append(dirs, env.systemFallbacks...)

	dataDirs := strings.TrimSpace(env.getenv("XDG_DATA_DIRS"))
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, entry := range strings.Split(dataDirs, ":") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		entry = filepath.Clean(entry)
		if strings.HasSuffix(entry, "/backgrounds") || strings.HasSuffix(entry, "/wallpapers") {
			dirs = append(dirs, entry)
		}
	}
	return dirs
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
	if value == "~" {
		return home
	}
	if strings.HasPrefix(value, "~/") {
		return filepath.Join(home, value[2:])
	}
	if expand {
		value = os.Expand(value, func(name string) string {
			if name == "HOME" {
				return home
			}
			return ""
		})
	}
	return value
}

func existingDirs(env environment, candidates []string) []string {
	dirs := make([]string, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		info, err := env.stat(abs)
		if err != nil || !info.IsDir() {
			continue
		}
		real := abs
		if resolved, err := env.evalSymlinks(abs); err == nil {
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
