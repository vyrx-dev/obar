package wl

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/wl/proto/extworkspace"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

var _ workspaces.Source = (*workspaceSource)(nil)

// workspaceSource implements workspaces.Source using ext_workspace_manager_v1
// directly inside Client.Dispatch() with zero extra goroutines, sockets, or
// timers.
//
// Locking invariants:
//   - All wire dispatch, pending-state mutation, manager bind/teardown, and
//     Focus requests run under Client.WlLock().
//   - WorkspacesFor, WorkspacesAll, and FocusedOutput read only the atomic
//     snapshot pointer and never acquire WlLock(), preventing deadlocks when
//     bar painting runs under WlLock().
type workspaceSource struct {
	client *Client

	gen      *workspaceManagerGen
	retiring []*workspaceManagerGen

	nextID       uint64
	closed       bool
	lastFocusErr string

	committed *workspaceState
	snapshot  atomic.Pointer[workspaceSnapshot]
	updates   chan struct{}
}

type workspaceManagerGen struct {
	manager  *extworkspace.ExtWorkspaceManagerV1
	global   uint32
	stopping bool

	groups  map[uint32]*workspaceGroup
	handles map[uint32]*workspaceHandle
	byID    map[uint64]*workspaceHandle
}

type workspaceGroup struct {
	proxy     *extworkspace.ExtWorkspaceGroupHandleV1
	outputs   map[*Output]struct{}
	destroyed bool
}

type workspaceHandle struct {
	proxy       *extworkspace.ExtWorkspaceHandleV1
	id          uint64
	protocolID  string
	name        string
	coordinates []uint32
	state       uint32
	caps        uint32
	group       *workspaceGroup
	removed     bool
	destroyed   bool
}

type workspaceState struct {
	entries    []committedWorkspace
	visibleIDs map[uint64]struct{}
}

type committedWorkspace struct {
	id          uint64
	name        string
	coordinates []uint32
	state       uint32
	outputs     []*Output
}

type workspaceSnapshot struct {
	byOutput map[string][]workspaces.Workspace
	all      []workspaces.Workspace
	focused  string
}

// WorkspaceSource binds ext_workspace_manager_v1 lazily on first call and
// returns a workspaces.Source backed by this Wayland connection. Returns nil
// when the compositor did not advertise ext_workspace_manager_v1 or binding
// fails.
func (c *Client) WorkspaceSource() workspaces.Source {
	if c == nil {
		return nil
	}
	c.WlLock()
	defer c.WlUnlock()

	if c.workspaces != nil {
		return c.workspaces
	}
	if c.workspaceGlobal.name == 0 {
		return nil
	}

	s := newWorkspaceSource(c)
	if err := s.bindLocked(c.workspaceGlobal); err != nil {
		fmt.Fprintf(os.Stderr, "obar: bind ext_workspace_manager_v1: %v\n", err)
		return nil
	}
	c.workspaces = s
	return s
}

func newWorkspaceSource(c *Client) *workspaceSource {
	s := &workspaceSource{
		client:  c,
		updates: make(chan struct{}, 1),
	}
	s.snapshot.Store(&workspaceSnapshot{})
	return s
}

func (s *workspaceSource) bindLocked(g global) error {
	mgr := extworkspace.NewExtWorkspaceManagerV1(s.client.ctx)
	if err := bind(s.client.ctx, s.client.registry, g.name, g.iface, min(g.version, 1), mgr); err != nil {
		_ = mgr.Destroy()
		return err
	}
	s.gen = &workspaceManagerGen{
		manager: mgr,
		global:  g.name,
		groups:  make(map[uint32]*workspaceGroup),
		handles: make(map[uint32]*workspaceHandle),
		byID:    make(map[uint64]*workspaceHandle),
	}
	return nil
}

func (s *workspaceSource) Updates() <-chan struct{} {
	return s.updates
}

func (s *workspaceSource) WorkspacesFor(output string) []workspaces.Workspace {
	snap := s.snapshot.Load()
	if snap == nil || output == "" {
		return nil
	}
	return cloneWorkspaces(snap.byOutput[output])
}

