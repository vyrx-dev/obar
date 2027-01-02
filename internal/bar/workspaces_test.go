package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

type stubWorkspaceSource struct {
	forCalls int
	allCalls int
	byOutput map[string][]workspaces.Workspace
	all      []workspaces.Workspace
}

func (s *stubWorkspaceSource) Updates() <-chan struct{} { return nil }
func (s *stubWorkspaceSource) WorkspacesFor(output string) []workspaces.Workspace {
	s.forCalls++
	return append([]workspaces.Workspace(nil), s.byOutput[output]...)
}
func (s *stubWorkspaceSource) WorkspacesAll() []workspaces.Workspace {
	s.allCalls++
	return append([]workspaces.Workspace(nil), s.all...)
}
func (s *stubWorkspaceSource) FocusedOutput() (string, bool) { return "", false }
func (s *stubWorkspaceSource) Focus(uint64) error            { return nil }
func (s *stubWorkspaceSource) Close() error                  { return nil }

func workspaceRowBar(scale int32) *Bar {
	b := &Bar{scale: scale}
	b.storeWorkspaceRow(100, []workspaces.Workspace{
		{ID: 11, Idx: 1, IsActive: true},
		{ID: 12, Idx: 2},
		{ID: 13, Idx: 3},
	}, scale)
	return b
}

func TestWorkspaceAtMapsCells(t *testing.T) {
	b := workspaceRowBar(1)

	tests := []struct {
		name string
		x, y int32
		want uint64
		ok   bool
	}{
		{"lead pixel", 100, 10, 0, false},
		{"first cell", 101, 10, 11, true},
		{"first cell last pixel", 116, 27, 11, true},
		{"second cell", 117, 0, 12, true},
		{"last cell", 148, 27, 13, true},
		{"right edge", 149, 10, 0, false},
		{"below the bar", 108, 28, 0, false},
		{"above the bar", 108, -1, 0, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workspace, ok := b.WorkspaceAt(test.x, test.y)
			if ok != test.ok || workspace.ID != test.want {
				t.Fatalf("WorkspaceAt(%d, %d) = (%d, %v), want (%d, %v)",
					test.x, test.y, workspace.ID, ok, test.want, test.ok)
			}
		})
	}
}

func TestWorkspaceAtScalesWithTheOutput(t *testing.T) {
	b := workspaceRowBar(2)
	if _, ok := b.WorkspaceAt(50, 10); ok {
		t.Fatal("the scaled lead pixel is a workspace")
	}
	if workspace, ok := b.WorkspaceAt(51, 10); !ok || workspace.ID != 11 {
		t.Fatalf("first scaled cell = (%d, %v), want workspace 11", workspace.ID, ok)
	}
	if workspace, ok := b.WorkspaceAt(67, 10); !ok || workspace.ID != 12 {
		t.Fatalf("second scaled cell = (%d, %v), want workspace 12", workspace.ID, ok)
	}
}

func TestWorkspaceAtWithoutADrawnRow(t *testing.T) {
	b := &Bar{scale: 1}
	if _, ok := b.WorkspaceAt(10, 10); ok {
		t.Fatal("a bar with no workspace row reports a workspace")
	}
	b.storeWorkspaceRow(100, nil, 1)
	if _, ok := b.WorkspaceAt(101, 10); ok {
		t.Fatal("an empty workspace row reports a workspace")
	}
}

func TestWorkspaceCellDoesNotStartADrag(t *testing.T) {
	b := workspaceRowBar(1)
	b.box(ModuleWorkspaces).Store(packBox(0, 150))
	if b.DragAllowed(101, 10) {
		t.Fatal("a workspace cell starts a bar drag")
	}
	if !b.DragAllowed(150, 10) {
		t.Fatal("the gap after the workspace row is no longer draggable")
	}
}

