// Package osd draws the transient brightness and volume capsule and owns the
// lazy overlay surfaces that carry it. It is not a menu: it takes no input,
// holds no timer while hidden, and never appears at startup.
package osd

import (
	"image/color"
	"math"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// BlurRects is the capsule's background-effect region in surface-local logical
// pixels for a capsule-sized surface. An opaque capsule sends an empty region,
// because the surface is then a solid 240x48 pill and any blur would only show
// through the four transparent corner triangles. A dimmed capsule blurs the
// rounded pill itself, never its bounding box. Both results are non-nil so the
// compositor clears the region instead of falling back to its whole-surface
// layer rule.
func BlurRects() []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return []wl.InputRect{}
	}
	return wl.RoundedBlurRects(0, 0, theme.OSDWidth, theme.OSDHeight,
		theme.OSDCapsuleRadius, theme.OSDCapsuleRadius,
		theme.OSDCapsuleRadius, theme.OSDCapsuleRadius)
}

// BlurRectsForSize returns the capsule's blur region in physical surface pixels
// for the configured surface dimensions, matching the centered rectangle Draw
// paints.
func BlurRectsForSize(width, height, scale int32) []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return []wl.InputRect{}
	}
	if scale < 1 {
		scale = 1
	}
	x, y, w, h := capsuleRect(width, height, scale)
	logical, ok := wl.InwardLogicalRect(x, y, w, h, scale)
	if !ok {
		return []wl.InputRect{}
	}
	rects := wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
		theme.OSDCapsuleRadius, theme.OSDCapsuleRadius,
		theme.OSDCapsuleRadius, theme.OSDCapsuleRadius)
	wl.ScaleInputRectsInPlace(rects, scale)
	return wl.ClipInputRects(rects, 0, 0, width, height)
}

func capsuleRect(width, height, scale int32) (x, y, w, h int32) {
	if scale < 1 {
		scale = 1
	}
	w = theme.OSDWidth * scale
	h = theme.OSDHeight * scale
	x = (width - w) / 2
	y = (height - h) / 2
	return x, y, w, h
}

// Level is the value one capsule shows.
type Level struct {
	Percent int
	Muted   bool
}

// TrackFillWidth is the logical fill width for a level: round(184 * level / 100),
// clamped to the track.
func TrackFillWidth(level int) int32 {
	if level < 0 {
		level = 0
	} else if level > 100 {
		level = 100
	}
	return int32(math.Round(float64(theme.OSDTrackWidth) * float64(level) / 100))
}

// Origin is the capsule's top-left corner in output-logical pixels. It is
// horizontally centred with a 16 px floor and always sits at the bottom of the
// output. A bottom bar keeps OSDGap above its inner edge; a top bar does not
// move the capsule to the top, and its -margin is not reserved on the bottom
// edge, so only the OSDEdgeInset screen floor applies.
func Origin(outputWidth, outputHeight int32, placement theme.BarPlacement) (x, y int32) {
	x = (outputWidth - theme.OSDWidth) / 2
	if x < theme.OSDEdgeInset {
		x = theme.OSDEdgeInset
	}
	if placement.Position == theme.BarTop {
		y = outputHeight - theme.OSDEdgeInset - theme.OSDHeight
	} else {
		y = outputHeight - placement.Offset() - theme.OSDBarGap - theme.OSDHeight
	}
	return x, y
}

// Draw paints one capsule into an ARGB8888 buffer. Every pixel outside the
// capsule is transparent; the buffer is cleared first because a reused surface
// may still hold the previous, possibly wider, fill.
func Draw(pixels []byte, width, height, stride, scale int32, level int, muted bool) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(color.RGBA{})
	if scale < 1 {
		scale = 1
	}

	x, y, capsuleWidth, capsuleHeight := capsuleRect(width, height, scale)
	radius := theme.OSDCapsuleRadius * scale
	// Resolve fill and 1 px hairline border in a single supersampled pass so
	// outer corner pixels never accumulate double coverage.
	canvas.FillAndStrokeRoundRect(x, y, capsuleWidth, capsuleHeight,
		radius, radius, radius, radius, scale,
		theme.WithSurfaceOpacity(theme.OSDCapsuleBackground), theme.MenuDivider)

	trackWidth := theme.OSDTrackWidth * scale
	trackHeight := theme.OSDTrackHeight * scale
	trackX := x + theme.OSDTrackInset*scale
	trackY := y + (capsuleHeight-trackHeight)/2
	canvas.FillRoundRect(trackX, trackY, trackWidth, trackHeight, trackHeight/2, theme.OSDTrackBackground)

	fillWidth := TrackFillWidth(level) * scale
	if fillWidth <= 0 {
		return
	}
	fill := theme.OSDForeground
	if muted {
		fill = theme.OSDForegroundMuted
	}
	// The left end follows the track's cap; the right end is square.
	canvas.FillRoundRectCorners(trackX, trackY, fillWidth, trackHeight,
		trackHeight/2, 0, 0, trackHeight/2, fill)
}

// Trigger decides whether a volume snapshot is worth a capsule. It suppresses
// the first valid snapshot after startup, every unavailable snapshot, and every
// snapshot whose level and mute state match the last one it acted on.
type Trigger struct {
	seen    bool
	percent int
	muted   bool
}

// Apply reports a level to draw. ok=false leaves the trigger state untouched.
func (t *Trigger) Apply(percent int, muted, ok bool) (Level, bool) {
	if !ok {
		return Level{}, false
	}
	if percent < 0 {
		percent = 0
	} else if percent > 100 {
		percent = 100
	}
	if !t.seen {
		t.seen = true
		t.percent, t.muted = percent, muted
		return Level{}, false
	}
	if percent == t.percent && muted == t.muted {
		return Level{}, false
	}
	t.percent, t.muted = percent, muted
	return Level{Percent: percent, Muted: muted}, true
}

type stoppableTimer interface {
	Stop() bool
}

// Burst coalesces a burst of audio events into one callback. The one-shot timer
// exists only while events are arriving, so a quiet session owns no timer.
type Burst struct {
	afterFunc func(time.Duration, func()) stoppableTimer
	delay     time.Duration
	timer     stoppableTimer
	sequence  atomic.Uint64
}

// NewBurst returns a coalescer that fires delay after the latest Schedule.
func NewBurst(delay time.Duration) *Burst {
	return &Burst{
		afterFunc: func(d time.Duration, f func()) stoppableTimer { return time.AfterFunc(d, f) },
		delay:     delay,
	}
}

// Schedule replaces any pending callback with fn.
func (b *Burst) Schedule(fn func()) {
	sequence := b.sequence.Add(1)
	if b.timer != nil {
		b.timer.Stop()
	}
	b.timer = b.afterFunc(b.delay, func() {
		if b.sequence.Load() != sequence {
			return
		}
		if fn != nil {
			fn()
		}
	})
}

// Stop cancels any pending callback.
func (b *Burst) Stop() {
	b.sequence.Add(1)
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
}
