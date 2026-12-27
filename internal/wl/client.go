package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/backgroundeffect"
)

// Client is the Wayland connection plus the globals the bar needs.
//
// go-wayland's Context is not goroutine-safe: Context.Register and
// Context.WriteMsg both mutate the same object map. The dispatch goroutine,
// the configure handlers and the main goroutine all issue requests, so every
// request path takes WlLock. The socket read itself stays outside the lock:
// ReadMsg blocks, and handlers re-enter WlLock for their own writes.
type Client struct {
	display  *client.Display
	registry *client.Registry
	ctx      *client.Context

	wlMu sync.Mutex

	pending          []global
	Globals          Globals
	seatCaps         atomic.Uint32
	bgEffectCaps     atomic.Uint32
	bgEffectGen      atomic.Uint64
	bgEffectRemoved  atomic.Bool
	bgEffectName     uint32
	workspaceGlobals []global
	workspaces       *workspaceSource
	pendingFDs       []int
	retiredKeyboards map[uint32]struct{}

	outputsMu    sync.Mutex
	outputEvents chan OutputEvent

	live bool
}

func (c *Client) WlLock()   { c.wlMu.Lock() }
func (c *Client) WlUnlock() { c.wlMu.Unlock() }

func (c *Client) SeatHasPointer() bool {
	return c.seatCaps.Load()&uint32(client.SeatCapabilityPointer) != 0
}

func (c *Client) SeatHasKeyboard() bool {
	return c.seatCaps.Load()&uint32(client.SeatCapabilityKeyboard) != 0
}

// SupportsBlur reports whether the compositor advertises both
// ext_background_effect_manager_v1 and its blur capability bit.
func (c *Client) SupportsBlur() bool {
	return c != nil && c.Globals.BackgroundEffect != nil && !c.bgEffectRemoved.Load() &&
		c.bgEffectCaps.Load()&uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur) != 0
}

func (c *Client) setBackgroundEffectCaps(flags uint32) {
	if c.bgEffectRemoved.Load() {
		return
	}
	const blurBit = uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur)
	prev := c.bgEffectCaps.Swap(flags)
	if (prev & blurBit) != (flags & blurBit) {
		c.bgEffectGen.Add(1)
	}
}

func (c *Client) clearBackgroundEffectCaps() {
	c.bgEffectRemoved.Store(true)
	const blurBit = uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur)
	prev := c.bgEffectCaps.Swap(0)
	if prev&blurBit != 0 {
		c.bgEffectGen.Add(1)
	}
}

func (c *Client) addWorkspaceGlobalLocked(g global) {
	for i := range c.workspaceGlobals {
		if c.workspaceGlobals[i].name == g.name {
			c.workspaceGlobals[i] = g
			return
		}
	}
	c.workspaceGlobals = append(c.workspaceGlobals, g)
}

func (c *Client) removeWorkspaceGlobalLocked(name uint32) {
	for i := range c.workspaceGlobals {
		if c.workspaceGlobals[i].name == name {
			c.workspaceGlobals = append(c.workspaceGlobals[:i], c.workspaceGlobals[i+1:]...)
			return
		}
	}
}

func (c *Client) retireKeyboardLocked(id uint32) {
	if id == 0 {
		return
	}
	if c.retiredKeyboards == nil {
		c.retiredKeyboards = make(map[uint32]struct{})
	}
	c.retiredKeyboards[id] = struct{}{}
}

func (c *Client) popPendingFDLocked() int {
	if len(c.pendingFDs) == 0 {
		return -1
	}
	fd := c.pendingFDs[0]
	c.pendingFDs = c.pendingFDs[1:]
	return fd
}

// eventExpectsFD reports whether a Wayland event consumes one file descriptor
// from the connection's ordered SCM_RIGHTS queue.
func eventExpectsFD(sender client.Proxy, opcode uint32) bool {
	_, ok := sender.(*client.Keyboard)
	return ok && opcode == 0 // wl_keyboard.keymap
}

