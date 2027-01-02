package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

func reloadConfigDir(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func writeReloadConfig(t *testing.T, contents string) {
	t.Helper()
	path, err := settings.Path()
	if err != nil {
		t.Fatalf("settings.Path() = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() = %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("WriteFile() = %v", err)
	}
}

func loadReloadState(t *testing.T) layoutReloadState {
	t.Helper()
	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	return layoutReloadSettingsState(values)
}

func loadReloadValues(t *testing.T) settings.Values {
	t.Helper()
	values, err := settings.LoadReload()
	if err != nil {
		t.Fatalf("LoadReload() = %v", err)
	}
	return values
}

func reloadDefaultsState(t *testing.T) layoutReloadState {
	t.Helper()
	reloadConfigDir(t)
	return loadReloadState(t)
}

func reloadDisabledModules() []settings.Module {
	modules := settings.DefaultModules()
	for index := range modules {
		if modules[index].ID == "clock" {
			modules[index].Enabled = false
		}
	}
	return modules
}

func reloadStatesEqual(left, right layoutReloadState) bool {
	return left.BarState == right.BarState &&
		left.Edge == right.Edge &&
		left.OSDOverlay == right.OSDOverlay &&
		left.NotifyOverlay == right.NotifyOverlay &&
		left.BorderRadius == right.BorderRadius &&
		left.TimerProgress == right.TimerProgress &&
		slices.Equal(left.DiskPaths, right.DiskPaths) &&
		left.MediaPlayer == right.MediaPlayer &&
		left.WallpaperDir == right.WallpaperDir &&
		slices.Equal(left.TextModules, right.TextModules) &&
		slices.Equal(left.LabelModules, right.LabelModules) &&
		slices.Equal(left.Modules, right.Modules)
}

func TestLayoutReloadMissingSeedExplicitDefaultsNoOp(t *testing.T) {
	reloadConfigDir(t)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_PICTURES_DIR", filepath.Join(home, "Bilder"))
	initial := loadReloadState(t)
	if want := "~/Bilder/Wallpapers"; initial.WallpaperDir != want {
		t.Fatalf("WallpaperDir = %q, want %q", initial.WallpaperDir, want)
	}
	if err := settings.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults() = %v", err)
	}
	explicit := layoutReloadSettingsState(loadReloadValues(t))
	if !reloadStatesEqual(initial, explicit) {
		t.Fatalf("missing defaults = %+v\nexplicit defaults = %+v", initial, explicit)
	}
	plan := planLayoutReload(initial, initial, explicit, false, theme.BarBottom)
	if plan.Changes.any() {
		t.Fatalf("missing -> explicit defaults changed %+v", plan.Changes)
	}
}

func TestLayoutReloadEffectiveStateAppliesAllSettings(t *testing.T) {
	reloadConfigDir(t)
	writeReloadConfig(t, `[bar]
position = "top"
tray_mode = "drawer"
surface_opacity = "opaque"
border_radius = 8
workspace_style = "numbers"

[overlays]
notify_position = "bottom"
osd_position = "top"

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
left = []
center = []
right = ["clock"]
text = ["battery", "nix", "ghost", "cpu", "battery"]
labels = ["battery", "volume", "nix", "ghost", "cpu", "battery"]
hidden = ["left:nix"]
`)
	values := loadReloadValues(t)
	state := layoutReloadSettingsState(values)
	if state.BarState != (barStateValue{
		Position: theme.BarTop,
		Drawer:   true,
		Opacity:  settings.SurfaceOpacityOpaque,
		Compact:  true,
		Style:    settings.WorkspaceStyleNumbers,
	}) {
		t.Fatalf("BarState = %+v", state.BarState)
	}
	if state.OSDOverlay != theme.OverlayTop || state.NotifyOverlay != theme.OverlayBottom {
		t.Fatalf("overlays = osd:%v notify:%v", state.OSDOverlay, state.NotifyOverlay)
	}
	if state.BorderRadius != 8 || state.TimerProgress || state.MediaPlayer != "mpd" || state.WallpaperDir != "~/Art" {
		t.Fatalf("state = %+v", state)
	}
	if !slices.Equal(state.DiskPaths, []string{"~/Projects", "/mnt/data"}) {
		t.Fatalf("DiskPaths = %v", state.DiskPaths)
	}
	if !slices.Equal(state.TextModules, []string{"cpu", "battery", "updates"}) {
		t.Fatalf("TextModules = %v", state.TextModules)
	}
	if !slices.Equal(state.LabelModules, []string{"cpu", "battery", "updates"}) {
		t.Fatalf("LabelModules = %v", state.LabelModules)
	}
	if !slices.Equal(state.Modules, values.Modules) {
		t.Fatalf("Modules = %+v, want %+v", state.Modules, values.Modules)
	}
	var found bool
	for _, module := range state.Modules {
		if module.ID == "updates" && !module.Enabled && module.Section == settings.SectionLeft {
			found = true
		}
	}
	if !found {
		t.Fatalf("legacy nix row was not migrated in %+v", state.Modules)
	}

	// Removing every key resets each setting and module row to its default.
	writeReloadConfig(t, "")
	omitted := layoutReloadSettingsState(loadReloadValues(t))
	defaults := reloadDefaultsState(t)
	if !reloadStatesEqual(omitted, defaults) {
		t.Fatalf("omitted state = %+v, want %+v", omitted, defaults)
	}
	plan := planLayoutReload(state, state, omitted, false, theme.BarBottom)
	want := layoutReloadChanges{
		BarPosition:    true,
		Edge:           true,
		Opacity:        true,
		MediaCompact:   true,
		WorkspaceStyle: true,
		OSDOverlay:     true,
		NotifyOverlay:  true,
		BorderRadius:   true,
		TimerProgress:  true,
		DiskPaths:      true,
		MediaPlayer:    true,
		WallpaperDir:   true,
		TextModules:    true,
		LabelModules:   true,
		Modules:        true,
	}
	if plan.Changes != want {
		t.Fatalf("omitted changes = %+v, want %+v", plan.Changes, want)
	}
	if plan.TargetEdge != theme.BarBottom {
		t.Fatalf("omitted target edge = %v, want bottom", plan.TargetEdge)
	}
}

func TestLayoutReloadEffectiveTransitions(t *testing.T) {
	base := reloadDefaultsState(t)
	cases := []struct {
		name     string
		mutate   func(*layoutReloadState)
		want     layoutReloadChanges
		wantEdge theme.BarPosition
	}{
		{
			name:     "bar position",
			mutate:   func(state *layoutReloadState) { state.BarState.Position = theme.BarTop },
			want:     layoutReloadChanges{BarPosition: true, Edge: true},
			wantEdge: theme.BarTop,
		},
		{
			name:   "tray drawer",
			mutate: func(state *layoutReloadState) { state.BarState.Drawer = false },
			want:   layoutReloadChanges{Drawer: true},
		},
		{
			name:   "surface opacity",
			mutate: func(state *layoutReloadState) { state.BarState.Opacity = settings.SurfaceOpacityOpaque },
			want:   layoutReloadChanges{Opacity: true},
		},
		{
			name:   "media compact",
			mutate: func(state *layoutReloadState) { state.BarState.Compact = true },
			want:   layoutReloadChanges{MediaCompact: true},
		},
		{
			name:   "workspace style",
			mutate: func(state *layoutReloadState) { state.BarState.Style = settings.WorkspaceStyleNumbers },
			want:   layoutReloadChanges{WorkspaceStyle: true},
		},
		{
			name:   "osd overlay",
			mutate: func(state *layoutReloadState) { state.OSDOverlay = theme.OverlayTop },
			want:   layoutReloadChanges{OSDOverlay: true},
		},
		{
			name:   "notify overlay",
			mutate: func(state *layoutReloadState) { state.NotifyOverlay = theme.OverlayBottom },
			want:   layoutReloadChanges{NotifyOverlay: true},
		},
		{
			name:   "border radius",
			mutate: func(state *layoutReloadState) { state.BorderRadius = 8 },
			want:   layoutReloadChanges{BorderRadius: true},
		},
		{
			name:   "timer progress",
			mutate: func(state *layoutReloadState) { state.TimerProgress = false },
			want:   layoutReloadChanges{TimerProgress: true},
		},
		{
			name:   "disk paths",
			mutate: func(state *layoutReloadState) { state.DiskPaths = []string{"/mnt/data"} },
			want:   layoutReloadChanges{DiskPaths: true},
		},
		{
			name:   "wallpaper directory",
			mutate: func(state *layoutReloadState) { state.WallpaperDir = "~/Art" },
			want:   layoutReloadChanges{WallpaperDir: true},
		},
		{
			name:   "media player",
			mutate: func(state *layoutReloadState) { state.MediaPlayer = "mpd" },
			want:   layoutReloadChanges{MediaPlayer: true},
		},
		{
			name:   "text modules",
			mutate: func(state *layoutReloadState) { state.TextModules = []string{"cpu"} },
			want:   layoutReloadChanges{TextModules: true},
		},
		{
			name:   "label modules",
			mutate: func(state *layoutReloadState) { state.LabelModules = []string{"wifi"} },
			want:   layoutReloadChanges{LabelModules: true},
		},
		{
			name:   "modules",
			mutate: func(state *layoutReloadState) { state.Modules = reloadDisabledModules() },
			want:   layoutReloadChanges{Modules: true},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			next := base
			next.DiskPaths = slices.Clone(base.DiskPaths)
			next.TextModules = slices.Clone(base.TextModules)
			next.LabelModules = slices.Clone(base.LabelModules)
			next.Modules = slices.Clone(base.Modules)
			test.mutate(&next)
			wantEdge := test.wantEdge
			if wantEdge == 0 {
				wantEdge = theme.BarBottom
			}
			plan := planLayoutReload(base, base, next, false, theme.BarBottom)
			if plan.Changes != test.want {
				t.Fatalf("changes = %+v, want %+v", plan.Changes, test.want)
			}
			if plan.TargetEdge != wantEdge {
				t.Fatalf("target edge = %v, want %v", plan.TargetEdge, wantEdge)
			}
		})
	}
}

