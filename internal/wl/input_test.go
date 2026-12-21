package wl

import (
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

func TestPointerEnterAndLeaveDeliverHover(t *testing.T) {
	surface := &client.Surface{}
	r := &PointerRouter{hoverers: make(map[*client.Surface]HoverHandler)}
	type hoverEvent struct {
		x, y   int32
		inside bool
	}
	var events []hoverEvent
	r.OnHover(surface, func(x, y int32, inside bool) {
		events = append(events, hoverEvent{x, y, inside})
	})

	r.enter(surface, 12, 7)
	if len(events) != 1 || events[0] != (hoverEvent{12, 7, true}) {
		t.Fatalf("enter hover = %+v, want (12,7,true)", events)
	}
	r.leave(surface)
	if len(events) != 2 || events[1] != (hoverEvent{0, 0, false}) {
		t.Fatalf("leave hover = %+v, want (0,0,false)", events)
	}

	r.OnHover(surface, nil)
	r.enter(surface, 4, 4)
	r.leave(surface)
	if len(events) != 2 {
		t.Fatalf("unregistered hover still fired: %+v", events)
	}
}

func TestPointerEnterOnAnotherSurfaceLeavesThePreviousOneFirst(t *testing.T) {
	first := &client.Surface{}
	second := &client.Surface{}
	r := &PointerRouter{hoverers: make(map[*client.Surface]HoverHandler)}
	type hoverEvent struct {
		surface string
		x, y    int32
		inside  bool
	}
	var events []hoverEvent
	r.OnHover(first, func(x, y int32, inside bool) {
		events = append(events, hoverEvent{"first", x, y, inside})
	})
	r.OnHover(second, func(x, y int32, inside bool) {
		events = append(events, hoverEvent{"second", x, y, inside})
	})

	r.enter(first, 10, 4)
	r.enter(second, 30, 6)
	want := []hoverEvent{
		{"first", 10, 4, true},
		{"first", 0, 0, false},
		{"second", 30, 6, true},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("event %d = %+v, want %+v (all %+v)", i, events[i], want[i], events)
		}
	}

	// Re-entering the same surface must not synthesize a leave for it.
	events = nil
	r.enter(second, 31, 7)
	if len(events) != 1 || events[0] != (hoverEvent{"second", 31, 7, true}) {
		t.Fatalf("same-surface enter = %+v, want one enter", events)
	}
}

func TestKeyboardRouterFocused(t *testing.T) {
	var router *KeyboardRouter
	if router.Focused(&client.Surface{}) {
		t.Fatal("nil router reported focus")
	}

	surface := &client.Surface{}
	r := &KeyboardRouter{}
	if r.Focused(surface) {
		t.Fatal("router with no focus reported one")
	}
	r.focused = surface
	if !r.Focused(surface) {
		t.Fatal("focused surface not reported")
	}
	if r.Focused(&client.Surface{}) {
		t.Fatal("unfocused surface reported as focused")
	}
	if r.Focused(nil) {
		t.Fatal("nil surface reported as focused")
	}
}

