package wl

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

import (
	"fmt"
	"os"
	"slices"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/backgroundeffect"
	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
)

// Anchor bits, mirroring zwlr_layer_surface_v1.anchor.
const (
	AnchorTop    = 1
	AnchorBottom = 2
	AnchorLeft   = 4
	AnchorRight  = 8
)

// Layer constants from zwlr_layer_shell_v1.layer.
const (
	LayerBackground = 0
	LayerBottom     = 1
	LayerTop        = 2
	LayerOverlay    = 3
)

// Keyboard interactivity constants from zwlr_layer_surface_v1.
const (
	KeyboardNone      = 0
	KeyboardExclusive = 1
	KeyboardOnDemand  = 2
)

// SurfaceOptions describes one layer-shell surface.
type SurfaceOptions struct {
	Output        *Output
	Namespace     string
	Anchor        uint32
	Width         int32 // logical; 0 with both horizontal anchors means stretch
	Height        int32 // logical; 0 with both vertical anchors means stretch
	MarginTop     int32
	MarginRight   int32
	MarginBottom  int32
	MarginLeft    int32
	ExclusiveZone int32
	Layer         uint32
	Keyboard      uint32
	Scale         int32
	SingleBuffer  bool
	// InputExcludeTop and InputExcludeBottom carve strips that many logical
	// pixels tall off the surface's input region. The menu catcher uses them so
	// the bar underneath still receives clicks.
	InputExcludeTop    int32
	InputExcludeBottom int32
	// InputNone keeps the whole input region empty. The drag preview uses it so
	// the overlay never takes the pointer away from the dragged bar.
	InputNone bool
}

// LayerSurface is a generic wl_shm layer-shell surface. The bar, popup and
// click catcher all use it.
type LayerSurface struct {
	client    *Client
	wlSurface *client.Surface
	layerSurf *layershell.LayerSurface
	output    *Output

	Width  int32
	Height int32
	Scale  int32

	// Draw fills the physical buffer. scale is the output scale, so geometry can
	// be expressed in logical pixels.
	Draw func(pixels []byte, width, height, stride int32, scale int32)

	// OnFirstFrame fires once, after this surface's first successful commit.
	OnFirstFrame func()
	// OnConfigure reports the resolved logical size outside the Wayland lock.
	OnConfigure func(width, height int32)
	// OnFrame fires after each committed frame callback, outside the Wayland
	// lock. An animated menu uses it to advance one step per compositor frame.
	OnFrame func()

	// BlurRegion, when set, returns the rectangles to blur behind this commit
	// in physical pixels, before clipping to the surface. It is evaluated on
	// every paint so the effect can follow an animated card, and returning no
	// rectangles sends an empty region, not a NULL one, which keeps the
	// compositor from falling back to the full-geometry layer rule.
	BlurRegion func(width, height, scale int32) []InputRect

	// InputRegion, when set, returns the pointer hit rectangles for this commit
	// in physical pixels. It mirrors BlurRegion: physical rectangles become
	// outward-rounded logical ones, clipping never eats visible edge pixels, and
	// an empty result sends an explicit empty wl_region (click-through) rather
	// than falling back to the full surface.
	InputRegion func(width, height, scale int32) []InputRect

	// lastBlurRects remembers the last logical region committed to blurEffect
	// so ordinary repaints with unchanged geometry skip creating and destroying
	// a wl_region on every frame.
	lastBlurRects []InputRect
	lastBlurGen   uint64
	blurApplied   bool
	blurEffect    *backgroundeffect.ExtBackgroundEffectSurfaceV1

	// lastInputRects caches the last logical input region sent by the
	// InputRegion callback so unchanged animation frames cause zero Wayland
	// region traffic.
	lastInputRects []InputRect
	inputApplied   bool

	bufA, bufB *ShmBuffer
	single     bool

	inputExcludeTop    int32
	inputExcludeBottom int32
	inputNone          bool

	// paused stops buffer commits. A bar drag pauses its bar so no repaint can
	// make the compositor re-pick the pointer target mid-drag.
	paused bool

	requestedWidth  int32
	requestedHeight int32
	logicalW        int32
	logicalH        int32

	// The compositor discards a layer surface's double-buffered state when it
	// is unmapped, so Show has to re-send all of it.
	layer         uint32
	anchor        uint32
	exclusiveZone int32
	// committedExclusiveZone is the zone last sent to the compositor. It is
	// -1 while the surface is hidden so an unmapped bar reserves no space, and
	// goes back to exclusiveZone when Show maps it again.
	committedExclusiveZone int32
	// inputRects is the caller's explicit input region in logical pixels. It
	// is kept so a compositor configure, which resets the region to the whole
	// surface in setInputLocked, reapplies the caller's rectangles.
	inputRects   []InputRect
	keyboard     uint32
	marginTop    int32
	marginRight  int32
	marginBottom int32
	marginLeft   int32

	configured bool
	presented  bool
	hidden     bool
	dirty      bool
	frameCB    *client.Callback
	// OnClosed, when set, runs when the compositor closes the layer surface
	// independently of output hot-unplug.
	OnClosed func()

	// painted is true once a buffer has been committed since the last unmap;
	// unmapping a painted surface makes the compositor reset the role, so the
	// next map needs a fresh configure. needsConfigure tracks that.
	painted        bool
	needsConfigure bool
	layerParked    bool
	// unmapGen increments on every unmap commit (attach nil + commit on a
	// painted surface) and is paired with a wl_display.sync barrier that
	// advances ackedUnmapGen once the compositor has processed the unmap.
	// Any configure event arriving before that barrier was queued prior to
	// the unmap, so its serial was wiped by wlroots on role reset and must
	// not be acknowledged.
	unmapGen      uint64
	ackedUnmapGen uint64
}

