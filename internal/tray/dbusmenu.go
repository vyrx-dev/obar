package tray

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	dbusMenuInterface = "com.canonical.dbusmenu"

	// The root node is 0 in every live menu, but the decoded root ID is what
	// the session uses, so a provider with a different root still works.
	dbusMenuDefaultRoot = int32(0)

	// A malformed or deeply nested provider must never grow the tree without
	// bound. The live trees are a handful of rows and two levels.
	dbusMenuMaxDepth = 8
	dbusMenuMaxRows  = 200
)

var (
	errNoMenu    = errors.New("item has no dbusmenu")
	errEmptyMenu = errors.New("dbusmenu has no visible rows")
)

// MenuItem is one decoded dbusmenu node. Icon props are kept for a later icon
// pass but never decoded here: v1 draws text, separators, toggles and submenu
// chevrons only.
type MenuItem struct {
	ID          int32
	Label       string
	Separator   bool
	Enabled     bool
	Visible     bool
	ToggleType  string
	ToggleState int32
	IconName    string
	IconData    any
	Submenu     bool
}

// menuNode keeps children as IDs so a property patch reaches a node without
// rebuilding slices.
type menuNode struct {
	item     MenuItem
	children []int32
}

type menuTree struct {
	root  int32
	nodes map[int32]*menuNode
}

// MenuSession is one open dbusmenu against an item's Menu object path. It owns
// a private session-bus connection with a match scoped to that sender, path and
// interface, so its signals never reach the tray's item refresh loop. The watch
// goroutine performs the reads and refetches; the Wayland loop only asks for the
// current page.
type MenuSession struct {
	conn    *dbus.Conn
	service string
	path    dbus.ObjectPath

	signals chan *dbus.Signal
	updates chan struct{}
	clicks  chan int32
	shows   chan int32
	done    chan struct{}

	closeOnce sync.Once
	report    func(error)

	mu       sync.Mutex
	revision uint32
	tree     *menuTree
}

// OpenMenu starts a dbusmenu session for target. It must run off the Wayland
// dispatch goroutine. When the item has no Menu object, or the menu cannot be
// read, it asks the item to show its own menu with one ContextMenu call and
// returns nil. stillWanted is checked immediately before that call so a card
// that opened while the menu read was in flight is never covered by the
// application's own popup; nil means always fall back.
func (c *Client) OpenMenu(target Target, x, y int32, stillWanted func() bool) *MenuSession {
	session, err := openMenuSession(target, c.logFailure)
	if err != nil {
		if !errors.Is(err, errNoMenu) {
			c.logFailure(err)
		}
		if stillWanted == nil || stillWanted() {
			c.ContextMenu(target, x, y)
		}
		return nil
	}
	return session
}

func openMenuSession(target Target, report func(error)) (*MenuSession, error) {
	if target.Service == "" || target.Menu == "" {
		return nil, errNoMenu
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("dbusmenu bus: %w", err)
	}
	sender := target.Owner
	if sender == "" {
		sender = target.Service
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(sender),
		dbus.WithMatchObjectPath(target.Menu),
		dbus.WithMatchInterface(dbusMenuInterface),
	); err != nil {
		conn.Close()
		return nil, fmt.Errorf("dbusmenu match: %w", err)
	}
	session := &MenuSession{
		conn:    conn,
		service: target.Service,
		path:    target.Menu,
		signals: make(chan *dbus.Signal, 64),
		updates: make(chan struct{}, 1),
		clicks:  make(chan int32, 4),
		shows:   make(chan int32, 4),
		done:    make(chan struct{}),
		report:  report,
	}
	// Register the signal channel before the first read so an update emitted
	// while the menu is loading is queued, not dropped.
	conn.Signal(session.signals)
	if err := session.load(); err != nil {
		session.Close()
		return nil, err
	}
	go session.watch()
	return session, nil
}

