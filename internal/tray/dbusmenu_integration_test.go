package tray

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const testMenuPath = dbus.ObjectPath("/com/canonical/dbusmenu")

// wireMenuNode mirrors the (ia{sv}av) layout struct godbus puts on the wire.
type wireMenuNode struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

type wireMenuProperty struct {
	ID         int32
	Properties map[string]dbus.Variant
}

type wireMenuInvalidated struct {
	ID         int32
	Properties []string
}

type menuEvent struct {
	ID        int32
	Name      string
	Data      any
	Timestamp uint32
}

type fakeMenuNode struct {
	id       int32
	props    map[string]dbus.Variant
	children []*fakeMenuNode
}

func (n *fakeMenuNode) find(id int32) *fakeMenuNode {
	if n == nil {
		return nil
	}
	if n.id == id {
		return n
	}
	for _, child := range n.children {
		if found := child.find(id); found != nil {
			return found
		}
	}
	return nil
}

func (n *fakeMenuNode) wire() wireMenuNode {
	node := wireMenuNode{ID: n.id, Properties: make(map[string]dbus.Variant, len(n.props))}
	for key, value := range n.props {
		node.Properties[key] = value
	}
	for _, child := range n.children {
		node.Children = append(node.Children, dbus.MakeVariant(child.wire()))
	}
	return node
}

// fakeMenu exports one com.canonical.dbusmenu object on its item's connection,
// so signal senders and the menu path match the live setup.
type fakeMenu struct {
	mu sync.Mutex

	conn       *dbus.Conn
	root       *fakeMenuNode
	revision   uint32
	failLayout int
	aboutShows int
	groupCalls int
	lazy       map[int32][]*fakeMenuNode
	events     []menuEvent
}

func (m *fakeMenu) setRoot(node *fakeMenuNode) {
	m.mu.Lock()
	m.root = node
	m.mu.Unlock()
}

// setLazy makes AboutToShow(id) populate children and report needUpdate, the
// way a provider that builds a submenu on demand behaves.
func (m *fakeMenu) setLazy(id int32, children []*fakeMenuNode) {
	m.mu.Lock()
	if m.lazy == nil {
		m.lazy = make(map[int32][]*fakeMenuNode)
	}
	m.lazy[id] = children
	m.mu.Unlock()
}

func (m *fakeMenu) setRevision(revision uint32) {
	m.mu.Lock()
	m.revision = revision
	m.mu.Unlock()
}

func (m *fakeMenu) setProperty(id int32, key string, value any) {
	m.mu.Lock()
	if node := m.root.find(id); node != nil {
		if node.props == nil {
			node.props = make(map[string]dbus.Variant)
		}
		node.props[key] = dbus.MakeVariant(value)
	}
	m.mu.Unlock()
}

func (m *fakeMenu) failNextLayouts(count int) {
	m.mu.Lock()
	m.failLayout = count
	m.mu.Unlock()
}

func (m *fakeMenu) aboutToShowCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.aboutShows
}

func (m *fakeMenu) eventCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.events)
}

func (m *fakeMenu) groupCallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.groupCalls
}

func (m *fakeMenu) lastEvent() (menuEvent, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.events) == 0 {
		return menuEvent{}, false
	}
	return m.events[len(m.events)-1], true
}

func (m *fakeMenu) emitLayoutUpdated(revision uint32, parent int32) {
	_ = m.conn.Emit(testMenuPath, dbusMenuInterface+".LayoutUpdated", revision, parent)
}

func (m *fakeMenu) emitPropertiesUpdated(changed []wireMenuProperty, invalidated []wireMenuInvalidated) {
	_ = m.conn.Emit(testMenuPath, dbusMenuInterface+".ItemsPropertiesUpdated", changed, invalidated)
}

func (m *fakeMenu) AboutToShow(id int32) (bool, *dbus.Error) {
	m.mu.Lock()
	m.aboutShows++
	children, lazy := m.lazy[id]
	if lazy {
		delete(m.lazy, id)
		if node := m.root.find(id); node != nil {
			node.children = children
		}
	}
	m.mu.Unlock()
	return lazy, nil
}

func (m *fakeMenu) GetLayout(parent int32, depth int32, names []string) (uint32, wireMenuNode, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failLayout > 0 {
		m.failLayout--
		return 0, wireMenuNode{}, dbus.MakeFailedError(errors.New("no layout"))
	}
	node := m.root.find(parent)
	if node == nil {
		return 0, wireMenuNode{}, dbus.MakeFailedError(errors.New("unknown parent"))
	}
	return m.revision, node.wire(), nil
}