func NewLayerSurface(c *Client, opts SurfaceOptions) (*LayerSurface, error) {
	scale := opts.Scale
	if scale < 1 {
		scale = 1
	}

	c.WlLock()
	defer c.WlUnlock()

	if opts.Output != nil && opts.Output.removed {
		return nil, fmt.Errorf("get_layer_surface: output %q already removed", opts.Output.Snapshot().DisplayName)
	}

	wl, err := c.Globals.Compositor.CreateSurface()
	if err != nil {
		return nil, fmt.Errorf("create_surface: %w", err)
	}

	layer := layershell.NewLayerSurface(c.ctx)
	var outputProxy client.Proxy
	if opts.Output != nil {
		outputProxy = opts.Output.WL
	}
	if err := getLayerSurface(c.ctx, c.Globals.LayerShell, layer, wl, outputProxy, opts.Layer, opts.Namespace); err != nil {
		_ = wl.Destroy()
		return nil, fmt.Errorf("get_layer_surface: %w", err)
	}

	// A surface starts mapped, so the zone it sends is the requested one.
	b := &LayerSurface{
		client:                 c,
		wlSurface:              wl,
		layerSurf:              layer,
		output:                 opts.Output,
		Scale:                  scale,
		requestedWidth:         opts.Width,
		requestedHeight:        opts.Height,
		logicalW:               opts.Width,
		logicalH:               opts.Height,
		layer:                  opts.Layer,
		anchor:                 opts.Anchor,
		exclusiveZone:          opts.ExclusiveZone,
		committedExclusiveZone: opts.ExclusiveZone,
		keyboard:               opts.Keyboard,
		marginTop:              opts.MarginTop,
		marginRight:            opts.MarginRight,
		marginBottom:           opts.MarginBottom,
		marginLeft:             opts.MarginLeft,
		single:                 opts.SingleBuffer,
		inputExcludeTop:        opts.InputExcludeTop,
		inputExcludeBottom:     opts.InputExcludeBottom,
		inputNone:              opts.InputNone,
	}

	if err := wl.SetBufferScale(scale); err != nil {
		return nil, fmt.Errorf("set_buffer_scale: %w", err)
	}
	if err := layer.SetAnchor(opts.Anchor); err != nil {
		return nil, err
	}
	if err := layer.SetSize(uint32(opts.Width), uint32(opts.Height)); err != nil {
		return nil, err
	}
	if err := layer.SetExclusiveZone(opts.ExclusiveZone); err != nil {
		return nil, err
	}
	if err := layer.SetKeyboardInteractivity(opts.Keyboard); err != nil {
		return nil, err
	}
	if opts.MarginTop != 0 || opts.MarginRight != 0 || opts.MarginBottom != 0 || opts.MarginLeft != 0 {
		if err := layer.SetMargin(opts.MarginTop, opts.MarginRight, opts.MarginBottom, opts.MarginLeft); err != nil {
			return nil, err
		}
	}

	layer.SetConfigureHandler(func(e layershell.LayerSurfaceConfigureEvent) {
		c.WlLock()
		if b.hidden || b.ackedUnmapGen < b.unmapGen {
			c.WlUnlock()
			return
		}
		_ = layer.AckConfigure(e.Serial)

		w, h := int32(e.Width), int32(e.Height)
		if w == 0 {
			w = b.requestedWidth
			if w == 0 {
				w = b.outputWidthLocked()
			}
		}
		if h == 0 {
			h = b.requestedHeight
			if h == 0 {
				h = b.outputHeightLocked()
			}
		}
		b.logicalW, b.logicalH = w, h
		b.configured = true
		b.needsConfigure = false
		b.setInputLocked(true)
		b.resizeLocked()
		onConfigure := b.OnConfigure
		c.WlUnlock()
		if onConfigure != nil {
			onConfigure(w, h)
		}
	})
	layer.SetClosedHandler(func(layershell.LayerSurfaceClosedEvent) {
		c.WlLock()
		b.configured = false
		onClosed := b.OnClosed
		c.WlUnlock()
		if onClosed != nil {
			onClosed()
		}
	})

	return b, nil
}

