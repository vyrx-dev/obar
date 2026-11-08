package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See LICENSE.wlbar.

import (
	"fmt"
	"os"
	"sync"
	"syscall"

	"github.com/rajveermalviya/go-wayland/wayland/client"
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

	pending []global
	Globals Globals

	outputsMu    sync.Mutex
	outputEvents chan OutputEvent

	live bool
}

func (c *Client) WlLock()   { c.wlMu.Lock() }
func (c *Client) WlUnlock() { c.wlMu.Unlock() }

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
		fmt.Fprintf(os.Stderr, "obar: wl_display protocol error: object_id=%d code=%d message=%q\n",
			e.ObjectId, e.Code, e.Message)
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
	d, ok := sender.(client.Dispatcher)
	if !ok {
		return fmt.Errorf("wayland dispatch: sender id %d does not implement Dispatch", senderID)
	}
	d.Dispatch(opcode, fd, data)
	return nil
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
