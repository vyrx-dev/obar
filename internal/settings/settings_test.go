package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/wallpaper"
)

func configDir(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	return directory
}

func layoutPath(t *testing.T) string {
	t.Helper()
	path, err := Path()
	if err != nil {
		t.Fatalf("Path() = %v", err)
	}
	return path
}

func TestLoadMissingFileReturnsEmpty(t *testing.T) {
	configDir(t)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "" {
		t.Fatalf("Load() = %+v, want no media player", values)
	}
	if !values.TimerProgress {
		t.Fatal("TimerProgress = false, want the true default without a layout file")
	}
	if _, err := os.Stat(layoutPath(t)); !os.IsNotExist(err) {
		t.Fatalf("Load created the file: %v", err)
	}
}

func TestSaveCreatesTheApprovedFile(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("brave"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "brave" {
		t.Fatalf("MediaPlayer = %q, want brave", values.MediaPlayer)
	}

	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	if document["version"] != float64(1) {
		t.Fatalf("version = %v, want 1", document["version"])
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["mediaPlayer"] != "brave" {
		t.Fatalf("settings = %#v", settings)
	}
}

func TestSavePreservesUnknownKeys(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `{
  "version": 1,
  "settings": {"aiProvider": "opencode-go", "iconModules": ["cpu"]},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}],
  "futureKey": {"kept": true}
}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["mediaPlayer"] != "mpd" || settings["aiProvider"] != "opencode-go" {
		t.Fatalf("settings = %#v", settings)
	}
	modules, _ := document["modules"].([]any)
	if len(modules) != 1 {
		t.Fatalf("modules = %#v, want the original list", document["modules"])
	}
	future, _ := document["futureKey"].(map[string]any)
	if future["kept"] != true {
		t.Fatalf("futureKey = %#v, want it preserved", document["futureKey"])
	}
}

func TestSaveRejectsAMalformedFile(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := []byte("{ not json")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := SaveMediaPlayer("mpd"); err == nil {
		t.Fatal("SaveMediaPlayer() accepted a malformed file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	if string(data) != string(original) {
		t.Fatalf("malformed file was modified: %q", data)
	}
}

func TestSaveEmptyClearsTheChoice(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer(mpd) = %v", err)
	}
	if err := SaveMediaPlayer(""); err != nil {
		t.Fatalf("SaveMediaPlayer(empty) = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "" {
		t.Fatalf("MediaPlayer = %q, want automatic", values.MediaPlayer)
	}
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	player, ok := settings["mediaPlayer"].(string)
	if !ok || player != "" {
		t.Fatalf("settings.mediaPlayer = %#v, want explicit empty string", settings["mediaPlayer"])
	}
}

func TestNoTemporaryFileIsLeft(t *testing.T) {
	directory := configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(directory, "obar"))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "layout.json" {
		t.Fatalf("config directory = %v, want only layout.json", entries)
	}
}

func TestTextModulesRoundTrip(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if err := SaveTextModules([]string{"battery", "cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd preserved", values.MediaPlayer)
	}
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "battery" {
		t.Fatalf("TextModules = %v, want [cpu battery] in bar order", values.TextModules)
	}

	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	list, _ := settings["textModules"].([]any)
	if len(list) != 2 || list[0] != "cpu" || list[1] != "battery" {
		t.Fatalf("settings.textModules = %#v", settings["textModules"])
	}
}

func TestLoadTextModulesIgnoresUnknownAndDuplicateIDs(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `{"version": 1, "settings": {"textModules": ["cpu", "ghost", "cpu", "battery"]}}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "battery" {
		t.Fatalf("TextModules = %v, want [cpu battery]", values.TextModules)
	}
}

func TestLoadTextModulesIgnoresANonArray(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `{"version": 1, "settings": {"textModules": "cpu"}}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != 0 {
		t.Fatalf("TextModules = %v, want icons", values.TextModules)
	}
}

func TestSaveTextModulesPreservesUnknownKeys(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `{
  "version": 1,
  "settings": {"mediaPlayer": "brave", "aiProvider": "opencode-go", "future": [1]},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}],
  "futureKey": {"kept": true}
}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := SaveTextModules([]string{"wifi", "unknown"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["mediaPlayer"] != "brave" || settings["aiProvider"] != "opencode-go" {
		t.Fatalf("settings = %#v", settings)
	}
	list, _ := settings["textModules"].([]any)
	if len(list) != 1 || list[0] != "wifi" {
		t.Fatalf("settings.textModules = %#v, want [wifi]", settings["textModules"])
	}
	if future, _ := settings["future"].([]any); len(future) != 1 {
		t.Fatalf("unknown settings key = %#v, want it preserved", settings["future"])
	}
	if modules, _ := document["modules"].([]any); len(modules) != 1 {
		t.Fatalf("modules = %#v, want the original list", document["modules"])
	}
	future, _ := document["futureKey"].(map[string]any)
	if future["kept"] != true {
		t.Fatalf("futureKey = %#v, want it preserved", document["futureKey"])
	}
}

func TestSaveEmptyTextModulesReturnsToIcons(t *testing.T) {
	configDir(t)
	if err := SaveTextModules([]string{"cpu"}); err != nil {
		t.Fatalf("SaveTextModules(cpu) = %v", err)
	}
	if err := SaveTextModules(nil); err != nil {
		t.Fatalf("SaveTextModules(empty) = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != 0 {
		t.Fatalf("TextModules = %v, want icons", values.TextModules)
	}
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	list, ok := settings["textModules"].([]any)
	if !ok || len(list) != 0 {
		t.Fatalf("settings.textModules = %#v, want explicit empty array", settings["textModules"])
	}
}

func TestSaveTextModulesRejectsAMalformedFile(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := []byte("{ not json")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := SaveTextModules([]string{"cpu"}); err == nil {
		t.Fatal("SaveTextModules() accepted a malformed file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	if string(data) != string(original) {
		t.Fatalf("malformed file was modified: %q", data)
	}
}

// Both save paths must queue behind the one file lock, because mediaPlayer is
// written on the main loop and textModules off it.
func TestBothSavePathsUseTheSameLock(t *testing.T) {
	configDir(t)
	updateMu.Lock()
	done := make(chan error, 2)
	go func() { done <- SaveMediaPlayer("mpd") }()
	go func() { done <- SaveTextModules([]string{"cpu"}) }()
	select {
	case err := <-done:
		updateMu.Unlock()
		t.Fatalf("a save completed while the file lock was held: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	updateMu.Unlock()
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatalf("save = %v", err)
		}
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	if len(values.TextModules) != 1 || values.TextModules[0] != "cpu" {
		t.Fatalf("TextModules = %v, want [cpu]", values.TextModules)
	}
}

func TestConcurrentSavesPreserveBothKeys(t *testing.T) {
	configDir(t)
	var wait sync.WaitGroup
	for i := 0; i < 20; i++ {
		wait.Add(2)
		go func(player string) {
			defer wait.Done()
			if err := SaveMediaPlayer(player); err != nil {
				t.Errorf("SaveMediaPlayer(%q) = %v", player, err)
			}
		}(fmt.Sprintf("player-%d", i))
		go func() {
			defer wait.Done()
			if err := SaveTextModules([]string{"cpu", "battery"}); err != nil {
				t.Errorf("SaveTextModules() = %v", err)
			}
		}()
	}
	wait.Wait()

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer == "" {
		t.Fatal("concurrent saves dropped mediaPlayer")
	}
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "battery" {
		t.Fatalf("concurrent saves dropped textModules: %v", values.TextModules)
	}
}

func TestAllTenTextModulesRoundTrip(t *testing.T) {
	configDir(t)
	ids := []string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "updates"}
	if err := SaveTextModules(ids); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != len(ids) {
		t.Fatalf("TextModules = %v, want all ten", values.TextModules)
	}
	for i, id := range ids {
		if values.TextModules[i] != id {
			t.Fatalf("TextModules[%d] = %q, want %q", i, values.TextModules[i], id)
		}
	}
}

func moduleByID(t *testing.T, modules []Module, id string) Module {
	t.Helper()
	for _, module := range modules {
		if module.ID == id {
			return module
		}
	}
	t.Fatalf("module %q missing from %v", id, modules)
	return Module{}
}

func writeLayout(t *testing.T, contents string) string {
	t.Helper()
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write layout: %v", err)
	}
	return path
}

func TestLoadMissingFileReturnsTheDefaultLayout(t *testing.T) {
	configDir(t)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("Modules = %d rows, want %d", len(values.Modules), len(ModuleIDs))
	}
	if got := moduleByID(t, values.Modules, "workspaces"); got.Section != SectionLeft || got.Order != 0 || !got.Enabled {
		t.Fatalf("workspaces = %+v", got)
	}
	if got := moduleByID(t, values.Modules, "media"); got.Section != SectionCenter {
		t.Fatalf("media = %+v", got)
	}
	right := []string{"recording", "tray", "updates", "cpu", "memory", "disk", "ai", "github", "bluetooth", "wifi", "volume", "battery", "clock"}
	for order, id := range right {
		got := moduleByID(t, values.Modules, id)
		if got.Section != SectionRight || got.Order != order || !got.Enabled {
			t.Fatalf("%s = %+v, want right order %d", id, got, order)
		}
	}
	if _, err := os.Stat(layoutPath(t)); !os.IsNotExist(err) {
		t.Fatalf("Load created the file: %v", err)
	}
}

func TestModulesRoundTripPreservesSettingsAndUnknownKeys(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "settings": {"mediaPlayer": "brave", "textModules": ["cpu"], "aiProvider": "opencode-go"},
  "futureKey": {"kept": true}
}`)
	modules := DefaultModules()
	modules[0] = Module{ID: "media", Enabled: true, Section: SectionLeft, Order: 0}
	modules[1] = Module{ID: "workspaces", Enabled: true, Section: SectionLeft, Order: 1}
	if err := SaveModules(modules); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "brave" {
		t.Fatalf("mediaPlayer = %q, want brave", values.MediaPlayer)
	}
	if len(values.TextModules) != 1 || values.TextModules[0] != "cpu" {
		t.Fatalf("textModules = %v, want [cpu]", values.TextModules)
	}
	if got := moduleByID(t, values.Modules, "media"); got.Section != SectionLeft || got.Order != 0 {
		t.Fatalf("reordered media = %+v, want left first", got)
	}
	if got := moduleByID(t, values.Modules, "workspaces"); got.Section != SectionLeft || got.Order != 1 {
		t.Fatalf("reordered workspaces = %+v, want left second", got)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["mediaPlayer"] != "brave" || settings["aiProvider"] != "opencode-go" {
		t.Fatalf("settings = %#v", settings)
	}
	if future, _ := document["futureKey"].(map[string]any); future["kept"] != true {
		t.Fatalf("futureKey = %#v", document["futureKey"])
	}
	if modules, _ := document["modules"].([]any); len(modules) != len(ModuleIDs) {
		t.Fatalf("modules = %d rows, want %d", len(modules), len(ModuleIDs))
	}
}

func TestModuleMigrationDropsUnknownDuplicatesAndBadSections(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "modules": [
    {"id": "clock", "enabled": true, "section": "right", "order": 9},
    {"id": "ghost", "enabled": true, "section": "right", "order": 0},
    {"id": "clock", "enabled": false, "section": "left", "order": 0},
    {"id": "cpu", "enabled": false, "section": "middle", "order": 3},
    {"id": "media", "enabled": false, "section": "left", "order": 0},
    {"id": "updates", "enabled": true, "section": "right", "order": -2}
  ]
}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("Modules = %d rows, want %d", len(values.Modules), len(ModuleIDs))
	}
	if _, found := func() (Module, bool) {
		for _, module := range values.Modules {
			if module.ID == "ghost" {
				return module, true
			}
		}
		return Module{}, false
	}(); found {
		t.Fatal("unknown id survived the load")
	}
	if clock := moduleByID(t, values.Modules, "clock"); !clock.Enabled || clock.Section != SectionRight {
		t.Fatalf("duplicate clock = %+v, want first entry enabled on the right", clock)
	}
	if cpu := moduleByID(t, values.Modules, "cpu"); cpu.Enabled || cpu.Section != SectionRight {
		t.Fatalf("bad section cpu = %+v, want the right default and still disabled", cpu)
	}
	if media := moduleByID(t, values.Modules, "media"); media.Section != SectionLeft || media.Enabled {
		t.Fatalf("media = %+v", media)
	}
	if update := moduleByID(t, values.Modules, "updates"); update.Order != 0 {
		t.Fatalf("negative order update = %+v, want renumbered first", update)
	}
}

func TestLoadMigratesLegacyNixModuleToUpdates(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"textModules": ["cpu", "nix"]},
  "modules": [
    {"id": "clock", "enabled": true, "section": "right", "order": 0},
    {"id": "nix", "enabled": false, "section": "left", "order": 0},
    {"id": "cpu", "enabled": true, "section": "right", "order": 1}
  ]
}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	update := moduleByID(t, values.Modules, "updates")
	if update.Enabled || update.Section != SectionLeft || update.Order != 0 {
		t.Fatalf("migrated updates = %+v, want the legacy row's disabled left slot", update)
	}
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "updates" {
		t.Fatalf("textModules = %v, want [cpu updates]", values.TextModules)
	}
}

func TestMissingModulesAreAppendedEnabledInTheirDefaultSection(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "modules": [
    {"id": "media", "enabled": false, "section": "center", "order": 0},
    {"id": "clock", "enabled": true, "section": "right", "order": 0}
  ]
}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	clock := moduleByID(t, values.Modules, "clock")
	battery := moduleByID(t, values.Modules, "battery")
	if clock.Order != 0 || battery.Order <= clock.Order {
		t.Fatalf("clock=%d battery=%d, want battery appended after clock", clock.Order, battery.Order)
	}
	if !battery.Enabled {
		t.Fatal("a missing module was appended disabled")
	}
	if media := moduleByID(t, values.Modules, "media"); media.Enabled || media.Section != SectionCenter {
		t.Fatalf("disabled media slot = %+v, want it kept and disabled", media)
	}
	if workspaces := moduleByID(t, values.Modules, "workspaces"); workspaces.Section != SectionLeft || !workspaces.Enabled {
		t.Fatalf("workspaces = %+v, want appended on the left", workspaces)
	}
}

func TestSaveModulesDropsUnknownAndRenumbers(t *testing.T) {
	configDir(t)
	input := []Module{
		{ID: "clock", Enabled: true, Section: SectionRight, Order: 12},
		{ID: "ghost", Enabled: true, Section: SectionRight, Order: 0},
		{ID: "clock", Enabled: false, Section: SectionLeft, Order: 0},
		{ID: "cpu", Enabled: false, Section: SectionRight, Order: 12},
		{ID: "workspaces", Enabled: true, Section: SectionLeft, Order: 5},
		{ID: "media", Enabled: true, Section: SectionCenter, Order: 5},
	}
	if err := SaveModules(input); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	orders := map[Section]int{}
	for _, module := range values.Modules {
		if module.ID == "ghost" {
			t.Fatal("SaveModules kept an unknown id")
		}
		if module.Order != orders[module.Section] {
			t.Fatalf("%s order = %d, want %d", module.ID, module.Order, orders[module.Section])
		}
		orders[module.Section]++
	}
	if clock := moduleByID(t, values.Modules, "clock"); !clock.Enabled {
		t.Fatal("the duplicate clock replaced the first entry")
	}
	if cpu := moduleByID(t, values.Modules, "cpu"); cpu.Enabled {
		t.Fatal("the disabled slot was lost")
	}
}

func TestSaveModulesRejectsAMalformedFile(t *testing.T) {
	path := writeLayout(t, `{ not json`)
	if err := SaveModules(DefaultModules()); err == nil {
		t.Fatal("SaveModules() accepted a malformed file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	if string(data) != "{ not json" {
		t.Fatalf("malformed file was modified: %q", data)
	}
}

func TestAllThreeSavePathsShareTheLock(t *testing.T) {
	configDir(t)
	updateMu.Lock()
	done := make(chan error, 3)
	go func() { done <- SaveMediaPlayer("mpd") }()
	go func() { done <- SaveTextModules([]string{"cpu"}) }()
	go func() { done <- SaveModules(DefaultModules()) }()
	select {
	case err := <-done:
		updateMu.Unlock()
		t.Fatalf("a save completed while the file lock was held: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	updateMu.Unlock()
	for i := 0; i < 3; i++ {
		if err := <-done; err != nil {
			t.Fatalf("save = %v", err)
		}
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" || len(values.TextModules) != 1 || len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("concurrent saves lost a key: %+v", values)
	}
}

func TestConcurrentModuleAndSettingsSavesPreserveAllKeys(t *testing.T) {
	configDir(t)
	var wait sync.WaitGroup
	for i := 0; i < 20; i++ {
		wait.Add(3)
		go func(player string) {
			defer wait.Done()
			if err := SaveMediaPlayer(player); err != nil {
				t.Errorf("SaveMediaPlayer(%q) = %v", player, err)
			}
		}(fmt.Sprintf("player-%d", i))
		go func() {
			defer wait.Done()
			if err := SaveTextModules([]string{"cpu", "battery"}); err != nil {
				t.Errorf("SaveTextModules() = %v", err)
			}
		}()
		go func() {
			defer wait.Done()
			if err := SaveModules(DefaultModules()); err != nil {
				t.Errorf("SaveModules() = %v", err)
			}
		}()
	}
	wait.Wait()

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer == "" {
		t.Fatal("concurrent saves dropped mediaPlayer")
	}
	if len(values.TextModules) != 2 {
		t.Fatalf("concurrent saves dropped textModules: %v", values.TextModules)
	}
	if len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("concurrent saves dropped modules: %d rows", len(values.Modules))
	}
}

func TestMissingModulesKeyUsesDefaults(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"settings":{"mediaPlayer":"mpd"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	want := DefaultModules()
	if len(values.Modules) != len(want) {
		t.Fatalf("modules = %d rows, want the %d shipped defaults", len(values.Modules), len(want))
	}
	for index := range want {
		if values.Modules[index] != want[index] {
			t.Fatalf("modules[%d] = %+v, want %+v", index, values.Modules[index], want[index])
		}
	}
}

func TestBarStateRoundTrip(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if err := SaveTextModules([]string{"cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveBarState() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BarPosition != BarPositionTop || values.TrayMode != TrayModeDrawer {
		t.Fatalf("bar state = %q/%q, want top/drawer", values.BarPosition, values.TrayMode)
	}
	if values.SurfaceOpacity != SurfaceOpacityDimmed || !values.MediaCompact {
		t.Fatalf("appearance = %q/%v, want dim/compact", values.SurfaceOpacity, values.MediaCompact)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd preserved", values.MediaPlayer)
	}
	if len(values.TextModules) != 1 || values.TextModules[0] != "cpu" {
		t.Fatalf("TextModules = %v, want [cpu] preserved", values.TextModules)
	}

	if err := SaveViewState(BarPositionBottom, TrayModeNormal, SurfaceOpacityOpaque, false); err != nil {
		t.Fatalf("SaveBarState() = %v", err)
	}
	values, err = Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BarPosition != BarPositionBottom || values.TrayMode != TrayModeNormal {
		t.Fatalf("bar state = %q/%q, want bottom/normal", values.BarPosition, values.TrayMode)
	}
	if values.SurfaceOpacity != SurfaceOpacityOpaque || values.MediaCompact {
		t.Fatalf("appearance = %q/%v, want opaque/full", values.SurfaceOpacity, values.MediaCompact)
	}
}

func TestLoadViewStateDefaultsForAbsentOrInvalidValues(t *testing.T) {
	for name, contents := range map[string]string{
		"absent":  `{"version": 1, "settings": {}}`,
		"invalid": `{"version": 1, "settings": {"barPosition": "middle", "trayMode": "wide", "surfaceOpacity": "hazy", "mediaCompact": "yes"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.BarPosition != "" || values.TrayMode != "" {
				t.Fatalf("bar state = %q/%q, want empty defaults", values.BarPosition, values.TrayMode)
			}
			if values.SurfaceOpacity != "" || values.MediaCompact {
				t.Fatalf("appearance = %q/%v, want empty/full defaults", values.SurfaceOpacity, values.MediaCompact)
			}
		})
	}
}

func TestLoadOverlayPositionsDefaultsForAbsentOrInvalidValues(t *testing.T) {
	for name, contents := range map[string]string{
		"absent":     `{"version": 1, "settings": {}}`,
		"invalid":    `{"version": 1, "settings": {"notifyPosition": "middle", "osdPosition": 3}}`,
		"non-string": `{"version": 1, "settings": {"notifyPosition": true, "osdPosition": ["top"]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.NotifyPosition != "" || values.OSDPosition != "" {
				t.Fatalf("positions = %q/%q, want empty defaults", values.NotifyPosition, values.OSDPosition)
			}
		})
	}
}

func TestLoadOverlayPositionsAreIndependent(t *testing.T) {
	for _, position := range []string{OverlayPositionAuto, OverlayPositionTop, OverlayPositionBottom} {
		t.Run(position, func(t *testing.T) {
			writeLayout(t, `{"version": 1, "settings": {"notifyPosition": "`+position+`", "osdPosition": "`+position+`"}}`)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.NotifyPosition != position || values.OSDPosition != position {
				t.Fatalf("positions = %q/%q, want %q for both", values.NotifyPosition, values.OSDPosition, position)
			}
		})
	}

	writeLayout(t, `{"version": 1, "settings": {"notifyPosition": "top", "osdPosition": "bottom"}}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.NotifyPosition != OverlayPositionTop || values.OSDPosition != OverlayPositionBottom {
		t.Fatalf("positions = %q/%q, want top/bottom independently", values.NotifyPosition, values.OSDPosition)
	}
}

func TestSaveViewStatePreservesOverlayPositions(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "settings": {"notifyPosition": "top", "osdPosition": "bottom"}
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["notifyPosition"] != OverlayPositionTop || settings["osdPosition"] != OverlayPositionBottom {
		t.Fatalf("overlay positions = %#v, want top/bottom preserved", settings)
	}

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.NotifyPosition != OverlayPositionTop || values.OSDPosition != OverlayPositionBottom {
		t.Fatalf("loaded positions = %q/%q, want top/bottom preserved", values.NotifyPosition, values.OSDPosition)
	}
}

func TestSaveModulesPreservesOverlayPositions(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "settings": {"notifyPosition": "bottom", "osdPosition": "top"}
}`)
	if err := SaveModules(DefaultModules()); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["notifyPosition"] != OverlayPositionBottom || settings["osdPosition"] != OverlayPositionTop {
		t.Fatalf("overlay positions = %#v, want bottom/top preserved", settings)
	}
}

func TestSaveViewStatePreservesSettingsAndUnknownKeys(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "settings": {"mediaPlayer": "brave", "textModules": ["wifi"], "aiProvider": "opencode-go", "future": [1]},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}],
  "futureKey": {"kept": true}
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveBarState() = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	if settings["mediaPlayer"] != "brave" || settings["aiProvider"] != "opencode-go" {
		t.Fatalf("settings = %#v", settings)
	}
	if list, _ := settings["textModules"].([]any); len(list) != 1 || list[0] != "wifi" {
		t.Fatalf("settings.textModules = %#v", settings["textModules"])
	}
	if settings["barPosition"] != BarPositionTop || settings["trayMode"] != TrayModeDrawer {
		t.Fatalf("bar state = %#v", settings)
	}
	if settings["surfaceOpacity"] != SurfaceOpacityDimmed || settings["mediaCompact"] != true {
		t.Fatalf("appearance = %#v", settings)
	}
	if modules, _ := document["modules"].([]any); len(modules) != 1 {
		t.Fatalf("modules = %#v, want the original list", document["modules"])
	}
	if future, _ := document["futureKey"].(map[string]any); future["kept"] != true {
		t.Fatalf("futureKey = %#v, want it preserved", document["futureKey"])
	}
}

func TestSaveViewStateRejectsAMalformedFile(t *testing.T) {
	path := writeLayout(t, `{ not json`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err == nil {
		t.Fatal("SaveBarState() accepted a malformed file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	if string(data) != "{ not json" {
		t.Fatalf("malformed file was modified: %q", data)
	}
}

func TestLoadRejectsAnOversizedFile(t *testing.T) {
	directory := configDir(t)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"version": 1, "settings": {"mediaPlayer": "mpd"}}` + strings.Repeat(" ", maxLayoutFileBytes)
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("Load() = %v, want a too-large error", err)
	}
}

func TestSaveViewStateRejectsInvalidValues(t *testing.T) {
	configDir(t)
	if err := SaveViewState("middle", TrayModeNormal, SurfaceOpacityOpaque, false); err == nil {
		t.Fatal("SaveViewState accepted an invalid position")
	}
	if err := SaveViewState(BarPositionTop, "wide", SurfaceOpacityOpaque, false); err == nil {
		t.Fatal("SaveViewState accepted an invalid tray mode")
	}
	if err := SaveViewState(BarPositionTop, TrayModeNormal, "hazy", false); err == nil {
		t.Fatal("SaveViewState accepted an invalid surface opacity")
	}
}

func TestNewFileDefaultsTo0600(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	info, err := os.Stat(layoutPath(t))
	if err != nil {
		t.Fatalf("stat layout: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("new file mode = %o, want 0600", got)
	}
}

func TestSavePreservesExistingMode(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o640} {
		t.Run(fmt.Sprintf("%o", mode), func(t *testing.T) {
			directory := configDir(t)
			path := filepath.Join(directory, "obar", "layout.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(path, []byte(`{"version": 1}`), mode); err != nil {
				t.Fatalf("write: %v", err)
			}
			if err := SaveMediaPlayer("mpd"); err != nil {
				t.Fatalf("SaveMediaPlayer() = %v", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("stat: %v", err)
			}
			if got := info.Mode().Perm(); got != mode {
				t.Fatalf("mode after save = %o, want %o preserved", got, mode)
			}
		})
	}
}

func TestBorderRadiusSettingValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want *int
	}{
		{name: "absent", body: `{"version": 1, "settings": {}}`, want: nil},
		{name: "zero", body: `{"version": 1, "settings": {"borderRadius": 0}}`, want: intPointer(0)},
		{name: "eight", body: `{"version": 1, "settings": {"borderRadius": 8}}`, want: intPointer(8)},
		{name: "clamped", body: `{"version": 1, "settings": {"borderRadius": 99}}`, want: intPointer(BorderRadiusMax)},
		{name: "negative", body: `{"version": 1, "settings": {"borderRadius": -4}}`, want: nil},
		{name: "fractional", body: `{"version": 1, "settings": {"borderRadius": 4.5}}`, want: nil},
		{name: "string", body: `{"version": 1, "settings": {"borderRadius": "8"}}`, want: nil},
		{name: "bool", body: `{"version": 1, "settings": {"borderRadius": true}}`, want: nil},
		{name: "object", body: `{"version": 1, "settings": {"borderRadius": {"v": 8}}}`, want: nil},
		{name: "array", body: `{"version": 1, "settings": {"borderRadius": [8]}}`, want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			writeLayout(t, test.body)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			switch {
			case test.want == nil && values.BorderRadius != nil:
				t.Fatalf("BorderRadius = %d, want nil", *values.BorderRadius)
			case test.want != nil && values.BorderRadius == nil:
				t.Fatalf("BorderRadius = nil, want %d", *test.want)
			case test.want != nil && *values.BorderRadius != *test.want:
				t.Fatalf("BorderRadius = %d, want %d", *values.BorderRadius, *test.want)
			}
		})
	}
}

