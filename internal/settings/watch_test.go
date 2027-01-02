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
	return filepath.Join(directory, "obar", "config.toml")
}

func writeReloadConfig(t *testing.T, contents string) string {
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
	temp := filepath.Join(filepath.Dir(path), ".config-watch-tmp.toml")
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
		t.Fatal("timed out waiting for a config reload signal")
	}
}

func expectNoWatchSignal(t *testing.T, updates <-chan struct{}, wait time.Duration) {
	t.Helper()
	select {
	case <-updates:
		t.Fatal("unexpected config reload signal")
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

	writeWatchFile(t, path, "[media]\nplayer = \"mpd\"\n")
	waitWatchSignal(t, updates)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file missing: %v", err)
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
	writeWatchFile(t, filepath.Join(dir, "other.toml"), "[bar]\nposition = \"top\"\n")
	writeWatchFile(t, filepath.Join(dir, ".config-temp.toml"), "[bar]\nposition = \"top\"\n")
	writeWatchFile(t, path+".tmp", "[bar]\nposition = \"top\"\n")
	writeWatchAtomic(t, filepath.Join(dir, "renamed.toml"), "[bar]\nposition = \"top\"\n")
	writeWatchFile(t, filepath.Join(dir, "layout.json"), `{"version": 1}`)
	expectNoWatchSignal(t, updates, 180*time.Millisecond)

	writeWatchFile(t, path, "[bar]\nposition = \"top\"\n")
	waitWatchSignal(t, updates)
}

func TestWatchAtomicRenameRepeatedAndCoalesced(t *testing.T) {
	updates, path, _ := startTestWatch(t)

	writeWatchAtomic(t, path, "[media]\nplayer = \"first\"\n")
	waitWatchSignal(t, updates)

	writeWatchAtomic(t, path, "[media]\nplayer = \"second\"\n")
	waitWatchSignal(t, updates)

	for index := 0; index < 4; index++ {
		writeWatchAtomic(t, path, fmt.Sprintf("[media]\nplayer = \"burst-%d\"\n", index))
	}
	waitWatchSignal(t, updates)
	expectNoWatchSignal(t, updates, 200*time.Millisecond)
}

func TestWatchUnreadSignalsDoNotBlockClose(t *testing.T) {
	_, path, closeWatch := startTestWatch(t)
	for index := 0; index < 3; index++ {
		writeWatchFile(t, path, fmt.Sprintf("[media]\nplayer = \"p%d\"\n", index))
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

	writeWatchFile(t, path, "[bar\nposition = broken")
	waitWatchSignal(t, updates)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted malformed TOML")
	}

	writeWatchFile(t, path, "[bar]\nposition = \"middle\"\n")
	waitWatchSignal(t, updates)
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted an invalid bar.position")
	}

	writeWatchFile(t, path, "[bar]\nposition = \"top\"\n\n[media]\nplayer = \"mpd\"\n")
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
	writeWatchFile(t, path, "not = [valid")
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() accepted malformed TOML")
	}

	writeWatchFile(t, path, "[media]\nplayer = \"mpd\"\n")
	if values, err := LoadReload(); err != nil || values.MediaPlayer != "mpd" {
		t.Fatalf("LoadReload() = %+v, %v; want mpd", values, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove config: %v", err)
	}
	if _, err := LoadReload(); err == nil {
		t.Fatal("LoadReload() after removal succeeded")
	}
}