func (m *fakeMenu) GetGroupProperties(ids []int32, names []string) ([]wireMenuProperty, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groupCalls++
	rows := make([]wireMenuProperty, 0, len(ids))
	for _, id := range ids {
		node := m.root.find(id)
		if node == nil {
			continue
		}
		properties := make(map[string]dbus.Variant, len(node.props))
		for key, value := range node.props {
			properties[key] = value
		}
		rows = append(rows, wireMenuProperty{ID: id, Properties: properties})
	}
	return rows, nil
}

func (m *fakeMenu) Event(id int32, event string, data dbus.Variant, timestamp uint32) *dbus.Error {
	m.mu.Lock()
	m.events = append(m.events, menuEvent{ID: id, Name: event, Data: data.Value(), Timestamp: timestamp})
	m.mu.Unlock()
	return nil
}

func startFakeItemWithMenu(t *testing.T, name string) (*fakeItem, *fakeMenu) {
	t.Helper()
	item := startFakeItem(t, name, testItemPath)
	menu := &fakeMenu{conn: item.conn, root: &fakeMenuNode{id: 0}, lazy: make(map[int32][]*fakeMenuNode)}
	if err := item.conn.Export(menu, testMenuPath, dbusMenuInterface); err != nil {
		t.Fatalf("export fake menu: %v", err)
	}
	item.setMenu(testMenuPath)
	return item, menu
}

func (m *fakeMenu) eventName() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.events) == 0 {
		return ""
	}
	return m.events[0].Name
}

func menuLabel(label string) map[string]dbus.Variant {
	return map[string]dbus.Variant{"label": dbus.MakeVariant(label)}
}

func waitSessionUpdate(t *testing.T, session *MenuSession) {
	t.Helper()
	select {
	case <-session.Updates():
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a menu update")
	}
}

func TestDBusMenuRendersNestedTreeWithoutEventOnOpen(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-dbusmenu")
	hidden := &fakeMenuNode{id: 40, props: map[string]dbus.Variant{
		"label":   dbus.MakeVariant("ghost"),
		"visible": dbus.MakeVariant(false),
	}, children: []*fakeMenuNode{{id: 41, props: menuLabel("inner ghost")}}}
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 15, props: menuLabel("_Open app")},
		{id: 16, props: map[string]dbus.Variant{
			"label":            dbus.MakeVariant("CMF_"),
			"children-display": dbus.MakeVariant("submenu"),
		}, children: []*fakeMenuNode{
			{id: 17, props: map[string]dbus.Variant{
				"label":        dbus.MakeVariant("_Battery"),
				"toggle-type":  dbus.MakeVariant("checkmark"),
				"toggle-state": dbus.MakeVariant(int32(1)),
			}},
			{id: 18, props: map[string]dbus.Variant{"type": dbus.MakeVariant("separator")}},
			{id: 19, props: map[string]dbus.Variant{
				"label":        dbus.MakeVariant("LTE"),
				"toggle-type":  dbus.MakeVariant("radio"),
				"enabled":      dbus.MakeVariant(false),
				"toggle-state": dbus.MakeVariant(int32(0)),
			}},
			hidden,
		}},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	target := client.Entries(1)[0].Target
	if target.Menu != testMenuPath || target.Owner == "" {
		t.Fatalf("target = %+v", target)
	}
	session := client.OpenMenu(target, 3, 4, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil for a valid menu")
	}
	t.Cleanup(session.Close)
	if got := menu.aboutToShowCount(); got != 1 {
		t.Fatalf("AboutToShow called %d times", got)
	}
	if got := menu.eventCount(); got != 0 {
		t.Fatalf("opening the menu sent %d Event calls", got)
	}

	root := session.Items(session.RootID())
	if len(root) != 2 || root[0].Label != "Open app" || !root[1].Submenu {
		t.Fatalf("root items = %+v", root)
	}
	children := session.Items(16)
	if len(children) != 3 {
		t.Fatalf("submenu items = %+v", children)
	}
	if children[0].ToggleType != "checkmark" || children[0].ToggleState != 1 || children[0].Label != "Battery" {
		t.Fatalf("check row = %+v", children[0])
	}
	if !children[1].Separator {
		t.Fatalf("separator row = %+v", children[1])
	}
	if children[2].ToggleType != "radio" || children[2].Enabled {
		t.Fatalf("radio row = %+v", children[2])
	}
}

