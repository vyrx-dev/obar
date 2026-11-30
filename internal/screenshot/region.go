package screenshot

import (
	"image"
	"math"
)

// MinimumSelection is the smallest logical drag that counts as a region. A
// smaller gesture is a click or a slip, not a crop.
const MinimumSelection = 2

// Rect is a normalized selection in logical output coordinates.
type Rect struct {
	X      int32
	Y      int32
	Width  int32
	Height int32
}

// NormalizeSelection turns a drag between two points into a clamped rectangle,
// whatever corner the drag started from.
func NormalizeSelection(x1, y1, x2, y2, logicalWidth, logicalHeight int32) Rect {
	if logicalWidth < 0 {
		logicalWidth = 0
	}
	if logicalHeight < 0 {
		logicalHeight = 0
	}
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if x1 < 0 {
		x1 = 0
	}
	if y1 < 0 {
		y1 = 0
	}
	if x1 > logicalWidth {
		x1 = logicalWidth
	}
	if y1 > logicalHeight {
		y1 = logicalHeight
	}
	if x2 > logicalWidth {
		x2 = logicalWidth
	}
	if y2 > logicalHeight {
		y2 = logicalHeight
	}
	return Rect{X: x1, Y: y1, Width: x2 - x1, Height: y2 - y1}
}

// TooSmall reports whether a selection is below the confirmable minimum. The
// region overlay uses it to cancel an accidental click.
func (r Rect) TooSmall() bool {
	return r.Width < MinimumSelection || r.Height < MinimumSelection
}

// CropBounds maps a logical selection onto the captured image. The capture may
// be at any scale, so the mapping is derived from the real image size rather
// than trusted to equal the output scale. It reports false when the result is
// empty.
func CropBounds(selection Rect, logicalWidth, logicalHeight int32, imageWidth, imageHeight int) (image.Rectangle, bool) {
	if selection.Width <= 0 || selection.Height <= 0 || logicalWidth <= 0 || logicalHeight <= 0 {
		return image.Rectangle{}, false
	}
	if imageWidth <= 0 || imageHeight <= 0 {
		return image.Rectangle{}, false
	}
	scaleX := float64(imageWidth) / float64(logicalWidth)
	scaleY := float64(imageHeight) / float64(logicalHeight)

	x1 := int(math.Round(float64(selection.X) * scaleX))
	y1 := int(math.Round(float64(selection.Y) * scaleY))
	x2 := int(math.Round(float64(selection.X+selection.Width) * scaleX))
	y2 := int(math.Round(float64(selection.Y+selection.Height) * scaleY))

	bounds := image.Rect(x1, y1, x2, y2).Intersect(image.Rect(0, 0, imageWidth, imageHeight))
	if bounds.Empty() {
		return image.Rectangle{}, false
	}
	return bounds, true
}

// RegionState is the pointer and key state of the region overlay. It keeps the
// gesture logic out of the Wayland loop so a drag can be tested without a
// compositor.
type RegionState int

const (
	// RegionSelecting means the overlay is visible and waiting for a drag.
	RegionSelecting RegionState = iota
	// RegionConfirmed means a large enough selection was released or Enter was
	// pressed.
	RegionConfirmed
	// RegionCanceled means Escape, a second button, a lost grab or a too-small
	// drag ended the selection.
	RegionCanceled
)

// RegionGesture tracks one region selection in logical coordinates.
type RegionGesture struct {
	logicalWidth  int32
	logicalHeight int32
	dragging      bool
	startX        int32
	startY        int32
	currentX      int32
	currentY      int32
	state         RegionState
}

// NewRegionGesture starts a selection over an output of the given logical size.
func NewRegionGesture(logicalWidth, logicalHeight int32) *RegionGesture {
	return &RegionGesture{logicalWidth: logicalWidth, logicalHeight: logicalHeight}
}

// State reports the current outcome.
func (g *RegionGesture) State() RegionState { return g.state }

// Dragging reports whether a button is currently held.
func (g *RegionGesture) Dragging() bool { return g.dragging }

// Selection returns the current normalized rectangle.
func (g *RegionGesture) Selection() Rect {
	return NormalizeSelection(g.startX, g.startY, g.currentX, g.currentY, g.logicalWidth, g.logicalHeight)
}

// Press starts a drag at a logical position. Presses after a decision are
// ignored.
func (g *RegionGesture) Press(x, y int32) {
	if g.state != RegionSelecting {
		return
	}
	g.dragging = true
	g.startX, g.startY = x, y
	g.currentX, g.currentY = x, y
}

// Motion moves the live corner. Motion without a held button is ignored.
func (g *RegionGesture) Motion(x, y int32) {
	if !g.dragging || g.state != RegionSelecting {
		return
	}
	g.currentX, g.currentY = x, y
}

// Release confirms a large enough drag and cancels a smaller one.
func (g *RegionGesture) Release(x, y int32) {
	if !g.dragging || g.state != RegionSelecting {
		return
	}
	g.currentX, g.currentY = x, y
	g.dragging = false
	if g.Selection().TooSmall() {
		g.state = RegionCanceled
		return
	}
	g.state = RegionConfirmed
}

// Cancel ends the selection without saving. Escape, a second mouse button and
// a lost pointer grab use it.
func (g *RegionGesture) Cancel() {
	if g.state != RegionSelecting {
		return
	}
	g.dragging = false
	g.state = RegionCanceled
}

// ConfirmByKey accepts Enter once a large enough area is selected, so a stray
// Enter on the empty overlay cannot save a 1x1 image.
func (g *RegionGesture) ConfirmByKey() {
	if g.state != RegionSelecting {
		return
	}
	if g.Selection().TooSmall() {
		return
	}
	g.dragging = false
	g.state = RegionConfirmed
}
