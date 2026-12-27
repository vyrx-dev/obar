package sway

import (
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/testutil"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

type testServer struct {
	socket string
	ln     net.Listener
	conns  chan net.Conn
	done   chan struct{}
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	socket := filepath.Join(testutil.ShortTempDir(t), "sway.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen unix socket: %v", err)
	}
	s := &testServer{
		socket: socket,
		ln:     ln,
		conns:  make(chan net.Conn, 8),
		done:   make(chan struct{}),
	}
	go func() {
		defer close(s.done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.conns <- conn
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-s.done
		for {
			select {
			case conn := <-s.conns:
				_ = conn.Close()
			default:
				return
			}
		}
	})
	return s
}

func (s *testServer) accept(t *testing.T) net.Conn {
	t.Helper()
	select {
	case conn := <-s.conns:
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for sway client connection")
		return nil
	}
}

func writeFrame(t *testing.T, conn net.Conn, typ uint32, payload string) {
	t.Helper()
	if err := conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set write deadline: %v", err)
	}
	if err := writeMessage(conn, typ, []byte(payload)); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func readFrame(t *testing.T, conn net.Conn, timeout time.Duration) (uint32, string) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	typ, payload, err := readMessage(conn)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	return typ, string(payload)
}

func expectReadTimeout(t *testing.T, conn net.Conn, wait time.Duration) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	typ, payload, err := readMessage(conn)
	if err == nil {
		t.Fatalf("unexpected frame type %d payload %q", typ, payload)
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("read error = %v, want timeout", err)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		t.Fatalf("clear read deadline: %v", err)
	}
}

func snapshotJSON(t *testing.T, ws ...ipcWorkspace) string {
	t.Helper()
	if ws == nil {
		ws = []ipcWorkspace{}
	}
	data, err := json.Marshal(ws)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	return string(data)
}

