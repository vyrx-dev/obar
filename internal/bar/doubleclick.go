package bar

import (
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// DoubleClick recognises a double left click on empty bar background. It arms
// no timer: the window is evaluated when the second click arrives, so an idle
// bar never wakes. Only a plain click that never became a drag is recorded.
type DoubleClick struct {
	have bool
	bar  *Bar
	x, y int32
	at   time.Time
}

// NewDoubleClick returns an empty recogniser.
func NewDoubleClick() *DoubleClick { return &DoubleClick{} }

// Click records one plain left click on empty background and reports whether it
// completes a double click within the time and Manhattan-distance window. A
// click on another bar, outside the window or too far away replaces the record.
func (d *DoubleClick) Click(b *Bar, x, y int32, now time.Time) bool {
	if d.have && d.bar == b &&
		abs32(x-d.x)+abs32(y-d.y) <= theme.SurfaceOpacityClickDistance &&
		now.Sub(d.at) <= theme.SurfaceOpacityClickWindow {
		d.Cancel()
		return true
	}
	d.have = true
	d.bar = b
	d.x, d.y = x, y
	d.at = now
	return false
}

// Cancel drops a recorded click. A drag, a module press, a right or middle
// press, a lost grab or Escape calls it.
func (d *DoubleClick) Cancel() {
	d.have = false
	d.bar = nil
}

// Pending reports whether a first click is waiting for a second.
func (d *DoubleClick) Pending() bool { return d.have }
