package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/wl"
)

type fakeMediaCompactBar struct {
	compact     bool
	sets        int
	invalidates int
}

func (f *fakeMediaCompactBar) SetMediaCompact(compact bool) {
	f.compact = compact
	f.sets++
}

func (f *fakeMediaCompactBar) Invalidate() { f.invalidates++ }

func resetMediaCompact(t *testing.T) {
	t.Helper()
	mediaCompact = false
	t.Cleanup(func() { mediaCompact = false })
}

func TestMediaPressActionsKeepLeftRightAndRouteMiddle(t *testing.T) {
	tests := []struct {
		name   string
		button uint32
		want   mediaPressAction
	}{
		{"left opens the card", wl.BtnLeft, mediaPressCard},
		{"right runs playpause", wl.BtnRight, mediaPressPlayPause},
		{"middle toggles the label", wl.BtnMiddle, mediaPressToggleLabel},
		{"an unbound button is inert", 0, mediaPressNone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mediaPressActionFor(test.button); got != test.want {
				t.Fatalf("mediaPressActionFor(%#x) = %v, want %v", test.button, got, test.want)
			}
		})
	}

	if action := mediaPressActionFor(wl.BtnMiddle); action == mediaPressCard || action == mediaPressPlayPause {
		t.Fatalf("a middle press did something else: %v", action)
	}
}

func TestMediaMiddlePressTogglesEveryOutputOnce(t *testing.T) {
	resetMediaCompact(t)
	first, second := &fakeMediaCompactBar{}, &fakeMediaCompactBar{}
	bars := []*fakeMediaCompactBar{first, second}
	applyMediaCompactMode([]mediaCompactBar{first, second}, toggleMediaCompact())
	for _, bar := range bars {
		if !bar.compact || bar.sets != 1 || bar.invalidates != 1 {
			t.Fatalf("first toggle = %+v, want compact with one store and one repaint", bar)
		}
	}

	applyMediaCompactMode([]mediaCompactBar{first, second}, toggleMediaCompact())
	for _, bar := range bars {
		if bar.compact || bar.sets != 2 || bar.invalidates != 2 {
			t.Fatalf("second toggle = %+v, want normal with one more store and repaint", bar)
		}
	}
}

func TestMediaCompactNeverWritesTheLayout(t *testing.T) {
	resetMediaCompact(t)
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)

	applyMediaCompactMode([]mediaCompactBar{&fakeMediaCompactBar{}}, toggleMediaCompact())

	path := filepath.Join(directory, "obar", "config.toml")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the session-only toggle wrote %s: %v", path, err)
	}
}
