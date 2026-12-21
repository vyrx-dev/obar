package island

import (
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Surface tiers. Every compact morph animates inside the 320x44 surface with
// zero buffer reallocations; only an explicit expand upgrades to 392x124 (sized
// to fit both the floating pill and the attached notch's concave outer ears),
// and collapse returns to Compact only after the shrink morph has settled.
const (
	CompactWidth   int32 = 320
	CompactHeight  int32 = 44
	ExpandedWidth  int32 = 392
	ExpandedHeight int32 = 124
	// TopMargin is the floating pill's logical top inset inside its tier
	// surface. Attached notch mode sits flush at y=0.
	TopMargin int32 = 6
	// MorphDuration is the EaseOutQuint pill morph duration.
	MorphDuration = 220 * time.Millisecond
)

// Target pill and attached-notch sizes per mode in logical pixels.
const (
	ClockPillWidth     float64 = 144
	WorkspacePillWidth float64 = 196
	MediaPillWidth     float64 = 240
	OSDPillWidth       float64 = 232
	ExpandedPillWidth  float64 = 344

	CompactPillHeight  float64 = 32
	CompactPillRadius  float64 = 16
	ExpandedPillHeight float64 = 112
	ExpandedPillRadius float64 = 28

	CompactNotchHeight        float64 = 34
	CompactNotchBottomRadius  float64 = 16
	CompactNotchEarRadius     float64 = 12
	ExpandedNotchHeight       float64 = 112
	ExpandedNotchBottomRadius float64 = 26
	ExpandedNotchEarRadius    float64 = 16
)

type pillSize struct {
	w, h, r, earR float64
}

func topMarginForStyle(style Style) int32 {
	if style == StyleNotch {
		return 0
	}
	return TopMargin
}

func targetPill(mode Mode) pillSize {
	return targetPillForStyle(mode, StyleFloating)
}

func targetPillForStyle(mode Mode, style Style) pillSize {
	var w float64
	switch mode {
	case ModeWorkspace:
		w = WorkspacePillWidth
	case ModeMedia:
		w = MediaPillWidth
	case ModeOSD:
		w = OSDPillWidth
	case ModeExpanded:
		w = ExpandedPillWidth
	default:
		w = ClockPillWidth
	}
	if style == StyleNotch {
		if mode == ModeExpanded {
			return pillSize{w: w, h: ExpandedNotchHeight, r: ExpandedNotchBottomRadius, earR: ExpandedNotchEarRadius}
		}
		return pillSize{w: w, h: CompactNotchHeight, r: CompactNotchBottomRadius, earR: CompactNotchEarRadius}
	}
	if mode == ModeExpanded {
		return pillSize{w: w, h: ExpandedPillHeight, r: ExpandedPillRadius}
	}
	return pillSize{w: w, h: CompactPillHeight, r: CompactPillRadius}
}

// Geometry owns the island's current animated logical size and radii. It is a
// pure value stepper: callers pass the time explicitly, which lets the live
// OnFrame callback and deterministic tests share the exact same interpolation.
type Geometry struct {
	Style     Style
	Mode      Mode
	W, H      float64
	Radius    float64
	EarRadius float64

	from      pillSize
	to        pillSize
	started   time.Time
	duration  time.Duration
	animating bool
	ready     bool
}

// NewGeometry returns a compact floating Clock pill ready to step.
func NewGeometry() *Geometry {
	return NewGeometryWithStyle(StyleFloating)
}

// NewGeometryWithStyle returns a compact Clock geometry configured for style.
func NewGeometryWithStyle(style Style) *Geometry {
	if style != StyleNotch {
		style = StyleFloating
	}
	return &Geometry{Style: style, duration: MorphDuration}
}

func (g *Geometry) ensureDefaults() {
	if g.duration <= 0 {
		g.duration = MorphDuration
	}
	if g.Style != StyleNotch {
		g.Style = StyleFloating
	}
}

// SetMode retargets the island to mode at now. The first call snaps without
// animating; a retarget mid-morph starts from the interpolated current shape so
// the island never jumps. It reports whether a new morph was started.
func (g *Geometry) SetMode(mode Mode, now time.Time) bool {
	g.ensureDefaults()
	target := targetPillForStyle(mode, g.Style)
	if !g.ready {
		g.Mode = mode
		g.from, g.to = target, target
		g.W, g.H, g.Radius, g.EarRadius = target.w, target.h, target.r, target.earR
		g.started = now
		g.animating = false
		g.ready = true
		return false
	}
	if g.Mode == mode && g.to == target {
		return false
	}
	current := g.sample(now)
	g.Mode = mode
	g.from = current
	g.to = target
	g.started = now
	g.W, g.H, g.Radius, g.EarRadius = current.w, current.h, current.r, current.earR
	g.animating = current != target
	return true
}

func (g *Geometry) sample(now time.Time) pillSize {
	if g.from == g.to || g.duration <= 0 {
		return g.to
	}
	elapsed := now.Sub(g.started)
	if elapsed <= 0 {
		return g.from
	}
	if elapsed >= g.duration {
		return g.to
	}
	progress := render.EaseOutQuint(float64(elapsed) / float64(g.duration))
	return pillSize{
		w:    g.from.w + (g.to.w-g.from.w)*progress,
		h:    g.from.h + (g.to.h-g.from.h)*progress,
		r:    g.from.r + (g.to.r-g.from.r)*progress,
		earR: g.from.earR + (g.to.earR-g.from.earR)*progress,
	}
}

// StepAt advances the geometry to now and reports whether a morph is still in
// flight. Once the duration elapses the values snap exactly to the target.
func (g *Geometry) StepAt(now time.Time) bool {
	if !g.ready {
		g.SetMode(g.Mode, now)
		return false
	}
	current := g.sample(now)
	g.W, g.H, g.Radius, g.EarRadius = current.w, current.h, current.r, current.earR
	g.animating = current != g.to
	return g.animating
}

// Animating reports whether the last StepAt/SetMode left a morph in flight.
func (g *Geometry) Animating() bool {
	return g.animating
}

// PillRect returns the current island body rectangle in physical pixels,
// centered horizontally inside the tier surface at the style's top margin (6 px
// for floating pill, 0 px for attached notch). It is the single source for
// Draw, InputRegion and the blur region.
func (g *Geometry) PillRect(width, height, scale int32) wl.InputRect {
	return pillPhysicalRectForStyle(g.Style, g.W, g.H, width, height, scale)
}

func pillPhysicalRect(pillW, pillH float64, width, height, scale int32) wl.InputRect {
	return pillPhysicalRectForStyle(StyleFloating, pillW, pillH, width, height, scale)
}

func pillPhysicalRectForStyle(style Style, pillW, pillH float64, width, height, scale int32) wl.InputRect {
	if scale < 1 {
		scale = 1
	}
	if pillW < 0 {
		pillW = 0
	}
	if pillH < 0 {
		pillH = 0
	}
	w := int32(math.Round(pillW * float64(scale)))
	h := int32(math.Round(pillH * float64(scale)))
	y := topMarginForStyle(style) * scale
	if height < 0 {
		height = 0
	}
	if width < 0 {
		width = 0
	}
	if maxH := height - y; maxH < 0 {
		h = 0
	} else if h > maxH {
		h = maxH
	}
	if w > width {
		w = width
	}
	x := (width - w) / 2
	return wl.InputRect{X: x, Y: y, Width: w, Height: h}
}

// BlurRects returns the island's rounded or attached-notch blur rectangles in
// physical pixels, clipped to the tier surface. The caller turns it into an
// empty region when the surface is opaque; this method always returns the shape
// so tests and translucent modes share the exact geometry.
func (g *Geometry) BlurRects(width, height, scale int32) []wl.InputRect {
	physical := g.PillRect(width, height, scale)
	if physical.Width <= 0 || physical.Height <= 0 {
		return []wl.InputRect{}
	}
	if scale < 1 {
		scale = 1
	}
	logical, ok := wl.InwardLogicalRect(physical.X, physical.Y, physical.Width, physical.Height, scale)
	if !ok {
		return []wl.InputRect{}
	}
	radius := int32(math.Round(g.Radius))
	var rects []wl.InputRect
	if g.Style == StyleNotch {
		earR := int32(math.Round(g.EarRadius))
		rects = wl.NotchBlurRects(logical.X, logical.Y, logical.Width, logical.Height, earR, radius)
	} else {
		rects = wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
			radius, radius, radius, radius)
	}
	wl.ScaleInputRectsInPlace(rects, scale)
	return wl.ClipInputRects(rects, 0, 0, width, height)
}
