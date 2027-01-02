package settings

import (
	"fmt"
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

func configPath(t *testing.T) string {
	t.Helper()
	path, err := Path()
	if err != nil {
		t.Fatalf("Path() = %v", err)
	}
	return path
}

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := configPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func assertDiskPathList(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DiskPaths = %v, want %v", got, want)
	}
}

func moduleByID(t *testing.T, modules []Module, id string) Module {
	t.Helper()
	for _, m := range modules {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("module %q not found in %+v", id, modules)
	return Module{}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	configDir(t)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "" {
		t.Fatalf("Load() = %+v, want no media player", values)
	}
	if !values.TimerProgress {
		t.Fatal("TimerProgress = false, want true default")
	}
	if values.SurfaceOpacity != SurfaceOpacityDimmed {
		t.Fatalf("SurfaceOpacity = %q, want dim default", values.SurfaceOpacity)
	}
	if values.DiskPathsSet {
		t.Fatal("DiskPathsSet = true, want false")
	}
	assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
	if !reflect.DeepEqual(values.Modules, DefaultModules()) {
		t.Fatalf("Modules = %+v, want DefaultModules()", values.Modules)
	}
	if _, err := os.Stat(configPath(t)); !os.IsNotExist(err) {
		t.Fatalf("Load created the file: %v", err)
	}
}

func TestSaveCreatesCommentedConfigTOML(t *testing.T) {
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
	data, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "# obar configuration") {
		t.Fatalf("missing header comment:\n%s", text)
	}
	if !strings.Contains(text, "[media]") || !strings.Contains(text, `player = "brave"`) {
		t.Fatalf("missing patched [media] player:\n%s", text)
	}
}

func TestSavePreservesCommentsUnknownKeysAndMultilineArrays(t *testing.T) {
	configDir(t)
	original := `# My custom obar config!
future_top = "keep-me"

[bar]
# Position comment stays intact
position = "bottom" # inline position comment
custom_bar = 42

[modules]
left = [
  "workspaces",
  "clock",
] # keep inline comment
text = ["cpu"]

[media]
player = "spotify" # my favorite player
custom_media = true

[[custom_array]]
name = "should-not-be-touched"

[future_section]
enabled = true
`
	path := writeConfigFile(t, original)

	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if err := SaveWorkspaceStyle(WorkspaceStylePills); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	if err := SaveTextModules([]string{"battery", "cpu"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"# My custom obar config!",
		`future_top = "keep-me"`,
		"# Position comment stays intact",
		`position = "bottom" # inline position comment`,
		"custom_bar = 42",
		`workspace_style = "pills"`,
		`player = "mpd" # my favorite player`,
		"custom_media = true",
		"[[custom_array]]",
		`name = "should-not-be-touched"`,
		"[future_section]",
		"enabled = true",
		`text = ["cpu", "battery"]`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q to be preserved/written in:\n%s", want, text)
		}
	}

	// Verify replacing a multi-line array preserves its trailing comment and stays valid TOML.
	mods := DefaultModules()
	if err := SaveModules(mods); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config after SaveModules: %v", err)
	}
	if !strings.Contains(string(raw), "# keep inline comment") {
		t.Fatalf("inline comment on multiline array lost:\n%s", raw)
	}
	if _, err := LoadReload(); err != nil {
		t.Fatalf("LoadReload() after saves = %v\n%s", err, raw)
	}
}

