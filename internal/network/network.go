// Package network reads NetworkManager's primary connection for the Wi-Fi
// label and follows it through NetworkManager's own signals, so the label is
// event-driven and never polled.
package network

import (
	"bytes"
	"fmt"
	"log"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	networkManagerService = "org.freedesktop.NetworkManager"
	networkManagerPath    = "/org/freedesktop/NetworkManager"
	managerInterface      = "org.freedesktop.NetworkManager"
	activeInterface       = "org.freedesktop.NetworkManager.Connection.Active"
	accessPointInterface  = "org.freedesktop.NetworkManager.AccessPoint"
	deviceInterface       = "org.freedesktop.NetworkManager.Device"
	propertiesInterface   = "org.freedesktop.DBus.Properties"

	wirelessType = "802-11-wireless"
	ethernetType = "802-3-ethernet"
)

// Kind is the connection kind the label reflects.
type Kind int

const (
	// KindDisconnected is no primary connection, Wi-Fi off, and every primary
	// connection type the owner's Waybar has no format for. A VPN, mesh or
	// bluetooth primary connection shows the red wifi -- while Wi-Fi
	// underneath may still be up.
	KindDisconnected Kind = iota
	KindWiFi
	KindEthernet
)

// ownerEvent is what one NameOwnerChanged means for NetworkManager.
type ownerEvent int

const (
	ownerIgnored ownerEvent = iota
	ownerGone
	ownerArrived
)

// State is the label source: the connection kind and its SSID or interface
// name.
type State struct {
	Kind Kind
	Name string
}

// Label renders the owner's Waybar format strings: wifi {essid}, eth {ifname},
// and wifi -- when nothing is connected.
func (s State) Label() string {
	switch s.Kind {
	case KindWiFi:
		if s.Name == "" {
			return "wifi --"
		}
		return "wifi " + s.Name
	case KindEthernet:
		if s.Name == "" {
			return "eth"
		}
		return "eth " + s.Name
	default:
		return "wifi --"
	}
}

// Disconnected reports whether the label is the disconnected placeholder rather
// than a live connection name. It is the same rule Label uses.
func (s State) Disconnected() bool {
	switch s.Kind {
	case KindWiFi:
		return s.Name == ""
	case KindEthernet:
		return false
	default:
		return true
	}
}

// Client caches the network state and signals Updates when the label actually
// changes. One goroutine reads NetworkManager's signals; there is no timer.
type Client struct {
	mu     sync.Mutex
	state  State
	update chan struct{}

	conn      *dbus.Conn
	signals   chan *dbus.Signal
	done      chan struct{}
	closeOnce sync.Once

	logMu     sync.Mutex
	lastError string
}

// New subscribes to NetworkManager and reads the current connection. If the
// system bus is unreachable the label stays at the red wifi -- for the rest of
// the session: there is no reconnect timer, because the system bus is up before
// any user session. A missing NetworkManager, as opposed to a missing bus, is
// recovered when its name reappears.
func New() *Client {
	c := &Client{update: make(chan struct{}, 1), done: make(chan struct{})}
	if err := c.connect(); err != nil {
		c.logFailure(err)
		return c
	}
	go c.watch()
	return c
}

func (c *Client) connect() error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("system bus: %w", err)
	}
	// Subscribe before reading so a connection change between the read and the
	// subscription cannot be lost.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(networkManagerService),
		dbus.WithMatchObjectPath(networkManagerPath),
		dbus.WithMatchInterface(propertiesInterface),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match PropertiesChanged: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(networkManagerService),
		dbus.WithMatchObjectPath(networkManagerPath),
		dbus.WithMatchInterface(managerInterface),
		dbus.WithMatchMember("StateChanged"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match StateChanged: %w", err)
	}
	// NetworkManager restarting or starting after the bar must not leave a
	// stale label. Arg 0 is the name in the signal body, so only
	// NetworkManager's own owner changes reach the client.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, networkManagerService),
	); err != nil {
		conn.Close()
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}

	c.conn = conn
	c.signals = make(chan *dbus.Signal, 8)
	conn.Signal(c.signals)
	c.refresh()
	return nil
}

func (c *Client) watch() {
	for signal := range c.signals {
		c.handle(signal)
	}
}

// handle reacts to one signal. A disappearing NetworkManager takes its
// properties with it, so the label drops the last SSID at once rather than
// waiting for a read that would fail; another NameOwnerChanged announces it
// coming back. There is no retry timer.
func (c *Client) handle(signal *dbus.Signal) {
	if signal.Name == "org.freedesktop.DBus.NameOwnerChanged" {
		switch ownerChange(signal.Body) {
		case ownerGone:
			c.setState(State{Kind: KindDisconnected})
		case ownerArrived:
			c.refresh()
		}
		return
	}
	if warrantsRefresh(signal) {
		c.refresh()
	}
}

// refresh re-reads the connection and signals only when the label changed.
func (c *Client) refresh() {
	state, err := c.read()
	if err != nil {
		// A call that failed because Close closed the connection is not a
		// failure worth a line at shutdown.
		if c.closed() {
			return
		}
		c.logFailure(err)
		return
	}
	c.clearLog()
	c.setState(state)
}

