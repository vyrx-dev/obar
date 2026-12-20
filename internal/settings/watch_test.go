package settings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func watchTempPath(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	return filepath.Join(directory, "obar", "layout.json")
}

func writeReloadLayout(t *testing.T, contents string) string {
	t.Helper()
	path := watchTempPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeWatchFile(t, path, contents)
	return path
}

func writeWatchFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeWatchAtomic(t *testing.T, path, contents string) {
	t.Helper()
	temp := filepath.Join(filepath.Dir(path), ".layout-watch-tmp.json")
	writeWatchFile(t, temp, contents)
	if err := os.Rename(temp, path); err != nil {
		t.Fatalf("rename temp: %v", err)
	}
}

func startTestWatch(t *testing.T) (<-chan struct{}, string, func()) {
	t.Helper()
	path := watchTempPath(t)
	updates, closeWatch, err := Watch()
	if err != nil {
		t.Fatalf("Watch() = %v", err)
	}
	t.Cleanup(closeWatch)
	return updates, path, closeWatch
}

func waitWatchSignal(t *testing.T, updates <-chan struct{}) {
	t.Helper()
	select {
	case <-updates:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a layout reload signal")
	}
}

func expectNoWatchSignal(t *testing.T, updates <-chan struct{}, wait time.Duration) {
	t.Helper()
	select {
	case <-updates:
		t.Fatal("unexpected layout reload signal")
	case <-time.After(wait):
	}
}

func TestWatchCloseWriteCreatesConfigDirectoryAndClosesCleanly(t *testing.T) {
	path := watchTempPath(t)
	updates, closeWatch, err := Watch()
	if err != nil {
		t.Fatalf("Watch() = %v", err)
	}
	t.Cleanup(closeWatch)

	configDir := filepath.Dir(path)
	if info, err := os.Stat(configDir); err != nil || !info.IsDir() {
		t.Fatalf("config directory %s was not created: %v", configDir, err)
	}

	writeWatchFile(t, path, `{"version": 1, "settings": {"mediaPlayer": "mpd"}}`)
	waitWatchSignal(t, updates)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("layout file missing: %v", err)
	}

	finished := make(chan struct{})
	go func() {
		closeWatch()
		closeWatch()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch close did not return promptly")
	}
}

func TestWatchIgnoresUnrelatedAndTemporaryFiles(t *testing.T) {
	updates, path, _ := startTestWatch(t)

	dir := filepath.Dir(path)
	writeWatchFile(t, filepath.Join(dir, "other.json"), `{"version": 1}`)
	writeWatchFile(t, filepath.Join(dir, ".layout-temp.json"), `{"version": 1}`)
	writeWatchFile(t, path+".tmp", `{"version": 1}`)
	writeWatchAtomic(t, filepath.Join(dir, "renamed.json"), `{"version": 1}`)
	expectNoWatchSignal(t, updates, 180*time.Millisecond)

	writeWatchFile(t, path, `{"version": 1}`)
	waitWatchSignal(t, updates)
}

func TestWatchAtomicRenameRepeatedAndCoalesced(t *testing.T) {
	updates, path, _ := startTestWatch(t)

	writeWatchAtomic(t, path, `{"version": 1, "settings": {"mediaPlayer": "first"}}`)
	waitWatchSignal(t, updates)

	writeWatchAtomic(t, path, `{"version": 1, "settings": {"mediaPlayer": "second"}}`)
	waitWatchSignal(t, updates)

	for index := 0; index < 4; index++ {
		writeWatchAtomic(t, path, fmt.Sprintf(`{"version": 1, "settings": {"mediaPlayer": "burst-%d"}}`, index))
	}
	waitWatchSignal(t, updates)
	expectNoWatchSignal(t, updates, 200*time.Millisecond)
}

func TestWatchUnreadSignalsDoNotBlockClose(t *testing.T) {
	_, path, closeWatch := startTestWatch(t)
	for index := 0; index < 3; index++ {
		writeWatchFile(t, path, fmt.Sprintf(`{"version": 1, "settings": {"mediaPlayer": "p%d"}}`, index))
		time.Sleep(watchDebounce + 30*time.Millisecond)
	}
	finished := make(chan struct{})
	go func() {
		closeWatch()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch close blocked with an unread reload signal")
	}
}

func TestWatchLoadReloadInvalidThenFixed(t *testing.T) {
	updates, path, _ := startTestWatch(t)

	writeWatchFile(t, path, `{ not json`)
	waitWatchSignal(t, updates)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted malformed JSON")
	}

	writeWatchFile(t, path, `{"version": 1, "settings": {"barPosition": "middle"}}`)
	waitWatchSignal(t, updates)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted an invalid barPosition")
	}

	writeWatchFile(t, path, `{"version": 1, "settings": {"barPosition": "top", "mediaPlayer": "mpd"}}`)
	waitWatchSignal(t, updates)
	values, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() after fix = %v", err)
	}
	if values.BarPosition != BarPositionTop || values.MediaPlayer != "mpd" {
		t.Fatalf("reloaded values = %+v, want top/mpd", values)
	}
}

