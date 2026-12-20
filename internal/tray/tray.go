// Package tray is the StatusNotifierItem host and, when no other process owns
// the watcher name, the watcher too. It is event-driven: registrations,
// NameOwnerChanged and per-item signals are the only wakeups, and there is no
// polling timer.
package tray

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	busService     = "org.freedesktop.DBus"
	busInterface   = "org.freedesktop.DBus"
	busPath        = dbus.ObjectPath("/org/freedesktop/DBus")
	watcherPath    = dbus.ObjectPath("/StatusNotifierWatcher")
	watcherVersion = int32(0)

	// A hung or slow item must not stall discovery, another registration or a
	// click for the whole session.
	callTimeout = 2 * time.Second
)

type role int

const (
	roleNone role = iota
	roleHost
	roleWatcher
)

// Client caches every registered item and signals Updates when what the bar
// draws actually changes. One goroutine owns the session-bus connection, the
// item cache and all D-Bus reads.
type Client struct {
	mu        sync.Mutex
	items     map[string]*item
	order     []string
	published string
	update    chan struct{}

	conn          *dbus.Conn
	signals       chan *dbus.Signal
	registrations chan string
	done          chan struct{}
	closeOnce     sync.Once
	uniqueName    string
	hostName      string

	stateMu sync.Mutex
	role    role
	watcher *watcherObject

	icons       iconCache
	showPassive bool

	logMu     sync.Mutex
	lastError string
}

// New starts following the watcher and its items. If the watcher name is free
// this process also becomes the watcher and host. A missing session bus leaves
// the tray empty with one log line; there is no reconnect timer. Passive items
// are tracked but not drawn unless showPassive is set, matching Waybar's
// show-passive-items default.
func New(showPassive bool) *Client {
	client := &Client{
		items:         make(map[string]*item),
		update:        make(chan struct{}, 1),
		registrations: make(chan string, 128),
		done:          make(chan struct{}),
		icons:         newIconCache(),
		showPassive:   showPassive,
	}
	if err := client.connect(); err != nil {
		client.logFailure(err)
		return client
	}
	go client.watch()
	return client
}

func (c *Client) connect() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(watcherName),
		dbus.WithMatchInterface(watcherInterface),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match watcher signals: %w", err)
	}
	// One broad rule catches the watcher coming and going, item owners
	// disappearing, and a restarted item taking the same well-known name.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(busService),
		dbus.WithMatchObjectPath(busPath),
		dbus.WithMatchInterface(busInterface),
		dbus.WithMatchMember("NameOwnerChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}
	for _, iface := range []string{itemInterface, itemFallback} {
		if err := conn.AddMatchSignal(
			dbus.WithMatchInterface(propertiesIface),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchArg(0, iface),
		); err != nil {
			conn.Close()
			return fmt.Errorf("match PropertiesChanged for %s: %w", iface, err)
		}
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(iface)); err != nil {
			conn.Close()
			return fmt.Errorf("match %s: %w", iface, err)
		}
	}

	c.conn = conn
	c.signals = make(chan *dbus.Signal, 128)
	conn.Signal(c.signals)
	if names := conn.Names(); len(names) > 0 {
		c.uniqueName = names[0]
	}
	c.hostName = fmt.Sprintf("org.kde.StatusNotifierHost-%d", os.Getpid())
	reply, err := conn.RequestName(c.hostName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		// A unique name is still a valid host name if the well-known one is
		// held by a stale process with our pid.
		if c.uniqueName != "" {
			c.hostName = c.uniqueName
		}
	}
	return nil
}

// watch owns the registry. Signals are handled in batches: all queued signals
// are folded into one GetAll per affected item and one bar repaint.
func (c *Client) watch() {
	c.initialRole()

	pendingAdds := make(map[string]struct{})
	pendingRefresh := make(map[string]struct{})
	for {
		select {
		case <-c.done:
			return
		case registration := <-c.registrations:
			pendingAdds[registration] = struct{}{}
			if !c.drain(pendingAdds, pendingRefresh) {
				return
			}
			c.flush(pendingAdds, pendingRefresh)
		case signal, ok := <-c.signals:
			if !ok {
				c.flush(pendingAdds, pendingRefresh)
				return
			}
			c.handle(signal, pendingAdds, pendingRefresh)
			if !c.drain(pendingAdds, pendingRefresh) {
				return
			}
			c.flush(pendingAdds, pendingRefresh)
		}
	}
}

