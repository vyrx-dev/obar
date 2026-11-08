// Package battery reads the laptop battery from UPower.
package battery

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Client keeps the last battery snapshot and signals Updates on property
// changes. UPower is event-driven, so there is no polling.
type Client struct {
	mu            sync.Mutex
	percentage    int
	state         uint32
	hasPercentage bool
	hasState      bool
	ok            bool

	updates chan struct{}
	conn    *dbus.Conn
	path    dbus.ObjectPath
	signals chan *dbus.Signal
}

func New() *Client {
	c := &Client{updates: make(chan struct{}, 1)}
	if err := c.connect(); err != nil {
		fmt.Fprintf(os.Stderr, "obar: upower: %v\n", err)
		return c
	}
	go c.watch()
	return c
}

func (c *Client) connect() error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	c.conn = conn

	upower := conn.Object("org.freedesktop.UPower", "/org/freedesktop/UPower")
	var paths []dbus.ObjectPath
	if err := upower.Call("org.freedesktop.UPower.EnumerateDevices", 0).Store(&paths); err != nil {
		return fmt.Errorf("enumerate devices: %w", err)
	}
	for _, path := range paths {
		if strings.Contains(string(path), "/battery_") {
			c.path = path
			break
		}
	}
	if c.path == "" {
		return fmt.Errorf("no battery device found")
	}
	// Subscribe before reading so a property change between the read and the
	// subscription cannot be lost.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.UPower"),
		dbus.WithMatchObjectPath(c.path),
		dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		return fmt.Errorf("match PropertiesChanged: %w", err)
	}
	c.signals = make(chan *dbus.Signal, 4)
	conn.Signal(c.signals)
	if err := c.read(); err != nil {
		return err
	}
	return nil
}

func (c *Client) read() error {
	obj := c.conn.Object("org.freedesktop.UPower", c.path)
	var props map[string]dbus.Variant
	if err := obj.Call("org.freedesktop.DBus.Properties.GetAll", 0, "org.freedesktop.UPower.Device").Store(&props); err != nil {
		return fmt.Errorf("get properties: %w", err)
	}
	c.mu.Lock()
	if v, ok := props["Percentage"].Value().(float64); ok {
		c.percentage = int(math.Round(v))
		c.hasPercentage = true
	}
	if v, ok := props["State"].Value().(uint32); ok {
		c.state = v
		c.hasState = true
	}
	c.ok = c.hasPercentage && c.hasState
	c.mu.Unlock()
	return nil
}

func (c *Client) watch() {
	for signal := range c.signals {
		if signal.Name != "org.freedesktop.DBus.Properties.PropertiesChanged" || len(signal.Body) < 2 {
			continue
		}
		iface, ok := signal.Body[0].(string)
		if !ok || iface != "org.freedesktop.UPower.Device" {
			continue
		}
		changed, ok := signal.Body[1].(map[string]dbus.Variant)
		if !ok {
			continue
		}
		c.mu.Lock()
		changedState := false
		if v, ok := changed["Percentage"]; ok {
			if f, ok := v.Value().(float64); ok {
				percentage := int(math.Round(f))
				changedState = changedState || percentage != c.percentage
				c.percentage = percentage
				c.hasPercentage = true
			}
		}
		if v, ok := changed["State"]; ok {
			if s, ok := v.Value().(uint32); ok {
				changedState = changedState || s != c.state
				c.state = s
				c.hasState = true
			}
		}
		c.ok = c.hasPercentage && c.hasState
		c.mu.Unlock()
		if !changedState {
			continue
		}
		select {
		case c.updates <- struct{}{}:
		default:
		}
	}
}

// Snapshot returns the rounded percentage, UPower state and whether a reading
// is available.
func (c *Client) Snapshot() (int, uint32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.percentage, c.state, c.ok
}

func (c *Client) Updates() <-chan struct{} { return c.updates }