func TestLayoutReloadIgnoresUnrelatedAndSelfWrites(t *testing.T) {
	base := reloadDefaultsState(t)
	local := base
	local.BarState = barStateValue{
		Position: theme.BarTop,
		Drawer:   true,
		Opacity:  settings.SurfaceOpacityOpaque,
		Compact:  true,
		Style:    settings.WorkspaceStyleNumbers,
	}
	local.Edge = theme.BarTop
	local.OSDOverlay = theme.OverlayTop
	local.NotifyOverlay = theme.OverlayBottom
	local.BorderRadius = 8
	local.TimerProgress = false
	local.DiskPaths = []string{"/mnt/data"}
	local.MediaPlayer = "mpd"
	local.TextModules = []string{"cpu"}
	local.LabelModules = []string{"wifi"}
	local.Modules = reloadDisabledModules()

	// An unrelated edit still carrying the old file values preserves the
	// pending local choices instead of reverting them.
	plan := planLayoutReload(base, local, base, false, theme.BarBottom)
	if plan.Changes.any() {
		t.Fatalf("unrelated reload changed %+v", plan.Changes)
	}
	if plan.TargetEdge != theme.BarTop {
		t.Fatalf("unrelated reload edge = %v, want the live top edge", plan.TargetEdge)
	}

	// The delayed own save now catches up with the live state: still a no-op.
	plan = planLayoutReload(base, local, local, false, theme.BarBottom)
	if plan.Changes.any() {
		t.Fatalf("self save changed %+v", plan.Changes)
	}
	if plan.TargetEdge != theme.BarTop {
		t.Fatalf("self save edge = %v, want the live top edge", plan.TargetEdge)
	}
}

