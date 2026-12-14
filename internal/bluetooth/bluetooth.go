// Package bluetooth reads BlueZ's adapter and device tree for the bar glyph and
// the Bluetooth card, and drives the few actions the card offers. It follows
// BlueZ's own ObjectManager and property signals, so a closed card costs no
// timer and no polling.
package bluetooth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	service = "org.bluez"

	objectManagerInterface = "org.freedesktop.DBus.ObjectManager"
	propertiesInterface    = "org.freedesktop.DBus.Properties"
	adapterInterface       = "org.bluez.Adapter1"
	deviceInterface        = "org.bluez.Device1"
	batteryInterface       = "org.bluez.Battery1"
	agentManagerPath       = dbus.ObjectPath("/org/bluez")
	agentManagerInterface  = "org.bluez.AgentManager1"

	// BlueZ error names discovery has to tell apart: InProgress means another
	// session is already scanning, the rest mean no session is left to stop.
	inProgressError     = "org.bluez.Error.InProgress"
	notReadyError       = "org.bluez.Error.NotReady"
	doesNotExistError   = "org.bluez.Error.DoesNotExist"
	failedError         = "org.bluez.Error.Failed"
	unknownObjectError  = "org.freedesktop.DBus.Error.UnknownObject"
	serviceUnknownError = "org.freedesktop.DBus.Error.ServiceUnknown"

	pairTimeout       = 30 * time.Second
	connectTimeout    = 30 * time.Second
	disconnectTimeout = 10 * time.Second
	propertyTimeout   = 5 * time.Second
)

// ErrUnavailable is returned when the system bus or BlueZ is not reachable.
var ErrUnavailable = errors.New("bluetooth: BlueZ is not available")

// ErrBusy is returned when an action is already running for the same device.
var ErrBusy = errors.New("bluetooth: an operation is already running for this device")

// ErrAdapterOff is returned when a scan is requested while the adapter is off.
var ErrAdapterOff = errors.New("bluetooth: the adapter is powered off")

// Snapshot is the whole state the bar and the card read: the adapter and its
// devices. A missing adapter means the module is hidden.
type Snapshot struct {
	Present      bool
	Powered      bool
	Discovering  bool
	Discoverable bool
	Pairable     bool
	ScanOwned    bool
	Name         string
	Address      string
	AdapterPath  dbus.ObjectPath
	Devices      []Device
}

// Device is one entry in BlueZ's object tree. Known means Paired || Bonded:
// mere presence in the tree is a cached discovery entry, not a pairing.
// Named reports whether Name came from the remote device rather than being
// BlueZ's address fallback; only named devices are worth offering to a scan.
type Device struct {
	Path       dbus.ObjectPath
	Address    string
	Name       string
	Named      bool
	Icon       string
	Class      uint32
	Paired     bool
	Bonded     bool
	Trusted    bool
	Connected  bool
	RSSI       int16
	HasRSSI    bool
	Battery    int
	HasBattery bool
}

// Known reports whether BlueZ holds a pairing for the device.
func (d Device) Known() bool { return d.Paired || d.Bonded }

// ConnectedDevice reports whether at least one device is connected.
func (s Snapshot) ConnectedDevice() bool {
	for _, device := range s.Devices {
		if device.Connected {
			return true
		}
	}
	return false
}

// Client keeps one system-bus connection and a cached snapshot. Signals mutate
// the cache in place; Updates fires only when the snapshot actually changed.
//
// Discovery has its own lifecycle: scanDesired is the caller's intent,
// scanOwned says obar holds a BlueZ session, scanAdapter is the adapter that
// session belongs to, and scanGen invalidates a start still in flight. scanOpMu
// serializes the BlueZ discovery calls so a start and a stop never interleave,
// while c.mu is only ever held for the short bookkeeping around them.
type Client struct {
	mu          sync.Mutex
	scanOpMu    sync.Mutex
	adapters    map[dbus.ObjectPath]adapter
	devices     map[dbus.ObjectPath]device
	snapshot    Snapshot
	scanDesired bool
	scanOwned   bool
	scanAdapter dbus.ObjectPath
	scanGen     uint64
	runner      scanRunner
	operations  map[dbus.ObjectPath]bool

	conn      *dbus.Conn
	signals   chan *dbus.Signal
	done      chan struct{}
	closeOnce sync.Once
	update    chan struct{}
	// wg joins the signal watcher in Close, so repeated disable/enable cycles
	// leave no goroutine or bus connection behind.
	wg sync.WaitGroup

	logMu     sync.Mutex
	lastError string
}