func (b *LayerSurface) outputWidthLocked() int32 {
	if b.output != nil {
		if info := b.output.Snapshot(); info.Width > 0 {
			return info.Width / b.Scale
		}
	}
	return b.logicalW
}

func (b *LayerSurface) outputHeightLocked() int32 {
	if b.output != nil {
		if info := b.output.Snapshot(); info.Height > 0 {
			return info.Height / b.Scale
		}
	}
	return b.logicalH
}

// Realize commits the initial state so the compositor sends the first
// configure. Call it after Draw and OnFirstFrame are set.
func (b *LayerSurface) Realize() error {
	b.client.WlLock()
	defer b.client.WlUnlock()
	return b.wlSurface.Commit()
}

func (b *LayerSurface) resizeLocked() {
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

// releaseBufferLocked forgets a buffer and frees it now when the compositor no
// longer holds it. A busy buffer is marked so its own release handler frees it;
// destroying it here could unmap memory the compositor is still reading.
func (b *LayerSurface) releaseBufferLocked(buf *ShmBuffer) {
	if buf == nil {
		return
	}
	if b.bufA == buf {
		b.bufA = nil
	}
	if b.bufB == buf {
		b.bufB = nil
	}
	if buf.Available() {
		buf.onRelease = nil
		buf.Destroy()
		return
	}
	buf.destroyWhenFree = true
}

func (b *LayerSurface) allocateBuffersLocked() error {
	b.releaseBufferLocked(b.bufA)
	b.releaseBufferLocked(b.bufB)
	a, err := NewShmBuffer(b.client, b.Width, b.Height)
	if err != nil {
		return fmt.Errorf("buffer A: %w", err)
	}
	a.onRelease = b.bufferReleased
	b.bufA = a
	if b.single {
		return nil
	}
	bb, err := NewShmBuffer(b.client, b.Width, b.Height)
	if err != nil {
		a.Destroy()
		b.bufA = nil
		return fmt.Errorf("buffer B: %w", err)
	}
	bb.onRelease = b.bufferReleased
	b.bufB = bb
	return nil
}

// bufferReleased runs under the wl lock when a specific buffer comes back. Only
// that buffer may be freed: the other one can still be in the compositor's
// hands. If a repaint was deferred because both buffers were busy (or a frame
// callback stalled on an occluded surface), this is also the point where it can
// be serviced.
func (b *LayerSurface) bufferReleased(buf *ShmBuffer) {
	if buf.destroyWhenFree || b.hidden {
		if b.bufA == buf {
			b.bufA = nil
		}
		if b.bufB == buf {
			b.bufB = nil
		}
		buf.onRelease = nil
		buf.Destroy()
		return
	}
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
func (b *LayerSurface) Invalidate() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.dirty = true
	b.paintLocked()
}

func (b *LayerSurface) paintLocked() {
	if b.paused || b.hidden || !b.configured || b.Draw == nil || b.frameCB != nil {
		return
	}
	b.paint()
}

func (b *LayerSurface) paint() {
	if b.paused || b.hidden || !b.configured || b.Draw == nil {
		return
	}
	buf := b.pickBuffer()
	if buf == nil {
		return
	}
	b.Draw(buf.Data, buf.Width, buf.Height, buf.Stride, b.Scale)

	b.applyBlurLocked(buf.Width, buf.Height)
	if b.InputRegion != nil && b.inputRegionEnabled() {
		b.applyInputRegionLocked(buf.Width, buf.Height)
	}

	if err := b.wlSurface.Attach(buf.Buffer, 0, 0); err != nil {
		fmt.Fprintf(os.Stderr, "obar: attach: %v\n", err)
		return
	}
	if b.client.Globals.CompositorVersion == 0 || b.client.Globals.CompositorVersion >= 4 {
		if err := b.wlSurface.DamageBuffer(0, 0, buf.Width, buf.Height); err != nil {
			fmt.Fprintf(os.Stderr, "obar: damage_buffer: %v\n", err)
			return
		}
	} else {
		if err := b.wlSurface.Damage(0, 0, b.logicalW, b.logicalH); err != nil {
			fmt.Fprintf(os.Stderr, "obar: damage: %v\n", err)
			return
		}
	}

	cb, err := b.wlSurface.Frame()
	if err == nil {
		b.frameCB = cb
		cb.SetDoneHandler(func(client.CallbackDoneEvent) {
			b.client.WlLock()
			_ = cb.Destroy()
			b.frameCB = nil
			if b.dirty {
				b.paint()
			}
			b.client.WlUnlock()
			if b.OnFrame != nil {
				b.OnFrame()
			}
		})
	}

	if err := b.wlSurface.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "obar: commit: %v\n", err)
		return
	}
	buf.MarkBusy()
	b.dirty = false
	b.painted = true
	if !b.presented {
		b.presented = true
		if b.OnFirstFrame != nil {
			b.OnFirstFrame()
		}
	}
}

