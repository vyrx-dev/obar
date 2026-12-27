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

	pending         []global
	Globals         Globals
	seatCaps        atomic.Uint32
	bgEffectCaps    atomic.Uint32
	bgEffectGen     atomic.Uint64
	bgEffectRemoved atomic.Bool
	bgEffectName    uint32
	workspaceGlobal global
	workspaces      *workspaceSource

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
		return fmt.Errorf("wayland dispatch read: %w", err)
	}

	c.WlLock()
	if c.workspaces != nil && c.workspaces.dispatchLocked(senderID, opcode, fd, data) {
		c.WlUnlock()
		return nil
	}
	sender := c.ctx.GetProxy(senderID)
	c.WlUnlock()

	if sender == nil {
		// Events for an object destroyed after the compositor queued them are
		// legal. Drop them instead of aborting the loop.
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		return nil
	}
	if c.staleSurfaceEvent(sender, opcode, data) {
		// Pointer/keyboard enter and leave events embed a wl_surface proxy.
		// go-wayland dereferences it without a nil check, so an event that
		// races with surface destruction would panic inside its dispatcher.
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
		return nil
	}
	d, ok := sender.(client.Dispatcher)
	if !ok {
		return fmt.Errorf("wayland dispatch: sender id %d does not implement Dispatch", senderID)
	}
	d.Dispatch(opcode, fd, data)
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

func (c *Client) Close() error { return c.ctx.Close() }