// drain folds every already queued signal into pending without waiting. It
// returns false when the client is closing.
func (c *Client) drain(pendingAdds, pendingRefresh map[string]struct{}) bool {
	for {
		select {
		case <-c.done:
			return false
		case registration := <-c.registrations:
			pendingAdds[registration] = struct{}{}
		case signal, ok := <-c.signals:
			if !ok {
				return false
			}
			c.handle(signal, pendingAdds, pendingRefresh)
		default:
			return true
		}
	}
}

func (c *Client) initialRole() {
	owner, err := c.nameOwner(watcherName)
	if err != nil {
		if !c.closed() {
			c.logFailure(err)
		}
		return
	}
	if owner == "" {
		if err := c.becomeWatcher(); err != nil {
			if !c.closed() {
				c.logFailure(err)
			}
		}
		return
	}
	c.setRole(roleHost)
	if err := c.registerHost(); err != nil {
		if !c.closed() {
			c.logFailure(err)
		}
		return
	}
	c.readWatcherItems()
}

func (c *Client) handle(signal *dbus.Signal, pendingAdds, pendingRefresh map[string]struct{}) {
	switch signal.Name {
	case watcherInterface + ".StatusNotifierItemRegistered":
		if len(signal.Body) < 1 {
			return
		}
		if registration, ok := signal.Body[0].(string); ok {
			if normalized := normalizeRegistration(registration, ""); normalized != "" {
				pendingAdds[normalized] = struct{}{}
			}
		}
	case watcherInterface + ".StatusNotifierItemUnregistered":
		if len(signal.Body) < 1 {
			return
		}
		if registration, ok := signal.Body[0].(string); ok {
			if normalized := normalizeRegistration(registration, ""); normalized != "" {
				c.removeItem(normalized)
			}
		}
	case busInterface + ".NameOwnerChanged":
		if len(signal.Body) < 3 {
			return
		}
		name, _ := signal.Body[0].(string)
		oldOwner, _ := signal.Body[1].(string)
		newOwner, _ := signal.Body[2].(string)
		if name == watcherName {
			c.handleWatcherChange(newOwner)
			return
		}
		c.handleNameChange(name, oldOwner, newOwner, pendingRefresh)
	case propertiesIface + ".PropertiesChanged":
		if len(signal.Body) < 2 {
			return
		}
		iface, _ := signal.Body[0].(string)
		if iface != itemInterface && iface != itemFallback {
			return
		}
		if !itemPropertiesWarrantRefresh(signal) {
			return
		}
		if key := c.itemKeyForSender(signal.Sender, signal.Path); key != "" {
			pendingRefresh[key] = struct{}{}
		}
	default:
		if key := c.itemKeyForSender(signal.Sender, signal.Path); key != "" {
			pendingRefresh[key] = struct{}{}
		}
	}
}

// itemPropertiesWarrantRefresh ignores WindowId and other properties the bar
// never draws.
func itemPropertiesWarrantRefresh(signal *dbus.Signal) bool {
	wanted := func(name string) bool {
		switch name {
		case "IconName", "IconPixmap", "IconThemePath", "AttentionIconName",
			"AttentionIconPixmap", "Status", "Title", "ToolTip", "Menu", "ItemIsMenu":
			return true
		default:
			return false
		}
	}
	if len(signal.Body) >= 2 {
		if changed, ok := signal.Body[1].(map[string]dbus.Variant); ok {
			for name := range changed {
				if wanted(name) {
					return true
				}
			}
		}
	}
	if len(signal.Body) >= 3 {
		if invalidated, ok := signal.Body[2].([]string); ok {
			for _, name := range invalidated {
				if wanted(name) {
					return true
				}
			}
		}
	}
	return false
}

