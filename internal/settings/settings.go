// Package settings reads and writes the one approved Obar config file,
// ${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json. The media card stores the
// owner's chosen player in settings.mediaPlayer; the Phase 13 layout editor
// owns the rest of the file and preserves this key.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// layoutRelativePath is the file's location under the XDG config directory.
const layoutRelativePath = "obar/layout.json"

// Values is the subset of settings the bar reads.
type Values struct {
	MediaPlayer string
}

// Path resolves the layout file's absolute path without creating it.
func Path() (string, error) {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("settings: home directory: %w", err)
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, layoutRelativePath), nil
}

// Load reads settings.mediaPlayer. A missing file is not an error and returns
// zero values; a malformed file returns an error and the caller keeps its
// in-memory default.
func Load() (Values, error) {
	path, err := Path()
	if err != nil {
		return Values{}, err
	}
	document, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		return Values{}, nil
	}
	if err != nil {
		return Values{}, err
	}
	return Values{MediaPlayer: stringSetting(document, "mediaPlayer")}, nil
}

// SaveMediaPlayer updates settings.mediaPlayer in place and writes the file
// through a temporary file in the same directory followed by a rename. Unknown
// top-level keys and unknown settings keys are preserved.
func SaveMediaPlayer(player string) error {
	path, err := Path()
	if err != nil {
		return err
	}
	document, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		document = map[string]any{"version": 1}
	} else if err != nil {
		return err
	}

	settings, ok := document["settings"].(map[string]any)
	if !ok {
		settings = map[string]any{}
		document["settings"] = settings
	}
	if player == "" {
		delete(settings, "mediaPlayer")
	} else {
		settings["mediaPlayer"] = player
	}
	if _, ok := document["version"]; !ok {
		document["version"] = 1
	}

	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode layout: %w", err)
	}
	data = append(data, '\n')

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("settings: create config directory: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".layout-*.json")
	if err != nil {
		return fmt.Errorf("settings: create temporary file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempName)
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("settings: write layout: %w", err)
	}
	if err := temp.Chmod(0o644); err != nil {
		cleanup()
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("settings: replace layout: %w", err)
	}
	return nil
}

func read(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("settings: parse layout: %w", err)
	}
	if document == nil {
		document = map[string]any{}
	}
	return document, nil
}

func stringSetting(document map[string]any, key string) string {
	settings, _ := document["settings"].(map[string]any)
	value, _ := settings[key].(string)
	return value
}