func TestBorderRadiusSurvivesViewStateAndModuleSaves(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"borderRadius": 8, "mediaPlayer": "mpd"},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}]
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	if got := layoutBorderRadius(t); got != 8 {
		t.Fatalf("borderRadius after SaveViewState = %v, want 8", got)
	}
	if err := SaveMediaPlayer("brave"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if got := layoutBorderRadius(t); got != 8 {
		t.Fatalf("borderRadius after SaveMediaPlayer = %v, want 8", got)
	}
	if err := SaveTextModules([]string{"cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	if got := layoutBorderRadius(t); got != 8 {
		t.Fatalf("borderRadius after SaveTextModules = %v, want 8", got)
	}
	if err := SaveModules([]Module{{ID: "clock", Enabled: true, Section: SectionRight, Order: 0}}); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	if got := layoutBorderRadius(t); got != 8 {
		t.Fatalf("borderRadius after SaveModules = %v, want 8", got)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BorderRadius == nil || *values.BorderRadius != 8 {
		t.Fatalf("reloaded BorderRadius = %v, want 8", values.BorderRadius)
	}
}

func TestDiskPathsDefaultWhenOmitted(t *testing.T) {
	for name, contents := range map[string]string{
		"absent":        `{"version": 1, "settings": {}}`,
		"no settings":   `{"version": 1}`,
		"non-object":    `{"version": 1, "settings": "nope"}`,
		"non-array key": `{"version": 1, "settings": {"diskPaths": "/mnt/data"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.DiskPathsSet {
				t.Fatal("DiskPathsSet = true, want false for a missing or non-array key")
			}
			assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
		})
	}
}

func TestDiskPathsMissingFileUsesDefaults(t *testing.T) {
	configDir(t)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.DiskPathsSet {
		t.Fatal("DiskPathsSet = true, want false without a layout file")
	}
	assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
}

func TestDiskPathsExplicitEmptyStaysEmpty(t *testing.T) {
	for name, contents := range map[string]string{
		"empty": `{"version": 1, "settings": {"diskPaths": []}}`,
		"blank": `{"version": 1, "settings": {"diskPaths": ["", "   "]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if !values.DiskPathsSet {
				t.Fatal("DiskPathsSet = false, want true for a present array")
			}
			if len(values.DiskPaths) != 0 {
				t.Fatalf("DiskPaths = %v, want an explicit empty list", values.DiskPaths)
			}
		})
	}
}

func TestDiskPathsNormalizeAndDeduplicate(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"diskPaths": [" ~/Projects ", "", "~/Projects", "/mnt/data", 7, "   ", "/data/games"]}
}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if !values.DiskPathsSet {
		t.Fatal("DiskPathsSet = false, want true for a present array")
	}
	assertDiskPathList(t, values.DiskPaths, []string{"~/Projects", "/mnt/data", "/data/games"})
}

