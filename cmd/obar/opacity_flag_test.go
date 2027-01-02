package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestParseOpacityFlag(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"", ""},
		{"  ", ""},
		{"opaque", settings.SurfaceOpacityOpaque},
		{"OPAQUE", settings.SurfaceOpacityOpaque},
		{" dim ", settings.SurfaceOpacityDimmed},
		{"Dim", settings.SurfaceOpacityDimmed},
	} {
		got, err := parseOpacityFlag(tc.raw)
		if err != nil {
			t.Errorf("parseOpacityFlag(%q) error = %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseOpacityFlag(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, raw := range []string{"hazy", "transparent", "dark", "opaqueish"} {
		if _, err := parseOpacityFlag(raw); err == nil {
			t.Errorf("parseOpacityFlag(%q) accepted an invalid value", raw)
		} else if want := `invalid -opacity "` + raw + `" (want "opaque" or "dim")`; err.Error() != want {
			t.Errorf("parseOpacityFlag(%q) error = %q, want %q", raw, err, want)
		}
	}
}

func TestInitialBarStateOpacityFlagOverridesStoredValueForSession(t *testing.T) {
	values := settings.Values{SurfaceOpacity: settings.SurfaceOpacityOpaque}
	state, _, effective := initialBarState(values, false, theme.BarBottom, true, settings.SurfaceOpacityDimmed)
	if effective != settings.SurfaceOpacityDimmed {
		t.Fatalf("effective opacity = %q, want dim", effective)
	}
	if state.Opacity != settings.SurfaceOpacityOpaque {
		t.Fatalf("persisted opacity = %q, want stored opaque", state.Opacity)
	}
	if values.SurfaceOpacity != settings.SurfaceOpacityOpaque {
		t.Fatalf("initial state changed the loaded values: %+v", values)
	}

	values = settings.Values{SurfaceOpacity: settings.SurfaceOpacityDimmed}
	state, _, effective = initialBarState(values, false, theme.BarBottom, true, settings.SurfaceOpacityOpaque)
	if effective != settings.SurfaceOpacityOpaque {
		t.Fatalf("effective opacity = %q, want opaque", effective)
	}
	if state.Opacity != settings.SurfaceOpacityDimmed {
		t.Fatalf("persisted opacity = %q, want stored dim", state.Opacity)
	}

	state, _, effective = initialBarState(values, false, theme.BarBottom, false, "")
	if effective != settings.SurfaceOpacityDimmed || state.Opacity != settings.SurfaceOpacityDimmed {
		t.Fatalf("no flag: effective=%q persisted=%q, want stored dim", effective, state.Opacity)
	}

	empty := settings.Values{}
	state, _, effective = initialBarState(empty, false, theme.BarBottom, false, "")
	if effective != settings.SurfaceOpacityDimmed || state.Opacity != settings.SurfaceOpacityDimmed {
		t.Fatalf("missing opacity: effective=%q persisted=%q, want dim", effective, state.Opacity)
	}
	state, _, effective = initialBarState(empty, false, theme.BarBottom, true, settings.SurfaceOpacityOpaque)
	if effective != settings.SurfaceOpacityOpaque || state.Opacity != settings.SurfaceOpacityDimmed {
		t.Fatalf("opaque flag over missing opacity: effective=%q persisted=%q, want opaque on screen and dim stored", effective, state.Opacity)
	}
	state, _, effective = initialBarState(empty, false, theme.BarBottom, true, settings.SurfaceOpacityDimmed)
	if effective != settings.SurfaceOpacityDimmed || state.Opacity != settings.SurfaceOpacityDimmed {
		t.Fatalf("dim flag over missing opacity: effective=%q persisted=%q, want dim", effective, state.Opacity)
	}
}

func TestOpacitySessionOverrideStillPersistsLaterToggle(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	values := settings.Values{SurfaceOpacity: settings.SurfaceOpacityOpaque}
	state, _, effective := initialBarState(values, false, theme.BarBottom, true, settings.SurfaceOpacityDimmed)
	if effective != settings.SurfaceOpacityDimmed {
		t.Fatalf("effective opacity = %q, want dim", effective)
	}

	// The first toggle returns to the stored opaque setting; nothing is written
	// because the file already holds that value.
	if settleSurfaceOpacity(&state, settings.SurfaceOpacityOpaque, saves) {
		t.Fatal("toggling back to the stored opacity wrote unexpectedly")
	}
	expectNoBarWrite(t, writes)

	// A second toggle moves away from the stored value and persists normally.
	if !settleSurfaceOpacity(&state, settings.SurfaceOpacityDimmed, saves) {
		t.Fatal("a changed opacity toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.surfaceOpacityName() != settings.SurfaceOpacityDimmed {
		t.Fatalf("written opacity = %q, want dim", written.surfaceOpacityName())
	}
}

func TestOpacityConflict(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		menu, bar, wall, notify, osd, setup bool
		want                                string
	}{
		{name: "none"},
		{name: "menu", menu: true, want: "cannot combine --opacity and --menu"},
		{name: "bar", bar: true, want: "cannot combine --opacity and --bar"},
		{name: "wall", wall: true, want: "cannot combine --opacity and --wall"},
		{name: "notify", notify: true, want: "cannot combine --opacity and --notify"},
		{name: "osd", osd: true, want: "cannot combine --opacity and --osd"},
		{name: "setup", setup: true, want: "cannot combine --opacity and --setup"},
	} {
		if got := opacityConflict(true, tc.menu, tc.bar, tc.wall, tc.notify, tc.osd, tc.setup); got != tc.want {
			t.Errorf("%s: opacityConflict = %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name                                string
		menu, bar, wall, notify, osd, setup bool
	}{
		{name: "menu", menu: true},
		{name: "bar", bar: true},
		{name: "wall", wall: true},
		{name: "notify", notify: true},
		{name: "osd", osd: true},
		{name: "setup", setup: true},
	} {
		if got := opacityConflict(false, tc.menu, tc.bar, tc.wall, tc.notify, tc.osd, tc.setup); got != "" {
			t.Errorf("%s without -opacity: opacityConflict = %q, want no conflict", tc.name, got)
		}
	}
}
