package wl

import (
	"slices"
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

func newTestPointerRouter(surface *client.Surface) *PointerRouter {
	r := &PointerRouter{
		handlers:   make(map[*client.Surface]PointerHandlers),
		scrollers:  make(map[*client.Surface]AxisHandler),
		xScrollers: make(map[*client.Surface]AxisHandler),
		hoverers:   make(map[*client.Surface]HoverHandler),
	}
	r.focused = surface
	return r
}

func TestPointerRouterHorizontalScrollOptInAndAxisIndependence(t *testing.T) {
	surface := &client.Surface{}
	r := newTestPointerRouter(surface)
	type horizontalEvent struct {
		notches int
		first   bool
	}
	var vertical []int
	var horizontal []horizontalEvent
	r.OnScroll(surface, func(_, _ int32, e ScrollEvent) {
		vertical = append(vertical, e.Notches)
	})
	// Horizontal wheel events do nothing until a handler opts in.
	r.gesture.vertical.remainder = 10
	r.gesture.horizontal.remainder = 10
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1000)
	if len(horizontal) != 0 || len(vertical) != 0 {
		t.Fatalf("unopted horizontal scroll fired handlers: vertical=%v horizontal=%v", vertical, horizontal)
	}
	if r.gesture.vertical.remainder != 10 || r.gesture.horizontal.remainder != 0 {
		t.Fatalf("axis independence after unhandled horizontal: vertical=%v horizontal=%v", r.gesture.vertical.remainder, r.gesture.horizontal.remainder)
	}
	r.OnHorizontalScroll(surface, func(_, _ int32, e ScrollEvent) {
		horizontal = append(horizontal, horizontalEvent{e.Notches, e.First})
	})
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 1000)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 15, 1000)
	if len(vertical) != 1 || vertical[0] != 1 {
		t.Fatalf("vertical notches = %v, want [1]", vertical)
	}
	if len(horizontal) != 0 || r.gesture.horizontal.remainder != 10 {
		t.Fatalf("vertical event disturbed horizontal remainder: handler=%v remainder=%v", horizontal, r.gesture.horizontal.remainder)
	}
	// 10+5 completes one notch and marks the first delivery of the gesture.
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5, 1000)
	if len(horizontal) != 1 || horizontal[0] != (horizontalEvent{1, true}) {
		t.Fatalf("horizontal notches = %v, want [{1 true}]", horizontal)
	}
	if len(vertical) != 1 {
		t.Fatalf("horizontal event fired vertical handler: %v", vertical)
	}
	// Later deliveries in the same gesture keep first false, including a
	// reversed tail; ±45 delivers three notches in one callback.
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), -45, 1010)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 45, 1020)
	want := []horizontalEvent{{1, true}, {-3, false}, {3, false}}
	if len(horizontal) != len(want) || horizontal[1] != want[1] || horizontal[2] != want[2] {
		t.Fatalf("horizontal sequence = %v, want %v", horizontal, want)
	}
	// Horizontal stop ends the gesture: the next notch is first again.
	r.handleAxisStop(uint32(client.PointerAxisHorizontalScroll))
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1020)
	if got := horizontal[len(horizontal)-1]; got != (horizontalEvent{1, true}) {
		t.Fatalf("delivery after horizontal stop = %v, want {1 true}", got)
	}
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 1030)
	if r.gesture.horizontal.remainder != 10 {
		t.Fatalf("subthreshold horizontal remainder = %v, want 10", r.gesture.horizontal.remainder)
	}
	// Removing the opt-in handler stops delivery again.
	r.OnHorizontalScroll(surface, nil)
	before := len(horizontal)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1030)
	if len(horizontal) != before {
		t.Fatalf("removed horizontal handler still fired: %v", horizontal)
	}
	if r.gesture.horizontal.remainder != 0 {
		t.Fatalf("unhandled horizontal scroll kept remainder %v", r.gesture.horizontal.remainder)
	}
}

