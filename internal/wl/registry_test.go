package wl

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

func TestSnapshotAppliesOutputTransform(t *testing.T) {
	tests := []struct {
		name      string
		transform client.OutputTransform
		wantW     int32
		wantH     int32
	}{
		{"normal", client.OutputTransformNormal, 1920, 1080},
		{"90", client.OutputTransform90, 1080, 1920},
		{"180", client.OutputTransform180, 1920, 1080},
		{"270", client.OutputTransform270, 1080, 1920},
		{"flipped", client.OutputTransformFlipped, 1920, 1080},
		{"flipped 90", client.OutputTransformFlipped90, 1080, 1920},
		{"flipped 180", client.OutputTransformFlipped180, 1920, 1080},
		{"flipped 270", client.OutputTransformFlipped270, 1080, 1920},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			output := &Output{outputCore: outputCore{
				scale:     2,
				width:     1920,
				height:    1080,
				transform: test.transform,
			}, ready: true}
			info := output.Snapshot()
			if info.Width != test.wantW || info.Height != test.wantH {
				t.Fatalf("Snapshot() = %dx%d, want %dx%d", info.Width, info.Height, test.wantW, test.wantH)
			}
			if info.LogicalWidth != test.wantW/2 || info.LogicalHeight != test.wantH/2 {
				t.Fatalf("mode fallback = %+v", info)
			}
			output.logical = outputSize{864, 1536}
			if got := output.Snapshot(); got.LogicalWidth != 864 || got.LogicalHeight != 1536 {
				t.Fatalf("transformed xdg size twice: %+v", got)
			}
			if info.Transform != test.transform {
				t.Fatalf("Snapshot() transform = %v, want %v", info.Transform, test.transform)
			}
		})
	}
}

func TestSnapshotKeepsScaleDivisionAfterTransform(t *testing.T) {
	output := &Output{outputCore: outputCore{scale: 2, width: 1920, height: 1080, transform: client.OutputTransform90}}
	info := output.Snapshot()
	if info.LogicalWidth != 540 || info.LogicalHeight != 960 {
		t.Fatalf("logical size = %dx%d, want 540x960", info.LogicalWidth, info.LogicalHeight)
	}
}

// TestLayerSurfaceFallbackUsesRotatedSize covers the configure fallback every
// surface (bar, catcher, cards, OSD) uses when the compositor sends a 0 size.
func TestLayerSurfaceFallbackUsesRotatedSize(t *testing.T) {
	output := &Output{outputCore: outputCore{scale: 1, width: 1920, height: 1080, transform: client.OutputTransform90}}
	surface := &LayerSurface{output: output, Scale: 1}
	if w, h := surface.resolveSizeLocked(0, 0); w != 1080 || h != 1920 {
		t.Fatalf("rotated fallback = %dx%d, want 1080x1920", w, h)
	}
}

func TestLiveGeometryChangeEmitsOutputChanged(t *testing.T) {
	output := &Output{pendingCore: outputCore{scale: 1, width: 1920, height: 1080, transform: client.OutputTransformNormal}}
	c := &Client{live: true, outputEvents: make(chan OutputEvent, 4)}

	c.outputDone(output)
	event := <-c.outputEvents
	if event.Kind != OutputReady {
		t.Fatalf("first done = %v, want OutputReady", event.Kind)
	}

	// A repeated done with no visible change must stay quiet.
	c.outputDone(output)
	select {
	case event := <-c.outputEvents:
		t.Fatalf("unchanged done emitted %v", event.Kind)
	default:
	}

	// A live rotation to 90 degrees must rebuild the bar.
	output.mu.Lock()
	output.pendingCore.transform = client.OutputTransform90
	output.mu.Unlock()
	c.outputDone(output)
	select {
	case event := <-c.outputEvents:
		if event.Kind != OutputChanged {
			t.Fatalf("rotation emitted %v, want OutputChanged", event.Kind)
		}
	default:
		t.Fatal("rotation did not emit OutputChanged")
	}
	if info := output.Snapshot(); info.Width != 1080 || info.Height != 1920 {
		t.Fatalf("rotated Snapshot() = %dx%d, want 1080x1920", info.Width, info.Height)
	}
}

func wireWords(values ...uint32) []byte {
	buf := make([]byte, 0, len(values)*4)
	for _, v := range values {
		buf = binary.NativeEndian.AppendUint32(buf, v)
	}
	return buf
}

func outputRegistry(t *testing.T, globals ...global) (*Client, *testWaylandSocket) {
	t.Helper()
	sock := newTestWaylandSocket(t)
	c := &Client{ctx: sock.ctx, display: client.NewDisplay(sock.ctx), outputEvents: make(chan OutputEvent, 16)}
	if err := c.bindRegistry(); err != nil {
		t.Fatal(err)
	}
	for _, g := range append([]global{{1, "wl_compositor", 4}, {2, "wl_shm", 1}, {3, "zwlr_layer_shell_v1", 4}}, globals...) {
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(g.name, g.iface, g.version))
	}
	if err := c.resolveGlobals(); err != nil {
		t.Fatal(err)
	}
	return c, sock
}