type adapter struct {
	powered      bool
	discovering  bool
	discoverable bool
	pairable     bool
	name         string
	address      string
}

type device struct {
	address    string
	name       string
	icon       string
	class      uint32
	paired     bool
	bonded     bool
	trusted    bool
	connected  bool
	rssi       int16
	hasRSSI    bool
	battery    int
	hasBattery bool
}

// scanRunner performs the BlueZ discovery calls. It exists so a test can hold
// StartDiscovery open and drive the close race; a production client talks to
// the system bus.
type scanRunner interface {
	Start(adapter dbus.ObjectPath) error
	Stop(adapter dbus.ObjectPath) error
	Refresh() error
}

type busRunner struct{ client *Client }

func (r busRunner) Start(adapter dbus.ObjectPath) error {
	return r.client.call(adapter, adapterInterface+".StartDiscovery", propertyTimeout)
}

func (r busRunner) Stop(adapter dbus.ObjectPath) error {
	return r.client.call(adapter, adapterInterface+".StopDiscovery", propertyTimeout)
}

func (r busRunner) Refresh() error { return r.client.readAll() }

// scan returns the runner for this client. An unset runner is the bus.
func (c *Client) scan() scanRunner {
	if c.runner != nil {
		return c.runner
	}
	return busRunner{client: c}
}

// New connects to the system bus and reads the current tree. A missing bus or
// BlueZ leaves an empty snapshot for the session, which hides the module; there
// is no reconnect timer. BlueZ returning later is picked up by
// NameOwnerChanged.
func New() *Client {
	return newClient(systemBus)
}

func systemBus() (*dbus.Conn, error) { return dbus.ConnectSystemBus() }

func newClient(connect func() (*dbus.Conn, error)) *Client {
	c := &Client{
		adapters:   make(map[dbus.ObjectPath]adapter),
		devices:    make(map[dbus.ObjectPath]device),
		operations: make(map[dbus.ObjectPath]bool),
		update:     make(chan struct{}, 1),
		done:       make(chan struct{}),
	}
	if err := c.connect(connect); err != nil {
		c.logFailure(err)
		return c
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.watch()
	}()
	return c
}

func (c *Client) connect(connect func() (*dbus.Conn, error)) error {
	conn, err := connect()
	if err != nil {
		return fmt.Errorf("system bus: %w", err)
	}
	// Subscribe before the first read so a change between them cannot be lost.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(service),
		dbus.WithMatchObjectPath("/"),
		dbus.WithMatchInterface(objectManagerInterface),
		dbus.WithMatchMember("InterfacesAdded"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match InterfacesAdded: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(service),
		dbus.WithMatchObjectPath("/"),
		dbus.WithMatchInterface(objectManagerInterface),
		dbus.WithMatchMember("InterfacesRemoved"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match InterfacesRemoved: %w", err)
	}
	// Every adapter, device and battery property reports from below
	// /org/bluez, so one path-namespaced rule covers them.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(service),
		dbus.WithMatchPathNamespace("/org/bluez"),
		dbus.WithMatchInterface(propertiesInterface),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match PropertiesChanged: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, service),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}

	c.mu.Lock()
	c.conn = conn
	c.signals = make(chan *dbus.Signal, 32)
	c.mu.Unlock()
	conn.Signal(c.signals)
	return c.readAll()
}

func (c *Client) watch() {
	for {
		select {
		case <-c.done:
			return
		case signal, ok := <-c.signals:
			if !ok {
				return
			}
			c.handle(signal)
		}
	}
}