func TestPointerRouterHorizontalScrollOptInAndAxisIndependence(t *testing.T) {
	surface := &client.Surface{}
	r := &PointerRouter{
		handlers:   make(map[*client.Surface]PointerHandlers),
		scrollers:  make(map[*client.Surface]AxisHandler),
		xScrollers: make(map[*client.Surface]AxisHandler),
		hoverers:   make(map[*client.Surface]HoverHandler),
	}
	r.focused = surface
	var vertical, horizontal []int
	r.OnScroll(surface, func(x, y int32, notches int) {
		vertical = append(vertical, notches)
	})
	// Horizontal wheel events do nothing until a handler opts in.
	r.scroll.remainder = 10
	r.scrollX.remainder = 10
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15)
	if len(horizontal) != 0 || len(vertical) != 0 {
		t.Fatalf("unopted horizontal scroll fired handlers: vertical=%v horizontal=%v", vertical, horizontal)
	}
	if r.scroll.remainder != 10 || r.scrollX.remainder != 0 {
		t.Fatalf("axis independence after unhandled horizontal: vertical=%v horizontal=%v", r.scroll.remainder, r.scrollX.remainder)
	}
	r.OnHorizontalScroll(surface, func(x, y int32, notches int) {
		horizontal = append(horizontal, notches)
	})
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 15)
	if len(vertical) != 1 || vertical[0] != 1 {
		t.Fatalf("vertical notches = %v, want [1]", vertical)
	}
	if len(horizontal) != 0 || r.scrollX.remainder != 10 {
		t.Fatalf("vertical event disturbed horizontal remainder: handler=%v remainder=%v", horizontal, r.scrollX.remainder)
	}
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5)
	if len(horizontal) != 1 || horizontal[0] != 1 {
		t.Fatalf("horizontal notches = %v, want [1]", horizontal)
	}
	if len(vertical) != 1 {
		t.Fatalf("horizontal event fired vertical handler: %v", vertical)
	}
	// Removing the opt-in handler stops delivery again.
	r.OnHorizontalScroll(surface, nil)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15)
	if len(horizontal) != 1 {
		t.Fatalf("removed horizontal handler still fired: %v", horizontal)
	}
}

func TestPointerRouterResetsScrollRemaindersOnFocusLeaveAndForget(t *testing.T) {
	first := &client.Surface{}
	second := &client.Surface{}
	r := &PointerRouter{
		handlers:   make(map[*client.Surface]PointerHandlers),
		scrollers:  make(map[*client.Surface]AxisHandler),
		xScrollers: make(map[*client.Surface]AxisHandler),
		hoverers:   make(map[*client.Surface]HoverHandler),
	}
	r.enter(first, 0, 0)
	r.scroll.remainder, r.scrollX.remainder = 7, 8
	r.enter(second, 0, 0)
	if r.scroll.remainder != 0 || r.scrollX.remainder != 0 {
		t.Fatalf("focus switch kept remainders: vertical=%v horizontal=%v", r.scroll.remainder, r.scrollX.remainder)
	}
	r.scroll.remainder, r.scrollX.remainder = 7, 8
	r.leave(second)
	if r.scroll.remainder != 0 || r.scrollX.remainder != 0 {
		t.Fatalf("leave kept remainders: vertical=%v horizontal=%v", r.scroll.remainder, r.scrollX.remainder)
	}
	r.scroll.remainder, r.scrollX.remainder = 7, 8
	r.Forget(second)
	if r.scroll.remainder != 0 || r.scrollX.remainder != 0 {
		t.Fatalf("Forget kept remainders: vertical=%v horizontal=%v", r.scroll.remainder, r.scrollX.remainder)
	}
	if _, ok := r.xScrollers[second]; ok {
		t.Fatal("Forget retained horizontal handler")
	}
}

func TestKeyboardOnDemandCapabilityAndModifierGroupSignature(t *testing.T) {
	if (&Client{}).SupportsKeyboardOnDemand() {
		t.Fatal("version 0 client reported on-demand keyboard support")
	}
	client3 := &Client{}
	client3.Globals.LayerShellVersion = 3
	if client3.SupportsKeyboardOnDemand() {
		t.Fatal("layer-shell v3 reported on-demand keyboard support")
	}
	client4 := &Client{}
	client4.Globals.LayerShellVersion = 4
	if !client4.SupportsKeyboardOnDemand() {
		t.Fatal("layer-shell v4 did not report on-demand keyboard support")
	}
	if (*Client)(nil).SupportsKeyboardOnDemand() {
		t.Fatal("nil client reported on-demand support")
	}
	// Modifier group propagation and nil-state resolution stay safe.
	var state xkbState
	state.updateModifiers(0, 0, 0, 1)
	if r, ctrl, alt, logo := state.resolveKey(30); r != 0 || ctrl || alt || logo {
		t.Fatalf("nil XKB state resolved key: %q %v %v %v", r, ctrl, alt, logo)
	}
}
