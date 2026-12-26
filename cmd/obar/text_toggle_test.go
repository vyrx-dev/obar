package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestModuleDisplayTargets(t *testing.T) {
	textTargets := map[clickTarget]string{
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

	for target, want := range textTargets {
		id, isLabel, ok := moduleDisplayTarget(target, wl.BtnMiddle)
		if !ok || id != want || isLabel {
			t.Fatalf("target %d middle = (%q, %v, %v), want (%q, false, true)", target, id, isLabel, ok, want)
		}
		if _, _, ok := moduleDisplayTarget(target, wl.BtnLeft); ok {
			t.Fatalf("target %d left press toggles a module", target)
		}
		labelID, isLabel, ok := moduleDisplayTarget(target, wl.BtnRight)
		if want == "volume" {
			if ok {
				t.Fatalf("volume right press toggled label %q", labelID)
			}
			continue
		}
		if !ok || labelID != want || !isLabel {
			t.Fatalf("target %d right = (%q, %v, %v), want (%q, true, true)", target, labelID, isLabel, ok, want)
		}
	}
	for _, target := range others {
		for _, button := range []uint32{wl.BtnLeft, wl.BtnRight, wl.BtnMiddle} {
			if id, isLabel, ok := moduleDisplayTarget(target, button); ok {
				t.Fatalf("target %d button %#x toggled %q (label=%v)", target, button, id, isLabel)
			}
		}
	}
}

func TestModuleDisplayStateTransitions(t *testing.T) {
	state := newModuleDisplayState(nil, nil)

	// Right-click: Icon -> Icon+text -> Icon.
	text, labels := state.toggleLabel("cpu")
	if len(text) != 0 || !slices.Equal(labels, []string{"cpu"}) {
		t.Fatalf("first label toggle = text:%v labels:%v, want cpu label", text, labels)
	}
	if state.mode("cpu") != modules.ModeIconText {
		t.Fatalf("cpu mode = %v, want icon+text", state.mode("cpu"))
	}
	text, labels = state.toggleLabel("cpu")
	if len(text) != 0 || len(labels) != 0 || state.mode("cpu") != modules.ModeIcon {
		t.Fatalf("second label toggle = text:%v labels:%v mode:%v, want icon", text, labels, state.mode("cpu"))
	}

	// Middle-click text flips text while preserving the label underneath.
	_, labels = state.toggleLabel("wifi")
	if !slices.Equal(labels, []string{"wifi"}) {
		t.Fatalf("wifi label = %v", labels)
	}
	text, labels = state.toggleText("wifi")
	if !slices.Equal(text, []string{"wifi"}) || !slices.Equal(labels, []string{"wifi"}) {
		t.Fatalf("text toggle preserved = text:%v labels:%v, want both wifi", text, labels)
	}
	if state.mode("wifi") != modules.ModeText {
		t.Fatalf("wifi mode = %v, want text precedence", state.mode("wifi"))
	}
	text, labels = state.toggleText("wifi")
	if len(text) != 0 || !slices.Equal(labels, []string{"wifi"}) || state.mode("wifi") != modules.ModeIconText {
		t.Fatalf("text toggle back = text:%v labels:%v mode:%v, want icon+text", text, labels, state.mode("wifi"))
	}

	// Right-click from text-only clears text and turns the label on, restoring
	// icon+value immediately.
	state.toggleText("battery")
	if state.mode("battery") != modules.ModeText {
		t.Fatalf("battery mode = %v, want text", state.mode("battery"))
	}
	text, labels = state.toggleLabel("battery")
	if len(text) != 0 || !slices.Equal(labels, []string{"wifi", "battery"}) {
		t.Fatalf("text -> label = text:%v labels:%v", text, labels)
	}
	if state.mode("battery") != modules.ModeIconText {
		t.Fatalf("battery mode = %v, want icon+text", state.mode("battery"))
	}
}

func TestModuleDisplayStateRejectsInvalidModulesAndOrdersCanonically(t *testing.T) {
	state := newModuleDisplayState(
		[]string{"updates", "ghost", "cpu", "cpu", "bluetooth"},
		[]string{"volume", "ghost", "nix", "wifi", "cpu", "wifi"},
	)
	if state.mode("ghost") != modules.ModeIcon || state.mode("clock") != modules.ModeIcon {
		t.Fatal("invalid module gained a mode")
	}
	// Volume can be text but never a label.
	state.toggleLabel("volume")
	if state.mode("volume") != modules.ModeIcon {
		t.Fatalf("volume accepted a label mode: %v", state.mode("volume"))
	}
	if state.mode("wifi") != modules.ModeIconText || state.mode("updates") != modules.ModeText {
		t.Fatalf("modes = wifi:%v updates:%v", state.mode("wifi"), state.mode("updates"))
	}
	text, labels := state.lists()
	if !slices.Equal(text, []string{"cpu", "bluetooth", "updates"}) {
		t.Fatalf("text list = %v", text)
	}
	if !slices.Equal(labels, []string{"cpu", "wifi"}) {
		t.Fatalf("label list = %v", labels)
	}
}

func TestReloadMergesOnlyChangedModuleDisplayList(t *testing.T) {
	live := newModuleDisplayState([]string{"cpu"}, []string{"wifi"})

	labelsOnly := mergeReloadedModuleDisplayState(live, layoutReloadState{
		TextModules:  []string{"disk"},
		LabelModules: []string{"cpu"},
	}, layoutReloadChanges{LabelModules: true})
	if text, labels := labelsOnly.lists(); !slices.Equal(text, []string{"cpu"}) || !slices.Equal(labels, []string{"cpu"}) {
		t.Fatalf("labels-only reload = text:%v labels:%v, want live text cpu and new label cpu", text, labels)
	}

	textOnly := mergeReloadedModuleDisplayState(live, layoutReloadState{
		TextModules:  []string{"disk"},
		LabelModules: []string{"cpu"},
	}, layoutReloadChanges{TextModules: true})
	if text, labels := textOnly.lists(); !slices.Equal(text, []string{"disk"}) || !slices.Equal(labels, []string{"wifi"}) {
		t.Fatalf("text-only reload = text:%v labels:%v, want new text disk and live label wifi", text, labels)
	}
}

func TestTextModulesPersistAlongsideMediaPlayer(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	if err := settings.SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	state := newModuleDisplayState(nil, nil)
	state.toggleText("wifi")
	state.toggleText("bluetooth")
	state.toggleText("updates")
	state.toggleText("github")
	state.toggleText("ai")
	state.toggleText("cpu")
	state.toggleText("memory")
	state.toggleText("disk")
	state.toggleText("volume")
	state.toggleText("battery")
	text, labels := state.lists()
	if err := settings.SaveModuleDisplay(text, labels); err != nil {
		t.Fatalf("SaveModuleDisplay() = %v", err)
	}

	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	want := []string{"cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery", "bluetooth", "updates"}
	if !slices.Equal(values.TextModules, want) {
		t.Fatalf("TextModules = %v, want %v", values.TextModules, want)
	}
	reloaded := newModuleDisplayState(values.TextModules, values.LabelModules)
	if text, _ := reloaded.lists(); !slices.Equal(text, want) {
		t.Fatalf("reloaded state = %v, want %v", text, want)
	}
}

func TestSaveModuleDisplayPersistsLabelsAtomically(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	path := filepath.Join(directory, "obar", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	original := `# user note
future = true

[bar]
ai_provider = "opencode-go"

[modules]
# keep this comment
left = ["workspaces"]
text = ["cpu"] # inline comment
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	if err := settings.SaveModuleDisplay(
		[]string{"battery", "nix", "cpu", "ghost", "cpu"},
		[]string{"volume", "wifi", "cpu", "ghost", "battery", "wifi", "nix"},
	); err != nil {
		t.Fatalf("SaveModuleDisplay() = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"# user note",
		"future = true",
		`ai_provider = "opencode-go"`,
		"# keep this comment",
		`text = ["cpu", "battery", "updates"] # inline comment`,
		`labels = ["cpu", "wifi", "battery", "updates"]`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("config.toml missing %q:\n%s", want, text)
		}
	}
	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if !slices.Equal(values.TextModules, []string{"cpu", "battery", "updates"}) {
		t.Fatalf("TextModules = %v", values.TextModules)
	}
	if !slices.Equal(values.LabelModules, []string{"cpu", "wifi", "battery", "updates"}) {
		t.Fatalf("LabelModules = %v", values.LabelModules)
	}
}