func TestSaveRejectsMalformedFile(t *testing.T) {
	configDir(t)
	original := "[bar\nposition = broken"
	path := writeConfigFile(t, original)

	if err := SaveMediaPlayer("mpd"); err == nil {
		t.Fatal("SaveMediaPlayer() accepted malformed TOML")
	}
	if err := SaveTextModules([]string{"cpu"}); err == nil {
		t.Fatal("SaveTextModules() accepted malformed TOML")
	}
	if err := SaveModules(DefaultModules()); err == nil {
		t.Fatal("SaveModules() accepted malformed TOML")
	}
	if err := SaveViewState(BarPositionTop, TrayModeNormal, SurfaceOpacityOpaque, false); err == nil {
		t.Fatal("SaveViewState() accepted malformed TOML")
	}
	if err := SaveWorkspaceStyle(WorkspaceStylePills); err == nil {
		t.Fatal("SaveWorkspaceStyle() accepted malformed TOML")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(data) != original {
		t.Fatalf("malformed file was modified: %q", data)
	}
}

func TestSaveEmptyClearsMediaPlayer(t *testing.T) {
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
		t.Fatalf("MediaPlayer = %q, want empty", values.MediaPlayer)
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
	if len(entries) != 1 || entries[0].Name() != "config.toml" {
		t.Fatalf("config directory = %v, want only config.toml", entries)
	}
}

func TestTextModulesRoundTripAndNormalization(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	if err := SaveTextModules([]string{"battery", "cpu", "ghost", "cpu", "nix"}); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	want := []string{"cpu", "battery", "updates"}
	if !reflect.DeepEqual(values.TextModules, want) {
		t.Fatalf("TextModules = %v, want %v", values.TextModules, want)
	}

	if err := SaveTextModules(nil); err != nil {
		t.Fatalf("SaveTextModules(nil) = %v", err)
	}
	values, err = Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if len(values.TextModules) != 0 {
		t.Fatalf("TextModules = %v, want empty", values.TextModules)
	}
}

func TestAllTenTextModulesRoundTrip(t *testing.T) {
	configDir(t)
	all := []string{"updates", "bluetooth", "battery", "volume", "wifi", "github", "ai", "disk", "memory", "cpu"}
	if err := SaveTextModules(all); err != nil {
		t.Fatalf("SaveTextModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if !reflect.DeepEqual(values.TextModules, TextModuleIDs[:]) {
		t.Fatalf("TextModules = %v, want %v", values.TextModules, TextModuleIDs)
	}
}

func TestModulesRoundTripAndCustomHiddenSection(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	mods := DefaultModules()
	for i := range mods {
		switch mods[i].ID {
		case "updates":
			mods[i].Order = 2
		case "workspaces":
			mods[i].Order = 1
		case "clock":
			mods[i].Section = SectionLeft
			mods[i].Order = 0
		case "cpu":
			mods[i].Enabled = false
			mods[i].Section = SectionCenter
		case "github":
			mods[i].Enabled = false
		}
	}
	if err := SaveModules(mods); err != nil {
		t.Fatalf("SaveModules() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" {
		t.Fatalf("MediaPlayer = %q, want mpd", values.MediaPlayer)
	}
	if clock := moduleByID(t, values.Modules, "clock"); !clock.Enabled || clock.Section != SectionLeft || clock.Order != 0 {
		t.Fatalf("clock = %+v, want enabled left first", clock)
	}
	if cpu := moduleByID(t, values.Modules, "cpu"); cpu.Enabled || cpu.Section != SectionCenter {
		t.Fatalf("cpu = %+v, want disabled in custom center section", cpu)
	}
	if gh := moduleByID(t, values.Modules, "github"); gh.Enabled || gh.Section != SectionRight {
		t.Fatalf("github = %+v, want disabled in default right section", gh)
	}
}

func TestConcurrentSavesPreserveAllKeys(t *testing.T) {
	configDir(t)
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	wg.Add(4)
	go func() {
		defer wg.Done()
		errs <- SaveMediaPlayer("mpd")
	}()
	go func() {
		defer wg.Done()
		errs <- SaveTextModules([]string{"cpu", "memory"})
	}()
	go func() {
		defer wg.Done()
		errs <- SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true, WorkspaceStylePills)
	}()
	go func() {
		defer wg.Done()
		mods := DefaultModules()
		for i := range mods {
			if mods[i].ID == "github" {
				mods[i].Enabled = false
			}
		}
		errs <- SaveModules(mods)
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent save failed: %v", err)
		}
	}

	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.MediaPlayer != "mpd" || values.BarPosition != BarPositionTop || values.TrayMode != TrayModeDrawer ||
		values.SurfaceOpacity != SurfaceOpacityDimmed || !values.MediaCompact || values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("values = %+v", values)
	}
	if !reflect.DeepEqual(values.TextModules, []string{"cpu", "memory"}) {
		t.Fatalf("TextModules = %v", values.TextModules)
	}
	if gh := moduleByID(t, values.Modules, "github"); gh.Enabled {
		t.Fatalf("github = %+v, want disabled", gh)
	}
}

func TestViewStateValidationAndOverlayPreservation(t *testing.T) {
	configDir(t)
	writeConfigFile(t, `[bar]
position = "bottom"
border_radius = 10

[overlays]
notify_position = "top"
osd_position = "bottom"

[timer]
progress = false

[disk]
paths = []
`)
	if err := SaveViewState("middle", TrayModeNormal, SurfaceOpacityOpaque, false); err == nil {
		t.Fatal("accepted invalid bar position")
	}
	if err := SaveViewState(BarPositionTop, "wide", SurfaceOpacityOpaque, false); err == nil {
		t.Fatal("accepted invalid tray mode")
	}
	if err := SaveViewState(BarPositionTop, TrayModeNormal, "hazy", false); err == nil {
		t.Fatal("accepted invalid opacity")
	}
	if err := SaveViewState(BarPositionTop, TrayModeNormal, SurfaceOpacityOpaque, false, "dots"); err == nil {
		t.Fatal("accepted invalid workspace style")
	}
	if err := SaveWorkspaceStyle("dots"); err == nil {
		t.Fatal("SaveWorkspaceStyle accepted invalid style")
	}

	if err := SaveViewState(BarPositionTop, TrayModeDrawer, SurfaceOpacityDimmed, true, WorkspaceStylePills); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BarPosition != BarPositionTop || values.TrayMode != TrayModeDrawer ||
		values.SurfaceOpacity != SurfaceOpacityDimmed || !values.MediaCompact ||
		values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("view state = %+v", values)
	}
	if values.NotifyPosition != OverlayPositionTop || values.OSDPosition != OverlayPositionBottom {
		t.Fatalf("overlays not preserved: %+v", values)
	}
	if values.BorderRadius == nil || *values.BorderRadius != 10 {
		t.Fatalf("BorderRadius = %v, want 10", values.BorderRadius)
	}
	if values.TimerProgress {
		t.Fatal("TimerProgress became true, want false preserved")
	}
	if !values.DiskPathsSet || len(values.DiskPaths) != 0 {
		t.Fatalf("explicit empty disk paths lost: set=%v paths=%v", values.DiskPathsSet, values.DiskPaths)
	}
}