func connectClient(t *testing.T, s *testServer, workspacesJSON string) (*Client, net.Conn) {
	t.Helper()
	c := NewClient(s.socket)
	t.Cleanup(func() { _ = c.Close() })
	conn := s.accept(t)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcSubscribe || payload != `["workspace"]` {
		t.Fatalf("first request = type %d payload %q, want subscribe workspace", typ, payload)
	}
	writeFrame(t, conn, ipcSubscribe, `{"success":true}`)
	typ, payload = readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("second request = type %d payload %q, want empty GET_WORKSPACES", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, workspacesJSON)
	return c, conn
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitUpdate(t *testing.T, c *Client) {
	t.Helper()
	select {
	case <-c.Updates():
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for workspace update")
	}
}

func drainUpdates(c *Client) {
	for {
		select {
		case <-c.Updates():
		default:
			return
		}
	}
}

func newIdleTestClient() *Client {
	return &Client{
		updates:  make(chan struct{}, 1),
		targets:  make(map[uint64]focusTarget),
		byNodeID: make(map[uint64]uint64),
		byName:   make(map[string]uint64),
	}
}

func workspaceName(w workspaces.Workspace) string {
	if w.Name == nil {
		return "<nil>"
	}
	return *w.Name
}

func TestApplySnapshotMappingSortingAndIdx(t *testing.T) {
	c := newIdleTestClient()
	payload := snapshotJSON(t,
		ipcWorkspace{ID: 10, Num: 2, Name: "2: web", Output: "eDP-1", Visible: true, Urgent: true},
		ipcWorkspace{ID: 11, Num: -1, Name: "chat", Output: "eDP-1"},
		ipcWorkspace{ID: 12, Num: 1, Name: "1: code", Output: "eDP-1", Visible: true, Focused: true},
		ipcWorkspace{ID: 13, Num: -1, Name: "alpha", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 14, Num: 2, Name: "2: dev", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 15, Num: -1, Name: "", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 20, Num: 0, Name: "0", Output: "HDMI-A-1", Visible: true},
		ipcWorkspace{ID: 21, Num: -1, Name: "zeta", Output: "HDMI-A-1", Urgent: true},
	)
	if err := c.applySnapshot([]byte(payload)); err != nil {
		t.Fatalf("applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
	default:
		t.Fatal("initial snapshot did not signal an update")
	}

	edp := c.WorkspacesFor("eDP-1")
	type want struct {
		name                    string
		nameNil                 bool
		idx                     int
		active, focused, urgent bool
	}
	wantEDP := []want{
		{name: "1: code", idx: 1, active: true, focused: true},
		{name: "2: dev", idx: 2, active: true},
		{name: "2: web", idx: 2, active: true, urgent: true},
		{name: "<nil>", nameNil: true, idx: 4, active: true},
		{name: "alpha", idx: 5, active: true},
		{name: "chat", idx: 6},
	}
	if len(edp) != len(wantEDP) {
		t.Fatalf("eDP-1 count = %d, want %d", len(edp), len(wantEDP))
	}
	for i, w := range edp {
		expected := wantEDP[i]
		if workspaceName(w) != expected.name || (w.Name == nil) != expected.nameNil {
			t.Errorf("eDP-1[%d] name = %q (nil=%v), want %q (nil=%v)", i, workspaceName(w), w.Name == nil, expected.name, expected.nameNil)
		}
		if w.Idx != expected.idx || w.IsActive != expected.active || w.IsFocused != expected.focused || w.IsUrgent != expected.urgent {
			t.Errorf("eDP-1[%d] = %+v, want idx=%d active=%v focused=%v urgent=%v", i, w, expected.idx, expected.active, expected.focused, expected.urgent)
		}
		if w.Output != "eDP-1" || w.ID == 0 {
			t.Errorf("eDP-1[%d] output/id = %q/%d", i, w.Output, w.ID)
		}
	}

	hdmi := c.WorkspacesFor("HDMI-A-1")
	if len(hdmi) != 2 {
		t.Fatalf("HDMI-A-1 count = %d, want 2", len(hdmi))
	}
	if workspaceName(hdmi[0]) != "0" || hdmi[0].Idx != 0 || !hdmi[0].IsActive || hdmi[0].IsFocused {
		t.Errorf("HDMI-A-1[0] = %+v", hdmi[0])
	}
	if workspaceName(hdmi[1]) != "zeta" || hdmi[1].Idx != 2 || !hdmi[1].IsUrgent || hdmi[1].IsActive {
		t.Errorf("HDMI-A-1[1] = %+v", hdmi[1])
	}

	all := c.WorkspacesAll()
	if len(all) != 8 {
		t.Fatalf("WorkspacesAll() count = %d, want 8", len(all))
	}
	for i := 0; i < 2; i++ {
		if all[i].Output != "HDMI-A-1" {
			t.Errorf("all[%d] output = %q, want HDMI-A-1", i, all[i].Output)
		}
	}
	for i := 2; i < 8; i++ {
		if all[i].Output != "eDP-1" {
			t.Errorf("all[%d] output = %q, want eDP-1", i, all[i].Output)
		}
	}
	seen := make(map[uint64]bool)
	for _, w := range all {
		if seen[w.ID] {
			t.Errorf("duplicate canonical ID %d", w.ID)
		}
		seen[w.ID] = true
	}

	// Reapplying the identical snapshot must not signal another update.
	if err := c.applySnapshot([]byte(payload)); err != nil {
		t.Fatalf("second applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
		t.Fatal("unchanged snapshot signalled an update")
	default:
	}

	changed := snapshotJSON(t,
		ipcWorkspace{ID: 10, Num: 2, Name: "2: web", Output: "eDP-1", Visible: true, Urgent: true},
		ipcWorkspace{ID: 11, Num: -1, Name: "chat", Output: "eDP-1"},
		ipcWorkspace{ID: 12, Num: 1, Name: "1: code", Output: "eDP-1", Visible: true, Focused: true},
		ipcWorkspace{ID: 13, Num: -1, Name: "alpha", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 14, Num: 2, Name: "2: dev", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 15, Num: -1, Name: "", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 20, Num: 0, Name: "0", Output: "HDMI-A-1", Visible: true},
		ipcWorkspace{ID: 21, Num: -1, Name: "renamed", Output: "HDMI-A-1", Urgent: true},
	)
	if err := c.applySnapshot([]byte(changed)); err != nil {
		t.Fatalf("changed applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
	default:
		t.Fatal("changed snapshot did not signal an update")
	}
}

func TestApplySnapshotIdentityRetentionAndRetirement(t *testing.T) {
	c := newIdleTestClient()
	first := snapshotJSON(t, ipcWorkspace{ID: 7, Num: -1, Name: "web", Output: "eDP-1", Visible: true})
	if err := c.applySnapshot([]byte(first)); err != nil {
		t.Fatalf("applySnapshot() = %v", err)
	}
	idWeb := c.WorkspacesAll()[0].ID
	if idWeb == 0 {
		t.Fatal("canonical ID was zero")
	}
	if target := c.targets[idWeb]; target.name != "web" || target.num != -1 {
		t.Fatalf("initial target = %+v", target)
	}

	// A node-ID workspace keeps its canonical ID across renames and output moves.
	moved := snapshotJSON(t, ipcWorkspace{ID: 7, Num: 2, Name: "2: code", Output: "HDMI-A-1", Visible: true})
	if err := c.applySnapshot([]byte(moved)); err != nil {
		t.Fatalf("rename/move applySnapshot() = %v", err)
	}
	got := c.WorkspacesAll()
	if len(got) != 1 || got[0].ID != idWeb || got[0].Output != "HDMI-A-1" || workspaceName(got[0]) != "2: code" {
		t.Fatalf("after rename/move = %+v, want ID %d on HDMI-A-1 named 2: code", got, idWeb)
	}
	if target := c.targets[idWeb]; target.name != "2: code" || target.num != 2 || !target.uniqueNum {
		t.Fatalf("renamed target = %+v", target)
	}

	// Two workspaces with the same number make both non-unique.
	duplicateNum := snapshotJSON(t,
		ipcWorkspace{ID: 7, Num: 2, Name: "2: code", Output: "HDMI-A-1", Visible: true},
		ipcWorkspace{ID: 8, Num: 2, Name: "2: web", Output: "HDMI-A-1", Visible: true},
	)
	if err := c.applySnapshot([]byte(duplicateNum)); err != nil {
		t.Fatalf("duplicate num applySnapshot() = %v", err)
	}
	for _, w := range c.WorkspacesAll() {
		if target := c.targets[w.ID]; target.uniqueNum {
			t.Errorf("workspace %q has uniqueNum=true despite duplicate num", workspaceName(w))
		}
	}

	// Removing node 7 retires its canonical ID; reappearing gets a fresh,
	// strictly larger ID instead of reusing the retired one.
	onlyEight := snapshotJSON(t, ipcWorkspace{ID: 8, Num: 2, Name: "2: web", Output: "HDMI-A-1", Visible: true})
	if err := c.applySnapshot([]byte(onlyEight)); err != nil {
		t.Fatalf("removal applySnapshot() = %v", err)
	}
	if _, ok := c.targets[idWeb]; ok {
		t.Fatalf("retired target %d still present", idWeb)
	}
	reappeared := snapshotJSON(t, ipcWorkspace{ID: 7, Num: 2, Name: "2: code", Output: "HDMI-A-1", Visible: true})
	if err := c.applySnapshot([]byte(reappeared)); err != nil {
		t.Fatalf("reappear applySnapshot() = %v", err)
	}
	newID := c.WorkspacesAll()[0].ID
	if newID == idWeb || newID <= idWeb {
		t.Fatalf("reappeared canonical ID = %d, want new ID greater than retired %d", newID, idWeb)
	}
}

func TestApplySnapshotRepliesWithoutNodeIDs(t *testing.T) {
	c := newIdleTestClient()
	payload := snapshotJSON(t,
		ipcWorkspace{Num: -1, Name: "work", Output: "eDP-1", Visible: true},
		ipcWorkspace{Num: -1, Name: "music", Output: "eDP-1", Visible: true},
	)
	if err := c.applySnapshot([]byte(payload)); err != nil {
		t.Fatalf("applySnapshot() = %v", err)
	}
	<-c.Updates()
	ids := make(map[string]uint64)
	for _, w := range c.WorkspacesAll() {
		ids[workspaceName(w)] = w.ID
	}
	if ids["work"] == 0 || ids["music"] == 0 || ids["work"] == ids["music"] {
		t.Fatalf("canonical IDs = %+v, want distinct non-zero IDs", ids)
	}
	workID := ids["work"]
	musicID := ids["music"]
	maxID := workID
	if musicID > maxID {
		maxID = musicID
	}

	// Same names without node IDs keep their canonical identities and do not
	// signal a change.
	if err := c.applySnapshot([]byte(payload)); err != nil {
		t.Fatalf("second applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
		t.Fatal("unchanged ID-less snapshot signalled an update")
	default:
	}
	for _, w := range c.WorkspacesAll() {
		if w.ID != ids[workspaceName(w)] {
			t.Errorf("unstable canonical ID for %q: got %d, want %d", workspaceName(w), w.ID, ids[workspaceName(w)])
		}
	}

	// Moving output keeps the name-keyed identity when the node ID is omitted.
	moved := snapshotJSON(t,
		ipcWorkspace{Num: -1, Name: "work", Output: "HDMI-A-1", Visible: true},
		ipcWorkspace{Num: -1, Name: "music", Output: "eDP-1", Visible: true},
	)
	if err := c.applySnapshot([]byte(moved)); err != nil {
		t.Fatalf("moved applySnapshot() = %v", err)
	}
	for _, w := range c.WorkspacesAll() {
		if workspaceName(w) == "work" && w.ID != workID {
			t.Fatalf("moved work ID = %d, want %d", w.ID, workID)
		}
	}

	// Renaming without a node ID retires the old identity and allocates a new
	// one that never reuses the old ID.
	renamed := snapshotJSON(t,
		ipcWorkspace{Num: -1, Name: "renamed", Output: "HDMI-A-1", Visible: true},
		ipcWorkspace{Num: -1, Name: "music", Output: "eDP-1", Visible: true},
	)
	if err := c.applySnapshot([]byte(renamed)); err != nil {
		t.Fatalf("renamed applySnapshot() = %v", err)
	}
	var renamedID uint64
	for _, w := range c.WorkspacesAll() {
		if workspaceName(w) == "renamed" {
			renamedID = w.ID
		} else if w.ID != musicID {
			t.Fatalf("music ID changed: got %d, want %d", w.ID, musicID)
		}
	}
	if renamedID == 0 || renamedID <= maxID {
		t.Fatalf("renamed ID = %d, want new ID greater than %d", renamedID, maxID)
	}
}

func TestFocusedOutputRequiresFocusedNonEmptyOutput(t *testing.T) {
	c := newIdleTestClient()
	apply := func(ws ...ipcWorkspace) {
		t.Helper()
		if err := c.applySnapshot([]byte(snapshotJSON(t, ws...))); err != nil {
			t.Fatalf("applySnapshot() = %v", err)
		}
	}

	apply(
		ipcWorkspace{ID: 1, Num: 1, Name: "1", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 2, Num: 1, Name: "1", Output: "HDMI-A-1", Visible: true},
	)
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true; want false for active-only workspaces", output)
	}

	apply(ipcWorkspace{ID: 3, Num: 1, Name: "1", Output: "", Visible: true, Focused: true})
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true; want false for empty output", output)
	}

	apply(
		ipcWorkspace{ID: 4, Num: 1, Name: "1", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 5, Num: 1, Name: "1", Output: "HDMI-A-1", Visible: true, Focused: true},
		ipcWorkspace{ID: 6, Num: 1, Name: "1", Output: "DP-1", Visible: true},
	)
	if output, ok := c.FocusedOutput(); !ok || output != "HDMI-A-1" {
		t.Fatalf("FocusedOutput() = %q, %v; want HDMI-A-1, true", output, ok)
	}
}

func TestWorkspaceGettersReturnCallerOwnedSlices(t *testing.T) {
	c := newIdleTestClient()
	payload := snapshotJSON(t,
		ipcWorkspace{ID: 1, Num: 1, Name: "web", Output: "eDP-1", Visible: true},
		ipcWorkspace{ID: 2, Num: 1, Name: "code", Output: "HDMI-A-1", Visible: true},
	)
	if err := c.applySnapshot([]byte(payload)); err != nil {
		t.Fatalf("applySnapshot() = %v", err)
	}

	all1 := c.WorkspacesAll()
	all2 := c.WorkspacesAll()
	if len(all1) != 2 || len(all2) != 2 {
		t.Fatalf("WorkspacesAll() lengths = %d, %d", len(all1), len(all2))
	}
	if &all1[0] == &all2[0] {
		t.Fatal("WorkspacesAll() returned slices sharing backing storage")
	}
	all1[0].ID = 999
	all1[0].Output = "mutated"
	all1[0].IsFocused = true
	*all1[0].Name = "hacked"
	all1[1].ID = 888
	all1 = append(all1, workspaces.Workspace{ID: 12345})
	_ = all1

	freshAll := c.WorkspacesAll()
	for _, w := range freshAll {
		if w.ID == 999 || w.ID == 888 || w.Output == "mutated" || w.IsFocused {
			t.Fatalf("mutation leaked into internal snapshot: %+v", w)
		}
		if w.Name != nil && *w.Name == "hacked" {
			t.Fatal("name mutation leaked into internal snapshot")
		}
	}

	edp := c.WorkspacesFor("eDP-1")
	if len(edp) != 1 || workspaceName(edp[0]) != "web" {
		t.Fatalf("WorkspacesFor(eDP-1) = %+v", edp)
	}
	edp[0].ID = 777
	edp[0].Output = "other"
	*edp[0].Name = "changed"
	freshEDP := c.WorkspacesFor("eDP-1")
	if len(freshEDP) != 1 || freshEDP[0].ID == 777 || freshEDP[0].Output != "eDP-1" || workspaceName(freshEDP[0]) != "web" {
		t.Fatalf("WorkspacesFor mutation leaked: %+v", freshEDP)
	}
	if none := c.WorkspacesFor("none"); len(none) != 0 {
		t.Fatalf("WorkspacesFor(none) = %+v, want empty", none)
	}
}

func TestApplySnapshotEmptyList(t *testing.T) {
	c := newIdleTestClient()
	if err := c.applySnapshot([]byte(`[]`)); err != nil {
		t.Fatalf("applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
		t.Fatal("initial empty snapshot signalled an update")
	default:
	}
	if got := c.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("WorkspacesAll() = %+v, want empty", got)
	}
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true; want false", output)
	}

	nonEmpty := snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "1", Output: "eDP-1", Visible: true})
	if err := c.applySnapshot([]byte(nonEmpty)); err != nil {
		t.Fatalf("non-empty applySnapshot() = %v", err)
	}
	<-c.Updates()
	if err := c.applySnapshot([]byte(`[]`)); err != nil {
		t.Fatalf("clearing applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
	default:
		t.Fatal("clearing workspaces did not signal an update")
	}
	if len(c.WorkspacesAll()) != 0 || len(c.targets) != 0 {
		t.Fatalf("cleared snapshot/targets not empty: %+v %+v", c.WorkspacesAll(), c.targets)
	}
	if err := c.applySnapshot([]byte(`[]`)); err != nil {
		t.Fatalf("second clearing applySnapshot() = %v", err)
	}
	select {
	case <-c.Updates():
		t.Fatal("already-empty snapshot signalled an update")
	default:
	}
}

func TestValidateSubscribeReply(t *testing.T) {
	tests := []struct {
		payload string
		ok      bool
		match   string
	}{
		{`{"success":true}`, true, ""},
		{`{"success":false}`, false, "rejected"},
		{`{}`, false, "rejected"},
		{`not json`, false, "decode"},
	}
	for _, test := range tests {
		err := validateSubscribeReply([]byte(test.payload))
		if test.ok {
			if err != nil {
				t.Fatalf("validateSubscribeReply(%q) = %v", test.payload, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), test.match) {
			t.Fatalf("validateSubscribeReply(%q) = %v, want %q", test.payload, err, test.match)
		}
	}
}

func TestClientSubscribesBeforeRequestingWorkspaces(t *testing.T) {
	s := newTestServer(t)
	c := NewClient(s.socket)
	t.Cleanup(func() { _ = c.Close() })
	conn := s.accept(t)

	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcSubscribe || payload != `["workspace"]` {
		t.Fatalf("first request = type %d payload %q, want subscribe workspace", typ, payload)
	}
	// GET_WORKSPACES must wait until the subscription is acknowledged.
	expectReadTimeout(t, conn, 100*time.Millisecond)

	writeFrame(t, conn, ipcSubscribe, `{"success":true}`)
	typ, payload = readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("second request = type %d payload %q, want empty GET_WORKSPACES", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "1", Output: "eDP-1", Visible: true}))
	waitFor(t, "initial workspace snapshot", func() bool {
		return len(c.WorkspacesFor("eDP-1")) == 1
	})
}

