package wl

import (
	"encoding/binary"
	"io"
	"os"
	"slices"
	"syscall"
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	"github.com/vyrx-dev/obar/internal/wl/proto/extworkspace"
)

func encodeWaylandMsg(senderID uint32, opcode uint16, payload []byte) []byte {
	size := 8 + len(payload)
	buf := make([]byte, size)
	binary.NativeEndian.PutUint32(buf[0:4], senderID)
	binary.NativeEndian.PutUint32(buf[4:8], uint32(size<<16)|uint32(opcode))
	copy(buf[8:], payload)
	return buf
}

func encodeUint32Payload(v uint32) []byte {
	var buf [4]byte
	binary.NativeEndian.PutUint32(buf[:], v)
	return buf[:]
}

func encodeStringPayload(s string) []byte {
	strLen := len(s) + 1
	padded := (strLen + 3) &^ 3
	buf := make([]byte, 4+padded)
	binary.NativeEndian.PutUint32(buf[0:4], uint32(strLen))
	copy(buf[4:], s)
	return buf
}

func encodeUint32ArrayPayload(vals []uint32) []byte {
	buf := make([]byte, 4+len(vals)*4)
	binary.NativeEndian.PutUint32(buf[0:4], uint32(len(vals)*4))
	for i, v := range vals {
		binary.NativeEndian.PutUint32(buf[4+i*4:8+i*4], v)
	}
	return buf
}

func writeWireEvents(t *testing.T, sock *testWaylandSocket, frames ...[]byte) {
	t.Helper()
	var buf []byte
	for _, f := range frames {
		buf = append(buf, f...)
	}
	if _, err := sock.server.Write(buf); err != nil {
		t.Fatalf("write wire events: %v", err)
	}
}

func dispatchN(t *testing.T, c *Client, n int) {
	t.Helper()
	for i := range n {
		if err := c.Dispatch(); err != nil {
			t.Fatalf("Dispatch[%d]: %v", i, err)
		}
	}
}

func TestWireDecodersValidateBounds(t *testing.T) {
	if _, ok := decodeUint32Arg(nil); ok {
		t.Fatal("decodeUint32Arg accepted empty slice")
	}
	if _, ok := decodeUint32Arg([]byte{1, 2, 3, 4, 5}); ok {
		t.Fatal("decodeUint32Arg accepted oversized slice")
	}
	if v, ok := decodeUint32Arg(encodeUint32Payload(42)); !ok || v != 42 {
		t.Fatalf("decodeUint32Arg = (%d, %v), want (42, true)", v, ok)
	}

	if s, ok := decodeStringArg(encodeUint32Payload(0)); !ok || s != "" {
		t.Fatalf("decodeStringArg(NULL) = (%q, %v), want (\"\", true)", s, ok)
	}
	if s, ok := decodeStringArg(encodeStringPayload("dev")); !ok || s != "dev" {
		t.Fatalf("decodeStringArg(\"dev\") = (%q, %v), want (\"dev\", true)", s, ok)
	}
	// Missing NUL terminator must be rejected.
	badStr := encodeStringPayload("dev")
	badStr[7] = 'x'
	if _, ok := decodeStringArg(badStr); ok {
		t.Fatal("decodeStringArg accepted non-NUL-terminated string")
	}
	// Truncated string must be rejected.
	if _, ok := decodeStringArg(badStr[:6]); ok {
		t.Fatal("decodeStringArg accepted truncated string")
	}

	if coords, ok := decodeUint32ArrayArg(encodeUint32ArrayPayload(nil)); !ok || len(coords) != 0 {
		t.Fatalf("decodeUint32ArrayArg(empty) = (%v, %v), want (empty, true)", coords, ok)
	}
	if coords, ok := decodeUint32ArrayArg(encodeUint32ArrayPayload([]uint32{1, 2})); !ok || !slices.Equal(coords, []uint32{1, 2}) {
		t.Fatalf("decodeUint32ArrayArg([1,2]) = (%v, %v), want ([1 2], true)", coords, ok)
	}
	// Unaligned array byte length must be rejected.
	badArr := make([]byte, 8)
	binary.NativeEndian.PutUint32(badArr[0:4], 3)
	if _, ok := decodeUint32ArrayArg(badArr); ok {
		t.Fatal("decodeUint32ArrayArg accepted non-multiple-of-4 byte length")
	}
}

