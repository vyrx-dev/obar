package wl

// Adapted from wlbar's pointer router (MIT, Copyright (c) 2026 Daniel Vigh).

import (
	"sync"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

// Linux input-event-codes button and key codes.
const (
	BtnLeft   uint32 = 0x110
	BtnRight  uint32 = 0x111
	BtnMiddle uint32 = 0x112

	KeyEscape    uint32 = 1
	KeyBackspace uint32 = 14
	KeyEnter     uint32 = 28
	KeyKpEnter   uint32 = 96
	KeyHome      uint32 = 102
	KeyPageUp    uint32 = 104
	KeyLeft      uint32 = 105
	KeyRight     uint32 = 106
	KeyEnd       uint32 = 107
	KeyPageDown  uint32 = 109
)

// ButtonHandler is called on a pointer button press or release on a registered
// surface. pressID identifies the left-press session, so a handler can ignore
// events queued before a newer press.
type ButtonHandler func(x, y int32, button uint32, pressID uint64)

// MotionHandler is called with the surface-local pointer position while a
// button press is held on the registered surface.
type MotionHandler func(x, y int32, pressID uint64)

// CancelHandler is called when the compositor ends the implicit pointer grab
// without a button release.
type CancelHandler func(pressID uint64)

// PointerHandlers groups the pointer callbacks for one surface. Press is also
// the click handler: module actions stay on press, so a drag never changes an
// existing battery, volume or recording click.
type PointerHandlers struct {
	Press   ButtonHandler
	Motion  MotionHandler
	Release ButtonHandler
	Cancel  CancelHandler
}

// HoverHandler is called on pointer motion over a registered surface without a
// button, and once with inside=false when the pointer leaves it.
type HoverHandler func(x, y int32, inside bool)

// AxisHandler is called when a vertical scroll gesture completes whole wheel
// notches on a registered surface. notches is positive for a scroll toward the
// end of the axis (down) and negative for a scroll toward the start (up).
type AxisHandler func(x, y int32, notches int)

// HorizontalAxisHandler is called when a horizontal scroll gesture completes
// whole wheel notches on a registered surface. notches keeps the compositor's
// signed direction; first is true only for the first nonzero delivery of the
// current gesture.
type HorizontalAxisHandler func(x, y int32, notches int, first bool)

// horizontalScrollIdleResetMs re-arms a new horizontal gesture after 180 ms of
// X inactivity for wheel or unmarked streams that send no axis_stop.
const horizontalScrollIdleResetMs uint32 = 180

// PointerRouter routes wl_pointer presses, drags and scrolls to per-surface
// handlers.
type PointerRouter struct {
	wlClient *Client
	pointer  *client.Pointer

	mu         sync.Mutex
	focused    *client.Surface
	lastX      int32
	lastY      int32
	handlers   map[*client.Surface]PointerHandlers
	scrollers  map[*client.Surface]AxisHandler
	xScrollers map[*client.Surface]HorizontalAxisHandler
	hoverers   map[*client.Surface]HoverHandler

	// dragSurface is the surface that received the left press. The implicit
	// grab keeps sending motion and the release here even when the pointer is
	// far outside the surface, so a leave while leftDown is the compositor
	// taking the pointer away, not a normal exit.
	dragSurface *client.Surface
	leftDown    bool
	pressID     uint64

	// Scroll state for the focused surface. A gesture can span many axis
	// events; only whole notches are reported, and the leftover travel is
	// dropped when the gesture ends or the pointer moves to another surface.
	scroll           scrollAccumulator
	scrollX          scrollAccumulator
	scrollTarget     *client.Surface
	scrollSource     uint32
	scrollXLastTime  uint32
	scrollXTimeKnown bool
}

func (r *PointerRouter) resetHorizontalScrollLocked() {
	r.scrollX.reset()
	r.scrollXLastTime = 0
	r.scrollXTimeKnown = false
}

func (r *PointerRouter) resetScrollLocked() {
	r.scroll.reset()
	r.resetHorizontalScrollLocked()
}

// enter records the focused surface and delivers the enter coordinates to the
// registered hover handler, so a bar can react without waiting for motion. A
// direct enter on another surface replaces the previous focus without a
// wl_pointer.leave in between, so the old surface is told once that the pointer
// left before the new one hears that it entered. Without that, a bar could
// stay hovered (and keep its tray drawer open) after focus moved to another
// monitor.
func (r *PointerRouter) enter(surface *client.Surface, x, y int32) {
	r.mu.Lock()
	prev := r.focused
	r.focused = surface
	r.lastX, r.lastY = x, y
	var prevHover HoverHandler
	var cancel CancelHandler
	pressID := r.pressID
	if prev != nil && prev != surface {
		prevHover = r.hoverers[prev]
		r.resetScrollLocked()
		r.scrollTarget = nil
		if r.leftDown && r.dragSurface == prev {
			cancel = r.handlers[prev].Cancel
			r.dragSurface = nil
			r.leftDown = false
		}
	}
	hover := r.hoverers[surface]
	r.mu.Unlock()
	if prevHover != nil {
		prevHover(0, 0, false)
	}
	if cancel != nil {
		cancel(pressID)
	}
	if hover != nil {
		hover(x, y, true)
	}
}

// leave clears focus, ends any scroll gesture and tells the hover handler that
// the pointer is outside before a pending drag cancel runs.
func (r *PointerRouter) leave(surface *client.Surface) {
	r.mu.Lock()
	if r.focused == surface {
		r.focused = nil
	}
	hover := r.hoverers[surface]
	r.resetScrollLocked()
	r.scrollTarget = nil
	var cancel CancelHandler
	pressID := r.pressID
	if r.leftDown && r.dragSurface == surface {
		cancel = r.handlers[surface].Cancel
		r.dragSurface = nil
		r.leftDown = false
	}
	r.mu.Unlock()
	if hover != nil {
		hover(0, 0, false)
	}
	if cancel != nil {
		cancel(pressID)
	}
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
		wlClient:   c,
		pointer:    pointer,
		handlers:   make(map[*client.Surface]PointerHandlers),
		scrollers:  make(map[*client.Surface]AxisHandler),
		xScrollers: make(map[*client.Surface]HorizontalAxisHandler),
		hoverers:   make(map[*client.Surface]HoverHandler),
	}
	pointer.SetEnterHandler(func(e client.PointerEnterEvent) {
		r.enter(e.Surface, int32(e.SurfaceX), int32(e.SurfaceY))
	})
	pointer.SetLeaveHandler(func(e client.PointerLeaveEvent) {
		r.leave(e.Surface)
	})
	pointer.SetMotionHandler(func(e client.PointerMotionEvent) {
		r.mu.Lock()
		r.lastX = int32(e.SurfaceX)
		r.lastY = int32(e.SurfaceY)
		x, y := r.lastX, r.lastY
		pressID := r.pressID
		var handler MotionHandler
		if r.dragSurface != nil {
			handler = r.handlers[r.dragSurface].Motion
		}
		hover := r.hoverers[r.focused]
		r.mu.Unlock()
		if handler != nil {
			handler(x, y, pressID)
		}
		if hover != nil {
			hover(x, y, true)
		}
	})
	pointer.SetButtonHandler(func(e client.PointerButtonEvent) {
		if e.State == 1 {
			r.mu.Lock()
			focused := r.focused
			x, y := r.lastX, r.lastY
			var handler ButtonHandler
			if focused != nil {
				handler = r.handlers[focused].Press
			}
			if e.Button == BtnLeft && focused != nil {
				r.pressID++
				r.dragSurface = focused
				r.leftDown = true
			}
			pressID := r.pressID
			r.mu.Unlock()
			if handler != nil {
				handler(x, y, e.Button, pressID)
			}
			return
		}
		r.mu.Lock()
		drag := r.dragSurface
		var handler ButtonHandler
		if e.Button == BtnLeft && drag != nil {
			handler = r.handlers[drag].Release
			r.dragSurface = nil
			r.leftDown = false
		}
		x, y := r.lastX, r.lastY
		pressID := r.pressID
		r.mu.Unlock()
		if handler != nil {
			handler(x, y, e.Button, pressID)
		}
	})
	pointer.SetAxisHandler(func(e client.PointerAxisEvent) {
		r.handleAxisEvent(e.Axis, e.Value, e.Time)
	})
	// A source change starts a new gesture: a wheel notch after a finger swipe
	// must not inherit that swipe's leftover travel.
	pointer.SetAxisSourceHandler(func(e client.PointerAxisSourceEvent) {
		r.handleAxisSource(e.AxisSource)
	})
	// axis_stop ends a gesture (touchpads and kinetic scroll send it), so the
	// partial travel that never reached a notch is dropped.
	pointer.SetAxisStopHandler(func(e client.PointerAxisStopEvent) {
		r.handleAxisStop(e.Axis)
	})
	return r, nil
}