func TestInterleavedWorkspaceEventTriggersOneFollowUpRefresh(t *testing.T) {
	s := newTestServer(t)
	c := NewClient(s.socket)
	t.Cleanup(func() { _ = c.Close() })
	conn := s.accept(t)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcSubscribe || payload != `["workspace"]` {
		t.Fatalf("subscribe request = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcSubscribe, `{"success":true}`)

	typ, payload = readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("first GET = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcEventWorkspace, `{"change":"focus"}`)
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "first", Output: "eDP-1", Visible: true}))

	typ, payload = readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("follow-up GET = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "second", Output: "eDP-1", Visible: true}))
	waitFor(t, "follow-up snapshot", func() bool {
		got := c.WorkspacesFor("eDP-1")
		return len(got) == 1 && workspaceName(got[0]) == "second"
	})
	expectReadTimeout(t, conn, 150*time.Millisecond)
}

func TestBurstOfWorkspaceEventsCoalescesIntoOneFollowUpRefresh(t *testing.T) {
	s := newTestServer(t)
	c := NewClient(s.socket)
	t.Cleanup(func() { _ = c.Close() })
	conn := s.accept(t)
	readFrame(t, conn, 2*time.Second)
	writeFrame(t, conn, ipcSubscribe, `{"success":true}`)
	readFrame(t, conn, 2*time.Second)

	for i := 0; i < 3; i++ {
		writeFrame(t, conn, ipcEventWorkspace, `{"change":"focus"}`)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "first", Output: "eDP-1", Visible: true}))

	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("follow-up GET = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "second", Output: "eDP-1", Visible: true}))
	waitFor(t, "coalesced snapshot", func() bool {
		got := c.WorkspacesFor("eDP-1")
		return len(got) == 1 && workspaceName(got[0]) == "second"
	})
	expectReadTimeout(t, conn, 150*time.Millisecond)
}

