package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See LICENSE.wlbar.

import (
	"fmt"
	"os"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
)

const (
	AnchorTop    = 1
	AnchorBottom = 2
	AnchorLeft   = 4
	AnchorRight  = 8

	LayerTop = 2
)

// BarSurface is a layer-shell surface used as a horizontal bar on one output.
// Phase 1 supports integer output scale only.
type BarSurface struct {
	client    *Client
	wlSurface *client.Surface
	layerSurf *layershell.LayerSurface
	output    *Output

	Width  int32
	Height int32
	Scale  int32

	// Draw fills the physical buffer. scale is the output scale the buffer was
	// allocated for, so geometry can be expressed in logical pixels.
	Draw func(pixels []byte, width, height, stride int32, scale int32)

	// OnFirstFrame fires once, after this surface's first successful commit.
	OnFirstFrame func()

	bufA, bufB *ShmBuffer

	requestedHeight int32
	logicalW        int32
	logicalH        int32

	configured bool
	presented  bool
	dirty      bool
	frameCB    *client.Callback
}

// NewBarSurface creates the bar's layer surface on output, anchored to the
// bottom, left and right edges. logicalHeight is in surface-local pixels.
func NewBarSurface(c *Client, output *Output, logicalHeight int32, scale int32) (*BarSurface, error) {
	if scale < 1 {
		scale = 1
	}

	c.WlLock()
	defer c.WlUnlock()

	wl, err := c.Globals.Compositor.CreateSurface()
	if err != nil {
		return nil, fmt.Errorf("create_surface: %w", err)
	}

	layer := layershell.NewLayerSurface(c.ctx)
	var outputProxy client.Proxy
	if output != nil {
		outputProxy = output.WL
	}
	if err := getLayerSurface(c.ctx, c.Globals.LayerShell, layer, wl, outputProxy, LayerTop, "obar"); err != nil {
		_ = wl.Destroy()
		return nil, fmt.Errorf("get_layer_surface: %w", err)
	}

	b := &BarSurface{
		client:          c,
		wlSurface:       wl,
		layerSurf:       layer,
		output:          output,
		Scale:           scale,
		requestedHeight: logicalHeight,
		logicalH:        logicalHeight,
	}

	if err := wl.SetBufferScale(scale); err != nil {
		return nil, fmt.Errorf("set_buffer_scale: %w", err)
	}
	if err := layer.SetAnchor(AnchorBottom | AnchorLeft | AnchorRight); err != nil {
		return nil, err
	}
	if err := layer.SetSize(0, uint32(logicalHeight)); err != nil {
		return nil, err
	}
	if err := layer.SetExclusiveZone(logicalHeight); err != nil {
		return nil, err
	}
	if err := layer.SetKeyboardInteractivity(0); err != nil {
		return nil, err
	}

	layer.SetConfigureHandler(func(e layershell.LayerSurfaceConfigureEvent) {
		c.WlLock()
		defer c.WlUnlock()
		_ = layer.AckConfigure(e.Serial)

		w, h := int32(e.Width), int32(e.Height)
		if w == 0 {
			w = b.outputWidthLocked()
		}
		if h == 0 {
			h = b.requestedHeight
		}
		b.logicalW, b.logicalH = w, h
		b.configured = true
		b.resizeLocked()
	})
	layer.SetClosedHandler(func(layershell.LayerSurfaceClosedEvent) {
		c.WlLock()
		b.configured = false
		c.WlUnlock()
	})

	return b, nil
}

func (b *BarSurface) outputWidthLocked() int32 {
	if b.output != nil {
		if info := b.output.Snapshot(); info.Width > 0 {
			return info.Width / b.Scale
		}
	}
	return b.logicalW
}

// Realize commits the initial state so the compositor sends the first
// configure. Call it after Draw and OnFirstFrame are set.
func (b *BarSurface) Realize() error {
	b.client.WlLock()
	defer b.client.WlUnlock()
	return b.wlSurface.Commit()
}