func expectOutputEvents(t *testing.T, c *Client, out *Output, kinds ...OutputEventKind) {
	t.Helper()
	for _, kind := range kinds {
		select {
		case ev := <-c.OutputEvents():
			if ev.Kind != kind || ev.Output != out {
				t.Fatalf("event = %+v, want kind %v on %p", ev, kind, out)
			}
		default:
			t.Fatalf("missing event %v", kind)
		}
	}
	select {
	case ev := <-c.OutputEvents():
		t.Fatalf("unexpected event %+v", ev)
	default:
	}
}

func TestXdgOutputRegistryOrders(t *testing.T) {
	manager := global{10, "zxdg_output_manager_v1", 7}
	output := global{11, "wl_output", 4}
	for _, order := range [][]global{{manager, output}, {output, manager}} {
		t.Run(order[0].iface+" first", func(t *testing.T) {
			c, sock := outputRegistry(t, order...)
			out := c.findOutputByName(11)
			if out == nil || out.xdg == nil || c.xdgManager == nil {
				t.Fatal("missing xdg-output")
			}
			mgrID, childID := c.xdgManager.ID(), out.xdg.ID()
			var binds, gets int
			for _, msg := range readWireMsgs(t, sock.server) {
				if msg.objectID == c.registry.ID() && binary.NativeEndian.Uint32(msg.payload) == 10 {
					binds++
					if msg.opcode != 0 || !bytes.Equal(msg.payload, append(encodeRegistryGlobal(10, manager.iface, 3), wireWords(mgrID)...)) {
						t.Fatalf("bad manager bind: %+v", msg)
					}
				}
				if msg.objectID == mgrID {
					gets++
					if binds != 1 || msg.opcode != 1 || !bytes.Equal(msg.payload, wireWords(out.xdg.ID(), out.WL.ID())) {
						t.Fatalf("bad get_xdg_output: %+v", msg)
					}
				}
			}
			if binds != 1 || gets != 1 {
				t.Fatalf("binds=%d gets=%d", binds, gets)
			}
			c.live = true
			c.registry.Dispatch(0, -1, encodeRegistryGlobal(11, output.iface, 4))
			c.registry.Dispatch(0, -1, encodeRegistryGlobal(12, manager.iface, 2))
			c.registry.Dispatch(1, -1, wireWords(12))
			if msgs := readWireMsgs(t, sock.server); len(msgs) != 0 {
				t.Fatalf("duplicate globals caused requests: %+v", msgs)
			}
			c.registry.Dispatch(1, -1, wireWords(11))
			msgs := readWireMsgs(t, sock.server)
			if len(msgs) != 2 || msgs[0].opcode != 0 || msgs[0].objectID != childID || msgs[1].objectID != out.WL.ID() || msgs[1].opcode != 0 {
				t.Fatalf("expected child destroy before output release, got %+v", msgs)
			}
			expectOutputEvents(t, c, out, OutputRemoved)
		})
	}
}

func TestXdgOutputCompletion(t *testing.T) {
	for _, version := range []uint32{1, 2, 3} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			c, sock := outputRegistry(t, global{10, "zxdg_output_manager_v1", version}, global{11, "wl_output", 4})
			out := c.findOutputByName(11)
			c.live = true
			core, child := out.WL.ID(), out.xdg.ID()
			send := func(id uint32, opcode uint16, payload []byte) {
				t.Helper()
				writeWireEvents(t, sock, encodeWaylandMsg(id, opcode, payload))
				dispatchN(t, c, 1)
			}
			size := func(w, h uint32) { send(child, 1, wireWords(w, h)) }
			done := func(id uint32) { send(id, 2, nil) }
			check := func(w, h int32, ready bool, kinds ...OutputEventKind) {
				t.Helper()
				info := out.Snapshot()
				if info.LogicalWidth != w || info.LogicalHeight != h || info.Ready != ready {
					t.Fatalf("snapshot = %+v, want %dx%d ready=%t", info, w, h, ready)
				}
				expectOutputEvents(t, c, out, kinds...)
			}

			send(core, 1, wireWords(1, 2560, 1440, 60000))
			send(core, 3, wireWords(2))
			send(core, 4, encodeStringPayload("DP-1"))
			send(core, 5, encodeStringPayload("panel"))
			size(1706, 960)
			check(0, 0, false)
			done(child)
			if version == 3 {
				check(0, 0, false)
			} else {
				check(1706, 960, false)
			}
			if info := out.Snapshot(); info.Width != 0 || info.Scale != 1 || info.DisplayName != "" || info.Description != "" {
				t.Fatalf("pending core escaped: %+v", info)
			}
			done(core)
			check(1706, 960, true, OutputReady)
			done(core)
			done(child)
			check(1706, 960, true)

			// Fractional changes need a rebuild even when integer scale is unchanged.
			size(1600, 900)
			if version == 3 {
				done(child)
				check(1706, 960, true)
				done(core)
			} else {
				done(core)
				check(1706, 960, true)
				done(child)
			}
			check(1600, 900, true, OutputChanged)
			send(core, 1, wireWords(1, 1920, 1080, 60000))
			send(core, 4, encodeStringPayload("DP-2"))
			size(1536, 864)
			if version < 3 {
				done(child)
				check(1536, 864, true, OutputChanged)
			}
			if info := out.Snapshot(); info.Width != 2560 || info.DisplayName != "DP-1" || info.Description != "panel" {
				t.Fatalf("interleaved core escaped: %+v", info)
			}
			done(core)
			check(1536, 864, true, OutputChanged)
			done(core)
			check(1536, 864, true)
			for i, pair := range [][2]uint32{{0, 864}, {1536, ^uint32(0)}, {960, 540}} {
				size(pair[0], pair[1])
				if version < 3 {
					done(child)
				} else {
					done(core)
				}
				if i == 0 {
					check(960, 540, true, OutputChanged)
				} else {
					check(960, 540, true)
				}
			}
		})
	}
}

