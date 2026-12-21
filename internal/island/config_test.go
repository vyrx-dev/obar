package island

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestLoadConfigTOMLAndComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
# User comment explaining their setup
[island]
surface_opacity = "dim"   # translucent blur
output = "eDP-1"

[media]
player = "spotify"

[wallpaper]
dir = " ~/Art "
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig error = %v", err)
	}
	if cfg.SurfaceOpacity != SurfaceOpacityDimmed || !cfg.ExclusiveZone || cfg.Output != "eDP-1" || cfg.MediaPlayer != "spotify" || cfg.WallpaperDir != "~/Art" {
		t.Fatalf("unexpected config = %+v (want ExclusiveZone=true, WallpaperDir=~/Art)", cfg)
	}

	// Explicit exclusive_zone = false disables reservation.
	disabledCfg, err := ParseConfig([]byte("[island]\nexclusive_zone = false\n"))
	if err != nil {
		t.Fatalf("ParseConfig(exclusive_zone=false) error = %v", err)
	}
	if disabledCfg.ExclusiveZone {
		t.Fatal("exclusive_zone = false parsed as true")
	}

	// Missing default path returns defaults without error.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "nonexistent"))
	def, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig default missing error = %v", err)
	}
	if def != DefaultConfig() || !def.ExclusiveZone {
		t.Fatalf("missing default config = %+v, want %+v with ExclusiveZone=true", def, DefaultConfig())
	}

	// Missing explicit path returns an error.
	if _, err := LoadConfig(filepath.Join(dir, "missing.toml")); err == nil {
		t.Fatal("LoadConfig explicit missing succeeded, want error")
	}
}

func TestRecordingIndicatorConfig(t *testing.T) {
	if !DefaultConfig().RecordingIndicator {
		t.Fatal("DefaultConfig().RecordingIndicator = false, want true")
	}

	omitted, err := ParseConfig([]byte("[island]\noutput = \"eDP-1\"\n"))
	if err != nil {
		t.Fatalf("ParseConfig(omitted) error = %v", err)
	}
	if !omitted.RecordingIndicator {
		t.Fatal("omitted recording_indicator parsed as false, want default true")
	}

	disabled, err := ParseConfig([]byte("[island]\nrecording_indicator = false\n"))
	if err != nil {
		t.Fatalf("ParseConfig(recording_indicator=false) error = %v", err)
	}
	if disabled.RecordingIndicator {
		t.Fatal("recording_indicator = false parsed as true")
	}

	enabled, err := ParseConfig([]byte("[island]\nrecording_indicator = true\n"))
	if err != nil {
		t.Fatalf("ParseConfig(recording_indicator=true) error = %v", err)
	}
	if !enabled.RecordingIndicator {
		t.Fatal("recording_indicator = true parsed as false")
	}

	if !strings.Contains(DefaultConfigTOML, "recording_indicator = true") {
		t.Fatal("DefaultConfigTOML missing recording_indicator = true")
	}
}

func TestEnsureDefaultConfigSeedsAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	seededPath, err := EnsureDefaultConfig("")
	if err != nil {
		t.Fatalf("EnsureDefaultConfig error = %v", err)
	}
	wantPath := filepath.Join(dir, "opill", "config.toml")
	if seededPath != wantPath {
		t.Fatalf("seeded path = %q, want %q", seededPath, wantPath)
	}
	raw, err := os.ReadFile(seededPath)
	if err != nil {
		t.Fatalf("read seeded config: %v", err)
	}
	if !strings.Contains(string(raw), "[island]") || !strings.Contains(string(raw), "exclusive_zone = true") {
		t.Fatalf("seeded config missing expected sections/options:\n%s", string(raw))
	}
	cfg, err := LoadConfig(seededPath)
	if err != nil {
		t.Fatalf("LoadConfig(seeded) error = %v", err)
	}
	if cfg != DefaultConfig() {
		t.Fatalf("seeded config parsed as %+v, want %+v", cfg, DefaultConfig())
	}

	// Existing user edits must never be overwritten.
	custom := "[island]\nsurface_opacity = \"dim\"\noutput = \"DP-1\"\n"
	if err := os.WriteFile(seededPath, []byte(custom), 0o600); err != nil {
		t.Fatalf("write custom config: %v", err)
	}
	if _, err := EnsureDefaultConfig(""); err != nil {
		t.Fatalf("second EnsureDefaultConfig error = %v", err)
	}
	after, err := os.ReadFile(seededPath)
	if err != nil {
		t.Fatalf("read custom config: %v", err)
	}
	if string(after) != custom {
		t.Fatalf("EnsureDefaultConfig overwrote user file: got %q, want %q", string(after), custom)
	}
}