func TestLoadReloadRejectsInvalidKnownSettings(t *testing.T) {
	cases := map[string]string{
		"bar not table":            `bar = "nope"`,
		"bar.position enum":        "[bar]\nposition = \"middle\"\n",
		"bar.tray_mode enum":       "[bar]\ntray_mode = \"wide\"\n",
		"bar.surface_opacity enum": "[bar]\nsurface_opacity = \"hazy\"\n",
		"bar.workspace_style enum": "[bar]\nworkspace_style = \"dots\"\n",
		"bar.border_radius type":   "[bar]\nborder_radius = \"8\"\n",
		"bar.border_radius float":  "[bar]\nborder_radius = 4.5\n",
		"bar.border_radius neg":    "[bar]\nborder_radius = -1\n",
		"bar.border_radius high":   "[bar]\nborder_radius = 17\n",
		"overlays not table":       `overlays = []`,
		"overlays.notify enum":     "[overlays]\nnotify_position = \"left\"\n",
		"overlays.osd enum":        "[overlays]\nosd_position = \"left\"\n",
		"modules not table":        `modules = "clock"`,
		"modules.left non-array":   "[modules]\nleft = \"workspaces\"\n",
		"modules.left bad entry":   "[modules]\nleft = [\"workspaces\", 3]\n",
		"modules.left unknown id":  "[modules]\nleft = [\"ghost\"]\n",
		"modules.center unknown":   "[modules]\ncenter = [\"ghost\"]\n",
		"modules.right unknown":    "[modules]\nright = [\"ghost\"]\n",
		"modules.text non-array":   "[modules]\ntext = \"cpu\"\n",
		"modules.text bad entry":   "[modules]\ntext = [\"cpu\", 3]\n",
		"modules.labels non-array": "[modules]\nlabels = \"cpu\"\n",
		"modules.labels bad entry": "[modules]\nlabels = [\"cpu\", 3]\n",
		"modules.hidden non-array": "[modules]\nhidden = \"cpu\"\n",
		"media not table":          `media = true`,
		"media.player non-string":  "[media]\nplayer = 3\n",
		"media.compact non-bool":   "[media]\ncompact = \"yes\"\n",
		"timer not table":          `timer = false`,
		"timer.progress non-bool":  "[timer]\nprogress = \"false\"\n",
		"disk not table":           `disk = "/mnt"`,
		"disk.paths non-array":     "[disk]\npaths = \"/mnt/data\"\n",
		"disk.paths bad entry":     "[disk]\npaths = [\"/mnt/data\", 1]\n",
		"disk.paths too many":      "[disk]\npaths = [\"a\", \"b\", \"c\", \"d\", \"e\", \"f\", \"g\"]\n",
		"wallpaper not table":      `wallpaper = "~/Pics"`,
		"wallpaper.dir non-string": "[wallpaper]\ndir = []\n",
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			writeReloadConfig(t, contents)
			if values, err := LoadReload(); err == nil {
				t.Fatalf("LoadReload() = %+v, nil; want an error", values)
			}
		})
	}
}

func TestLoadReloadUnknownKeysNormalizationAndLegacyNix(t *testing.T) {
	writeReloadConfig(t, `# user header comment
future_top = true

[future_section]
nested = [1, 2]

[bar]
position = "top" # inline comment
tray_mode = "drawer"
surface_opacity = "dim"
border_radius = 8
workspace_style = "pills"
future_bar_key = "kept"

[overlays]
notify_position = "auto"
osd_position = "bottom"

[media]
player = "mpd"
compact = true

[timer]
progress = false

[disk]
paths = [" ~/Projects ", "", "~/Projects", "/mnt/data", "   "]

[wallpaper]
dir = " ~/Art "

[modules]
left = ["workspaces"]
center = []
right = ["clock", "clock", "nix"]
text = ["cpu", "nix", "ghost", "cpu"]
labels = ["volume", "battery", "nix", "ghost", "cpu", "battery"]
hidden = ["left:cpu"]
`)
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
	if len(values.LabelModules) != 3 || values.LabelModules[0] != "cpu" || values.LabelModules[1] != "battery" || values.LabelModules[2] != "updates" {
		t.Fatalf("LabelModules = %v, want [cpu battery updates]", values.LabelModules)
	}
	if len(values.Modules) != len(ModuleIDs) {
		t.Fatalf("Modules = %d rows, want %d", len(values.Modules), len(ModuleIDs))
	}
	for _, module := range values.Modules {
		if module.ID == "nix" {
			t.Fatal("legacy nix module id survived reload")
		}
	}
	if clock := moduleByID(t, values.Modules, "clock"); !clock.Enabled || clock.Section != SectionRight || clock.Order != 0 {
		t.Fatalf("clock = %+v, want enabled right first", clock)
	}
	if updates := moduleByID(t, values.Modules, "updates"); !updates.Enabled || updates.Section != SectionRight || updates.Order != 1 {
		t.Fatalf("migrated updates = %+v, want enabled right second", updates)
	}
	if cpu := moduleByID(t, values.Modules, "cpu"); cpu.Enabled || cpu.Section != SectionLeft {
		t.Fatalf("cpu = %+v, want disabled in custom left section", cpu)
	}
}

func TestLoadReloadOmissionsResetDefaults(t *testing.T) {
	for name, contents := range map[string]string{
		"empty document":   "",
		"comments only":    "# just a comment\n",
		"partial settings": "[media]\nplayer = \"mpd\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			writeReloadConfig(t, contents)
			values, err := LoadReload()
			if err != nil {
				t.Fatalf("LoadReload() = %v", err)
			}
			wantPlayer := ""
			if name == "partial settings" {
				wantPlayer = "mpd"
			}
			if values.MediaPlayer != wantPlayer || values.WallpaperDir != "" || values.BarPosition != "" || values.TrayMode != "" ||
				values.SurfaceOpacity != SurfaceOpacityDimmed || values.NotifyPosition != "" || values.OSDPosition != "" ||
				values.WorkspaceStyle != WorkspaceStylePills {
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
