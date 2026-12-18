package osd

import (
	"fmt"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// layer is the production Surface: one overlay layer surface on one output,
// created lazily and reused while hidden.
type layer struct {
	surface *wl.LayerSurface
	mu      sync.Mutex // protects the complete level across the main loop and Wayland draws
	level   Level
}

// NewLayer creates one capsule surface seeded with the first level, so a
// configure dispatched between Realize and the caller's next Show cannot paint
// a 0 % frame. It is an overlay layer with an empty input region and no
// keyboard focus, so it never takes the pointer or a key, and it reserves no
// exclusive zone. faces draws the source glyph and percentage label; nil keeps
// the capsule track-only.
func NewLayer(client *wl.Client, output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, level Level, faces *render.FaceSet) (Surface, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	logicalWidth := info.Width / scale
	logicalHeight := info.Height / scale
	if logicalWidth <= 0 || logicalHeight <= 0 {
		return nil, fmt.Errorf("output %q has no geometry", info.DisplayName)
	}
	anchor, marginLeft, marginTop, marginBottom := layerGeometry(logicalWidth, logicalHeight, placement)

	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:       output,
		Namespace:    "obar-osd",
		Anchor:       anchor,
		Width:        theme.OSDWidth,
		Height:       theme.OSDHeight,
		MarginTop:    marginTop,
		MarginBottom: marginBottom,
		MarginLeft:   marginLeft,
		// Exclusive zone -1 keeps the bar's own reserved strip from pushing
		// the capsule a second time: the bottom margin is already measured
		// from the screen edge.
		ExclusiveZone: -1,
		Layer:         wl.LayerOverlay,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
		// Two buffers, not one: a mapped capsule keeps its single shm buffer
		// busy until the compositor releases it, so a later level would have
		// no free buffer to draw into and would only appear after a hide and
		// a fresh show. Alternating buffers updates the same capsule in place.
		SingleBuffer: false,
		InputNone:    true,
	})
	if err != nil {
		return nil, err
	}

	capsule := &layer{surface: surface, level: level}
	surface.Draw = func(pixels []byte, width, height, stride, drawScale int32) {
		capsule.mu.Lock()
		state := capsule.level
		capsule.mu.Unlock()
		Draw(pixels, width, height, stride, drawScale, state, faces)
	}
	// The blur region follows the configured surface size and current surface
	// opacity on every commit: opaque sends an empty region, dimmed sends the
	// centered rounded pill matching Draw.
	surface.BlurRegion = BlurRectsForSize
	if err := surface.Realize(); err != nil {
		surface.Destroy()
		return nil, err
	}
	return capsule, nil
}

func (l *layer) Show(level Level) {
	l.mu.Lock()
	l.level = level
	l.mu.Unlock()
	l.surface.Show()
}

func (l *layer) Hide() { l.surface.Hide() }

func (l *layer) Destroy() { l.surface.Destroy() }

// Repaint redraws the visible capsule from its stored level and mute state.
// Invalidate keeps the surface mapped and leaves the group's timer alone.
func (l *layer) Repaint() { l.surface.Invalidate() }
