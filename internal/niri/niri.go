// Package niri reads workspace state from niri's JSON IPC event stream.
package niri

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/workspaces"
)

// Workspace mirrors the niri IPC workspace object.
type Workspace = workspaces.Workspace

var _ workspaces.Source = (*Client)(nil)

// Client maintains the latest workspace snapshot and signals Updates when it
// changes. Only workspace events wake the bar; window and title events are read
// and discarded.
type Client struct {
	mu          sync.Mutex
	workspaces  map[uint64]Workspace
	updates     chan struct{}
	lastFailure string

	ctx       context.Context
	cancel    context.CancelFunc
	conn      net.Conn
	done      chan struct{}
	closeOnce sync.Once
}

// NewClient starts the event-stream reader. It logs once and returns an idle
// client when $NIRI_SOCKET is unset.
func NewClient() *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		workspaces: make(map[uint64]Workspace),
		updates:    make(chan struct{}, 1),
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
	}
	if os.Getenv("NIRI_SOCKET") == "" {
		fmt.Fprintln(os.Stderr, "obar: NIRI_SOCKET is not set; running without workspaces")
		close(c.done)
		return c
	}
	go c.readLoop()
	return c
}

// Updates is signalled whenever the workspace snapshot changes.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// Close stops the event-stream reader and closes any active socket connection.
// It is idempotent and does not close the Updates channel.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		if c.cancel != nil {
			c.cancel()
		}
		c.mu.Lock()
		conn := c.conn
		c.conn = nil
		c.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		if c.done != nil {
			<-c.done
		}
	})
	return nil
}

// WorkspacesFor returns the workspaces on one output connector, sorted by idx.
func (c *Client) WorkspacesFor(output string) []Workspace {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Workspace, 0, len(c.workspaces))
	for _, w := range c.workspaces {
		if w.Output == output {
			out = append(out, cloneWorkspace(w))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Idx < out[j].Idx })
	return out
}

// WorkspacesAll returns every workspace, sorted by output and idx. Used when an
// output does not advertise its connector name (wl_output v4 unavailable).
func (c *Client) WorkspacesAll() []Workspace {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Workspace, 0, len(c.workspaces))
	for _, w := range c.workspaces {
		out = append(out, cloneWorkspace(w))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Output != out[j].Output {
			return out[i].Output < out[j].Output
		}
		return out[i].Idx < out[j].Idx
	})
	return out
}

func cloneWorkspace(w Workspace) Workspace {
	if w.Name != nil {
		name := *w.Name
		w.Name = &name
	}
	return w
}

// FocusedOutput reports the connector of the focused workspace. A session with
// no focused workspace, or a client with no stream, reports false.
func (c *Client) FocusedOutput() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, w := range c.workspaces {
		if w.IsFocused && w.Output != "" {
			return w.Output, true
		}
	}
	return "", false
}

func (c *Client) readLoop() {
	defer close(c.done)
	backoff := time.Second
	for {
		if c.ctx.Err() != nil {
			return
		}
		started := time.Now()
		err := c.streamOnce()
		if c.ctx.Err() != nil {
			return
		}
		if err != nil && err.Error() != c.lastFailure {
			fmt.Fprintf(os.Stderr, "obar: niri event stream: %v\n", err)
			c.lastFailure = err.Error()
		}
		// A stream that ran for a while is a real disconnect, not a startup
		// failure; retry it quickly. Immediate failures back off to 30 s so a
		// missing compositor cannot wake the bar once per second forever.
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
		backoff *= 2
		if backoff > 30*time.Second {
			backoff = 30 * time.Second
		}
	}
}

func (c *Client) streamOnce() error {
	dialer := net.Dialer{Timeout: niriActionTimeout}
	conn, err := dialer.DialContext(c.ctx, "unix", os.Getenv("NIRI_SOCKET"))
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.ctx.Err() != nil {
		c.mu.Unlock()
		_ = conn.Close()
		return c.ctx.Err()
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

	if _, err := conn.Write([]byte("\"EventStream\"\n")); err != nil {
		return err
	}
	r := bufio.NewReader(conn)
	// niri replies {"Ok":"Handled"} before the state events begin.
	if _, err := r.ReadString('\n'); err != nil {
		return err
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		c.handle([]byte(line))
	}
}

func (c *Client) handle(line []byte) {
	var ev map[string]json.RawMessage
	if err := json.Unmarshal(line, &ev); err != nil {
		return
	}

	c.mu.Lock()
	changed := false
	if raw, ok := ev["WorkspacesChanged"]; ok {
		var p struct {
			Workspaces []Workspace `json:"workspaces"`
		}
		if json.Unmarshal(raw, &p) == nil {
			changed = c.replaceWorkspacesLocked(p.Workspaces)
		}
	}
	if raw, ok := ev["WorkspaceActivated"]; ok {
		var p struct {
			ID      uint64 `json:"id"`
			Focused bool   `json:"focused"`
		}
		if json.Unmarshal(raw, &p) == nil {
			changed = c.activateLocked(p.ID, p.Focused) || changed
		}
	}
	if raw, ok := ev["WorkspaceUrgencyChanged"]; ok {
		var p struct {
			ID     uint64 `json:"id"`
			Urgent bool   `json:"urgent"`
		}
		if json.Unmarshal(raw, &p) == nil && c.setUrgentLocked(p.ID, p.Urgent) {
			changed = true
		}
	}
	c.mu.Unlock()

	if changed {
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

func (c *Client) replaceWorkspacesLocked(list []Workspace) bool {
	next := make(map[uint64]Workspace, len(list))
	for _, w := range list {
		next[w.ID] = w
	}
	if maps.EqualFunc(c.workspaces, next, workspaces.Equal) {
		return false
	}
	c.workspaces = next
	return true
}

// activateLocked makes id the active workspace on its output. With focused
// set, it also becomes the single globally-focused workspace.
func (c *Client) activateLocked(id uint64, focused bool) bool {
	target, ok := c.workspaces[id]
	if !ok {
		return false
	}
	changed := false
	for wid, w := range c.workspaces {
		previous := w
		if w.Output == target.Output {
			w.IsActive = wid == id
		}
		if focused {
			w.IsFocused = wid == id
		} else if wid == id {
			w.IsFocused = false
		}
		if w != previous {
			c.workspaces[wid] = w
			changed = true
		}
	}
	return changed
}

func (c *Client) setUrgentLocked(id uint64, urgent bool) bool {
	w, ok := c.workspaces[id]
	if !ok || w.IsUrgent == urgent {
		return false
	}
	w.IsUrgent = urgent
	c.workspaces[id] = w
	return true
}