func (b *LayerSurface) pickBuffer() *ShmBuffer {
	if b.bufA != nil && b.bufA.Available() {
		return b.bufA
	}
	if b.bufB != nil && b.bufB.Available() {
		return b.bufB
	}
	return nil
}

// Surface exposes the underlying wl_surface for pointer/keyboard routing.
func (b *LayerSurface) Surface() *client.Surface { return b.wlSurface }

// SetMargin updates the layer-shell margins. The next commit applies them.
func (b *LayerSurface) SetMargin(top, right, bottom, left int32) error {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.marginTop, b.marginRight, b.marginBottom, b.marginLeft = top, right, bottom, left
	return b.layerSurf.SetMargin(top, right, bottom, left)
}

// SetSize changes the requested logical size. The next commit applies it and
// the compositor answers with a new configure and a buffer reallocation. The
// menu uses it when an open card's row count or page size changes.
//
// The buffers are reallocated here, before the commit that carries the size
// request: a commit with an old-size buffer would make the compositor show that
// buffer anchored inside the new surface for one round trip, which reads as a
// ghost card or a strip at the anchored edge.
func (b *LayerSurface) SetSize(width, height int32) error {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if b.layerSurf == nil {
		return fmt.Errorf("layer surface destroyed")
	}
	b.requestedWidth, b.requestedHeight = width, height
	if err := b.layerSurf.SetSize(uint32(width), uint32(height)); err != nil {
		return err
	}
	if !b.hidden && b.configured && b.Draw != nil && width > 0 && height > 0 {
		pixelWidth, pixelHeight := width*b.Scale, height*b.Scale
		if pixelWidth != b.Width || pixelHeight != b.Height || b.bufA == nil {
			b.Width, b.Height = pixelWidth, pixelHeight
			if err := b.allocateBuffersLocked(); err != nil {
				return err
			}
			b.dirty = true
		}
	}
	return nil
}

// SetInputRect restricts the surface's input region to one logical rectangle.
// A menu card drawn smaller than its surface uses it so a click outside the
// card reaches the click catcher and closes the card instead of being swallowed
// by a transparent strip.
func (b *LayerSurface) SetInputRect(x, y, width, height int32) {
	b.SetInputRects([]InputRect{{X: x, Y: y, Width: width, Height: height}})
}

// InputRect is one logical rectangle in a layer surface's input region.
type InputRect struct {
	X, Y, Width, Height int32
}

// SetInputRects restricts the input region to the union of the given logical
// rectangles. The notification strip uses it so only the toasts take the
// pointer and the 12 px travel band and the gaps stay click-through. The region
// is double-buffered by Wayland, so the caller's next Show or paint commit
// applies it.
func (b *LayerSurface) SetInputRects(rects []InputRect) {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.inputRects = append(b.inputRects[:0], rects...)
	if b.layerSurf == nil || b.hidden {
		return
	}
	b.setInputLocked(true)
}

