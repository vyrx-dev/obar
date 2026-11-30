package wallpaper

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// State remembers the last wallpaper applied through obar. It is a small cache
// file, not configuration: losing it only means next/prev start from an edge.
type State struct {
	Path string `json:"path"`
}

// StatePath resolves $XDG_CACHE_HOME/obar/wallpaper.json, falling back to the
// platform cache directory the same way the preview cache does.
func StatePath() (string, error) {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			base = dir
		}
	}
	if base == "" {
		return "", errors.New("wallpaper: no cache directory")
	}
	return filepath.Join(base, "obar", "wallpaper.json"), nil
}

// LoadState reads one state file. A missing, unreadable or corrupt file is the
// empty state, so a damaged cache never blocks a wallpaper change.
func LoadState(path string) State {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}
	}
	return state
}

// SaveState writes the applied path through a temporary file and a rename, so a
// crash or a full disk never leaves a half-written state behind.
func SaveState(path string, state State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".wallpaper-*.tmp")
	if err != nil {
		return err
	}
	temp := file.Name()
	if _, err := file.Write(data); err != nil {
		file.Close()
		os.Remove(temp)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return err
	}
	return nil
}
