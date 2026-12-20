// Package settings reads and writes the one approved Obar config file,
// ${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json. The media card stores the
// owner's chosen player in settings.mediaPlayer, the text toggle stores the
// modules that show their text label in settings.textModules, the disk card
// scans the folders in settings.diskPaths, and the bar keeps its last edge in
// settings.barPosition, the tray mode in settings.trayMode, the base surface
// opacity in settings.surfaceOpacity, the media label form in
// settings.mediaCompact, the bar timer progress line in settings.timerProgress
// and the workspace visual style in settings.workspaceStyle. The Phase 13
// layout editor owns only the top-level
// modules array and preserves every settings key and any unknown keys.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

// layoutRelativePath is the file's location under the XDG config directory.
const layoutRelativePath = "obar/layout.json"

// maxLayoutFileBytes bounds one settings read, so a corrupted or hostile file
// cannot make the bar allocate without limit.
const maxLayoutFileBytes = 1 << 20

// BorderRadiusMax is the largest settings.borderRadius the menu chrome accepts;
// a larger integer is clamped rather than rejected.
const BorderRadiusMax = int(theme.BorderRadiusMax)

// MaxDiskPaths is the most settings.diskPaths entries the disk card scans. The
// card's six categorical meter colours match one folder each.
const MaxDiskPaths = 6

// DefaultDiskPaths is the shipped folder list, used verbatim when layout.json
// has no settings.diskPaths key. The key is seeded into an existing file on
// startup and into every settings save, so the owner can edit, replace or
// remove entries, and an explicit empty array stays empty.
var DefaultDiskPaths = []string{"~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"}

// defaultSettings returns a fresh map of the shipped settings values on every
// call, including fresh slices, so seeding and saves never share mutable state.
// Values already present in the file, including false, [] and "", are kept.
func defaultSettings() map[string]any {
	return map[string]any{
		"mediaPlayer":    "",
		"wallpaperDir":   wallpaper.DefaultConfigDir(),
		"textModules":    []string{},
		"barPosition":    BarPositionBottom,
		"trayMode":       TrayModeNormal,
		"surfaceOpacity": SurfaceOpacityOpaque,
		"mediaCompact":   false,
		"timerProgress":  true,
		"notifyPosition": OverlayPositionAuto,
		"osdPosition":    OverlayPositionAuto,
		"borderRadius":   0,
		"diskPaths":      defaultDiskPaths(),
		"workspaceStyle": WorkspaceStyleNumbers,
	}
}

// updateMu serializes the read/modify/write of the whole file. mediaPlayer is
// saved on the main loop while textModules is saved off it, so without one lock
// the last writer could drop the other's key.
var updateMu sync.Mutex

// One log line per distinct settings-file failure, with no file contents.
var (
	nonObjectSettingsOnce   sync.Once
	nonArrayTextModulesOnce sync.Once
	nonArrayDiskPathsOnce   sync.Once
	nonArrayModulesOnce     sync.Once
)

// TextModuleIDs lists the modules whose label can switch between the icon and
// the existing text label, in the canonical order the file stores.
var TextModuleIDs = [...]string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "updates"}

