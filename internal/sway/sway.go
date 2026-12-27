// Package sway reads workspace state from Sway's native i3-IPC socket.
package sway

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/workspaces"
)

var _ workspaces.Source = (*Client)(nil)

// ipcWorkspace is one workspace object from a GET_WORKSPACES reply.
type ipcWorkspace struct {
	ID      uint64 `json:"id"`
	Num     int    `json:"num"`
	Name    string `json:"name"`
	Output  string `json:"output"`
	Visible bool   `json:"visible"`
	Focused bool   `json:"focused"`
	Urgent  bool   `json:"urgent"`
}

// focusTarget keeps the Sway address and numeric metadata for one canonical
// workspace ID so Focus can build a command without touching the snapshot.
type focusTarget struct {
	name      string
	num       int
	uniqueNum bool
}

// Client maintains the latest workspace snapshot and signals Updates when it
// changes. One persistent connection carries the subscription and workspace
// refreshes; one-shot commands open their own short-lived connection.
type Client struct {
	socket    string
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	updates   chan struct{}
	closeOnce sync.Once

	mu       sync.Mutex
	conn     net.Conn
	all      []workspaces.Workspace
	targets  map[uint64]focusTarget
	nextID   uint64
	byNodeID map[uint64]uint64
	byName   map[string]uint64

	focusMu      sync.Mutex
	lastFocusErr string

	// lastFailure is owned by readLoop and deduplicates consecutive stream errors.
	lastFailure string
}

// NewClient starts the Sway event-stream reader. An empty socket path logs once
// and returns an idle client with no background goroutine.
func NewClient(socketPath string) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		socket:   socketPath,
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
		updates:  make(chan struct{}, 1),
		targets:  make(map[uint64]focusTarget),
		byNodeID: make(map[uint64]uint64),
		byName:   make(map[string]uint64),
	}
	if socketPath == "" {
		fmt.Fprintln(os.Stderr, "obar: SWAYSOCK is not set; running without workspaces")
		close(c.done)
		return c
	}
	go c.readLoop()
	return c
}

// Updates is signalled whenever the workspace snapshot changes. The channel is
// never closed on shutdown.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// WorkspacesFor returns the workspaces on one output in display order. The
// returned slice and its workspace values are caller-owned copies.
func (c *Client) WorkspacesFor(output string) []workspaces.Workspace {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]workspaces.Workspace, 0, len(c.all))
	for _, w := range c.all {
		if w.Output == output {
			out = append(out, cloneWorkspace(w))
		}
	}
	return out
}

// WorkspacesAll returns every workspace sorted by output and per-output display
// order. The returned slice and its workspace values are caller-owned copies.
func (c *Client) WorkspacesAll() []workspaces.Workspace {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]workspaces.Workspace, len(c.all))
	for i, w := range c.all {
		out[i] = cloneWorkspace(w)
	}
	return out
}

// FocusedOutput reports the connector of the globally focused workspace. Only
// an explicitly focused workspace with a non-empty output qualifies.
func (c *Client) FocusedOutput() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, w := range c.all {
		if w.IsFocused && w.Output != "" {
			return w.Output, true
		}
	}
	return "", false
}

// Close cancels the reader, closes any active stream connection, and waits for
// the reader goroutine to exit. It is safe to call more than once.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
			c.conn = nil
		}
		c.mu.Unlock()
		<-c.done
	})
	return nil
}