func TestWorkspacePillWidthDynamicAndCompactClock(t *testing.T) {
	cases := []struct {
		count     int
		recording bool
		want      float64
	}{
		{0, false, 58},
		{1, false, 58},
		{2, false, 58},
		{3, false, 58},
		{4, false, 68},
		{5, false, 78},
		{6, false, 88},
		{8, false, 108},
		{11, false, 138},
		{12, false, 138}, // clamped to 11
		{30, false, 138},
		{0, true, 58},
		{1, true, 58},
		{2, true, 58},
		{3, true, 68},
		{4, true, 78},
		{11, true, 148},
		{12, true, 148},
		{30, true, 148},
	}
	for _, tc := range cases {
		if got := WorkspacePillWidthFor(tc.count, tc.recording); got != tc.want {
			t.Fatalf("WorkspacePillWidthFor(%d, %v) = %.1f, want %.1f", tc.count, tc.recording, got, tc.want)
		}
	}
	if CompactExclusiveZone != TopMargin+int32(CompactPillHeight) {
		t.Fatalf("CompactExclusiveZone = %d, want %d", CompactExclusiveZone, TopMargin+int32(CompactPillHeight))
	}

	g := NewGeometry()
	g.SetTarget(ModeClock, 4, false, testBase)
	if g.W != 76 || g.H != 28 {
		t.Fatalf("resting clock pill = %.1fx%.1f, want 76x28", g.W, g.H)
	}
	g.SetTarget(ModeClock, 4, true, testBase)
	g.StepAt(testBase.Add(MorphDuration))
	if g.W != 76 {
		t.Fatalf("recording dot-only clock pill width = %.1f, want 76", g.W)
	}
	g.SetTargetPanelStatus(ModeClock, PanelNone, 4, CompactStatus{Recording: true, ElapsedKnown: true}, testBase.Add(MorphDuration))
	g.StepAt(testBase.Add(2 * MorphDuration))
	if g.W != 128 {
		t.Fatalf("recording elapsed clock pill width = %.1f, want 128", g.W)
	}
	g.SetTargetPanelStatus(ModeClock, PanelNone, 4, CompactStatus{Recording: true, ElapsedKnown: true, ElapsedHour: true}, testBase.Add(2*MorphDuration))
	g.StepAt(testBase.Add(3 * MorphDuration))
	if g.W != 152 {
		t.Fatalf("recording hour elapsed clock pill width = %.1f, want 152", g.W)
	}
}

func TestPausedMediaRestsInClockMode(t *testing.T) {
	state := NewState()
	state.Tick(testBase)

	// Playing media widens to compact ModeMedia.
	state.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}, testBase)
	if state.Mode != ModeMedia {
		t.Fatalf("playing media mode = %v, want media", state.Mode)
	}

	// Pausing collapses back to compact Clock while keeping Media available for Expanded.
	state.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: false, Paused: true, Visible: true}, testBase.Add(time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("paused media mode = %v, want clock", state.Mode)
	}
	if !state.Media.Visible || state.Media.Title != "Track" {
		t.Fatalf("paused media metadata was cleared: %+v", state.Media)
	}
}

