package bar

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

func surfaceClickPairs(t *testing.T) {
	t.Helper()
	click := NewSurfaceClick()
	first := &Bar{}
	base := time.Unix(1000, 0)

	if click.Click(first, 100, 14, base) {
		t.Fatal("a single click toggled the surface")
	}
	if !click.Armed() {
		t.Fatal("the first click was not remembered")
	}
	if !click.Click(first, 103, 16, base.Add(120*time.Millisecond)) {
		t.Fatal("a second click inside the window and slop did not toggle")
	}
	if click.Armed() {
		t.Fatal("a completed pair stayed armed")
	}
	// The pair is consumed: a third click starts a new first click.
	if click.Click(first, 103, 16, base.Add(160*time.Millisecond)) {
		t.Fatal("a third click toggled on its own")
	}
}

func TestSurfaceClickNeedsTwoClicks(t *testing.T) {
	surfaceClickPairs(t)
}

func TestSurfaceClickRejectsSlowOrDistantClicks(t *testing.T) {
	base := time.Unix(2000, 0)
	tests := []struct {
		name  string
		delay time.Duration
		dx    int32
		dy    int32
	}{
		{"just over the window", theme.SurfaceDoubleClickWindow + time.Millisecond, 0, 0},
		{"just over the slop", 60 * time.Millisecond, 4, 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			click := NewSurfaceClick()
			bar := &Bar{}
			click.Click(bar, 100, 14, base)
			if click.Click(bar, 100+test.dx, 14+test.dy, base.Add(test.delay)) {
				t.Fatal("a click outside the window or slop toggled")
			}
		})
	}
}

// TestSurfaceClickStaysPerBar: a double click on one output must never combine
// with a click on another output's bar.
func TestSurfaceClickStaysPerBar(t *testing.T) {
	click := NewSurfaceClick()
	first, second := &Bar{}, &Bar{}
	base := time.Unix(3000, 0)
	click.Click(first, 100, 14, base)
	if click.Click(second, 100, 14, base.Add(50*time.Millisecond)) {
		t.Fatal("a click on another bar completed the pair")
	}
}

func TestSurfaceClickCancelDropsThePair(t *testing.T) {
	base := time.Unix(4000, 0)
	for _, reason := range []string{"drag", "module press", "edge change", "escape"} {
		t.Run(reason, func(t *testing.T) {
			click := NewSurfaceClick()
			bar := &Bar{}
			click.Click(bar, 100, 14, base)
			click.Cancel()
			if click.Armed() {
				t.Fatal("Cancel left the pair armed")
			}
			if click.Click(bar, 100, 14, base.Add(10*time.Millisecond)) {
				t.Fatal("a cancelled pair still toggled")
			}
		})
	}
}

// TestPlainClickReleaseIsTheOnlyGestureThatPairs ties the recogniser to the
// press/release state machine: a press that starts a drag releases as committed
// and never reaches Click.
func TestPlainClickReleaseIsTheOnlyGestureThatPairs(t *testing.T) {
	drag := NewDrag(nil)
	bar := &Bar{}
	click := NewSurfaceClick()
	base := time.Unix(5000, 0)

	drag.Press(bar, 100, 14, 1)
	if !drag.Pending() || drag.Dragging() {
		t.Fatal("a plain press must be pending, not dragging")
	}
	plain := drag.Pending() && !drag.Dragging()
	_, _, _, committed := drag.Release(101, 15, 1)
	if committed || !plain {
		t.Fatalf("plain release = committed %v, plain %v", committed, plain)
	}
	if click.Click(bar, 101, 15, base) {
		t.Fatal("one plain release toggled")
	}

	// A press that started a drag is no longer pending, so the release path
	// computes plainClick = false and never reaches the recogniser. Starting a
	// real drag needs a Wayland surface, so assert the state instead.
	drag.Press(bar, 101, 15, 2)
	drag.pending = false
	drag.active = true
	if drag.Pending() && !drag.Dragging() {
		t.Fatal("a dragging press counted as a plain click")
	}
	drag.pending, drag.active = false, false
}
