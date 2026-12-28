package wl

import (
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

	surf, err := NewLayerSurface(c, SurfaceOptions{
		Layer:         LayerTop,
		Anchor:        AnchorTop,
		Width:         280,
		Height:        180,
		ExclusiveZone: -1,
		Keyboard:      KeyboardExclusive,
		Namespace:     "obar-test",
	})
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
	removed := &Output{displayName: "DP-1", removed: true}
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

	info := out.Snapshot()
	if info.Width != 2560 || info.Height != 1440 {
		t.Fatalf("output size = %dx%d, want 2560x1440", info.Width, info.Height)
	}
}