func TestLayoutReloadPreservesCLIPositionAndSettledDrag(t *testing.T) {
	base := reloadDefaultsState(t)

	t.Run("cli flag wins across unrelated edits", func(t *testing.T) {
		live := base
		live.Edge = theme.BarTop
		plan := planLayoutReload(base, live, base, true, theme.BarTop)
		if plan.Changes.any() || plan.TargetEdge != theme.BarTop {
			t.Fatalf("plan = %+v, want unchanged top edge", plan)
		}
	})

	t.Run("cli flag stays effective when file position changes", func(t *testing.T) {
		live := base
		live.Edge = theme.BarTop
		next := base
		next.BarState.Position = theme.BarTop
		plan := planLayoutReload(base, live, next, true, theme.BarTop)
		if !plan.Changes.BarPosition || plan.Changes.Edge || plan.TargetEdge != theme.BarTop {
			t.Fatalf("plan = %+v, want only persisted position synced", plan)
		}
	})

	t.Run("settled drag survives unrelated edit with old file position", func(t *testing.T) {
		live := base
		live.BarState.Position = theme.BarTop
		live.Edge = theme.BarTop
		plan := planLayoutReload(base, live, base, false, theme.BarBottom)
		if plan.Changes.any() || plan.TargetEdge != theme.BarTop {
			t.Fatalf("plan = %+v, want dragged top edge preserved", plan)
		}
	})

	t.Run("settled drag self save is a no-op", func(t *testing.T) {
		live := base
		live.BarState.Position = theme.BarTop
		live.Edge = theme.BarTop
		plan := planLayoutReload(base, live, live, false, theme.BarBottom)
		if plan.Changes.any() || plan.TargetEdge != theme.BarTop {
			t.Fatalf("plan = %+v, want dragged top edge preserved", plan)
		}
	})

	t.Run("settled drag after cli flag survives unrelated edit", func(t *testing.T) {
		live := base
		live.Edge = theme.BarBottom
		plan := planLayoutReload(base, live, base, true, theme.BarTop)
		if plan.Changes.any() || plan.TargetEdge != theme.BarBottom {
			t.Fatalf("plan = %+v, want dragged bottom edge preserved", plan)
		}
	})
}