// applyBlurLocked sends the blur region that belongs to the commit being
// prepared and reports whether a blur object exists to carry it. It runs under
// the Wayland lock, after Draw, so an animated surface can derive its region
// from the same frame it just painted. With no manager, no blur capability bit
// or no region callback, it does nothing.
func (b *LayerSurface) applyBlurLocked(width, height int32) bool {
	if !b.client.SupportsBlur() || b.wlSurface == nil || b.BlurRegion == nil {
		b.blurApplied = false
		b.lastBlurRects = b.lastBlurRects[:0]
		return false
	}
	gen := b.client.bgEffectGen.Load()
	manager := b.client.Globals.BackgroundEffect
	rects := logicalBlurRects(b.BlurRegion(width, height, b.Scale), width, height, b.Scale)
	if b.blurEffect != nil && b.blurApplied && b.lastBlurGen == gen && slices.Equal(rects, b.lastBlurRects) {
		return true
	}
	if b.blurEffect == nil {
		effect, err := manager.GetBackgroundEffect(b.wlSurface)
		if err != nil {
			fmt.Fprintf(os.Stderr, "obar: get_background_effect: %v\n", err)
			b.BlurRegion = nil
			b.blurApplied = false
			b.lastBlurRects = nil
			return false
		}
		b.blurEffect = effect
	}
	region, err := b.client.Globals.Compositor.CreateRegion()
	if err != nil {
		return false
	}
	defer region.Destroy()
	for _, rect := range rects {
		if rect.Width > 0 && rect.Height > 0 {
			_ = region.Add(rect.X, rect.Y, rect.Width, rect.Height)
		}
	}
	if err := b.blurEffect.SetBlurRegion(region); err != nil {
		b.blurApplied = false
		return false
	}
	b.lastBlurRects = append(b.lastBlurRects[:0], rects...)
	b.lastBlurGen = gen
	b.blurApplied = true
	return true
}

// clearBlurLocked replaces the pending blur region with an empty one. It is not
// the same as NULL: the compositor then applies no effect instead of restoring
// the layer-rule blur over the whole surface.
func (b *LayerSurface) clearBlurLocked() {
	b.blurApplied = false
	b.lastBlurRects = b.lastBlurRects[:0]
	if b.blurEffect == nil || !b.client.SupportsBlur() {
		return
	}
	region, err := b.client.Globals.Compositor.CreateRegion()
	if err != nil {
		return
	}
	defer region.Destroy()
	_ = b.blurEffect.SetBlurRegion(region)
}

// applyInputRegionLocked sends the input region that belongs to the commit
// being prepared. It runs under the Wayland lock, after Draw, and converts the
// callback's physical rectangles outward to logical coordinates so a pointer
// hit never clips inside the painted pill. Identical consecutive regions skip
// wl_region creation; an empty region is still sent explicitly as empty so the
// surface stays click-through rather than restoring full-surface input.
func (b *LayerSurface) applyInputRegionLocked(width, height int32) bool {
	if b.client == nil || b.client.Globals.Compositor == nil || b.wlSurface == nil || b.InputRegion == nil || !b.inputRegionEnabled() {
		return false
	}
	rects := logicalInputRects(b.InputRegion(width, height, b.Scale), width, height, b.Scale)
	if b.inputApplied && slices.Equal(rects, b.lastInputRects) {
		return true
	}
	region, err := b.client.Globals.Compositor.CreateRegion()
	if err != nil {
		return false
	}
	defer region.Destroy()
	for _, rect := range rects {
		if rect.Width > 0 && rect.Height > 0 {
			_ = region.Add(rect.X, rect.Y, rect.Width, rect.Height)
		}
	}
	if err := b.wlSurface.SetInputRegion(region); err != nil {
		return false
	}
	b.lastInputRects = append(b.lastInputRects[:0], rects...)
	b.inputApplied = true
	return true
}