// Connect opens the Wayland socket, binds the required globals and performs
// the two roundtrips needed to settle output properties.
func Connect() (*Client, error) {
	disp, err := client.Connect("")
	if err != nil {
		return nil, fmt.Errorf("wayland connect: %w", err)
	}
	c := &Client{
		display:      disp,
		ctx:          disp.Context(),
		outputEvents: make(chan OutputEvent, 16),
	}

	disp.SetErrorHandler(func(e client.DisplayErrorEvent) {
		id := uint32(0)
		if e.ObjectId != nil {
			id = e.ObjectId.ID()
		}
		fmt.Fprintf(os.Stderr, "obar: wl_display protocol error: object_id=%d code=%d message=%q\n",
			id, e.Code, e.Message)
	})
	disp.SetDeleteIdHandler(func(e client.DisplayDeleteIdEvent) {
		c.WlLock()
		delete(c.retiredKeyboards, e.Id)
		c.WlUnlock()
	})

	if err := c.bindRegistry(); err != nil {
		return nil, err
	}
	if err := c.Roundtrip(); err != nil {
		return nil, fmt.Errorf("registry roundtrip: %w", err)
	}
	if err := c.resolveGlobals(); err != nil {
		return nil, err
	}
	if err := c.Roundtrip(); err != nil {
		return nil, fmt.Errorf("post-bind roundtrip: %w", err)
	}
	c.live = true
	return c, nil
}

// Dispatch reads and dispatches one Wayland message. It blocks until a
// message arrives, which is what keeps the process idle.
func (c *Client) Dispatch() error {
	senderID, opcode, fd, data, err := c.ctx.ReadMsg()
	if err != nil {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		return fmt.Errorf("wayland dispatch read: %w", err)
	}

	// Wayland delivers SCM_RIGHTS file descriptors in FIFO order attached to
	// whichever read consumes the first bytes of a sendmsg batch, which may
	// belong to an earlier non-FD event. Buffer incoming descriptors until an
	// FD-bearing event consumes them.
	c.WlLock()
	if fd >= 0 {
		c.pendingFDs = append(c.pendingFDs, fd)
	}
	if c.workspaces != nil && c.workspaces.dispatchLocked(senderID, opcode, data) {
		c.WlUnlock()
		return nil
	}
	sender := c.ctx.GetProxy(senderID)
	dispatchFD := -1
	staleRetiredKeymapFD := -1
	if sender == nil {
		if opcode == 0 {
			if _, retired := c.retiredKeyboards[senderID]; retired {
				staleRetiredKeymapFD = c.popPendingFDLocked()
			}
		}
	} else if eventExpectsFD(sender, opcode) {
		dispatchFD = c.popPendingFDLocked()
	}
	c.WlUnlock()

	if staleRetiredKeymapFD >= 0 {
		_ = syscall.Close(staleRetiredKeymapFD)
	}
	if sender == nil {
		// Events for an object destroyed after the compositor queued them are
		// legal. Drop them without disturbing descriptors queued for later live
		// events.
		return nil
	}
	if c.staleSurfaceEvent(sender, opcode, data) {
		// Pointer/keyboard enter and leave events embed a wl_surface proxy.
		// go-wayland dereferences it without a nil check, so an event that
		// races with surface destruction would panic inside its dispatcher.
		if dispatchFD >= 0 {
			_ = syscall.Close(dispatchFD)
		}
		return nil
	}
	d, ok := sender.(client.Dispatcher)
	if !ok {
		if dispatchFD >= 0 {
			_ = syscall.Close(dispatchFD)
		}
		return fmt.Errorf("wayland dispatch: sender id %d does not implement Dispatch", senderID)
	}
	d.Dispatch(opcode, dispatchFD, data)
	return nil
}

// staleSurfaceEvent reports whether a wl_pointer/wl_keyboard enter or leave
// event refers to a wl_surface that has already been destroyed. The generated
// go-wayland dispatchers look the proxy up and type-assert it unconditionally.
func (c *Client) staleSurfaceEvent(sender client.Proxy, opcode uint32, data []byte) bool {
	var guard bool
	switch sender.(type) {
	case *client.Pointer:
		guard = opcode == 0 || opcode == 1 // enter, leave
	case *client.Keyboard:
		guard = opcode == 1 || opcode == 2 // enter, leave; keymap is 0
	default:
		return false
	}
	if !guard || len(data) < 8 {
		return false
	}
	id := binary.LittleEndian.Uint32(data[4:8])
	c.WlLock()
	proxy := c.ctx.GetProxy(id)
	c.WlUnlock()
	if proxy == nil {
		return true
	}
	_, ok := proxy.(*client.Surface)
	return !ok
}

func (c *Client) Roundtrip() error {
	cb, err := c.display.Sync()
	if err != nil {
		return err
	}
	done := false
	cb.SetDoneHandler(func(client.CallbackDoneEvent) { done = true })
	for !done {
		if err := c.Dispatch(); err != nil {
			return err
		}
	}
	_ = cb.Destroy()
	return nil
}

func (c *Client) Close() error {
	c.WlLock()
	fds := c.pendingFDs
	c.pendingFDs = nil
	c.WlUnlock()
	for _, fd := range fds {
		_ = syscall.Close(fd)
	}
	if c.ctx == nil {
		return nil
	}
	return c.ctx.Close()
}
