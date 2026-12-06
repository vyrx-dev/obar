package notify

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// strip is the production Surface: one overlay layer surface per output,
// created when the first toast appears and destroyed when the last one leaves.
type strip struct {
	surface *wl.LayerSurface
	pointer *wl.PointerRouter
	output  *wl.Output
	onEvent func(Event)

	state     atomic.Pointer[StripState]
	animating atomic.Bool
	destroyed atomic.Bool

	// drawState and drawTime record the exact state and time the last Draw used,
	// so BlurRegion describes the same frame the toast slide was drawn at.
	drawState *StripState
	drawTime  time.Time

	hoverID       atomic.Uint32
	hoverAction   atomic.Value
	hoverOverflow atomic.Bool
	width         int32
	height        int32
	mapped        bool
}

// NewStrip creates one output's notification strip. It is an overlay layer,
// anchored opposite the bar, with no keyboard focus, an exclusive zone of -1
// and an input region that covers only the drawn toasts.
func NewStrip(client *wl.Client, pointer *wl.PointerRouter, onEvent func(Event),
	output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, state *StripState) (Surface, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	if info.Width <= 0 || info.Height <= 0 {
		return nil, fmt.Errorf("output %q has no geometry", info.DisplayName)
	}

	anchor, marginTop, marginBottom, marginRight := stripGeometry(placement.Position)
	width := state.Width
	if width < 1 {
		width = theme.NotifyEdgeInset + theme.NotifyMaxWidth
	}
	height := state.Height
	if height < 1 {
		height = 1
	}

	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar-notify",
		Anchor:        anchor,
		Width:         width,
		Height:        height,
		MarginTop:     marginTop,
		MarginBottom:  marginBottom,
		MarginRight:   marginRight,
		ExclusiveZone: -1,
		Layer:         wl.LayerOverlay,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
		// Two buffers: a mapped strip keeps one busy until the compositor
		// releases it, and a hover or a new toast must repaint immediately.
		SingleBuffer: false,
	})
	if err != nil {
		return nil, err
	}

	notificationStrip := &strip{
		surface: surface,
		pointer: pointer,
		output:  output,
		onEvent: onEvent,
		width:   width,
		height:  height,
	}
	notificationStrip.state.Store(state)
	notificationStrip.hoverAction.Store("")

	surface.Draw = func(pixels []byte, width, height, stride, drawScale int32) {
		now := time.Now()
		current := notificationStrip.state.Load()
		notificationStrip.drawState = current
		notificationStrip.drawTime = now
		animating := Draw(pixels, width, height, stride, drawScale, current, now)
		notificationStrip.animating.Store(animating)
	}
	// The frost follows the toasts, not the strip rectangle: the strip is
	// right-flushed and its transparent left band must never be blurred. It
	// reuses the state and time the last Draw captured so the blur region and
	// the toast slide describe the exact same frame.
	surface.BlurRegion = func(width, height, drawScale int32) []wl.InputRect {
		current := notificationStrip.drawState
		at := notificationStrip.drawTime
		if current == nil {
			current = notificationStrip.state.Load()
			at = time.Now()
		}
		return toastBlurRects(current, at, drawScale, width, height)
	}
	surface.OnFrame = func() {
		if notificationStrip.animating.Load() && !notificationStrip.destroyed.Load() {
			surface.Invalidate()
		}
	}
	if pointer != nil {
		pointer.OnPointer(surface.Surface(), wl.PointerHandlers{
			Press: func(x, y int32, button uint32, _ uint64) {
				current := notificationStrip.state.Load()
				interaction, ok := pressTarget(current, x, y, button)
				if !ok || notificationStrip.onEvent == nil {
					return
				}
				interaction.Output = output
				notificationStrip.onEvent(Event{
					Kind:           EventPress,
					Output:         output,
					Interaction:    interaction,
					HasInteraction: true,
				})
			},
		})
		pointer.OnHover(surface.Surface(), func(x, y int32, inside bool) {
			id, action, overflow := uint32(0), "", false
			if inside {
				id, action, overflow = hoverTarget(notificationStrip.state.Load(), x, y)
			}
			previous, _ := notificationStrip.hoverAction.Load().(string)
			if id == notificationStrip.hoverID.Load() && action == previous &&
				overflow == notificationStrip.hoverOverflow.Load() {
				return
			}
			notificationStrip.hoverID.Store(id)
			notificationStrip.hoverAction.Store(action)
			notificationStrip.hoverOverflow.Store(overflow)
			if notificationStrip.onEvent != nil {
				notificationStrip.onEvent(Event{
					Kind:          EventHover,
					Output:        output,
					HoverID:       id,
					HoverAction:   action,
					HoverOverflow: overflow,
				})
			}
		})
	}
	if err := surface.Realize(); err != nil {
		surface.Destroy()
		return nil, err
	}
	return notificationStrip, nil
}

// Configure replaces the drawn state, resizes the strip when the stack height
// changed, updates the toast-only input region and maps the strip.
func (s *strip) Configure(state *StripState) {
	if s.destroyed.Load() {
		return
	}
	s.state.Store(state)
	height := state.Height
	if height < 1 {
		height = 1
	}
	width := state.Width
	if width < 1 {
		width = s.width
	}
	if height != s.height || width != s.width {
		if err := s.surface.SetSize(width, height); err != nil {
			return
		}
		s.width, s.height = width, height
	}
	s.surface.SetInputRects(settledInputRects(state))
	if s.mapped {
		s.surface.Invalidate()
		return
	}
	s.surface.Show()
	s.mapped = true
}

// Repaint redraws the strip in place, used when the global surface opacity
// toggles while a toast is visible.
func (s *strip) Repaint() {
	if !s.destroyed.Load() {
		s.surface.Invalidate()
	}
}

// Destroy tears the strip down and forgets its pointer handlers.
func (s *strip) Destroy() {
	if s.destroyed.Swap(true) {
		return
	}
	if s.pointer != nil {
		s.pointer.Forget(s.surface.Surface())
	}
	s.surface.Destroy()
}

// DrawSize reports the logical surface size, used by tests.
func (s *strip) DrawSize() (int32, int32) { return s.width, s.height }