func TestDiskPathsCapAtMaxDiskPaths(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"diskPaths": ["~/a", "~/b", "~/b", "~/c", "~/d", "~/e", "~/f", "~/g"]}
}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	want := []string{"~/a", "~/b", "~/c", "~/d", "~/e", "~/f"}
	if MaxDiskPaths != 6 {
		t.Fatalf("MaxDiskPaths = %d, want 6", MaxDiskPaths)
	}
	assertDiskPathList(t, values.DiskPaths, want)
}

func TestDiskPathsSurviveEverySettingsSave(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"diskPaths": ["~/Projects", "/mnt/games"], "mediaPlayer": "mpd"},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}]
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	assertLayoutDiskPaths(t, []string{"~/Projects", "/mnt/games"})
	if err := SaveMediaPlayer("brave"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	assertLayoutDiskPaths(t, []string{"~/Projects", "/mnt/games"})
	if err := SaveTextModules([]string{"cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	assertLayoutDiskPaths(t, []string{"~/Projects", "/mnt/games"})
	if err := SaveModules([]Module{{ID: "clock", Enabled: true, Section: SectionRight, Order: 0}}); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	assertLayoutDiskPaths(t, []string{"~/Projects", "/mnt/games"})

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.DiskPaths) != 2 || values.DiskPaths[0] != "~/Projects" || values.DiskPaths[1] != "/mnt/games" {
		t.Fatalf("reloaded DiskPaths = %v, want the configured paths", values.DiskPaths)
	}
}

func TestExplicitEmptyDiskPathsSurviveEverySave(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"diskPaths": []},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}]
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	assertLayoutDiskPaths(t, nil)
	if err := SaveModules([]Module{{ID: "clock", Enabled: true, Section: SectionRight, Order: 0}}); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	assertLayoutDiskPaths(t, nil)

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if !values.DiskPathsSet || len(values.DiskPaths) != 0 {
		t.Fatalf("reloaded DiskPaths = %v (set %v), want the explicit empty list", values.DiskPaths, values.DiskPathsSet)
	}
}

