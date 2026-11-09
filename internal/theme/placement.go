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

// Offset is the distance from the anchored screen edge to the bar's inner edge.
func (p BarPlacement) Offset() int32 {
	return p.Height + p.Margin
}
