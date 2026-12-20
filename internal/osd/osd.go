// Package osd draws the transient brightness and volume capsule and owns the
// lazy overlay surfaces that carry it. It is not a menu: it takes no input,
// holds no timer while hidden, and never appears at startup.
package osd

import (
	"image/color"
	"math"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// BlurRects is the capsule's background-effect region in surface-local logical
// pixels for a capsule-sized surface. An opaque capsule sends an empty region,
// because the surface is then a solid 240x54 block and any blur would only show
// through the transparent corner triangles (none while the radius is sharp). A
// dimmed capsule blurs the capsule itself, never its bounding box beyond its
// corners. Both results are non-nil so the compositor clears the region instead
// of falling back to its whole-surface layer rule.
func BlurRects() []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return []wl.InputRect{}
	}
	return wl.RoundedBlurRects(0, 0, theme.OSDWidth, theme.OSDHeight,
		theme.OSDCapsuleRadiusValue(), theme.OSDCapsuleRadiusValue(),
		theme.OSDCapsuleRadiusValue(), theme.OSDCapsuleRadiusValue())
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
		theme.OSDCapsuleRadiusValue(), theme.OSDCapsuleRadiusValue(),
		theme.OSDCapsuleRadiusValue(), theme.OSDCapsuleRadiusValue())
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

// Source identifies which control the capsule reports. It is shown as a small
// glyph in the left icon slot; an unknown source draws no glyph.
type Source uint8

const (
	SourceUnknown Source = iota
	SourceBrightness
	SourceVolume
)

// Level is the value one capsule shows: its percentage, mute state and source.
// It is comparable so the trigger, group, factory and layer can compare and
// forward one small value without splitting the fields apart.
type Level struct {
	Percent int
	Muted   bool
	Source  Source
}

func (l Level) clamped() Level {
	if l.Percent < 0 {
		l.Percent = 0
	} else if l.Percent > 200 {
		l.Percent = 200
	}
	return l
}

// TrackFillWidth is the logical fill width for a level: round(130 * level / 100),
// clamped to the track. A level above 100 % fills the whole track; the label
// still shows the real, amplified number.
func TrackFillWidth(level int) int32 {
	if level < 0 {
		level = 0
	} else if level > 100 {
		level = 100
	}
	return int32(math.Round(float64(theme.OSDTrackWidth) * float64(level) / 100))
}

// Origin is the capsule's top-left corner in output-logical pixels. It is
// horizontally centred with a 16 px floor and sits on the overlay's own
// resolved edge: opposite the bar by default, or on an explicitly chosen top or
// bottom edge. When it shares the bar's edge it clears the bar's height and
// margin with the OSDGap breath.
func Origin(outputWidth, outputHeight int32, placement theme.OverlayPlacement) (x, y int32) {
	x = (outputWidth - theme.OSDWidth) / 2
	if x < theme.OSDEdgeInset {
		x = theme.OSDEdgeInset
	}
	edge, inset := overlayInset(placement)
	if edge == theme.BarTop {
		y = inset
	} else {
		y = outputHeight - inset - theme.OSDHeight
	}
	return x, y
}

// overlayInset resolves the capsule's edge and its distance from that screen
// edge. Auto (and any invalid value) lands opposite the bar; sharing the bar's
// edge adds the bar's own inner-edge offset to the 16 px screen floor.
func overlayInset(placement theme.OverlayPlacement) (theme.BarPosition, int32) {
	edge := placement.Edge()
	inset := theme.OSDEdgeInset
	if placement.SameEdgeAsBar() {
		inset = placement.Bar.Offset() + theme.OSDBarGap
	}
	return edge, inset
}

// layerGeometry is the pure part of the layer-shell setup: the anchor for the
// capsule's edge, the left margin that centres it, and the top or bottom margin
// Origin measured.
func layerGeometry(outputWidth, outputHeight int32, placement theme.OverlayPlacement) (anchor uint32, marginLeft, marginTop, marginBottom int32) {
	x, _ := Origin(outputWidth, outputHeight, placement)
	marginLeft = x
	edge, inset := overlayInset(placement)
	if edge == theme.BarTop {
		anchor = uint32(wl.AnchorLeft | wl.AnchorTop)
		marginTop = inset
	} else {
		anchor = uint32(wl.AnchorLeft | wl.AnchorBottom)
		marginBottom = inset
	}
	return anchor, marginLeft, marginTop, marginBottom
}

