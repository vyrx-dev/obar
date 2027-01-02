package wl

import (
	"slices"
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	"github.com/vyrx-dev/obar/internal/wl/proto/extworkspace"
)

func newTestWorkspaceClient(t *testing.T, outputs ...string) (*Client, *testWaylandSocket, []*Output) {
	t.Helper()
	sock := newTestWaylandSocket(t)
	reg := client.NewRegistry(sock.ctx)
	outs := make([]*Output, len(outputs))
	for i, name := range outputs {
		p := client.NewOutput(sock.ctx)
		outs[i] = &Output{
			WL:          p,
			Name:        uint32(100 + i),
			outputCore:  outputCore{displayName: name, scale: 1},
			pendingCore: outputCore{displayName: name, scale: 1},
			emitted:     OutputInfo{DisplayName: name, Scale: 1},
			ready:       true,
		}
	}
	c := &Client{
		ctx:              sock.ctx,
		registry:         reg,
		workspaceGlobals: []global{{name: 50, iface: "ext_workspace_manager_v1", version: 1}},
		Globals:          Globals{Outputs: outs},
		outputEvents:     make(chan OutputEvent, 8),
		live:             true,
	}
	return c, sock, outs
}

func mustDrainUpdate(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	default:
		t.Fatal("expected Updates notification, got none")
	}
}

func mustNoUpdate(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
		t.Fatal("unexpected Updates notification")
	default:
	}
}

func TestWorkspaceAtomicBatchingAndDeduplication(t *testing.T) {
	c, sock, outs := newTestWorkspaceClient(t, "DP-1")
	src := c.WorkspaceSource().(*workspaceSource)
	mgrID := src.gen.manager.ID()
	_ = drainSocket(t, sock)

	const (
		grpID uint32 = 0xff000010
		ws1   uint32 = 0xff000011
		ws2   uint32 = 0xff000012
	)
	writeWireEvents(t, sock,
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(grpID)),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[0].WL.ID())),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(ws1)),
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvName), encodeStringPayload("web")),
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvState), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1StateActive))),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(ws1)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(ws2)),
		encodeWaylandMsg(ws2, uint16(extWorkspaceHandleEvName), encodeStringPayload("web")), // duplicate name
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(ws2)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 10)
	mustDrainUpdate(t, src.Updates())

	rows := src.WorkspacesFor("DP-1")
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].ID == rows[1].ID {
		t.Fatalf("duplicate workspace names shared canonical ID %d", rows[0].ID)
	}
	id1, id2 := rows[0].ID, rows[1].ID

	// Caller slice mutation must not alter published snapshot.
	rows[0].Output = "MUTATED"
	if got := src.WorkspacesFor("DP-1"); got[0].Output != "DP-1" {
		t.Fatalf("snapshot mutated through caller slice: %+v", got[0])
	}

	// Late protocol ID and capability changes + repeated identical done must not
	// change canonical ID or emit spurious updates.
	writeWireEvents(t, sock,
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvID), encodeStringPayload("stable-id-1")),
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvCapabilities), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1WorkspaceCapabilitiesActivate))),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 3)
	mustNoUpdate(t, src.Updates())
	if got := src.WorkspacesFor("DP-1"); got[0].ID != id1 || got[1].ID != id2 {
		t.Fatalf("canonical IDs changed after late protocol id: got [%d,%d], want [%d,%d]", got[0].ID, got[1].ID, id1, id2)
	}

	// Activation swap across two handles must publish atomically on done.
	writeWireEvents(t, sock,
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvState), encodeUint32Payload(0)),
		encodeWaylandMsg(ws2, uint16(extWorkspaceHandleEvState), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1StateActive))),
	)
	dispatchN(t, c, 2)
	mustNoUpdate(t, src.Updates())
	if got := src.WorkspacesFor("DP-1"); !got[0].IsActive || got[1].IsActive {
		t.Fatalf("partial activation swap leaked before done: %+v", got)
	}

	writeWireEvents(t, sock, encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil))
	dispatchN(t, c, 1)
	mustDrainUpdate(t, src.Updates())
	if got := src.WorkspacesFor("DP-1"); got[0].IsActive || !got[1].IsActive {
		t.Fatalf("post-done activation state = %+v, want [inactive, active]", got)
	}

	// Clicking an already-active workspace that omits ACTIVATE (as Hyprland
	// does) must succeed as a no-op without sending an activation request.
	_ = drainSocket(t, sock)
	if err := src.Focus(id2); err != nil {
		t.Fatalf("Focus(active without ACTIVATE) = %v, want nil", err)
	}
	if sent := drainSocket(t, sock); len(sent) != 0 {
		t.Fatalf("Focus on active workspace sent %d bytes, want 0", len(sent))
	}
	if err := src.Focus(id1); err != nil {
		t.Fatalf("Focus(inactive with ACTIVATE) = %v, want nil", err)
	}
}

