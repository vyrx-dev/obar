package island

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseStyle(t *testing.T) {
	cases := map[string]Style{
		"":         StyleFloating,
		"floating": StyleFloating,
		"pill":     StyleFloating,
		"notch":    StyleNotch,
		"attached": StyleNotch,
		"NOTCH":    StyleNotch,
	}
	for input, want := range cases {
		got, err := ParseStyle(input)
		if err != nil {
			t.Fatalf("ParseStyle(%q) error = %v", input, err)
		}
		if got != want {
			t.Fatalf("ParseStyle(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := ParseStyle("unknown"); err == nil {
		t.Fatal("ParseStyle(\"unknown\") succeeded, want error")
	}
}

func TestLoadConfigTOMLAndComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
# User comment explaining their setup
[island]
style = "notch"           # attached to top edge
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
	if cfg.Style != StyleNotch || cfg.SurfaceOpacity != SurfaceOpacityDimmed || cfg.Output != "eDP-1" || cfg.MediaPlayer != "spotify" {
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

func TestNotchGeometryMorphAndDraw(t *testing.T) {
	g := NewGeometryWithStyle(StyleNotch)
	g.SetMode(ModeClock, testBase)
	if g.EarRadius != CompactNotchEarRadius || g.H != CompactNotchHeight {
		t.Fatalf("initial notch geom = %+v", g)
	}
	// Attached notch sits flush at y=0.
	rect := g.PillRect(CompactWidth, CompactHeight, 1)
	if rect.Y != 0 {
		t.Fatalf("notch PillRect.Y = %d, want 0", rect.Y)
	}
	// Morphing to Expanded interpolates EarRadius smoothly.
	g.SetMode(ModeExpanded, testBase)
	g.StepAt(testBase.Add(MorphDuration / 2))
	if g.EarRadius <= CompactNotchEarRadius || g.EarRadius >= ExpandedNotchEarRadius {
		t.Fatalf("mid-morph EarRadius = %v, want between %v and %v", g.EarRadius, CompactNotchEarRadius, ExpandedNotchEarRadius)
	}
	g.StepAt(testBase.Add(MorphDuration + time.Millisecond))
	if g.EarRadius != ExpandedNotchEarRadius {
		t.Fatalf("settled EarRadius = %v, want %v", g.EarRadius, ExpandedNotchEarRadius)
	}

	// Blur rects extend into the top concave ears on row 0.
	blur := g.BlurRects(ExpandedWidth, ExpandedHeight, 1)
	if len(blur) == 0 {
		t.Fatal("expected notch blur rects")
	}
	expBody := g.PillRect(ExpandedWidth, ExpandedHeight, 1)
	if blur[0].Y != 0 || blur[0].X >= expBody.X || blur[0].Width <= expBody.Width {
		t.Fatalf("top notch blur rect = %+v, want wider than body %+v", blur[0], expBody)
	}

	// Draw produces pixels at y=0 inside the ears and stays transparent outside the cutout.
	pixels, width, height, stride := benchBuffer(1, ModeClock)
	frame := Frame{
		Style:      StyleNotch,
		Mode:       ModeClock,
		Now:        testBase,
		PillW:      ClockPillWidth,
		PillH:      CompactNotchHeight,
		PillRadius: CompactNotchBottomRadius,
		EarRadius:  CompactNotchEarRadius,
	}
	Draw(pixels, width, height, stride, 1, frame, nil)
	bodyX := (CompactWidth - int32(ClockPillWidth)) / 2
	// Pixel in left ear near top edge is non-transparent.
	earAlpha := pixels[0*int(stride)+int(bodyX-2)*4+3]
	if earAlpha == 0 {
		t.Fatal("expected painted pixel inside top-left concave ear")
	}
	// Pixel inside concave cutout below the ear arc stays transparent.
	cutoutAlpha := pixels[int(CompactNotchEarRadius-1)*int(stride)+int(bodyX-int32(CompactNotchEarRadius))*4+3]
	if cutoutAlpha != 0 {
		t.Fatalf("concave cutout alpha = %d, want 0", cutoutAlpha)
	}
}