// TestSettingsSaveSeedsDefaults: every settings save fills absent shipped
// defaults so the owner can edit them, while preserving saved values.
func TestSettingsSaveSeedsDefaults(t *testing.T) {
	saves := map[string]struct {
		save      func() error
		overrides map[string]any
	}{
		"SaveMediaPlayer":    {func() error { return SaveMediaPlayer("brave") }, map[string]any{"mediaPlayer": "brave"}},
		"SaveTextModules":    {func() error { return SaveTextModules([]string{"cpu"}) }, map[string]any{"textModules": []any{"cpu"}}},
		"SaveModules":        {func() error { return SaveModules(DefaultModules()) }, nil},
		"SaveWorkspaceStyle": {func() error { return SaveWorkspaceStyle(WorkspaceStylePills) }, map[string]any{"workspaceStyle": WorkspaceStylePills}},
		"SaveViewState":      {func() error { return SaveViewState(BarPositionTop, TrayModeNormal, SurfaceOpacityOpaque, false) }, map[string]any{"barPosition": BarPositionTop}},
	}
	for name, test := range saves {
		t.Run(name, func(t *testing.T) {
			configDir(t)
			if err := test.save(); err != nil {
				t.Fatalf("%s() = %v", name, err)
			}
			document := layoutDocument(t)
			assertDefaultSettings(t, document["settings"], test.overrides)
			assertDefaultModules(t, document)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if !values.DiskPathsSet || !values.TimerProgress {
				t.Fatalf("seeded values = set:%v timer:%v, want true/true", values.DiskPathsSet, values.TimerProgress)
			}
			assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
		})
	}
}