func TestWorkspaceHiddenCoordinatesAndWireIDReuse(t *testing.T) {
	c, sock, outs := newTestWorkspaceClient(t, "DP-1")
	src := c.WorkspaceSource().(*workspaceSource)
	mgrID := src.gen.manager.ID()
	_ = drainSocket(t, sock)

	const (
		grpID uint32 = 0xff000020
		wsA   uint32 = 0xff000021
		wsB   uint32 = 0xff000022
		wsC   uint32 = 0xff000023
		wsD   uint32 = 0xff000024
	)
	writeWireEvents(t, sock,
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(grpID)),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[0].WL.ID())),
		// wsA: no coords, name "10:code"
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsA)),
		encodeWaylandMsg(wsA, uint16(extWorkspaceHandleEvName), encodeStringPayload("10:code")),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsA)),
		// wsB: coords [0, 1], name "b"
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsB)),
		encodeWaylandMsg(wsB, uint16(extWorkspaceHandleEvName), encodeStringPayload("b")),
		encodeWaylandMsg(wsB, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload([]uint32{0, 1})),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsB)),
		// wsC: coords [0] (shorter equal-prefix vector precedes [0,1]), name "c"
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsC)),
		encodeWaylandMsg(wsC, uint16(extWorkspaceHandleEvName), encodeStringPayload("c")),
		encodeWaylandMsg(wsC, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload([]uint32{0})),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsC)),
		// wsD: no coords, name "2:web", initially hidden
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsD)),
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvName), encodeStringPayload("2:web")),
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvState), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1StateHidden))),
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvCapabilities), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1WorkspaceCapabilitiesActivate))),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsD)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 19)
	mustDrainUpdate(t, src.Updates())

	got := src.WorkspacesFor("DP-1")
	labels := make([]string, len(got))
	for i, w := range got {
		labels[i] = w.Label()
	}
	if !slices.Equal(labels, []string{"c", "b", "10:code"}) {
		t.Fatalf("sorted labels = %q, want [c b 10:code]", labels)
	}
	// Hidden workspace must reject Focus even with activate capability.
	hiddenID := src.gen.handles[wsD].id
	if err := src.Focus(hiddenID); err == nil {
		t.Fatal("Focus succeeded on hidden workspace")
	}

	// Unhide wsD and clear coordinates on wsB & wsC -> natural name order takes over.
	writeWireEvents(t, sock,
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvState), encodeUint32Payload(0)),
		encodeWaylandMsg(wsB, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload(nil)),
		encodeWaylandMsg(wsC, uint16(extWorkspaceHandleEvCoordinates), encodeUint32ArrayPayload(nil)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 4)
	mustDrainUpdate(t, src.Updates())

	got = src.WorkspacesFor("DP-1")
	labels = labels[:0]
	for _, w := range got {
		labels = append(labels, w.Label())
	}
	if !slices.Equal(labels, []string{"2:web", "10:code", "b", "c"}) {
		t.Fatalf("after clearing coords labels = %q, want [2:web 10:code b c]", labels)
	}

	// Remove wsD then reuse its wire ID -> must allocate a brand-new canonical ID.
	writeWireEvents(t, sock,
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvRemoved), nil),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(wsD)),
		encodeWaylandMsg(wsD, uint16(extWorkspaceHandleEvName), encodeStringPayload("reused")),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(wsD)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 5)
	mustDrainUpdate(t, src.Updates())

	newID := src.gen.handles[wsD].id
	if newID <= hiddenID {
		t.Fatalf("wire ID reuse got canonical ID %d, want > %d", newID, hiddenID)
	}
}