func TestBorderRadiusClampingAndDiskPaths(t *testing.T) {
	configDir(t)
	writeConfigFile(t, `[bar]
border_radius = 99

[disk]
paths = [" ~/a ", "", "~/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"]
`)
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BorderRadius == nil || *values.BorderRadius != BorderRadiusMax {
		t.Fatalf("BorderRadius = %v, want %d", values.BorderRadius, BorderRadiusMax)
	}
	assertDiskPathList(t, values.DiskPaths, []string{"~/a", "/b", "/c", "/d", "/e", "/f"})

	writeConfigFile(t, "[bar]\nborder_radius = -5\n")
	values, err = Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BorderRadius != nil {
		t.Fatalf("negative border_radius = %v, want nil", *values.BorderRadius)
	}
}

func TestSeedDefaultsCreatesMissingAndFillsOnlyAbsentKeys(t *testing.T) {
	configDir(t)
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	path := configPath(t)
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded config: %v", err)
	}
	values, err := Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if values.BarPosition != BarPositionBottom || values.WallpaperDir != wallpaper.DefaultConfigDir() ||
		values.BorderRadius == nil || *values.BorderRadius != 0 || !values.TimerProgress {
		t.Fatalf("seeded values = %+v", values)
	}
	if _, err := LoadReload(); err != nil {
		t.Fatalf("LoadReload() on seeded config = %v", err)
	}

	// Second SeedDefaults on a complete valid config must not rewrite the file.
	infoBefore, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	if err := SeedDefaults(); err != nil {
		t.Fatalf("second SeedDefaults() = %v", err)
	}
	infoAfter, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after: %v", err)
	}
	if !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Fatalf("SeedDefaults rewrote complete config.toml")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(first) {
		t.Fatalf("SeedDefaults changed complete config.toml")
	}

	// Partial config: SeedDefaults fills missing keys while preserving comments and present values.
	partial := "# keep comment\n[bar]\nposition = \"top\"\n"
	writeConfigFile(t, partial)
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults(partial) = %v", err)
	}
	seeded, _ := os.ReadFile(path)
	if !strings.Contains(string(seeded), "# keep comment") {
		t.Fatalf("SeedDefaults dropped comment:\n%s", seeded)
	}
	values, err = Load()
	if err != nil {
		t.Fatalf("Load(partial) = %v", err)
	}
	if values.BarPosition != BarPositionTop {
		t.Fatalf("BarPosition = %q, want top preserved", values.BarPosition)
	}
	if values.SurfaceOpacity != SurfaceOpacityDimmed || values.WallpaperDir != wallpaper.DefaultConfigDir() {
		t.Fatalf("missing keys were not seeded: %+v", values)
	}
}

func TestSeedDefaultsLeavesSymlinkAndMalformedAlone(t *testing.T) {
	dir := configDir(t)
	target := filepath.Join(dir, "dots-config.toml")
	original := "# nixos managed\n[bar]\nposition = \"top\"\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	path := configPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults(symlink) = %v", err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("SeedDefaults replaced symlink: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != original {
		t.Fatalf("symlink target modified: %q", got)
	}

	// Malformed file must remain untouched.
	_ = os.Remove(path)
	broken := "[bar\nposition = broken"
	writeConfigFile(t, broken)
	if err := SeedDefaults(); err == nil {
		t.Fatal("SeedDefaults(malformed) succeeded")
	}
	if got, _ := os.ReadFile(path); string(got) != broken {
		t.Fatalf("malformed file modified: %q", got)
	}
}