// Persisted strings for the bar edge, the tray mode and the surface opacity.
// An absent or unknown value falls back to the bottom edge, the normal icon
// row and the opaque surface.
const (
	BarPositionTop       = "top"
	BarPositionBottom    = "bottom"
	TrayModeNormal       = "normal"
	TrayModeDrawer       = "drawer"
	SurfaceOpacityOpaque = "opaque"
	SurfaceOpacityDimmed = "dim"
	// Overlay positions apply to the OSD and notification popups
	// independently. "auto" sits opposite the bar.
	OverlayPositionAuto   = "auto"
	OverlayPositionTop    = "top"
	OverlayPositionBottom = "bottom"
	// WorkspaceStyle selects the drawn workspace form. "numbers" is the
	// shipped flush-block style and also the fallback for an absent, empty or
	// unknown value. "pills" draws the dot and capsule style.
	WorkspaceStyleNumbers = "numbers"
	WorkspaceStylePills   = "pills"
)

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
	"workspaces", "media", "recording", "tray", "updates",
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
	MediaPlayer  string
	WallpaperDir string
	TextModules  []string
	// BarPosition is "top", "bottom" or "" when the file has no valid value.
	BarPosition string
	// TrayMode is "normal", "drawer" or "" when the file has no valid value.
	TrayMode string
	// SurfaceOpacity is "opaque", "dim" or "" when the file has no valid
	// value; the default is opaque.
	SurfaceOpacity string
	// MediaCompact is the media label form; the default is the full label.
	MediaCompact bool
	// TimerProgress controls the bar's timer progress line; the default is on.
	TimerProgress bool
	// NotifyPosition is "auto", "top", "bottom" or "" when the file has no
	// valid value; the default is opposite the bar.
	NotifyPosition string
	// OSDPosition is "auto", "top", "bottom" or "" when the file has no valid
	// value; the default is opposite the bar.
	OSDPosition string
	// BorderRadius is the optional menu corner radius, 0-16. It is nil when
	// the file has no valid value, so menus stay at their sharp defaults.
	BorderRadius *int
	// DiskPaths lists the directories or mount points for the disk card, in the
	// owner's order. It is DefaultDiskPaths when the key is omitted, and an
	// explicit empty array is a valid empty list.
	DiskPaths []string
	// DiskPathsSet reports whether layout.json carried a settings.diskPaths
	// array. It distinguishes an explicit empty list from an omitted key.
	DiskPathsSet bool
	// WorkspaceStyle is "numbers", "pills" or "" when the file has no valid
	// value; the default is the numbered flush-block style.
	WorkspaceStyle string
	Modules        []Module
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
		"recording", "tray", "updates", "cpu", "memory", "disk", "ai",
		"github", "bluetooth", "wifi", "volume", "battery", "clock",
	}
	for order, id := range right {
		modules = append(modules, Module{ID: id, Enabled: true, Section: SectionRight, Order: order})
	}
	return modules
}

// migrateModuleID folds the legacy Nix-only module name into the universal
// last-update module. Every load path runs it before validation, so an
// existing layout.json keeps the row's section, order, enabled state and text
// mode exactly where the owner left it.
func migrateModuleID(id string) string {
	if id == "nix" {
		return "updates"
	}
	return id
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
		module.ID = migrateModuleID(module.ID)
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
		return Values{TimerProgress: true}, err
	}
	document, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		return valuesFromDocument(map[string]any{}), nil
	}
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	return valuesFromDocument(document), nil
}

// valuesFromDocument decodes a parsed layout document with the same rules as
// Load, so a file watcher can reuse the decoding without rereading through Load.
func valuesFromDocument(document map[string]any) Values {
	if document == nil {
		document = map[string]any{}
	}
	diskPaths, diskPathsSet := diskPathSetting(document)
	return Values{
		MediaPlayer:    stringSetting(document, "mediaPlayer"),
		WallpaperDir:   strings.TrimSpace(stringSetting(document, "wallpaperDir")),
		TextModules:    textModuleSetting(document),
		BarPosition:    barPositionSetting(document),
		TrayMode:       trayModeSetting(document),
		SurfaceOpacity: surfaceOpacitySetting(document),
		MediaCompact:   boolSetting(document, "mediaCompact"),
		TimerProgress:  boolField(settingsObject(document), "timerProgress", true),
		NotifyPosition: overlayPositionSetting(document, "notifyPosition"),
		OSDPosition:    overlayPositionSetting(document, "osdPosition"),
		BorderRadius:   borderRadiusSetting(document),
		DiskPaths:      diskPaths,
		DiskPathsSet:   diskPathsSet,
		WorkspaceStyle: workspaceStyleSetting(document),
		Modules:        moduleSetting(document),
	}
}

