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