func (c *Client) itemKeyForSender(sender string, path dbus.ObjectPath) string {
	if path == "" {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, cached := range c.items {
		if cached.path != path {
			continue
		}
		if cached.owner == sender || cached.service == sender {
			return key
		}
	}
	return ""
}

func (c *Client) handleNameChange(name, oldOwner, newOwner string, pendingRefresh map[string]struct{}) {
	if newOwner == "" {
		c.mu.Lock()
		var removed []string
		for key, cached := range c.items {
			if cached.service == name || cached.owner == oldOwner || cached.owner == name {
				removed = append(removed, key)
			}
		}
		c.mu.Unlock()
		for _, key := range removed {
			c.removeItem(key)
		}
		c.removeHost(name)
		return
	}
	c.mu.Lock()
	for key, cached := range c.items {
		if cached.service == name {
			pendingRefresh[key] = struct{}{}
		}
	}
	c.mu.Unlock()
}

func (c *Client) handleWatcherChange(newOwner string) {
	if c.closed() || newOwner == c.uniqueName {
		return
	}
	if newOwner == "" {
		if err := c.becomeWatcher(); err != nil {
			c.setRole(roleNone)
			if !c.closed() {
				c.logFailure(err)
			}
		}
		return
	}
	if c.currentRole() == roleWatcher {
		c.stopWatcher()
	}
	c.setRole(roleHost)
	if err := c.registerHost(); err != nil {
		if !c.closed() {
			c.logFailure(err)
		}
		return
	}
	c.readWatcherItems()
}

func (c *Client) becomeWatcher() error {
	reply, err := c.conn.RequestName(watcherName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("request %s: %w", watcherName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner && reply != dbus.RequestNameReplyAlreadyOwner {
		return fmt.Errorf("request %s: reply %v", watcherName, reply)
	}
	watcher := newWatcherObject(c)
	c.stateMu.Lock()
	c.role = roleWatcher
	c.watcher = watcher
	c.stateMu.Unlock()
	if err := c.conn.Export(watcher, watcherPath, watcherInterface); err != nil {
		c.stateMu.Lock()
		c.watcher = nil
		c.role = roleNone
		c.stateMu.Unlock()
		return fmt.Errorf("export watcher: %w", err)
	}
	// The watcher's own properties are read back by hosts (including this one
	// after a role switch) through org.freedesktop.DBus.Properties.
	if err := c.conn.Export(watcher, watcherPath, propertiesIface); err != nil {
		c.stopWatcher()
		return fmt.Errorf("export watcher properties: %w", err)
	}
	watcher.seed(c.itemRegistrations())
	watcher.addHost(c.hostName)
	c.clearLog()
	return nil
}

func (c *Client) stopWatcher() {
	_ = c.conn.Export(nil, watcherPath, watcherInterface)
	_ = c.conn.Export(nil, watcherPath, propertiesIface)
	c.stateMu.Lock()
	c.watcher = nil
	c.role = roleNone
	c.stateMu.Unlock()
}

func (c *Client) registerHost() error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	object := c.conn.Object(watcherName, watcherPath)
	if err := object.CallWithContext(ctx, watcherInterface+".RegisterStatusNotifierHost", 0, c.hostName).Err; err != nil {
		return fmt.Errorf("register host: %w", err)
	}
	return nil
}

func (c *Client) readWatcherItems() {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var properties map[string]dbus.Variant
	object := c.conn.Object(watcherName, watcherPath)
	if err := object.CallWithContext(ctx, propertiesIface+".GetAll", 0, watcherInterface).Store(&properties); err != nil {
		if !c.closed() {
			c.logFailure(fmt.Errorf("watcher items: %w", err))
		}
		return
	}
	var registrations []string
	if value, ok := properties["RegisteredStatusNotifierItems"]; ok {
		registrations, _ = value.Value().([]string)
	}
	c.syncRegistrations(registrations)
}

// syncRegistrations makes the watcher's list authoritative: items it no longer
// lists disappear, and new entries are read. Registrations already cached are
// not re-read.
func (c *Client) syncRegistrations(registrations []string) {
	normalized := make([]string, 0, len(registrations))
	present := make(map[string]struct{}, len(registrations))
	for _, registration := range registrations {
		key := normalizeRegistration(registration, "")
		if key == "" {
			continue
		}
		normalized = append(normalized, key)
		present[key] = struct{}{}
	}

	c.mu.Lock()
	var removed []string
	for key := range c.items {
		if _, ok := present[key]; !ok {
			removed = append(removed, key)
		}
	}
	c.mu.Unlock()
	for _, key := range removed {
		c.removeItem(key)
	}

	for _, key := range normalized {
		c.mu.Lock()
		_, known := c.items[key]
		c.mu.Unlock()
		if !known {
			c.addItem(key, "")
		}
	}

	// The watcher's order is the display order. Existing items keep their
	// entries but move to the watcher's positions.
	c.mu.Lock()
	order := make([]string, 0, len(normalized))
	for _, key := range normalized {
		if _, ok := c.items[key]; ok {
			order = append(order, key)
		}
	}
	c.order = order
	c.mu.Unlock()
	c.publish()
}

func (c *Client) addItem(registration, sender string) {
	key := normalizeRegistration(registration, sender)
	if key == "" {
		return
	}
	service, path, ok := splitRegistration(key, "")
	if !ok {
		return
	}
	owner, err := c.nameOwner(service)
	if err != nil {
		if !c.closed() {
			c.logFailure(fmt.Errorf("owner of %s: %w", service, err))
		}
		return
	}
	if owner == "" {
		c.removeItem(key)
		return
	}
	properties, err := c.itemProperties(service, path)
	if err != nil {
		if !c.closed() {
			c.logFailure(fmt.Errorf("properties of %s: %w", key, err))
		}
		return
	}
	replacement := itemFromProperties(key, service, owner, path, properties)
	c.mu.Lock()
	if _, exists := c.items[key]; !exists {
		c.order = append(c.order, key)
	}
	c.items[key] = replacement
	c.mu.Unlock()
	c.clearLog()
	c.publish()
}

func (c *Client) refreshItem(key string) {
	c.mu.Lock()
	cached := c.items[key]
	c.mu.Unlock()
	if cached == nil {
		return
	}
	owner, err := c.nameOwner(cached.service)
	if err != nil {
		if !c.closed() {
			c.logFailure(fmt.Errorf("owner of %s: %w", cached.service, err))
		}
		return
	}
	if owner == "" {
		c.removeItem(key)
		return
	}
	properties, err := c.itemProperties(cached.service, cached.path)
	if err != nil {
		if dbusErrorName(err) == "org.freedesktop.DBus.Error.ServiceUnknown" ||
			dbusErrorName(err) == "org.freedesktop.DBus.Error.NameHasNoOwner" {
			c.removeItem(key)
			return
		}
		if !c.closed() {
			c.logFailure(fmt.Errorf("properties of %s: %w", key, err))
		}
		return
	}
	replacement := itemFromProperties(key, cached.service, owner, cached.path, properties)
	c.mu.Lock()
	if _, exists := c.items[key]; exists {
		c.items[key] = replacement
	}
	c.mu.Unlock()
	c.clearLog()
	c.publish()
}

func (c *Client) removeItem(key string) {
	c.mu.Lock()
	_, known := c.items[key]
	if known {
		delete(c.items, key)
		order := c.order[:0]
		for _, existing := range c.order {
			if existing != key {
				order = append(order, existing)
			}
		}
		c.order = order
	}
	c.mu.Unlock()
	if known {
		c.publish()
	}
}

func (c *Client) flush(pendingAdds, pendingRefresh map[string]struct{}) {
	keys := make([]string, 0, len(pendingRefresh))
	for key := range pendingRefresh {
		keys = append(keys, key)
	}
	// A deterministic order keeps two items changing in one burst reproducible.
	sort.Strings(keys)
	for _, key := range keys {
		c.refreshItem(key)
	}
	adds := make([]string, 0, len(pendingAdds))
	for key := range pendingAdds {
		adds = append(adds, key)
	}
	sort.Strings(adds)
	for _, key := range adds {
		c.addItem(key, "")
	}
	for key := range pendingRefresh {
		delete(pendingRefresh, key)
	}
	for key := range pendingAdds {
		delete(pendingAdds, key)
	}
}

// itemVisibleLocked applies the Passive rule. An empty or unknown status stays
// visible; only the explicit SNI Passive state is hidden by default.
func (c *Client) itemVisibleLocked(cached *item) bool {
	return c.showPassive || cached.status != "Passive"
}

// publish signals the bar only when a drawn field changed. It is called after
// each batch, not per signal.
func (c *Client) publish() {
	c.mu.Lock()
	var builder strings.Builder
	for _, key := range c.order {
		cached := c.items[key]
		// A hidden passive item only affects the signature when it becomes
		// visible or invisible; its other property changes must not repaint.
		if cached == nil || !c.itemVisibleLocked(cached) {
			continue
		}
		builder.WriteString(key)
		builder.WriteByte(0)
		builder.WriteString(cached.id)
		builder.WriteByte(0)
		builder.WriteString(cached.title)
		builder.WriteByte(0)
		builder.WriteString(cached.status)
		builder.WriteByte(0)
		builder.WriteString(cached.iconKey)
		builder.WriteByte(0)
		builder.WriteString(strconv.FormatBool(cached.itemIsMenu))
		builder.WriteByte(0)
		builder.WriteString(string(cached.menuPath))
		builder.WriteByte('\n')
	}
	signature := builder.String()
	changed := signature != c.published
	c.published = signature
	c.mu.Unlock()
	if !changed {
		return
	}
	select {
	case c.update <- struct{}{}:
	default:
	}
}

// VisibleCount reports how many items the bar would draw without loading or
// rasterising an icon. The collapsed tray uses it to decide whether its chevron
// has a slot at all.
func (c *Client) VisibleCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	count := 0
	for _, key := range c.order {
		if cached := c.items[key]; cached != nil && c.itemVisibleLocked(cached) {
			count++
		}
	}
	return count
}

// Entries returns the icons in registration order with sprites ready for this
// output scale. Icon loading and rasterising happen here, once per icon
// signature and scale.
func (c *Client) Entries(scale int32) []Entry {
	if scale < 1 {
		scale = 1
	}
	size := theme.TrayIconSize * scale
	c.mu.Lock()
	items := make([]item, 0, len(c.order))
	for _, key := range c.order {
		cached := c.items[key]
		if cached == nil || !c.itemVisibleLocked(cached) {
			continue
		}
		items = append(items, *cached)
	}
	c.mu.Unlock()

	entries := make([]Entry, 0, len(items))
	for index := range items {
		cached := &items[index]
		icon, placeholder := c.icons.icon(cached, size, c.signalUpdate)
		entries = append(entries, Entry{
			ID:          cached.id,
			Title:       cached.title,
			Status:      cached.status,
			Icon:        icon,
			Placeholder: placeholder,
			Target:      cached.target(),
		})
	}
	return entries
}

// signalUpdate wakes the bar when an asynchronously loaded icon becomes ready,
// without blocking the loader goroutine. It is passed to iconCache.icon as the
// onReady callback so a disk miss loads off the paint path and repaints once.
func (c *Client) signalUpdate() {
	select {
	case c.update <- struct{}{}:
	default:
	}
}

// Updates fires when an item was added, removed or changed a drawn property.
func (c *Client) Updates() <-chan struct{} { return c.update }

// Activate asks the item to activate. Items that set ItemIsMenu want a menu
// request even for a left click; the bar opens their dbusmenu itself, so the
// ContextMenu branch here is only the fallback path.
func (c *Client) Activate(target Target, x, y int32) {
	if target.ItemIsMenu {
		c.ContextMenu(target, x, y)
		return
	}
	c.callAsync(target, "Activate", x, y)
}

// ContextMenu asks the application to show its own menu. The bar renders an
// item's dbusmenu itself; this is the fallback when the item has no usable
// menu.
func (c *Client) ContextMenu(target Target, x, y int32) {
	c.callAsync(target, "ContextMenu", x, y)
}

// SecondaryActivate is the middle-click action.
func (c *Client) SecondaryActivate(target Target, x, y int32) {
	c.callAsync(target, "SecondaryActivate", x, y)
}

func (c *Client) callAsync(target Target, method string, x, y int32) {
	if c.conn == nil || target.Service == "" || target.Path == "" {
		return
	}
	go func() {
		if err := c.call(target, method, x, y); err != nil {
			if !c.closed() {
				c.logFailure(fmt.Errorf("%s %s: %w", target.Service, method, err))
			}
		}
	}()
}

func (c *Client) call(target Target, method string, x, y int32) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	object := c.conn.Object(target.Service, target.Path)
	err := object.CallWithContext(ctx, itemInterface+"."+method, 0, x, y).Err
	if err == nil {
		return nil
	}
	// Older items implement only the freedesktop interface.
	switch dbusErrorName(err) {
	case "org.freedesktop.DBus.Error.UnknownInterface", "org.freedesktop.DBus.Error.UnknownMethod":
		return object.CallWithContext(ctx, itemFallback+"."+method, 0, x, y).Err
	default:
		return err
	}
}