func TestLoadReloadMissingAndMalformedReturnErrors(t *testing.T) {
	path := watchTempPath(t)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() with a missing file succeeded")
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadReload() missing error = %v, want os.ErrNotExist", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeWatchFile(t, path, `{ not json`)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted malformed JSON")
	}

	writeWatchFile(t, path, `{"version": 1, "settings": {"mediaPlayer": "mpd"}}`)
	if values, err := LoadReload(); err != nil || values.MediaPlayer != "mpd" {
		t.Fatalf("LoadReload() = %+v, %v; want mpd", values, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove layout: %v", err)
	}
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() after removal succeeded")
	}
}

func TestLoadReloadRejectsInvalidKnownSettings(t *testing.T) {
	cases := map[string]string{
		"document array":            `[]`,
		"document null":             `null`,
		"settings string":           `{"version": 1, "settings": "nope"}`,
		"settings array":            `{"version": 1, "settings": []}`,
		"settings null":             `{"version": 1, "settings": null}`,
		"barPosition enum":          `{"version": 1, "settings": {"barPosition": "middle"}}`,
		"trayMode enum":             `{"version": 1, "settings": {"trayMode": "wide"}}`,
		"surfaceOpacity enum":       `{"version": 1, "settings": {"surfaceOpacity": "hazy"}}`,
		"notifyPosition enum":       `{"version": 1, "settings": {"notifyPosition": "left"}}`,
		"osdPosition enum":          `{"version": 1, "settings": {"osdPosition": "left"}}`,
		"workspaceStyle enum":       `{"version": 1, "settings": {"workspaceStyle": "dots"}}`,
		"mediaCompact bool":         `{"version": 1, "settings": {"mediaCompact": "yes"}}`,
		"timerProgress bool":        `{"version": 1, "settings": {"timerProgress": "false"}}`,
		"wallpaperDir string":       `{"version":1,"settings":{"wallpaperDir":[]}}`,
		"mediaPlayer string":        `{"version": 1, "settings": {"mediaPlayer": 3}}`,
		"textModules array":         `{"version": 1, "settings": {"textModules": "cpu"}}`,
		"textModules entry string":  `{"version": 1, "settings": {"textModules": ["cpu", 3]}}`,
		"textModules null":          `{"version": 1, "settings": {"textModules": null}}`,
		"diskPaths array":           `{"version": 1, "settings": {"diskPaths": "/mnt/data"}}`,
		"diskPaths entry string":    `{"version": 1, "settings": {"diskPaths": ["/mnt/data", 1]}}`,
		"diskPaths null":            `{"version": 1, "settings": {"diskPaths": null}}`,
		"diskPaths too many":        `{"version": 1, "settings": {"diskPaths": ["a", "b", "c", "d", "e", "f", "g"]}}`,
		"borderRadius type":         `{"version": 1, "settings": {"borderRadius": "8"}}`,
		"borderRadius fractional":   `{"version": 1, "settings": {"borderRadius": 4.5}}`,
		"borderRadius negative":     `{"version": 1, "settings": {"borderRadius": -1}}`,
		"borderRadius above max":    `{"version": 1, "settings": {"borderRadius": 17}}`,
		"modules array":             `{"version": 1, "modules": {"id": "clock"}}`,
		"modules null":              `{"version": 1, "modules": null}`,
		"module row object":         `{"version": 1, "modules": ["clock"]}`,
		"module row null":           `{"version": 1, "modules": [null]}`,
		"module id missing":         `{"version": 1, "modules": [{"enabled": true}]}`,
		"module id string":          `{"version": 1, "modules": [{"id": 3}]}`,
		"module id unknown":         `{"version": 1, "modules": [{"id": "ghost"}]}`,
		"module enabled bool":       `{"version": 1, "modules": [{"id": "clock", "enabled": "yes"}]}`,
		"module section string":     `{"version": 1, "modules": [{"id": "clock", "section": 3}]}`,
		"module section enum":       `{"version": 1, "modules": [{"id": "clock", "section": "middle"}]}`,
		"module order type":         `{"version": 1, "modules": [{"id": "clock", "order": "1"}]}`,
		"module order fractional":   `{"version": 1, "modules": [{"id": "clock", "order": 1.5}]}`,
		"module order negative":     `{"version": 1, "modules": [{"id": "clock", "order": -1}]}`,
		"module order out of range": `{"version": 1, "modules": [{"id": "clock", "order": 1e20}]}`,
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			writeReloadLayout(t, contents)
			if values, err := LoadReload(); err == nil {
				t.Fatalf("LoadReload() = %+v, nil; want an error", values)
			}
		})
	}
}

