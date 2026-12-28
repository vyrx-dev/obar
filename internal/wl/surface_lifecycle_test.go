package wl

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl/proto/layershell"
)

type lifecycleWireMsg struct {
	objectID uint32
	opcode   uint16
	payload  []byte
}

func readWireMsgs(t *testing.T, conn *net.UnixConn) []lifecycleWireMsg {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(40 * time.Millisecond))
	buf := make([]byte, 4096)
	var raw []byte
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			raw = append(raw, buf[:n]...)
		}
		if err != nil {
			break
		}
	}
	var msgs []lifecycleWireMsg
	for len(raw) >= 8 {
		id := binary.LittleEndian.Uint32(raw[0:4])
		sizeOp := binary.LittleEndian.Uint32(raw[4:8])
		size := int(sizeOp >> 16)
		op := uint16(sizeOp & 0xffff)
		if size < 8 || size > len(raw) {
			break
		}
		payload := append([]byte(nil), raw[8:size]...)
		msgs = append(msgs, lifecycleWireMsg{objectID: id, opcode: op, payload: payload})
		raw = raw[size:]
	}
	return msgs
}

func newLifecycleSurface(t *testing.T, version uint32) (*testWaylandSocket, *LayerSurface) {
	t.Helper()
	return newLifecycleSurfaceWithOptions(t, version, SurfaceOptions{
		Layer:         LayerTop,
		Anchor:        AnchorTop,
		Width:         280,
		Height:        180,
		ExclusiveZone: -1,
		Keyboard:      KeyboardExclusive,
		Namespace:     "obar-test",
	})
}

func newLifecycleSurfaceWithOptions(t *testing.T, version uint32, opts SurfaceOptions) (*testWaylandSocket, *LayerSurface) {
	t.Helper()
	socket := newTestWaylandSocket(t)
	disp := client.NewDisplay(socket.ctx)
	comp := client.NewCompositor(socket.ctx)
	shell := layershell.NewLayerShell(socket.ctx)
	c := &Client{
		display: disp,
		ctx:     socket.ctx,
		Globals: Globals{
			Compositor:        comp,
			CompositorVersion: version,
			Shm:               client.NewShm(socket.ctx),
			LayerShell:        shell,
			LayerShellVersion: 4,
		},
	}

	surf, err := NewLayerSurface(c, opts)
	if err != nil {
		t.Fatalf("NewLayerSurface: %v", err)
	}
	return socket, surf
}

func TestHiddenInitialConfigureSurvivesUntilShow(t *testing.T) {
	socket, surf := newLifecycleSurface(t, 4)
	if err := surf.Realize(); err != nil {
		t.Fatal(err)
	}
	surf.Hide() // No buffer was attached, so the initial configure is still valid.
	payload := make([]byte, 12)
	binary.LittleEndian.PutUint32(payload, 17)
	surf.layerSurf.Dispatch(0, -1, payload)
	acked := false
	for _, m := range readWireMsgs(t, socket.server) {
		if m.objectID == surf.layerSurf.ID() && m.opcode == 6 && binary.LittleEndian.Uint32(m.payload) == 17 {
			acked = true
		}
	}
	if !acked || !surf.configured || surf.bufA != nil || surf.bufB != nil {
		t.Fatal("hidden surface should retain its valid configure without allocating buffers")
	}
	surf.Show()
	if surf.bufA == nil || !surf.configured {
		t.Fatal("Show waited for a redundant configure")
	}
	surf.Destroy()
}

func TestLegacyCompositorSkipsBufferScale(t *testing.T) {
	socket, surf := newLifecycleSurface(t, 2)
	for _, m := range readWireMsgs(t, socket.server) {
		if m.objectID == surf.wlSurface.ID() && m.opcode == 8 {
			t.Fatal("set_buffer_scale requires wl_surface version 3")
		}
	}
}