func (c *Client) nameOwner(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var owner string
	object := c.conn.Object(busService, busPath)
	if err := object.CallWithContext(ctx, busInterface+".GetNameOwner", 0, name).Store(&owner); err != nil {
		if dbusErrorName(err) == "org.freedesktop.DBus.Error.NameHasNoOwner" {
			return "", nil
		}
		return "", err
	}
	return owner, nil
}

func (c *Client) itemProperties(service string, path dbus.ObjectPath) (map[string]dbus.Variant, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var properties map[string]dbus.Variant
	object := c.conn.Object(service, path)
	if err := object.CallWithContext(ctx, propertiesIface+".GetAll", 0, itemInterface).Store(&properties); err != nil {
		// Some items advertise the freedesktop name and interface only.
		if errorName := dbusErrorName(err); errorName == "org.freedesktop.DBus.Error.UnknownInterface" ||
			errorName == "org.freedesktop.DBus.Error.UnknownMethod" {
			if fallbackErr := object.CallWithContext(ctx, propertiesIface+".GetAll", 0, itemFallback).Store(&properties); fallbackErr == nil {
				return properties, nil
			}
		}
		return nil, err
	}
	return properties, nil
}

func (c *Client) itemRegistrations() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.order...)
}

func (c *Client) currentRole() role {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.role
}