func TestEmptyWorkspaceListClearsSnapshotAndTargets(t *testing.T) {
	s := newTestServer(t)
	c, conn := connectClient(t, s, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "one", Output: "eDP-1", Visible: true, Focused: true}))
	waitFor(t, "initial snapshot", func() bool {
		return len(c.WorkspacesAll()) == 1
	})
	waitUpdate(t, c)
	drainUpdates(c)
	oldID := c.WorkspacesAll()[0].ID

	writeFrame(t, conn, ipcEventWorkspace, `{"change":"empty"}`)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("refresh request = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, `[]`)

	waitUpdate(t, c)
	if got := c.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("WorkspacesAll() = %+v, want empty", got)
	}
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true; want false", output)
	}
	if err := c.Focus(oldID); err == nil {
		t.Fatal("Focus on removed workspace ID succeeded")
	}
}

func TestUnchangedSnapshotSuppressesUpdatesIntegration(t *testing.T) {
	s := newTestServer(t)
	snapshot := snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "one", Output: "eDP-1", Visible: true})
	c, conn := connectClient(t, s, snapshot)
	waitFor(t, "initial snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	waitUpdate(t, c)
	drainUpdates(c)

	writeFrame(t, conn, ipcEventWorkspace, `{"change":"focus"}`)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("refresh request = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshot)

	// A second event forces a third GET. Receiving that GET proves the client
	// processed the identical reply above; no update may have been signalled.
	writeFrame(t, conn, ipcEventWorkspace, `{"change":"focus"}`)
	typ, payload = readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("second refresh request = type %d payload %q", typ, payload)
	}
	select {
	case <-c.Updates():
		t.Fatal("unchanged intermediate snapshot produced an update")
	default:
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "two", Output: "eDP-1", Visible: true}))
	waitFor(t, "renamed snapshot", func() bool {
		got := c.WorkspacesAll()
		return len(got) == 1 && workspaceName(got[0]) == "two"
	})
	waitUpdate(t, c)
}