func (r *PointerRouter) handleAxisSource(source uint32) {
	r.mu.Lock()
	if source != r.scrollSource {
		r.resetScrollLocked()
		r.scrollTarget = nil
		r.scrollSource = source
	}
	r.mu.Unlock()
}

func (r *PointerRouter) handleAxisStop(axis uint32) {
	switch axis {
	case uint32(client.PointerAxisVerticalScroll):
		r.mu.Lock()
		r.scroll.reset()
		r.mu.Unlock()
	case uint32(client.PointerAxisHorizontalScroll):
		r.mu.Lock()
		r.resetHorizontalScrollLocked()
		r.mu.Unlock()
	}
}

// handleAxisEvent routes one wheel axis value to the focused surface. Vertical
// and horizontal scroll remain independent gestures on the same surface.
func (r *PointerRouter) handleAxisEvent(axis uint32, value float64, eventTime uint32) {
	if value == 0 {
		return
	}
	horizontal := false
	var acc *scrollAccumulator
	switch axis {
	case uint32(client.PointerAxisVerticalScroll):
		acc = &r.scroll
	case uint32(client.PointerAxisHorizontalScroll):
		acc = &r.scrollX
		horizontal = true
	default:
		return
	}
	r.mu.Lock()
	focused := r.focused
	x, y := r.lastX, r.lastY
	var handler AxisHandler
	var xHandler HorizontalAxisHandler
	if focused != nil {
		if horizontal {
			xHandler = r.xScrollers[focused]
		} else {
			handler = r.scrollers[focused]
		}
	}
	if handler == nil && xHandler == nil {
		if horizontal {
			r.resetHorizontalScrollLocked()
		} else {
			acc.reset()
		}
		r.mu.Unlock()
		return
	}
	if r.scrollTarget != focused {
		r.resetScrollLocked()
		r.scrollTarget = focused
	}
	if horizontal && r.scrollSource != uint32(client.PointerAxisSourceFinger) {
		if r.scrollXTimeKnown && uint32(eventTime-r.scrollXLastTime) >= horizontalScrollIdleResetMs {
			r.scrollX.reset()
		}
		r.scrollXLastTime = eventTime
		r.scrollXTimeKnown = true
	}
	var notches int
	var first bool
	if horizontal {
		notches, first = acc.addFirst(value)
	} else {
		notches = acc.add(value)
	}
	r.mu.Unlock()
	if notches != 0 {
		if horizontal {
			xHandler(x, y, notches, first)
		} else {
			handler(x, y, notches)
		}
	}
}

