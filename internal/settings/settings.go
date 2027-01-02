// Package settings reads and writes the OBAR configuration file,
// ${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml, with seamless
// backward-compatible import from legacy layout.json. Interactive saves use a
// comment-preserving surgical TOML patcher so user comments, formatting, and
// unknown keys remain intact.
package settings

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

const (
	configRelativePath = "obar/config.toml"
	legacyRelativePath = "obar/layout.json"
	// maxConfigFileBytes bounds one config read/write so a corrupted or hostile
	// file cannot make the bar allocate without limit.
	maxConfigFileBytes = 1 << 20
)

// BorderRadiusMax is the largest bar.border_radius the menu chrome accepts;
// a larger integer is clamped rather than rejected on startup Load.
const BorderRadiusMax = int(theme.BorderRadiusMax)

// MaxDiskPaths is the most disk.paths entries the disk card scans. The card's
// six categorical meter colours match one folder each.
const MaxDiskPaths = 6

// DefaultDiskPaths is the shipped folder list, used verbatim when config.toml
// has no disk.paths key. An explicit empty array stays empty.
var DefaultDiskPaths = []string{"~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"}

// updateMu serializes every read/modify/write of config.toml.
var updateMu sync.Mutex

var legacyMigrateLogOnce sync.Once

// TextModuleIDs lists the modules whose label can switch between the icon and
// the existing text label, in the canonical order the file stores.
var TextModuleIDs = [...]string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "updates"}

// Persisted strings for the bar edge, tray mode, surface opacity, overlays,
// and workspace style.
const (
	BarPositionTop        = "top"
	BarPositionBottom     = "bottom"
	TrayModeNormal        = "normal"
	TrayModeDrawer        = "drawer"
	SurfaceOpacityOpaque  = "opaque"
	SurfaceOpacityDimmed  = "dim"
	OverlayPositionAuto   = "auto"
	OverlayPositionTop    = "top"
	OverlayPositionBottom = "bottom"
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

// ModuleIDs lists every module the layout file knows, in the canonical
// catalogue order used when normalizing an incomplete layout.
var ModuleIDs = [...]string{
	"workspaces", "media", "recording", "tray", "updates",
	"cpu", "memory", "disk", "ai", "github",
	"bluetooth", "wifi", "volume", "battery", "clock",
}

// Module is one row of the layout arrangement. Disabled rows keep their
// section and order so re-enabling a module returns it to the same slot.
type Module struct {
	ID      string
	Enabled bool
	Section Section
	Order   int
}

// Values is the subset of settings the bar reads.
type Values struct {
	MediaPlayer    string
	WallpaperDir   string
	TextModules    []string
	LabelModules   []string
	BarPosition    string
	TrayMode       string
	SurfaceOpacity string
	MediaCompact   bool
	TimerProgress  bool
	NotifyPosition string
	OSDPosition    string
	BorderRadius   *int
	DiskPaths      []string
	DiskPathsSet   bool
	WorkspaceStyle string
	Modules        []Module
}

// DefaultModules is the shipped three-column bar arrangement: updates then
// workspaces left, media centred, the seven right-side modules enabled starting
// with recording, and the remaining modules disabled in their catalogue order
// so the layout editor can enable them. Its row order matches parsing
// DefaultConfigTOML().
func DefaultModules() []Module {
	modules := make([]Module, 0, len(ModuleIDs))
	modules = append(modules,
		Module{ID: "updates", Enabled: true, Section: SectionLeft, Order: 0},
		Module{ID: "workspaces", Enabled: true, Section: SectionLeft, Order: 1},
		Module{ID: "media", Enabled: true, Section: SectionCenter, Order: 0},
	)
	right := [...]struct {
		id      string
		enabled bool
	}{
		{"recording", true},
		{"tray", true},
		{"bluetooth", true},
		{"wifi", true},
		{"volume", true},
		{"battery", true},
		{"clock", true},
		{"cpu", false},
		{"memory", false},
		{"disk", false},
		{"ai", false},
		{"github", false},
	}
	for order, entry := range right {
		modules = append(modules, Module{ID: entry.id, Enabled: entry.enabled, Section: SectionRight, Order: order})
	}
	return modules
}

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
	case "updates", "workspaces":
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

// normalizeModules applies migration rules and returns the full known set in
// section then order.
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

// ValidLabelModule reports whether id can show a value beside its icon on
// right-click. Every text module except volume supports it.
func ValidLabelModule(id string) bool {
	return ValidTextModule(id) && id != "volume"
}

func xdgConfigDir() (string, error) {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("settings: home directory: %w", err)
		}
		config = filepath.Join(home, ".config")
	}
	return config, nil
}