// handle applies one BlueZ signal to the cache. Complex invalidations fall
// back to one GetManagedObjects read instead of guessing a property value.
func (c *Client) handle(signal *dbus.Signal) {
	switch signal.Name {
	case "org.freedesktop.DBus.NameOwnerChanged":
		c.handleOwner(signal.Body)
	case objectManagerInterface + ".InterfacesAdded":
		c.handleInterfacesAdded(signal.Body)
	case objectManagerInterface + ".InterfacesRemoved":
		c.handleInterfacesRemoved(signal.Body)
	case propertiesInterface + ".PropertiesChanged":
		c.handlePropertiesChanged(signal.Path, signal.Body)
	}
}

func (c *Client) handleOwner(body []interface{}) {
	if len(body) < 3 {
		return
	}
	name, _ := body[0].(string)
	oldOwner, _ := body[1].(string)
	newOwner, _ := body[2].(string)
	if name != service {
		return
	}
	switch {
	case oldOwner != "" && newOwner == "":
		c.mu.Lock()
		c.adapters = make(map[dbus.ObjectPath]adapter)
		c.devices = make(map[dbus.ObjectPath]device)
		c.resetDiscoveryLocked()
		c.publishLocked()
		c.mu.Unlock()
	case newOwner != "":
		if err := c.readAll(); err != nil && !c.closed() {
			c.logFailure(err)
		}
	}
}

func (c *Client) handleInterfacesAdded(body []interface{}) {
	if len(body) < 2 {
		return
	}
	path, ok := body[0].(dbus.ObjectPath)
	if !ok {
		return
	}
	interfaces, ok := body[1].(map[string]map[string]dbus.Variant)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if properties, ok := interfaces[adapterInterface]; ok {
		c.adapters[path] = mergeAdapter(c.adapters[path], properties)
	}
	if properties, ok := interfaces[deviceInterface]; ok {
		c.devices[path] = mergeDevice(c.devices[path], properties)
	}
	if properties, ok := interfaces[batteryInterface]; ok {
		// A Battery1-only add for a path with no Device1 is not a device;
		// applying it would invent a phantom row in the snapshot.
		if current, exists := c.devices[path]; exists {
			applyBattery(&current, properties)
			c.devices[path] = current
		}
	}
	c.publishLocked()
}

func (c *Client) handleInterfacesRemoved(body []interface{}) {
	if len(body) < 2 {
		return
	}
	path, ok := body[0].(dbus.ObjectPath)
	if !ok {
		return
	}
	interfaces, ok := body[1].([]string)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, name := range interfaces {
		switch name {
		case adapterInterface:
			// The target is resolved before the delete so a removed primary is
			// still recognised as the adapter the current session used.
			c.invalidateScanLocked(path)
			delete(c.adapters, path)
		case deviceInterface:
			delete(c.devices, path)
		case batteryInterface:
			current := c.devices[path]
			current.battery, current.hasBattery = 0, false
			if _, exists := c.devices[path]; exists {
				c.devices[path] = current
			}
		}
	}
	c.publishLocked()
}