func TestWorkspaceDotAnimationMorphsSmoothlyAndSettles(t *testing.T) {
	g := NewGeometry()
	first := []Workspace{
		{ID: 1, Idx: 1, Label: "1", Focused: true, Active: true},
		{ID: 2, Idx: 2, Label: "2"},
		{ID: 3, Idx: 3, Label: "3"},
		{ID: 4, Idx: 4, Label: "4"},
	}
	second := []Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
		{ID: 3, Idx: 3, Label: "3"},
		{ID: 4, Idx: 4, Label: "4"},
	}

	// First snapshot snaps with no animation.
	if g.SetWorkspaces(first, testBase) {
		t.Fatal("initial SetWorkspaces should snap, not animate")
	}
	if g.Animating() {
		t.Fatal("initial workspace snapshot reported animating")
	}

	// Switching focus starts a smooth EaseOutQuint morph.
	start := testBase.Add(10 * time.Millisecond)
	if !g.SetWorkspaces(second, start) {
		t.Fatal("focus switch did not start workspace animation")
	}
	if !g.Animating() {
		t.Fatal("focus switch did not report Animating")
	}

	mid := start.Add(WorkspaceMorphDuration / 2)
	if !g.StepAt(mid) {
		t.Fatal("workspace animation settled early at midpoint")
	}
	dot0, dot1 := g.WorkspaceDots[0], g.WorkspaceDots[1]
	if dot0.W <= wsInactiveDiameter || dot0.W >= wsActiveWidth {
		t.Fatalf("outgoing dot0 width at midpoint = %.2f, want strictly between 4 and 14", dot0.W)
	}
	if dot1.W <= wsInactiveDiameter || dot1.W >= wsActiveWidth {
		t.Fatalf("incoming dot1 width at midpoint = %.2f, want strictly between 4 and 14", dot1.W)
	}
	// Combined width stays invariant so the dot row never jitters horizontally.
	if math.Abs((dot0.W+dot1.W)-(wsActiveWidth+wsInactiveDiameter)) > 1e-9 {
		t.Fatalf("combined dot width = %.6f, want constant %.6f", dot0.W+dot1.W, wsActiveWidth+wsInactiveDiameter)
	}

	// An interrupted focus move snaps immediately to the new targets.
	if g.SetWorkspaces(first, mid) {
		t.Fatal("interrupted focus move restarted animation instead of snapping")
	}
	if g.Animating() {
		t.Fatal("interrupted focus move left animation active")
	}
	if g.WorkspaceDots[0].W != wsActiveWidth || g.WorkspaceDots[1].W != wsInactiveDiameter {
		t.Fatalf("snapped dot widths = %.2f/%.2f, want 14/4", g.WorkspaceDots[0].W, g.WorkspaceDots[1].W)
	}
}

func TestWorkspaceDrawHasNoOuterHalo(t *testing.T) {
	faces := testFaces(t, 1)
	workspaces := []Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
		{ID: 3, Idx: 3, Label: "3"},
		{ID: 4, Idx: 4, Label: "4"},
	}
	w := WorkspacePillWidthFor(len(workspaces), false)
	frame := Frame{
		Mode:       ModeWorkspace,
		Now:        testBase,
		Workspaces: workspaces,
		PillW:      w,
		PillH:      CompactPillHeight,
		PillRadius: CompactPillRadius,
	}
	stride := CompactWidth * 4
	pixels := make([]byte, int(stride*CompactHeight))
	Draw(pixels, CompactWidth, CompactHeight, stride, 1, frame, faces)

	// Sample the pixel 5 px above the pill vertical center directly over the active capsule.
	// With the 6 px active capsule centered vertically, y = centerY - 5 must be pure pill background
	// (no outer halo wash).
	pillX := (CompactWidth - int32(w)) / 2
	// Active workspace is index 1: leftPad(12) + dot0(4) + gap(6) + halfActive(7) = 29
	sampleX := pillX + 29
	centerY := TopMargin + int32(CompactPillHeight)/2
	haloY := centerY - 5
	off := int(haloY)*int(stride) + int(sampleX)*4
	bg := theme.WithSurfaceOpacity(theme.OSDCapsuleBackground)
	if pixels[off] != bg.B || pixels[off+1] != bg.G || pixels[off+2] != bg.R || pixels[off+3] != bg.A {
		t.Fatalf("pixel above active workspace capsule = BGRA(%d,%d,%d,%d), want pure pill background BGRA(%d,%d,%d,%d)",
			pixels[off], pixels[off+1], pixels[off+2], pixels[off+3], bg.B, bg.G, bg.R, bg.A)
	}

	// Center of active capsule itself must be AccentForeground.
	activeOff := int(centerY)*int(stride) + int(sampleX)*4
	fg := theme.AccentForeground
	if pixels[activeOff] != fg.B || pixels[activeOff+1] != fg.G || pixels[activeOff+2] != fg.R {
		t.Fatalf("active capsule center = BGR(%d,%d,%d), want AccentForeground BGR(%d,%d,%d)",
			pixels[activeOff], pixels[activeOff+1], pixels[activeOff+2], fg.B, fg.G, fg.R)
	}
}

