package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

type fakeWorkspaceStyleBar struct {
	style    modules.WorkspaceStyle
	repaints int
}

func (f *fakeWorkspaceStyleBar) SetWorkspaceStyle(style modules.WorkspaceStyle) {
	if f.style == style {
		return
	}
	f.style = style
	f.repaints++
}

func TestWorkspaceStyleNamesRoundTrip(t *testing.T) {
	if got := workspaceStyleFromName(settings.WorkspaceStylePills); got != modules.WorkspacePills {
		t.Fatalf("workspaceStyleFromName(pills) = %v", got)
	}
	for name, want := range map[string]modules.WorkspaceStyle{
		settings.WorkspaceStyleNumbers: modules.WorkspaceNumbers,
		"":                             modules.WorkspacePills,
		"grid":                         modules.WorkspacePills,
	} {
		if got := workspaceStyleFromName(name); got != want {
			t.Fatalf("workspaceStyleFromName(%q) = %v, want %v", name, got, want)
		}
	}
	if got := workspaceStyleName(modules.WorkspacePills); got != settings.WorkspaceStylePills {
		t.Fatalf("workspaceStyleName(pills) = %q", got)
	}
	if got := workspaceStyleName(modules.WorkspaceNumbers); got != settings.WorkspaceStyleNumbers {
		t.Fatalf("workspaceStyleName(numbers) = %q", got)
	}
}

func TestToggleWorkspaceStyle(t *testing.T) {
	previous := workspaceStyle
	t.Cleanup(func() { workspaceStyle = previous })
	workspaceStyle = modules.WorkspaceNumbers

	if got := toggleWorkspaceStyle(); got != modules.WorkspacePills {
		t.Fatalf("first toggle = %v, want pills", got)
	}
	if got := toggleWorkspaceStyle(); got != modules.WorkspaceNumbers {
		t.Fatalf("second toggle = %v, want numbers", got)
	}
}

func TestApplyWorkspaceStyleReachesEveryBar(t *testing.T) {
	first := &fakeWorkspaceStyleBar{}
	second := &fakeWorkspaceStyleBar{}
	applyWorkspaceStyle([]workspaceStyleBar{first, second}, modules.WorkspaceNumbers)
	if first.style != modules.WorkspaceNumbers || second.style != modules.WorkspaceNumbers {
		t.Fatalf("styles = %v/%v, want both numbers", first.style, second.style)
	}
	if first.repaints != 1 || second.repaints != 1 {
		t.Fatalf("repaints = %d/%d, want one each", first.repaints, second.repaints)
	}
	applyWorkspaceStyle([]workspaceStyleBar{first, second}, modules.WorkspacePills)
	if first.style != modules.WorkspacePills || second.style != modules.WorkspacePills {
		t.Fatalf("styles = %v/%v, want both pills", first.style, second.style)
	}
	if first.repaints != 2 || second.repaints != 2 {
		t.Fatalf("repaints = %d/%d, want two each", first.repaints, second.repaints)
	}
}

func TestSettledWorkspaceStyleWritesOnce(t *testing.T) {
	saves, writes := recordingBarSaves(t)
	state := barStateValue{Position: theme.BarBottom, Style: settings.WorkspaceStyleNumbers}
	if !settleWorkspaceStyle(&state, settings.WorkspaceStylePills, saves) {
		t.Fatal("a workspace style toggle was not settled")
	}
	written := waitBarWrite(t, writes)
	if written.workspaceStyleName() != settings.WorkspaceStylePills {
		t.Fatalf("written style = %q, want pills", written.workspaceStyleName())
	}
	if settleWorkspaceStyle(&state, settings.WorkspaceStylePills, saves) {
		t.Fatal("the same workspace style settled again")
	}
	expectNoBarWrite(t, writes)
}

func TestWorkspaceStyleRestartRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := settings.SaveWorkspaceStyle(settings.WorkspaceStylePills); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	values, err := settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	state, _, _ := initialBarState(values, false, theme.BarBottom, false, "")
	if state.Style != settings.WorkspaceStylePills {
		t.Fatalf("restart state = %+v, want the pill style", state)
	}
	if workspaceStyleFromName(state.Style) != modules.WorkspacePills {
		t.Fatal("the stored style does not resolve to the pill renderer")
	}

	if err := settings.SaveWorkspaceStyle(settings.WorkspaceStyleNumbers); err != nil {
		t.Fatalf("SaveWorkspaceStyle() = %v", err)
	}
	values, err = settings.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	state, _, _ = initialBarState(values, false, theme.BarBottom, false, "")
	if state.Style != settings.WorkspaceStyleNumbers {
		t.Fatalf("restart state = %+v, want the numbered style", state)
	}
}
