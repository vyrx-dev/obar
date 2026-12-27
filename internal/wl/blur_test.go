package wl

import (
	"encoding/binary"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/backgroundeffect"
)

// TestLogicalBlurRectsClipsToTheSurface: a rect that runs past the surface is
// trimmed, and the physical coordinates become logical ones at the surface
// scale, so the compositor never receives a region outside the surface.
func TestLogicalBlurRectsClipsToTheSurface(t *testing.T) {
	got := logicalBlurRects([]InputRect{{X: 10, Y: -20, Width: 300, Height: 100}}, 200, 100, 2)
	if len(got) != 1 {
		t.Fatalf("rects = %v, want one clipped rect", got)
	}
	want := InputRect{X: 5, Y: 0, Width: 95, Height: 40}
	if got[0] != want {
		t.Fatalf("rect = %+v, want %+v", got[0], want)
	}
}

// TestLogicalBlurRectsKeepsAnEmptyRegion: a card that has slid fully out of its
// surface produces an empty, non-nil region, which the surface sends as an
// empty wl_region instead of a NULL one.
func TestLogicalBlurRectsKeepsAnEmptyRegion(t *testing.T) {
	for name, rects := range map[string][]InputRect{
		"none":       nil,
		"off-screen": {{X: -40, Y: 0, Width: 20, Height: 20}},
	} {
		got := logicalBlurRects(rects, 200, 100, 1)
		if got == nil {
			t.Fatalf("%s: rects = nil, want an empty non-nil region", name)
		}
		if len(got) != 0 {
			t.Fatalf("%s: rects = %v, want an empty region", name, got)
		}
	}
}

// TestApplyBlurWithoutTheProtocolIsANoOp pins the older-compositor fallback:
// with no ext_background_effect_manager_v1 global the callback is never even
// evaluated, so the layer-rule blur keeps working as before.
func TestApplyBlurWithoutTheProtocolIsANoOp(t *testing.T) {
	called := false
	surface := &LayerSurface{
		client: &Client{},
		BlurRegion: func(width, height, scale int32) []InputRect {
			called = true
			return []InputRect{{X: 0, Y: 0, Width: 10, Height: 10}}
		},
	}
	if surface.applyBlurLocked(10, 10) {
		t.Fatal("applyBlurLocked reported an effect without the protocol")
	}
	if called {
		t.Fatal("applyBlurLocked evaluated the region without the protocol")
	}
}

func TestSupportsBlurCapabilityGate(t *testing.T) {
	var nilClient *Client
	if nilClient.SupportsBlur() {
		t.Fatal("nil client reported blur support")
	}
	c := &Client{}
	if c.SupportsBlur() {
		t.Fatal("client without manager reported blur support")
	}
	c.bgEffectCaps.Store(uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	if c.SupportsBlur() {
		t.Fatal("client with blur bit but nil manager reported blur support")
	}
	c.Globals.BackgroundEffect = &backgroundeffect.ExtBackgroundEffectManagerV1{}
	c.bgEffectCaps.Store(0)
	if c.SupportsBlur() {
		t.Fatal("client with zero capability flags reported blur support")
	}
	c.bgEffectCaps.Store(2)
	if c.SupportsBlur() {
		t.Fatal("client with non-blur capability flags reported blur support")
	}
	c.bgEffectCaps.Store(uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	if !c.SupportsBlur() {
		t.Fatal("client with blur capability bit did not report blur support")
	}
	c.bgEffectCaps.Store(uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur) | 2)
	if !c.SupportsBlur() {
		t.Fatal("client with blur bit plus extra bits did not report blur support")
	}
}

type wireMsg struct {
	objectID uint32
	opcode   uint16
}

func drainSocket(t *testing.T, sock *testWaylandSocket) []byte {
	t.Helper()
	var out []byte
	buf := make([]byte, 4096)
	for {
		if err := sock.server.SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
			t.Fatalf("set read deadline: %v", err)
		}
		n, err := sock.server.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				break
			}
			t.Fatalf("unexpected socket read error: %v", err)
		}
	}
	if err := sock.server.SetReadDeadline(time.Time{}); err != nil {
		t.Fatalf("clear read deadline: %v", err)
	}
	return out
}