func TestExpandedDrawOmitsWorkspaceLabel(t *testing.T) {
	faces := testFaces(t, 1)
	stride := ExpandedWidth * 4
	withoutWS := make([]byte, int(stride*ExpandedHeight))
	withWS := make([]byte, int(stride*ExpandedHeight))

	base := targetFrame(ModeExpanded, testBase)
	base.Media = MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}
	Draw(withoutWS, ExpandedWidth, ExpandedHeight, stride, 1, base, faces)

	populated := base
	populated.Workspaces = []Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
		{ID: 3, Idx: 3, Label: "3"},
	}
	Draw(withWS, ExpandedWidth, ExpandedHeight, stride, 1, populated, faces)

	if !bytes.Equal(withoutWS, withWS) {
		t.Fatal("expanded pill rendered workspace text/pixels; want workspace label omitted")
	}
}

func TestWorkspaceWindowCountsSelectionActiveOnlyAndUrgency(t *testing.T) {
	// Counts 0/1/4/5/6/8/11/12/30 and first/middle/last selected positions.
	for _, count := range []int{0, 1, 4, 5, 6, 8, 11, 12, 30} {
		workspaces := make([]Workspace, count)
		for i := range workspaces {
			workspaces[i] = Workspace{ID: uint64(100 + i*7), Idx: i * 3, Label: string(rune('a' + i%26))}
		}
		if count == 0 {
			window, selected := workspaceWindow(workspaces)
			if len(window) != 0 || selected != -1 {
				t.Fatalf("empty workspace window = %d/%d, want 0/-1", len(window), selected)
			}
			continue
		}
		positions := []int{0, count / 2, count - 1}
		for _, focus := range positions {
			list := append([]Workspace(nil), workspaces...)
			for i := range list {
				list[i].Focused = false
				list[i].Active = false
				list[i].Urgent = false
			}
			list[focus].Focused = true
			list[focus].Active = true
			if focus > 0 {
				// A second Active flag must not render a second capsule.
				list[focus-1].Active = true
			}
			if count > 1 {
				urgent := (focus + 1) % count
				list[urgent].Urgent = true
			}
			window, selected := workspaceWindow(list)
			wantLen := count
			if wantLen > maxCompactWorkspaces {
				wantLen = maxCompactWorkspaces
			}
			if len(window) != wantLen {
				t.Fatalf("count %d focus %d window len = %d, want %d", count, focus, len(window), wantLen)
			}
			wantSelected := focus
			if count > maxCompactWorkspaces {
				start := focus - maxCompactWorkspaces/2
				if start < 0 {
					start = 0
				}
				if maxStart := count - maxCompactWorkspaces; start > maxStart {
					start = maxStart
				}
				wantSelected = focus - start
			}
			if selected != wantSelected {
				t.Fatalf("count %d focus %d selected slot = %d, want %d", count, focus, selected, wantSelected)
			}
			if window[selected].ID != list[focus].ID {
				t.Fatalf("count %d focus %d selected ID = %d, want %d", count, focus, window[selected].ID, list[focus].ID)
			}
			// Nonconsecutive IDs and order are preserved and only the selected
			// slot renders as the active capsule.
			activeCapsules := 0
			for i, ws := range window {
				dot := workspaceDotTargetFor(ws, i == selected)
				if i == selected {
					if dot.W != wsActiveWidth || dot.H != wsActiveHeight {
						t.Fatalf("count %d focus %d selected dot = %+v, want active capsule", count, focus, dot)
					}
					if dot.Color != theme.AccentForeground {
						t.Fatalf("count %d focus %d active colour = %+v", count, focus, dot.Color)
					}
					activeCapsules++
				} else if dot.W != wsInactiveDiameter || dot.H != wsInactiveDiameter {
					t.Fatalf("count %d focus %d nonselected dot %d = %+v, want inactive", count, focus, i, dot)
				}
			}
			if activeCapsules != 1 {
				t.Fatalf("count %d focus %d active capsules = %d, want 1", count, focus, activeCapsules)
			}
			// Urgency stays visible on a nonselected dot.
			if count > 1 {
				urgentIndex := (focus + 1) % count
				foundUrgent := false
				for i, ws := range window {
					if ws.ID == list[urgentIndex].ID {
						if ws.Urgent != true {
							t.Fatalf("urgent workspace lost flag in window for count %d", count)
						}
						dot := workspaceDotTargetFor(ws, i == selected)
						if i != selected && dot.Color != theme.WorkspaceUrgentForeground {
							t.Fatalf("urgent nonselected dot colour = %+v", dot.Color)
						}
						foundUrgent = true
					}
				}
				if !foundUrgent && count <= maxCompactWorkspaces {
					t.Fatal("urgent workspace missing from small window")
				}
			}
			// Hidden snap uses the same selected window without animating.
			g := NewGeometry()
			g.SetWorkspacesAnimated(list, false, testBase)
			if g.WorkspaceDotCount != wantLen || g.WorkspaceSelected != selected {
				t.Fatalf("snapped geometry count/selected = %d/%d, want %d/%d", g.WorkspaceDotCount, g.WorkspaceSelected, wantLen, selected)
			}
			if g.Animating() {
				t.Fatal("hidden snap left animation active")
			}
			active := 0
			wantActiveW := wsActiveWidth
			if count > maxCompactWorkspaces {
				wantActiveW = wsOverflowActiveW
			}
			for i := 0; i < g.WorkspaceDotCount; i++ {
				if g.WorkspaceDots[i].W == wantActiveW {
					active++
				}
			}
			if count > 0 && active != 1 {
				t.Fatalf("count %d focus %d snapped active capsules = %d, want 1", count, focus, active)
			}
		}
	}

	// Active-only snapshot (no Focused flag) selects the first Active entry.
	activeOnly := []Workspace{
		{ID: 11, Label: "1"},
		{ID: 22, Label: "2", Active: true},
		{ID: 33, Label: "3", Active: true},
	}
	window, selected := workspaceWindow(activeOnly)
	if selected != 1 || window[selected].ID != 22 {
		t.Fatalf("active-only selection = slot %d ID %d, want 1/22", selected, window[selected].ID)
	}
	state := NewState()
	state.Tick(testBase)
	state.SetWorkspaces(activeOnly, testBase)
	if state.focusedWorkspaceID != 22 {
		t.Fatalf("active-only baseline ID = %d, want 22", state.focusedWorkspaceID)
	}
	state.SetWorkspaces([]Workspace{
		{ID: 11, Label: "1"},
		{ID: 22, Label: "2"},
		{ID: 33, Label: "3", Active: true},
	}, testBase.Add(time.Second))
	if state.Mode != ModeWorkspace {
		t.Fatalf("active-only focus change mode = %v, want workspace pulse", state.Mode)
	}
}