func TestPointerRouterHorizontalIdleGapStopAndVerticalIndependence(t *testing.T) {
	surface := &client.Surface{}
	r := newTestPointerRouter(surface)
	type event struct {
		notches int
		first   bool
	}
	var horizontal []event
	var vertical []int
	r.OnHorizontalScroll(surface, func(_, _ int32, e ScrollEvent) {
		horizontal = append(horizontal, event{e.Notches, e.First})
	})
	r.OnScroll(surface, func(_, _ int32, e ScrollEvent) { vertical = append(vertical, e.Notches) })

	// First notch marks first; 100 ms later a subthreshold delta keeps the same
	// gesture. A 200 ms gap drops the stale remainder and re-arms first.
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1000)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 1100)
	if r.gesture.horizontal.remainder != 10 || r.gesture.horizontal.firstDelivered != true {
		t.Fatalf("same-gesture state remainder=%v first=%v", r.gesture.horizontal.remainder, r.gesture.horizontal.firstDelivered)
	}
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 1300)
	if r.gesture.horizontal.remainder != 10 || r.gesture.horizontal.firstDelivered {
		t.Fatalf("idle gap state remainder=%v first=%v, want remainder 10 and rearmed", r.gesture.horizontal.remainder, r.gesture.horizontal.firstDelivered)
	}
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5, 1310)
	if got := horizontal[len(horizontal)-1]; got != (event{1, true}) {
		t.Fatalf("delivery after idle rearm = %v, want first", got)
	}
	// Exactly 180 ms also re-arms; uint32 timestamp wrap subtraction works.
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, ^uint32(0)-10)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 169) // wraps: gap 180
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5, 169)
	if got := horizontal[len(horizontal)-1]; got.notches != 1 || !got.first {
		t.Fatalf("wrapped idle boundary delivery = %v, want first", got)
	}
	// Vertical events and a vertical stop never clear horizontal gesture state.
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 10, 200)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 10, 200)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 5, 200)
	if len(vertical) != 1 || vertical[0] != 1 {
		t.Fatalf("vertical 10+5 = %v, want [1]", vertical)
	}
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 10, 200)
	r.handleAxisStop(uint32(client.PointerAxisVerticalScroll))
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 5, 200)
	if len(vertical) != 1 {
		t.Fatalf("vertical stop kept partial vertical remainder: %v", vertical)
	}
	if r.gesture.horizontal.remainder != 10 {
		t.Fatalf("vertical stop cleared horizontal remainder: %v", r.gesture.horizontal.remainder)
	}
	// Source change clears both directions and rearms first.
	r.handleAxisSource(1)
	if r.gesture.vertical.remainder != 0 || r.gesture.horizontal.remainder != 0 || r.gesture.horizontal.firstDelivered {
		t.Fatalf("source change kept scroll state: %+v", r)
	}
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 200)
	if got := horizontal[len(horizontal)-1]; !got.first {
		t.Fatalf("delivery after source change = %v, want first", got)
	}
}

func TestPointerRouterHorizontalFingerPauseAndWheelInitialIdleGap(t *testing.T) {
	// Unmarked notches 200 ms apart from a fresh focus both start gestures.
	surface := &client.Surface{}
	r := newTestPointerRouter(surface)
	var wheelFirst []bool
	r.OnHorizontalScroll(surface, func(_, _ int32, e ScrollEvent) {
		wheelFirst = append(wheelFirst, e.First)
	})
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 100)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 300)
	if len(wheelFirst) != 2 || !wheelFirst[0] || !wheelFirst[1] {
		t.Fatalf("wheel 200ms apart first = %v, want [true true]", wheelFirst)
	}

	// A finger gesture paused >180 ms before axis_stop must NOT
	// re-arm a second first=true on a reversed tail; axis_stop re-arms it.
	r2 := newTestPointerRouter(surface)
	type ev struct {
		notches int
		first   bool
	}
	var finger []ev
	r2.OnHorizontalScroll(surface, func(_, _ int32, e ScrollEvent) {
		finger = append(finger, ev{e.Notches, e.First})
	})
	r2.handleAxisSource(uint32(client.PointerAxisSourceFinger))
	r2.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 100)
	r2.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), -15, 400)
	if len(finger) != 2 || !finger[0].first || finger[1].first {
		t.Fatalf("paused finger swipe events = %v, want [{1 true} {-1 false}]", finger)
	}
	r2.handleAxisStop(uint32(client.PointerAxisHorizontalScroll))
	r2.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), -15, 420)
	if len(finger) != 3 || !finger[2].first {
		t.Fatalf("finger swipe after axis_stop = %v, want third first=true", finger)
	}
}