// logicalInputRects clips physical rectangles to the surface and converts them
// outward to surface-local logical coordinates, then clips the logical result
// to the surface bounds. The result is non-nil even when nothing survives, so
// the caller sends an empty region instead of a full-surface fallback.
func logicalInputRects(rects []InputRect, width, height, scale int32) []InputRect {
	if scale < 1 {
		scale = 1
	}
	out := make([]InputRect, 0, len(rects))
	for _, rect := range rects {
		x0 := max(int64(rect.X), 0)
		y0 := max(int64(rect.Y), 0)
		x1 := min(int64(rect.X)+int64(rect.Width), int64(width))
		y1 := min(int64(rect.Y)+int64(rect.Height), int64(height))
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		logical, ok := OutwardLogicalRect(int32(x0), int32(y0), int32(x1-x0), int32(y1-y0), scale)
		if !ok {
			continue
		}
		out = append(out, logical)
	}
	logicalWidth := int32(ceilDivInt64(int64(width), int64(scale)))
	logicalHeight := int32(ceilDivInt64(int64(height), int64(scale)))
	return ClipInputRects(out, 0, 0, logicalWidth, logicalHeight)
}

// logicalBlurRects clips physical rectangles to the surface and converts them
// inward to surface-local logical coordinates, so fractional HiDPI edges never
// spill blur into transparent pixels. The result is non-nil even when nothing
// survives, so the caller sends an empty region rather than skipping the request.
func logicalBlurRects(rects []InputRect, width, height, scale int32) []InputRect {
	if scale < 1 {
		scale = 1
	}
	out := make([]InputRect, 0, len(rects))
	for _, rect := range rects {
		x0 := max(int64(rect.X), 0)
		y0 := max(int64(rect.Y), 0)
		x1 := min(int64(rect.X)+int64(rect.Width), int64(width))
		y1 := min(int64(rect.Y)+int64(rect.Height), int64(height))
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		logical, ok := InwardLogicalRect(int32(x0), int32(y0), int32(x1-x0), int32(y1-y0), scale)
		if !ok {
			continue
		}
		out = append(out, logical)
	}
	return out
}

// Pause stops buffer commits until Resume. Invalidate still marks the surface
// dirty, so the last frame is refreshed once painting resumes.
func (b *LayerSurface) Pause() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.paused = true
}

// Resume allows painting again and repaints immediately, which also catches up
// any Invalidate that arrived while the surface was paused.
func (b *LayerSurface) Resume() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.paused = false
	b.paintLocked()
}

// Reanchor changes the layer-shell anchor, commits that state once and paints
// the unchanged size at the new edge. The compositor only sends a configure for
// a size change, so the surface must not wait for one before painting again.
func (b *LayerSurface) Reanchor(anchor uint32) {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if b.layerSurf == nil || b.wlSurface == nil {
		return
	}
	b.anchor = anchor
	_ = b.layerSurf.SetAnchor(anchor)
	_ = b.wlSurface.Commit()
	b.paused = false
	b.paintLocked()
}

// SetKeyboardInteractivity changes the layer-surface keyboard mode and commits
// that state when mapped. When hidden, the requested mode is stored for the
// next Show remap without issuing an extra commit.
func (b *LayerSurface) SetKeyboardInteractivity(mode uint32) {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if b.layerSurf == nil || b.wlSurface == nil || b.keyboard == mode {
		return
	}
	b.keyboard = mode
	if b.hidden {
		return
	}
	_ = b.layerSurf.SetKeyboardInteractivity(mode)
	_ = b.wlSurface.Commit()
}

// SupportsSetLayer reports whether the bound wlr-layer-shell global supports
// changing a surface's layer after creation (protocol version >= 2).
func (c *Client) SupportsSetLayer() bool {
	if c == nil {
		return false
	}
	return c.Globals.LayerShellVersion >= 2
}

// SupportsKeyboardOnDemand reports whether the bound layer-shell protocol has
// the on-demand keyboard interactivity mode introduced in version 4.
func (c *Client) SupportsKeyboardOnDemand() bool {
	return c != nil && c.Globals.LayerShellVersion >= 4
}

// SetLayer changes the layer-surface stacking layer and commits that state
// when wlr-layer-shell v2+ is available. When hidden, the requested layer is
// stored for the next Show remap without disturbing the parked state.
func (b *LayerSurface) SetLayer(layer uint32) error {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if b.layerSurf == nil || b.wlSurface == nil || b.layer == layer {
		return nil
	}
	if b.client.Globals.LayerShellVersion < 2 {
		return nil
	}
	if b.hidden {
		b.layer = layer
		return nil
	}
	if err := b.layerSurf.SetLayer(layer); err != nil {
		return err
	}
	if err := b.wlSurface.Commit(); err != nil {
		return err
	}
	b.layer = layer
	return nil
}