func TestLegacyLayoutJSONFallbackAndMigration(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacyJSON := `{
  "version": 1,
  "settings": {
    "mediaPlayer": "spotify",
    "wallpaperDir": "~/Art",
    "textModules": ["cpu", "nix"],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true,
    "timerProgress": false,
    "notifyPosition": "bottom",
    "osdPosition": "top",
    "borderRadius": 6,
    "diskPaths": ["/", "/home"],
    "workspaceStyle": "pills"
  },
  "modules": [
    {"id": "workspaces", "enabled": true, "section": "left", "order": 0},
    {"id": "clock", "enabled": true, "section": "right", "order": 0},
    {"id": "github", "enabled": false, "section": "right", "order": 1},
    {"id": "nix", "enabled": true, "section": "right", "order": 2}
  ]
}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy layout.json: %v", err)
	}

	// Load() reads legacy layout.json seamlessly before config.toml exists.
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() from legacy = %v", err)
	}
	if loaded.MediaPlayer != "spotify" || loaded.WallpaperDir != "~/Art" || loaded.BarPosition != BarPositionTop ||
		loaded.TrayMode != TrayModeDrawer || loaded.SurfaceOpacity != SurfaceOpacityDimmed ||
		!loaded.MediaCompact || loaded.TimerProgress || loaded.NotifyPosition != OverlayPositionBottom ||
		loaded.OSDPosition != OverlayPositionTop || loaded.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("legacy loaded = %+v", loaded)
	}
	if loaded.BorderRadius == nil || *loaded.BorderRadius != 6 {
		t.Fatalf("legacy BorderRadius = %v, want 6", loaded.BorderRadius)
	}
	assertDiskPathList(t, loaded.DiskPaths, []string{"/", "/home"})
	if !reflect.DeepEqual(loaded.TextModules, []string{"cpu", "updates"}) {
		t.Fatalf("legacy TextModules = %v", loaded.TextModules)
	}
	if gh := moduleByID(t, loaded.Modules, "github"); gh.Enabled {
		t.Fatalf("legacy github = %+v, want disabled", gh)
	}

	// SeedDefaults() migrates legacy layout.json -> config.toml and keeps layout.json intact.
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() migration = %v", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy layout.json was removed: %v", err)
	}
	migrated, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() after migration = %v", err)
	}
	if migrated.MediaPlayer != "spotify" || migrated.BarPosition != BarPositionTop ||
		migrated.WorkspaceStyle != WorkspaceStylePills || migrated.TimerProgress ||
		migrated.BorderRadius == nil || *migrated.BorderRadius != 6 {
		t.Fatalf("migrated = %+v", migrated)
	}
	if gh := moduleByID(t, migrated.Modules, "github"); gh.Enabled {
		t.Fatalf("migrated github = %+v, want disabled", gh)
	}
}

func TestLoadRejectsOversizedFile(t *testing.T) {
	configDir(t)
	huge := "# " + strings.Repeat("a", maxConfigFileBytes+16) + "\n"
	writeConfigFile(t, huge)
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted oversized file")
	}
}

func TestFilePermissionsDefault0600AndPreserveExisting(t *testing.T) {
	configDir(t)
	if err := SaveMediaPlayer("mpd"); err != nil {
		t.Fatalf("SaveMediaPlayer() = %v", err)
	}
	info, err := os.Stat(configPath(t))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("new file perm = %o, want 0600", got)
	}

	for _, wantMode := range []os.FileMode{0o640, 0o644} {
		t.Run(fmt.Sprintf("%o", wantMode), func(t *testing.T) {
			configDir(t)
			path := writeConfigFile(t, "[media]\nplayer = \"a\"\n")
			if err := os.Chmod(path, wantMode); err != nil {
				t.Fatalf("chmod: %v", err)
			}
			if err := SaveMediaPlayer("b"); err != nil {
				t.Fatalf("SaveMediaPlayer() = %v", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("stat: %v", err)
			}
			if got := info.Mode().Perm(); got != wantMode {
				t.Fatalf("perm = %o, want %o preserved", got, wantMode)
			}
		})
	}
}

func TestSaveRefusesSymlinkConfig(t *testing.T) {
	dir := configDir(t)
	target := filepath.Join(dir, "managed.toml")
	original := "[media]\nplayer = \"spotify\"\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	path := configPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	if err := SaveMediaPlayer("mpd"); err == nil {
		t.Fatal("SaveMediaPlayer() overwrote symlink")
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config.toml is no longer a symlink: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != original {
		t.Fatalf("symlink target was modified: %q", got)
	}
}

func TestPatchTOMLHandlesMultilineStringsAndQuotedKeys(t *testing.T) {
	configDir(t)
	original := `["notes"]
basic = """
[bar]
position = "fake-basic"
"""
literal = '''
[bar]
position = "fake-literal"
'''

["bar"]
"position" = "top" # keep inline
`
	path := writeConfigFile(t, original)

	if err := SaveViewState(BarPositionBottom, TrayModeNormal, SurfaceOpacityOpaque, false, WorkspaceStylePills); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, `position = "fake-basic"`) || !strings.Contains(text, `position = "fake-literal"`) {
		t.Fatalf("multiline string contents were corrupted:\n%s", text)
	}
	if !strings.Contains(text, `"position" = "bottom" # keep inline`) {
		t.Fatalf("quoted key inside quoted section was not patched in place:\n%s", text)
	}
	values, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() = %v\n%s", err, text)
	}
	if values.BarPosition != BarPositionBottom || values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("values = %+v, want bottom/pills", values)
	}
}

