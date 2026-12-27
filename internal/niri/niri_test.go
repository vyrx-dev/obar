package niri

import (
	"bufio"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/testutil"
)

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

func TestCloseWithUnsetSocket(t *testing.T) {
	t.Setenv("NIRI_SOCKET", "")
	c := NewClient()
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
}

func TestCloseWhileBlockedReadingEventStream(t *testing.T) {
	sock := filepath.Join(testutil.ShortTempDir(t), "niri.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	defer ln.Close()

	connected := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = r.ReadString('\n')
		_, _ = conn.Write([]byte("{\"Ok\":\"Handled\"}\n"))
		_, _ = conn.Write([]byte(`{"WorkspacesChanged":{"workspaces":[{"id":1,"idx":1,"output":"DP-1","is_active":true,"is_focused":true}]}}` + "\n"))
		close(connected)
		buf := make([]byte, 16)
		_, _ = conn.Read(buf)
	}()

	t.Setenv("NIRI_SOCKET", sock)
	c := NewClient()
	select {
	case <-connected:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fake niri connection")
	}
	select {
	case <-c.Updates():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial niri update")
	}

	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close() = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close() blocked while reader was waiting on event stream")
	}
	// Updates channel must stay open after Close so main-loop selects do not spin.
	select {
	case _, ok := <-c.Updates():
		if !ok {
			t.Fatal("Updates channel was closed on Close()")
		}
	default:
	}
	<-serverDone
}

func TestCloseDuringReconnectBackoff(t *testing.T) {
	sock := filepath.Join(testutil.ShortTempDir(t), "backoff-niri.sock")
	listener, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	disconnected := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			// Reading the EventStream handshake guarantees streamOnce has
			// stored c.conn before we trigger EOF and wait for c.conn == nil.
			var buf [64]byte
			_, _ = conn.Read(buf[:])
			_ = conn.Close()
		}
		close(disconnected)
	}()

	t.Setenv("NIRI_SOCKET", sock)
	c := NewClient()
	select {
	case <-disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("niri client never dialed test socket")
	}
	// Close the listener so any immediate retry cannot connect either, then
	// wait until c.conn is cleared on disconnect before cancelling backoff.
	_ = listener.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		c.mu.Lock()
		inBackoff := c.conn == nil
		c.mu.Unlock()
		if inBackoff {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("niri client did not clear connection after EOF")
		}
		time.Sleep(5 * time.Millisecond)
	}

	start := time.Now()
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Close() took %v during backoff, expected immediate cancellation", elapsed)
	}
}

func TestWorkspacesSnapshotOwnsNamePointer(t *testing.T) {
	name := "dev"
	c := &Client{
		workspaces: map[uint64]Workspace{1: {ID: 1, Idx: 1, Name: &name, Output: "DP-1"}},
	}
	for _, got := range [][]Workspace{c.WorkspacesFor("DP-1"), c.WorkspacesAll()} {
		if len(got) != 1 || got[0].Name == nil || *got[0].Name != "dev" {
			t.Fatalf("snapshot = %+v, want [dev]", got)
		}
		*got[0].Name = "mutated"
		if *c.workspaces[1].Name != "dev" {
			t.Fatalf("mutating snapshot altered client state: %q", *c.workspaces[1].Name)
		}
	}
}
