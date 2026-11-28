// Package settings reads and writes the one approved Obar config file,
// ${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json. The media card stores the
// owner's chosen player in settings.mediaPlayer and the text toggle stores the
// modules that show their text label in settings.textModules; the Phase 13
// layout editor owns the rest of the file and preserves both keys.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// layoutRelativePath is the file's location under the XDG config directory.
const layoutRelativePath = "obar/layout.json"

// updateMu serializes the read/modify/write of the whole file. mediaPlayer is
// saved on the main loop while textModules is saved off it, so without one lock
// the last writer could drop the other's key.
var updateMu sync.Mutex

// One log line per distinct settings-file failure, with no file contents.
var (
	nonObjectSettingsOnce   sync.Once
	nonArrayTextModulesOnce sync.Once
)

// TextModuleIDs lists the modules whose label can switch between the icon and
// the existing text label, in the canonical order the file stores.
var TextModuleIDs = [...]string{"cpu", "memory", "disk", "ai", "wifi", "volume", "battery", "bluetooth", "nix"}

// Values is the subset of settings the bar reads.
type Values struct {
	MediaPlayer string
	TextModules []string
}

// ValidTextModule reports whether id names one of the nine toggle modules.
func ValidTextModule(id string) bool {
	for _, candidate := range TextModuleIDs {
		if candidate == id {
			return true
		}
	}
	return false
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

// Load reads settings.mediaPlayer and settings.textModules. A missing file is
// not an error and returns zero values; a malformed file returns an error and
// the caller keeps its in-memory default.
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
	return Values{
		MediaPlayer: stringSetting(document, "mediaPlayer"),
		TextModules: textModuleSetting(document),
	}, nil
}

// SaveMediaPlayer updates settings.mediaPlayer in place and writes the file
// through a temporary file in the same directory followed by a rename. Unknown
// top-level keys and unknown settings keys are preserved.
func SaveMediaPlayer(player string) error {
	return updateSettings(func(settings map[string]any) {
		if player == "" {
			delete(settings, "mediaPlayer")
		} else {
			settings["mediaPlayer"] = player
		}
	})
}

// SaveTextModules updates settings.textModules and writes the file the same way
// SaveMediaPlayer does, preserving the other settings and unknown keys.
func SaveTextModules(ids []string) error {
	list := canonicalTextModules(ids)
	return updateSettings(func(settings map[string]any) {
		if len(list) == 0 {
			delete(settings, "textModules")
		} else {
			settings["textModules"] = list
		}
	})
}

func updateSettings(update func(map[string]any)) error {
	updateMu.Lock()
	defer updateMu.Unlock()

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
		if _, present := document["settings"]; present {
			nonObjectSettingsOnce.Do(func() {
				log.Printf("obar: settings is not an object; using defaults")
			})
		}
		settings = map[string]any{}
		document["settings"] = settings
	}
	update(settings)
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
	settings := settingsObject(document)
	value, _ := settings[key].(string)
	return value
}

// settingsObject returns the settings object, or nil when it is missing or not
// an object. A non-object value logs once and is treated as empty.
func settingsObject(document map[string]any) map[string]any {
	raw, present := document["settings"]
	if !present {
		return nil
	}
	settings, ok := raw.(map[string]any)
	if !ok {
		nonObjectSettingsOnce.Do(func() {
			log.Printf("obar: settings is not an object; using defaults")
		})
		return nil
	}
	return settings
}

// textModuleSetting ignores unknown ids and duplicate entries. A non-array
// value logs once and leaves every module in icon mode.
func textModuleSetting(document map[string]any) []string {
	settings := settingsObject(document)
	raw, present := settings["textModules"]
	if !present {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		nonArrayTextModulesOnce.Do(func() {
			log.Printf("obar: settings.textModules is not an array; using icons")
		})
		return nil
	}
	ids := make([]string, 0, len(list))
	for _, entry := range list {
		id, ok := entry.(string)
		if ok {
			ids = append(ids, id)
		}
	}
	return canonicalTextModules(ids)
}

// canonicalTextModules drops unknown and duplicate ids and returns the rest in
// canonical order, so the file and the in-memory state agree.
func canonicalTextModules(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if ValidTextModule(id) {
			seen[id] = true
		}
	}
	list := make([]string, 0, len(seen))
	for _, id := range TextModuleIDs {
		if seen[id] {
			list = append(list, id)
		}
	}
	return list
}