func (s *workspaceSource) WorkspacesAll() []workspaces.Workspace {
	snap := s.snapshot.Load()
	if snap == nil {
		return nil
	}
	return cloneWorkspaces(snap.all)
}

func cloneWorkspaces(src []workspaces.Workspace) []workspaces.Workspace {
	if len(src) == 0 {
		return nil
	}
	out := make([]workspaces.Workspace, len(src))
	for i, w := range src {
		if w.Name != nil {
			name := *w.Name
			w.Name = &name
		}
		out[i] = w
	}
	return out
}

func (s *workspaceSource) FocusedOutput() (string, bool) {
	snap := s.snapshot.Load()
	if snap == nil || snap.focused == "" {
		return "", false
	}
	return snap.focused, true
}

// SyncFocus reports that Focus writes directly to the existing Wayland socket
// without blocking on a separate IPC dial, so callers can invoke it directly
// on the main loop without spawning a goroutine.
func (s *workspaceSource) SyncFocus() bool {
	return true
}

func (s *workspaceSource) Focus(id uint64) error {
	s.client.WlLock()
	defer s.client.WlUnlock()

	err := s.focusLocked(id)
	if err != nil {
		if msg := err.Error(); msg != s.lastFocusErr {
			s.lastFocusErr = msg
			fmt.Fprintf(os.Stderr, "obar: wayland focus workspace: %v\n", err)
		}
		return err
	}
	s.lastFocusErr = ""
	return nil
}

func (s *workspaceSource) focusLocked(id uint64) error {
	if s.closed || s.gen == nil || s.gen.stopping || s.gen.manager == nil || s.committed == nil {
		return fmt.Errorf("workspace manager unavailable")
	}
	if _, visible := s.committed.visibleIDs[id]; !visible {
		return fmt.Errorf("workspace %d is not visible", id)
	}
	h, ok := s.gen.byID[id]
	if !ok || h.removed || h.destroyed || h.group == nil {
		return fmt.Errorf("workspace %d is no longer available", id)
	}
	if h.state&uint32(extworkspace.ExtWorkspaceHandleV1StateHidden) != 0 {
		return fmt.Errorf("workspace %d is hidden", id)
	}
	if h.caps&uint32(extworkspace.ExtWorkspaceHandleV1WorkspaceCapabilitiesActivate) == 0 {
		return fmt.Errorf("workspace %d does not support activation", id)
	}
	if err := h.proxy.Activate(); err != nil {
		return err
	}
	return s.gen.manager.Commit()
}

func (s *workspaceSource) Close() error {
	s.client.WlLock()
	defer s.client.WlUnlock()

	if s.closed {
		return nil
	}
	s.closed = true
	s.committed = nil
	s.publishSnapshotLocked(&workspaceSnapshot{}, false)
	if s.gen != nil {
		s.retireActiveLocked(true)
	}
	return nil
}

// onGlobalAdvertisedLocked handles a late or re-advertised
// ext_workspace_manager_v1 global when the generic backend is active.
func (s *workspaceSource) onGlobalAdvertisedLocked(g global) {
	if s.closed || s.gen != nil {
		return
	}
	if err := s.bindLocked(g); err != nil {
		fmt.Fprintf(os.Stderr, "obar: rebind ext_workspace_manager_v1: %v\n", err)
	}
}

// onGlobalRemoveLocked handles wl_registry.global_remove for the active
// ext_workspace_manager_v1 global.
func (s *workspaceSource) onGlobalRemoveLocked(name uint32) bool {
	if s.gen != nil && s.gen.global == name {
		s.committed = nil
		s.publishSnapshotLocked(&workspaceSnapshot{}, true)
		s.retireActiveLocked(true)
		return true
	}
	return false
}

// onOutputUpdatedLocked reprojects the last committed workspace state when an
// output changes name or readiness without publishing partial pending state.
func (s *workspaceSource) onOutputUpdatedLocked() {
	if s.closed || s.committed == nil {
		return
	}
	s.reprojectCommittedLocked()
}

