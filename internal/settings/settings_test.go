package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