// Path resolves ${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml without
// creating it.
func Path() (string, error) {
	base, err := xdgConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, configRelativePath), nil
}

// LegacyPath resolves ${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json.
func LegacyPath() (string, error) {
	base, err := xdgConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, legacyRelativePath), nil
}

// Load reads config.toml (falling back to legacy layout.json if config.toml
// does not exist yet). Missing files return the shipped defaults; a malformed
// file returns an error so the caller keeps its in-memory defaults.
func Load() (Values, error) {
	path, err := Path()
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	raw, err := readRawFile(path)
	if err == nil {
		doc, parseErr := parseTOMLMap(raw)
		if parseErr != nil {
			return Values{TimerProgress: true}, parseErr
		}
		return valuesFromTOML(doc), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Values{TimerProgress: true}, err
	}
	// Seamless fallback to legacy layout.json if present.
	if legacyPath, legErr := LegacyPath(); legErr == nil {
		if values, err := readLegacyJSON(legacyPath); err == nil {
			return values, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return Values{TimerProgress: true}, err
		}
	}
	return valuesFromTOML(map[string]any{}), nil
}

// LoadAndSeed reads config.toml once for startup and seeds any missing defaults
// in the same locked pass. A complete config is only read and never rewritten;
// a missing config is created from the legacy layout.json when present or from
// the shipped defaults otherwise. A valid config whose default seeding fails
// still returns its loaded values with loadErr nil and the write failure as
// seedErr, so the caller can keep the settings it read. Symlinks and malformed
// files are left untouched.
func LoadAndSeed() (values Values, loadErr error, seedErr error) {
	updateMu.Lock()
	defer updateMu.Unlock()

	path, err := Path()
	if err != nil {
		return Values{TimerProgress: true}, err, nil
	}
	info, lstatErr := os.Lstat(path)
	if lstatErr != nil && !errors.Is(lstatErr, os.ErrNotExist) {
		return Values{TimerProgress: true}, lstatErr, nil
	}
	if lstatErr == nil && info.Mode()&os.ModeSymlink != 0 {
		raw, err := readRawFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return loadLegacyOrDefaults()
		}
		if err != nil {
			return Values{TimerProgress: true}, err, nil
		}
		doc, err := parseTOMLMap(raw)
		if err != nil {
			return Values{TimerProgress: true}, err, nil
		}
		return valuesFromTOML(doc), nil, nil
	}

	if lstatErr == nil {
		raw, err := readRawFile(path)
		if err != nil {
			return Values{TimerProgress: true}, err, nil
		}
		doc, err := parseTOMLMap(raw)
		if err != nil {
			return Values{TimerProgress: true}, err, nil
		}
		values := valuesFromTOML(doc)
		patches := missingDefaultPatches(doc)
		if len(patches) == 0 {
			return values, nil, nil
		}
		updated := patchTOML(string(raw), patches)
		if _, err := parseTOMLMap([]byte(updated)); err != nil {
			return values, nil, fmt.Errorf("settings: verify patched config.toml: %w", err)
		}
		if err := writeAtomic(path, []byte(updated)); err != nil {
			return values, nil, err
		}
		return values, nil, nil
	}

	content := DefaultConfigTOML()
	values = valuesFromTOML(map[string]any{})
	migrated := false
	if legacyPath, legErr := LegacyPath(); legErr == nil {
		legacyVals, legReadErr := readLegacyJSON(legacyPath)
		if legReadErr == nil {
			content = renderTOML(legacyVals)
			values = legacyVals
			migrated = true
		} else if !errors.Is(legReadErr, os.ErrNotExist) {
			return Values{TimerProgress: true}, legReadErr, nil
		}
	}
	writeErr := writeAtomic(path, []byte(content))
	if writeErr != nil {
		return values, nil, writeErr
	}
	if migrated {
		legacyMigrateLogOnce.Do(func() {
			log.Printf("obar: migrated settings from layout.json to config.toml (legacy file kept)")
		})
	}
	return values, nil, nil
}