// onOutputRemovedLocked strips a removed output from pending and committed
// associations before its wl_output proxy is released.
func (s *workspaceSource) onOutputRemovedLocked(out *Output) {
	if out == nil {
		return
	}
	if s.gen != nil {
		for _, grp := range s.gen.groups {
			delete(grp.outputs, out)
		}
	}
	if s.committed != nil {
		filtered := s.committed.entries[:0]
		visibleIDs := make(map[uint64]struct{}, len(s.committed.entries))
		for _, entry := range s.committed.entries {
			kept := make([]*Output, 0, len(entry.outputs))
			for _, o := range entry.outputs {
				if o != out {
					kept = append(kept, o)
				}
			}
			if len(kept) == 0 {
				continue
			}
			entry.outputs = kept
			filtered = append(filtered, entry)
			visibleIDs[entry.id] = struct{}{}
		}
		s.committed.entries = filtered
		s.committed.visibleIDs = visibleIDs
		if !s.closed {
			s.reprojectCommittedLocked()
		}
	}
}

func (s *workspaceSource) retireActiveLocked(sendStop bool) {
	g := s.gen
	s.gen = nil
	if g == nil {
		return
	}
	g.destroyChildrenLocked(s)
	if sendStop && !g.stopping && g.manager != nil {
		g.stopping = true
		_ = g.manager.Stop()
	}
	s.retiring = append(s.retiring, g)
}

func (g *workspaceManagerGen) destroyGroupLocked(s *workspaceSource, wireID uint32, grp *workspaceGroup) {
	delete(g.groups, wireID)
	for _, h := range g.handles {
		if h.group == grp {
			h.group = nil
		}
	}
	if !grp.destroyed {
		grp.destroyed = true
		_ = sendEmptyRequest(s.client.ctx, grp.proxy.ID(), extWorkspaceGroupReqDestroy)
	}
}

func (g *workspaceManagerGen) destroyHandleLocked(s *workspaceSource, wireID uint32, h *workspaceHandle) {
	h.removed = true
	h.group = nil
	delete(g.handles, wireID)
	delete(g.byID, h.id)
	if !h.destroyed {
		h.destroyed = true
		_ = sendEmptyRequest(s.client.ctx, h.proxy.ID(), extWorkspaceHandleReqDestroy)
	}
}

func (g *workspaceManagerGen) destroyChildrenLocked(s *workspaceSource) {
	for wireID, h := range g.handles {
		g.destroyHandleLocked(s, wireID, h)
	}
	for wireID, grp := range g.groups {
		g.destroyGroupLocked(s, wireID, grp)
	}
}

func (s *workspaceSource) finishGenLocked(g *workspaceManagerGen, active bool) {
	g.destroyChildrenLocked(s)
	if g.manager != nil {
		_ = g.manager.Destroy()
		g.manager = nil
	}
	if active {
		s.gen = nil
		s.committed = nil
		s.publishSnapshotLocked(&workspaceSnapshot{}, !s.closed)
		return
	}
	for i, r := range s.retiring {
		if r == g {
			s.retiring = append(s.retiring[:i], s.retiring[i+1:]...)
			break
		}
	}
}

// dispatchLocked intercepts events addressed to active or retiring
// ext_workspace_v1 managers, groups, and workspace handles.
// Must be called with s.client.WlLock() held.
func (s *workspaceSource) dispatchLocked(senderID, opcode uint32, fd int, data []byte) bool {
	if s.gen != nil && s.dispatchGenLocked(s.gen, true, senderID, opcode, fd, data) {
		return true
	}
	for _, r := range s.retiring {
		if s.dispatchGenLocked(r, false, senderID, opcode, fd, data) {
			return true
		}
	}
	return false
}

