package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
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

func TestAllNineTextModulesRoundTrip(t *testing.T) {
	configDir(t)
	ids := []string{"cpu", "memory", "disk", "ai", "wifi", "volume", "battery", "bluetooth", "nix"}
	if err := SaveTextModules(ids); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != len(ids) {
		t.Fatalf("TextModules = %v, want all nine", values.TextModules)
	}
	for i, id := range ids {
		if values.TextModules[i] != id {
			t.Fatalf("TextModules[%d] = %q, want %q", i, values.TextModules[i], id)
		}
	}
}