func TestPointerRouterForgetUnrelatedSurfaceDuringFingerSwipe(t *testing.T) {
	bar, toast := &client.Surface{}, &client.Surface{}
	r := newTestPointerRouter(bar)
	var first []bool
	r.OnHorizontalScroll(bar, func(_, _ int32, e ScrollEvent) {
		first = append(first, e.First)
	})
	var vertical int
	r.OnScroll(bar, func(_, _ int32, e ScrollEvent) { vertical += e.Notches })
	x, y := uint32(client.PointerAxisHorizontalScroll), uint32(client.PointerAxisVerticalScroll)
	r.handleAxisSource(uint32(client.PointerAxisSourceFinger))
	r.handleAxisEvent(x, 25, 100)
	r.handleAxisEvent(y, 10, 110)
	r.Forget(toast)
	r.handleAxisEvent(y, 5, 120)
	r.handleAxisStop(y)
	r.handleAxisEvent(x, 5, 400)
	r.handleAxisStop(x)
	r.handleAxisEvent(x, 15, 410)
	if !slices.Equal(first, []bool{true, false, true}) || vertical != 1 {
		t.Fatalf("first = %v, vertical = %d, want [true false true], 1", first, vertical)
	}
}

func TestPointerRouterUnmarkedAfterFingerGesture(t *testing.T) {
	for _, boundary := range []string{"stop", "leave", "focus change", "forget"} {
		t.Run(boundary, func(t *testing.T) {
			surface, next := &client.Surface{}, &client.Surface{}
			r := newTestPointerRouter(surface)
			var first []bool
			handler := func(_, _ int32, e ScrollEvent) { first = append(first, e.First) }
			r.OnHorizontalScroll(surface, handler)
			r.OnScroll(surface, handler)
			x, y := uint32(client.PointerAxisHorizontalScroll), uint32(client.PointerAxisVerticalScroll)
			r.handleAxisSource(uint32(client.PointerAxisSourceFinger))
			r.handleAxisEvent(x, 25, 100)
			r.handleAxisEvent(y, 10, 110)
			switch boundary {
			case "stop":
				r.handleAxisStop(y)
				r.handleAxisStop(x)
			case "leave":
				r.leave(surface)
				r.enter(surface, 0, 0)
			case "focus change":
				r.enter(next, 0, 0)
				r.OnHorizontalScroll(next, handler)
			case "forget":
				r.Forget(surface)
				if r.xScrollers[surface] != nil || r.scrollers[surface] != nil {
					t.Fatal("forgotten surface retained scroll handlers")
				}
				r.enter(surface, 0, 0)
				r.OnHorizontalScroll(surface, handler)
			}
			if r.gesture != (ScrollGesture{}) {
				t.Fatalf("gesture survived boundary: %+v", r.gesture)
			}
			r.handleAxisEvent(x, 15, 120)
			r.handleAxisEvent(x, 15, 320)
			if !slices.Equal(first, []bool{true, true, true}) {
				t.Fatalf("first = %v, want [true true true]", first)
			}
		})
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

func TestPointerRouterFingerBoundariesAndDiagonalCrossing(t *testing.T) {
	surface := &client.Surface{}
	r := newTestPointerRouter(surface)
	type hEvent struct {
		notches int
		first   bool
	}
	var vertical []int
	var horizontal []hEvent
	r.OnScroll(surface, func(_, _ int32, e ScrollEvent) {
		vertical = append(vertical, e.Notches)
	})
	r.OnHorizontalScroll(surface, func(_, _ int32, e ScrollEvent) {
		horizontal = append(horizontal, hEvent{e.Notches, e.First})
	})

	// Finger 5+5+5 delivers one notch on both X and Y.
	r.handleAxisSource(uint32(client.PointerAxisSourceFinger))
	for i := 0; i < 3; i++ {
		r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 5, uint32(100+i*10))
		r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5, uint32(100+i*10))
	}
	if len(vertical) != 1 || vertical[0] != 1 {
		t.Fatalf("finger Y 5+5+5 = %v, want [1]", vertical)
	}
	if len(horizontal) != 1 || horizontal[0] != (hEvent{1, true}) {
		t.Fatalf("finger X 5+5+5 = %v, want [{1 true}]", horizontal)
	}

	// Repeated same source keeps partial travel intact.
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 10, 140)
	r.handleAxisSource(uint32(client.PointerAxisSourceFinger))
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 5, 150)
	if len(vertical) != 2 || vertical[1] != 1 {
		t.Fatalf("same-source Y 10+5 = %v, want [1 1]", vertical)
	}

	// +14 then axis_stop then +1 must emit nothing on either axis.
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 14, 160)
	r.handleAxisStop(uint32(client.PointerAxisVerticalScroll))
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 1, 170)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 14, 160)
	r.handleAxisStop(uint32(client.PointerAxisHorizontalScroll))
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 1, 170)
	if len(vertical) != 2 || len(horizontal) != 1 {
		t.Fatalf("subthreshold stop leaked notch: vertical=%v horizontal=%v", vertical, horizontal)
	}

	// Negative -5-5-5 and ±45 deliveries.
	r.handleAxisStop(uint32(client.PointerAxisVerticalScroll))
	r.handleAxisStop(uint32(client.PointerAxisHorizontalScroll))
	for i := 0; i < 3; i++ {
		r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), -5, uint32(200+i*10))
		r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), -5, uint32(200+i*10))
	}
	if len(vertical) != 3 || vertical[2] != -1 {
		t.Fatalf("finger Y -5-5-5 = %v, want last -1", vertical)
	}
	if len(horizontal) != 2 || horizontal[1] != (hEvent{-1, true}) {
		t.Fatalf("finger X -5-5-5 = %v, want last {-1 true}", horizontal)
	}
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), -45, 240)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 45, 250)
	if len(vertical) != 5 || vertical[3] != -3 || vertical[4] != 3 {
		t.Fatalf("Y ±45 = %v, want trailing [-3 3]", vertical)
	}

	// Diagonal threshold crossing fires both Y and X independently.
	r.handleAxisStop(uint32(client.PointerAxisVerticalScroll))
	r.handleAxisStop(uint32(client.PointerAxisHorizontalScroll))
	beforeV, beforeH := len(vertical), len(horizontal)
	r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 15, 300)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), -15, 300)
	if len(vertical) != beforeV+1 || len(horizontal) != beforeH+1 {
		t.Fatalf("diagonal crossing dropped an axis: vertical=%d->%d horizontal=%d->%d",
			beforeV, len(vertical), beforeH, len(horizontal))
	}

	// Non-finger X idle boundary: 179 ms keeps first=false, 180 ms re-arms first=true.
	r.handleAxisSource(uint32(client.PointerAxisSourceWheel))
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1000)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1179)
	r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 15, 1359)
	tail := horizontal[len(horizontal)-3:]
	wantTail := []hEvent{{1, true}, {1, false}, {1, true}}
	for i := range wantTail {
		if tail[i] != wantTail[i] {
			t.Fatalf("non-finger 179/180 ms sequence = %v, want %v", tail, wantTail)
		}
	}
}

func BenchmarkPointerRouterHandleAxisEvent(b *testing.B) {
	surface := &client.Surface{}
	r := newTestPointerRouter(surface)
	r.OnScroll(surface, func(_, _ int32, _ ScrollEvent) {})
	r.OnHorizontalScroll(surface, func(_, _ int32, _ ScrollEvent) {})
	r.handleAxisSource(uint32(client.PointerAxisSourceFinger))

	b.Run("vertical", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			r.handleAxisEvent(uint32(client.PointerAxisVerticalScroll), 5, uint32(i))
		}
	})
	b.Run("horizontal", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			r.handleAxisEvent(uint32(client.PointerAxisHorizontalScroll), 5, uint32(i))
		}
	})
}