func (c *Client) read() (State, error) {
	manager := c.conn.Object(networkManagerService, networkManagerPath)
	var managerProperties map[string]dbus.Variant
	if err := manager.Call(propertiesInterface+".GetAll", 0, managerInterface).Store(&managerProperties); err != nil {
		return State{}, fmt.Errorf("read manager properties: %w", err)
	}
	kind, primary := primaryConnection(managerProperties)
	if kind == KindDisconnected {
		return State{Kind: KindDisconnected}, nil
	}

	connection := c.conn.Object(networkManagerService, primary)
	var properties map[string]dbus.Variant
	if err := connection.Call(propertiesInterface+".GetAll", 0, activeInterface).Store(&properties); err != nil {
		return State{}, fmt.Errorf("read active connection %s: %w", primary, err)
	}

	switch kind {
	case KindWiFi:
		return State{Kind: KindWiFi, Name: c.wifiName(properties)}, nil
	case KindEthernet:
		return State{Kind: KindEthernet, Name: c.ethernetName(properties)}, nil
	}
	return State{Kind: KindDisconnected}, nil
}

// primaryConnection takes both manager properties from one GetAll result, so a
// switch between them cannot pair an old connection path with a new type.
func primaryConnection(properties map[string]dbus.Variant) (Kind, dbus.ObjectPath) {
	kind := kindForType(stringProperty(properties, "PrimaryConnectionType"))
	primary := objectPath(properties, "PrimaryConnection")
	if kind == KindDisconnected || primary == "" || primary == "/" {
		return KindDisconnected, ""
	}
	return kind, primary
}

// wifiName prefers the access point's raw SSID, as Waybar does, and falls back
// to the connection's profile name when the access point is not readable (a
// hidden network still has a profile).
func (c *Client) wifiName(properties map[string]dbus.Variant) string {
	if path := objectPath(properties, "SpecificObject"); path != "" && path != "/" {
		accessPoint := c.conn.Object(networkManagerService, path)
		var ssid []byte
		if err := accessPoint.Call(propertiesInterface+".Get", 0, accessPointInterface, "Ssid").Store(&ssid); err != nil {
			c.logFailure(fmt.Errorf("read access point %s: %w", path, err))
		} else if name := trimSSID(ssid); name != "" {
			return name
		}
	}
	return stringProperty(properties, "Id")
}

func (c *Client) ethernetName(properties map[string]dbus.Variant) string {
	for _, path := range objectPaths(properties, "Devices") {
		device := c.conn.Object(networkManagerService, path)
		var name string
		if err := device.Call(propertiesInterface+".Get", 0, deviceInterface, "Interface").Store(&name); err != nil {
			c.logFailure(fmt.Errorf("read device %s: %w", path, err))
			continue
		}
		if name != "" {
			return name
		}
	}
	return stringProperty(properties, "Id")
}

// kindForType maps a NetworkManager connection type to the label kind. The
// owner's Waybar config only has wifi, ethernet and disconnected formats, so
// every other primary type uses the disconnected label rather than inventing
// one. A VPN, mesh or bluetooth primary connection therefore shows the red
// wifi -- even though Wi-Fi underneath may be up.
func kindForType(connectionType string) Kind {
	switch connectionType {
	case wirelessType:
		return KindWiFi
	case ethernetType:
		return KindEthernet
	default:
		return KindDisconnected
	}
}

// trimSSID turns NetworkManager's fixed-width byte string into the text Waybar
// prints. An SSID cannot contain a zero byte, so the first NUL ends it.
func trimSSID(raw []byte) string {
	if end := bytes.IndexByte(raw, 0); end >= 0 {
		raw = raw[:end]
	}
	return string(raw)
}

func objectPath(properties map[string]dbus.Variant, key string) dbus.ObjectPath {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	path, _ := value.Value().(dbus.ObjectPath)
	return path
}

func objectPaths(properties map[string]dbus.Variant, key string) []dbus.ObjectPath {
	value, ok := properties[key]
	if !ok {
		return nil
	}
	paths, _ := value.Value().([]dbus.ObjectPath)
	return paths
}

func stringProperty(properties map[string]dbus.Variant, key string) string {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	name, _ := value.Value().(string)
	return name
}

// ownerChange classifies a NameOwnerChanged body for NetworkManager. The match
// rule only lets NetworkManager's own changes through; the empty values of the
// old and new owner say which way it went.
func ownerChange(body []any) ownerEvent {
	if len(body) < 3 || body[0] != networkManagerService {
		return ownerIgnored
	}
	newOwner, _ := body[2].(string)
	if newOwner == "" {
		return ownerGone
	}
	return ownerArrived
}

// warrantsRefresh reports whether a signal can change the label. Connectivity
// checks and unrelated properties are ignored so a stable connection never
// costs a read.
func warrantsRefresh(signal *dbus.Signal) bool {
	switch signal.Name {
	case propertiesInterface + ".PropertiesChanged":
		if signal.Path != networkManagerPath || len(signal.Body) < 2 {
			return false
		}
		if iface, ok := signal.Body[0].(string); !ok || iface != managerInterface {
			return false
		}
		changed, ok := signal.Body[1].(map[string]dbus.Variant)
		if !ok {
			return false
		}
		for _, name := range []string{"PrimaryConnection", "PrimaryConnectionType", "WirelessEnabled", "State"} {
			if _, ok := changed[name]; ok {
				return true
			}
		}
		return false
	case managerInterface + ".StateChanged":
		return signal.Path == networkManagerPath
	default:
		return false
	}
}

// Snapshot returns the last network state.
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Client) setState(state State) {
	c.mu.Lock()
	changed := c.state != state
	c.state = state
	c.mu.Unlock()
	if !changed {
		return
	}
	select {
	case c.update <- struct{}{}:
	default:
	}
}

// Updates fires when the label changed.
func (c *Client) Updates() <-chan struct{} { return c.update }

// Close stops the signal goroutine by closing the connection. It is safe to
// call twice.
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

func (c *Client) logFailure(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: network: %v", err)
}

func (c *Client) clearLog() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}