func (c *Client) handlePropertiesChanged(path dbus.ObjectPath, body []interface{}) {
	if len(body) < 2 {
		return
	}
	iface, ok := body[0].(string)
	if !ok {
		return
	}
	changed, _ := body[1].(map[string]dbus.Variant)
	invalidated, _ := body[2].([]string)
	if len(invalidated) > 0 {
		if err := c.readAll(); err != nil && !c.closed() {
			c.logFailure(err)
		}
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch iface {
	case adapterInterface:
		current, exists := c.adapters[path]
		if !exists {
			return
		}
		current = mergeAdapter(current, changed)
		c.adapters[path] = current
		_, discoveringChanged := changed["Discovering"]
		if !current.powered || (discoveringChanged && !current.discovering && c.scanOwned) {
			c.invalidateScanLocked(path)
		}
	case deviceInterface:
		current, exists := c.devices[path]
		if !exists {
			return
		}
		c.devices[path] = mergeDevice(current, changed)
	case batteryInterface:
		current, exists := c.devices[path]
		if !exists {
			return
		}
		applyBattery(&current, changed)
		c.devices[path] = current
	default:
		return
	}
	c.publishLocked()
}

// readAll is the only whole-tree read: once at startup and after BlueZ returns
// or invalidates a property.
func (c *Client) readAll() error {
	conn, ok := c.connection()
	if !ok {
		return ErrUnavailable
	}
	var objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := conn.Object(service, "/").Call(objectManagerInterface+".GetManagedObjects", 0).Store(&objects); err != nil {
		return fmt.Errorf("read managed objects: %w", err)
	}

	adapters := make(map[dbus.ObjectPath]adapter)
	devices := make(map[dbus.ObjectPath]device)
	for path, interfaces := range objects {
		if properties, ok := interfaces[adapterInterface]; ok {
			adapters[path] = mergeAdapter(adapter{}, properties)
		}
		if properties, ok := interfaces[deviceInterface]; ok {
			devices[path] = mergeDevice(device{}, properties)
		}
	}
	for path, interfaces := range objects {
		properties, ok := interfaces[batteryInterface]
		if !ok {
			continue
		}
		current, ok := devices[path]
		if !ok {
			continue
		}
		applyBattery(&current, properties)
		devices[path] = current
	}

	c.mu.Lock()
	c.adapters, c.devices = adapters, devices
	c.reconcileScanLocked()
	c.publishLocked()
	c.mu.Unlock()
	c.clearLog()
	return nil
}

func (c *Client) connection() (*dbus.Conn, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn, c.conn != nil
}

// publishLocked rebuilds the public snapshot and signals a change. The caller
// holds c.mu.
func (c *Client) publishLocked() {
	next := Snapshot{
		Present:   len(c.adapters) > 0,
		ScanOwned: c.scanOwned,
	}
	if len(c.adapters) > 0 {
		primary := c.primaryAdapterLocked()
		current := c.adapters[primary]
		next.AdapterPath = primary
		next.Powered = current.powered
		next.Discovering = current.discovering
		next.Discoverable = current.discoverable
		next.Pairable = current.pairable
		next.Name = current.name
		next.Address = current.address
	}
	paths := make([]dbus.ObjectPath, 0, len(c.devices))
	for path := range c.devices {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i] < paths[j] })
	for _, path := range paths {
		current := c.devices[path]
		name := current.name
		if name == "" {
			name = current.address
		}
		next.Devices = append(next.Devices, Device{
			Path:       path,
			Address:    current.address,
			Name:       name,
			Named:      name != "" && !sameAddress(name, current.address),
			Icon:       current.icon,
			Class:      current.class,
			Paired:     current.paired,
			Bonded:     current.bonded,
			Trusted:    current.trusted,
			Connected:  current.connected,
			RSSI:       current.rssi,
			HasRSSI:    current.hasRSSI,
			Battery:    current.battery,
			HasBattery: current.hasBattery,
		})
	}
	changed := !reflect.DeepEqual(next, c.snapshot)
	c.snapshot = next
	if changed {
		select {
		case c.update <- struct{}{}:
		default:
		}
	}
}

// Snapshot is the last published state.
func (c *Client) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

// Updates fires when the adapter or a device changed.
func (c *Client) Updates() <-chan struct{} { return c.update }

// AdapterPath is the first adapter's object path, empty when there is none.
func (c *Client) AdapterPath() dbus.ObjectPath {
	return c.Snapshot().AdapterPath
}

// Device returns one device from the current snapshot.
func (c *Client) Device(path dbus.ObjectPath) (Device, bool) {
	for _, device := range c.Snapshot().Devices {
		if device.Path == path {
			return device, true
		}
	}
	return Device{}, false
}

// SetPowered writes Adapter1.Powered. BlueZ does not persist this value, so the
// adapter follows AutoEnable again after a reboot.
func (c *Client) SetPowered(powered bool) error {
	adapterPath := c.AdapterPath()
	if adapterPath == "" {
		return ErrUnavailable
	}
	if err := c.begin(adapterPath); err != nil {
		return err
	}
	defer c.end(adapterPath)
	return c.set(adapterPath, adapterInterface, "Powered", dbus.MakeVariant(powered), propertyTimeout)
}