func TestDBusMenuFallsBackWhenMenuIsMissing(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item := startFakeItem(t, "org.kde.StatusNotifierItem-no-menu", testItemPath)
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	target := client.Entries(1)[0].Target
	if target.Menu != "" {
		t.Fatalf("target has a menu: %+v", target)
	}
	if session := client.OpenMenu(target, 5, 6, nil); session != nil {
		session.Close()
		t.Fatal("OpenMenu opened a session without a Menu path")
	}
	waitFor(t, "ContextMenu fallback", func() bool { return item.hasCall("ContextMenu") })
}

func TestDBusMenuFallsBackWhenLayoutFailsOrIsEmpty(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-empty-menu")
	menu.setRoot(&fakeMenuNode{id: 0})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })
	target := client.Entries(1)[0].Target

	// A provider that errors must fall back exactly once.
	menu.failNextLayouts(1)
	if session := client.OpenMenu(target, 1, 2, nil); session != nil {
		session.Close()
		t.Fatal("OpenMenu accepted a failed GetLayout")
	}
	waitFor(t, "ContextMenu after failed layout", func() bool { return item.callCount("ContextMenu") == 1 })

	// A layout with no visible rows is just as unusable.
	if session := client.OpenMenu(target, 1, 2, nil); session != nil {
		session.Close()
		t.Fatal("OpenMenu accepted an empty layout")
	}
	waitFor(t, "ContextMenu after empty layout", func() bool { return item.callCount("ContextMenu") == 2 })

	// A card that opened while the read was in flight cancels the fallback.
	menu.failNextLayouts(1)
	if session := client.OpenMenu(target, 1, 2, func() bool { return false }); session != nil {
		session.Close()
		t.Fatal("OpenMenu accepted a failed GetLayout with the fallback declined")
	}
	time.Sleep(100 * time.Millisecond)
	if got := item.callCount("ContextMenu"); got != 2 {
		t.Fatalf("declined fallback still sent ContextMenu (%d calls)", got)
	}
}

func TestDBusMenuRefetchesOnLayoutUpdated(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-layout")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 5, props: menuLabel("before")},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	t.Cleanup(session.Close)
	if got := session.Items(session.RootID())[0].Label; got != "before" {
		t.Fatalf("initial label = %q", got)
	}

	menu.setProperty(5, "label", "after")
	menu.setRevision(2)
	menu.emitLayoutUpdated(2, 0)
	waitSessionUpdate(t, session)
	if got := session.Items(session.RootID())[0].Label; got != "after" {
		t.Fatalf("label after LayoutUpdated = %q", got)
	}
}

func TestDBusMenuPatchesPropertiesUpdated(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-props")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 5, props: map[string]dbus.Variant{
			"label":        dbus.MakeVariant("battery"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(int32(1)),
		}},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	t.Cleanup(session.Close)

	menu.emitPropertiesUpdated([]wireMenuProperty{{
		ID:         5,
		Properties: map[string]dbus.Variant{"toggle-state": dbus.MakeVariant(int32(0))},
	}}, nil)
	waitSessionUpdate(t, session)
	node, ok := session.Item(5)
	if !ok || node.ToggleState != 0 {
		t.Fatalf("toggle after patch = %+v (ok=%v)", node, ok)
	}

	// An invalidated property must be re-read with GetGroupProperties.
	menu.setProperty(5, "label", "battery renamed")
	menu.emitPropertiesUpdated(nil, []wireMenuInvalidated{{ID: 5, Properties: []string{"label"}}})
	waitSessionUpdate(t, session)
	node, ok = session.Item(5)
	if !ok || node.Label != "battery renamed" {
		t.Fatalf("label after invalidated patch = %+v (ok=%v)", node, ok)
	}
	if menu.groupCallCount() == 0 {
		t.Fatal("invalidated property did not use GetGroupProperties")
	}
}