func TestConfigureIgnoredBeforeUnmapSync(t *testing.T) {
	socket, surf := newLifecycleSurface(t, 4)
	c := surf.client
	disp := c.display
	// Drain initial setup requests.
	_ = readWireMsgs(t, socket.server)

	var configuredCount int
	surf.OnConfigure = func(w, h int32) { configuredCount++ }

	// Simulate mapped painted state, then Hide().
	c.WlLock()
	surf.configured = true
	surf.painted = true
	c.WlUnlock()

	surf.Hide()
	hideMsgs := readWireMsgs(t, socket.server)

	// Locate the wl_display.sync (object 1, opcode 0) callback ID emitted by Hide().
	var syncCBID uint32
	for _, m := range hideMsgs {
		if m.objectID == disp.ID() && m.opcode == 0 && len(m.payload) >= 4 {
			syncCBID = binary.LittleEndian.Uint32(m.payload[:4])
		}
	}
	if syncCBID == 0 {
		t.Fatal("Hide() on a painted surface did not emit wl_display.sync barrier")
	}

	sendConfigure := func(serial uint32) {
		payload := make([]byte, 12)
		binary.LittleEndian.PutUint32(payload[0:4], serial)
		binary.LittleEndian.PutUint32(payload[4:8], 280)
		binary.LittleEndian.PutUint32(payload[8:12], 180)
		surf.layerSurf.Dispatch(0, -1, payload)
	}

	// 1. Stale configure arriving while hidden must NOT send ack_configure.
	sendConfigure(31)
	for _, m := range readWireMsgs(t, socket.server) {
		if m.objectID == surf.layerSurf.ID() && m.opcode == 6 {
			t.Fatalf("sent ack_configure while surface was hidden (serial=%d)", binary.LittleEndian.Uint32(m.payload[:4]))
		}
	}
	if configuredCount != 0 {
		t.Fatalf("OnConfigure fired %d times while hidden, want 0", configuredCount)
	}

	// 2. Rapid Show() before wl_display.sync completes: stale pre-unmap configure
	// must STILL be dropped so wlroots never sees an invalidated serial.
	surf.Show()
	_ = readWireMsgs(t, socket.server)

	sendConfigure(32)
	for _, m := range readWireMsgs(t, socket.server) {
		if m.objectID == surf.layerSurf.ID() && m.opcode == 6 {
			t.Fatalf("sent ack_configure before unmap sync barrier (serial=%d)", binary.LittleEndian.Uint32(m.payload[:4]))
		}
	}
	if configuredCount != 0 {
		t.Fatalf("OnConfigure fired %d times before unmap sync barrier, want 0", configuredCount)
	}

	// 3. Deliver wl_callback.done for the unmap sync barrier; now a fresh
	// post-remap configure must be acknowledged and trigger OnConfigure.
	cbProxy := socket.ctx.GetProxy(syncCBID)
	if cbProxy == nil {
		t.Fatalf("sync callback proxy %d missing", syncCBID)
	}
	cbProxy.(client.Dispatcher).Dispatch(0, -1, make([]byte, 4))

	sendConfigure(33)
	var acked uint32
	for _, m := range readWireMsgs(t, socket.server) {
		if m.objectID == surf.layerSurf.ID() && m.opcode == 6 && len(m.payload) >= 4 {
			acked = binary.LittleEndian.Uint32(m.payload[:4])
		}
	}
	if acked != 33 {
		t.Fatalf("post-sync ack_configure serial = %d, want 33", acked)
	}
	if configuredCount != 1 {
		t.Fatalf("OnConfigure fired %d times after sync barrier, want 1", configuredCount)
	}
}

func TestNewLayerSurfaceRejectsRemovedOutput(t *testing.T) {
	socket := newTestWaylandSocket(t)
	c := &Client{
		ctx: socket.ctx,
		Globals: Globals{
			Compositor: client.NewCompositor(socket.ctx),
			LayerShell: layershell.NewLayerShell(socket.ctx),
		},
	}
	removed := &Output{outputCore: outputCore{displayName: "DP-1"}, removed: true}
	if _, err := NewLayerSurface(c, SurfaceOptions{Output: removed}); err == nil {
		t.Fatal("NewLayerSurface accepted an already-removed output")
	}
	if msgs := readWireMsgs(t, socket.server); len(msgs) != 0 {
		t.Fatalf("NewLayerSurface emitted %d Wayland requests for removed output, want 0", len(msgs))
	}
}

