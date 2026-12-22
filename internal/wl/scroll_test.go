package wl

import "testing"

func TestScrollAccumulatorWheel(t *testing.T) {
	var a scrollAccumulator
	if got := a.add(WheelNotchUnits); got != 1 {
		t.Fatalf("one wheel notch = %d steps, want 1", got)
	}
	if got := a.add(-WheelNotchUnits); got != -1 {
		t.Fatalf("one notch up = %d steps, want -1", got)
	}
	if a.remainder != 0 {
		t.Fatalf("wheel notches left a remainder of %v", a.remainder)
	}
}

func TestScrollAccumulatorFingerSwipe(t *testing.T) {
	// A swipe the review measured: six axis events of five units. That is two
	// notches of travel, not six steps.
	var a scrollAccumulator
	steps := 0
	for i := 0; i < 6; i++ {
		steps += a.add(5)
	}
	if steps != 2 {
		t.Fatalf("six 5-unit events gave %d steps, want 2", steps)
	}
	if a.remainder != 0 {
		t.Fatalf("remainder = %v, want 0", a.remainder)
	}
}

func TestScrollAccumulatorPartialGesture(t *testing.T) {
	var a scrollAccumulator
	if got := a.add(10); got != 0 {
		t.Fatalf("10 units = %d steps, want 0", got)
	}
	if got := a.add(10); got != 1 {
		t.Fatalf("20 units total = %d steps, want 1", got)
	}
	if a.remainder != 5 {
		t.Fatalf("remainder = %v, want 5", a.remainder)
	}
	// The gesture ends; the leftover must not combine with the next one.
	a.reset()
	if got := a.add(10); got != 0 {
		t.Fatalf("after reset 10 units = %d steps, want 0", got)
	}
}

func TestScrollAccumulatorLargeStep(t *testing.T) {
	var a scrollAccumulator
	if got := a.add(3 * WheelNotchUnits); got != 3 {
		t.Fatalf("three notches = %d steps, want 3", got)
	}
	if got := a.add(-3 * WheelNotchUnits); got != -3 {
		t.Fatalf("minus three notches = %d steps, want -3", got)
	}
}

func TestScrollAccumulatorTenPlusFiveAndNegativeFractions(t *testing.T) {
	var a scrollAccumulator
	if got := a.add(10); got != 0 {
		t.Fatalf("10 units = %d, want 0", got)
	}
	if got, first := a.addFirst(5); got != 1 || !first {
		t.Fatalf("10+5 = (%d, %v), want (1, true)", got, first)
	}
	if got, first := a.addFirst(15); got != 1 || first {
		t.Fatalf("next notch = (%d, %v), want (1, false)", got, first)
	}
	// Negative fractions preserve remainder and deliver on crossing -15.
	for i, want := range []int{0, 0, -1} {
		if got := a.add(-5); got != want {
			t.Fatalf("negative 5 step %d = %d, want %d", i, got, want)
		}
	}
	if got := a.add(-1); got != 0 || a.remainder != -1 {
		t.Fatalf("-1 unit = %d remainder %v, want 0/-1", got, a.remainder)
	}
	if got := a.add(-14); got != -1 || a.remainder != 0 {
		t.Fatalf("-14 units = %d remainder %v, want -1/0", got, a.remainder)
	}
	if got, first := a.addFirst(-45); got != -3 || first {
		t.Fatalf("-45 after consumed first = (%d, %v), want (-3, false)", got, first)
	}
	if a.remainder != 0 {
		t.Fatalf("remainder after exact -45 = %v, want 0", a.remainder)
	}
	a.reset()
	if got, first := a.addFirst(-45); got != -3 || !first {
		t.Fatalf("reset first -45 = (%d, %v), want (-3, true)", got, first)
	}
}

func TestScrollGesturePrimaryAxis(t *testing.T) {
	var g ScrollGesture
	g.Add(true, 10, 100)
	if got := g.Add(false, 15, 110); got.Secondary || got.Notches != 1 {
		t.Fatalf("first completed notch = %+v, want primary Y", got)
	}
	if got := g.Add(true, 5, 120); !got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("later crossing = %+v, want first secondary X", got)
	}
	if got := g.Add(true, -15, 150); !got.Secondary || got.First || got.Notches != -1 {
		t.Fatalf("reversed tail = %+v, want secondary X", got)
	}
	if got := g.Add(true, 15, 330); got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("after idle = %+v, want new primary X", got)
	}
}

func TestScrollGestureIdleClearsStaleAxisActivity(t *testing.T) {
	var g ScrollGesture
	// Unmarked X without stop, then idle gap >= 180 ms, then Y + Y stop, then X.
	if got := g.Add(true, 15, 100); got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("initial X = %+v, want primary first X", got)
	}
	if got := g.Add(false, 15, 300); got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("Y after idle = %+v, want primary first Y", got)
	}
	g.stop(false)
	if got := g.Add(true, 15, 320); got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("X after Y stop = %+v, want primary first X (stale X activity must not pin primary)", got)
	}

	// Also verify stale X activity clears during continuous Y activity once X itself is idle >= 180 ms.
	g = ScrollGesture{}
	g.Add(true, 15, 100)
	g.Add(false, 15, 150)
	g.Add(false, 15, 290) // X idle 190 ms >= 180 ms
	g.stop(false)
	if got := g.Add(true, 15, 310); got.Secondary || !got.First || got.Notches != 1 {
		t.Fatalf("X after continuous Y + stop = %+v, want primary first X", got)
	}
}
