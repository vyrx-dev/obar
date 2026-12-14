package bar

import (
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// trayTransition owns one bar's tray drawer width morph. The zero value is
// ready to use and snaps on its first sample. It is driven only by the draw
// path and stores physical bar pixels. from and to are the current segment's
// endpoints; from == to means the transition is settled.
type trayTransition struct {
	from, to  int32
	started   time.Time
	duration  time.Duration
	ready     bool
	collapsed int32
	expanded  int32
}

// trayTransitionState is one frame's drawer input. Endpoints are physical
// pixels computed from the current entries and scale.
type trayTransitionState struct {
	hovered   bool
	holdOpen  bool
	collapsed int32
	expanded  int32
}

// Reset clears the transition so the next visible drawer draw snaps.
func (t *trayTransition) Reset() {
	*t = trayTransition{}
}

// Advance samples the drawer width at now and reports whether another frame is
// needed. An open menu pins its icon to its final position. When the pointer
// reverses direction, scale the new duration to the distance left to travel.
func (t *trayTransition) Advance(now time.Time, state trayTransitionState) (int32, bool) {
	collapsed, expanded := state.collapsed, max(state.collapsed, state.expanded)
	target := collapsed
	if state.hovered || state.holdOpen {
		target = expanded
	}
	current := min(expanded, max(collapsed, t.sampleAt(now)))
	if !t.ready || state.holdOpen || current == target {
		*t = trayTransition{ready: true, from: target, to: target, collapsed: collapsed, expanded: expanded}
		return target, false
	}
	if t.to != target || t.collapsed != collapsed || t.expanded != expanded {
		base, distance := theme.TrayDrawerCloseDuration, current-target
		if target > current {
			base, distance = theme.TrayDrawerOpenDuration, target-current
		}
		t.from, t.to = current, target
		t.started = now
		t.duration = base * time.Duration(distance) / time.Duration(expanded-collapsed)
		t.collapsed, t.expanded = collapsed, expanded
	}
	return current, true
}

func (t *trayTransition) sampleAt(now time.Time) int32 {
	if !t.ready {
		return 0
	}
	if t.from == t.to || t.duration <= 0 {
		return t.to
	}
	if !now.Before(t.started.Add(t.duration)) {
		return t.to
	}
	progress := render.EaseOutCubic(float64(now.Sub(t.started)) / float64(t.duration))
	return int32(math.Round(float64(t.from) + float64(t.to-t.from)*progress))
}