func TestDisconnectClearsSnapshotAndReconnectUsesMonotonicIDs(t *testing.T) {
	s := newTestServer(t)
	c := NewClient(s.socket)
	t.Cleanup(func() { _ = c.Close() })

	conn1 := s.accept(t)
	readFrame(t, conn1, 2*time.Second)
	writeFrame(t, conn1, ipcSubscribe, `{"success":true}`)
	readFrame(t, conn1, 2*time.Second)
	snapshot := snapshotJSON(t, ipcWorkspace{ID: 5, Num: -1, Name: "web", Output: "eDP-1", Visible: true, Focused: true})
	writeFrame(t, conn1, ipcGetWorkspaces, snapshot)
	waitUpdate(t, c)
	first := c.WorkspacesAll()
	if len(first) != 1 {
		t.Fatalf("initial workspaces = %+v", first)
	}
	id1 := first[0].ID

	_ = conn1.Close()
	waitUpdate(t, c)
	if got := c.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("workspaces after disconnect = %+v, want empty", got)
	}
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true after disconnect", output)
	}
	if err := c.Focus(id1); err == nil {
		t.Fatal("Focus on pre-disconnect ID succeeded")
	}

	conn2 := s.accept(t)
	readFrame(t, conn2, 2*time.Second)
	writeFrame(t, conn2, ipcSubscribe, `{"success":true}`)
	readFrame(t, conn2, 2*time.Second)
	writeFrame(t, conn2, ipcGetWorkspaces, snapshot)
	waitUpdate(t, c)
	second := c.WorkspacesAll()
	if len(second) != 1 {
		t.Fatalf("reconnected workspaces = %+v", second)
	}
	id2 := second[0].ID
	if id2 == id1 || id2 <= id1 {
		t.Fatalf("reconnected canonical ID = %d, want a fresh ID greater than %d", id2, id1)
	}
	if err := c.Focus(id1); err == nil {
		t.Fatal("Focus on retired pre-disconnect ID succeeded after reconnect")
	}
}

