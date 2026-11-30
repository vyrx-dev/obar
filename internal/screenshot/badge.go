package screenshot

import "fmt"

// The region overlay's readout. It sits near the selection so the size and the
// available keys are visible without a second window.
const (
	RegionBadgePadding = 8
	RegionBadgeGap     = 2
	RegionBadgeOffset  = 8

	RegionBadgeHint     = "enter save/copy · ctrl+c copy · ctrl+s save · esc cancel"
	RegionBadgeDragHint = "drag to select · esc cancel"
)

// RegionBadgeText returns the size line and the hint. The size is empty until
// a drag rectangle exists, so the empty overlay only shows the drag hint.
func RegionBadgeText(selection Rect) (sizeText, hintText string) {
	if selection.Width > 0 && selection.Height > 0 {
		return fmt.Sprintf("%d × %d", selection.Width, selection.Height), RegionBadgeHint
	}
	return "", RegionBadgeDragHint
}

// PlaceRegionBadge puts a width x height badge near the selection's top-left
// corner. It prefers the inside corner when the selection can hold it, else it
// sits just below the selection, then just above, and never leaves the output.
func PlaceRegionBadge(selection Rect, logicalWidth, logicalHeight, width, height int32) Rect {
	if logicalWidth <= 0 || logicalHeight <= 0 || width <= 0 || height <= 0 {
		return Rect{}
	}
	x, y := int32(12), int32(12)
	if selection.Width > 0 && selection.Height > 0 {
		inside := selection.Width >= width+2*RegionBadgeOffset &&
			selection.Height >= height+2*RegionBadgeOffset
		x = selection.X
		switch {
		case inside:
			x += RegionBadgeOffset
			y = selection.Y + RegionBadgeOffset
		case selection.Y+selection.Height+RegionBadgeOffset+height <= logicalHeight:
			y = selection.Y + selection.Height + RegionBadgeOffset
		case selection.Y-height-RegionBadgeOffset >= 0:
			y = selection.Y - height - RegionBadgeOffset
		default:
			x = selection.X + RegionBadgeOffset
			y = selection.Y + RegionBadgeOffset
		}
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		if x+width > logicalWidth {
			x = logicalWidth - width
		}
		if y+height > logicalHeight {
			y = logicalHeight - height
		}
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
	}
	return Rect{X: x, Y: y, Width: width, Height: height}
}