// loadLegacyOrDefaults reads legacy layout.json for a dangling config.toml
// symlink fallback without creating or modifying the symlink path.
func loadLegacyOrDefaults() (Values, error, error) {
	if legacyPath, legErr := LegacyPath(); legErr == nil {
		if values, err := readLegacyJSON(legacyPath); err == nil {
			return values, nil, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return Values{TimerProgress: true}, err, nil
		}
	}
	return valuesFromTOML(map[string]any{}), nil, nil
}

// SaveMediaPlayer updates media.player in config.toml while preserving comments
// and unrelated keys.
func SaveMediaPlayer(player string) error {
	return applyPatches([]tomlPatch{
		{section: "media", key: "player", value: formatTOMLString(player)},
	})
}

// SaveTextModules updates modules.text in config.toml while preserving comments
// and unrelated keys.
func SaveTextModules(ids []string) error {
	list := canonicalTextModules(ids)
	return applyPatches([]tomlPatch{
		{section: "modules", key: "text", value: formatTOMLStringArray(list)},
	})
}

// SaveModuleDisplay updates modules.text and modules.labels in one atomic
// comment-preserving write.
func SaveModuleDisplay(text, labels []string) error {
	textList := canonicalTextModules(text)
	labelList := canonicalLabelModules(labels)
	return applyPatches([]tomlPatch{
		{section: "modules", key: "text", value: formatTOMLStringArray(textList)},
		{section: "modules", key: "labels", value: formatTOMLStringArray(labelList)},
	})
}

// SaveViewState stores the bar edge, tray mode, surface opacity, media compact
// form, and optionally workspace style in one atomic comment-preserving write.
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
	patches := []tomlPatch{
		{section: "bar", key: "position", value: formatTOMLString(position)},
		{section: "bar", key: "tray_mode", value: formatTOMLString(mode)},
		{section: "bar", key: "surface_opacity", value: formatTOMLString(opacity)},
		{section: "media", key: "compact", value: formatTOMLBool(mediaCompact)},
	}
	if style != "" {
		patches = append(patches, tomlPatch{section: "bar", key: "workspace_style", value: formatTOMLString(style)})
	}
	return applyPatches(patches)
}

// SaveWorkspaceStyle updates bar.workspace_style in config.toml while
// preserving comments and unrelated keys.
func SaveWorkspaceStyle(style string) error {
	if style != WorkspaceStyleNumbers && style != WorkspaceStylePills {
		return fmt.Errorf("settings: workspace style %q is not numbers or pills", style)
	}
	return applyPatches([]tomlPatch{
		{section: "bar", key: "workspace_style", value: formatTOMLString(style)},
	})
}

// SaveModules updates the [modules] column arrays in config.toml while
// preserving comments and all other sections.
func SaveModules(modules []Module) error {
	left, center, right, hidden := splitModulesForTOML(modules)
	return updateConfigFile(func(raw string, doc map[string]any) (string, bool, error) {
		patches := []tomlPatch{
			{section: "modules", key: "left", value: formatTOMLStringArray(left)},
			{section: "modules", key: "center", value: formatTOMLStringArray(center)},
			{section: "modules", key: "right", value: formatTOMLStringArray(right)},
		}
		modsTable := tomlTable(doc, "modules")
		_, hadHidden := modsTable["hidden"]
		if len(hidden) > 0 || hadHidden {
			patches = append(patches, tomlPatch{section: "modules", key: "hidden", value: formatTOMLStringArray(hidden)})
		}
		return patchTOML(raw, patches), true, nil
	})
}