func TestCloseWhileBlockedReading(t *testing.T) {
	s := newTestServer(t)
	c, _ := connectClient(t, s, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "one", Output: "eDP-1", Visible: true}))
	waitFor(t, "initial snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	waitUpdate(t, c)
	drainUpdates(c)

	start := time.Now()
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Close() took %v while blocked reading", elapsed)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
	select {
	case _, ok := <-c.Updates():
		if !ok {
			t.Fatal("Updates() channel was closed on shutdown")
		}
		t.Fatal("unexpected update after Close()")
	default:
	}
}

func TestCloseIsIdempotentConcurrently(t *testing.T) {
	s := newTestServer(t)
	c, _ := connectClient(t, s, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "one", Output: "eDP-1", Visible: true}))
	waitFor(t, "initial snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Close() = %v", err)
		}
	}
}

func TestCloseDuringReconnectBackoff(t *testing.T) {
	s := newTestServer(t)
	c := NewClient(s.socket)
	conn := s.accept(t)
	// Reading the subscribe frame guarantees streamOnce has stored c.conn
	// before we trigger EOF and wait for c.conn == nil.
	_, _ = readFrame(t, conn, 2*time.Second)
	_ = conn.Close()
	_ = s.ln.Close()
	waitFor(t, "disconnect into backoff", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.conn == nil
	})

	start := time.Now()
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Close() during reconnect backoff took %v", elapsed)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
}