// StartDiscovery starts a scan and records that obar owns it. Discovering is
// adapter-global, so a scan another client already runs is followed, never
// adopted.
//
// The BlueZ call runs outside c.mu but under scanOpMu. Its reply is re-validated
// against the intent captured before the call: a card that closed, an adapter
// that changed or a radio that powered off while the call was in flight releases
// the session BlueZ just handed out instead of leaking it.
func (c *Client) StartDiscovery() error {
	c.mu.Lock()
	adapterPath, current, ok := c.adapterStateLocked()
	switch {
	case !ok:
		c.mu.Unlock()
		return ErrUnavailable
	case !current.powered:
		c.mu.Unlock()
		return ErrAdapterOff
	case current.discovering && !c.scanOwned:
		// Another client's scan already produces the live rows the card wants.
		// Claiming it would make the close path stop a scan obar never started.
		c.mu.Unlock()
		return nil
	case c.scanDesired && c.scanOwned && c.scanAdapter == adapterPath:
		// Already held with active intent: nothing to do.
		c.mu.Unlock()
		return nil
	}
	c.scanGen++
	gen := c.scanGen
	c.scanDesired = true
	c.mu.Unlock()

	// Hold scanOpMu across any superseded-session release and the new start so
	// BlueZ discovery calls never interleave. A stop still marks this start
	// stale immediately under c.mu without waiting for the D-Bus call.
	c.scanOpMu.Lock()
	defer c.scanOpMu.Unlock()

	runner := c.scan()
	c.mu.Lock()
	previous := dbus.ObjectPath("")
	if c.scanOwned && c.scanAdapter != "" && c.scanAdapter != adapterPath {
		previous = c.scanAdapter
	}
	c.mu.Unlock()
	if previous != "" {
		if err := runner.Stop(previous); err != nil && !discoveryStopped(err) {
			return fmt.Errorf("release previous discovery: %w", err)
		}
		c.clearDiscoveryLocked(previous)
	}

	c.mu.Lock()
	if !c.scanWantedLocked(gen, adapterPath) {
		if c.scanGen == gen {
			c.scanDesired = false
		}
		c.mu.Unlock()
		return nil
	}
	if c.scanOwned && c.scanAdapter == adapterPath {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	if err := runner.Start(adapterPath); err != nil {
		c.mu.Lock()
		if c.scanGen == gen {
			c.scanDesired = false
		}
		c.mu.Unlock()
		switch {
		case IsInProgress(err):
			// BlueZ reports a scan already running. Follow it rather than fail
			// the button, and never claim a session obar did not start.
			if refreshErr := runner.Refresh(); refreshErr != nil && !c.closed() {
				c.logFailure(refreshErr)
			}
			return nil
		case errors.Is(err, ErrUnavailable):
			return ErrUnavailable
		default:
			return fmt.Errorf("start discovery: %w", err)
		}
	}

	// The reply is the first moment ownership can be recorded, so re-check the
	// intent captured before the call. A mismatch means obar already asked to
	// stop, changed adapter or lost power: release the session now.
	c.mu.Lock()
	if c.scanWantedLocked(gen, adapterPath) {
		c.scanOwned = true
		c.scanAdapter = adapterPath
		c.publishLocked()
		c.mu.Unlock()
		return nil
	}
	if c.scanGen == gen {
		c.scanDesired = false
	}
	c.mu.Unlock()

	if err := runner.Stop(adapterPath); err != nil && !discoveryStopped(err) {
		// Retain ownership so a waiting StopDiscovery or Close retries cleanup
		// instead of leaking the newly acquired BlueZ session.
		c.mu.Lock()
		c.scanOwned = true
		c.scanAdapter = adapterPath
		c.publishLocked()
		c.mu.Unlock()
		return fmt.Errorf("release stale discovery: %w", err)
	}
	return nil
}

// StopDiscovery releases a scan obar owns and leaves another client's alone.
// The intent is cleared before the D-Bus call so a start still waiting on BlueZ
// cannot claim its session after the card has closed.
func (c *Client) StopDiscovery() error {
	c.mu.Lock()
	c.scanGen++
	c.scanDesired = false
	c.mu.Unlock()

	c.scanOpMu.Lock()
	defer c.scanOpMu.Unlock()

	// A start serialized ahead of this stop has already released its own
	// session (or retained ownership if cleanup failed), so ownership is read
	// again once the call slot is ours.
	c.mu.Lock()
	owned := c.scanOwned
	adapterPath := c.scanAdapter
	c.mu.Unlock()
	if !owned || adapterPath == "" {
		return nil
	}

	if err := c.scan().Stop(adapterPath); err != nil && !discoveryStopped(err) {
		// InProgress and genuine failures leave ownership set so a later stop
		// retries instead of pretending obar's session was released.
		return fmt.Errorf("stop discovery: %w", err)
	}
	c.clearDiscoveryLocked(adapterPath)
	return nil
}

// clearDiscoveryLocked forgets a session only while it still belongs to
// adapter, so a stop cannot clobber a newer session's ownership.
func (c *Client) clearDiscoveryLocked(adapter dbus.ObjectPath) {
	c.mu.Lock()
	if c.scanAdapter == adapter {
		c.scanOwned = false
		c.scanAdapter = ""
		c.publishLocked()
	}
	c.mu.Unlock()
}

// IsInProgress reports whether BlueZ refused a discovery call because another
// scan is already running.
func IsInProgress(err error) bool {
	var dbusErr dbus.Error
	return errors.As(err, &dbusErr) && dbusErr.Name == inProgressError
}

// discoveryStopped reports whether err means no OBAR session is left to stop:
// the adapter is off or gone, or BlueZ explicitly reported no discovery started.
func discoveryStopped(err error) bool {
	if errors.Is(err, ErrUnavailable) {
		return true
	}
	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) {
		return false
	}
	switch dbusErr.Name {
	case notReadyError, doesNotExistError, unknownObjectError, serviceUnknownError:
		return true
	case failedError:
		return strings.Contains(strings.ToLower(dbusErr.Error()), "no discovery")
	}
	return false
}