// Show maps the surface again after Hide.
//
// Unmapping a painted layer surface discards its role state: the compositor
// forgets the anchor, margins, exclusive zone, keyboard mode and layer, and
// refuses a buffer until it has sent and seen acknowledged a fresh initial
// configure. Show re-sends the whole state and waits for that configure, which
// is also what makes the surface return to its original anchor instead of the
// compositor's default centre. A surface hidden before its first paint kept
// its configure, so it repaints directly.
//
// Each commit is already on the wire: go-wayland's WriteMsgUnix writes every
// request straight to the socket, so a remap or repaint needs no extra flush
// before the compositor can process it.
func (b *LayerSurface) Show() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if !b.hidden {
		// First map: Realize's commit already carried the full state and is
		// waiting for the configure; a configured surface only needs a repaint.
		b.dirty = true
		b.paintLocked()
		return
	}
	b.hidden = false
	b.dirty = true
	b.setInputLocked(true)
	if b.needsConfigure || !b.configured {
		// No configure is known for this map, so re-send the layer state and
		// wait for the compositor's configure before attaching a buffer.
		b.layerParked = false
		b.resendLayerStateLocked()
		_ = b.wlSurface.Commit()
		return
	}
	// The compositor already answered this map with a configure while the
	// surface was hidden. Its size is still valid, so restore the layer state
	// and attach the buffer in the same commit. Waiting for another configure
	// here is what left the bar mapped, reserving its zone but blank: niri
	// does not re-send one for state it already arranged.
	if b.layerParked {
		b.layerParked = false
		b.resendLayerStateLocked()
	} else {
		b.setExclusiveZoneLocked(b.exclusiveZone)
	}
	b.resizeLocked()
}

// committedExclusiveZoneFor maps a surface's requested zone to what it commits.
// A hidden surface commits -1 so it neither reserves space nor shifts against
// other exclusive zones while unmapped.
func committedExclusiveZoneFor(requested int32, visible bool) int32 {
	if visible {
		return requested
	}
	return -1
}

// setExclusiveZoneLocked records and sends one exclusive zone. The commit that
// applies it is the caller's.
func (b *LayerSurface) setExclusiveZoneLocked(zone int32) {
	b.committedExclusiveZone = zone
	if b.layerSurf != nil {
		_ = b.layerSurf.SetExclusiveZone(zone)
	}
}

// resendLayerStateLocked restores the double-buffered layer-shell state the
// compositor discarded when the surface was unmapped. The layer itself is
// resent too: some compositors keep the default (Background) layer after the
// reset, which would put the popup below the wallpaper.
func (b *LayerSurface) resendLayerStateLocked() {
	if b.client.Globals.LayerShellVersion >= 2 {
		b.layerSurf.SetLayer(b.layer)
	}
	b.layerSurf.SetAnchor(b.anchor)
	b.layerSurf.SetSize(uint32(b.requestedWidth), uint32(b.requestedHeight))
	b.setExclusiveZoneLocked(b.exclusiveZone)
	b.layerSurf.SetKeyboardInteractivity(b.keyboard)
	b.layerSurf.SetMargin(b.marginTop, b.marginRight, b.marginBottom, b.marginLeft)
}

