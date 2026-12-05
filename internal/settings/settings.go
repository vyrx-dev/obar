// Package settings reads and writes the one approved Obar config file,
// ${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json. The media card stores the
// owner's chosen player in settings.mediaPlayer and the text toggle stores the
// modules that show their text label in settings.textModules; the Phase 13
// layout editor owns only the top-level modules array and preserves both
// settings keys and any unknown keys.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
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
	nonArrayModulesOnce     sync.Once
)

// TextModuleIDs lists the modules whose label can switch between the icon and
// the existing text label, in the canonical order the file stores.
var TextModuleIDs = [...]string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "nix"}

// Section names the bar's three layout columns. Order runs left to right
// inside one section.
type Section string

const (
	SectionLeft   Section = "left"
	SectionCenter Section = "center"
	SectionRight  Section = "right"
)

// ModuleIDs lists every module the layout file knows, in the order the bar
// draws its default right chain. GitHub is in the schema before its module
// lands; the bar draws nothing for it until then.
var ModuleIDs = [...]string{
	"workspaces", "media", "recording", "tray", "nix",
	"cpu", "memory", "disk", "ai", "github",
	"bluetooth", "wifi", "volume", "battery", "clock",
}

// Module is one row of the layout file. Disabled rows keep their section and
// order so re-enabling a module returns it to the same slot.
type Module struct {
	ID      string
	Enabled bool
	Section Section
	Order   int
}

// Values is the subset of settings the bar reads.
type Values struct {
	MediaPlayer string
	TextModules []string
	Modules     []Module
}

// DefaultModules is the owner's current Waybar arrangement: workspaces left,
// media centred, and the rest of the chain right in drawing order.
func DefaultModules() []Module {
	modules := make([]Module, 0, len(ModuleIDs))
	modules = append(modules,
		Module{ID: "workspaces", Enabled: true, Section: SectionLeft, Order: 0},
		Module{ID: "media", Enabled: true, Section: SectionCenter, Order: 0},
	)
	right := [...]string{
		"recording", "tray", "nix", "cpu", "memory", "disk", "ai",
		"github", "bluetooth", "wifi", "volume", "battery", "clock",
	}
	for order, id := range right {
		modules = append(modules, Module{ID: id, Enabled: true, Section: SectionRight, Order: order})
	}
	return modules
}

// ValidModule reports whether id names a module this build understands.
func ValidModule(id string) bool {
	for _, candidate := range ModuleIDs {
		if candidate == id {
			return true
		}
	}
	return false
}

func validSection(section Section) bool {
	return section == SectionLeft || section == SectionCenter || section == SectionRight
}

func defaultSection(id string) Section {
	switch id {
	case "workspaces":
		return SectionLeft
	case "media":
		return SectionCenter
	default:
		return SectionRight
	}
}

func sectionIndex(section Section) int {
	switch section {
	case SectionLeft:
		return 0
	case SectionCenter:
		return 1
	default:
		return 2
	}
}

// normalizeModules applies the file's migration rules and returns the full
// known set in section then order. Unknown ids are dropped, the first duplicate
// wins, a bad section falls back to the module's default, and missing known ids
// are appended enabled at the end of their default section. Every section is
// renumbered stably, disabled rows included.
func normalizeModules(input []Module) []Module {
	seen := make(map[string]bool, len(ModuleIDs))
	kept := make([]Module, 0, len(ModuleIDs))
	maxOrder := map[Section]int{}

	for _, module := range input {
		if !ValidModule(module.ID) || seen[module.ID] {
			continue
		}
		seen[module.ID] = true
		if !validSection(module.Section) {
			module.Section = defaultSection(module.ID)
		}
		kept = append(kept, module)
		if module.Order > maxOrder[module.Section] {
			maxOrder[module.Section] = module.Order
		}
	}

	// Appending after the highest existing order keeps a missing module at the
	// end of its section even when the file used sparse orders.
	for _, id := range ModuleIDs {
		if seen[id] {
			continue
		}
		section := defaultSection(id)
		maxOrder[section]++
		kept = append(kept, Module{ID: id, Enabled: true, Section: section, Order: maxOrder[section]})
	}

	sort.SliceStable(kept, func(i, j int) bool {
		left, right := kept[i], kept[j]
		if left.Section != right.Section {
			return sectionIndex(left.Section) < sectionIndex(right.Section)
		}
		return left.Order < right.Order
	})
	for index := range kept {
		if index == 0 || kept[index].Section != kept[index-1].Section {
			kept[index].Order = 0
		} else {
			kept[index].Order = kept[index-1].Order + 1
		}
	}
	return kept
}

// ValidTextModule reports whether id names one of the ten toggle modules.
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

// Load reads settings and the module layout. A missing file returns the
// defaults; a malformed file returns an error and the caller keeps its
// in-memory default.
func Load() (Values, error) {
	path, err := Path()
	if err != nil {
		return Values{}, err
	}
	document, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		return Values{Modules: DefaultModules()}, nil
	}
	if err != nil {
		return Values{}, err
	}
	return Values{
		MediaPlayer: stringSetting(document, "mediaPlayer"),
		TextModules: textModuleSetting(document),
		Modules:     moduleSetting(document),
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

// SaveModules updates the top-level modules array and writes the file through
// the same lock and temp+rename path as the settings keys, so a layout change
// preserves settings.mediaPlayer, settings.textModules and unknown keys.
func SaveModules(modules []Module) error {
	normalized := normalizeModules(modules)
	return updateDocument(func(document map[string]any) {
		document["modules"] = encodeModules(normalized)
	})
}

func updateSettings(update func(map[string]any)) error {
	return updateDocument(func(document map[string]any) {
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
	})
}

// updateDocument serializes one read/modify/write of the whole file. The caller
// may touch either the settings object or the top-level document.
func updateDocument(update func(map[string]any)) error {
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

	update(document)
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

// moduleSetting reads the top-level modules array. Missing or malformed module
// entries fall back to the default arrangement; the file is not rewritten
// until the user settles a change.
func moduleSetting(document map[string]any) []Module {
	raw, present := document["modules"]
	if !present {
		return DefaultModules()
	}
	list, ok := raw.([]any)
	if !ok {
		nonArrayModulesOnce.Do(func() {
			log.Printf("obar: modules is not an array; using the default layout")
		})
		return DefaultModules()
	}
	modules := make([]Module, 0, len(list))
	for _, entry := range list {
		object, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		id, _ := object["id"].(string)
		if !ValidModule(id) {
			continue
		}
		modules = append(modules, Module{
			ID:      id,
			Enabled: boolField(object, "enabled", true),
			Section: Section(stringField(object, "section")),
			Order:   intField(object, "order"),
		})
	}
	return normalizeModules(modules)
}

func stringField(object map[string]any, key string) string {
	value, _ := object[key].(string)
	return value
}

func boolField(object map[string]any, key string, fallback bool) bool {
	value, ok := object[key].(bool)
	if !ok {
		return fallback
	}
	return value
}

func intField(object map[string]any, key string) int {
	value, ok := object[key].(float64)
	if !ok {
		return 0
	}
	return int(value)
}

func encodeModules(modules []Module) []any {
	encoded := make([]any, 0, len(modules))
	for _, module := range modules {
		encoded = append(encoded, map[string]any{
			"id":      module.ID,
			"enabled": module.Enabled,
			"section": string(module.Section),
			"order":   module.Order,
		})
	}
	return encoded
}
