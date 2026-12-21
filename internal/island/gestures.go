package island

import (
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// compactGesture captures one compact-pill left drag/click session. It is kept
// separate from mediaScrub so expanded seek drags never share recognition
// state with compact view switching.
type compactGesture struct {
	active      bool
	pressID     uint64
	originX     int32
	originY     int32
	mode        Mode
	generation  uint64
	recording   bool
	moved       bool
	rejected    bool
	maxVertical int32
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func compactGestureMode(mode Mode) bool {
	return mode == ModeClock || mode == ModeMedia
}

// compactPillSettledLocked reports whether the current compact geometry has
// reached its target size and no morph is in flight.
func (i *Island) compactPillSettledLocked() bool {
	if i == nil || i.state == nil || i.geom == nil || i.geom.Animating() {
		return false
	}
	target := targetPillForPanel(i.state.Mode, i.state.Panel(), len(i.state.Workspaces), i.state.Recording, i.geom.maxLogicalWidth)
	const epsilon = 0.01
	return math.Abs(i.geom.W-target.w) < epsilon &&
		math.Abs(i.geom.H-target.h) < epsilon &&
		math.Abs(i.geom.Radius-target.r) < epsilon
}

func (i *Island) cancelCompactGestureLocked() {
	i.gesture = compactGesture{}
}

// compactGestureValidLocked checks that the captured gesture still belongs to
// the same shrunken compact shell state.
func (i *Island) compactGestureValidLocked() bool {
	g := &i.gesture
	if !g.active || i.closed || i.state == nil {
		return false
	}
	return i.state.Panel() == PanelNone &&
		i.state.Mode == g.mode &&
		i.state.Media.TrackGeneration == g.generation &&
		i.state.Recording == g.recording
}

func (i *Island) beginCompactGestureLocked(x, y int32, pressID uint64) bool {
	if i == nil || i.state == nil || i.closed {
		return false
	}
	if pressID == 0 || i.state.Panel() != PanelNone || !compactGestureMode(i.state.Mode) {
		return false
	}
	if i.hits.Mode != i.state.Mode || i.hits.Panel != PanelNone {
		return false
	}
	if i.hits.TargetAt(x, y) != HitPill || !i.compactPillSettledLocked() {
		return false
	}
	i.gesture = compactGesture{
		active:     true,
		pressID:    pressID,
		originX:    x,
		originY:    y,
		mode:       i.state.Mode,
		generation: i.state.Media.TrackGeneration,
		recording:  i.state.Recording,
	}
	return true
}

func (g *compactGesture) observeMotion(x, y int32) {
	if !g.active {
		return
	}
	dx := int64(x) - int64(g.originX)
	dy := int64(y) - int64(g.originY)
	ax, ay := absInt64(dx), absInt64(dy)
	if ax > int64(theme.IslandSwipeSlop) || ay > int64(theme.IslandSwipeSlop) {
		g.moved = true
	}
	if ay > int64(g.maxVertical) {
		if ay > math.MaxInt32 {
			g.maxVertical = math.MaxInt32
		} else {
			g.maxVertical = int32(ay)
		}
	}
	if ay >= int64(theme.IslandSwipeMaxVertical) {
		g.rejected = true
	}
	if ay > int64(theme.IslandSwipeSlop) && ay > ax {
		// A clearly vertical drag must never turn into a horizontal swipe
		// after the fact.
		g.rejected = true
	}
}

// finishCompactGestureLocked clears the capture and returns the resulting
// action. swipe is +1 for a rightward swipe (Media->Clock), -1 for a leftward
// swipe (Clock->Media), and 0 otherwise. expand reports an ordinary click.
func (i *Island) finishCompactGestureLocked(x, y int32, pressID uint64, now time.Time) (action islandAction, swipe int, expand bool) {
	if !i.gesture.active || i.gesture.pressID != pressID {
		return islandAction{}, 0, false
	}
	g := i.gesture
	if !i.compactGestureValidLocked() {
		i.cancelCompactGestureLocked()
		return islandAction{}, 0, false
	}
	g.observeMotion(x, y)
	i.cancelCompactGestureLocked()
	if g.rejected {
		return islandAction{}, 0, false
	}
	dx := int64(x) - int64(g.originX)
	dy := int64(y) - int64(g.originY)
	ax, ay := absInt64(dx), absInt64(dy)
	distance := int64(theme.IslandSwipeDistance)
	dominance := int64(theme.IslandSwipeDominance)
	if ax >= distance && ax >= dominance*ay {
		if dx > 0 {
			swipe = 1
		} else {
			swipe = -1
		}
		return islandAction{}, swipe, false
	}
	// Any movement past the click slop consumes the gesture even if the
	// pointer returned to its origin.
	if g.moved {
		return islandAction{}, 0, false
	}
	if containsPoint(i.hits.Pill, x, y) {
		return islandAction{}, 0, true
	}
	return islandAction{}, 0, false
}

// handleCompactSwipeLocked applies a recognized directional swipe and returns
// its resulting action. Unsupported directions consume the gesture without a
// mode change.
func (i *Island) handleCompactSwipeLocked(swipe int, now time.Time) islandAction {
	if i.state == nil {
		return islandAction{}
	}
	changed := false
	switch swipe {
	case 1:
		if i.state.Mode == ModeMedia {
			changed = i.state.PreferClock(now)
		}
	case -1:
		if i.state.Mode == ModeClock {
			changed = i.state.RestoreMedia(now)
		}
	}
	if !changed {
		return islandAction{}
	}
	return i.finishUpdateLocked(now, true)
}

// compactGestureCancelOnStateChangeLocked drops a pending capture when a
// higher-priority hold, panel, track or recording geometry change intervened.
func (i *Island) compactGestureCancelOnStateChangeLocked() {
	if i.gesture.active && !i.compactGestureValidLocked() {
		i.cancelCompactGestureLocked()
	}
}

// consumeCompactMotionLocked observes drag motion for an active compact
// gesture without producing any repaint. It returns true when the event
// belonged to the compact gesture.
func (i *Island) consumeCompactMotionLocked(x, y int32, pressID uint64) bool {
	if !i.gesture.active || i.gesture.pressID != pressID {
		return false
	}
	if !i.compactGestureValidLocked() {
		i.cancelCompactGestureLocked()
		return true
	}
	i.gesture.observeMotion(x, y)
	return true
}