// SaveMediaPlayer updates settings.mediaPlayer in place and writes the file
// through a temporary file in the same directory followed by a rename. Unknown
// top-level keys and unknown settings keys are preserved.
func SaveMediaPlayer(player string) error {
	return updateSettings(func(settings map[string]any) {
		settings["mediaPlayer"] = player
	})
}

// SaveTextModules updates settings.textModules and writes the file the same way
// SaveMediaPlayer does, preserving the other settings and unknown keys.
func SaveTextModules(ids []string) error {
	list := canonicalTextModules(ids)
	return updateSettings(func(settings map[string]any) {
		settings["textModules"] = list
	})
}

// SaveViewState stores the bar edge, tray mode, surface opacity, media label
// form, and optionally workspace style in one atomic write, preserving every
// other setting and unknown key. Every value is validated so a typo cannot
// leave the file with a value the bar would reject on the next start.
func SaveViewState(position, mode, opacity string, mediaCompact bool, workspaceStyle ...string) error {
	if position != BarPositionTop && position != BarPositionBottom {
		return fmt.Errorf("settings: bar position %q is not top or bottom", position)
	}
	if mode != TrayModeNormal && mode != TrayModeDrawer {
		return fmt.Errorf("settings: tray mode %q is not normal or drawer", mode)
	}
	if opacity != SurfaceOpacityOpaque && opacity != SurfaceOpacityDimmed {
		return fmt.Errorf("settings: surface opacity %q is not opaque or dim", opacity)
	}
	style := ""
	if len(workspaceStyle) > 0 {
		style = workspaceStyle[0]
		if style != WorkspaceStyleNumbers && style != WorkspaceStylePills {
			return fmt.Errorf("settings: workspace style %q is not numbers or pills", style)
		}
	}
	return updateSettings(func(settings map[string]any) {
		settings["barPosition"] = position
		settings["trayMode"] = mode
		settings["surfaceOpacity"] = opacity
		settings["mediaCompact"] = mediaCompact
		if style != "" {
			settings["workspaceStyle"] = style
		}
	})
}

// SaveWorkspaceStyle updates settings.workspaceStyle and writes the file
// through the same lock and temp+rename path, preserving every other setting
// and unknown key. Only the two known style names are accepted, so a typo can
// never leave a value the bar would silently replace on the next start.
func SaveWorkspaceStyle(style string) error {
	if style != WorkspaceStyleNumbers && style != WorkspaceStylePills {
		return fmt.Errorf("settings: workspace style %q is not numbers or pills", style)
	}
	return updateSettings(func(settings map[string]any) {
		settings["workspaceStyle"] = style
	})
}

// SaveModules updates the top-level modules array and writes the file through
// the same lock and temp+rename path as the settings keys, so a layout change
// preserves settings.mediaPlayer, settings.textModules, settings.barPosition,
// settings.trayMode, settings.surfaceOpacity, settings.mediaCompact,
// settings.timerProgress, settings.workspaceStyle and unknown keys.
func SaveModules(modules []Module) error {
	normalized := normalizeModules(modules)
	return updateDocument(func(document map[string]any) {
		document["modules"] = encodeModules(normalized)
	})
}

// SeedDefaults creates a missing layout.json with the version, default module
// layout and all thirteen default settings. On an existing valid file it fills
// only absent keys in one atomic write, preserving present values (false and []
// included), unknown keys and the file mode. A complete file is not rewritten,
// and malformed files, non-object settings and symlinks are left untouched.
func SeedDefaults() error {
	return updateDocumentWhere(func(path string, document map[string]any) bool {
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		return seedDefaults(document)
	})
}

func updateSettings(update func(map[string]any)) error {
	return updateDocument(func(document map[string]any) {
		update(ensureSettingsObject(document))
	})
}