func TestDBusMenuClickSendsOneEventAndCloses(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-click")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 7, props: menuLabel("Open app")},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	if menu.eventName() != "" {
		t.Fatal("Event was sent while opening")
	}
	session.Click(7)
	waitFor(t, "Event", func() bool { return menu.eventCount() == 1 })
	event, ok := menu.lastEvent()
	if !ok {
		t.Fatal("no Event recorded")
	}
	if event.ID != 7 || event.Name != "clicked" {
		t.Fatalf("event = %+v", event)
	}
	if value, ok := event.Data.(int32); !ok || value != 0 {
		t.Fatalf("event data = %#v, want int32(0)", event.Data)
	}
	if event.Timestamp == 0 {
		t.Fatal("event timestamp is zero")
	}
	select {
	case <-session.Finished():
	case <-time.After(5 * time.Second):
		t.Fatal("session did not close after a click")
	}
	if got := menu.aboutToShowCount(); got != 1 {
		t.Fatalf("AboutToShow called %d times", got)
	}
}

func TestDBusMenuScopedSignalsIgnoreOtherSenders(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-scope")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 5, props: menuLabel("before")},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	t.Cleanup(session.Close)

	// A second object on the bus emitting on another path must not patch this
	// session.
	other, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("second connection: %v", err)
	}
	t.Cleanup(func() { _ = other.Close() })
	if err := other.Emit(dbus.ObjectPath("/other/menu"), dbusMenuInterface+".LayoutUpdated", uint32(9), int32(0)); err != nil {
		t.Fatalf("emit unrelated signal: %v", err)
	}
	select {
	case <-session.Updates():
		t.Fatal("unrelated sender changed the menu")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestDBusMenuLazySubmenuRefetchesAfterAboutToShow(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-lazy")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 20, props: map[string]dbus.Variant{
			"label":            dbus.MakeVariant("CMF"),
			"children-display": dbus.MakeVariant("submenu"),
		}},
	}})
	menu.setLazy(20, []*fakeMenuNode{{id: 21, props: menuLabel("built on demand")}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	t.Cleanup(session.Close)
	if got := len(session.Items(20)); got != 0 {
		t.Fatalf("lazy submenu had %d cached rows", got)
	}

	// No cached children: the caller must show a loading row, then the fetched
	// children arrive through Updates.
	if cached := session.ShowSubmenu(20); cached {
		t.Fatal("ShowSubmenu reported cached children for an empty parent")
	}
	waitSessionUpdate(t, session)
	children := session.Items(20)
	if len(children) != 1 || children[0].Label != "built on demand" {
		t.Fatalf("lazy children = %+v", children)
	}

	// Cached children plus needUpdate=true must refresh in place.
	menu.setLazy(20, []*fakeMenuNode{{id: 21, props: menuLabel("rebuilt")}})
	if cached := session.ShowSubmenu(20); !cached {
		t.Fatal("ShowSubmenu did not report the cached children")
	}
	waitSessionUpdate(t, session)
	children = session.Items(20)
	if len(children) != 1 || children[0].Label != "rebuilt" {
		t.Fatalf("refreshed children = %+v", children)
	}
	if got := menu.aboutToShowCount(); got != 3 {
		t.Fatalf("AboutToShow called %d times, want root + two submenu prepares", got)
	}
}

func TestDBusMenuPageReportsAVanishedParent(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item, menu := startFakeItemWithMenu(t, "org.kde.StatusNotifierItem-page")
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 20, props: map[string]dbus.Variant{
			"label":            dbus.MakeVariant("CMF"),
			"children-display": dbus.MakeVariant("submenu"),
		}, children: []*fakeMenuNode{{id: 21, props: menuLabel("child")}}},
	}})
	item.register(t)
	waitFor(t, "one item", func() bool { return len(client.Entries(1)) == 1 })

	session := client.OpenMenu(client.Entries(1)[0].Target, 0, 0, nil)
	if session == nil {
		t.Fatal("OpenMenu returned nil")
	}
	t.Cleanup(session.Close)
	if children, ok := session.Page([]int32{20}); !ok || len(children) != 1 {
		t.Fatalf("Page(20) = (%+v, %v)", children, ok)
	}

	// The app removes the submenu: a page still pointing at it must report a
	// vanished parent so the caller can fall back to the root.
	menu.setRoot(&fakeMenuNode{id: 0, children: []*fakeMenuNode{
		{id: 15, props: menuLabel("Open app")},
	}})
	menu.setRevision(2)
	menu.emitLayoutUpdated(2, 0)
	waitSessionUpdate(t, session)
	if children, ok := session.Page([]int32{20}); ok || children != nil {
		t.Fatalf("Page(20) after removal = (%+v, %v)", children, ok)
	}
	if children, ok := session.Page(nil); !ok || len(children) != 1 || children[0].Label != "Open app" {
		t.Fatalf("root page after removal = (%+v, %v)", children, ok)
	}
}