// scanWantedLocked reports whether the start captured under gen still matches
// the caller's intent and a usable adapter. The caller holds c.mu.
func (c *Client) scanWantedLocked(gen uint64, adapterPath dbus.ObjectPath) bool {
	if !c.scanDesired || c.scanGen != gen || c.primaryAdapterLocked() != adapterPath {
		return false
	}
	current, ok := c.adapters[adapterPath]
	return ok && current.powered
}

// adapterStateLocked returns the primary adapter and its state.
func (c *Client) adapterStateLocked() (dbus.ObjectPath, adapter, bool) {
	path := c.primaryAdapterLocked()
	if path == "" {
		return "", adapter{}, false
	}
	current, ok := c.adapters[path]
	return path, current, ok
}

// primaryAdapterLocked returns the sorted-first adapter path, empty without
// one. The caller holds c.mu.
func (c *Client) primaryAdapterLocked() dbus.ObjectPath {
	var primary dbus.ObjectPath
	for path := range c.adapters {
		if primary == "" || path < primary {
			primary = path
		}
	}
	return primary
}

// invalidateScanLocked forgets discovery state when path is the adapter the
// current or pending session targets. Another adapter changing is not discovery
// news. The caller holds c.mu.
func (c *Client) invalidateScanLocked(path dbus.ObjectPath) {
	target := c.scanAdapter
	if target == "" {
		target = c.primaryAdapterLocked()
	}
	if path == target {
		c.resetDiscoveryLocked()
	}
}

// reconcileScanLocked drops a session whose adapter disappeared or lost power
// in a whole-tree read. The caller holds c.mu.
func (c *Client) reconcileScanLocked() {
	if !c.scanDesired && !c.scanOwned {
		return
	}
	target := c.scanAdapter
	if target == "" {
		target = c.primaryAdapterLocked()
	}
	if target == "" {
		c.resetDiscoveryLocked()
		return
	}
	if current, ok := c.adapters[target]; !ok || !current.powered {
		c.resetDiscoveryLocked()
	}
}

// resetDiscoveryLocked invalidates any start in flight and forgets the local
// session. The caller holds c.mu.
func (c *Client) resetDiscoveryLocked() {
	c.scanGen++
	c.scanDesired = false
	c.scanOwned = false
	c.scanAdapter = ""
}