func TestWorkspaceSameSnapshotDoesNotRebaseAnimation(t *testing.T) {
	g := NewGeometry()
	first := []Workspace{
		{ID: 1, Label: "1", Focused: true, Active: true},
		{ID: 2, Label: "2"},
		{ID: 3, Label: "3"},
		{ID: 4, Label: "4"},
	}
	second := []Workspace{
		{ID: 1, Label: "1", Active: true},
		{ID: 2, Label: "2", Focused: true},
		{ID: 3, Label: "3"},
		{ID: 4, Label: "4"},
	}
	g.SetWorkspaces(first, testBase)
	start := testBase.Add(10 * time.Millisecond)
	if !g.SetWorkspaces(second, start) {
		t.Fatal("focus change did not start workspace animation")
	}
	mid := start.Add(WorkspaceMorphDuration / 2)
	dotBefore := g.WorkspaceDots
	_ = dotBefore
	g.StepAt(mid)
	midWidth := g.WorkspaceDots[0].W
	if g.SetWorkspaces(second, mid) {
		t.Fatal("unchanged snapshot restarted workspace animation")
	}
	if g.wsStarted != start {
		t.Fatalf("unchanged snapshot rebased wsStarted from %v to %v", start, g.wsStarted)
	}
	if math.Abs(g.WorkspaceDots[0].W-midWidth) > 1e-9 {
		t.Fatalf("unchanged snapshot changed dot width %.3f -> %.3f", midWidth, g.WorkspaceDots[0].W)
	}
	if g.StepAt(start.Add(WorkspaceMorphDuration)) {
		t.Fatal("unchanged snapshot prevented animation settling at original deadline")
	}
	if g.WorkspaceDots[0].W != wsInactiveDiameter || g.WorkspaceDots[1].W != wsActiveWidth {
		t.Fatalf("settled dots = %.2f/%.2f, want 4/14", g.WorkspaceDots[0].W, g.WorkspaceDots[1].W)
	}
}