func TestLoadReloadUnknownKeysNormalizationAndLegacyNix(t *testing.T) {
	writeReloadLayout(t, `{
  "version": 1,
  "futureKey": {"kept": true},
  "settings": {
    "mediaPlayer": "mpd",
    "wallpaperDir": " ~/Art ",
    "textModules": ["cpu", "nix", "ghost", "cpu"],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true,
    "timerProgress": false,
    "notifyPosition": "auto",
    "osdPosition": "bottom",
    "borderRadius": 8,
    "diskPaths": [" ~/Projects ", "", "~/Projects", "/mnt/data", "   "],
    "workspaceStyle": "pills",
    "future": {"nested": [1]}
  },
  "modules": [
    {"id": "nix", "enabled": false, "section": "left", "order": 5, "extra": "kept"},
    {"id": "clock", "enabled": true, "section": "right", "order": 0},
    {"id": "clock", "enabled": false, "section": "left", "order": 0},
    {"id": "cpu", "enabled": false, "section": "right", "order": 3}
  ]
}`)
	values, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() = %v", err)
	}
	if values.MediaPlayer != "mpd" || values.WallpaperDir != "~/Art" || values.BarPosition != BarPositionTop ||
		values.TrayMode != TrayModeDrawer || values.SurfaceOpacity != SurfaceOpacityDimmed ||
		values.NotifyPosition != OverlayPositionAuto || values.OSDPosition != OverlayPositionBottom ||
		values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("reloaded settings = %+v", values)
	}
	if !values.MediaCompact || values.TimerProgress {
		t.Fatalf("mediaCompact/timerProgress = %v/%v, want true/false", values.MediaCompact, values.TimerProgress)
	}
	if values.BorderRadius == nil || *values.BorderRadius != 8 {
		t.Fatalf("BorderRadius = %v, want 8", values.BorderRadius)
	}
	if !values.DiskPathsSet {
		t.Fatal("DiskPathsSet = false, want true")
	}
	assertDiskPathList(t, values.DiskPaths, []string{"~/Projects", "/mnt/data"})
	if len(values.TextModules) != 2 || values.TextModules[0] != "cpu" || values.TextModules[1] != "updates" {
		t.Fatalf("TextModules = %v, want [cpu updates]", values.TextModules)
	}
	if len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("Modules = %d rows, want %d", len(values.Modules), len(ModuleIDs))
	}
	var foundLegacy bool
	for _, module := range values.Modules {
		if module.ID == "nix" {
			foundLegacy = true
		}
	}
	if foundLegacy {
		t.Fatal("legacy nix module id survived reload")
	}
	if update := moduleByID(t, values.Modules, "updates"); update.Enabled || update.Section != SectionLeft || update.Order != 0 {
		t.Fatalf("migrated updates = %+v, want disabled left first", update)
	}
	if clock := moduleByID(t, values.Modules, "clock"); !clock.Enabled || clock.Section != SectionRight || clock.Order != 0 {
		t.Fatalf("clock = %+v, want enabled right first", clock)
	}
	if cpu := moduleByID(t, values.Modules, "cpu"); cpu.Enabled || cpu.Section != SectionRight || cpu.Order != 1 {
		t.Fatalf("cpu = %+v, want disabled right second", cpu)
	}
}

func TestLoadReloadOmissionsResetDefaults(t *testing.T) {
	for name, contents := range map[string]string{
		"empty document":   `{}`,
		"only version":     `{"version": 1}`,
		"partial settings": `{"version": 1, "settings": {"mediaPlayer": "mpd"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			writeReloadLayout(t, contents)
			values, err := LoadReload()
			if err != nil {
				t.Fatalf("LoadReload() = %v", err)
			}
			wantPlayer := ""
			if name == "partial settings" {
				wantPlayer = "mpd"
			}
			if values.MediaPlayer != wantPlayer || values.WallpaperDir != "" || values.BarPosition != "" || values.TrayMode != "" ||
				values.SurfaceOpacity != "" || values.NotifyPosition != "" || values.OSDPosition != "" ||
				values.WorkspaceStyle != "" {
				t.Fatalf("omitted settings = %+v", values)
			}
			if values.MediaCompact || !values.TimerProgress || values.BorderRadius != nil {
				t.Fatalf("booleans/radius = compact:%v timer:%v radius:%v", values.MediaCompact, values.TimerProgress, values.BorderRadius)
			}
			if len(values.TextModules) != 0 {
				t.Fatalf("TextModules = %v, want empty", values.TextModules)
			}
			if values.DiskPathsSet {
				t.Fatal("DiskPathsSet = true, want false")
			}
			assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
			wantModules := DefaultModules()
			if len(values.Modules) != len(wantModules) {
				t.Fatalf("Modules = %d rows, want %d", len(values.Modules), len(wantModules))
			}
			for index := range wantModules {
				if values.Modules[index] != wantModules[index] {
					t.Fatalf("Modules[%d] = %+v, want %+v", index, values.Modules[index], wantModules[index])
				}
			}
		})
	}
}
