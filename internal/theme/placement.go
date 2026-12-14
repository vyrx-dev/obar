package theme

// BarPosition is the screen edge the bar is anchored to.
type BarPosition int

const (
	BarBottom BarPosition = iota
	BarTop
	BarLeft
	BarRight
)

// Vertical reports whether the edge runs down a screen side, so the bar is a
// column rather than a row.
func (p BarPosition) Vertical() bool {
	return p == BarLeft || p == BarRight
}

// String is the persisted name of an edge. It matches settings.barPosition.
func (p BarPosition) String() string {
	switch p {
	case BarTop:
		return "top"
	case BarLeft:
		return "left"
	case BarRight:
		return "right"
	default:
		return "bottom"
	}
}

// ParseBarPosition turns a persisted edge name into a BarPosition. An unknown
// value reports false and the bottom edge, matching the bar's fallback.
func ParseBarPosition(value string) (BarPosition, bool) {
	switch value {
	case "bottom":
		return BarBottom, true
	case "top":
		return BarTop, true
	case "left":
		return BarLeft, true
	case "right":
		return BarRight, true
	default:
		return BarBottom, false
	}
}

// BarPlacement describes where a bar sits on its output so popups can open
// against the bar instead of the screen edge. Margin is the gap between the bar
// and its screen edge when another bar occupies that edge; obar cannot query
// that from the compositor, so it is supplied as a flag. Height is the bar's
// cross-axis thickness when a caller overrides it; otherwise Thickness falls
// back to the horizontal bar height or the vertical bar width.
type BarPlacement struct {
	Position BarPosition
	Height   int32
	Margin   int32
}

// OverlayPosition is a persisted overlay choice: automatic (opposite the bar),
// or explicitly pinned to the top or bottom screen edge.
type OverlayPosition int

const (
	OverlayAuto OverlayPosition = iota
	OverlayTop
	OverlayBottom
)

// Resolve turns an overlay choice into the screen edge it occupies. Auto, and
// any unknown value, resolves opposite the bar; an explicit choice wins. A
// vertical bar has no opposite horizontal edge, so auto resolves to the top.
func (p OverlayPosition) Resolve(bar BarPosition) BarPosition {
	switch p {
	case OverlayTop:
		return BarTop
	case OverlayBottom:
		return BarBottom
	default:
		switch bar {
		case BarTop:
			return BarBottom
		case BarBottom:
			return BarTop
		default:
			return BarTop
		}
	}
}

// OverlayPlacement pairs the bar's placement with an overlay's independent
// position choice, so the overlay can resolve its own edge and know whether it
// shares the bar's edge.
type OverlayPlacement struct {
	Bar      BarPlacement
	Position OverlayPosition
}

// Edge is the screen edge the overlay occupies.
func (p OverlayPlacement) Edge() BarPosition {
	return p.Position.Resolve(p.Bar.Position)
}

// SameEdgeAsBar reports whether the overlay shares the bar's screen edge and
// therefore has to clear the bar's height and margin.
func (p OverlayPlacement) SameEdgeAsBar() bool {
	return p.Edge() == p.Bar.Position
}

// Thickness is the bar's cross-axis size: an explicit Height when one is set,
// otherwise the vertical width on a side edge and the horizontal height on the
// top or bottom edge.
func (p BarPlacement) Thickness() int32 {
	if p.Height > 0 {
		return p.Height
	}
	if p.Position.Vertical() {
		return BarVerticalWidth
	}
	return BarHeight
}

// Offset is the distance from the anchored screen edge to the bar's inner edge.
func (p BarPlacement) Offset() int32 {
	return p.Thickness() + p.Margin
}

// SurfaceMargins is the layer-shell margin for the bar's anchored edge. The
// margin and exclusive zone are separate: the margin moves the bar in from the
// screen edge, while the exclusive zone still reserves only its own thickness.
func (p BarPlacement) SurfaceMargins() (top, right, bottom, left int32) {
	switch p.Position {
	case BarTop:
		return p.Margin, 0, 0, 0
	case BarLeft:
		return 0, 0, 0, p.Margin
	case BarRight:
		return 0, p.Margin, 0, 0
	default:
		return 0, 0, p.Margin, 0
	}
}