// OnHorizontalScroll registers the horizontal wheel handler for a surface. A
// nil handler removes it. Existing vertical wheel routing is untouched.
func (r *PointerRouter) OnHorizontalScroll(surface *client.Surface, handler HorizontalAxisHandler) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.xScrollers, surface)
		return
	}
	r.xScrollers[surface] = handler
}

func (r *PointerRouter) On(surface *client.Surface, handler ButtonHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.handlers, surface)
		if r.dragSurface == surface {
			r.dragSurface = nil
			r.leftDown = false
		}
		return
	}
	handlers := r.handlers[surface]
	handlers.Press = handler
	r.handlers[surface] = handlers
}

// OnPointer registers all pointer callbacks for a surface, replacing any
// previous handlers for it.
func (r *PointerRouter) OnPointer(surface *client.Surface, handlers PointerHandlers) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[surface] = handlers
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

// OnHover registers the hover handler for a surface. A nil handler removes it.
func (r *PointerRouter) OnHover(surface *client.Surface, handler HoverHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if handler == nil {
		delete(r.hoverers, surface)
		return
	}
	r.hoverers[surface] = handler
}

func (r *PointerRouter) Forget(surface *client.Surface) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.handlers, surface)
	delete(r.scrollers, surface)
	delete(r.xScrollers, surface)
	delete(r.hoverers, surface)
	r.resetScrollLocked()
	r.scrollTarget = nil
	if r.focused == surface {
		r.focused = nil
	}
	if r.dragSurface == surface {
		r.dragSurface = nil
		r.leftDown = false
	}
}