func TestWorkspaceSharedGroupOutputsLateNameAndRemoval(t *testing.T) {
	c, sock, outs := newTestWorkspaceClient(t, "", "HDMI-A-1")
	src := c.WorkspaceSource().(*workspaceSource)
	mgrID := src.gen.manager.ID()
	_ = drainSocket(t, sock)

	const (
		grpID uint32 = 0xff000030
		ws1   uint32 = 0xff000031
	)
	writeWireEvents(t, sock,
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(grpID)),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[0].WL.ID())),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[1].WL.ID())),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(ws1)),
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvName), encodeStringPayload("shared")),
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvState), encodeUint32Payload(uint32(extworkspace.ExtWorkspaceHandleV1StateActive))),
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(ws1)),
		encodeWaylandMsg(mgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 8)
	mustDrainUpdate(t, src.Updates())

	// Multiple live outputs -> FocusedOutput must report false.
	if out, ok := src.FocusedOutput(); ok {
		t.Fatalf("FocusedOutput with 2 outputs = (%q, true), want (\"\", false)", out)
	}
	// Shared workspace appears once in WorkspacesAll.
	if all := src.WorkspacesAll(); len(all) != 1 || all[0].Output != "HDMI-A-1" {
		t.Fatalf("WorkspacesAll() = %+v, want 1 row with HDMI-A-1", all)
	}

	// Start an incomplete pending batch (rename to "pending" without done),
	// then deliver a late wl_output.name on outs[0]. Reprojection must use the
	// committed name "shared", never leaking "pending".
	writeWireEvents(t, sock,
		encodeWaylandMsg(ws1, uint16(extWorkspaceHandleEvName), encodeStringPayload("pending")),
	)
	dispatchN(t, c, 1)

	outs[0].mu.Lock()
	outs[0].pendingCore.displayName = "DP-1"
	outs[0].mu.Unlock()
	c.outputDone(outs[0])
	mustDrainUpdate(t, src.Updates())

	dpRows := src.WorkspacesFor("DP-1")
	hdmiRows := src.WorkspacesFor("HDMI-A-1")
	if len(dpRows) != 1 || dpRows[0].Label() != "shared" || len(hdmiRows) != 1 || hdmiRows[0].ID != dpRows[0].ID {
		t.Fatalf("late output name reprojection: DP-1=%+v HDMI-A-1=%+v", dpRows, hdmiRows)
	}
	// Representative output in WorkspacesAll is lexicographically first ("DP-1").
	if all := src.WorkspacesAll(); len(all) != 1 || all[0].Output != "DP-1" {
		t.Fatalf("WorkspacesAll after late name = %+v, want 1 row with DP-1", all)
	}

	// Remove HDMI-A-1 before output_leave arrives.
	c.WlLock()
	c.removeOutputLocked(outs[1])
	src.onOutputRemovedLocked(outs[1])
	c.WlUnlock()
	mustDrainUpdate(t, src.Updates())

	if got := src.WorkspacesFor("HDMI-A-1"); len(got) != 0 {
		t.Fatalf("removed output still has rows: %+v", got)
	}
	// Now only DP-1 remains live with an active workspace -> FocusedOutput is DP-1.
	if out, ok := src.FocusedOutput(); !ok || out != "DP-1" {
		t.Fatalf("FocusedOutput after shrinking to 1 output = (%q, %v), want (DP-1, true)", out, ok)
	}
	// Late output_leave for the removed output proxy must not panic.
	writeWireEvents(t, sock,
		encodeWaylandMsg(grpID, uint16(extWorkspaceGroupEvOutputLeave), encodeUint32Payload(outs[1].WL.ID())),
	)
	dispatchN(t, c, 1)
}