func TestEmptySocketClientIsIdle(t *testing.T) {
	c := NewClient("")
	select {
	case <-c.done:
	default:
		t.Fatal("done channel is not closed for empty socket client")
	}
	start := time.Now()
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("Close() took %v for empty socket client", elapsed)
	}
	if got := c.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("WorkspacesAll() = %+v, want empty", got)
	}
	if output, ok := c.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput() = %q, true; want false", output)
	}
	select {
	case _, ok := <-c.Updates():
		if !ok {
			t.Fatal("Updates() channel was closed on shutdown")
		}
		t.Fatal("unexpected update from empty socket client")
	default:
	}
}

func TestIdleConnectionSendsNoPeriodicRequests(t *testing.T) {
	s := newTestServer(t)
	c, conn := connectClient(t, s, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "one", Output: "eDP-1", Visible: true}))
	waitFor(t, "initial snapshot", func() bool { return len(c.WorkspacesAll()) == 1 })
	waitUpdate(t, c)

	expectReadTimeout(t, conn, 250*time.Millisecond)

	// The connection is still live and responds to events after idling.
	writeFrame(t, conn, ipcEventWorkspace, `{"change":"focus"}`)
	typ, payload := readFrame(t, conn, 2*time.Second)
	if typ != ipcGetWorkspaces || payload != "" {
		t.Fatalf("event refresh request = type %d payload %q", typ, payload)
	}
	writeFrame(t, conn, ipcGetWorkspaces, snapshotJSON(t, ipcWorkspace{ID: 1, Num: 1, Name: "two", Output: "eDP-1", Visible: true}))
	waitFor(t, "event refresh snapshot", func() bool {
		got := c.WorkspacesAll()
		return len(got) == 1 && workspaceName(got[0]) == "two"
	})
}