func parseWireMessages(t *testing.T, wire []byte) []wireMsg {
	t.Helper()
	var msgs []wireMsg
	for offset := 0; offset < len(wire); {
		if offset+8 > len(wire) {
			t.Fatalf("truncated Wayland header at offset %d (len %d)", offset, len(wire))
		}
		objectID := binary.LittleEndian.Uint32(wire[offset : offset+4])
		sizeOp := binary.LittleEndian.Uint32(wire[offset+4 : offset+8])
		size := int(sizeOp >> 16)
		opcode := uint16(sizeOp & 0xffff)
		if size < 8 || offset+size > len(wire) {
			t.Fatalf("invalid Wayland message size %d at offset %d (len %d)", size, offset, len(wire))
		}
		msgs = append(msgs, wireMsg{objectID: objectID, opcode: opcode})
		offset += size
	}
	return msgs
}

func countWireMsg(msgs []wireMsg, objectID uint32, opcode uint16) int {
	n := 0
	for _, msg := range msgs {
		if msg.objectID == objectID && msg.opcode == opcode {
			n++
		}
	}
	return n
}

func TestApplyBlurRequiresBlurCapability(t *testing.T) {
	sock := newTestWaylandSocket(t)
	manager := backgroundeffect.NewExtBackgroundEffectManagerV1(sock.ctx)
	c := &Client{
		ctx: sock.ctx,
		Globals: Globals{
			Compositor:       client.NewCompositor(sock.ctx),
			BackgroundEffect: manager,
		},
	}
	manager.SetCapabilitiesHandler(func(e backgroundeffect.ExtBackgroundEffectManagerV1CapabilitiesEvent) {
		c.setBackgroundEffectCaps(e.Flags)
	})
	calls := 0
	surface := &LayerSurface{
		client:    c,
		wlSurface: client.NewSurface(sock.ctx),
		Scale:     1,
		BlurRegion: func(width, height, scale int32) []InputRect {
			calls++
			return []InputRect{{X: 0, Y: 0, Width: width, Height: height}}
		},
	}

	// Manager bound, but compositor has not advertised the blur capability bit.
	if surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked succeeded without blur capability")
	}
	if calls != 0 || surface.blurEffect != nil || surface.blurApplied {
		t.Fatalf("unexpected blur state without capability: calls=%d effect=%v applied=%v", calls, surface.blurEffect != nil, surface.blurApplied)
	}
	if wire := drainSocket(t, sock); len(wire) != 0 {
		t.Fatalf("expected no Wayland requests without blur capability, got %d bytes", len(wire))
	}

	// Compositor advertises blur capability (bit 1).
	var flagsBuf [4]byte
	binary.LittleEndian.PutUint32(flagsBuf[:], uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	manager.Dispatch(0, -1, flagsBuf[:])
	if !c.SupportsBlur() {
		t.Fatal("SupportsBlur() = false after blur capability event")
	}
	if !surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked failed with blur capability enabled")
	}
	if calls != 1 || surface.blurEffect == nil || !surface.blurApplied {
		t.Fatalf("blur state after enable: calls=%d effect=%v applied=%v", calls, surface.blurEffect != nil, surface.blurApplied)
	}
	firstEffect := surface.blurEffect
	msgs := parseWireMessages(t, drainSocket(t, sock))
	if got := countWireMsg(msgs, manager.ID(), 1); got != 1 {
		t.Fatalf("get_background_effect count = %d, want 1 (msgs=%+v)", got, msgs)
	}
	if got := countWireMsg(msgs, firstEffect.ID(), 1); got != 1 {
		t.Fatalf("set_blur_region count = %d, want 1 (msgs=%+v)", got, msgs)
	}

	// Unchanged geometry with same capability generation skips region traffic.
	if !surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked failed on cached geometry")
	}
	if wire := drainSocket(t, sock); len(wire) != 0 {
		t.Fatalf("expected no Wayland requests for cached blur geometry, got %d bytes", len(wire))
	}

	// Rapid capability revoke + restore without an intervening paint forces
	// set_blur_region reapplication on the next paint while reusing firstEffect.
	binary.LittleEndian.PutUint32(flagsBuf[:], 0)
	manager.Dispatch(0, -1, flagsBuf[:])
	binary.LittleEndian.PutUint32(flagsBuf[:], uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	manager.Dispatch(0, -1, flagsBuf[:])
	if !surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked failed after rapid revoke+restore")
	}
	if surface.blurEffect != firstEffect {
		t.Fatal("blurEffect recreated after rapid revoke+restore")
	}
	msgs = parseWireMessages(t, drainSocket(t, sock))
	if got := countWireMsg(msgs, manager.ID(), 1); got != 0 {
		t.Fatalf("unexpected get_background_effect on rapid restore: %d", got)
	}
	if got := countWireMsg(msgs, firstEffect.ID(), 1); got != 1 {
		t.Fatalf("set_blur_region count after rapid revoke+restore = %d, want 1 (msgs=%+v)", got, msgs)
	}

	// Compositor revokes blur capability (flags = 0).
	binary.LittleEndian.PutUint32(flagsBuf[:], 0)
	manager.Dispatch(0, -1, flagsBuf[:])
	if c.SupportsBlur() {
		t.Fatal("SupportsBlur() = true after blur capability revoked")
	}
	if surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked returned true after blur capability revoked")
	}
	if surface.blurApplied || len(surface.lastBlurRects) != 0 {
		t.Fatalf("cached blur state not reset on capability loss: applied=%v rects=%v", surface.blurApplied, surface.lastBlurRects)
	}
	if surface.blurEffect != firstEffect {
		t.Fatal("existing blurEffect should stay attached to avoid duplicate get_background_effect")
	}
	surface.clearBlurLocked()
	if wire := drainSocket(t, sock); len(wire) != 0 {
		t.Fatalf("expected no Wayland requests while blur capability revoked, got %d bytes", len(wire))
	}

	// Compositor re-enables blur capability: existing blurEffect is reused and region re-applied.
	binary.LittleEndian.PutUint32(flagsBuf[:], uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	manager.Dispatch(0, -1, flagsBuf[:])
	if !surface.applyBlurLocked(100, 28) {
		t.Fatal("applyBlurLocked failed after blur capability restored")
	}
	if surface.blurEffect != firstEffect {
		t.Fatal("blurEffect recreated instead of reusing existing surface effect")
	}
	if !surface.blurApplied || calls != 4 {
		t.Fatalf("blur state after restore: applied=%v calls=%d", surface.blurApplied, calls)
	}
	msgs = parseWireMessages(t, drainSocket(t, sock))
	if got := countWireMsg(msgs, manager.ID(), 1); got != 0 {
		t.Fatalf("unexpected get_background_effect after restore: %d", got)
	}
	if got := countWireMsg(msgs, firstEffect.ID(), 1); got != 1 {
		t.Fatalf("set_blur_region count after restore = %d, want 1 (msgs=%+v)", got, msgs)
	}
}

