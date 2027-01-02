package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

func recordingBarSaves(t *testing.T) (*saveSequencer[barStateValue], <-chan barStateValue) {
	t.Helper()
	writes := make(chan barStateValue, 8)
	saves := newSaveSequencer(func(state barStateValue) error {
		writes <- state
		return nil
	}, func(err error) {
		t.Errorf("bar state save = %v", err)
	})
	return saves, writes
}

func waitBarWrite(t *testing.T, writes <-chan barStateValue) barStateValue {
	t.Helper()
	select {
	case state := <-writes:
		return state
	case <-time.After(time.Second):
		t.Fatal("no bar state write")
		return barStateValue{}
	}
}

func expectNoBarWrite(t *testing.T, writes <-chan barStateValue) {
	t.Helper()
	select {
	case state := <-writes:
		t.Fatalf("unexpected bar state write: %+v", state)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestInitialBarStateUsesStoredValues(t *testing.T) {
	values := settings.Values{
		BarPosition:    settings.BarPositionTop,
		TrayMode:       settings.TrayModeDrawer,
		SurfaceOpacity: settings.SurfaceOpacityDimmed,
		MediaCompact:   true,
	}
	state, effective, _ := initialBarState(values, false, theme.BarBottom, false, "")
	if state.Position != theme.BarTop || !state.Drawer || state.Opacity != settings.SurfaceOpacityDimmed || !state.Compact || state.Style != settings.WorkspaceStylePills {
		t.Fatalf("state = %+v, want top + drawer + dim + compact + pills", state)
	}
	if effective != theme.BarTop {
		t.Fatalf("effective edge = %v, want top", effective)
	}
}

func TestInitialBarStateDefaultsForAbsentOrInvalidValues(t *testing.T) {
	for name, values := range map[string]settings.Values{
		"absent":  {},
		"invalid": {BarPosition: "middle", TrayMode: "wide", SurfaceOpacity: "hazy"},
	} {
		t.Run(name, func(t *testing.T) {
			state, effective, _ := initialBarState(values, false, theme.BarBottom, false, "")
			if state.Position != theme.BarBottom || !state.Drawer {
				t.Fatalf("state = %+v, want bottom + drawer", state)
			}
			if effective != theme.BarBottom {
				t.Fatalf("effective edge = %v, want bottom", effective)
			}
			if state.Opacity != settings.SurfaceOpacityDimmed || state.Compact || state.Style != settings.WorkspaceStylePills {
				t.Fatalf("state = %+v, want dim + full media label + pills", state)
			}
		})
	}
}

// An explicit -position flag overrides the stored edge for one session and must
// not write anything back.
func TestExplicitPositionFlagOverridesStoredValueWithoutWriting(t *testing.T) {
	values := settings.Values{
		BarPosition:    settings.BarPositionTop,
		TrayMode:       settings.TrayModeDrawer,
		SurfaceOpacity: settings.SurfaceOpacityDimmed,
		MediaCompact:   true,
	}
	state, effective, _ := initialBarState(values, true, theme.BarBottom, false, "")
	if effective != theme.BarBottom {
		t.Fatalf("effective edge = %v, want the flag's bottom", effective)
	}
	if state.Position != theme.BarTop {
		t.Fatalf("persisted edge = %v, want the stored top, not the flag", state.Position)
	}
	if !state.Drawer || state.Opacity != settings.SurfaceOpacityDimmed || !state.Compact {
		t.Fatalf("state = %+v, want the stored tray, opacity and label", state)
	}
	if values.BarPosition != settings.BarPositionTop || values.TrayMode != settings.TrayModeDrawer || values.SurfaceOpacity != settings.SurfaceOpacityDimmed || !values.MediaCompact {
		t.Fatalf("initial state changed the loaded values: %+v", values)
	}
}

// A later opacity or media toggle after an explicit -position must write the
// stored edge, not the flag's edge.
func TestExplicitPositionFlagSurvivesALaterToggle(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	values := settings.Values{BarPosition: settings.BarPositionTop}
	state, _, _ := initialBarState(values, true, theme.BarBottom, false, "")
	if !settleSurfaceOpacity(&state, settings.SurfaceOpacityOpaque, saves) {
		t.Fatal("opacity toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.Position != theme.BarTop {
		t.Fatalf("written edge = %v, want the stored top, not the flag", written.Position)
	}
}

func TestCorruptFileKeepsTheDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := settings.Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{ not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	values, err := settings.Load()
	if err == nil {
		t.Fatal("Load() accepted a corrupt file")
	}
	state, effective, _ := initialBarState(values, false, theme.BarBottom, false, "")
	if state.Position != theme.BarBottom || !state.Drawer || state.Opacity != settings.SurfaceOpacityDimmed || state.Compact || state.Style != settings.WorkspaceStylePills {
		t.Fatalf("state = %+v, want the shipped defaults", state)
	}
	if effective != theme.BarBottom {
		t.Fatalf("effective edge = %v, want bottom", effective)
	}
}

func TestSettledDragWritesTheEdgeOnce(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarBottom}
	if !settleBarEdge(&state, theme.BarTop, saves) {
		t.Fatal("a changed edge was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.Position != theme.BarTop || written.Drawer {
		t.Fatalf("written state = %+v, want top + normal", written)
	}
	if settleBarEdge(&state, theme.BarTop, saves) {
		t.Fatal("a same-edge drop settled again")
	}
	expectNoBarWrite(t, writes)
}

func TestCancelledDragWritesNothing(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarTop}
	if settleBarEdge(&state, theme.BarTop, saves) {
		t.Fatal("a cancelled drag wrote the same edge")
	}
	expectNoBarWrite(t, writes)
}

func TestTrayToggleWritesOnce(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarBottom, Opacity: settings.SurfaceOpacityOpaque}
	if !settleTrayMode(&state, true, saves) {
		t.Fatal("a tray toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if !written.Drawer || written.Position != theme.BarBottom {
		t.Fatalf("written state = %+v, want bottom + drawer", written)
	}
	if settleTrayMode(&state, true, saves) {
		t.Fatal("the same tray mode settled again")
	}
	expectNoBarWrite(t, writes)
}

func TestOpacityToggleWritesOnce(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarBottom, Opacity: settings.SurfaceOpacityOpaque}
	if !settleSurfaceOpacity(&state, settings.SurfaceOpacityDimmed, saves) {
		t.Fatal("an opacity toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.surfaceOpacityName() != settings.SurfaceOpacityDimmed {
		t.Fatalf("written opacity = %q, want dim", written.surfaceOpacityName())
	}
	if settleSurfaceOpacity(&state, settings.SurfaceOpacityDimmed, saves) {
		t.Fatal("the same opacity settled again")
	}
	expectNoBarWrite(t, writes)
}

func TestMediaCompactToggleWritesOnce(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarBottom, Opacity: settings.SurfaceOpacityOpaque}
	if !settleMediaCompact(&state, true, saves) {
		t.Fatal("a media label toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if !written.Compact {
		t.Fatalf("written state = %+v, want compact", written)
	}
	if settleMediaCompact(&state, true, saves) {
		t.Fatal("the same media label settled again")
	}
	expectNoBarWrite(t, writes)
}

func TestBarStateRestartRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := settings.SaveViewState(settings.BarPositionTop, settings.TrayModeDrawer, settings.SurfaceOpacityDimmed, true); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	state, effective, _ := initialBarState(values, false, theme.BarBottom, false, "")
	if state.Position != theme.BarTop || effective != theme.BarTop || !state.Drawer || state.Opacity != settings.SurfaceOpacityDimmed || !state.Compact {
		t.Fatalf("restart state = %+v effective=%v, want top + drawer + dim + compact", state, effective)
	}

	if err := settings.SaveViewState(settings.BarPositionBottom, settings.TrayModeNormal, settings.SurfaceOpacityOpaque, false); err != nil {
		t.Fatalf("SaveViewState() = %v", err)
	}
	values, err = settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	state, effective, _ = initialBarState(values, false, theme.BarTop, false, "")
	if state.Position != theme.BarBottom || effective != theme.BarBottom || state.Drawer || state.Opacity != settings.SurfaceOpacityOpaque || state.Compact {
		t.Fatalf("restart state = %+v effective=%v, want bottom + normal + opaque + full media", state, effective)
	}
}

func TestOverlayPositionParsing(t *testing.T) {
	tests := []struct {
		raw  string
		want theme.OverlayPosition
	}{
		{"", theme.OverlayAuto},
		{settings.OverlayPositionAuto, theme.OverlayAuto},
		{settings.OverlayPositionTop, theme.OverlayTop},
		{settings.OverlayPositionBottom, theme.OverlayBottom},
		{"middle", theme.OverlayAuto},
	}
	for _, test := range tests {
		if got := overlayPosition(test.raw); got != test.want {
			t.Fatalf("overlayPosition(%q) = %v, want %v", test.raw, got, test.want)
		}
	}
}