func TestResolveSurfaceFocusLockedHandlesDestroyedAndLiveSurfaces(t *testing.T) {
	socket := newTestWaylandSocket(t)
	ptr := client.NewPointer(socket.ctx)
	kbd := client.NewKeyboard(socket.ctx)
	liveSurf := client.NewSurface(socket.ctx)

	var hoveredX, hoveredY int32
	var hovered bool
	pr := &PointerRouter{
		pointer:  ptr,
		handlers: make(map[*client.Surface]PointerHandlers),
		hoverers: map[*client.Surface]HoverHandler{
			liveSurf: func(x, y int32, inside bool) {
				hoveredX, hoveredY, hovered = x, y, inside
			},
		},
	}
	kr := &KeyboardRouter{
		keyboard: kbd,
		handlers: make(map[*client.Surface]KeyHandler),
	}
	c := &Client{
		ctx:            socket.ctx,
		pointerRouter:  pr,
		keyboardRouter: kr,
	}

	// Pointer enter on a live surface resolves cleanly and dispatches outside lock.
	enterData := make([]byte, 16)
	binary.LittleEndian.PutUint32(enterData[0:4], 1)
	binary.LittleEndian.PutUint32(enterData[4:8], liveSurf.ID())
	binary.LittleEndian.PutUint32(enterData[8:12], uint32(12<<8))
	binary.LittleEndian.PutUint32(enterData[12:16], uint32(7<<8))
	handled, fn := c.resolveSurfaceFocusLocked(ptr, 0, enterData)
	if !handled || fn == nil {
		t.Fatalf("live pointer enter handled=%v hasFn=%v, want true/true", handled, fn != nil)
	}
	fn()
	if !hovered || hoveredX != 12 || hoveredY != 7 {
		t.Fatalf("hover=(%v, %d, %d), want (true, 12, 7)", hovered, hoveredX, hoveredY)
	}

	// Keyboard enter on live surface sets focus; enter on destroyed ID is dropped.
	kbdData := make([]byte, 8)
	binary.LittleEndian.PutUint32(kbdData[0:4], 2)
	binary.LittleEndian.PutUint32(kbdData[4:8], liveSurf.ID())
	handled, fn = c.resolveSurfaceFocusLocked(kbd, 1, kbdData)
	if !handled || fn == nil {
		t.Fatalf("live keyboard enter handled=%v hasFn=%v, want true/true", handled, fn != nil)
	}
	fn()
	if !kr.Focused(liveSurf) {
		t.Fatal("keyboard focus not set on live surface")
	}

	// Unregister surface (simulating concurrent Destroy) — stale events must drop cleanly.
	socket.ctx.Unregister(liveSurf)
	handled, fn = c.resolveSurfaceFocusLocked(ptr, 0, enterData)
	if !handled || fn != nil {
		t.Fatalf("destroyed pointer enter handled=%v hasFn=%v, want true/false", handled, fn != nil)
	}
	handled, fn = c.resolveSurfaceFocusLocked(kbd, 1, kbdData)
	if !handled || fn != nil {
		t.Fatalf("destroyed keyboard enter handled=%v hasFn=%v, want true/false", handled, fn != nil)
	}
}

func TestOutputModeIgnoresNonCurrentMode(t *testing.T) {
	socket := newTestWaylandSocket(t)
	c := &Client{
		ctx:      socket.ctx,
		registry: client.NewRegistry(socket.ctx),
	}
	out, err := c.bindOutputLocked(global{name: 1, iface: "wl_output", version: 4})
	if err != nil {
		t.Fatalf("bindOutputLocked: %v", err)
	}
	sendMode := func(flags uint32, w, h int32) {
		payload := make([]byte, 16)
		binary.LittleEndian.PutUint32(payload[0:4], flags)
		binary.LittleEndian.PutUint32(payload[4:8], uint32(w))
		binary.LittleEndian.PutUint32(payload[8:12], uint32(h))
		binary.LittleEndian.PutUint32(payload[12:16], 60000)
		out.WL.Dispatch(1, -1, payload)
	}

	sendMode(uint32(client.OutputModeCurrent), 2560, 1440)
	// Non-current preferred mode must not overwrite the active current mode.
	sendMode(uint32(client.OutputModePreferred), 3840, 2160)
	sendMode(0, 1280, 720)
	out.WL.Dispatch(2, -1, nil)

	info := out.Snapshot()
	if info.Width != 2560 || info.Height != 1440 {
		t.Fatalf("output size = %dx%d, want 2560x1440", info.Width, info.Height)
	}
}

func TestConfigureResolvesZeroAxesInLogicalPixels(t *testing.T) {
	_, surf := newLifecycleSurfaceWithOptions(t, 4, SurfaceOptions{Anchor: 15, Scale: 1, SingleBuffer: true})
	defer surf.Destroy()
	configure := func(w, h uint32) { surf.layerSurf.Dispatch(0, -1, wireWords(17, w, h)) }
	configure(0, 0)
	if _, _, ok := surf.ConfiguredLogicalSize(); ok || surf.bufA != nil {
		t.Fatal("unresolved configure became drawable")
	}
	surf.output = &Output{outputCore: outputCore{width: 2560, height: 1440, scale: 2}, logical: outputSize{1706, 960}}
	for _, tc := range []struct {
		w, h         uint32
		wantW, wantH int32
	}{
		{0, 0, 1706, 960}, {0, 700, 1706, 700}, {1500, 0, 1500, 960},
	} {
		configure(tc.w, tc.h)
		if w, h, ok := surf.ConfiguredLogicalSize(); !ok || w != tc.wantW || h != tc.wantH {
			t.Fatalf("configure %+v -> %dx%d, ok=%v", tc, w, h, ok)
		}
	}
	surf.output = nil
	configure(0, 0)
	if w, h, ok := surf.ConfiguredLogicalSize(); !ok || w != 1500 || h != 960 {
		t.Fatalf("lost previous extent %dx%d, ok=%t", w, h, ok)
	}
	surf.requestedWidth, surf.requestedHeight = 240, 54
	surf.output = &Output{logical: outputSize{1706, 960}}
	configure(0, 0)
	if w, h, ok := surf.ConfiguredLogicalSize(); !ok || w != 240 || h != 54 {
		t.Fatalf("request not preferred: %dx%d, ok=%t", w, h, ok)
	}
}