// Pair pairs a device. BlueZ's reply settles the outcome; a confirmation that
// BlueZ routes elsewhere is not invented here.
func (c *Client) Pair(path dbus.ObjectPath) error {
	if err := c.begin(path); err != nil {
		return err
	}
	defer c.end(path)
	if err := c.call(path, deviceInterface+".Pair", pairTimeout); err != nil {
		return fmt.Errorf("pair: %w", err)
	}
	return nil
}

// SetTrusted marks a paired device trusted so it may reconnect.
func (c *Client) SetTrusted(path dbus.ObjectPath, trusted bool) error {
	if err := c.begin(path); err != nil {
		return err
	}
	defer c.end(path)
	if err := c.set(path, deviceInterface, "Trusted", dbus.MakeVariant(trusted), propertyTimeout); err != nil {
		return fmt.Errorf("trust: %w", err)
	}
	return nil
}

// Connect connects a paired device.
func (c *Client) Connect(path dbus.ObjectPath) error {
	if err := c.begin(path); err != nil {
		return err
	}
	defer c.end(path)
	if err := c.call(path, deviceInterface+".Connect", connectTimeout); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	return nil
}

// Disconnect disconnects a connected device.
func (c *Client) Disconnect(path dbus.ObjectPath) error {
	if err := c.begin(path); err != nil {
		return err
	}
	defer c.end(path)
	if err := c.call(path, deviceInterface+".Disconnect", disconnectTimeout); err != nil {
		return fmt.Errorf("disconnect: %w", err)
	}
	return nil
}

// CancelPairing aborts a pairing that is waiting for an agent reply.
func (c *Client) CancelPairing(path dbus.ObjectPath) {
	_ = c.call(path, deviceInterface+".CancelPairing", propertyTimeout)
}

// Forget disconnects a connected device, then removes its pairing. Trust is
// BlueZ's own state and goes with the device.
func (c *Client) Forget(path dbus.ObjectPath) error {
	if err := c.begin(path); err != nil {
		return err
	}
	defer c.end(path)
	if current, ok := c.Device(path); ok && current.Connected {
		if err := c.call(path, deviceInterface+".Disconnect", disconnectTimeout); err != nil {
			return fmt.Errorf("disconnect before forget: %w", err)
		}
	}
	adapterPath := c.AdapterPath()
	if adapterPath == "" {
		return ErrUnavailable
	}
	conn, ok := c.connection()
	if !ok {
		return ErrUnavailable
	}
	if err := c.callObject(conn.Object(service, adapterPath), adapterInterface+".RemoveDevice", propertyTimeout, path); err != nil {
		return fmt.Errorf("forget: %w", err)
	}
	return nil
}

func (c *Client) begin(path dbus.ObjectPath) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ErrUnavailable
	}
	if c.operations[path] {
		return ErrBusy
	}
	c.operations[path] = true
	return nil
}

func (c *Client) end(path dbus.ObjectPath) {
	c.mu.Lock()
	delete(c.operations, path)
	c.mu.Unlock()
}

func (c *Client) call(path dbus.ObjectPath, method string, timeout time.Duration) error {
	conn, ok := c.connection()
	if !ok {
		return ErrUnavailable
	}
	return c.callObject(conn.Object(service, path), method, timeout)
}

func (c *Client) callObject(object dbus.BusObject, method string, timeout time.Duration, args ...interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return object.CallWithContext(ctx, method, 0, args...).Err
}

func (c *Client) set(path dbus.ObjectPath, iface, property string, value dbus.Variant, timeout time.Duration) error {
	conn, ok := c.connection()
	if !ok {
		return ErrUnavailable
	}
	object := conn.Object(service, path)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return object.CallWithContext(ctx, propertiesInterface+".Set", 0, iface, property, value).Err
}

// Close stops a scan obar owns, drops the signals, closes the connection and
// joins the watcher goroutine.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		_ = c.StopDiscovery()
		close(c.done)
		conn, ok := c.connection()
		if ok {
			conn.Close()
		}
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
	})
	c.wg.Wait()
}