func TestLayoutReloadOmittedStateNormalizesDefaults(t *testing.T) {
	state := reloadDefaultsState(t)
	if state.BarState != (barStateValue{
		Position: theme.BarBottom,
		Drawer:   true,
		Opacity:  settings.SurfaceOpacityDimmed,
		Style:    settings.WorkspaceStylePills,
	}) {
		t.Fatalf("default BarState = %+v", state.BarState)
	}
	if state.OSDOverlay != theme.OverlayAuto || state.NotifyOverlay != theme.OverlayAuto {
		t.Fatalf("default overlays = osd:%v notify:%v", state.OSDOverlay, state.NotifyOverlay)
	}
	if state.BorderRadius != 0 || !state.TimerProgress || state.MediaPlayer != "" {
		t.Fatalf("default scalar state = %+v", state)
	}
	if !slices.Equal(state.DiskPaths, settings.DefaultDiskPaths) {
		t.Fatalf("default DiskPaths = %v", state.DiskPaths)
	}
	if len(state.TextModules) != 0 {
		t.Fatalf("default TextModules = %v, want empty", state.TextModules)
	}
	if len(state.LabelModules) != 0 {
		t.Fatalf("default LabelModules = %v, want empty", state.LabelModules)
	}
	if !slices.Equal(state.Modules, settings.DefaultModules()) {
		t.Fatalf("default Modules = %+v", state.Modules)
	}

	reloadConfigDir(t)
	writeReloadConfig(t, "[disk]\npaths = []\n")
	empty := loadReloadState(t)
	if len(empty.DiskPaths) != 0 {
		t.Fatalf("explicit empty DiskPaths = %v, want none", empty.DiskPaths)
	}
}