func TestCatcherWireAndConfiguredSize(t *testing.T) {
	for _, tc := range []struct {
		name        string
		top, bottom int32
		want        []byte
	}{
		{"top", 58, 0, wireWords(0, 58, 1706, 902)},
		{"bottom", 0, 58, wireWords(0, 0, 1706, 902)},
		{"consumed", 960, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sock, surf := newLifecycleSurfaceWithOptions(t, 4, SurfaceOptions{
				Anchor: AnchorTop | AnchorBottom | AnchorLeft | AnchorRight, Layer: LayerTop,
				ExclusiveZone: -1, Keyboard: KeyboardNone, Scale: 1, SingleBuffer: true,
				InputExcludeTop: tc.top, InputExcludeBottom: tc.bottom,
			})
			surf.Draw = func([]byte, int32, int32, int32, int32) {}
			checkState := func(msgs []lifecycleWireMsg) {
				t.Helper()
				want := map[uint16][]byte{0: wireWords(0, 0), 1: wireWords(15), 2: wireWords(^uint32(0)), 4: wireWords(0)}
				for _, msg := range msgs {
					if msg.objectID != surf.layerSurf.ID() {
						continue
					}
					if payload, ok := want[msg.opcode]; ok {
						if !bytes.Equal(msg.payload, payload) {
							t.Fatalf("layer request %+v, want %v", msg, payload)
						}
						delete(want, msg.opcode)
					}
					if msg.opcode == 3 && !bytes.Equal(msg.payload, wireWords(0, 0, 0, 0)) {
						t.Fatal("non-zero margin")
					}
				}
				if len(want) != 0 {
					t.Fatalf("missing layer state %v", want)
				}
			}
			checkState(readWireMsgs(t, sock.server))
			surf.Hide()
			surf.layerSurf.Dispatch(0, -1, wireWords(10, 1706, 960))
			if _, _, ok := surf.ConfiguredLogicalSize(); ok {
				t.Fatal("hidden configure exposed")
			}
			_ = readWireMsgs(t, sock.server)
			surf.Show()
			msgs := readWireMsgs(t, sock.server)
			checkState(msgs)
			if w, h, ok := surf.ConfiguredLogicalSize(); !ok || w != 1706 || h != 960 {
				t.Fatalf("retained configure = %dx%d, ok=%t", w, h, ok)
			}
			var region uint32
			var added []byte
			for _, msg := range msgs {
				if msg.objectID == surf.client.Globals.Compositor.ID() && msg.opcode == 1 {
					region = binary.NativeEndian.Uint32(msg.payload)
				}
				if msg.objectID == region && msg.opcode == 1 {
					added = append(added, msg.payload...)
				}
				if msg.objectID == region && msg.opcode == 2 {
					t.Fatal("bar excluded twice")
				}
			}
			if region == 0 || !bytes.Equal(added, tc.want) {
				t.Fatalf("region %d add = %v, want %v", region, added, tc.want)
			}
			buf := surf.bufA
			if buf == nil || surf.bufB != nil || len(buf.Data) != 1706*960*4 {
				t.Fatal("expected one logical-resolution buffer")
			}
			surf.Hide()
			surf.Show()
			surf.layerSurf.Dispatch(0, -1, wireWords(11, 1200, 800))
			if _, _, ok := surf.ConfiguredLogicalSize(); ok {
				t.Fatal("stale configure accepted before unmap barrier")
			}
			checkState(readWireMsgs(t, sock.server))
			buf.Buffer.Dispatch(0, -1, nil)
			if buf.Data != nil || buf.Buffer != nil || surf.bufA != nil {
				t.Fatal("buffer survived compositor release")
			}
			surf.Destroy()
			if _, _, ok := surf.ConfiguredLogicalSize(); ok {
				t.Fatal("destroyed surface exposed")
			}
		})
	}
}