// load calls AboutToShow once and reads the full tree. Both live providers
// return false from AboutToShow without changing the tree, but lazy providers
// use it to populate the layout, so it is always called.
func (s *MenuSession) load() error {
	// The root read below returns everything, so the needUpdate reply only
	// matters for a lazy provider that fills the tree from AboutToShow.
	_, _ = s.aboutToShow(dbusMenuDefaultRoot)
	revision, tree, err := s.getLayout(dbusMenuDefaultRoot)
	if err != nil {
		return fmt.Errorf("dbusmenu GetLayout: %w", err)
	}
	s.mu.Lock()
	s.revision = revision
	s.tree = tree
	s.mu.Unlock()
	if len(s.Items(tree.root)) == 0 {
		return errEmptyMenu
	}
	return nil
}

// RootID is the provider's root node; its children are the top-level rows.
func (s *MenuSession) RootID() int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return dbusMenuDefaultRoot
	}
	return s.tree.root
}

// Items returns the visible children of parent in provider order. A hidden
// row and its whole subtree are omitted, exactly like a native menu.
func (s *MenuSession) Items(parent int32) []MenuItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.itemsLocked(parent)
}

func (s *MenuSession) itemsLocked(parent int32) []MenuItem {
	if s.tree == nil {
		return nil
	}
	node := s.tree.nodes[parent]
	if node == nil {
		return nil
	}
	items := make([]MenuItem, 0, len(node.children))
	for _, id := range node.children {
		child := s.tree.nodes[id]
		if child == nil || !child.item.Visible {
			continue
		}
		item := child.item
		// children-display is authoritative, but a provider that omits it and
		// still sends children should still be navigable.
		if !item.Submenu && len(child.children) > 0 {
			item.Submenu = true
		}
		items = append(items, item)
	}
	return items
}

// Item looks one node up. It reports false when a layout update removed it.
func (s *MenuSession) Item(id int32) (MenuItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return MenuItem{}, false
	}
	node := s.tree.nodes[id]
	if node == nil {
		return MenuItem{}, false
	}
	item := node.item
	if !item.Submenu && len(node.children) > 0 {
		item.Submenu = true
	}
	return item, true
}

// Updates fires when a signal changed the tree. The main loop rebuilds the
// current page from the cached tree; no timer is involved.
func (s *MenuSession) Updates() <-chan struct{} { return s.updates }

// Finished closes when the session is torn down, so a forwarder goroutine can
// stop without a timer.
func (s *MenuSession) Finished() <-chan struct{} { return s.done }

// ShowSubmenu prepares id as a submenu page. It reports whether the cached
// tree already has visible children for it; the caller shows a loading row
// when it does not. Either way the watch goroutine calls AboutToShow and, when
// the reply asks for an update or no children are cached, refetches that
// parent's layout and fires Updates. A slow provider therefore never blocks
// the Wayland loop and the parent page is never presented as the submenu.
func (s *MenuSession) ShowSubmenu(id int32) bool {
	s.mu.Lock()
	cached := len(s.itemsLocked(id)) > 0
	s.mu.Unlock()
	select {
	case s.shows <- id:
	default:
	}
	return cached
}

// Page returns the visible children of the page at path, where an empty path is
// the root page. It reports false when the current parent no longer exists, so
// the caller can fall back to the root.
func (s *MenuSession) Page(path []int32) ([]MenuItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	parent := s.rootIDLocked()
	if len(path) > 0 {
		parent = path[len(path)-1]
		if s.tree == nil || s.tree.nodes[parent] == nil {
			return nil, false
		}
	}
	return s.itemsLocked(parent), true
}

func (s *MenuSession) rootIDLocked() int32 {
	if s.tree == nil {
		return dbusMenuDefaultRoot
	}
	return s.tree.root
}

// Click sends one Event("clicked") for the node and then closes the session.
// The action rows are kept open by the card until this runs, so the connection
// is still alive for the call.
func (s *MenuSession) Click(id int32) {
	select {
	case s.clicks <- id:
	default:
	}
}

// Close drops the connection and stops the watch goroutine. It is safe to call
// twice.
func (s *MenuSession) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.conn.Close()
	})
}

func (s *MenuSession) watch() {
	for {
		select {
		case <-s.done:
			return
		case signal, ok := <-s.signals:
			if !ok {
				return
			}
			s.handleSignal(signal)
		case id := <-s.shows:
			s.prepareSubmenu(id)
		case id := <-s.clicks:
			if err := s.sendEvent(id); err != nil {
				s.reportError(err)
			}
			s.Close()
			return
		}
	}
}