func TestWorkspaceRawDrawFallbackParityAndNarrowMorphTrim(t *testing.T) {
	faces := testFaces(t, 1)
	workspaces := make([]Workspace, 30)
	for i := range workspaces {
		workspaces[i] = Workspace{ID: uint64(1000 + i*13), Label: string(rune('A' + i%26))}
	}
	focus := 20
	workspaces[focus].Focused = true
	workspaces[focus].Active = true
	workspaces[focus-3].Active = true

	g := NewGeometry()
	g.SetWorkspacesAnimated(workspaces, false, testBase)
	if g.WorkspaceDotCount != maxCompactWorkspaces || g.WorkspaceSelected != 5 {
		t.Fatalf("30-workspace window = count %d selected %d, want 11/5", g.WorkspaceDotCount, g.WorkspaceSelected)
	}
	width, height := CompactWidth, CompactHeight
	stride := width * 4
	pillW := WorkspacePillWidthFor(len(workspaces), false)
	if pillW != 138 {
		t.Fatalf("30-workspace pill width = %.0f, want 138", pillW)
	}
	frameAnimated := Frame{
		Mode:              ModeWorkspace,
		Now:               testBase,
		Workspaces:        workspaces,
		WorkspaceDots:     g.WorkspaceDots,
		WorkspaceDotCount: g.WorkspaceDotCount,
		WorkspaceSelected: g.WorkspaceSelected,
		PillW:             pillW,
		PillH:             CompactPillHeight,
		PillRadius:        CompactPillRadius,
	}
	frameRaw := frameAnimated
	frameRaw.WorkspaceDotCount = 0
	frameRaw.WorkspaceSelected = 0
	pixelsAnimated := make([]byte, int(stride*height))
	pixelsRaw := make([]byte, int(stride*height))
	Draw(pixelsAnimated, width, height, stride, 1, frameAnimated, faces)
	Draw(pixelsRaw, width, height, stride, 1, frameRaw, faces)
	if !bytes.Equal(pixelsAnimated, pixelsRaw) {
		t.Fatal("raw workspace fallback differed from animated window draw")
	}

	// Narrow intermediate frame: trim the farther endpoint from the selected
	// slot, recenter what fits, and keep the selected capsule clear of the
	// recording dot.
	narrow := Frame{
		Mode:                ModeWorkspace,
		Now:                 testBase,
		Recording:           true,
		RecordingPID:        7,
		RecordingStartTicks: 8,
		Workspaces: []Workspace{
			{ID: 1, Label: "1"},
			{ID: 2, Label: "2"},
			{ID: 3, Label: "3"},
			{ID: 4, Label: "4"},
			{ID: 5, Label: "5"},
			{ID: 6, Label: "6", Focused: true, Active: true},
			{ID: 7, Label: "7"},
			{ID: 8, Label: "8"},
			{ID: 9, Label: "9"},
			{ID: 10, Label: "10"},
			{ID: 11, Label: "11"},
		},
		PillW:      100,
		PillH:      CompactPillHeight,
		PillRadius: CompactPillRadius,
	}
	hits := Draw(pixelsRaw, width, height, stride, 1, narrow, faces)
	// pillX = (320-100)/2 = 110, workspace row width 90, interior 66.
	// Physical capacity trims the farther endpoint on ties, leaving slots
	// 2..7 (total 64), recentered start x = 123: selected slot 5 capsule spans
	// x=153..167, centre 160.
	off := 20*stride + 160*4
	accent := theme.AccentForeground
	if pixelsRaw[off] != accent.B || pixelsRaw[off+1] != accent.G || pixelsRaw[off+2] != accent.R {
		t.Fatalf("selected capsule pixel at narrow morph = BGRA %v, want accent %v", pixelsRaw[off:off+4], accent)
	}
	centerX := hits.Pill.X + hits.Pill.Width - theme.IslandCompactRecordingInset
	centerY := hits.Pill.Y + hits.Pill.Height/2
	if hits.TargetAt(centerX, centerY) != HitRecording {
		t.Fatalf("narrow morph recording dot hit = %v", hits.TargetAt(centerX, centerY))
	}
	dotOff := int(centerY)*int(stride) + int(centerX)*4
	dot := theme.RecordingDot
	if pixelsRaw[dotOff] != dot.B || pixelsRaw[dotOff+1] != dot.G || pixelsRaw[dotOff+2] != dot.R {
		t.Fatalf("narrow morph recording dot pixel = %v, want red", pixelsRaw[dotOff:dotOff+4])
	}
}