func (c *Client) closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *Client) logFailure(err error) {
	if c.closed() {
		return
	}
	c.logMu.Lock()
	defer c.logMu.Unlock()
	message := err.Error()
	if message == c.lastError {
		return
	}
	c.lastError = message
	log.Printf("obar: bluetooth: %v", err)
}

func (c *Client) clearLog() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}

// mergeAdapter copies the properties the module reads, leaving the rest alone.
func mergeAdapter(current adapter, properties map[string]dbus.Variant) adapter {
	if value, ok := boolProperty(properties, "Powered"); ok {
		current.powered = value
	}
	if value, ok := boolProperty(properties, "Discovering"); ok {
		current.discovering = value
	}
	if value, ok := boolProperty(properties, "Discoverable"); ok {
		current.discoverable = value
	}
	if value, ok := boolProperty(properties, "Pairable"); ok {
		current.pairable = value
	}
	if value, ok := stringProperty(properties, "Name"); ok {
		current.name = value
	}
	if value, ok := stringProperty(properties, "Address"); ok {
		current.address = value
	}
	return current
}

func mergeDevice(current device, properties map[string]dbus.Variant) device {
	if value, ok := stringProperty(properties, "Address"); ok {
		current.address = value
	}
	alias, hasAlias := stringProperty(properties, "Alias")
	name, hasName := stringProperty(properties, "Name")
	switch {
	case hasAlias && !sameAddress(alias, current.address):
		current.name = alias
	case hasName && name != "":
		current.name = name
	case hasAlias && current.name == "":
		current.name = alias
	}
	if value, ok := stringProperty(properties, "Icon"); ok {
		current.icon = value
	}
	if value, ok := uint32Property(properties, "Class"); ok {
		current.class = value
	}
	if value, ok := boolProperty(properties, "Paired"); ok {
		current.paired = value
	}
	if value, ok := boolProperty(properties, "Bonded"); ok {
		current.bonded = value
	}
	if value, ok := boolProperty(properties, "Trusted"); ok {
		current.trusted = value
	}
	if value, ok := boolProperty(properties, "Connected"); ok {
		current.connected = value
	}
	if value, ok := int16Property(properties, "RSSI"); ok {
		current.rssi, current.hasRSSI = value, true
	}
	return current
}

// sameAddress compares a candidate name against an address, ignoring case and
// the ':' and '-' spellings BlueZ and the desktop tools use for one address.
func sameAddress(name, address string) bool {
	return strings.EqualFold(stripAddressSeparators(name), stripAddressSeparators(address))
}

func stripAddressSeparators(value string) string {
	return strings.Map(func(r rune) rune {
		if r == ':' || r == '-' {
			return -1
		}
		return r
	}, value)
}

func applyBattery(current *device, properties map[string]dbus.Variant) {
	for _, key := range []string{"Percentage", "Battery"} {
		if value, ok := byteProperty(properties, key); ok {
			current.battery, current.hasBattery = int(value), true
			return
		}
	}
}

func property(properties map[string]dbus.Variant, key string) (interface{}, bool) {
	value, ok := properties[key]
	if !ok {
		return nil, false
	}
	return value.Value(), true
}

func boolProperty(properties map[string]dbus.Variant, key string) (bool, bool) {
	value, ok := property(properties, key)
	if !ok {
		return false, false
	}
	typed, ok := value.(bool)
	return typed, ok
}

func stringProperty(properties map[string]dbus.Variant, key string) (string, bool) {
	value, ok := property(properties, key)
	if !ok {
		return "", false
	}
	typed, ok := value.(string)
	return typed, ok
}

func uint32Property(properties map[string]dbus.Variant, key string) (uint32, bool) {
	value, ok := property(properties, key)
	if !ok {
		return 0, false
	}
	typed, ok := value.(uint32)
	return typed, ok
}

func int16Property(properties map[string]dbus.Variant, key string) (int16, bool) {
	value, ok := property(properties, key)
	if !ok {
		return 0, false
	}
	typed, ok := value.(int16)
	return typed, ok
}

func byteProperty(properties map[string]dbus.Variant, key string) (byte, bool) {
	value, ok := property(properties, key)
	if !ok {
		return 0, false
	}
	typed, ok := value.(byte)
	return typed, ok
}