func TestResolveGlobalsWiresBackgroundEffectCapabilitiesAndRemoval(t *testing.T) {
	sock := newTestWaylandSocket(t)
	display := client.NewDisplay(sock.ctx)
	c := &Client{
		display:      display,
		ctx:          sock.ctx,
		outputEvents: make(chan OutputEvent, 4),
	}
	if err := c.bindRegistry(); err != nil {
		t.Fatalf("bindRegistry: %v", err)
	}
	_ = drainSocket(t, sock)

	c.pending = []global{
		{name: 1, iface: "wl_compositor", version: 4},
		{name: 2, iface: "wl_shm", version: 1},
		{name: 3, iface: "zwlr_layer_shell_v1", version: 4},
		{name: 42, iface: "ext_background_effect_manager_v1", version: 1},
		{name: 43, iface: "ext_background_effect_manager_v1", version: 1},
	}
	if err := c.resolveGlobals(); err != nil {
		t.Fatalf("resolveGlobals: %v", err)
	}
	if c.Globals.BackgroundEffect == nil {
		t.Fatal("BackgroundEffect not bound by resolveGlobals")
	}
	if c.bgEffectName != 42 {
		t.Fatalf("bgEffectName = %d, want 42 (first manager advertisement)", c.bgEffectName)
	}
	msgs := parseWireMessages(t, drainSocket(t, sock))
	// Expect exactly 4 wl_registry.bind (opcode 0) requests: compositor, shm,
	// layer_shell, and only the first ext_background_effect_manager_v1.
	if got := countWireMsg(msgs, c.registry.ID(), 0); got != 4 {
		t.Fatalf("wl_registry.bind count = %d, want 4 (msgs=%+v)", got, msgs)
	}
	if c.SupportsBlur() {
		t.Fatal("SupportsBlur() = true before capabilities event")
	}

	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	c.Globals.BackgroundEffect.Dispatch(0, -1, buf[:])
	if !c.SupportsBlur() {
		t.Fatal("SupportsBlur() = false after resolveGlobals capabilities handler fired")
	}

	// Removing the ignored duplicate global keeps blur enabled.
	binary.LittleEndian.PutUint32(buf[:], 43)
	c.registry.Dispatch(1, -1, buf[:])
	if !c.SupportsBlur() {
		t.Fatal("duplicate global_remove cleared blur capability")
	}

	// Removing the bound background effect manager disables blur cleanly.
	binary.LittleEndian.PutUint32(buf[:], 42)
	c.registry.Dispatch(1, -1, buf[:])
	if c.SupportsBlur() {
		t.Fatal("global_remove of ext_background_effect_manager_v1 did not clear blur capability")
	}

	// A late capabilities event after manager removal must not re-enable blur.
	binary.LittleEndian.PutUint32(buf[:], uint32(backgroundeffect.ExtBackgroundEffectManagerV1CapabilityBlur))
	c.Globals.BackgroundEffect.Dispatch(0, -1, buf[:])
	if c.SupportsBlur() {
		t.Fatal("late capabilities event re-enabled blur after manager global_remove")
	}
}