func TestMalformedLegacyJSONPropagatesError(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("write malformed legacy: %v", err)
	}

	if err := SeedDefaults(); err == nil {
		t.Fatal("SeedDefaults() shadowed malformed legacy layout.json with defaults")
	}
	if _, err := os.Stat(configPath(t)); !os.IsNotExist(err) {
		t.Fatalf("SeedDefaults() created config.toml despite malformed layout.json: %v", err)
	}
	if err := SaveMediaPlayer("mpd"); err == nil {
		t.Fatal("SaveMediaPlayer() shadowed malformed legacy layout.json with defaults")
	}
	if _, err := os.Stat(configPath(t)); !os.IsNotExist(err) {
		t.Fatalf("SaveMediaPlayer() created config.toml despite malformed layout.json: %v", err)
	}
}

func TestLoadAndSeedCompleteConfigNotRewritten(t *testing.T) {
	configDir(t)
	original := DefaultConfigTOML()
	path := writeConfigFile(t, original)
	infoBefore, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	time.Sleep(15 * time.Millisecond)
	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	if values.BarPosition != BarPositionBottom || values.WallpaperDir != wallpaper.DefaultConfigDir() ||
		values.BorderRadius == nil || *values.BorderRadius != 0 || !values.TimerProgress {
		t.Fatalf("LoadAndSeed() values = %+v", values)
	}
	infoAfter, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat after: %v", err)
	}
	if !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Fatal("LoadAndSeed rewrote complete config.toml")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(after) != original {
		t.Fatalf("LoadAndSeed changed complete config.toml")
	}
}

func TestLoadAndSeedPatchesMissingKeysAndReturnsLoadedValues(t *testing.T) {
	configDir(t)
	path := writeConfigFile(t, "# keep comment\n[bar]\nposition = \"top\"\n")

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	if values.BarPosition != BarPositionTop {
		t.Fatalf("BarPosition = %q, want top returned", values.BarPosition)
	}
	if !values.TimerProgress {
		t.Fatal("TimerProgress = false, want true default")
	}
	seeded, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded config: %v", err)
	}
	text := string(seeded)
	if !strings.Contains(text, "# keep comment") {
		t.Fatalf("LoadAndSeed dropped comment:\n%s", text)
	}
	if !strings.Contains(text, `position = "top"`) {
		t.Fatalf("LoadAndSeed replaced present value:\n%s", text)
	}
	if !strings.Contains(text, `surface_opacity = "dim"`) || !strings.Contains(text, `[wallpaper]`) {
		t.Fatalf("LoadAndSeed did not patch missing defaults:\n%s", text)
	}
	reloaded, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() after LoadAndSeed = %v", err)
	}
	if reloaded.BarPosition != BarPositionTop || reloaded.SurfaceOpacity != SurfaceOpacityDimmed ||
		reloaded.WallpaperDir != wallpaper.DefaultConfigDir() {
		t.Fatalf("reloaded values = %+v", reloaded)
	}
}

func TestLoadAndSeedLeavesSymlinkUntouched(t *testing.T) {
	dir := configDir(t)
	target := filepath.Join(dir, "dots-config.toml")
	original := "# nixos managed\n[bar]\nposition = \"top\"\n\n[media]\nplayer = \"spotify\"\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	path := configPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	if values.BarPosition != BarPositionTop || values.MediaPlayer != "spotify" {
		t.Fatalf("LoadAndSeed() values = %+v", values)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("LoadAndSeed replaced symlink: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != original {
		t.Fatalf("symlink target modified: %q", got)
	}
}

