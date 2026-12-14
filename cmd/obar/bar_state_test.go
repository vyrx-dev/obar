package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

func recordingBarSaves(t *testing.T) (*barStateSaveSequencer, <-chan barStateValue) {
	t.Helper()
	writes := make(chan barStateValue, 8)
	saves := newBarStateSaveSequencer(func(state barStateValue) error {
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
	state, effective := initialBarState(values, false, theme.BarBottom)
	if state.Position != theme.BarTop || !state.Drawer || state.Opacity != settings.SurfaceOpacityDimmed || !state.Compact {
		t.Fatalf("state = %+v, want top + drawer + dim + compact", state)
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
			state, effective := initialBarState(values, false, theme.BarBottom)
			if state.Position != theme.BarBottom || state.Drawer {
				t.Fatalf("state = %+v, want bottom + normal", state)
			}
			if effective != theme.BarBottom {
				t.Fatalf("effective edge = %v, want bottom", effective)
			}
			if state.Opacity != settings.SurfaceOpacityOpaque || state.Compact {
				t.Fatalf("state = %+v, want opaque + full media label", state)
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
	state, effective := initialBarState(values, true, theme.BarBottom)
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
	state, _ := initialBarState(values, true, theme.BarBottom)
	if !settleSurfaceOpacity(&state, settings.SurfaceOpacityDimmed, saves) {
		t.Fatal("opacity toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.Position != theme.BarTop {
		t.Fatalf("written edge = %v, want the stored top, not the flag", written.Position)
	}
}

func TestInitialBarStateLoadsAllFourPersistedEdges(t *testing.T) {
	for _, tc := range []struct {
		name      string
		persisted string
		want      theme.BarPosition
	}{
		{name: "absent", persisted: "", want: theme.BarBottom},
		{name: "bottom", persisted: settings.BarPositionBottom, want: theme.BarBottom},
		{name: "top", persisted: settings.BarPositionTop, want: theme.BarTop},
		{name: "left", persisted: settings.BarPositionLeft, want: theme.BarLeft},
		{name: "right", persisted: settings.BarPositionRight, want: theme.BarRight},
		{name: "unknown", persisted: "middle", want: theme.BarBottom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, effective := initialBarState(settings.Values{BarPosition: tc.persisted}, false, theme.BarTop)
			if state.Position != tc.want || effective != tc.want {
				t.Fatalf("state = %v effective = %v, want %v for %q", state.Position, effective, tc.want, tc.persisted)
			}
		})
	}
}

// A side edge persisted earlier survives an explicit -position flag: the flag
// wins on screen for this session, the stored edge stays for later saves.
func TestPositionFlagOverridesPersistedSideEdgeWithoutWriting(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	values := settings.Values{BarPosition: settings.BarPositionLeft}
	state, effective := initialBarState(values, true, theme.BarRight)
	if state.Position != theme.BarLeft {
		t.Fatalf("persisted edge = %v, want the stored left", state.Position)
	}
	if effective != theme.BarRight {
		t.Fatalf("effective edge = %v, want the flag's right", effective)
	}
	if !settleSurfaceOpacity(&state, settings.SurfaceOpacityDimmed, saves) {
		t.Fatal("opacity toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.Position != theme.BarLeft || written.positionName() != settings.BarPositionLeft {
		t.Fatalf("written edge = %v (%q), want the stored left", written.Position, written.positionName())
	}
}

// An unrelated toggle after a right edge was loaded must serialize "right", so
// the next restart is not silently downgraded to the bottom edge.
func TestUnrelatedTogglePreservesSideEdges(t *testing.T) {
	for _, tc := range []struct {
		edge theme.BarPosition
		name string
	}{
		{theme.BarLeft, settings.BarPositionLeft},
		{theme.BarRight, settings.BarPositionRight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saves, writes := recordingBarSaves(t)
			state := barStateValue{Position: tc.edge, Opacity: settings.SurfaceOpacityOpaque}
			if state.positionName() != tc.name {
				t.Fatalf("positionName() = %q, want %q", state.positionName(), tc.name)
			}
			if !settleMediaCompact(&state, true, saves) {
				t.Fatal("media toggle was not settled")
			}
			written := waitBarWrite(t, writes)
			if written.Position != tc.edge || written.positionName() != tc.name {
				t.Fatalf("written edge = %v (%q), want %v (%q)",
					written.Position, written.positionName(), tc.edge, tc.name)
			}
		})
	}
}

func TestPositionNameSerializesEveryEdge(t *testing.T) {
	for _, tc := range []struct {
		edge theme.BarPosition
		want string
	}{
		{theme.BarBottom, settings.BarPositionBottom},
		{theme.BarTop, settings.BarPositionTop},
		{theme.BarLeft, settings.BarPositionLeft},
		{theme.BarRight, settings.BarPositionRight},
	} {
		if got := (barStateValue{Position: tc.edge}).positionName(); got != tc.want {
			t.Fatalf("positionName(%v) = %q, want %q", tc.edge, got, tc.want)
		}
	}
}

func TestSettleBarEdgeWalksEveryEdgeWithoutRedundantWrites(t *testing.T) {
	edges := []theme.BarPosition{theme.BarBottom, theme.BarTop, theme.BarLeft, theme.BarRight}
	for _, from := range edges {
		for _, to := range edges {
			saves, writes := recordingBarSaves(t)
			state := barStateValue{Position: from}
			changed := settleBarEdge(&state, to, saves)
			if from == to {
				if changed {
					t.Fatalf("%v -> %v settled again", from, to)
				}
				expectNoBarWrite(t, writes)
				continue
			}
			if !changed || state.Position != to {
				t.Fatalf("%v -> %v changed = %v state = %v", from, to, changed, state.Position)
			}
			written := waitBarWrite(t, writes)
			if written.Position != to || written.positionName() != to.String() {
				t.Fatalf("%v -> %v wrote %v (%q)", from, to, written.Position, written.positionName())
			}
		}
	}
}

func TestSendLatestBarPositionKeepsOnlyTheNewest(t *testing.T) {
	changes := make(chan theme.BarPosition, 1)
	sendLatestBarPosition(changes, theme.BarLeft)
	sendLatestBarPosition(changes, theme.BarRight)
	if got := <-changes; got != theme.BarRight {
		t.Fatalf("pending edge = %v, want the newest right", got)
	}
	select {
	case edge := <-changes:
		t.Fatalf("a stale edge %v was left queued", edge)
	default:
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
	state, effective := initialBarState(values, false, theme.BarBottom)
	if state.Position != theme.BarBottom || state.Drawer || state.Opacity != settings.SurfaceOpacityOpaque || state.Compact {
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
	state, effective := initialBarState(values, false, theme.BarBottom)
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
	state, effective = initialBarState(values, false, theme.BarTop)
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
