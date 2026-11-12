package bar

import (
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

// SurfaceClick recognises the plain double left-click on empty bar background
// that toggles the shared surface tone. It arms no timer: the second click is
// compared against the first one's timestamp, so an idle bar never wakes up and
// an expired pair is simply a new first click.
//
// Only a press that armed the bar drag and released without starting one can
// reach Click. A module press, a drag, an edge change, Escape and bar teardown
// all call Cancel, so nothing else can pair with a stale first click.
type SurfaceClick struct {
	bar   *Bar
	at    time.Time
	x, y  int32
	armed bool
}

// NewSurfaceClick returns an idle double-click recogniser.
func NewSurfaceClick() *SurfaceClick { return &SurfaceClick{} }

// Click records one plain click. It reports true when the click completes a
// pair on the same bar inside the window and slop.
func (s *SurfaceClick) Click(b *Bar, x, y int32, now time.Time) bool {
	if s.armed && s.bar == b &&
		now.Sub(s.at) <= theme.SurfaceDoubleClickWindow &&
		abs32(x-s.x)+abs32(y-s.y) <= theme.SurfaceDoubleClickSlop {
		s.Cancel()
		return true
	}
	s.bar = b
	s.at = now
	s.x, s.y = x, y
	s.armed = true
	return false
}

// Cancel forgets a pending first click.
func (s *SurfaceClick) Cancel() {
	s.bar = nil
	s.at = time.Time{}
	s.x, s.y = 0, 0
	s.armed = false
}

// Armed reports whether a first click is waiting for a partner.
func (s *SurfaceClick) Armed() bool { return s.armed }