func (b *BarSurface) resizeLocked() {
	if !b.configured || b.logicalW <= 0 || b.logicalH <= 0 {
		return
	}
	width := b.logicalW * b.Scale
	height := b.logicalH * b.Scale
	if width != b.Width || height != b.Height || b.bufA == nil {
		b.Width, b.Height = width, height
		if err := b.allocateBuffersLocked(); err != nil {
			fmt.Fprintf(os.Stderr, "obar: allocate buffers: %v\n", err)
			return
		}
	}
	b.dirty = true
	b.paintLocked()
}

func (b *BarSurface) allocateBuffersLocked() error {
	if b.bufA != nil {
		b.bufA.onRelease = nil
		b.bufA.Destroy()
		b.bufA = nil
	}
	if b.bufB != nil {
		b.bufB.onRelease = nil
		b.bufB.Destroy()
		b.bufB = nil
	}
	a, err := NewShmBuffer(b.client, b.Width, b.Height)
	if err != nil {
		return fmt.Errorf("buffer A: %w", err)
	}
	a.onRelease = b.bufferReleased
	bb, err := NewShmBuffer(b.client, b.Width, b.Height)
	if err != nil {
		a.Destroy()
		return fmt.Errorf("buffer B: %w", err)
	}
	bb.onRelease = b.bufferReleased
	b.bufA, b.bufB = a, bb
	return nil
}

// bufferReleased runs under the wl lock when a buffer comes back. If a repaint
// was deferred because both buffers were busy (or a frame callback stalled on
// an occluded surface), this is the point where it can be serviced.
func (b *BarSurface) bufferReleased() {
	if !b.dirty {
		return
	}
	if b.frameCB != nil {
		_ = b.frameCB.Destroy()
		b.frameCB = nil
	}
	b.paint()
}

// Invalidate requests a repaint. Safe from any goroutine.
func (b *BarSurface) Invalidate() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.dirty = true
	b.paintLocked()
}

func (b *BarSurface) paintLocked() {
	if !b.configured || b.Draw == nil || b.frameCB != nil {
		return
	}
	b.paint()
}

func (b *BarSurface) paint() {
	if !b.configured || b.Draw == nil {
		return
	}
	buf := b.pickBuffer()
	if buf == nil {
		return
	}
	b.Draw(buf.Data, buf.Width, buf.Height, buf.Stride, b.Scale)

	if err := b.wlSurface.Attach(buf.Buffer, 0, 0); err != nil {
		fmt.Fprintf(os.Stderr, "obar: attach: %v\n", err)
		return
	}
	if err := b.wlSurface.DamageBuffer(0, 0, buf.Width, buf.Height); err != nil {
		fmt.Fprintf(os.Stderr, "obar: damage_buffer: %v\n", err)
		return
	}

	cb, err := b.wlSurface.Frame()
	if err == nil {
		b.frameCB = cb
		cb.SetDoneHandler(func(client.CallbackDoneEvent) {
			b.client.WlLock()
			defer b.client.WlUnlock()
			_ = cb.Destroy()
			b.frameCB = nil
			if b.dirty {
				b.paint()
			}
		})
	}

	if err := b.wlSurface.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "obar: commit: %v\n", err)
		return
	}
	buf.MarkBusy()
	b.dirty = false
	if !b.presented {
		b.presented = true
		if b.OnFirstFrame != nil {
			b.OnFirstFrame()
		}
	}
}

func (b *BarSurface) pickBuffer() *ShmBuffer {
	if b.bufA != nil && b.bufA.Available() {
		return b.bufA
	}
	if b.bufB != nil && b.bufB.Available() {
		return b.bufB
	}
	return nil
}

// Destroy tears down the surface and its buffers. Safe from any goroutine.
func (b *BarSurface) Destroy() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.configured = false
	if b.frameCB != nil {
		_ = b.frameCB.Destroy()
		b.frameCB = nil
	}
	if b.layerSurf != nil {
		_ = b.layerSurf.Destroy()
		b.layerSurf = nil
	}
	if b.wlSurface != nil {
		_ = b.wlSurface.Destroy()
		b.wlSurface = nil
	}
	if b.bufA != nil {
		b.bufA.onRelease = nil
		b.bufA.Destroy()
		b.bufA = nil
	}
	if b.bufB != nil {
		b.bufB.onRelease = nil
		b.bufB.Destroy()
		b.bufB = nil
	}
}