// TestSeedDefaultsAddsMissingKeysOnce: the startup seed upgrades an existing
// file with all absent settings and top-level keys in one write, never rewrites
// a present value or unknown key, and leaves the complete file untouched.
func TestSeedDefaultsAddsMissingKeysOnce(t *testing.T) {
	tests := []struct {
		name      string
		contents  string
		overrides map[string]any
		options   map[string]any
	}{
		{
			name:      "partial",
			contents:  `{"version": 1, "settings": {"mediaPlayer": "mpd", "future": {"kept": true}}, "unknownTop": true}`,
			overrides: map[string]any{"mediaPlayer": "mpd"},
		},
		{
			name:     "empty settings",
			contents: `{"version": 1, "settings": {"future": {"kept": true}}, "unknownTop": true}`,
		},
		{
			name:      "explicit empty wallpaper directory",
			contents:  `{"version": 1, "settings": {"wallpaperDir": "", "future": {"kept": true}}, "unknownTop": true}`,
			overrides: map[string]any{"wallpaperDir": ""},
		},
		{
			name:      "explicit empty list",
			contents:  `{"version": 1, "settings": {"diskPaths": [], "future": {"kept": true}}, "unknownTop": true}`,
			overrides: map[string]any{"diskPaths": []any{}},
		},
		{
			name:      "custom list",
			contents:  `{"version": 1, "settings": {"diskPaths": ["~/Games"], "future": {"kept": true}}, "unknownTop": true}`,
			overrides: map[string]any{"diskPaths": []any{"~/Games"}},
		},
		{
			name:      "timer false",
			contents:  `{"version": 1, "settings": {"timerProgress": false, "future": {"kept": true}}, "unknownTop": true}`,
			overrides: map[string]any{"timerProgress": false},
		},
		{
			name:     "keeps options",
			contents: `{"version": 1, "_options": {"custom": true}, "settings": {"future": {"kept": true}}, "unknownTop": true}`,
			options:  map[string]any{"custom": true},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			writeLayout(t, test.contents)
			if err := SeedDefaults(); err != nil {
				t.Fatalf("SeedDefaults() = %v", err)
			}
			document := layoutDocument(t)
			assertDefaultSettings(t, document["settings"], test.overrides)
			assertLayoutSettingsPreserved(t)
			if test.options != nil && !reflect.DeepEqual(document["_options"], test.options) {
				t.Fatalf("_options = %#v, want %#v preserved", document["_options"], test.options)
			}
			old := time.Unix(1000, 0)
			if err := os.Chtimes(layoutPath(t), old, old); err != nil {
				t.Fatalf("chtimes: %v", err)
			}
			if err := SeedDefaults(); err != nil {
				t.Fatalf("second SeedDefaults() = %v", err)
			}
			assertLayoutModTime(t, old)
		})
	}
}