func (c *Client) readLoop() {
	defer close(c.done)
	backoff := time.Second
	for {
		started := time.Now()
		err := c.streamOnce()
		if c.ctx.Err() != nil {
			return
		}
		if err != nil && err.Error() != c.lastFailure {
			fmt.Fprintf(os.Stderr, "obar: sway event stream: %v\n", err)
			c.lastFailure = err.Error()
		}
		c.clearOnDisconnect()
		// A stream that ran for a while is a real disconnect, not a startup
		// failure; retry it quickly. Immediate failures back off to 30 s.
		if time.Since(started) > 10*time.Second {
			backoff = time.Second
			c.lastFailure = ""
		}
		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-c.ctx.Done():
			timer.Stop()
			return
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

func (c *Client) clearOnDisconnect() {
	c.mu.Lock()
	hadWorkspaces := len(c.all) > 0
	if hadWorkspaces {
		c.all = nil
	}
	c.targets = make(map[uint64]focusTarget)
	// Identity maps are per-connection; nextID stays monotonic so retired IDs
	// are never handed out again.
	c.byNodeID = make(map[uint64]uint64)
	c.byName = make(map[string]uint64)
	c.mu.Unlock()
	if hadWorkspaces {
		c.signalUpdate()
	}
}

func (c *Client) signalUpdate() {
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

func (c *Client) streamOnce() error {
	dialer := net.Dialer{Timeout: ipcTimeout}
	conn, err := dialer.DialContext(c.ctx, "unix", c.socket)
	if err != nil {
		return fmt.Errorf("dial sway socket: %w", err)
	}
	c.mu.Lock()
	if err := c.ctx.Err(); err != nil {
		c.mu.Unlock()
		_ = conn.Close()
		return err
	}
	c.conn = conn
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
		_ = conn.Close()
	}()

	if err := conn.SetDeadline(time.Now().Add(ipcTimeout)); err != nil {
		return fmt.Errorf("set sway deadline: %w", err)
	}
	if err := writeMessage(conn, ipcSubscribe, []byte(`["workspace"]`)); err != nil {
		return fmt.Errorf("subscribe sway workspace events: %w", err)
	}
	for {
		typ, payload, err := readMessage(conn)
		if err != nil {
			return fmt.Errorf("read sway subscribe reply: %w", err)
		}
		if typ == ipcSubscribe {
			if err := validateSubscribeReply(payload); err != nil {
				return err
			}
			break
		}
		if typ&ipcEventBit != 0 {
			continue
		}
		return fmt.Errorf("unexpected sway message type 0x%x while subscribing", typ)
	}

	dirty := false
	for {
		if err := c.refreshWorkspaces(conn, &dirty); err != nil {
			return err
		}
		if !dirty {
			break
		}
		dirty = false
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return fmt.Errorf("clear sway deadline: %w", err)
	}

	for {
		typ, _, err := readMessage(conn)
		if err != nil {
			return fmt.Errorf("read sway event: %w", err)
		}
		if typ != ipcEventWorkspace {
			continue
		}
		dirty = false
		for {
			if err := c.refreshWorkspaces(conn, &dirty); err != nil {
				return err
			}
			if !dirty {
				break
			}
			dirty = false
		}
		if err := conn.SetDeadline(time.Time{}); err != nil {
			return fmt.Errorf("clear sway deadline: %w", err)
		}
	}
}

func (c *Client) refreshWorkspaces(conn net.Conn, dirty *bool) error {
	if err := conn.SetDeadline(time.Now().Add(ipcTimeout)); err != nil {
		return fmt.Errorf("set sway deadline: %w", err)
	}
	if err := writeMessage(conn, ipcGetWorkspaces, nil); err != nil {
		return fmt.Errorf("request sway workspaces: %w", err)
	}
	for {
		typ, payload, err := readMessage(conn)
		if err != nil {
			return fmt.Errorf("read sway workspace reply: %w", err)
		}
		switch {
		case typ == ipcGetWorkspaces:
			if err := c.applySnapshot(payload); err != nil {
				return fmt.Errorf("decode sway workspaces: %w", err)
			}
			return nil
		case typ == ipcEventWorkspace:
			*dirty = true
		case typ&ipcEventBit != 0:
			// Ignore unrelated subscribed events.
		default:
			return fmt.Errorf("unexpected sway message type 0x%x while waiting for workspaces", typ)
		}
	}
}

func (c *Client) applySnapshot(payload []byte) error {
	var raw []ipcWorkspace
	if err := json.Unmarshal(payload, &raw); err != nil {
		return err
	}
	c.mu.Lock()
	next, targets := c.buildSnapshotLocked(raw)
	changed := !equalWorkspaceSlices(c.all, next)
	c.all = next
	c.targets = targets
	c.mu.Unlock()
	if changed {
		c.signalUpdate()
	}
	return nil
}

type workspaceEntry struct {
	ws   workspaces.Workspace
	name string
	num  int
}

func (c *Client) buildSnapshotLocked(raw []ipcWorkspace) ([]workspaces.Workspace, map[uint64]focusTarget) {
	numCounts := make(map[int]int, len(raw))
	for _, iw := range raw {
		numCounts[iw.Num]++
	}
	liveNodeIDs := make(map[uint64]struct{}, len(raw))
	liveNames := make(map[string]struct{}, len(raw))
	groups := make(map[string][]workspaceEntry)
	targets := make(map[uint64]focusTarget, len(raw))

	for _, iw := range raw {
		var canonical uint64
		if iw.ID != 0 {
			liveNodeIDs[iw.ID] = struct{}{}
			if id, ok := c.byNodeID[iw.ID]; ok {
				canonical = id
			} else {
				c.nextID++
				canonical = c.nextID
				c.byNodeID[iw.ID] = canonical
			}
		} else {
			liveNames[iw.Name] = struct{}{}
			if id, ok := c.byName[iw.Name]; ok {
				canonical = id
			} else {
				c.nextID++
				canonical = c.nextID
				c.byName[iw.Name] = canonical
			}
		}
		var namePtr *string
		if iw.Name != "" {
			name := iw.Name
			namePtr = &name
		}
		ws := workspaces.Workspace{
			ID:        canonical,
			Name:      namePtr,
			Output:    iw.Output,
			IsUrgent:  iw.Urgent,
			IsActive:  iw.Visible,
			IsFocused: iw.Focused,
		}
		groups[iw.Output] = append(groups[iw.Output], workspaceEntry{
			ws:   ws,
			name: iw.Name,
			num:  iw.Num,
		})
		targets[canonical] = focusTarget{
			name:      iw.Name,
			num:       iw.Num,
			uniqueNum: numCounts[iw.Num] == 1,
		}
	}

	for nodeID := range c.byNodeID {
		if _, ok := liveNodeIDs[nodeID]; !ok {
			delete(c.byNodeID, nodeID)
		}
	}
	for name := range c.byName {
		if _, ok := liveNames[name]; !ok {
			delete(c.byName, name)
		}
	}

	outputs := make([]string, 0, len(groups))
	for output := range groups {
		outputs = append(outputs, output)
	}
	sort.Strings(outputs)

	all := make([]workspaces.Workspace, 0, len(raw))
	for _, output := range outputs {
		entries := groups[output]
		sort.Slice(entries, func(i, j int) bool {
			return workspaceEntryLess(entries[i], entries[j])
		})
		for i, entry := range entries {
			if entry.num >= 0 {
				entry.ws.Idx = entry.num
			} else {
				entry.ws.Idx = i + 1
			}
			all = append(all, entry.ws)
		}
	}
	return all, targets
}

func workspaceEntryLess(a, b workspaceEntry) bool {
	aNumbered := a.num >= 0
	bNumbered := b.num >= 0
	if aNumbered != bNumbered {
		return aNumbered
	}
	if aNumbered && a.num != b.num {
		return a.num < b.num
	}
	if a.name != b.name {
		return workspaces.NaturalLess(a.name, b.name)
	}
	return a.ws.ID < b.ws.ID
}

func equalWorkspaceSlices(a, b []workspaces.Workspace) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !workspaces.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func cloneWorkspace(w workspaces.Workspace) workspaces.Workspace {
	if w.Name != nil {
		name := *w.Name
		w.Name = &name
	}
	return w
}