func TestLoadAndSeedMigratesLegacyLayoutJSON(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacyJSON := `{
  "version": 1,
  "settings": {
    "mediaPlayer": "spotify",
    "barPosition": "top",
    "timerProgress": false
  }
}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy layout.json: %v", err)
	}

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	if values.MediaPlayer != "spotify" || values.BarPosition != BarPositionTop || values.TimerProgress {
		t.Fatalf("LoadAndSeed() values = %+v", values)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy layout.json was removed: %v", err)
	}
	if _, err := os.Stat(configPath(t)); err != nil {
		t.Fatalf("config.toml was not created: %v", err)
	}
	migrated, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() after migration = %v", err)
	}
	if migrated.MediaPlayer != "spotify" || migrated.BarPosition != BarPositionTop || migrated.TimerProgress {
		t.Fatalf("migrated values = %+v", migrated)
	}
}

func TestLoadAndSeedCreatesDefaultConfigWhenMissing(t *testing.T) {
	configDir(t)
	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	if values.MediaPlayer != "" || !values.TimerProgress || values.DiskPathsSet {
		t.Fatalf("LoadAndSeed() values = %+v", values)
	}
	assertDiskPathList(t, values.DiskPaths, DefaultDiskPaths)
	if !reflect.DeepEqual(values.Modules, DefaultModules()) {
		t.Fatalf("Modules = %+v, want DefaultModules()", values.Modules)
	}
	raw, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatalf("read created config: %v", err)
	}
	if !strings.Contains(string(raw), "# obar configuration") {
		t.Fatalf("created config is not DefaultConfigTOML:\n%s", raw)
	}
	reloaded, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() on created config = %v", err)
	}
	if reloaded.BarPosition != BarPositionBottom || reloaded.WallpaperDir != wallpaper.DefaultConfigDir() {
		t.Fatalf("reloaded values = %+v", reloaded)
	}
}

func TestLoadAndSeedLeavesMalformedConfigUntouched(t *testing.T) {
	configDir(t)
	broken := "[bar\nposition = broken"
	path := writeConfigFile(t, broken)

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr == nil {
		t.Fatal("LoadAndSeed() accepted malformed config.toml")
	}
	if seedErr != nil {
		t.Fatalf("LoadAndSeed() seedErr = %v, want nil on load failure", seedErr)
	}
	if !values.TimerProgress {
		t.Fatalf("LoadAndSeed() values = %+v, want TimerProgress true default", values)
	}
	if got, _ := os.ReadFile(path); string(got) != broken {
		t.Fatalf("malformed config.toml modified: %q", got)
	}
}

func TestLoadAndSeedPropagatesMalformedLegacyJSON(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("write malformed legacy: %v", err)
	}

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr == nil {
		t.Fatal("LoadAndSeed() shadowed malformed legacy layout.json with defaults")
	}
	if seedErr != nil {
		t.Fatalf("LoadAndSeed() seedErr = %v, want nil on load failure", seedErr)
	}
	if !values.TimerProgress {
		t.Fatalf("LoadAndSeed() values = %+v, want TimerProgress true default", values)
	}
	if _, statErr := os.Stat(configPath(t)); !os.IsNotExist(statErr) {
		t.Fatalf("LoadAndSeed() created config.toml despite malformed layout.json: %v", statErr)
	}
}

func TestLoadAndSeedReturnsLoadedValuesWhenSeedingFails(t *testing.T) {
	dir := configDir(t)
	path := writeConfigFile(t, "# keep comment\n[bar]\nposition = \"top\"\n")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	configDirPath := filepath.Dir(path)
	if err := os.Chmod(configDirPath, 0o555); err != nil {
		t.Fatalf("chmod config dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(configDirPath, 0o755) })

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil {
		t.Fatalf("LoadAndSeed() loadErr = %v, want nil for valid config", loadErr)
	}
	if seedErr == nil {
		t.Fatalf("LoadAndSeed() seedErr = nil, want write failure in read-only directory %s", dir)
	}
	if values.BarPosition != BarPositionTop {
		t.Fatalf("BarPosition = %q, want top from loaded config", values.BarPosition)
	}
	if !values.TimerProgress {
		t.Fatal("TimerProgress = false, want true default")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config after failed seed: %v", err)
	}
	if string(after) != string(original) {
		t.Fatalf("config modified despite read-only directory: %q", after)
	}
}

func TestLoadAndSeedDanglingSymlinkFallsBackToLegacy(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacyJSON := `{
  "version": 1,
  "settings": {
    "mediaPlayer": "spotify",
    "barPosition": "top",
    "timerProgress": false
  }
}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy layout.json: %v", err)
	}
	path := configPath(t)
	target := filepath.Join(dir, "missing-config.toml")
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	values, loadErr, seedErr := LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v, want nil errors", loadErr, seedErr)
	}
	if values.MediaPlayer != "spotify" || values.BarPosition != BarPositionTop || values.TimerProgress {
		t.Fatalf("LoadAndSeed() values = %+v, want legacy values", values)
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("dangling config.toml symlink was replaced: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("symlink target was created: %v", err)
	}
	if got, err := os.ReadFile(legacyPath); err != nil || string(got) != legacyJSON {
		t.Fatalf("legacy layout.json modified: %q (err=%v)", got, err)
	}
}