func TestResolveWallpaperRootsPrecedence(t *testing.T) {
	pictures, configured, flagDir := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("XDG_PICTURES_DIR", pictures)
	primary := filepath.Join(pictures, "Wallpapers")
	if err := os.Mkdir(primary, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := resolveWallpaperRoots(nil, " "); !slices.Equal(got, []string{primary}) {
		t.Fatalf("default roots = %v", got)
	}
	if got := resolveWallpaperRoots(nil, configured); !slices.Equal(got, []string{configured}) {
		t.Fatalf("configured roots = %v", got)
	}
	if got := resolveWallpaperRoots([]string{flagDir, primary}, configured); !slices.Equal(got, []string{flagDir, primary}) {
		t.Fatalf("flag roots = %v", got)
	}
	if got := resolveWallpaperRoots([]string{filepath.Join(flagDir, "missing")}, configured); len(got) != 0 {
		t.Fatalf("missing flag directory resolved to %v", got)
	}
}

func TestLayoutReloadLabelModulesAndTrayDrawerDefaults(t *testing.T) {
	base := reloadDefaultsState(t)
	if !base.BarState.Drawer {
		t.Fatal("default bar state is not drawer")
	}

	reloadConfigDir(t)
	writeReloadConfig(t, "[bar]\ntray_mode = \"normal\"\n\n[modules]\nlabels = [\"wifi\", \"cpu\", \"volume\"]\n")
	explicit := layoutReloadSettingsState(loadReloadValues(t))
	if explicit.BarState.Drawer {
		t.Fatal("explicit tray_mode normal did not turn drawer off")
	}
	if !slices.Equal(explicit.LabelModules, []string{"cpu", "wifi"}) {
		t.Fatalf("LabelModules = %v, want [cpu wifi]", explicit.LabelModules)
	}
	if len(explicit.TextModules) != 0 {
		t.Fatalf("TextModules = %v, want empty", explicit.TextModules)
	}

	plan := planLayoutReload(base, base, explicit, false, theme.BarBottom)
	if !plan.Changes.Drawer || !plan.Changes.LabelModules || plan.Changes.TextModules {
		t.Fatalf("changes = %+v, want drawer + labels only", plan.Changes)
	}

	// A delayed self-save that already matches the live label state is a no-op.
	live := base
	labels := []string{"cpu", "wifi"}
	live.LabelModules = labels
	next := base
	next.LabelModules = slices.Clone(labels)
	if plan := planLayoutReload(base, live, next, false, theme.BarBottom); plan.Changes.LabelModules {
		t.Fatalf("live-matching label self-save changed %+v", plan.Changes)
	}

	// Label and text changes are independent but both dirty the plan.
	next.LabelModules = []string{"cpu"}
	next.TextModules = []string{"cpu"}
	plan = planLayoutReload(base, base, next, false, theme.BarBottom)
	if !plan.Changes.LabelModules || !plan.Changes.TextModules {
		t.Fatalf("independent changes = %+v, want both label and text", plan.Changes)
	}

	// Explicit drawer matches the omitted default state.
	reloadConfigDir(t)
	writeReloadConfig(t, "[bar]\ntray_mode = \"drawer\"\n")
	drawer := layoutReloadSettingsState(loadReloadValues(t))
	if !drawer.BarState.Drawer || !reloadStatesEqual(drawer, base) {
		t.Fatalf("explicit drawer state = %+v, want default %+v", drawer, base)
	}
}

func TestLoadAndSeedDefaultsMatchReloadState(t *testing.T) {
	reloadConfigDir(t)
	values, loadErr, seedErr := settings.LoadAndSeed()
	if loadErr != nil || seedErr != nil {
		t.Fatalf("LoadAndSeed() = load %v, seed %v", loadErr, seedErr)
	}
	seeded := layoutReloadSettingsState(values)
	reloaded := layoutReloadSettingsState(loadReloadValues(t))
	if !reloadStatesEqual(seeded, reloaded) {
		t.Fatalf("LoadAndSeed state = %+v\nreloaded state = %+v", seeded, reloaded)
	}
	if !reloaded.BarState.Drawer {
		t.Fatal("seeded default state is not drawer")
	}
	if !slices.Equal(reloaded.Modules, settings.DefaultModules()) {
		t.Fatalf("seeded modules = %+v, want DefaultModules()", reloaded.Modules)
	}
	if len(reloaded.TextModules) != 0 || len(reloaded.LabelModules) != 0 {
		t.Fatalf("seeded display lists = text:%v labels:%v, want empty", reloaded.TextModules, reloaded.LabelModules)
	}
}