// TestSeedDefaultsCreatesMissingConfig: startup creates version, default
// modules and all thirteen settings on a missing file, with no metadata block
// and no second write on the next run.
func TestSeedDefaultsCreatesMissingConfig(t *testing.T) {
	configDir(t)
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	document := layoutDocument(t)
	if document["version"] != float64(1) {
		t.Fatalf("version = %#v, want 1", document["version"])
	}
	assertDefaultModules(t, document)
	assertDefaultSettings(t, document["settings"], nil)
	settings, _ := document["settings"].(map[string]any)
	if len(settings) != len(defaultSettings()) {
		t.Fatalf("settings has %d keys, want all defaults", len(settings))
	}
	if _, ok := document["_options"]; ok {
		t.Fatalf("SeedDefaults generated _options: %#v", document["_options"])
	}
	info, err := os.Stat(layoutPath(t))
	if err != nil {
		t.Fatalf("stat layout: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("new file mode = %o, want 0600", info.Mode().Perm())
	}
	old := time.Unix(1000, 0)
	if err := os.Chtimes(layoutPath(t), old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	if err := SeedDefaults(); err != nil {
		t.Fatalf("second SeedDefaults() = %v", err)
	}
	assertLayoutModTime(t, old)
}

// TestSeedDefaultsLeavesCompleteValidConfigUntouched verifies explicit values,
// unknown keys and existing modes survive an unchanged valid config, and a
// legacy nix row still migrates on load.
func TestSeedDefaultsLeavesCompleteValidConfigUntouched(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "settings": {
    "mediaPlayer": "",
    "wallpaperDir": " ~/Art ",
    "textModules": [],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true,
    "timerProgress": false,
    "notifyPosition": "top",
    "osdPosition": "bottom",
    "borderRadius": 8,
    "diskPaths": [],
    "workspaceStyle": "pills",
    "future": {"kept": true}
  },
  "modules": [
    {"id": "nix", "enabled": false, "section": "left", "order": 0},
    {"id": "clock", "enabled": true, "section": "right", "order": 0}
  ],
  "_options": {"kept": true},
  "unknownTop": true
}`)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	old := time.Unix(1000, 0)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	assertLayoutModTime(t, old)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat layout: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %o, want 0640 preserved", info.Mode().Perm())
	}
	document := layoutDocument(t)
	assertLayoutSettingsPreserved(t)
	if !reflect.DeepEqual(document["_options"], map[string]any{"kept": true}) {
		t.Fatalf("_options = %#v, want it preserved", document["_options"])
	}
	settings, _ := document["settings"].(map[string]any)
	want := map[string]any{
		"mediaPlayer": "", "textModules": []any{}, "barPosition": BarPositionTop,
		"wallpaperDir": " ~/Art ",
		"trayMode":     TrayModeDrawer, "surfaceOpacity": SurfaceOpacityDimmed,
		"mediaCompact": true, "timerProgress": false, "notifyPosition": OverlayPositionTop,
		"osdPosition": OverlayPositionBottom, "borderRadius": float64(8),
		"diskPaths": []any{}, "workspaceStyle": WorkspaceStylePills,
	}
	for key, value := range want {
		if !reflect.DeepEqual(settings[key], value) {
			t.Fatalf("settings.%s = %#v, want %#v preserved", key, settings[key], value)
		}
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WallpaperDir != "~/Art" {
		t.Fatalf("WallpaperDir = %q", values.WallpaperDir)
	}
	if updated := moduleByID(t, values.Modules, "updates"); updated.Enabled || updated.Section != SectionLeft || updated.Order != 0 {
		t.Fatalf("migrated updates = %+v, want legacy nix row", updated)
	}
}

func TestSeedDefaultsLeavesMalformedSettingsAlone(t *testing.T) {
	for name, contents := range map[string]string{
		"invalid json": `{ not json`,
		"null top":     `null`,
		"array top":    `[]`,
	} {
		t.Run(name, func(t *testing.T) {
			path := writeLayout(t, contents)
			if err := SeedDefaults(); err == nil {
				t.Fatal("SeedDefaults() accepted a malformed file")
			}
			if err := SaveMediaPlayer("mpd"); err == nil {
				t.Fatal("SaveMediaPlayer() accepted a malformed file")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read layout: %v", err)
			}
			if string(data) != contents {
				t.Fatalf("malformed file was modified: %q", data)
			}
		})
	}

	for name, contents := range map[string]string{
		"non-object settings": `{"version": 1, "settings": "nope"}`,
		"null settings":       `{"version": 1, "settings": null}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			old := time.Unix(1000, 0)
			if err := os.Chtimes(layoutPath(t), old, old); err != nil {
				t.Fatalf("chtimes: %v", err)
			}
			if err := SeedDefaults(); err != nil {
				t.Fatalf("SeedDefaults() with %s = %v", name, err)
			}
			assertLayoutModTime(t, old)
		})
	}
}

func TestSeedDefaultsLeavesSymlinkAlone(t *testing.T) {
	directory := configDir(t)
	target := filepath.Join(directory, "dots-layout.json")
	contents := `{"version": 1, "settings": {"mediaPlayer": "mpd"}}`
	if err := os.WriteFile(target, []byte(contents), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	old := time.Unix(1000, 0)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("layout symlink was replaced: %v, %v", info, err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != contents {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
	if info, err := os.Stat(target); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("symlink target mod time changed: %v, %v", info, err)
	}
}

func TestSaveRepairsNonObjectSettingsAndSeedsDefaults(t *testing.T) {
	tests := []struct {
		name      string
		contents  string
		save      func() error
		overrides map[string]any
	}{
		{
			name:      "SaveMediaPlayer string settings",
			contents:  `{"version": 1, "settings": "nope", "unknownTop": true}`,
			save:      func() error { return SaveMediaPlayer("mpd") },
			overrides: map[string]any{"mediaPlayer": "mpd"},
		},
		{
			name:      "SaveMediaPlayer null settings",
			contents:  `{"version": 1, "settings": null, "unknownTop": true}`,
			save:      func() error { return SaveMediaPlayer("mpd") },
			overrides: map[string]any{"mediaPlayer": "mpd"},
		},
		{
			name:     "SaveModules non-object settings",
			contents: `{"version": 1, "settings": "nope", "unknownTop": true}`,
			save:     func() error { return SaveModules(DefaultModules()) },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			writeLayout(t, test.contents)
			if err := test.save(); err != nil {
				t.Fatalf("%s = %v", test.name, err)
			}
			document := layoutDocument(t)
			assertDefaultSettings(t, document["settings"], test.overrides)
			if document["unknownTop"] != true {
				t.Fatalf("unknownTop = %#v, want true preserved", document["unknownTop"])
			}
		})
	}
}

func TestLoadMatchesValuesFromDocument(t *testing.T) {
	path := writeLayout(t, `{
  "version": 1,
  "_options": {"barPosition": "broken", "unknown": 42},
  "settings": {
    "mediaPlayer": "mpd",
    "textModules": ["battery", "cpu"],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true,
    "timerProgress": false,
    "notifyPosition": "bottom",
    "osdPosition": "auto",
    "borderRadius": 8,
    "diskPaths": ["~/Projects"],
    "workspaceStyle": "pills"
  },
  "modules": [{"id": "nix", "enabled": false, "section": "left", "order": 0}]
}`)
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	document, err := read(path)
	if err != nil {
		t.Fatalf("read() = %v", err)
	}
	if got := valuesFromDocument(document); !reflect.DeepEqual(got, loaded) {
		t.Fatalf("valuesFromDocument() = %+v, want Load() %+v", got, loaded)
	}
	if loaded.MediaPlayer != "mpd" || loaded.BarPosition != BarPositionTop ||
		loaded.TrayMode != TrayModeDrawer || loaded.SurfaceOpacity != SurfaceOpacityDimmed ||
		!loaded.MediaCompact || loaded.TimerProgress || loaded.NotifyPosition != OverlayPositionBottom ||
		loaded.OSDPosition != OverlayPositionAuto || loaded.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("Load() = %+v", loaded)
	}
	if len(loaded.TextModules) != 2 || loaded.TextModules[0] != "cpu" || loaded.TextModules[1] != "battery" {
		t.Fatalf("TextModules = %v, want canonical [cpu battery]", loaded.TextModules)
	}
	if loaded.BorderRadius == nil || *loaded.BorderRadius != 8 {
		t.Fatalf("BorderRadius = %v, want 8", loaded.BorderRadius)
	}
	if !loaded.DiskPathsSet || len(loaded.DiskPaths) != 1 || loaded.DiskPaths[0] != "~/Projects" {
		t.Fatalf("DiskPaths = %v (set %v), want [~/Projects]", loaded.DiskPaths, loaded.DiskPathsSet)
	}
	if updated := moduleByID(t, loaded.Modules, "updates"); updated.Enabled || updated.Section != SectionLeft {
		t.Fatalf("migrated updates = %+v", updated)
	}

	writeLayout(t, `{"version": 1}`)
	loaded, err = Load()
	if err != nil {
		t.Fatalf("Load() omitted = %v", err)
	}
	document, err = read(layoutPath(t))
	if err != nil {
		t.Fatalf("read() omitted = %v", err)
	}
	if got := valuesFromDocument(document); !reflect.DeepEqual(got, loaded) {
		t.Fatalf("valuesFromDocument() omitted = %+v, want %+v", got, loaded)
	}
	if loaded.DiskPathsSet || len(loaded.TextModules) != 0 || loaded.MediaPlayer != "" ||
		loaded.BorderRadius != nil || !loaded.TimerProgress || len(loaded.Modules) != len(ModuleIDs) {
		t.Fatalf("omitted-key Load() = %+v", loaded)
	}
	assertDiskPathList(t, loaded.DiskPaths, DefaultDiskPaths)

	writeLayout(t, `null`)
	loaded, err = Load()
	if err != nil {
		t.Fatalf("Load() null = %v, want empty-document defaults", err)
	}
	if loaded.MediaPlayer != "" || !loaded.TimerProgress || loaded.DiskPathsSet || len(loaded.Modules) != len(ModuleIDs) {
		t.Fatalf("null Load() = %+v", loaded)
	}
}