func TestDefaultModulesIsMinimalAndMatchesParsedConfig(t *testing.T) {
	modules := DefaultModules()
	if len(modules) != len(ModuleIDs) {
		t.Fatalf("DefaultModules() has %d rows, want %d", len(modules), len(ModuleIDs))
	}
	enabled := 0
	for _, module := range modules {
		if module.Enabled {
			enabled++
		}
	}
	if enabled != 10 {
		t.Fatalf("DefaultModules() enables %d modules, want 10", enabled)
	}
	want := []Module{
		{ID: "updates", Enabled: true, Section: SectionLeft, Order: 0},
		{ID: "workspaces", Enabled: true, Section: SectionLeft, Order: 1},
		{ID: "media", Enabled: true, Section: SectionCenter, Order: 0},
		{ID: "recording", Enabled: true, Section: SectionRight, Order: 0},
		{ID: "tray", Enabled: true, Section: SectionRight, Order: 1},
		{ID: "bluetooth", Enabled: true, Section: SectionRight, Order: 2},
		{ID: "wifi", Enabled: true, Section: SectionRight, Order: 3},
		{ID: "volume", Enabled: true, Section: SectionRight, Order: 4},
		{ID: "battery", Enabled: true, Section: SectionRight, Order: 5},
		{ID: "clock", Enabled: true, Section: SectionRight, Order: 6},
		{ID: "cpu", Enabled: false, Section: SectionRight, Order: 7},
		{ID: "memory", Enabled: false, Section: SectionRight, Order: 8},
		{ID: "disk", Enabled: false, Section: SectionRight, Order: 9},
		{ID: "ai", Enabled: false, Section: SectionRight, Order: 10},
		{ID: "github", Enabled: false, Section: SectionRight, Order: 11},
	}
	if !reflect.DeepEqual(modules, want) {
		t.Fatalf("DefaultModules() = %+v, want %+v", modules, want)
	}

	configDir(t)
	parsed, err := parseTOMLMap([]byte(DefaultConfigTOML()))
	if err != nil {
		t.Fatalf("parse DefaultConfigTOML() = %v", err)
	}
	values := valuesFromTOML(parsed)
	if !reflect.DeepEqual(values.Modules, modules) {
		t.Fatalf("parsed default Modules = %+v, want DefaultModules() = %+v", values.Modules, modules)
	}
	if values.TrayMode != TrayModeDrawer {
		t.Fatalf("parsed default TrayMode = %q, want drawer", values.TrayMode)
	}
	if values.SurfaceOpacity != SurfaceOpacityDimmed {
		t.Fatalf("parsed default SurfaceOpacity = %q, want dim", values.SurfaceOpacity)
	}
	if len(values.TextModules) != 0 || len(values.LabelModules) != 0 {
		t.Fatalf("parsed default module display lists = text:%v labels:%v, want empty", values.TextModules, values.LabelModules)
	}
}

func TestDefaultConfigTOMLIsSelfExplanatory(t *testing.T) {
	home := t.TempDir()
	configDir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_PICTURES_DIR", filepath.Join(home, "Pictures"))
	want := `# obar configuration
# Changes apply automatically when you save this file.

[bar]
position = "bottom"         # "top" or "bottom"
surface_opacity = "dim"     # "opaque" or "dim" (translucent)
border_radius = 0           # Menu corners, 0–16 px (0 = square)
workspace_style = "pills"   # "numbers" or "pills"
tray_mode = "drawer"        # "normal" (always visible) or "drawer" (expand on hover)

[overlays]
# "auto" follows the edge opposite the bar. Use "top" or "bottom" to pin an overlay.
notify_position = "auto"    # Notifications
osd_position = "auto"       # Volume and brightness

[modules]
# Add, remove or reorder module IDs in each section.
# Available modules:
#   workspaces, media, recording, tray, updates, cpu, memory, disk,
#   ai, github, bluetooth, wifi, volume, battery, clock
left = ["updates", "workspaces"]
center = ["media"]
right = ["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]

# Right-click to show a value or name beside an icon.
# Supports cpu, memory, disk, ai, updates, github, bluetooth, wifi and battery.
labels = []                 # Example: ["cpu", "wifi", "battery"]

# Middle-click to replace an icon with text. Also supports volume.
text = []                   # Example: ["memory", "volume"]

[media]
player = ""                 # Empty = automatic, or an MPRIS player such as "spotify"
compact = false             # true = icon only, false = icon and title

[timer]
progress = true             # true = show progress along the bar, false = hide it

[disk]
# Up to six folders or mount points. Use [] to disable folder scanning.
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
# Directory scanned by the wallpaper picker.
dir = "~/Pictures/Wallpapers"
`
	if got := DefaultConfigTOML(); got != want {
		t.Fatalf("DefaultConfigTOML() mismatched:\n%s", got)
	}
}

