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

	hoverID     atomic.Uint32
	hoverAction atomic.Value
	height      int32
	mapped      bool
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

	anchor := uint32(wl.AnchorRight)
	marginTop := int32(0)
	marginBottom := int32(0)
	if placement.Position == theme.BarTop {
		anchor |= wl.AnchorBottom
		marginBottom = theme.NotifyEdgeInset - theme.NotifyTravel
	} else {
		anchor |= wl.AnchorTop
		marginTop = theme.NotifyEdgeInset - theme.NotifyTravel
	}
	height := state.Height
	if height < 1 {
		height = 1
	}

	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar-notify",
		Anchor:        anchor,
		Width:         theme.NotifyWidth,
		Height:        height,
		MarginTop:     marginTop,
		MarginBottom:  marginBottom,
		MarginRight:   theme.NotifyEdgeInset,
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
		height:  height,
	}
	notificationStrip.state.Store(state)
	notificationStrip.hoverAction.Store("")

	surface.Draw = func(pixels []byte, width, height, stride, drawScale int32) {
		current := notificationStrip.state.Load()
		animating := Draw(pixels, width, height, stride, drawScale, current, time.Now())
		notificationStrip.animating.Store(animating)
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
			id, action := uint32(0), ""
			if inside {
				id, action = hoverTarget(notificationStrip.state.Load(), x, y)
			}
			if id == notificationStrip.hoverID.Load() {
				previous, _ := notificationStrip.hoverAction.Load().(string)
				if action == previous {
					return
				}
			}
			notificationStrip.hoverID.Store(id)
			notificationStrip.hoverAction.Store(action)
			if notificationStrip.onEvent != nil {
				notificationStrip.onEvent(Event{Kind: EventHover, Output: output, HoverID: id, HoverAction: action})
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
	if height != s.height {
		if err := s.surface.SetSize(theme.NotifyWidth, height); err != nil {
			return
		}
		s.height = height
	}
	rects := make([]wl.InputRect, 0, len(state.Toasts))
	for _, toast := range state.Toasts {
		rects = append(rects, wl.InputRect{X: 0, Y: toast.Y, Width: theme.NotifyWidth, Height: toast.H})
	}
	s.surface.SetInputRects(rects)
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

// Hide unmaps the strip and frees its buffers.
func (s *strip) Hide() {
	if !s.destroyed.Load() {
		s.surface.Hide()
		s.mapped = false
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
func (s *strip) DrawSize() (int32, int32) { return theme.NotifyWidth, s.height }

// stateForTest exposes the last configured state to a same-package test.
func (s *strip) stateForTest() *StripState { return s.state.Load() }