func TestTimerProgressMissingPresentAndBadValues(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		configDir(t)
		values, err := Load()
		if err != nil {
			t.Fatalf("Load() = %v", err)
		}
		if !values.TimerProgress {
			t.Fatal("TimerProgress = false, want the true default without a layout file")
		}
	})
	for name, test := range map[string]struct {
		contents string
		want     bool
	}{
		"absent":     {`{"version": 1}`, true},
		"absent key": {`{"version": 1, "settings": {"mediaPlayer": "mpd"}}`, true},
		"non-object": {`{"version": 1, "settings": "nope"}`, true},
		"string":     {`{"version": 1, "settings": {"timerProgress": "false"}}`, true},
		"number":     {`{"version": 1, "settings": {"timerProgress": 0}}`, true},
		"null":       {`{"version": 1, "settings": {"timerProgress": null}}`, true},
		"array":      {`{"version": 1, "settings": {"timerProgress": [false]}}`, true},
		"true":       {`{"version": 1, "settings": {"timerProgress": true}}`, true},
		"false":      {`{"version": 1, "settings": {"timerProgress": false}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, test.contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.TimerProgress != test.want {
				t.Fatalf("TimerProgress = %v, want %v", values.TimerProgress, test.want)
			}
		})
	}
	t.Run("failed load", func(t *testing.T) {
		writeLayout(t, `{ not json`)
		values, err := Load()
		if err == nil {
			t.Fatal("Load() accepted a malformed file")
		}
		if !values.TimerProgress {
			t.Fatal("TimerProgress = false after a failed load, want true")
		}
	})
}

func TestTimerProgressFalseSurvivesIndependentSaves(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"timerProgress": false, "diskPaths": [], "future": {"kept": true}},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}],
  "unknownTop": true
}`)
	saves := map[string]func() error{
		"SaveMediaPlayer":    func() error { return SaveMediaPlayer("brave") },
		"SaveTextModules":    func() error { return SaveTextModules([]string{"cpu"}) },
		"SaveModules":        func() error { return SaveModules(DefaultModules()) },
		"SaveWorkspaceStyle": func() error { return SaveWorkspaceStyle(WorkspaceStylePills) },
		"SaveViewState": func() error {
			return SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true)
		},
	}
	for name, save := range saves {
		if err := save(); err != nil {
			t.Fatalf("%s() = %v", name, err)
		}
		assertLayoutTimerProgress(t, false)
		assertLayoutDiskPaths(t, nil)
		assertLayoutSettingsPreserved(t)
		values, err := Load()
		if err != nil {
			t.Fatalf("Load() = %v", err)
		}
		if values.TimerProgress {
			t.Fatalf("%s reset timerProgress to true", name)
		}
	}
}

func assertDiskPathList(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("DiskPaths = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("DiskPaths = %v, want %v", got, want)
		}
	}
}

func assertLayoutTimerProgress(t *testing.T, want bool) {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	got, present := settings["timerProgress"].(bool)
	if !present {
		t.Fatalf("settings.timerProgress is absent or not a bool, want %v", want)
	}
	if got != want {
		t.Fatalf("settings.timerProgress = %v, want %v", got, want)
	}
}

func assertLayoutSettingsPreserved(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	if document["unknownTop"] != true {
		t.Fatalf("unknownTop = %#v, want true preserved", document["unknownTop"])
	}
	settings, _ := document["settings"].(map[string]any)
	if future, _ := settings["future"].(map[string]any); future["kept"] != true {
		t.Fatalf("future = %#v, want it preserved", settings["future"])
	}
}

func assertLayoutModTime(t *testing.T, want time.Time) {
	t.Helper()
	info, err := os.Stat(layoutPath(t))
	if err != nil {
		t.Fatalf("stat layout: %v", err)
	}
	if !info.ModTime().Equal(want) {
		t.Fatalf("layout mod time = %v, want untouched %v", info.ModTime(), want)
	}
}

func assertLayoutDiskPaths(t *testing.T, want []string) {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	raw, present := settings["diskPaths"]
	if !present {
		t.Fatalf("settings.diskPaths is absent, want %v", want)
	}
	list, _ := raw.([]any)
	if len(list) != len(want) {
		t.Fatalf("settings.diskPaths = %#v, want %v", settings["diskPaths"], want)
	}
	for index, path := range want {
		if list[index] != path {
			t.Fatalf("settings.diskPaths = %#v, want %v", settings["diskPaths"], want)
		}
	}
}

func layoutDocument(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	return document
}

func assertDefaultModules(t *testing.T, document map[string]any) {
	t.Helper()
	rows, ok := document["modules"].([]any)
	if !ok || len(rows) != len(ModuleIDs) {
		t.Fatalf("modules = %#v, want %d default rows", document["modules"], len(ModuleIDs))
	}
	if got := moduleSetting(document); !reflect.DeepEqual(got, DefaultModules()) {
		t.Fatalf("modules = %+v, want default layout", got)
	}
}