func (c *Client) setRole(value role) {
	c.stateMu.Lock()
	c.role = value
	c.stateMu.Unlock()
}

func (c *Client) watcherObject() *watcherObject {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.watcher
}

func (c *Client) removeHost(name string) {
	watcher := c.watcherObject()
	if watcher != nil {
		watcher.removeHost(name)
	}
}

func (c *Client) queueRegistration(registration string) {
	select {
	case c.registrations <- registration:
	default:
		c.logFailure(fmt.Errorf("registration queue full, dropped %s", registration))
	}
}

func (c *Client) emit(path dbus.ObjectPath, iface, member string, args ...any) {
	if c.conn != nil {
		_ = c.conn.Emit(path, iface+"."+member, args...)
	}
}

func (c *Client) emitPropertiesChanged(path dbus.ObjectPath, iface string, changed map[string]dbus.Variant, invalidated []string) {
	c.emit(path, propertiesIface, "PropertiesChanged", iface, changed, invalidated)
}

// Close stops the signal goroutine by closing the session-bus connection. It is
// safe to call twice.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
}

func (c *Client) closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func dbusErrorName(err error) string {
	switch dbusErr := err.(type) {
	case dbus.Error:
		return dbusErr.Name
	case *dbus.Error:
		return dbusErr.Name
	default:
		return ""
	}
}

func (c *Client) logFailure(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: tray: %v", err)
}

func (c *Client) clearLog() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}
