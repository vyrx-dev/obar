package island

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig error = %v", err)
	}
	if cfg.SurfaceOpacity != SurfaceOpacityDimmed || cfg.Output != "eDP-1" || cfg.MediaPlayer != "spotify" {
		t.Fatalf("unexpected config = %+v", cfg)
	}

	// Missing default path returns defaults without error.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "nonexistent"))
	def, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig default missing error = %v", err)
	}
	if def != DefaultConfig() {
		t.Fatalf("missing default config = %+v, want %+v", def, DefaultConfig())
	}

	// Missing explicit path returns an error.
	if _, err := LoadConfig(filepath.Join(dir, "missing.toml")); err == nil {
		t.Fatal("LoadConfig explicit missing succeeded, want error")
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
	if !strings.Contains(string(raw), "[island]") || !strings.Contains(string(raw), "#") {
		t.Fatalf("seeded config missing expected sections/comments:\n%s", string(raw))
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
		{1, false, 58},
		{2, false, 58},
		{3, false, 58},
		{4, false, 68},
		{5, false, 78},
		{8, false, 78}, // clamped to 5
		{4, true, 86},
	}
	for _, tc := range cases {
		if got := WorkspacePillWidthFor(tc.count, tc.recording); got != tc.want {
			t.Fatalf("WorkspacePillWidthFor(%d, %v) = %.1f, want %.1f", tc.count, tc.recording, got, tc.want)
		}
	}

	g := NewGeometry()
	g.SetTarget(ModeClock, 4, false, testBase)
	if g.W != 76 || g.H != 28 {
		t.Fatalf("resting clock pill = %.1fx%.1f, want 76x28", g.W, g.H)
	}
	g.SetTarget(ModeClock, 4, true, testBase)
	g.StepAt(testBase.Add(MorphDuration))
	if g.W != 94 {
		t.Fatalf("recording clock pill width = %.1f, want 94", g.W)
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