func TestWorkspaceWireEndToEndDispatchAndRequests(t *testing.T) {
	sock := newTestWaylandSocket(t)
	reg := client.NewRegistry(sock.ctx)
	outProxy := client.NewOutput(sock.ctx)
	out := &Output{WL: outProxy, Name: 10, outputCore: outputCore{displayName: "DP-1", scale: 1}, ready: true}

	c := &Client{
		ctx:              sock.ctx,
		registry:         reg,
		workspaceGlobals: []global{{name: 50, iface: "ext_workspace_manager_v1", version: 1}},
		Globals:          Globals{Outputs: []*Output{out}},
		outputEvents:     make(chan OutputEvent, 4),
		live:             true,
	}

	src := c.WorkspaceSource()
	if src == nil {
		t.Fatal("WorkspaceSource() returned nil")
	}
	wsSrc := src.(*workspaceSource)
	mgrID := wsSrc.gen.manager.ID()
	// Drain initial wl_registry.bind request.
	_ = drainSocket(t, sock)

	const (
		groupWireID uint32 = 0xff000001
		ws1WireID   uint32 = 0xff000002
		ws2WireID   uint32 = 0xff000003
	)

	// Send server-created group + two workspaces over the real Wayland socket.
	writeWireEvents(t, sock,
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(groupWireID)),
		encodeWaylandMsg(groupWireID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outProxy.ID())),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(ws1WireID)),
		encodeWaylandMsg(ws1WireID, uint16(extWorkspaceHandleEvID), encodeStringPayload("proto-1")),
		encodeWaylandMsg(ws1WireID, uint16(extWorkspaceHandleEvName), encodeStringPayload("1")),
		encodeWaylandMsg(ws1WireID, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload([]uint32{0, 0})),
		encodeWaylandMsg(ws1WireID, uint16(extWorkspaceHandleEvState), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1StateActive))),
		encodeWaylandMsg(ws1WireID, uint16(extWorkspaceHandleEvCapabilities), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1WorkspaceCapabilitiesActivate))),
		encodeWaylandMsg(groupWireID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(ws1WireID)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(ws2WireID)),
		encodeWaylandMsg(ws2WireID, uint16(extWorkspaceHandleEvName), encodeStringPayload("2")),
		encodeWaylandMsg(ws2WireID, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload([]uint32{1, 0})),
		encodeWaylandMsg(ws2WireID, uint16(extWorkspaceHandleEvCapabilities), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1WorkspaceCapabilitiesActivate))),
		encodeWaylandMsg(groupWireID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(ws2WireID)),
	)
	dispatchN(t, c, 14)

	// Before done, snapshot must still be empty.
	if got := src.WorkspacesFor("DP-1"); len(got) != 0 {
		t.Fatalf("WorkspacesFor before done = %+v, want empty", got)
	}
	select {
	case <-src.Updates():
		t.Fatal("Updates signalled before manager.done")
	default:
	}

	// Send manager.done.
	writeWireEvents(t, sock, encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil))
	dispatchN(t, c, 1)

	select {
	case <-src.Updates():
	default:
		t.Fatal("Updates not signalled after manager.done")
	}

	got := src.WorkspacesFor("DP-1")
	if len(got) != 2 || got[0].Label() != "1" || !got[0].IsActive || got[1].Label() != "2" || got[1].IsActive {
		t.Fatalf("WorkspacesFor(DP-1) = %+v, want [1(active), 2(inactive)]", got)
	}
	if focused, ok := src.FocusedOutput(); !ok || focused != "DP-1" {
		t.Fatalf("FocusedOutput() = (%q, %v), want (DP-1, true)", focused, ok)
	}

	// Focus ws2: must emit exactly Activate(opcode 1) on ws2WireID followed by Commit(opcode 0) on mgrID.
	if err := src.Focus(got[1].ID); err != nil {
		t.Fatalf("Focus(ws2) = %v", err)
	}
	wire := drainSocket(t, sock)
	msgs := parseWireMessages(t, wire)
	if len(msgs) != 2 ||
		msgs[0].objectID != ws2WireID || msgs[0].opcode != 1 ||
		msgs[1].objectID != mgrID || msgs[1].opcode != 0 {
		t.Fatalf("Focus wire messages = %+v, want [Activate(%#x,1), Commit(%d,0)]", msgs, ws2WireID, mgrID)
	}

	// Remove ws2: must emit Destroy(opcode 0) on ws2WireID once and immediately reject Focus.
	writeWireEvents(t, sock, encodeWaylandMsg(ws2WireID, uint16(extWorkspaceHandleEvRemoved), nil))
	dispatchN(t, c, 1)

	wire = drainSocket(t, sock)
	msgs = parseWireMessages(t, wire)
	if countWireMsg(msgs, ws2WireID, extWorkspaceHandleReqDestroy) != 1 {
		t.Fatalf("ws2 destroy messages = %+v, want exactly 1 Destroy(%#x,0)", msgs, ws2WireID)
	}
	if err := src.Focus(got[1].ID); err == nil {
		t.Fatal("Focus succeeded on removed workspace handle")
	}
	if len(drainSocket(t, sock)) != 0 {
		t.Fatal("rejected Focus wrote unexpected Wayland bytes")
	}

	// Close must destroy remaining children once and send Stop(opcode 1) once.
	if err := src.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	wire = drainSocket(t, sock)
	msgs = parseWireMessages(t, wire)
	if countWireMsg(msgs, ws1WireID, extWorkspaceHandleReqDestroy) != 1 {
		t.Fatalf("ws1 destroy count = %d, want 1 (%+v)", countWireMsg(msgs, ws1WireID, extWorkspaceHandleReqDestroy), msgs)
	}
	if countWireMsg(msgs, groupWireID, extWorkspaceGroupReqDestroy) != 1 {
		t.Fatalf("group destroy count = %d, want 1 (%+v)", countWireMsg(msgs, groupWireID, extWorkspaceGroupReqDestroy), msgs)
	}
	if countWireMsg(msgs, mgrID, 1) != 1 {
		t.Fatalf("manager Stop count = %d, want 1 (%+v)", countWireMsg(msgs, mgrID, 1), msgs)
	}

	// Second Close is a no-op with zero extra wire requests.
	if err := src.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
	if len(drainSocket(t, sock)) != 0 {
		t.Fatal("second Close emitted duplicate Wayland requests")
	}
}