func TestPatchRoundTripPreservesDefaultConfigComments(t *testing.T) {
	configDir(t)
	writeConfigFile(t, DefaultConfigTOML())
	if err := SaveModuleDisplay([]string{"cpu"}, []string{"wifi", "volume"}); err != nil {
		t.Fatalf("SaveModuleDisplay() = %v", err)
	}
	raw, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"# obar configuration",
		"# Changes apply automatically when you save this file.",
		`labels = ["wifi"]`,
		`# Example: ["cpu", "wifi", "battery"]`,
		`text = ["cpu"]`,
		`# Example: ["memory", "volume"]`,
		"# Right-click to show a value or name beside an icon.",
		"# Middle-click to replace an icon with text. Also supports volume.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("patched default config lost %q:\n%s", want, text)
		}
	}
	if err := SaveViewState(BarPositionTop, TrayModeNormal, SurfaceOpacityDimmed, true, WorkspaceStylePills); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	raw, err = os.ReadFile(configPath(t))
	if err != nil {
		t.Fatalf("read config after view save: %v", err)
	}
	text = string(raw)
	for _, want := range []string{
		`# "top" or "bottom"`,
		`# "opaque" or "dim" (translucent)`,
		`# "numbers" or "pills"`,
		`# "normal" (always visible) or "drawer" (expand on hover)`,
		`# "auto" follows the edge opposite the bar. Use "top" or "bottom" to pin an overlay.`,
		`# Notifications`,
		`# Volume and brightness`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("patched default config lost inline comment %q:\n%s", want, text)
		}
	}
	values, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() after patching default = %v\n%s", err, text)
	}
	if values.BarPosition != BarPositionTop || values.TrayMode != TrayModeNormal ||
		values.SurfaceOpacity != SurfaceOpacityDimmed || !values.MediaCompact || values.WorkspaceStyle != WorkspaceStylePills {
		t.Fatalf("patched view values = %+v", values)
	}
	if !reflect.DeepEqual(values.TextModules, []string{"cpu"}) || !reflect.DeepEqual(values.LabelModules, []string{"wifi"}) {
		t.Fatalf("patched module display = text:%v labels:%v", values.TextModules, values.LabelModules)
	}
}

func TestSeedDefaultsKeepsHiddenOnlyModulesConfig(t *testing.T) {
	configDir(t)
	path := writeConfigFile(t, "[modules]\nhidden = [\"left:cpu\"]\n")
	if err := SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(raw)
	for _, forbidden := range []string{"left =", "center =", "right ="} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("Seeding a hidden-only config inserted default columns:\n%s", text)
		}
	}
	for _, want := range []string{`hidden = ["left:cpu"]`, "labels = []", "text = []", `tray_mode = "drawer"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("seeded hidden-only config missing %q:\n%s", want, text)
		}
	}
	values, err := LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() = %v", err)
	}
	cpu := moduleByID(t, values.Modules, "cpu")
	if cpu.Enabled || cpu.Section != SectionLeft {
		t.Fatalf("hidden cpu = %+v, want disabled in left", cpu)
	}
	if many := moduleByID(t, values.Modules, "memory"); many.Enabled {
		t.Fatalf("memory = %+v, want disabled when omitted from hidden-only config", many)
	}
}

func TestLegacyLayoutJSONWithoutModulesKeepsFullLayout(t *testing.T) {
	dir := configDir(t)
	legacyPath := filepath.Join(dir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacyJSON := `{"version":1,"settings":{"mediaPlayer":"spotify"}}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() legacy = %v", err)
	}
	want := normalizeModules(nil)
	if !reflect.DeepEqual(loaded.Modules, want) {
		t.Fatalf("legacy Modules = %+v, want previous full layout %+v", loaded.Modules, want)
	}
	enabled := 0
	for _, module := range loaded.Modules {
		if module.Enabled {
			enabled++
		}
	}
	if enabled != len(ModuleIDs) {
		t.Fatalf("legacy layout enabled %d modules, want all %d", enabled, len(ModuleIDs))
	}
	if reflect.DeepEqual(loaded.Modules, DefaultModules()) {
		t.Fatal("legacy full layout was replaced by the minimal default")
	}
}
