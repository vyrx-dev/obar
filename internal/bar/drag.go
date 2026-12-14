package bar

import (
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	dragThreshold = 4
	dragHoldDelay = 200 * time.Millisecond
)

// Drag is the press-hold-and-drag state for the bar. It runs on the main
// goroutine. The only other goroutine is the one-shot hold timer, which calls
// onHold with the press sequence it was armed for; main turns that into a Hold
// call, so the timer never touches Drag directly.
type Drag struct {
	bar     *Bar
	onHold  func(seq uint64)
	timer   *time.Timer
	seq     uint64
	pressID uint64
	pending bool
	active  bool
	startX  int32
	startY  int32
	lastX   int32
	lastY   int32

	current   theme.BarPosition
	candidate theme.BarPosition
}

func NewDrag(onHold func(seq uint64)) *Drag {
	return &Drag{onHold: onHold}
}

// Press arms a drag on b. The caller decides whether the press landed on empty
// bar space; module presses never reach here.
func (d *Drag) Press(b *Bar, x, y int32, pressID uint64) bool {
	if d.pending || d.active {
		return false
	}
	d.bar = b
	d.pressID = pressID
	d.startX, d.startY = x, y
	d.lastX, d.lastY = x, y
	d.current = b.Placement().Position
	d.candidate = d.current
	d.pending = true
	d.seq++
	seq := d.seq
	if d.onHold != nil {
		d.timer = time.AfterFunc(dragHoldDelay, func() { d.onHold(seq) })
	}
	return true
}

// Hold starts the pending drag when the hold timer fires. A stale timer from an
// earlier press is ignored by its sequence number.
func (d *Drag) Hold(seq uint64) bool {
	if !d.pending || seq != d.seq {
		return false
	}
	d.start()
	return true
}

// Motion starts the drag after four logical pixels of Manhattan movement, then
// updates the preview edge from the pointer position.
func (d *Drag) Motion(x, y int32, pressID uint64) bool {
	if pressID != d.pressID || (!d.pending && !d.active) {
		return false
	}
	d.lastX, d.lastY = x, y
	started := false
	if d.pending && abs32(x-d.startX)+abs32(y-d.startY) >= dragThreshold {
		d.start()
		started = true
	}
	if d.active {
		d.updateCandidate()
	}
	return started
}

// Release ends the gesture. committed is false for a plain click and for a
// release with no drag in progress. On a changed edge the preview is hidden and
// the bar stays paused: the caller re-anchors it once, which resumes painting.
func (d *Drag) Release(x, y int32, pressID uint64) (b *Bar, edge theme.BarPosition, changed, committed bool) {
	if pressID != d.pressID || (!d.pending && !d.active) {
		return nil, 0, false, false
	}
	if d.pending {
		d.stopTimer()
		d.pending = false
		d.bar = nil
		return nil, 0, false, false
	}
	d.lastX, d.lastY = x, y
	d.updateCandidate()
	edge = d.candidate
	changed = edge != d.current
	d.stopTimer()
	d.active = false
	b = d.bar
	d.bar = nil
	b.HideDragPreview()
	if !changed {
		b.EndDrag()
	}
	return b, edge, changed, true
}

// Cancel abandons the drag and leaves the bar where it was.
func (d *Drag) Cancel() {
	d.stopTimer()
	if d.active && d.bar != nil {
		d.bar.HideDragPreview()
		d.bar.EndDrag()
	}
	d.seq++
	d.pending = false
	d.active = false
	d.bar = nil
}

// Bar is the bar under the current gesture, or nil while idle.
func (d *Drag) Bar() *Bar { return d.bar }

// PressID is the pointer press session the current gesture belongs to.
func (d *Drag) PressID() uint64 { return d.pressID }

func (d *Drag) Pending() bool { return d.pending }

func (d *Drag) Dragging() bool { return d.active }

func (d *Drag) start() {
	d.stopTimer()
	d.pending = false
	d.active = true
	d.bar.BeginDrag()
	d.candidate = d.bar.edgeAt(d.lastX, d.lastY)
	d.bar.ShowDragPreview(d.candidate)
}

func (d *Drag) updateCandidate() {
	if d.bar == nil {
		return
	}
	edge := d.bar.edgeAt(d.lastX, d.lastY)
	if edge == d.candidate {
		return
	}
	d.candidate = edge
	d.bar.ShowDragPreview(edge)
}

func (d *Drag) stopTimer() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