func (r *PointerRouter) Close() {
	if r == nil {
		return
	}
	if r.wlClient != nil {
		r.wlClient.WlLock()
		defer r.wlClient.WlUnlock()
	}
	if r.pointer != nil {
		_ = r.pointer.Release()
		r.pointer = nil
	}
}

// KeyHandler is called on a keyboard key press on a registered surface. Rune
// is the layout text for printable keys and 0 for special keys.
type KeyHandler func(event KeyEvent)

// KeyEvent is one key press with its layout text, if any, and the effective
// modifier flags resolved by XKB at the moment of the press.
type KeyEvent struct {
	Key  uint32
	Rune rune
	Ctrl bool
	Alt  bool
	Logo bool
}

// KeyboardRouter routes wl_keyboard presses to per-surface handlers.
type KeyboardRouter struct {
	wlClient *Client
	keyboard *client.Keyboard

	mu       sync.Mutex
	focused  *client.Surface
	handlers map[*client.Surface]KeyHandler
	xkb      *xkbState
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
		wlClient: c,
		keyboard: keyboard,
		handlers: make(map[*client.Surface]KeyHandler),
		xkb:      newXKBState(),
	}
	keyboard.SetKeymapHandler(func(e client.KeyboardKeymapEvent) {
		if e.Fd >= 0 {
			data := readKeymap(e.Fd, e.Size)
			r.mu.Lock()
			xkb := r.xkb
			r.mu.Unlock()
			if xkb != nil {
				xkb.setKeymap(data)
			}
		}
	})
	keyboard.SetModifiersHandler(func(e client.KeyboardModifiersEvent) {
		r.mu.Lock()
		xkb := r.xkb
		r.mu.Unlock()
		if xkb != nil {
			xkb.updateModifiers(e.ModsDepressed, e.ModsLatched, e.ModsLocked, e.Group)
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
		xkb := r.xkb
		r.mu.Unlock()
		if handler != nil {
			event := KeyEvent{Key: e.Key}
			if xkb != nil {
				event.Rune, event.Ctrl, event.Alt, event.Logo = xkb.resolveKey(e.Key)
			}
			handler(event)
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

// Focused reports whether the surface currently owns keyboard focus, so a
// caller can skip re-requesting it and never drop a keystroke mid-typing.
func (r *KeyboardRouter) Focused(surface *client.Surface) bool {
	if r == nil || surface == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.focused == surface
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
	if r == nil {
		return
	}
	if r.wlClient != nil {
		r.wlClient.WlLock()
		if r.keyboard != nil {
			_ = r.keyboard.Release()
			r.keyboard = nil
		}
		r.wlClient.WlUnlock()
	} else if r.keyboard != nil {
		_ = r.keyboard.Release()
		r.keyboard = nil
	}
	r.mu.Lock()
	xkb := r.xkb
	r.xkb = nil
	r.mu.Unlock()
	if xkb != nil {
		xkb.close()
	}
}