func TestWorkspaceDispatchPreservesCoalescedKeymapFD(t *testing.T) {
	sock := newTestWaylandSocket(t)
	reg := client.NewRegistry(sock.ctx)
	outProxy := client.NewOutput(sock.ctx)
	out := &Output{WL: outProxy, Name: 10, outputCore: outputCore{displayName: "DP-1", scale: 1}, ready: true}
	kbd := client.NewKeyboard(sock.ctx)

	c := &Client{
		ctx:              sock.ctx,
		registry:         reg,
		workspaceGlobals: []global{{name: 50, iface: "ext_workspace_manager_v1", version: 1}},
		Globals:          Globals{Outputs: []*Output{out}},
		outputEvents:     make(chan OutputEvent, 4),
		live:             true,
	}

	var gotKeymap []byte
	var gotKeymapFD = -1
	kbd.SetKeymapHandler(func(e client.KeyboardKeymapEvent) {
		gotKeymapFD = e.Fd
		if e.Fd >= 0 {
			f := os.NewFile(uintptr(e.Fd), "keymap")
			defer f.Close()
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				t.Errorf("seek keymap fd: %v", err)
				return
			}
			gotKeymap = make([]byte, e.Size)
			if _, err := io.ReadFull(f, gotKeymap); err != nil {
				t.Errorf("read keymap fd: %v", err)
			}
		}
	})

	src := c.WorkspaceSource().(*workspaceSource)
	mgrID := src.gen.manager.ID()
	_ = drainSocket(t, sock)

	const (
		groupWireID uint32 = 0xff000010
		wsWireID    uint32 = 0xff000011
	)
	writeWireEvents(t, sock,
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(groupWireID)),
		encodeWaylandMsg(groupWireID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outProxy.ID())),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsWireID)),
		encodeWaylandMsg(wsWireID, uint16(extWorkspaceHandleEvName), encodeStringPayload("code")),
		encodeWaylandMsg(groupWireID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsWireID)),
	)
	dispatchN(t, c, 5)

	// Create a real file descriptor containing keymap bytes and send it in a
	// single sendmsg batch coalesced with workspace.done (which arrives first
	// and therefore receives the SCM_RIGHTS control message on the wire).
	const keymapText = "xkb_keymap { /* test */ };\x00"
	keymapFile, err := os.CreateTemp(t.TempDir(), "keymap-*")
	if err != nil {
		t.Fatalf("create keymap temp file: %v", err)
	}
	defer keymapFile.Close()
	if _, err := keymapFile.WriteString(keymapText); err != nil {
		t.Fatalf("write keymap temp file: %v", err)
	}

	keymapPayload := make([]byte, 8)
	binary.NativeEndian.PutUint32(keymapPayload[0:4], uint32(client.KeyboardKeymapFormatXkbV1))
	binary.NativeEndian.PutUint32(keymapPayload[4:8], uint32(len(keymapText)))

	var batch []byte
	batch = append(batch, encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil)...)
	batch = append(batch, encodeWaylandMsg(kbd.ID(), 0, keymapPayload)...)

	oob := syscall.UnixRights(int(keymapFile.Fd()))
	if _, _, err := sock.server.WriteMsgUnix(batch, oob, nil); err != nil {
		t.Fatalf("WriteMsgUnix(workspace.done + keyboard.keymap): %v", err)
	}

	// Dispatch both messages: workspace.done commits the workspace snapshot
	// without closing the piggybacked FD, and keyboard.keymap receives the FD.
	dispatchN(t, c, 2)

	gotWS := src.WorkspacesFor("DP-1")
	if len(gotWS) != 1 || gotWS[0].Label() != "code" {
		t.Fatalf("WorkspacesFor(DP-1) = %+v, want [code]", gotWS)
	}
	if gotKeymapFD < 0 {
		t.Fatal("wl_keyboard.keymap received fd = -1; workspace dispatch discarded the keymap FD")
	}
	if string(gotKeymap) != keymapText {
		t.Fatalf("keymap payload = %q, want %q", string(gotKeymap), keymapText)
	}
	if len(c.pendingFDs) != 0 {
		t.Fatalf("pendingFDs remaining = %d, want 0", len(c.pendingFDs))
	}
}