func (s *MenuSession) handleSignal(signal *dbus.Signal) {
	switch signal.Name {
	case dbusMenuInterface + ".LayoutUpdated":
		if len(signal.Body) < 2 {
			return
		}
		revision, _ := signal.Body[0].(uint32)
		parent, _ := int32Value(signal.Body[1])
		s.mu.Lock()
		current := s.revision
		root := dbusMenuDefaultRoot
		if s.tree != nil {
			root = s.tree.root
		}
		s.mu.Unlock()
		if revision != 0 && revision == current {
			return
		}
		nextRevision, subtree, err := s.getLayout(parent)
		if err != nil {
			s.reportError(fmt.Errorf("dbusmenu LayoutUpdated: %w", err))
			return
		}
		s.mu.Lock()
		replaced := s.tree != nil && s.tree.replaceChildren(parent, subtree)
		if !replaced && parent != root {
			s.mu.Unlock()
			// A parent we have never decoded: fall back to one full read.
			nextRevision, subtree, err = s.getLayout(root)
			if err != nil {
				s.reportError(fmt.Errorf("dbusmenu reload: %w", err))
				return
			}
			s.mu.Lock()
			replaced = s.tree != nil && s.tree.replaceChildren(root, subtree)
		}
		if replaced {
			s.revision = nextRevision
		}
		s.mu.Unlock()
		if replaced {
			s.notify()
		}
	case dbusMenuInterface + ".ItemsPropertiesUpdated":
		if len(signal.Body) < 2 {
			return
		}
		changed, _ := signal.Body[0].([][]any)
		invalidated, _ := signal.Body[1].([][]any)
		s.mu.Lock()
		for _, row := range changed {
			if len(row) < 2 {
				continue
			}
			id, ok := int32Value(row[0])
			if !ok {
				continue
			}
			properties, _ := row[1].(map[string]dbus.Variant)
			if node := s.nodesLocked(id); node != nil {
				applyMenuProperties(&node.item, properties)
			}
		}
		var refetch []int32
		for _, row := range invalidated {
			if len(row) < 1 {
				continue
			}
			if id, ok := int32Value(row[0]); ok {
				refetch = append(refetch, id)
			}
		}
		s.mu.Unlock()
		if len(refetch) > 0 {
			properties, err := s.getGroupProperties(refetch)
			if err != nil {
				s.reportError(fmt.Errorf("dbusmenu GetGroupProperties: %w", err))
			} else {
				s.mu.Lock()
				for id, values := range properties {
					if node := s.nodesLocked(id); node != nil {
						applyMenuProperties(&node.item, values)
					}
				}
				s.mu.Unlock()
			}
		}
		s.notify()
	}
}

func (s *MenuSession) nodesLocked(id int32) *menuNode {
	if s.tree == nil {
		return nil
	}
	return s.tree.nodes[id]
}

func (s *MenuSession) notify() {
	select {
	case s.updates <- struct{}{}:
	default:
	}
}

func (s *MenuSession) reportError(err error) {
	select {
	case <-s.done:
		// A call interrupted by the card closing is expected.
		return
	default:
	}
	if s.report != nil {
		s.report(err)
	}
}

func (s *MenuSession) aboutToShow(id int32) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var needUpdate bool
	reply := s.conn.Object(s.service, s.path).CallWithContext(ctx,
		dbusMenuInterface+".AboutToShow", 0, id)
	if reply.Err != nil {
		return false, reply.Err
	}
	if len(reply.Body) > 0 {
		needUpdate, _ = reply.Body[0].(bool)
	}
	return needUpdate, nil
}

