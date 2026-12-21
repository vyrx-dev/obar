package wl

// WheelNotchUnits is the wl_pointer axis distance of one wheel notch. libinput
// reports 120 units per notch and the protocol carries them divided by eight,
// so a wheel event is 15. A trackpad sends many smaller axis events during one
// gesture, and they only become a step once they add up to a notch.
const WheelNotchUnits = 15

// scrollAccumulator turns axis deltas into whole wheel notches. The remainder
// carries across the events of one gesture and is dropped when the gesture
// ends, so a slow swipe cannot leave a stale half notch behind.
type scrollAccumulator struct {
	remainder      float64
	firstDelivered bool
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

// addFirst is add for a horizontal gesture: along with the completed notches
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
	a.remainder = 0
	a.firstDelivered = false
}