func (s *workspaceSource) dispatchGenLocked(g *workspaceManagerGen, active bool, senderID, opcode uint32, fd int, data []byte) bool {
	if g.manager != nil && senderID == g.manager.ID() {
		closeUnexpectedFD(fd)
		s.dispatchManagerEventLocked(g, active, opcode, data)
		return true
	}
	if grp, ok := g.groups[senderID]; ok {
		closeUnexpectedFD(fd)
		s.dispatchGroupEventLocked(g, active, senderID, grp, opcode, data)
		return true
	}
	if h, ok := g.handles[senderID]; ok {
		closeUnexpectedFD(fd)
		s.dispatchHandleEventLocked(g, active, senderID, h, opcode, data)
		return true
	}
	return false
}

func (s *workspaceSource) dispatchManagerEventLocked(g *workspaceManagerGen, active bool, opcode uint32, data []byte) {
	switch opcode {
	case extWorkspaceManagerEvWorkspaceGroup:
		serverID, ok := decodeUint32Arg(data)
		if !ok || serverID == 0 {
			return
		}
		if !active || g.stopping || s.closed {
			_ = sendEmptyRequest(s.client.ctx, serverID, extWorkspaceGroupReqDestroy)
			return
		}
		if _, exists := g.groups[serverID]; exists {
			return
		}
		proxy := &extworkspace.ExtWorkspaceGroupHandleV1{}
		proxy.SetContext(s.client.ctx)
		proxy.SetID(serverID)
		g.groups[serverID] = &workspaceGroup{
			proxy:   proxy,
			outputs: make(map[*Output]struct{}),
		}
	case extWorkspaceManagerEvWorkspace:
		serverID, ok := decodeUint32Arg(data)
		if !ok || serverID == 0 {
			return
		}
		if !active || g.stopping || s.closed {
			_ = sendEmptyRequest(s.client.ctx, serverID, extWorkspaceHandleReqDestroy)
			return
		}
		if _, exists := g.handles[serverID]; exists {
			return
		}
		proxy := &extworkspace.ExtWorkspaceHandleV1{}
		proxy.SetContext(s.client.ctx)
		proxy.SetID(serverID)
		s.nextID++
		h := &workspaceHandle{
			proxy: proxy,
			id:    s.nextID,
		}
		g.handles[serverID] = h
		g.byID[h.id] = h
	case extWorkspaceManagerEvDone:
		if !active || g.stopping || s.closed {
			return
		}
		s.commitActiveLocked(g)
	case extWorkspaceManagerEvFinished:
		s.finishGenLocked(g, active)
	}
}

func (s *workspaceSource) dispatchGroupEventLocked(g *workspaceManagerGen, active bool, wireID uint32, grp *workspaceGroup, opcode uint32, data []byte) {
	if !active || g.stopping || s.closed {
		if opcode == extWorkspaceGroupEvRemoved {
			g.destroyGroupLocked(s, wireID, grp)
		}
		return
	}
	switch opcode {
	case extWorkspaceGroupEvCapabilities:
		// Group capabilities (e.g. create_workspace) are not used by obar.
	case extWorkspaceGroupEvOutputEnter:
		outID, ok := decodeUint32Arg(data)
		if !ok || outID == 0 {
			return
		}
		if out := s.client.findOutputByProxyID(outID); out != nil {
			grp.outputs[out] = struct{}{}
		}
	case extWorkspaceGroupEvOutputLeave:
		outID, ok := decodeUint32Arg(data)
		if !ok || outID == 0 {
			return
		}
		if out := s.client.findOutputByProxyID(outID); out != nil {
			delete(grp.outputs, out)
		}
	case extWorkspaceGroupEvWorkspaceEnter:
		wsID, ok := decodeUint32Arg(data)
		if !ok || wsID == 0 {
			return
		}
		if h, ok := g.handles[wsID]; ok && !h.removed {
			h.group = grp
		}
	case extWorkspaceGroupEvWorkspaceLeave:
		wsID, ok := decodeUint32Arg(data)
		if !ok || wsID == 0 {
			return
		}
		if h, ok := g.handles[wsID]; ok && h.group == grp {
			h.group = nil
		}
	case extWorkspaceGroupEvRemoved:
		g.destroyGroupLocked(s, wireID, grp)
	}
}