// prepareSubmenu is the lazy path: AboutToShow decides whether the provider
// changed the tree, and a parent with no cached children is always read once.
// It runs on the watch goroutine; the update is delivered through Updates.
func (s *MenuSession) prepareSubmenu(id int32) {
	needUpdate, err := s.aboutToShow(id)
	if err != nil {
		s.reportError(fmt.Errorf("dbusmenu AboutToShow: %w", err))
		s.notify()
		return
	}
	s.mu.Lock()
	cached := len(s.itemsLocked(id)) > 0
	s.mu.Unlock()
	if !needUpdate && cached {
		return
	}
	revision, subtree, err := s.getLayout(id)
	if err != nil {
		s.reportError(fmt.Errorf("dbusmenu submenu: %w", err))
		s.notify()
		return
	}
	s.mu.Lock()
	replaced := s.tree != nil && s.tree.replaceChildren(id, subtree)
	if replaced {
		s.revision = revision
	}
	s.mu.Unlock()
	s.notify()
}

func (s *MenuSession) getLayout(parent int32) (uint32, *menuTree, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	reply := s.conn.Object(s.service, s.path).CallWithContext(ctx,
		dbusMenuInterface+".GetLayout", 0, parent, int32(-1), []string{})
	if reply.Err != nil {
		return 0, nil, reply.Err
	}
	if len(reply.Body) < 2 {
		return 0, nil, errors.New("short GetLayout reply")
	}
	revision, _ := reply.Body[0].(uint32)
	tree, err := decodeMenuLayout(reply.Body[1])
	if err != nil {
		return 0, nil, err
	}
	return revision, tree, nil
}

func (s *MenuSession) getGroupProperties(ids []int32) (map[int32]map[string]dbus.Variant, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	reply := s.conn.Object(s.service, s.path).CallWithContext(ctx,
		dbusMenuInterface+".GetGroupProperties", 0, ids, []string{})
	if reply.Err != nil {
		return nil, reply.Err
	}
	result := make(map[int32]map[string]dbus.Variant, len(ids))
	if len(reply.Body) < 1 {
		return result, nil
	}
	rows, _ := reply.Body[0].([][]any)
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		id, ok := int32Value(row[0])
		if !ok {
			continue
		}
		properties, _ := row[1].(map[string]dbus.Variant)
		result[id] = properties
	}
	return result, nil
}

func (s *MenuSession) sendEvent(id int32) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	return s.conn.Object(s.service, s.path).CallWithContext(ctx,
		dbusMenuInterface+".Event", 0, id, "clicked", dbus.MakeVariant(int32(0)), uint32(time.Now().Unix())).Err
}

// decodeMenuLayout decodes one GetLayout (ia{sv}av) value into a bounded tree.
// It accepts the []any struct form godbus returns for a struct signature.
func decodeMenuLayout(value any) (*menuTree, error) {
	decoder := &menuDecoder{nodes: make(map[int32]*menuNode)}
	root, err := decoder.decodeNode(value, 0)
	if err != nil {
		return nil, err
	}
	return &menuTree{root: root, nodes: decoder.nodes}, nil
}

type menuDecoder struct {
	nodes map[int32]*menuNode
	rows  int
}

func (d *menuDecoder) decodeNode(value any, depth int) (int32, error) {
	fields, ok := value.([]any)
	if !ok || len(fields) < 3 {
		return 0, errors.New("dbusmenu node is not a struct")
	}
	id, ok := int32Value(fields[0])
	if !ok {
		return 0, errors.New("dbusmenu node has no id")
	}
	properties, _ := fields[1].(map[string]dbus.Variant)
	node := &menuNode{item: newMenuItem(id, properties)}
	if _, duplicate := d.nodes[id]; duplicate {
		return id, nil
	}
	d.nodes[id] = node
	d.rows++
	if depth >= dbusMenuMaxDepth {
		return id, nil
	}
	for _, child := range variantList(fields[2]) {
		if d.rows >= dbusMenuMaxRows {
			break
		}
		childID, err := d.decodeNode(child.Value(), depth+1)
		if err != nil {
			return 0, err
		}
		node.children = append(node.children, childID)
	}
	return id, nil
}

// variantList accepts both the decoded []dbus.Variant form and a plain []any
// of already unwrapped children, which keeps the decoder testable without a
// bus.
func variantList(value any) []dbus.Variant {
	switch list := value.(type) {
	case []dbus.Variant:
		return list
	case []any:
		variants := make([]dbus.Variant, 0, len(list))
		for _, entry := range list {
			if variant, ok := entry.(dbus.Variant); ok {
				variants = append(variants, variant)
			}
		}
		return variants
	default:
		return nil
	}
}

