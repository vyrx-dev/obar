package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestOnlyTenModuleBoxesToggleOnMiddlePress(t *testing.T) {
	toggleable := map[clickTarget]string{
		targetCPU:       "cpu",
		targetMemory:    "memory",
		targetDisk:      "disk",
		targetAI:        "ai",
		targetGitHub:    "github",
		targetWiFi:      "wifi",
		targetVolume:    "volume",
		targetBattery:   "battery",
		targetBluetooth: "bluetooth",
		targetUpdates:   "updates",
	}
	others := []clickTarget{
		targetElsewhere, targetRecording, targetTray, targetWorkspaces, targetMedia, targetClock,
	}

	for target, want := range toggleable {
		id, ok := textToggleTarget(target, wl.BtnMiddle)
		if !ok || id != want {
			t.Fatalf("target %d middle press = (%q, %v), want (%q, true)", target, id, ok, want)
		}
		if _, ok := textToggleTarget(target, wl.BtnLeft); ok {
			t.Fatalf("target %d left press toggles a module", target)
		}
		if _, ok := textToggleTarget(target, wl.BtnRight); ok {
			t.Fatalf("target %d right press toggles a module", target)
		}
	}
	for _, target := range others {
		for _, button := range []uint32{wl.BtnLeft, wl.BtnRight, wl.BtnMiddle} {
			if id, ok := textToggleTarget(target, button); ok {
				t.Fatalf("target %d button %#x toggled %q", target, button, id)
			}
		}
	}
}

func TestToggleChangesOnlyOneModule(t *testing.T) {
	state := newTextModuleState(nil)
	if ids := state.toggle("cpu"); len(ids) != 1 || ids[0] != "cpu" {
		t.Fatalf("first toggle = %v, want [cpu]", ids)
	}
	if ids := state.toggle("battery"); len(ids) != 2 || ids[0] != "cpu" || ids[1] != "battery" {
		t.Fatalf("second toggle = %v, want [cpu battery] in bar order", ids)
	}
	if ids := state.toggle("cpu"); len(ids) != 1 || ids[0] != "battery" {
		t.Fatalf("cpu toggle back = %v, want [battery]", ids)
	}
	if ids := state.toggle("ghost"); len(ids) != 1 || ids[0] != "battery" {
		t.Fatalf("unknown module changed the state: %v", ids)
	}
}

func TestLoadedTextModulesIgnoreUnknownIDs(t *testing.T) {
	state := newTextModuleState([]string{"volume", "ghost", "volume", "bluetooth", "updates"})
	if ids := state.list(); len(ids) != 3 || ids[0] != "volume" || ids[1] != "bluetooth" || ids[2] != "updates" {
		t.Fatalf("state = %v, want [volume bluetooth nix]", ids)
	}
}

func TestTextModulesPersistAlongsideMediaPlayer(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	if err := settings.SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	state := newTextModuleState(nil)
	list := state.toggle("wifi")
	list = append(list, "bluetooth", "updates", "github", "ai", "cpu", "memory", "disk", "volume", "battery")
	if err := settings.SaveTextModules(list); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}

	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	want := []string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "updates"}
	if len(values.TextModules) != len(want) {
		t.Fatalf("TextModules = %v, want all ten", values.TextModules)
	}
	for i, id := range want {
		if values.TextModules[i] != id {
			t.Fatalf("TextModules[%d] = %q, want %q", i, values.TextModules[i], id)
		}
	}
	reloaded := newTextModuleState(values.TextModules)
	if ids := reloaded.list(); len(ids) != len(want) {
		t.Fatalf("reloaded state = %v, want all ten", ids)
	}
}

func TestTextSettingsFileKeepsUnknownKeys(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	path := filepath.Join(directory, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `{"version": 1, "settings": {"aiProvider": "opencode-go"}, "future": true}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := settings.SaveTextModules([]string{"cpu"}); err != nil {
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
	if document["future"] != true {
		t.Fatalf("future key = %#v, want it preserved", document["future"])
	}
	settingsMap, _ := document["settings"].(map[string]any)
	if settingsMap["aiProvider"] != "opencode-go" {
		t.Fatalf("settings = %#v, want aiProvider preserved", settingsMap)
	}
}