// SeedDefaults creates a missing config.toml (auto-importing legacy
// layout.json if present without deleting it) or fills only absent known keys
// in an existing valid config.toml while preserving all comments, unknown keys,
// and present values. Symlinks and malformed files are left untouched.
func SeedDefaults() error {
	updateMu.Lock()
	defer updateMu.Unlock()

	path, err := Path()
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil
	}

	raw, err := readRawFile(path)
	if errors.Is(err, os.ErrNotExist) {
		content := DefaultConfigTOML()
		migrated := false
		if legacyPath, legErr := LegacyPath(); legErr == nil {
			legacyVals, legReadErr := readLegacyJSON(legacyPath)
			if legReadErr == nil {
				content = renderTOML(legacyVals)
				migrated = true
			} else if !errors.Is(legReadErr, os.ErrNotExist) {
				return legReadErr
			}
		}
		if writeErr := writeAtomic(path, []byte(content)); writeErr != nil {
			return writeErr
		}
		if migrated {
			legacyMigrateLogOnce.Do(func() {
				log.Printf("obar: migrated settings from layout.json to config.toml (legacy file kept)")
			})
		}
		return nil
	}
	if err != nil {
		return err
	}

	doc, parseErr := parseTOMLMap(raw)
	if parseErr != nil {
		return parseErr
	}
	patches := missingDefaultPatches(doc)
	if len(patches) == 0 {
		return nil
	}
	updated := patchTOML(string(raw), patches)
	if _, err := parseTOMLMap([]byte(updated)); err != nil {
		return fmt.Errorf("settings: verify patched config.toml: %w", err)
	}
	return writeAtomic(path, []byte(updated))
}

func missingDefaultPatches(doc map[string]any) []tomlPatch {
	var patches []tomlPatch
	addIfMissing := func(section, key, val string) {
		tbl := tomlTable(doc, section)
		if tbl == nil {
			// If a section key exists in doc as a non-table, do not clobber it.
			if _, exists := doc[section]; exists {
				return
			}
		} else if _, exists := tbl[key]; exists {
			return
		}
		patches = append(patches, tomlPatch{section: section, key: key, value: val})
	}

	addIfMissing("bar", "position", formatTOMLString(BarPositionBottom))
	addIfMissing("bar", "surface_opacity", formatTOMLString(SurfaceOpacityDimmed))
	addIfMissing("bar", "border_radius", formatTOMLInt(0))
	addIfMissing("bar", "workspace_style", formatTOMLString(WorkspaceStylePills))
	addIfMissing("bar", "tray_mode", formatTOMLString(TrayModeDrawer))

	addIfMissing("overlays", "notify_position", formatTOMLString(OverlayPositionAuto))
	addIfMissing("overlays", "osd_position", formatTOMLString(OverlayPositionAuto))

	mods := tomlTable(doc, "modules")
	_, hasLeft := mods["left"]
	_, hasCenter := mods["center"]
	_, hasRight := mods["right"]
	_, hasHidden := mods["hidden"]
	if !hasLeft && !hasCenter && !hasRight && !hasHidden {
		left, center, right, _ := splitModulesForTOML(DefaultModules())
		addIfMissing("modules", "left", formatTOMLStringArray(left))
		addIfMissing("modules", "center", formatTOMLStringArray(center))
		addIfMissing("modules", "right", formatTOMLStringArray(right))
	}
	addIfMissing("modules", "text", formatTOMLStringArray(nil))
	addIfMissing("modules", "labels", formatTOMLStringArray(nil))

	addIfMissing("media", "player", formatTOMLString(""))
	addIfMissing("media", "compact", formatTOMLBool(false))

	addIfMissing("timer", "progress", formatTOMLBool(true))

	addIfMissing("disk", "paths", formatTOMLStringArray(defaultDiskPaths()))

	addIfMissing("wallpaper", "dir", formatTOMLString(wallpaper.DefaultConfigDir()))

	return patches
}

func applyPatches(patches []tomlPatch) error {
	return updateConfigFile(func(raw string, _ map[string]any) (string, bool, error) {
		return patchTOML(raw, patches), true, nil
	})
}