func newMenuItem(id int32, properties map[string]dbus.Variant) MenuItem {
	item := MenuItem{ID: id, Enabled: true, Visible: true}
	applyMenuProperties(&item, properties)
	return item
}

// applyMenuProperties applies only the keys a provider actually sent, so a
// patch never resets unrelated fields to their defaults.
func applyMenuProperties(item *MenuItem, properties map[string]dbus.Variant) {
	for key, variant := range properties {
		switch key {
		case "label":
			if value, ok := variant.Value().(string); ok {
				item.Label = stripMnemonic(value)
			}
		case "type":
			if value, ok := variant.Value().(string); ok {
				item.Separator = value == "separator"
			}
		case "enabled":
			if value, ok := variant.Value().(bool); ok {
				item.Enabled = value
			}
		case "visible":
			if value, ok := variant.Value().(bool); ok {
				item.Visible = value
			}
		case "toggle-type":
			if value, ok := variant.Value().(string); ok {
				item.ToggleType = value
			}
		case "toggle-state":
			if value, ok := int32Value(variant.Value()); ok {
				item.ToggleState = value
			}
		case "children-display":
			if value, ok := variant.Value().(string); ok {
				item.Submenu = value == "submenu"
			}
		case "icon-name":
			if value, ok := variant.Value().(string); ok {
				item.IconName = value
			}
		case "icon-data":
			// Preserved for a later icon pass; v1 never decodes it.
			item.IconData = variant.Value()
		}
	}
}

// stripMnemonic removes the single underscore GTK uses to mark a mnemonic
// character; a doubled underscore is a literal underscore.
func stripMnemonic(label string) string {
	if !strings.ContainsRune(label, '_') {
		return label
	}
	var builder strings.Builder
	builder.Grow(len(label))
	runes := []rune(label)
	for index := 0; index < len(runes); index++ {
		if runes[index] != '_' {
			builder.WriteRune(runes[index])
			continue
		}
		if index+1 < len(runes) && runes[index+1] == '_' {
			builder.WriteRune('_')
			index++
			continue
		}
		// A lone underscore is consumed and its character stays.
	}
	return builder.String()
}

func int32Value(value any) (int32, bool) {
	switch number := value.(type) {
	case int32:
		return number, true
	case int:
		return int32(number), true
	case int64:
		return int32(number), true
	case uint32:
		return int32(number), true
	case uint16:
		return int32(number), true
	case byte:
		return int32(number), true
	default:
		return 0, false
	}
}

// replaceChildren swaps parent's children for the subtree just read and drops
// the old descendants so repeated updates cannot grow the map.
func (t *menuTree) replaceChildren(parent int32, subtree *menuTree) bool {
	if t == nil || subtree == nil {
		return false
	}
	node := t.nodes[parent]
	if node == nil {
		return false
	}
	replacement := subtree.nodes[subtree.root]
	if replacement == nil {
		return false
	}
	seen := make(map[int32]struct{}, len(t.nodes))
	for _, child := range node.children {
		t.drop(child, seen)
	}
	for id, entry := range subtree.nodes {
		if id == parent {
			continue
		}
		t.nodes[id] = entry
	}
	node.item = replacement.item
	node.children = append([]int32(nil), replacement.children...)
	return true
}

func (t *menuTree) drop(id int32, seen map[int32]struct{}) {
	if _, visited := seen[id]; visited {
		return
	}
	seen[id] = struct{}{}
	node := t.nodes[id]
	if node == nil {
		return
	}
	for _, child := range node.children {
		t.drop(child, seen)
	}
	delete(t.nodes, id)
}

// MenuRowID is how a dbusmenu node ID travels through the generic row list.
func MenuRowID(id int32) string { return strconv.Itoa(int(id)) }

// ParseMenuRowID turns a row ID back into a node ID.
func ParseMenuRowID(id string) (int32, bool) {
	value, err := strconv.ParseInt(id, 10, 32)
	if err != nil {
		return 0, false
	}
	return int32(value), true
}