// Hide unmaps the surface without destroying its Wayland proxies. Destroying a
// surface while queued pointer enter/leave events still reference it makes
// go-wayland panic, and a menu is reopened often; hiding is both safer and
// cheaper.
func (b *LayerSurface) Hide() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	if b.hidden || b.layerSurf == nil || b.wlSurface == nil {
		return
	}
	b.hidden = true
	b.dirty = false
	wasPainted := b.painted
	// Only a surface that actually had a buffer can trigger the compositor's
	// role reset on unmap. A surface hidden before its first paint keeps its
	// configure and can repaint directly next time.
	if b.painted {
		b.needsConfigure = true
		b.painted = false
		// The compositor discards the old configure with the role, so no
		// buffer may be attached until the fresh configure is acknowledged.
		// A snapshot that arrives between Show and that configure must find
		// the surface unconfigured and skip painting.
		b.configured = false
	}
	// Park an unmapped surface on the background layer so it is not arranged
	// with visible layers; Show moves it back before the remap commit.
	if b.client.Globals.LayerShellVersion >= 2 {
		_ = b.layerSurf.SetLayer(LayerBackground)
		b.layerParked = true
	}
	if b.keyboard != KeyboardNone {
		_ = b.layerSurf.SetKeyboardInteractivity(KeyboardNone)
	}
	if b.frameCB != nil {
		_ = b.frameCB.Destroy()
		b.frameCB = nil
	}
	b.setInputLocked(false)
	// A hidden surface must reserve nothing. The compositor keeps arranging a
	// layer surface it can no longer map, so leaving the bar's 28 px zone in
	// place left a gap at the edge while the bar was invisible.
	b.setExclusiveZoneLocked(committedExclusiveZoneFor(b.exclusiveZone, false))
	// The hidden commit clears the effect region: a close that stalled on a
	// missing frame callback must not leave the layer rule frosting the whole
	// surface rectangle.
	b.clearBlurLocked()
	b.inputApplied = false
	b.lastInputRects = nil
	_ = b.wlSurface.Attach(nil, 0, 0)
	_ = b.wlSurface.Commit()
	if wasPainted && b.client != nil && b.client.display != nil {
		b.unmapGen++
		gen := b.unmapGen
		if cb, err := b.client.display.Sync(); err == nil {
			cb.SetDoneHandler(func(client.CallbackDoneEvent) {
				b.client.WlLock()
				_ = cb.Destroy()
				if gen > b.ackedUnmapGen {
					b.ackedUnmapGen = gen
				}
				b.client.WlUnlock()
			})
		} else {
			b.ackedUnmapGen = gen
		}
	}
	// Buffers that the compositor has already released can go now; busy ones
	// are destroyed from their own release handler.
	b.releaseBufferLocked(b.bufA)
	b.releaseBufferLocked(b.bufB)
}

// inputRegionEnabled reports whether the surface may take pointer input. A
// hidden surface is unmapped and gets an empty region, and InputNone always
// keeps it empty.
func (b *LayerSurface) inputRegionEnabled() bool {
	return !b.hidden && !b.inputNone
}

func (b *LayerSurface) setInputLocked(enabled bool) {
	// This explicit write replaces any region the InputRegion callback last
	// sent, so the next paint must apply the callback's region again.
	b.inputApplied = false
	b.lastInputRects = b.lastInputRects[:0]
	region, err := b.client.Globals.Compositor.CreateRegion()
	if err != nil {
		return
	}
	defer region.Destroy()
	if enabled && b.inputRegionEnabled() {
		// Use the requested size as well as the last configure: a click that
		// arrives before the resize configure must still land on the card
		// instead of falling through to the click catcher.
		width, height := b.logicalW, b.logicalH
		if b.requestedWidth > width {
			width = b.requestedWidth
		}
		if b.requestedHeight > height {
			height = b.requestedHeight
		}
		if len(b.inputRects) > 0 {
			for _, rect := range b.inputRects {
				if rect.Width > 0 && rect.Height > 0 {
					_ = region.Add(rect.X, rect.Y, rect.Width, rect.Height)
				}
			}
		} else {
			_ = region.Add(0, 0, width, height)
			if b.inputExcludeTop > 0 && height > b.inputExcludeTop {
				_ = region.Subtract(0, 0, width, b.inputExcludeTop)
			}
			if b.inputExcludeBottom > 0 && height > b.inputExcludeBottom {
				_ = region.Subtract(0, height-b.inputExcludeBottom, width, b.inputExcludeBottom)
			}
		}
	}
	_ = b.wlSurface.SetInputRegion(region)
}

// Destroy tears down the surface and the buffers the compositor has released.
// A buffer it still holds is left to the release handler: destroying it here
// would unmap memory the compositor may still read.
func (b *LayerSurface) Destroy() {
	b.client.WlLock()
	defer b.client.WlUnlock()
	b.configured = false
	b.hidden = true
	if b.frameCB != nil {
		_ = b.frameCB.Destroy()
		b.frameCB = nil
	}
	if b.layerSurf != nil {
		_ = b.layerSurf.Destroy()
		b.layerSurf = nil
	}
	if b.blurEffect != nil {
		_ = b.blurEffect.Destroy()
		b.blurEffect = nil
	}
	b.blurApplied = false
	b.lastBlurRects = nil
	b.inputApplied = false
	b.lastInputRects = nil
	if b.wlSurface != nil {
		_ = b.wlSurface.Destroy()
		b.wlSurface = nil
	}
	b.releaseBufferLocked(b.bufA)
	b.releaseBufferLocked(b.bufB)
}
