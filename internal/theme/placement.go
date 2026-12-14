package theme

// BarPosition is the screen edge the bar is anchored to.
type BarPosition int

const (
	BarBottom BarPosition = iota
	BarTop
)

// BarPlacement describes where a bar sits on its output so popups can open
// against the bar instead of the screen edge. Margin is the gap between the bar
// and its screen edge when another bar occupies that edge; obar cannot query
// that from the compositor, so it is supplied as a flag.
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
// any unknown value, resolves opposite the bar; an explicit choice wins.
func (p OverlayPosition) Resolve(bar BarPosition) BarPosition {
	switch p {
	case OverlayTop:
		return BarTop
	case OverlayBottom:
		return BarBottom
	default:
		if bar == BarTop {
			return BarBottom
		}
		return BarTop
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

// Offset is the distance from the anchored screen edge to the bar's inner edge.
func (p BarPlacement) Offset() int32 {
	return p.Height + p.Margin
}

// SurfaceMargins is the layer-shell margin for the bar's anchored edge. The
// margin and exclusive zone are separate: the margin moves the bar in from the
// screen edge, while the exclusive zone still reserves only its own height.
func (p BarPlacement) SurfaceMargins() (top, right, bottom, left int32) {
	if p.Position == BarTop {
		return p.Margin, 0, 0, 0
	}
	return 0, 0, p.Margin, 0
}
