package wl

import "github.com/rajveermalviya/go-wayland/wayland/client"

// WheelNotchUnits is the continuous wl_pointer travel obar treats as one
// notch. Smaller trackpad deltas accumulate until they reach this distance.
const WheelNotchUnits = 15

// scrollAccumulator turns axis deltas into whole wheel notches. The remainder
// carries across the events of one gesture and is dropped when the gesture
// ends, so a slow swipe cannot leave a stale half notch behind.
type scrollAccumulator struct {
	remainder      float64
	firstDelivered bool
	active         bool
	lastTime       uint32
}

// add folds one axis value in and returns the whole notches it completed.
// Positive is down. Notches completed by this value are removed from the
// remainder so they are never counted twice.
func (a *scrollAccumulator) add(value float64) int {
	a.remainder += value
	notches := 0
	for a.remainder >= WheelNotchUnits {
		a.remainder -= WheelNotchUnits
		notches++
	}
	for a.remainder <= -WheelNotchUnits {
		a.remainder += WheelNotchUnits
		notches--
	}
	return notches
}

// addFirst is add for one axis: along with the completed notches
// it reports whether this delivery is the first nonzero delivery of the
// current gesture. The flag is consumed once and cleared by reset.
func (a *scrollAccumulator) addFirst(value float64) (int, bool) {
	notches := a.add(value)
	if notches == 0 || a.firstDelivered {
		return notches, false
	}
	a.firstDelivered = true
	return notches, true
}

func (a *scrollAccumulator) reset() {
	*a = scrollAccumulator{}
}

// ScrollEvent reports signed whole notches on one axis (positive Y is down).
// First is per axis. The first axis to complete a notch becomes primary.
// Secondary marks subsequent events from the other axis.
// Controls that map both axes to the same action ignore secondary events.
// Vertical-only controls always use the vertical event.
type ScrollEvent struct {
	Notches    int
	Horizontal bool
	First      bool
	Secondary  bool
}

// ScrollGesture tracks both axes on a single surface. Each axis accumulates
// independently, including when both cross a threshold in the same frame.
// In that case the compositor's delivery order breaks the tie.
type ScrollGesture struct {
	vertical, horizontal          scrollAccumulator
	source                        uint32
	sourceKnown                   bool
	primarySet, horizontalPrimary bool
	lastTime                      uint32
}

// Wheel and unmarked streams may omit axis_stop.
const scrollIdleResetMs uint32 = 180

func (g *ScrollGesture) setSource(source uint32) {
	if !g.sourceKnown || source != g.source {
		*g = ScrollGesture{source: source, sourceKnown: true}
	}
}

func (g *ScrollGesture) axis(horizontal bool) *scrollAccumulator {
	if horizontal {
		return &g.horizontal
	}
	return &g.vertical
}

func (g *ScrollGesture) stop(horizontal bool) {
	g.axis(horizontal).reset()
	// A stop on one axis must not reclassify a still-active finger swipe.
	if !g.horizontal.active && !g.vertical.active {
		*g = ScrollGesture{}
	}
}

// Add folds in one axis delta. Zero notches means no callback is due.
func (g *ScrollGesture) Add(horizontal bool, value float64, eventTime uint32) ScrollEvent {
	acc := g.axis(horizontal)
	if !g.sourceKnown || g.source != uint32(client.PointerAxisSourceFinger) {
		if eventTime-g.lastTime >= scrollIdleResetMs {
			g.primarySet = false
		}
		if g.horizontal.active && eventTime-g.horizontal.lastTime >= scrollIdleResetMs {
			g.horizontal.active = false
		}
		if g.vertical.active && eventTime-g.vertical.lastTime >= scrollIdleResetMs {
			g.vertical.active = false
		}
		if eventTime-acc.lastTime >= scrollIdleResetMs {
			// Preserve fine vertical wheel travel across pauses.
			acc.firstDelivered = false
			if horizontal {
				acc.remainder = 0
			}
		}
	}
	g.lastTime = eventTime
	acc.active = true
	acc.lastTime = eventTime
	notches, first := acc.addFirst(value)
	if notches == 0 {
		return ScrollEvent{}
	}
	if !g.primarySet {
		g.primarySet = true
		g.horizontalPrimary = horizontal
	}
	return ScrollEvent{
		Notches: notches, Horizontal: horizontal, First: first,
		Secondary: horizontal != g.horizontalPrimary,
	}
}