// insideRoundedRect reports whether a point in surface coordinates is inside a
// per-corner rounded rectangle. The test uses it independently of the builder.
func insideRoundedRect(px, py, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft float64) bool {
	lx, ly := px-x, py-y
	if lx < 0 || ly < 0 || lx > w || ly > h {
		return false
	}
	var centreX, centreY, radius float64
	switch {
	case lx < topLeft && ly < topLeft:
		centreX, centreY, radius = topLeft, topLeft, topLeft
	case lx > w-topRight && ly < topRight:
		centreX, centreY, radius = w-topRight, topRight, topRight
	case lx > w-bottomRight && ly > h-bottomRight:
		centreX, centreY, radius = w-bottomRight, h-bottomRight, bottomRight
	case lx < bottomLeft && ly > h-bottomLeft:
		centreX, centreY, radius = bottomLeft, h-bottomLeft, bottomLeft
	default:
		return true
	}
	if radius <= 0 {
		return true
	}
	dx, dy := lx-centreX, ly-centreY
	return dx*dx+dy*dy <= radius*radius
}

// TestRoundedBlurRectsStayInsideTheCurve is the strict guarantee the compositor
// needs: every pixel the region covers has all four of its corners inside the
// rounded rectangle, so no blur can reach a transparent corner cutout.
func TestRoundedBlurRectsStayInsideTheCurve(t *testing.T) {
	shapes := []struct {
		name                                             string
		w, h, topLeft, topRight, bottomRight, bottomLeft int32
	}{
		{"capsule", 240, 48, 6, 6, 6, 6},
		{"bottom rounded", 200, 60, 0, 0, 12, 12},
		{"top rounded", 200, 60, 12, 12, 0, 0},
		{"four different radii", 120, 70, 18, 3, 9, 5},
		{"radius at half", 40, 30, 15, 15, 15, 15},
		{"square", 40, 30, 0, 0, 0, 0},
	}
	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			rects := RoundedBlurRects(7, 11, shape.w, shape.h, shape.topLeft, shape.topRight, shape.bottomRight, shape.bottomLeft)
			if len(rects) == 0 {
				t.Fatal("no rectangles for a positive-sized shape")
			}
			for _, rect := range rects {
				if rect.Width <= 0 || rect.Height <= 0 {
					t.Fatalf("empty rectangle %+v", rect)
				}
				for py := rect.Y; py < rect.Y+rect.Height; py++ {
					for px := rect.X; px < rect.X+rect.Width; px++ {
						for _, corner := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
							fx := float64(px) + corner[0]
							fy := float64(py) + corner[1]
							if !insideRoundedRect(fx, fy, 7, 11, float64(shape.w), float64(shape.h),
								float64(shape.topLeft), float64(shape.topRight),
								float64(shape.bottomRight), float64(shape.bottomLeft)) {
								t.Fatalf("pixel (%d, %d) corner (%v, %v) is outside the rounded rect in %+v", px, py, corner[0], corner[1], rect)
							}
						}
					}
				}
			}
		})
	}
}