func updateConfigFile(fn func(raw string, doc map[string]any) (string, bool, error)) error {
	updateMu.Lock()
	defer updateMu.Unlock()

	path, err := Path()
	if err != nil {
		return err
	}
	if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("settings: refusing to overwrite symlink %s", path)
	}
	rawBytes, err := readRawFile(path)
	var raw string
	if errors.Is(err, os.ErrNotExist) {
		raw = DefaultConfigTOML()
		if legacyPath, legErr := LegacyPath(); legErr == nil {
			legacyVals, legReadErr := readLegacyJSON(legacyPath)
			if legReadErr == nil {
				raw = renderTOML(legacyVals)
			} else if !errors.Is(legReadErr, os.ErrNotExist) {
				return legReadErr
			}
		}
	} else if err != nil {
		return err
	} else {
		raw = string(rawBytes)
	}

	doc, parseErr := parseTOMLMap([]byte(raw))
	if parseErr != nil {
		return parseErr
	}
	updated, write, err := fn(raw, doc)
	if err != nil || !write {
		return err
	}
	if len(updated) > maxConfigFileBytes {
		return fmt.Errorf("settings: config file is too large")
	}
	if _, err := parseTOMLMap([]byte(updated)); err != nil {
		return fmt.Errorf("settings: verify patched config.toml: %w", err)
	}
	return writeAtomic(path, []byte(updated))
}

func readRawFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxConfigFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigFileBytes {
		return nil, fmt.Errorf("settings: config file is too large")
	}
	return data, nil
}

func parseTOMLMap(data []byte) (map[string]any, error) {
	doc := map[string]any{}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return nil, fmt.Errorf("settings: parse config.toml: %w", err)
	}
	return doc, nil
}

func writeAtomic(path string, data []byte) error {
	if len(data) > maxConfigFileBytes {
		return fmt.Errorf("settings: config file is too large")
	}
	if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("settings: refusing to overwrite symlink %s", path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create config directory: %w", err)
	}
	var preserveMode bool
	var mode os.FileMode
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		preserveMode = true
		mode = info.Mode().Perm()
	}
	temp, err := os.CreateTemp(dir, ".config-*.toml")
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
		return fmt.Errorf("settings: write config: %w", err)
	}
	if preserveMode {
		if err := temp.Chmod(mode); err != nil {
			cleanup()
			return fmt.Errorf("settings: chmod temporary file: %w", err)
		}
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("settings: flush config: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("settings: replace config: %w", err)
	}
	parent, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("settings: config replaced, but sync directory: %w", err)
	}
	if err := parent.Sync(); err != nil {
		_ = parent.Close()
		return fmt.Errorf("settings: config replaced, but sync directory: %w", err)
	}
	return parent.Close()
}

func tomlTable(doc map[string]any, section string) map[string]any {
	if doc == nil {
		return nil
	}
	tbl, _ := doc[section].(map[string]any)
	return tbl
}

func tomlString(tbl map[string]any, key string) string {
	if tbl == nil {
		return ""
	}
	v, _ := tbl[key].(string)
	return v
}

func tomlBool(tbl map[string]any, key string, fallback bool) bool {
	if tbl == nil {
		return fallback
	}
	v, ok := tbl[key].(bool)
	if !ok {
		return fallback
	}
	return v
}

