package bar

import (
	"testing"
	"time"
)

func TestDoubleClickTogglesOnlyOnTheSecondPlainClick(t *testing.T) {
	start := time.Unix(1000, 0)
	d := NewDoubleClick()
	b := &Bar{}

	if d.Click(b, 100, 10, start) {
		t.Fatal("the first click toggled")
	}
	if !d.Click(b, 103, 13, start.Add(200*time.Millisecond)) {
		t.Fatal("a second click within 350 ms and 6 px did not toggle")
	}
	if d.Pending() {
		t.Fatal("a completed double click kept a pending record")
	}
	if d.Click(b, 103, 13, start.Add(250*time.Millisecond)) {
		t.Fatal("a third click toggled without a fresh first click")
	}
}

func TestDoubleClickRejectsSlowAndDistantClicks(t *testing.T) {
	start := time.Unix(1000, 0)
	d := NewDoubleClick()
	b := &Bar{}

	if d.Click(b, 100, 10, start) {
		t.Fatal("the first click toggled")
	}
	if d.Click(b, 100, 10, start.Add(351*time.Millisecond)) {
		t.Fatal("a click after the window toggled")
	}
	// The slow click replaced the record, so a quick third click pairs with it.
	if !d.Click(b, 100, 10, start.Add(400*time.Millisecond)) {
		t.Fatal("the replaced record did not pair")
	}

	far := NewDoubleClick()
	if far.Click(b, 100, 10, start) {
		t.Fatal("the first click toggled")
	}
	if far.Click(b, 107, 10, start.Add(100*time.Millisecond)) {
		t.Fatal("a click 7 px away toggled")
	}
}

func TestDoubleClickIsPerBarAndCancellable(t *testing.T) {
	start := time.Unix(1000, 0)
	d := NewDoubleClick()
	first := &Bar{}
	second := &Bar{}

	if d.Click(first, 10, 10, start) {
		t.Fatal("the first click toggled")
	}
	if d.Click(second, 10, 10, start.Add(100*time.Millisecond)) {
		t.Fatal("a click on another bar toggled")
	}

	d.Cancel()
	if d.Pending() {
		t.Fatal("Cancel left a pending click")
	}
	if d.Click(second, 10, 10, start.Add(150*time.Millisecond)) {
		t.Fatal("a click after Cancel toggled")
	}
}