// ensureSettingsObject returns the settings object, repairing a present
// non-object value to an empty object for a save.
func ensureSettingsObject(document map[string]any) map[string]any {
	if settings, ok := document["settings"].(map[string]any); ok {
		return settings
	}
	if _, present := document["settings"]; present {
		nonObjectSettingsOnce.Do(func() {
			log.Printf("obar: settings is not an object; using defaults")
		})
	}
	settings := map[string]any{}
	document["settings"] = settings
	return settings
}

// seedDefaults fills every absent key with its shipped default and reports
// whether anything changed. Present values, explicit false, explicit empty
// arrays and unknown keys are never replaced. A present non-object settings
// block is left untouched.
func seedDefaults(document map[string]any) bool {
	raw, settingsPresent := document["settings"]
	var settings map[string]any
	if settingsPresent {
		var ok bool
		settings, ok = raw.(map[string]any)
		if !ok {
			return false
		}
	}
	changed := false
	if _, present := document["version"]; !present {
		document["version"] = 1
		changed = true
	}
	if _, present := document["modules"]; !present {
		document["modules"] = encodeModules(DefaultModules())
		changed = true
	}
	if !settingsPresent {
		document["settings"] = defaultSettings()
		return true
	}
	for key, value := range defaultSettings() {
		if _, present := settings[key]; !present {
			settings[key] = value
			changed = true
		}
	}
	return changed
}

// defaultDiskPaths returns the shipped folder list as a copy, so a caller can
// never mutate the package default through a loaded value.
func defaultDiskPaths() []string {
	return append([]string(nil), DefaultDiskPaths...)
}

// updateDocument serializes one read/modify/write of the whole file. The caller
// may touch either the settings object or the top-level document.
func updateDocument(update func(map[string]any)) error {
	return updateDocumentWhere(func(_ string, document map[string]any) bool {
		ensureSettingsObject(document)
		update(document)
		seedDefaults(document)
		return true
	})
}

// updateDocumentWhere serializes one read/modify/write of the whole file. The
// update callback receives the resolved path and parsed document and reports
// whether to write; false leaves the file untouched. A missing file starts as a
// fresh versioned document.
func updateDocumentWhere(update func(path string, document map[string]any) bool) error {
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
	if document == nil {
		return fmt.Errorf("settings: parse layout: layout must be a JSON object")
	}
	if !update(path, document) {
		return nil
	}

	if _, ok := document["version"]; !ok {
		document["version"] = 1
	}

	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode layout: %w", err)
	}
	data = append(data, '\n')
	if len(data) > maxLayoutFileBytes {
		compact, err := json.Marshal(document)
		if err != nil {
			return fmt.Errorf("settings: encode layout: %w", err)
		}
		data = append(compact, '\n')
		if len(data) > maxLayoutFileBytes {
			return fmt.Errorf("settings: layout file is too large")
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create config directory: %w", err)
	}
	// A new file keeps os.CreateTemp's private 0o600; an existing regular file
	// keeps its own permission bits, so a save never widens or tightens the
	// owner's chosen mode.
	var preserveMode bool
	var mode os.FileMode
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		preserveMode = true
		mode = info.Mode().Perm()
	}
	temp, err := os.CreateTemp(dir, ".layout-*.json")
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
	if preserveMode {
		if err := temp.Chmod(mode); err != nil {
			cleanup()
			return fmt.Errorf("settings: chmod temporary file: %w", err)
		}
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("settings: flush layout: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("settings: replace layout: %w", err)
	}
	parent, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("settings: layout replaced, but sync directory: %w", err)
	}
	if err := parent.Sync(); err != nil {
		_ = parent.Close()
		return fmt.Errorf("settings: layout replaced, but sync directory: %w", err)
	}
	return parent.Close()
}

