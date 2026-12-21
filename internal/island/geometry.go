package island

import (
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Surface tiers. Every compact morph animates inside the 320x40 surface with
// zero buffer reallocations; only an explicit expand upgrades to 360x124, and
// collapse returns to Compact only after the shrink morph has settled.
const (
	CompactWidth   int32 = 320
	CompactHeight  int32 = 40
	ExpandedWidth  int32 = 360
	ExpandedHeight int32 = 124
	// TopMargin is the pill's logical top inset inside its tier surface. Both
	// compact (6 + 28 + 6) and expanded (6 + 112 + 6) tiers are symmetric.
	TopMargin int32 = 6
	// MorphDuration is the EaseOutQuint pill morph duration.
	MorphDuration = 220 * time.Millisecond
)

// Target pill sizes per mode in logical pixels. Compact modes stay tight around
// their content (narrow clock and dynamic workspace pill) and only widen when
// media, OSD or expanded controls actually need the space.
const (
	ClockPillWidth     float64 = 76
	WorkspacePillWidth float64 = 68 // canonical 4-workspace width (38 + 10*(4-1))
	MediaPillWidth     float64 = 220
	OSDPillWidth       float64 = 232
	ExpandedPillWidth  float64 = 344

	CompactPillHeight  float64 = 28
	CompactPillRadius  float64 = 14
	ExpandedPillHeight float64 = 112
	ExpandedPillRadius float64 = 28

	compactRecordingExtraWidth float64 = 18
)

type pillSize struct {
	w, h, r float64
}

// WorkspacePillWidthFor computes a tight logical pill width for count
// workspaces (clamped to 1..5): 12 px padding each side, one 14 px active
// capsule, 4 px inactive dots, and 6 px edge-to-edge gaps, floored at 58 px.
func WorkspacePillWidthFor(count int, recording bool) float64 {
	if count < 1 {
		count = 1
	} else if count > 5 {
		count = 5
	}
	w := 38.0 + 10.0*float64(count-1)
	if w < 58 {
		w = 58
	}
	if recording {
		w += compactRecordingExtraWidth
	}
	return w
}

func targetPill(mode Mode) pillSize {
	return targetPillFor(mode, 4, false)
}

func targetPillFor(mode Mode, workspaceCount int, recording bool) pillSize {
	switch mode {
	case ModeWorkspace:
		return pillSize{w: WorkspacePillWidthFor(workspaceCount, recording), h: CompactPillHeight, r: CompactPillRadius}
	case ModeMedia:
		w := MediaPillWidth
		if recording {
			w += compactRecordingExtraWidth
		}
		return pillSize{w: w, h: CompactPillHeight, r: CompactPillRadius}
	case ModeOSD:
		w := OSDPillWidth
		if recording {
			w += compactRecordingExtraWidth
		}
		return pillSize{w: w, h: CompactPillHeight, r: CompactPillRadius}
	case ModeExpanded:
		return pillSize{w: ExpandedPillWidth, h: ExpandedPillHeight, r: ExpandedPillRadius}
	default:
		w := ClockPillWidth
		if recording {
			w += compactRecordingExtraWidth
		}
		return pillSize{w: w, h: CompactPillHeight, r: CompactPillRadius}
	}
}

// Geometry owns the pill's current animated logical size and radius. It is a
// pure value stepper: callers pass the time explicitly, which lets the live
// OnFrame callback and deterministic tests share the exact same interpolation.
type Geometry struct {
	Mode   Mode
	W, H   float64
	Radius float64

	from      pillSize
	to        pillSize
	started   time.Time
	duration  time.Duration
	animating bool
	ready     bool
}

// NewGeometry returns a compact Clock pill ready to step.
func NewGeometry() *Geometry {
	return &Geometry{duration: MorphDuration}
}

func (g *Geometry) ensureDuration() {
	if g.duration <= 0 {
		g.duration = MorphDuration
	}
}

// SetMode retargets the pill to mode at now using default compact widths.
func (g *Geometry) SetMode(mode Mode, now time.Time) bool {
	return g.SetTarget(mode, 4, false, now)
}

// SetTarget retargets the pill to mode with content-aware width (workspace
// count and optional recording dot). The first call snaps without animating; a
// retarget mid-morph starts from the interpolated current shape so the pill
// never jumps. It reports whether a new morph was started.
func (g *Geometry) SetTarget(mode Mode, workspaceCount int, recording bool, now time.Time) bool {
	g.ensureDuration()
	target := targetPillFor(mode, workspaceCount, recording)
	if !g.ready {
		g.Mode = mode
		g.from, g.to = target, target
		g.W, g.H, g.Radius = target.w, target.h, target.r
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
	g.W, g.H, g.Radius = current.w, current.h, current.r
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
		w: g.from.w + (g.to.w-g.from.w)*progress,
		h: g.from.h + (g.to.h-g.from.h)*progress,
		r: g.from.r + (g.to.r-g.from.r)*progress,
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
	g.W, g.H, g.Radius = current.w, current.h, current.r
	g.animating = current != g.to
	return g.animating
}

// Animating reports whether the last StepAt/SetMode left a morph in flight.
func (g *Geometry) Animating() bool {
	return g.animating
}

// PillRect returns the current pill rectangle in physical pixels, centered
// horizontally inside the tier surface at TopMargin. It is the single source
// for Draw, InputRegion and the blur region.
func (g *Geometry) PillRect(width, height, scale int32) wl.InputRect {
	return pillPhysicalRect(g.W, g.H, width, height, scale)
}

func pillPhysicalRect(pillW, pillH float64, width, height, scale int32) wl.InputRect {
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
	y := TopMargin * scale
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

// BlurRects returns the pill's rounded blur rectangles in physical pixels,
// clipped to the tier surface. The caller turns it into an empty region when
// the surface is opaque; this method always returns the rounded shape so tests
// and translucent modes share the exact geometry.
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
	rects := wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
		radius, radius, radius, radius)
	wl.ScaleInputRectsInPlace(rects, scale)
	return wl.ClipInputRects(rects, 0, 0, width, height)
}
