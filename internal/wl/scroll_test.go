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
}
