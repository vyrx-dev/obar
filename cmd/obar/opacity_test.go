package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestOpacityClickCandidateRejectsModulesAndOtherButtons(t *testing.T) {
	cases := []struct {
		name        string
		button      uint32
		target      clickTarget
		dragAllowed bool
		want        bool
	}{
		{"empty left", wl.BtnLeft, targetElsewhere, true, true},
		{"module", wl.BtnLeft, targetVolume, true, false},
		{"workspace", wl.BtnLeft, targetWorkspaces, true, false},
		{"tray", wl.BtnLeft, targetTray, true, false},
		{"media", wl.BtnLeft, targetMedia, true, false},
		{"clock", wl.BtnLeft, targetClock, true, false},
		{"right", wl.BtnRight, targetElsewhere, true, false},
		{"middle", wl.BtnMiddle, targetElsewhere, true, false},
		{"not empty", wl.BtnLeft, targetElsewhere, false, false},
	}
	for _, test := range cases {
		if got := opacityClickCandidate(test.button, test.target, test.dragAllowed); got != test.want {
			t.Fatalf("%s: candidate = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestToggleSurfaceOpacityFlipsAndWritesNoSettings(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	path := filepath.Join(configDir, "obar", "layout.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"modules":[],"settings":{"mediaPlayer":"spotify","textModules":["cpu"]}}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	toggleSurfaceOpacity(nil, nil, nil)
	if got := theme.SurfaceOpacity.Load(); got != uint32(theme.SurfaceOpacityDimmed) {
		t.Fatalf("first toggle = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
	toggleSurfaceOpacity(nil, nil, nil)
	if got := theme.SurfaceOpacity.Load(); got != uint32(theme.SurfaceOpacityOpaque) {
		t.Fatalf("second toggle = %d, want %d", got, theme.SurfaceOpacityOpaque)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Fatalf("layout.json changed:\n got %s\nwant %s", after, original)
	}
}
