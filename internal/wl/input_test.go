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
