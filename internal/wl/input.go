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

// AxisHandler is called when a vertical scroll gesture completes whole wheel
// notches on a registered surface. notches is positive for a scroll toward the
// end of the axis (down) and negative for a scroll toward the start (up).
type AxisHandler func(x, y int32, notches int)

// PointerRouter routes wl_pointer presses and scrolls to per-surface handlers.
type PointerRouter struct {
	pointer *client.Pointer

	mu        sync.Mutex
	focused   *client.Surface
	lastX     int32
	lastY     int32
	handlers  map[*client.Surface]ButtonHandler
	scrollers map[*client.Surface]AxisHandler

	// Scroll state for the focused surface. A gesture can span many axis
	// events; only whole notches are reported, and the leftover travel is
	// dropped when the gesture ends or the pointer moves to another surface.
	scroll       scrollAccumulator
	scrollTarget *client.Surface
	scrollSource uint32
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
		pointer:   pointer,
		handlers:  make(map[*client.Surface]ButtonHandler),
		scrollers: make(map[*client.Surface]AxisHandler),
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
		r.scroll.reset()
		r.scrollTarget = nil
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
	pointer.SetAxisHandler(func(e client.PointerAxisEvent) {
		// Horizontal scroll and zero-delta smooth scroll frames are ignored;
		// only vertical travel can become a volume notch.
		if e.Axis != uint32(client.PointerAxisVerticalScroll) || e.Value == 0 {
			return
		}
		r.mu.Lock()
		focused := r.focused
		x, y := r.lastX, r.lastY
		var handler AxisHandler
		if focused != nil {
			handler = r.scrollers[focused]
		}
		if handler == nil {
			r.scroll.reset()
			r.scrollTarget = nil
			r.mu.Unlock()
			return
		}
		if r.scrollTarget != focused {
			r.scroll.reset()
			r.scrollTarget = focused
		}
		notches := r.scroll.add(e.Value)
		r.mu.Unlock()
		if notches != 0 {
			handler(x, y, notches)
		}
	})
	// A source change starts a new gesture: a wheel notch after a finger swipe
	// must not inherit that swipe's leftover travel.
	pointer.SetAxisSourceHandler(func(e client.PointerAxisSourceEvent) {
		r.mu.Lock()
		if e.AxisSource != r.scrollSource {
			r.scroll.reset()
			r.scrollSource = e.AxisSource
		}
		r.mu.Unlock()
	})
	// axis_stop ends a gesture (touchpads and kinetic scroll send it), so the
	// partial travel that never reached a notch is dropped.
	pointer.SetAxisStopHandler(func(e client.PointerAxisStopEvent) {
		if e.Axis != uint32(client.PointerAxisVerticalScroll) {
			return
		}
		r.mu.Lock()
		r.scroll.reset()
		r.mu.Unlock()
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

// OnScroll registers the vertical scroll handler for a surface. A nil handler
// removes it.
func (r *PointerRouter) OnScroll(surface *client.Surface, handler AxisHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.scrollers, surface)
		return
	}
	r.scrollers[surface] = handler
}

func (r *PointerRouter) Forget(surface *client.Surface) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.handlers, surface)
	delete(r.scrollers, surface)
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