func TestWorkspaceManagerFinishedAndReadvertisedGeneration(t *testing.T) {
	c, sock, outs := newTestWorkspaceClient(t, "DP-1")
	src := c.WorkspaceSource().(*workspaceSource)
	oldMgrID := src.gen.manager.ID()
	_ = drainSocket(t, sock)

	const (
		oldGrp uint32 = 0xff000040
		oldWS  uint32 = 0xff000041
		newGrp uint32 = 0xff000042
		newWS  uint32 = 0xff000043
	)
	writeWireEvents(t, sock,
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(oldGrp)),
		encodeWaylandMsg(oldGrp, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[0].WL.ID())),
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(oldWS)),
		encodeWaylandMsg(oldWS, uint16(extWorkspaceHandleEvName), encodeStringPayload("old")),
		encodeWaylandMsg(oldGrp, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(oldWS)),
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 6)
	mustDrainUpdate(t, src.Updates())
	oldID := src.WorkspacesFor("DP-1")[0].ID

	// Simulate global_remove for the old manager, then immediate re-advertisement
	// BEFORE the old manager emits finished.
	c.WlLock()
	if !src.onGlobalRemoveLocked(50) {
		t.Fatal("onGlobalRemoveLocked did not match active manager global")
	}
	src.onGlobalAdvertisedLocked(global{name: 51, iface: "ext_workspace_manager_v1", version: 1})
	newMgrID := src.gen.manager.ID()
	c.WlUnlock()
	mustDrainUpdate(t, src.Updates())
	if got := src.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("WorkspacesAll after global_remove = %+v, want empty", got)
	}
	_ = drainSocket(t, sock)

	// Late event on old retiring manager + finished must not pollute new gen.
	writeWireEvents(t, sock,
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(0xff000099)),
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvDone), nil),
		encodeWaylandMsg(oldMgrID, uint16(extWorkspaceManagerEvFinished), nil),
		encodeWaylandMsg(newMgrID, uint16(extWorkspaceManagerEvWorkspaceGroup), encodeUint32Payload(newGrp)),
		encodeWaylandMsg(newGrp, uint16(extWorkspaceGroupEvOutputEnter), encodeUint32Payload(outs[0].WL.ID())),
		encodeWaylandMsg(newMgrID, uint16(extWorkspaceManagerEvWorkspace), encodeUint32Payload(newWS)),
		encodeWaylandMsg(newWS, uint16(extWorkspaceHandleEvName), encodeStringPayload("fresh")),
		encodeWaylandMsg(newGrp, uint16(extWorkspaceGroupEvWorkspaceEnter), encodeUint32Payload(newWS)),
		encodeWaylandMsg(newMgrID, uint16(extWorkspaceManagerEvDone), nil),
	)
	dispatchN(t, c, 9)
	mustDrainUpdate(t, src.Updates())

	got := src.WorkspacesFor("DP-1")
	if len(got) != 1 || got[0].Label() != "fresh" || got[0].ID <= oldID {
		t.Fatalf("post-readvertise rows = %+v, want single 'fresh' with ID > %d", got, oldID)
	}
	if len(src.retiring) != 0 {
		t.Fatalf("retiring generations = %d, want 0 after finished", len(src.retiring))
	}

	// Direct manager.finished on active generation clears snapshot and proxies.
	writeWireEvents(t, sock, encodeWaylandMsg(newMgrID, uint16(extWorkspaceManagerEvFinished), nil))
	dispatchN(t, c, 1)
	mustDrainUpdate(t, src.Updates())
	if got := src.WorkspacesAll(); len(got) != 0 {
		t.Fatalf("WorkspacesAll after manager.finished = %+v, want empty", got)
	}
	if src.gen != nil {
		t.Fatal("active generation not cleared after manager.finished")
	}
}

