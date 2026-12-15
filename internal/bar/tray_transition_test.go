package bar

import (
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func trayState(hovered bool) trayTransitionState {
	return trayTransitionState{
		hovered:   hovered,
		collapsed: 20, expanded: 45,
	}
}

func TestTrayTransitionOpenReversalAndClose(t *testing.T) {
	if theme.TrayDrawerOpenDuration != 150*time.Millisecond || theme.TrayDrawerCloseDuration != 110*time.Millisecond {
		t.Fatalf("tray drawer durations = %v/%v, want 150ms/110ms",
			theme.TrayDrawerOpenDuration, theme.TrayDrawerCloseDuration)
	}
	var tr trayTransition
	start := time.Unix(100, 0)
	closed := trayState(false)
	if width, animating := tr.Advance(start, closed); width != 20 || animating {
		t.Fatalf("initial collapsed = (%d, %v), want (20, false)", width, animating)
	}

	opened := trayState(true)
	width, animating := tr.Advance(start, opened)
	if width != 20 || !animating || tr.duration != theme.TrayDrawerOpenDuration {
		t.Fatalf("open start = (%d, %v, %v), want (20, true, %v)", width, animating, tr.duration, theme.TrayDrawerOpenDuration)
	}
	mid := start.Add(theme.TrayDrawerOpenDuration / 2)
	width, animating = tr.Advance(mid, opened)
	wantMid := int32(math.Round(20 + 25*render.EaseOutCubic(0.5)))
	if width != wantMid || !animating {
		t.Fatalf("mid open = (%d, %v), want (%d, true)", width, animating, wantMid)
	}

	width, animating = tr.Advance(mid, closed)
	if width != wantMid || !animating {
		t.Fatalf("reversal jumped to (%d, %v), want (%d, true)", width, animating, wantMid)
	}
	wantDuration := time.Duration(float64(theme.TrayDrawerCloseDuration) * float64(wantMid-20) / 25)
	if diff := tr.duration - wantDuration; diff < -time.Millisecond || diff > time.Millisecond {
		t.Fatalf("reversal duration = %v, want %v", tr.duration, wantDuration)
	}
	reverseMid := mid.Add(wantDuration / 2)
	width, animating = tr.Advance(reverseMid, closed)
	wantReverse := int32(math.Round(float64(wantMid) + float64(20-wantMid)*render.EaseOutCubic(0.5)))
	if width != wantReverse || !animating {
		t.Fatalf("mid reversal = (%d, %v), want (%d, true)", width, animating, wantReverse)
	}
	if width, animating := tr.Advance(mid.Add(wantDuration), closed); width != 20 || animating {
		t.Fatalf("closed = (%d, %v), want (20, false)", width, animating)
	}
}

func TestTrayTransitionFinishesWhenRoundedWidthHitsTarget(t *testing.T) {
	var tr trayTransition
	start := time.Unix(200, 0)
	state := trayState(false)
	state.expanded = 21
	tr.Advance(start, state)
	state.hovered = true
	tr.Advance(start, state)
	early := start.Add(theme.TrayDrawerOpenDuration * 3 / 10)
	width, animating := tr.Advance(early, state)
	if width != 21 || animating || tr.from != 21 || tr.to != 21 {
		t.Fatalf("early finish = (%d, %v, %d..%d), want settled at 21", width, animating, tr.from, tr.to)
	}
}

func TestTrayTransitionSnapsOnHoldOpen(t *testing.T) {
	now := time.Unix(300, 0)
	var tr trayTransition
	tr.Advance(now, trayState(true))
	closing := trayState(false)
	tr.Advance(now, closing)
	mid := now.Add(theme.TrayDrawerCloseDuration / 2)
	tr.Advance(mid, closing)
	held := trayState(false)
	held.holdOpen = true
	if width, animating := tr.Advance(mid, held); width != 45 || animating || tr.from != 45 || tr.to != 45 {
		t.Fatalf("holdOpen = (%d, %v, %d..%d), want snapped open", width, animating, tr.from, tr.to)
	}
}

func TestTrayTransitionClampsBoundsChanges(t *testing.T) {
	var tr trayTransition
	now := time.Unix(400, 0)
	open := trayState(true)
	tr.Advance(now, open)
	closing := trayState(false)
	tr.Advance(now, closing)

	early := now.Add(theme.TrayDrawerCloseDuration / 8)
	width, animating := tr.Advance(early, closing)
	if width <= 30 || !animating {
		t.Fatalf("early close = (%d, %v), want above 30 and animating", width, animating)
	}
	shrunk := closing
	shrunk.expanded = 30
	clamped, animating := tr.Advance(early, shrunk)
	if clamped != 30 || !animating || tr.expanded != 30 {
		t.Fatalf("shrunk close = (%d, %v, expanded=%d), want clamped to 30", clamped, animating, tr.expanded)
	}
	if width, animating := tr.Advance(early.Add(time.Second), shrunk); width != 20 || animating {
		t.Fatalf("shrunk close end = (%d, %v), want (20, false)", width, animating)
	}

	var grow trayTransition
	grow.Advance(now, open)
	grown := open
	grown.expanded = 61
	if width, animating := grow.Advance(now.Add(time.Second), grown); width != 45 || !animating {
		t.Fatalf("grown open = (%d, %v), want retarget from 45", width, animating)
	}
	if width, animating := grow.Advance(now.Add(2*time.Second), grown); width != 61 || animating {
		t.Fatalf("grown open end = (%d, %v), want (61, false)", width, animating)
	}
}
