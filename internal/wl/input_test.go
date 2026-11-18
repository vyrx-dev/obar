package wl

import (
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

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