func tomlStringSlice(tbl map[string]any, key string) ([]string, bool) {
	if tbl == nil {
		return nil, false
	}
	raw, present := tbl[key]
	if !present {
		return nil, false
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, entry := range list {
		if s, ok := entry.(string); ok {
			out = append(out, s)
		}
	}
	return out, true
}

func valuesFromTOML(doc map[string]any) Values {
	barTbl := tomlTable(doc, "bar")
	overlaysTbl := tomlTable(doc, "overlays")
	modulesTbl := tomlTable(doc, "modules")
	mediaTbl := tomlTable(doc, "media")
	timerTbl := tomlTable(doc, "timer")
	diskTbl := tomlTable(doc, "disk")
	wallpaperTbl := tomlTable(doc, "wallpaper")

	barPos := tomlString(barTbl, "position")
	if barPos != BarPositionTop && barPos != BarPositionBottom {
		barPos = ""
	}
	trayMode := tomlString(barTbl, "tray_mode")
	if trayMode != TrayModeNormal && trayMode != TrayModeDrawer {
		trayMode = ""
	}
	opacity := tomlString(barTbl, "surface_opacity")
	if opacity != SurfaceOpacityOpaque && opacity != SurfaceOpacityDimmed {
		opacity = SurfaceOpacityDimmed
	}
	wsStyle := tomlString(barTbl, "workspace_style")
	if wsStyle != WorkspaceStyleNumbers && wsStyle != WorkspaceStylePills {
		wsStyle = WorkspaceStylePills
	}
	overlayVal := func(key string) string {
		v := tomlString(overlaysTbl, key)
		if v == OverlayPositionAuto || v == OverlayPositionTop || v == OverlayPositionBottom {
			return v
		}
		return ""
	}

	var radius *int
	if barTbl != nil {
		if raw, ok := barTbl["border_radius"].(int64); ok && raw >= 0 {
			r := int(raw)
			if r > BorderRadiusMax {
				r = BorderRadiusMax
			}
			radius = &r
		}
	}

	var textModules, labelModules []string
	if ids, ok := tomlStringSlice(modulesTbl, "text"); ok {
		textModules = canonicalTextModules(ids)
	}
	if ids, ok := tomlStringSlice(modulesTbl, "labels"); ok {
		labelModules = canonicalLabelModules(ids)
	}

	diskPaths, diskPathsSet := defaultDiskPaths(), false
	if paths, ok := tomlStringSlice(diskTbl, "paths"); ok {
		diskPaths, diskPathsSet = canonicalDiskPaths(paths), true
	}

	return Values{
		MediaPlayer:    tomlString(mediaTbl, "player"),
		WallpaperDir:   strings.TrimSpace(tomlString(wallpaperTbl, "dir")),
		TextModules:    textModules,
		LabelModules:   labelModules,
		BarPosition:    barPos,
		TrayMode:       trayMode,
		SurfaceOpacity: opacity,
		MediaCompact:   tomlBool(mediaTbl, "compact", false),
		TimerProgress:  tomlBool(timerTbl, "progress", true),
		NotifyPosition: overlayVal("notify_position"),
		OSDPosition:    overlayVal("osd_position"),
		BorderRadius:   radius,
		DiskPaths:      diskPaths,
		DiskPathsSet:   diskPathsSet,
		WorkspaceStyle: wsStyle,
		Modules:        modulesFromTOML(modulesTbl),
	}
}

func modulesFromTOML(tbl map[string]any) []Module {
	if tbl == nil {
		return DefaultModules()
	}
	left, hasLeft := tomlStringSlice(tbl, "left")
	center, hasCenter := tomlStringSlice(tbl, "center")
	right, hasRight := tomlStringSlice(tbl, "right")
	hidden, hasHidden := tomlStringSlice(tbl, "hidden")
	if !hasLeft && !hasCenter && !hasRight && !hasHidden {
		return DefaultModules()
	}

	seen := make(map[string]bool, len(ModuleIDs))
	parsed := make([]Module, 0, len(ModuleIDs))
	addList := func(sec Section, ids []string) {
		order := 0
		for _, raw := range ids {
			id := migrateModuleID(raw)
			if !ValidModule(id) || seen[id] {
				continue
			}
			seen[id] = true
			parsed = append(parsed, Module{ID: id, Enabled: true, Section: sec, Order: order})
			order++
		}
	}
	addList(SectionLeft, left)
	addList(SectionCenter, center)
	addList(SectionRight, right)

	// Any disabled modules remembered in custom columns.
	for _, entry := range hidden {
		sec := Section("")
		rawID := entry
		if parts := strings.SplitN(entry, ":", 2); len(parts) == 2 {
			sec = Section(parts[0])
			rawID = parts[1]
		}
		id := migrateModuleID(rawID)
		if !ValidModule(id) || seen[id] {
			continue
		}
		if !validSection(sec) {
			sec = defaultSection(id)
		}
		seen[id] = true
		parsed = append(parsed, Module{ID: id, Enabled: false, Section: sec, Order: len(parsed)})
	}

	// Any remaining known module omitted from left/center/right is disabled in
	// its default section.
	for _, id := range ModuleIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		parsed = append(parsed, Module{ID: id, Enabled: false, Section: defaultSection(id), Order: len(parsed)})
	}

	return normalizeModules(parsed)
}

func defaultDiskPaths() []string {
	return append([]string(nil), DefaultDiskPaths...)
}

func canonicalModuleList(ids []string, valid func(string) bool) []string {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = migrateModuleID(id)
		if valid(id) {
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

func canonicalTextModules(ids []string) []string {
	return canonicalModuleList(ids, ValidTextModule)
}

func canonicalLabelModules(ids []string) []string {
	return canonicalModuleList(ids, ValidLabelModule)
}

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
