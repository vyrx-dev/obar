package wl

// Adapted from wlbar's pointer router (MIT, Copyright (c) 2026 Daniel Vigh).

import (
	"sync"
	"syscall"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

// Linux input-event-codes button codes.
const (
	BtnLeft   uint32 = 0x110
	BtnRight  uint32 = 0x111
	BtnMiddle uint32 = 0x112
)

// ButtonHandler is called on a pointer button press on a registered surface.
type ButtonHandler func(x, y int32, button uint32)

// PointerRouter routes wl_pointer presses to per-surface handlers.
type PointerRouter struct {
	pointer *client.Pointer

	mu       sync.Mutex
	focused  *client.Surface
	lastX    int32
	lastY    int32
	handlers map[*client.Surface]ButtonHandler
}

func NewPointer(c *Client) (*PointerRouter, error) {
	if c.Globals.Seat == nil || !c.SeatHasPointer() {
		return nil, nil
	}
	c.WlLock()
	pointer, err := c.Globals.Seat.GetPointer()
	c.WlUnlock()
	if err != nil {
		return nil, err
	}
	r := &PointerRouter{
		pointer:  pointer,
		handlers: make(map[*client.Surface]ButtonHandler),
	}
	pointer.SetEnterHandler(func(e client.PointerEnterEvent) {
		r.mu.Lock()
		r.focused = e.Surface
		r.lastX = int32(e.SurfaceX)
		r.lastY = int32(e.SurfaceY)
		r.mu.Unlock()
	})
	pointer.SetLeaveHandler(func(e client.PointerLeaveEvent) {
		r.mu.Lock()
		if r.focused == e.Surface {
			r.focused = nil
		}
		r.mu.Unlock()
	})
	pointer.SetMotionHandler(func(e client.PointerMotionEvent) {
		r.mu.Lock()
		r.lastX = int32(e.SurfaceX)
		r.lastY = int32(e.SurfaceY)
		r.mu.Unlock()
	})
	pointer.SetButtonHandler(func(e client.PointerButtonEvent) {
		if e.State != 1 {
			return
		}
		r.mu.Lock()
		focused := r.focused
		x, y := r.lastX, r.lastY
		var handler ButtonHandler
		if focused != nil {
			handler = r.handlers[focused]
		}
		r.mu.Unlock()
		if handler != nil {
			handler(x, y, e.Button)
		}
	})
	return r, nil
}

func (r *PointerRouter) On(surface *client.Surface, handler ButtonHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.handlers, surface)
		return
	}
	r.handlers[surface] = handler
}

func (r *PointerRouter) Forget(surface *client.Surface) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.handlers, surface)
	if r.focused == surface {
		r.focused = nil
	}
}

func (r *PointerRouter) Close() {
	if r != nil && r.pointer != nil {
		_ = r.pointer.Release()
	}
}

// KeyHandler is called on a keyboard key press on a registered surface.
type KeyHandler func(key uint32)

// KeyboardRouter routes wl_keyboard presses to per-surface handlers.
type KeyboardRouter struct {
	keyboard *client.Keyboard

	mu       sync.Mutex
	focused  *client.Surface
	handlers map[*client.Surface]KeyHandler
}

func NewKeyboard(c *Client) (*KeyboardRouter, error) {
	if c.Globals.Seat == nil || !c.SeatHasKeyboard() {
		return nil, nil
	}
	c.WlLock()
	keyboard, err := c.Globals.Seat.GetKeyboard()
	c.WlUnlock()
	if err != nil {
		return nil, err
	}
	r := &KeyboardRouter{
		keyboard: keyboard,
		handlers: make(map[*client.Surface]KeyHandler),
	}
	// The bar never needs the keymap; close the fd so it does not leak. The
	// generated dispatcher does this only when no handler is installed.
	keyboard.SetKeymapHandler(func(e client.KeyboardKeymapEvent) {
		if e.Fd >= 0 {
			_ = syscall.Close(e.Fd)
		}
	})
	keyboard.SetEnterHandler(func(e client.KeyboardEnterEvent) {
		r.mu.Lock()
		r.focused = e.Surface
		r.mu.Unlock()
	})
	keyboard.SetLeaveHandler(func(e client.KeyboardLeaveEvent) {
		r.mu.Lock()
		if r.focused == e.Surface {
			r.focused = nil
		}
		r.mu.Unlock()
	})
	keyboard.SetKeyHandler(func(e client.KeyboardKeyEvent) {
		if e.State != 1 {
			return
		}
		r.mu.Lock()
		focused := r.focused
		var handler KeyHandler
		if focused != nil {
			handler = r.handlers[focused]
		}
		r.mu.Unlock()
		if handler != nil {
			handler(e.Key)
		}
	})
	return r, nil
}

func (r *KeyboardRouter) On(surface *client.Surface, handler KeyHandler) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.handlers, surface)
		return
	}
	r.handlers[surface] = handler
}

func (r *KeyboardRouter) Forget(surface *client.Surface) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.handlers, surface)
	if r.focused == surface {
		r.focused = nil
	}
}

func (r *KeyboardRouter) Close() {
	if r != nil && r.keyboard != nil {
		_ = r.keyboard.Release()
	}
}