func read(path string) (map[string]any, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxLayoutFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxLayoutFileBytes {
		return nil, fmt.Errorf("settings: layout file is too large")
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("settings: parse layout: %w", err)
	}
	// A top-level JSON null leaves document nil; Load treats it as an empty
	// document like before, while write paths refuse to replace it.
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
		id = migrateModuleID(id)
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

// diskPathSetting reads settings.diskPaths. It reports the shipped defaults
// (with set false) when the key is omitted or is not an array. A present array
// is canonicalized and reported with set true, so an explicit empty list stays
// empty instead of falling back to the defaults.
func diskPathSetting(document map[string]any) ([]string, bool) {
	settings := settingsObject(document)
	raw, present := settings["diskPaths"]
	if !present {
		return defaultDiskPaths(), false
	}
	list, ok := raw.([]any)
	if !ok {
		nonArrayDiskPathsOnce.Do(func() {
			log.Printf("obar: settings.diskPaths is not an array; using the default folders")
		})
		return defaultDiskPaths(), false
	}
	paths := make([]string, 0, len(list))
	for _, entry := range list {
		path, ok := entry.(string)
		if !ok {
			continue
		}
		paths = append(paths, path)
	}
	return canonicalDiskPaths(paths), true
}

// canonicalDiskPaths trims, drops empty entries and deduplicates paths without
// reordering them, then keeps at most MaxDiskPaths. Nil is returned for an
// empty result so the JSON key stays a clean empty array.
func canonicalDiskPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	list := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		list = append(list, path)
		if len(list) == MaxDiskPaths {
			break
		}
	}
	if len(list) == 0 {
		return nil
	}
	return list
}

// barPositionSetting reads settings.barPosition. A missing or unknown value
// returns "" so the caller keeps its current default (the bottom edge).
func barPositionSetting(document map[string]any) string {
	value := stringSetting(document, "barPosition")
	if value == BarPositionTop || value == BarPositionBottom {
		return value
	}
	return ""
}

// trayModeSetting reads settings.trayMode. A missing or unknown value returns
// "" so the caller keeps its current default (the normal icon row).
func trayModeSetting(document map[string]any) string {
	value := stringSetting(document, "trayMode")
	if value == TrayModeNormal || value == TrayModeDrawer {
		return value
	}
	return ""
}

// surfaceOpacitySetting reads settings.surfaceOpacity. A missing or unknown
// value returns "" so the caller keeps the opaque default.
func surfaceOpacitySetting(document map[string]any) string {
	value := stringSetting(document, "surfaceOpacity")
	if value == SurfaceOpacityOpaque || value == SurfaceOpacityDimmed {
		return value
	}
	return ""
}

// overlayPositionSetting reads one overlay position setting. A missing or
// unknown value returns "" so the caller keeps the automatic opposite-the-bar
// default.
func overlayPositionSetting(document map[string]any, key string) string {
	value := stringSetting(document, key)
	if value == OverlayPositionAuto || value == OverlayPositionTop || value == OverlayPositionBottom {
		return value
	}
	return ""
}

// workspaceStyleSetting reads settings.workspaceStyle. A missing, empty or
// unknown value returns "" so the caller keeps the numbered default.
func workspaceStyleSetting(document map[string]any) string {
	value := stringSetting(document, "workspaceStyle")
	if value == WorkspaceStyleNumbers || value == WorkspaceStylePills {
		return value
	}
	return ""
}

// borderRadiusSetting reads settings.borderRadius. It accepts only a finite,
// non-negative integer and clamps it to BorderRadiusMax. A missing, negative,
// fractional, non-numeric or non-finite value returns nil so the caller keeps
// the sharp 0 px menu default.
func borderRadiusSetting(document map[string]any) *int {
	settings := settingsObject(document)
	raw, present := settings["borderRadius"]
	if !present {
		return nil
	}
	value, ok := raw.(float64)
	if !ok {
		return nil
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	if value < 0 || math.Trunc(value) != value {
		return nil
	}
	radius := int(value)
	if radius > BorderRadiusMax {
		radius = BorderRadiusMax
	}
	return &radius
}

// boolSetting reads one boolean setting and treats a missing or non-boolean
// value as false.
func boolSetting(document map[string]any, key string) bool {
	settings := settingsObject(document)
	value, _ := settings[key].(bool)
	return value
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
		id = migrateModuleID(id)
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