func (s *workspaceSource) dispatchHandleEventLocked(g *workspaceManagerGen, active bool, wireID uint32, h *workspaceHandle, opcode uint32, data []byte) {
	if !active || g.stopping || s.closed {
		if opcode == extWorkspaceHandleEvRemoved {
			g.destroyHandleLocked(s, wireID, h)
		}
		return
	}
	switch opcode {
	case extWorkspaceHandleEvID:
		if id, ok := decodeStringArg(data); ok {
			h.protocolID = id
		}
	case extWorkspaceHandleEvName:
		if name, ok := decodeStringArg(data); ok {
			h.name = name
		}
	case extWorkspaceHandleEvCoordinates:
		if coords, ok := decodeUint32ArrayArg(data); ok {
			h.coordinates = coords
		}
	case extWorkspaceHandleEvState:
		if state, ok := decodeUint32Arg(data); ok {
			h.state = state
		}
	case extWorkspaceHandleEvCapabilities:
		if caps, ok := decodeUint32Arg(data); ok {
			h.caps = caps
		}
	case extWorkspaceHandleEvRemoved:
		g.destroyHandleLocked(s, wireID, h)
	}
}

func (s *workspaceSource) commitActiveLocked(g *workspaceManagerGen) {
	entries := make([]committedWorkspace, 0, len(g.handles))
	visibleIDs := make(map[uint64]struct{}, len(g.handles))
	for _, h := range g.handles {
		if h.removed || h.group == nil {
			continue
		}
		if h.state&uint32(extworkspace.ExtWorkspaceHandleV1StateHidden) != 0 {
			continue
		}
		if len(h.group.outputs) == 0 {
			continue
		}
		outputs := make([]*Output, 0, len(h.group.outputs))
		for out := range h.group.outputs {
			outputs = append(outputs, out)
		}
		var coords []uint32
		if len(h.coordinates) > 0 {
			coords = make([]uint32, len(h.coordinates))
			copy(coords, h.coordinates)
		}
		entries = append(entries, committedWorkspace{
			id:          h.id,
			name:        h.name,
			coordinates: coords,
			state:       h.state,
			outputs:     outputs,
		})
		visibleIDs[h.id] = struct{}{}
	}
	s.committed = &workspaceState{
		entries:    entries,
		visibleIDs: visibleIDs,
	}
	s.reprojectCommittedLocked()
}

func (s *workspaceSource) reprojectCommittedLocked() {
	if s.committed == nil {
		s.publishSnapshotLocked(&workspaceSnapshot{}, true)
		return
	}

	// Collect current display names for all outputs referenced by committed
	// entries and count total live outputs for honest FocusedOutput semantics.
	liveOutputs := s.client.OutputsSnapshot()
	outputNames := make(map[*Output]string, len(liveOutputs))
	for _, out := range liveOutputs {
		outputNames[out] = out.Snapshot().DisplayName
	}
	nameFor := func(out *Output) string {
		if name, ok := outputNames[out]; ok {
			return name
		}
		name := out.Snapshot().DisplayName
		outputNames[out] = name
		return name
	}

	rawByOutput := make(map[string][]committedWorkspace)
	type repEntry struct {
		output string
		entry  committedWorkspace
	}
	allEntries := make([]repEntry, 0, len(s.committed.entries))

	for _, entry := range s.committed.entries {
		seenNames := make(map[string]struct{}, len(entry.outputs))
		repName := ""
		hasNamed := false
		for _, out := range entry.outputs {
			name := nameFor(out)
			if name == "" {
				continue
			}
			if _, dup := seenNames[name]; !dup {
				seenNames[name] = struct{}{}
				rawByOutput[name] = append(rawByOutput[name], entry)
			}
			if !hasNamed || name < repName {
				repName = name
				hasNamed = true
			}
		}
		allEntries = append(allEntries, repEntry{output: repName, entry: entry})
	}

	byOutput := make(map[string][]workspaces.Workspace, len(rawByOutput))
	for name, list := range rawByOutput {
		sort.Slice(list, func(i, j int) bool {
			return compareCommittedWorkspaces(list[i], list[j])
		})
		rows := make([]workspaces.Workspace, len(list))
		for i, entry := range list {
			rows[i] = buildCanonicalWorkspace(entry, name, i+1)
		}
		byOutput[name] = rows
	}

	sort.Slice(allEntries, func(i, j int) bool {
		if allEntries[i].output != allEntries[j].output {
			return allEntries[i].output < allEntries[j].output
		}
		return compareCommittedWorkspaces(allEntries[i].entry, allEntries[j].entry)
	})
	allRows := make([]workspaces.Workspace, len(allEntries))
	idxByRep := make(map[string]int, len(byOutput)+1)
	for i, item := range allEntries {
		idxByRep[item.output]++
		allRows[i] = buildCanonicalWorkspace(item.entry, item.output, idxByRep[item.output])
	}

	focused := ""
	if len(liveOutputs) == 1 {
		soleName := outputNames[liveOutputs[0]]
		if soleName != "" {
			for _, ws := range byOutput[soleName] {
				if ws.IsActive {
					focused = soleName
					break
				}
			}
		}
	}

	next := &workspaceSnapshot{
		byOutput: byOutput,
		all:      allRows,
		focused:  focused,
	}
	s.publishSnapshotLocked(next, true)
}