func assertDefaultSettings(t *testing.T, raw any, overrides map[string]any) {
	t.Helper()
	settings, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("settings = %#v, want an object", raw)
	}
	diskPaths := make([]any, len(DefaultDiskPaths))
	for index, path := range DefaultDiskPaths {
		diskPaths[index] = path
	}
	want := map[string]any{
		"mediaPlayer": "", "textModules": []any{}, "barPosition": BarPositionBottom,
		"trayMode": TrayModeNormal, "surfaceOpacity": SurfaceOpacityOpaque,
		"mediaCompact": false, "timerProgress": true, "notifyPosition": OverlayPositionAuto,
		"osdPosition": OverlayPositionAuto, "borderRadius": float64(0),
		"diskPaths": diskPaths, "workspaceStyle": WorkspaceStyleNumbers,
		"wallpaperDir": wallpaper.DefaultConfigDir(),
	}
	for key, value := range overrides {
		want[key] = value
	}
	for key, value := range want {
		got, present := settings[key]
		if !present || !reflect.DeepEqual(got, value) {
			t.Fatalf("settings.%s = %#v (present %v), want %#v", key, got, present, value)
		}
	}
}

func intPointer(value int) *int { return &value }

func TestBorderRadiusSettingRejectsNonFinite(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		document := map[string]any{"settings": map[string]any{"borderRadius": value}}
		if got := borderRadiusSetting(document); got != nil {
			t.Fatalf("borderRadiusSetting(%v) = %d, want nil", value, *got)
		}
	}
}

func layoutBorderRadius(t *testing.T) float64 {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settings, _ := document["settings"].(map[string]any)
	value, _ := settings["borderRadius"].(float64)
	return value
}

func layoutWorkspaceStyle(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	settingsObject, _ := document["settings"].(map[string]any)
	value, _ := settingsObject["workspaceStyle"].(string)
	return value
}

func TestWorkspaceStyleRoundTrip(t *testing.T) {
	configDir(t)
	if err := SaveWorkspaceStyle(WorkspaceStylePills); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("WorkspaceStyle = %q, want pills", values.WorkspaceStyle)
	}
	if got := layoutWorkspaceStyle(t); got != WorkspaceStylePills {
		t.Fatalf("settings.workspaceStyle = %q, want pills", got)
	}

	if err := SaveWorkspaceStyle(WorkspaceStyleNumbers); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	values, err = Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WorkspaceStyle != WorkspaceStyleNumbers {
		t.Fatalf("WorkspaceStyle = %q, want numbers", values.WorkspaceStyle)
	}
}

func TestLoadWorkspaceStyleDefaultsForAbsentEmptyOrInvalid(t *testing.T) {
	for name, contents := range map[string]string{
		"absent":     `{"version": 1, "settings": {}}`,
		"empty":      `{"version": 1, "settings": {"workspaceStyle": ""}}`,
		"unknown":    `{"version": 1, "settings": {"workspaceStyle": "grid"}}`,
		"non-string": `{"version": 1, "settings": {"workspaceStyle": 3}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeLayout(t, contents)
			values, err := Load()
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			if values.WorkspaceStyle != "" {
				t.Fatalf("WorkspaceStyle = %q, want the empty numbered fallback", values.WorkspaceStyle)
			}
		})
	}
	writeLayout(t, `{"version": 1, "settings": {"workspaceStyle": "pills"}}`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("WorkspaceStyle = %q, want pills", values.WorkspaceStyle)
	}
}

func TestSaveWorkspaceStyleRejectsUnknownNames(t *testing.T) {
	configDir(t)
	for _, style := range []string{"", "grid", "Pills"} {
		if err := SaveWorkspaceStyle(style); err == nil {
			t.Fatalf("SaveWorkspaceStyle(%q) accepted an unknown style", style)
		}
	}
	if _, err := os.Stat(layoutPath(t)); !os.IsNotExist(err) {
		t.Fatalf("a rejected save created the file: %v", err)
	}
}

func TestWorkspaceStyleSurvivesEverySettingsSave(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {"workspaceStyle": "pills", "mediaPlayer": "mpd"},
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}]
}`)
	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	if got := layoutWorkspaceStyle(t); got != WorkspaceStylePills {
		t.Fatalf("workspaceStyle after SaveViewState = %q, want pills", got)
	}
	if err := SaveMediaPlayer("brave"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if got := layoutWorkspaceStyle(t); got != WorkspaceStylePills {
		t.Fatalf("workspaceStyle after SaveMediaPlayer = %q, want pills", got)
	}
	if err := SaveTextModules([]string{"cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	if got := layoutWorkspaceStyle(t); got != WorkspaceStylePills {
		t.Fatalf("workspaceStyle after SaveTextModules = %q, want pills", got)
	}
	if err := SaveModules([]Module{{ID: "clock", Enabled: true, Section: SectionRight, Order: 0}}); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	if got := layoutWorkspaceStyle(t); got != WorkspaceStylePills {
		t.Fatalf("workspaceStyle after SaveModules = %q, want pills", got)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("reloaded WorkspaceStyle = %q, want pills", values.WorkspaceStyle)
	}
}

func TestSaveWorkspaceStylePreservesEveryOtherSetting(t *testing.T) {
	writeLayout(t, `{
  "version": 1,
  "settings": {
    "mediaPlayer": "mpd",
    "textModules": ["cpu", "disk"],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true,
    "notifyPosition": "top",
    "osdPosition": "bottom",
    "borderRadius": 8,
    "diskPaths": ["~/Projects", "/mnt/data"],
    "workspaceStyle": "numbers",
    "futureKey": {"nested": 1}
  },
  "modules": [{"id": "clock", "enabled": true, "section": "right", "order": 0}],
  "unknownTop": true
}`)
	if err := SaveWorkspaceStyle(WorkspaceStylePills); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("WorkspaceStyle = %q, want pills", values.WorkspaceStyle)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "disk" {
		t.Fatalf("TextModules = %v, want [cpu disk]", values.TextModules)
	}
	if values.BarPosition != BarPositionTop || values.TrayMode != TrayModeDrawer {
		t.Fatalf("bar state = %q/%q, want top/drawer", values.BarPosition, values.TrayMode)
	}
	if values.SurfaceOpacity != SurfaceOpacityDimmed || !values.MediaCompact {
		t.Fatalf("appearance = %q/%v, want dim/compact", values.SurfaceOpacity, values.MediaCompact)
	}
	if values.NotifyPosition != OverlayPositionTop || values.OSDPosition != OverlayPositionBottom {
		t.Fatalf("overlay positions = %q/%q, want top/bottom", values.NotifyPosition, values.OSDPosition)
	}
	if values.BorderRadius == nil || *values.BorderRadius != 8 {
		t.Fatalf("BorderRadius = %v, want 8", values.BorderRadius)
	}
	if len(values.DiskPaths) != 2 || values.DiskPaths[0] != "~/Projects" || values.DiskPaths[1] != "/mnt/data" {
		t.Fatalf("DiskPaths = %v, want the configured paths", values.DiskPaths)
	}

	data, err := os.ReadFile(layoutPath(t))
	if err != nil {
		t.Fatalf("read layout: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("layout json: %v", err)
	}
	if document["unknownTop"] != true {
		t.Fatalf("unknown top-level key was dropped: %#v", document["unknownTop"])
	}
	settingsObject, _ := document["settings"].(map[string]any)
	if settingsObject["futureKey"] == nil {
		t.Fatal("unknown settings key was dropped")
	}
}
