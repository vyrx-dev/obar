package niri

import "testing"

func TestWorkspacesChangedSortsByIndexPerOutput(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	c.replaceWorkspacesLocked([]Workspace{
		{ID: 3, Idx: 3, Output: "eDP-1"},
		{ID: 1, Idx: 1, Output: "eDP-1"},
		{ID: 9, Idx: 2, Output: "HDMI-A-1"},
		{ID: 2, Idx: 2, Output: "eDP-1"},
	})

	got := c.WorkspacesFor("eDP-1")
	if len(got) != 3 {
		t.Fatalf("got %d workspaces, want 3", len(got))
	}
	for i, want := range []int{1, 2, 3} {
		if got[i].Idx != want {
			t.Errorf("position %d: idx %d, want %d", i, got[i].Idx, want)
		}
	}
	if other := c.WorkspacesFor("HDMI-A-1"); len(other) != 1 || other[0].ID != 9 {
		t.Errorf("HDMI-A-1 workspaces = %+v, want only id 9", other)
	}
}

func TestWorkspaceActivatedClearsSiblings(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	c.replaceWorkspacesLocked([]Workspace{
		{ID: 1, Idx: 1, Output: "eDP-1", IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2, Output: "eDP-1"},
		{ID: 3, Idx: 1, Output: "HDMI-A-1", IsActive: true},
	})

	c.activateLocked(2, true)

	if w := c.workspaces[1]; w.IsActive || w.IsFocused {
		t.Errorf("workspace 1 still active/focused: %+v", w)
	}
	if w := c.workspaces[2]; !w.IsActive || !w.IsFocused {
		t.Errorf("workspace 2 not active/focused: %+v", w)
	}
	if w := c.workspaces[3]; !w.IsActive {
		t.Errorf("workspace on another output was changed: %+v", w)
	}
}

func TestFocusedOutputFollowsTheFocusedWorkspace(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("empty client reported %q", output)
	}

	c.replaceWorkspacesLocked([]Workspace{
		{ID: 1, Idx: 1, Output: "eDP-1", IsActive: true},
		{ID: 2, Idx: 1, Output: "HDMI-A-1", IsActive: true, IsFocused: true},
	})
	if output, ok := c.FocusedOutput(); !ok || output != "HDMI-A-1" {
		t.Errorf("FocusedOutput() = %q, %v; want HDMI-A-1", output, ok)
	}
}

func TestWorkspaceLabelFallsBackToIndex(t *testing.T) {
	name := "web"
	tests := []struct {
		workspace Workspace
		want      string
	}{
		{Workspace{Idx: 7}, "7"},
		{Workspace{Idx: 7, Name: &name}, "web"},
	}
	for _, tt := range tests {
		if got := tt.workspace.Label(); got != tt.want {
			t.Errorf("Label() = %q, want %q", got, tt.want)
		}
	}
}

func TestWorkspaceEventsSignalUpdates(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	c.handle([]byte(`{"WorkspacesChanged":{"workspaces":[` +
		`{"id":1,"idx":1,"output":"eDP-1","is_active":true,"is_focused":true},` +
		`{"id":2,"idx":2,"output":"eDP-1"}]}}`))
	select {
	case <-c.Updates():
	default:
		t.Fatal("WorkspacesChanged did not signal an update")
	}
	if got := c.WorkspacesFor("eDP-1"); len(got) != 2 {
		t.Fatalf("got %d workspaces, want 2", len(got))
	}

	c.handle([]byte(`{"WorkspaceActivated":{"id":2,"focused":true}}`))
	select {
	case <-c.Updates():
	default:
		t.Fatal("WorkspaceActivated did not signal an update")
	}
	if w := c.workspaces[2]; !w.IsActive || !w.IsFocused {
		t.Errorf("workspace 2 not active/focused: %+v", w)
	}
	if w := c.workspaces[1]; w.IsActive || w.IsFocused {
		t.Errorf("workspace 1 still active/focused: %+v", w)
	}
}

func TestWorkspaceUrgencyChangedEvents(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	c.handle([]byte(`{"WorkspacesChanged":{"workspaces":[` +
		`{"id":1,"idx":1,"output":"eDP-1","is_active":true,"is_focused":true},` +
		`{"id":2,"idx":2,"output":"eDP-1"}]}}`))
	<-c.Updates()

	c.handle([]byte(`{"WorkspaceUrgencyChanged":{"id":2,"urgent":true}}`))
	select {
	case <-c.Updates():
	default:
		t.Fatal("setting urgency did not signal an update")
	}
	if !c.workspaces[2].IsUrgent {
		t.Fatalf("workspace 2 urgency = false, want true")
	}

	// Duplicate urgency value should not emit a spurious wake.
	c.handle([]byte(`{"WorkspaceUrgencyChanged":{"id":2,"urgent":true}}`))
	select {
	case <-c.Updates():
		t.Fatal("unchanged urgency signalled a spurious update")
	default:
	}

	c.handle([]byte(`{"WorkspaceUrgencyChanged":{"id":2,"urgent":false}}`))
	select {
	case <-c.Updates():
	default:
		t.Fatal("clearing urgency did not signal an update")
	}
	if c.workspaces[2].IsUrgent {
		t.Fatalf("workspace 2 urgency = true, want false")
	}
}

func TestInvalidJSONDoesNotSignalUpdates(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}
	c.handle([]byte(`not json`))
	select {
	case <-c.Updates():
		t.Fatal("invalid JSON signalled an update")
	default:
	}
}

func TestWindowEventsDoNotSignalUpdates(t *testing.T) {
	c := &Client{workspaces: make(map[uint64]Workspace), updates: make(chan struct{}, 1)}

	for _, event := range []string{
		`{"WindowsChanged":{"windows":[{"id":1,"title":"a","workspace_id":1,"is_focused":true}]}}`,
		`{"WindowOpenedOrChanged":{"window":{"id":1,"title":"b","workspace_id":1,"is_focused":true}}}`,
		`{"WindowFocusChanged":{"id":1}}`,
	} {
		c.handle([]byte(event))
	}

	select {
	case <-c.Updates():
		t.Fatal("a window or title event signalled a workspace update")
	default:
	}
}

func TestRepeatedWorkspaceEvents(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1)}
	const snapshot = `{"WorkspacesChanged":{"workspaces":[{"id":1,"name":"web","is_active":true,"is_focused":true}]}}`
	c.handle([]byte(snapshot))
	<-c.Updates()
	c.handle([]byte(snapshot))
	c.handle([]byte(`{"WorkspaceActivated":{"id":1,"focused":true}}`))
	c.handle([]byte(`{"WorkspaceActivated":{"id":99,"focused":true}}`))
	select {
	case <-c.Updates():
		t.Fatal("unchanged workspaces triggered a repaint")
	default:
	}
	c.handle([]byte(`{"WorkspacesChanged":{"workspaces":[{"id":1,"name":"code","is_active":true,"is_focused":true}]}}`))
	select {
	case <-c.Updates():
	default:
		t.Fatal("workspace rename did not trigger an update")
	}
}