func TestStartupRoundtripWorkspaceGlobalTracking(t *testing.T) {
	t.Run("advertised during second startup roundtrip stays lazy until WorkspaceSource", func(t *testing.T) {
		sock := newTestWaylandSocket(t)
		disp := client.NewDisplay(sock.ctx)
		c := &Client{
			display:      disp,
			ctx:          sock.ctx,
			outputEvents: make(chan OutputEvent, 4),
		}
		if err := c.bindRegistry(); err != nil {
			t.Fatalf("bindRegistry: %v", err)
		}
		_ = drainSocket(t, sock)

		// Roundtrip 1 advertises only core globals (no ext_workspace_manager_v1 yet).
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(1, "wl_compositor", 4))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(2, "wl_shm", 1))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(3, "zwlr_layer_shell_v1", 4))
		if err := c.resolveGlobals(); err != nil {
			t.Fatalf("resolveGlobals: %v", err)
		}
		_ = drainSocket(t, sock)

		// During Roundtrip 2, c.live is still false and c.pending was already cleared.
		if c.live {
			t.Fatal("expected c.live == false during second startup roundtrip")
		}
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(40, "ext_workspace_manager_v1", 1))
		if len(drainSocket(t, sock)) != 0 {
			t.Fatal("ext_workspace_manager_v1 was eagerly bound during startup")
		}
		c.live = true

		src := c.WorkspaceSource()
		if src == nil {
			t.Fatal("WorkspaceSource() returned nil after roundtrip-2 advertisement")
		}
		wsSrc := src.(*workspaceSource)
		if wsSrc.gen == nil || wsSrc.gen.global != 40 {
			t.Fatalf("bound workspace global = %+v, want name 40", wsSrc.gen)
		}
	})

	t.Run("replaced during second startup roundtrip binds replacement global", func(t *testing.T) {
		sock := newTestWaylandSocket(t)
		disp := client.NewDisplay(sock.ctx)
		c := &Client{
			display:      disp,
			ctx:          sock.ctx,
			outputEvents: make(chan OutputEvent, 4),
		}
		if err := c.bindRegistry(); err != nil {
			t.Fatalf("bindRegistry: %v", err)
		}
		_ = drainSocket(t, sock)

		// Roundtrip 1 advertises core globals + initial workspace manager 40.
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(1, "wl_compositor", 4))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(2, "wl_shm", 1))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(3, "zwlr_layer_shell_v1", 4))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(40, "ext_workspace_manager_v1", 1))
		if err := c.resolveGlobals(); err != nil {
			t.Fatalf("resolveGlobals: %v", err)
		}
		_ = drainSocket(t, sock)

		// Roundtrip 2 (c.live still false) removes 40 and advertises 41.
		c.registry.Dispatch(1, -1, encodeUint32Payload(40))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(41, "ext_workspace_manager_v1", 1))
		if len(drainSocket(t, sock)) != 0 {
			t.Fatal("ext_workspace_manager_v1 was eagerly bound during startup replacement")
		}
		c.live = true

		src := c.WorkspaceSource()
		if src == nil {
			t.Fatal("WorkspaceSource() returned nil after roundtrip-2 replacement")
		}
		wsSrc := src.(*workspaceSource)
		if wsSrc.gen == nil || wsSrc.gen.global != 41 {
			t.Fatalf("bound workspace global = %+v, want name 41", wsSrc.gen)
		}
	})

	t.Run("removed during first startup roundtrip is not bound", func(t *testing.T) {
		sock := newTestWaylandSocket(t)
		disp := client.NewDisplay(sock.ctx)
		c := &Client{
			display:      disp,
			ctx:          sock.ctx,
			outputEvents: make(chan OutputEvent, 4),
		}
		if err := c.bindRegistry(); err != nil {
			t.Fatalf("bindRegistry: %v", err)
		}
		_ = drainSocket(t, sock)

		c.registry.Dispatch(0, -1, encodeRegistryGlobal(1, "wl_compositor", 4))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(2, "wl_shm", 1))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(3, "zwlr_layer_shell_v1", 4))
		c.registry.Dispatch(0, -1, encodeRegistryGlobal(40, "ext_workspace_manager_v1", 1))
		c.registry.Dispatch(1, -1, encodeUint32Payload(40))
		if err := c.resolveGlobals(); err != nil {
			t.Fatalf("resolveGlobals: %v", err)
		}
		c.live = true

		if src := c.WorkspaceSource(); src != nil {
			t.Fatalf("WorkspaceSource() = %T, want nil after startup removal", src)
		}
	})
}

func encodeRegistryGlobal(name uint32, iface string, version uint32) []byte {
	var buf []byte
	buf = append(buf, encodeUint32Payload(name)...)
	buf = append(buf, encodeStringPayload(iface)...)
	buf = append(buf, encodeUint32Payload(version)...)
	return buf
}
