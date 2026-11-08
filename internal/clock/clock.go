// Package clock wakes the bar at minute boundaries.
package clock

import (
	"sync"
	"time"
)

// Clock signals Updates once per wall-clock minute. It uses one timer per
// boundary instead of a per-second tick, and recomputes the next boundary from
// the current time, so a late wake does not accumulate drift.
type Clock struct {
	updates chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

func New() *Clock {
	c := &Clock{
		updates: make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go c.run()
	return c
}

func (c *Clock) Updates() <-chan struct{} { return c.updates }

// Close stops the timer goroutine and waits for it to exit. Safe to call more
// than once.
func (c *Clock) Close() {
	c.once.Do(func() { close(c.stop) })
	<-c.done
}

func (c *Clock) run() {
	defer close(c.done)
	for {
		if !c.waitUntil(nextBoundary(time.Now())) {
			return
		}
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

// waitUntil waits for deadline. A backward clock slew can make the monotonic
// timer fire before the wall-clock deadline; in that case it re-arms for the
// remainder instead of publishing the old minute.
func (c *Clock) waitUntil(deadline time.Time) bool {
	for {
		timer := time.NewTimer(time.Until(deadline))
		select {
		case <-timer.C:
			if remaining := time.Until(deadline); remaining > 0 {
				continue
			}
			return true
		case <-c.stop:
			timer.Stop()
			return false
		}
	}
}

func nextBoundary(now time.Time) time.Time {
	return now.Truncate(time.Minute).Add(time.Minute)
}