// Draw paints one capsule into an ARGB8888 buffer. Every pixel outside the
// capsule is transparent; the buffer is cleared first because a reused surface
// may still hold the previous, possibly wider, fill. The source glyph and
// percentage label are drawn whenever faces is non-nil, so track-only tests can
// pass nil.
func Draw(pixels []byte, width, height, stride, scale int32, level Level, faces *render.FaceSet) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(color.RGBA{})
	if scale < 1 {
		scale = 1
	}
	level = level.clamped()

	x, y, capsuleWidth, capsuleHeight := capsuleRect(width, height, scale)
	radius := theme.OSDCapsuleRadiusValue() * scale
	// Resolve fill and 1 px hairline border in a single supersampled pass so
	// outer corner pixels never accumulate double coverage.
	canvas.FillAndStrokeRoundRect(x, y, capsuleWidth, capsuleHeight,
		radius, radius, radius, radius, scale,
		theme.WithSurfaceOpacity(theme.OSDCapsuleBackground), theme.MenuDivider)

	trackWidth := theme.OSDTrackWidth * scale
	trackHeight := theme.OSDTrackHeight * scale
	trackX := x + theme.OSDTrackLeftInset*scale
	trackY := y + (capsuleHeight-trackHeight)/2
	canvas.FillRoundRect(trackX, trackY, trackWidth, trackHeight, trackHeight/2, theme.OSDTrackBackground)

	foreground := theme.OSDForeground
	switch {
	case level.Muted:
		foreground = theme.OSDForegroundMuted
	case level.Percent > 100:
		foreground = theme.OSDAmplifiedForeground
	}
	fillWidth := TrackFillWidth(level.Percent) * scale
	if fillWidth > 0 {
		// The left end follows the track's cap; the right end is square.
		canvas.FillRoundRectCorners(trackX, trackY, fillWidth, trackHeight,
			trackHeight/2, 0, 0, trackHeight/2, foreground)
	}

	if faces == nil || faces.Primary == nil {
		return
	}
	if glyph := sourceGlyph(level); glyph != 0 {
		if bounds, ok := faces.IconBounds(glyph); ok {
			iconX := x + theme.OSDTrackInset*scale - int32(bounds.Min.X)
			iconY := y + (capsuleHeight-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
			canvas.DrawStringIcon(faces, iconX, iconY, string(glyph), foreground)
		}
	}
	label := strconv.Itoa(level.Percent) + "%"
	textWidth := int32(faces.MeasureStringBold(label))
	textX := x + capsuleWidth - theme.OSDTrackInset*scale - textWidth - scale
	// Keep the label clear of the fill even if a fallback font is wider than
	// the semibold module face the layout is measured against.
	if minimum := trackX + trackWidth + theme.OSDTrackTextGap*scale; textX < minimum {
		textX = minimum
	}
	textY := capsuleBaseline(faces, y, capsuleHeight, label)
	canvas.DrawStringBold(faces, textX, textY, label, foreground)
}

func sourceGlyph(level Level) rune {
	switch level.Source {
	case SourceBrightness:
		return theme.OSDBrightnessGlyph
	case SourceVolume:
		if level.Muted {
			return theme.OSDMuteGlyph
		}
		return theme.OSDVolumeGlyph
	default:
		return 0
	}
}

// capsuleBaseline centres the label's ink in the capsule, using the same
// ink-aware arithmetic as the bar's module labels.
func capsuleBaseline(faces *render.FaceSet, top, height int32, sample string) int32 {
	if minY, maxY, ok := faces.InkExtent(sample); ok {
		return top + (height-int32(maxY-minY))/2 - int32(minY)
	}
	ascent, descent, _ := faces.Metrics()
	return top + (height+int32(ascent)-int32(descent))/2
}

// Trigger decides whether a snapshot is worth a capsule. It suppresses the
// first valid snapshot after startup, every unavailable snapshot, and every
// snapshot whose percentage, mute state and source match the last one it acted
// on.
type Trigger struct {
	seen  bool
	level Level
}

// Apply reports a level to draw. ok=false leaves the trigger state untouched.
// Amplified volume reaches 200 %, so a 100 -> 105 change is a real change
// instead of being flattened to the same 100 %. A source change at the same
// percentage is also a new value.
func (t *Trigger) Apply(level Level, ok bool) (Level, bool) {
	if !ok {
		return Level{}, false
	}
	level = level.clamped()
	if !t.seen {
		t.seen = true
		t.level = level
		return Level{}, false
	}
	if level == t.level {
		return Level{}, false
	}
	t.level = level
	return level, true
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