func TestXdgOutputLateManagerRemovalAndRebind(t *testing.T) {
	c, sock := outputRegistry(t, global{11, "wl_output", 4})
	out := c.findOutputByName(11)
	out.WL.Dispatch(1, -1, wireWords(1, 2560, 1440, 60000))
	out.WL.Dispatch(3, -1, wireWords(2))
	out.WL.Dispatch(2, -1, nil)
	if info := out.Snapshot(); !info.Ready || info.LogicalWidth != 1280 || info.LogicalHeight != 720 {
		t.Fatalf("initial fallback: %+v", info)
	}
	advertise := func(name, version uint32) {
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(name, "zxdg_output_manager_v1", version))
	}
	// A manager and another output can arrive in roundtrip two, before live.
	advertise(12, 3)
	c.registry.Dispatch(0, -1, encodeRegistryGlobal(13, "wl_output", 2))
	if out.xdg == nil || c.findOutputByName(13).xdg == nil {
		t.Fatal("missed second-roundtrip globals")
	}
	c.registry.Dispatch(1, -1, wireWords(13))
	out.xdg.Dispatch(1, -1, wireWords(1706, 960))
	out.WL.Dispatch(2, -1, nil)
	if info := out.Snapshot(); info.LogicalWidth != 1706 {
		t.Fatalf("startup size: %+v", info)
	}
	c.registry.Dispatch(1, -1, wireWords(12))
	expectOutputEvents(t, c, out)
	c.live = true
	out.WL.Dispatch(2, -1, nil)
	expectOutputEvents(t, c, out)
	advertise(14, 2)
	old := out.xdg
	old.Dispatch(1, -1, wireWords(1706, 960))
	old.Dispatch(2, -1, nil)
	expectOutputEvents(t, c, out, OutputChanged)
	old.Dispatch(1, -1, wireWords(1600, 900))
	oldMgr := c.xdgManager.ID()
	c.registry.Dispatch(1, -1, wireWords(14))
	if sock.ctx.GetProxy(old.ID()) != nil || sock.ctx.GetProxy(oldMgr) != nil || out.Snapshot().LogicalWidth != 1280 {
		t.Fatal("manager removal left proxies or size behind")
	}
	expectOutputEvents(t, c, out, OutputChanged)
	advertise(15, 3)
	old.Dispatch(1, -1, wireWords(100, 100))
	old.Dispatch(2, -1, nil)
	out.WL.Dispatch(2, -1, nil)
	expectOutputEvents(t, c, out)
	out.xdg.Dispatch(1, -1, wireWords(1706, 960))
	out.WL.Dispatch(2, -1, nil)
	expectOutputEvents(t, c, out, OutputChanged)
}

func TestLegacyCoreOutputWithoutDone(t *testing.T) {
	c, _ := outputRegistry(t, global{10, "zxdg_output_manager_v1", 3}, global{11, "wl_output", 1})
	c.live = true
	out := c.findOutputByName(11)
	if out.xdg != nil {
		t.Fatal("legacy output got an xdg child")
	}
	out.WL.Dispatch(1, -1, wireWords(1, 1920, 1080, 60000))
	if info := out.Snapshot(); !info.Ready || info.LogicalWidth != 1920 || info.LogicalHeight != 1080 {
		t.Fatalf("legacy mode: %+v", info)
	}
	expectOutputEvents(t, c, out, OutputReady)
}