func TestSetWorkspaceStyleStoresAndRepaintsOnce(t *testing.T) {
	b := &Bar{}
	repaints := 0
	b.invalidateFn = func() { repaints++ }

	if b.WorkspaceStyle() != modules.WorkspacePills {
		t.Fatal("a fresh bar is not in the pill style")
	}
	b.SetWorkspaceStyle(modules.WorkspaceNumbers)
	if b.WorkspaceStyle() != modules.WorkspaceNumbers || repaints != 1 {
		t.Fatalf("style = %v, repaints = %d, want numbers and one repaint", b.WorkspaceStyle(), repaints)
	}
	b.SetWorkspaceStyle(modules.WorkspaceNumbers)
	if repaints != 1 {
		t.Fatalf("a same-style set repainted: %d", repaints)
	}
	b.SetWorkspaceStyle(modules.WorkspacePills)
	if b.WorkspaceStyle() != modules.WorkspacePills || repaints != 2 {
		t.Fatalf("style = %v, repaints = %d, want pills and two repaints", b.WorkspaceStyle(), repaints)
	}
	b.SetWorkspaceStyle(modules.WorkspaceNumbers)
	if b.WorkspaceStyle() != modules.WorkspaceNumbers || repaints != 3 {
		t.Fatalf("style = %v, repaints = %d, want numbers and three repaints", b.WorkspaceStyle(), repaints)
	}
	b.SetWorkspaceStyle(modules.WorkspaceStyle(9))
	if b.WorkspaceStyle() != modules.WorkspacePills || repaints != 4 {
		t.Fatalf("unknown style = %v, repaints = %d, want the pill fallback", b.WorkspaceStyle(), repaints)
	}
}

func TestFrameStepRequestsFramesOnlyWhileMorphingAndVisible(t *testing.T) {
	b := &Bar{}
	repaints := 0
	b.invalidateFn = func() { repaints++ }

	b.frameStep()
	if repaints != 0 {
		t.Fatalf("an idle bar armed %d frames", repaints)
	}
	b.workspaceAnimating.Store(true)
	b.frameStep()
	if repaints != 1 {
		t.Fatalf("a running morph armed %d frames, want 1", repaints)
	}
	b.hidden.Store(true)
	b.frameStep()
	if repaints != 1 {
		t.Fatalf("a hidden bar armed a frame: %d", repaints)
	}
}

func TestSnapshotRoutesWorkspaceSourceByOutputAndEnabledGate(t *testing.T) {
	src := &stubWorkspaceSource{
		byOutput: map[string][]workspaces.Workspace{
			"DP-1": {{ID: 1, Idx: 1, Output: "DP-1", IsActive: true}},
		},
		all: []workspaces.Workspace{
			{ID: 1, Idx: 1, Output: "DP-1", IsActive: true},
			{ID: 2, Idx: 1, Output: "HDMI-A-1"},
		},
	}

	var disabled [NumModules]bool
	b := &Bar{outputName: "DP-1", workspaceSource: src}
	if snap := b.snapshot(1, disabled); len(snap.workspaces) != 0 || src.forCalls != 0 || src.allCalls != 0 {
		t.Fatalf("disabled module queried workspace source: snap=%+v for=%d all=%d", snap.workspaces, src.forCalls, src.allCalls)
	}

	var enabled [NumModules]bool
	enabled[ModuleWorkspaces] = true
	if snap := b.snapshot(1, enabled); len(snap.workspaces) != 1 || snap.workspaces[0].ID != 1 || src.forCalls != 1 || src.allCalls != 0 {
		t.Fatalf("named output snapshot = %+v (for=%d all=%d)", snap.workspaces, src.forCalls, src.allCalls)
	}

	b.outputName = ""
	if snap := b.snapshot(1, enabled); len(snap.workspaces) != 2 || src.allCalls != 1 {
		t.Fatalf("unnamed output snapshot = %+v (all=%d)", snap.workspaces, src.allCalls)
	}
}