// TestRoundedBlurRectsSquaresAreOneRectangle pins the fast path: no radius is
// one rectangle with no row splitting.
func TestRoundedBlurRectsSquaresAreOneRectangle(t *testing.T) {
	got := RoundedBlurRects(4, 5, 30, 20, 0, 0, 0, 0)
	want := []InputRect{{X: 4, Y: 5, Width: 30, Height: 20}}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("rects = %+v, want %+v", got, want)
	}
}

func TestRoundedBlurRectsHandlesMixedCorners(t *testing.T) {
	rects := RoundedBlurRects(0, 0, 60, 40, 0, 0, 10, 10)
	if len(rects) == 0 {
		t.Fatal("no rectangles")
	}
	// The bar side stays square, so the first row starts at x=0 and runs the
	// full width; the bottom rows are inset on both sides.
	first := rects[0]
	if first.X != 0 || first.Y != 0 || first.Width != 60 {
		t.Fatalf("top row = %+v, want the full width at x=0", first)
	}
	last := rects[len(rects)-1]
	if last.Y != 39 || last.X == 0 || last.X+last.Width == 60 {
		t.Fatalf("bottom row = %+v, want both sides inset on the last row", last)
	}
}

func TestRoundedBlurRectsMergesAdjacentRows(t *testing.T) {
	rects := RoundedBlurRects(0, 0, 240, 48, 6, 6, 6, 6)
	if len(rects) > 11 {
		t.Fatalf("rects = %d, want the merged handful a 240x48 capsule needs", len(rects))
	}
	covered := int32(0)
	for index, rect := range rects {
		covered += rect.Height
		if index > 0 && rect.Y != rects[index-1].Y+rects[index-1].Height {
			t.Fatalf("rect %d starts at %d, want the previous row", index, rect.Y)
		}
		if index > 0 && rect.X == rects[index-1].X && rect.Width == rects[index-1].Width {
			t.Fatalf("rect %d (%+v) repeats its neighbour and was not merged", index, rect)
		}
	}
	if covered != 48 {
		t.Fatalf("covered rows = %d, want all 48", covered)
	}
}

func TestRoundedBlurRectsRejectsAnEmptySize(t *testing.T) {
	for name, size := range map[string][2]int32{
		"no width":  {0, 20},
		"negative":  {-10, 20},
		"no height": {20, 0},
	} {
		if rects := RoundedBlurRects(0, 0, size[0], size[1], 4, 4, 4, 4); len(rects) != 0 {
			t.Fatalf("%s: rects = %+v, want none", name, rects)
		}
	}
}

// TestRoundedBlurRectsClampsTheRadius keeps an oversized corner from eating a
// row: a radius beyond half the short side behaves like the clamped one.
func TestRoundedBlurRectsClampsTheRadius(t *testing.T) {
	oversized := RoundedBlurRects(0, 0, 40, 30, 99, 99, 99, 99)
	clamped := RoundedBlurRects(0, 0, 40, 30, 15, 15, 15, 15)
	if len(oversized) != len(clamped) {
		t.Fatalf("rect count %d, want %d", len(oversized), len(clamped))
	}
	for index := range oversized {
		if oversized[index] != clamped[index] {
			t.Fatalf("rect %d = %+v, want the clamped %+v", index, oversized[index], clamped[index])
		}
	}
}

func TestInwardLogicalRectRoundsInward(t *testing.T) {
	got, ok := InwardLogicalRect(1, -1, 9, 10, 2)
	if !ok {
		t.Fatal("expected valid logical rect")
	}
	// X: ceil(1/2)=1, floor(10/2)=5 -> width 4
	// Y: ceil(-1/2)=0, floor(9/2)=4 -> height 4
	want := InputRect{X: 1, Y: 0, Width: 4, Height: 4}
	if got != want {
		t.Fatalf("InwardLogicalRect = %+v, want %+v", got, want)
	}
	if got := logicalBlurRects([]InputRect{{X: 1, Y: 1, Width: 9, Height: 9}}, 20, 20, 2); len(got) != 1 || got[0] != (InputRect{X: 1, Y: 1, Width: 4, Height: 4}) {
		t.Fatalf("logicalBlurRects = %+v, want [{1 1 4 4}]", got)
	}
}