func buildCanonicalWorkspace(entry committedWorkspace, output string, idx int) workspaces.Workspace {
	var namePtr *string
	if entry.name != "" {
		nameCopy := entry.name
		namePtr = &nameCopy
	}
	return workspaces.Workspace{
		ID:        entry.id,
		Idx:       idx,
		Name:      namePtr,
		Output:    output,
		IsUrgent:  entry.state&uint32(extworkspace.ExtWorkspaceHandleV1StateUrgent) != 0,
		IsActive:  entry.state&uint32(extworkspace.ExtWorkspaceHandleV1StateActive) != 0,
		IsFocused: false,
	}
}

// compareCommittedWorkspaces defines a strict total order within an output:
// 1. Workspaces with coordinates precede those without.
// 2. Coordinate vectors compare lexicographically (shorter prefix first).
// 3. Non-empty names precede empty names, compared with NaturalLess.
// 4. Monotonic creation ID breaks all remaining ties.
func compareCommittedWorkspaces(a, b committedWorkspace) bool {
	aHasCoords := len(a.coordinates) > 0
	bHasCoords := len(b.coordinates) > 0
	if aHasCoords != bHasCoords {
		return aHasCoords
	}
	if aHasCoords {
		if cmp := slices.Compare(a.coordinates, b.coordinates); cmp != 0 {
			return cmp < 0
		}
	}
	aHasName := a.name != ""
	bHasName := b.name != ""
	if aHasName != bHasName {
		return aHasName
	}
	if aHasName && a.name != b.name {
		return workspaces.NaturalLess(a.name, b.name)
	}
	return a.id < b.id
}

func (s *workspaceSource) publishSnapshotLocked(next *workspaceSnapshot, notify bool) {
	prev := s.snapshot.Load()
	if workspaceSnapshotsEqual(prev, next) {
		return
	}
	s.snapshot.Store(next)
	if !notify {
		return
	}
	select {
	case s.updates <- struct{}{}:
	default:
	}
}

func workspaceSnapshotsEqual(a, b *workspaceSnapshot) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil {
		a = &workspaceSnapshot{}
	}
	if b == nil {
		b = &workspaceSnapshot{}
	}
	if a.focused != b.focused {
		return false
	}
	if !slices.EqualFunc(a.all, b.all, workspaces.Equal) {
		return false
	}
	if len(a.byOutput) != len(b.byOutput) {
		return false
	}
	for k, av := range a.byOutput {
		bv, ok := b.byOutput[k]
		if !ok || !slices.EqualFunc(av, bv, workspaces.Equal) {
			return false
		}
	}
	return true
}
