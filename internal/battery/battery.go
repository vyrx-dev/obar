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
	// Charge threshold properties from UPower. NativePath drives the sysfs
	// lookup; the three Charge* fields let an unsupported desktop report
	// Supported: false without touching a file.
	nativePath         string
	thresholdSupported bool
	thresholdEnabled   bool
	chargeEndThreshold int
	// propertyGeneration increments for every PropertiesChanged signal. A
	// GetAll reply only applies if no newer signal landed while it was in
	// flight.
	propertyGeneration uint64

	updates chan struct{}
	conn    dbusConn
	path    dbus.ObjectPath
	signals chan *dbus.Signal

	// closeOnce makes Close idempotent; done releases the watcher even when no
	// connection was ever established; wg joins that watcher.
	closeOnce sync.Once
	done      chan struct{}
	wg        sync.WaitGroup
}

// dbusConn is the part of *dbus.Conn this client uses. Keeping it an interface
// lets the failed-initialization cleanup close exactly the connection it opened
// without a live system bus in tests.
type dbusConn interface {
	Object(dest string, path dbus.ObjectPath) dbus.BusObject
	AddMatchSignal(options ...dbus.MatchOption) error
	Signal(ch chan<- *dbus.Signal)
	Close() error
}

// connectSystemBus is a variable so a test can supply a fake bus.
var connectSystemBus = func() (dbusConn, error) { return dbus.ConnectSystemBus() }

func New() *Client {
	c := &Client{updates: make(chan struct{}, 1), done: make(chan struct{})}
	if err := c.connect(); err != nil {
		fmt.Fprintf(os.Stderr, "obar: upower: %v\n", err)
		c.Close()
		return c
	}
	c.startWatch()
	return c
}

func (c *Client) connect() error {
	conn, err := connectSystemBus()
	if err != nil {
		return err
	}
	c.conn = conn
	// A desktop without a battery, a missing UPower service or an unreadable
	// property must not leak the dedicated bus connection.
	fail := func(err error) error {
		conn.Close()
		c.conn = nil
		c.signals = nil
		c.path = ""
		return err
	}

	upower := conn.Object("org.freedesktop.UPower", "/org/freedesktop/UPower")
	var paths []dbus.ObjectPath
	if err := upower.Call("org.freedesktop.UPower.EnumerateDevices", 0).Store(&paths); err != nil {
		return fail(fmt.Errorf("enumerate devices: %w", err))
	}
	for _, path := range paths {
		if strings.Contains(string(path), "/battery_") {
			c.path = path
			break
		}
	}
	if c.path == "" {
		return fail(fmt.Errorf("no battery device found"))
	}
	// Subscribe before reading so a property change between the read and the
	// subscription cannot be lost.
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.UPower"),
		dbus.WithMatchObjectPath(c.path),
		dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		return fail(fmt.Errorf("match PropertiesChanged: %w", err))
	}
	c.signals = make(chan *dbus.Signal, 4)
	conn.Signal(c.signals)
	if err := c.read(); err != nil {
		return fail(err)
	}
	return nil
}

// startWatch begins the signal loop. It is separate from New so tests can join
// the same goroutine through Close.
func (c *Client) startWatch() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.watch()
	}()
}

// Close stops the watcher, closes the dedicated bus connection and waits for
// the goroutine to exit. Safe to call more than once.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.mu.Lock()
		conn := c.conn
		c.conn = nil
		c.mu.Unlock()
		if conn != nil {
			conn.Close()
		}
	})
	c.wg.Wait()
}

func (c *Client) read() error {
	_, err := c.readAll()
	return err
}

// readAll re-fetches every UPower property and reports whether the cached
// snapshot changed. It is used at connect, after an explicit control call and
// when UPower invalidates a property name.
func (c *Client) readAll() (bool, error) {
	for attempt := 0; attempt < 3; attempt++ {
		c.mu.Lock()
		generation := c.propertyGeneration
		conn := c.conn
		path := c.path
		c.mu.Unlock()
		if conn == nil || path == "" {
			return false, fmt.Errorf("upower is not connected")
		}
		obj := conn.Object("org.freedesktop.UPower", path)
		var props map[string]dbus.Variant
		if err := obj.Call("org.freedesktop.DBus.Properties.GetAll", 0, "org.freedesktop.UPower.Device").Store(&props); err != nil {
			return false, fmt.Errorf("get properties: %w", err)
		}
		changed, applied := c.applyFullProperties(generation, props)
		if applied {
			return changed, nil
		}
	}
	// A stream of signals constantly superseded the reply. Their state is newer
	// than anything GetAll can provide, so skipping this stale reply is safe.
	return false, nil
}

// applyFullProperties applies a GetAll reply only if no PropertiesChanged
// signal has landed since the read began.
func (c *Client) applyFullProperties(generation uint64, props map[string]dbus.Variant) (changed, applied bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.propertyGeneration != generation {
		return false, false
	}
	return c.applyPropertiesLocked(props), true
}

// applyPropertiesLocked applies a full or partial PropertiesChanged map and
// reports whether any value the caller cares about changed. The caller holds
// c.mu. Every property is only overwritten by a value of its real D-Bus type,
// so a malformed signal never zeroes a good reading.
func (c *Client) applyPropertiesLocked(props map[string]dbus.Variant) bool {
	changed := false
	if v, ok := props["Percentage"]; ok {
		if f, ok := v.Value().(float64); ok {
			percentage := int(math.Round(f))
			changed = changed || !c.hasPercentage || percentage != c.percentage
			c.percentage = percentage
			c.hasPercentage = true
		}
	}
	if v, ok := props["State"]; ok {
		if s, ok := v.Value().(uint32); ok {
			changed = changed || !c.hasState || s != c.state
			c.state = s
			c.hasState = true
		}
	}
	if v, ok := props["NativePath"]; ok {
		if s, ok := v.Value().(string); ok {
			changed = changed || s != c.nativePath
			c.nativePath = s
		}
	}
	if v, ok := props["ChargeThresholdSupported"]; ok {
		if supported, ok := v.Value().(bool); ok {
			changed = changed || supported != c.thresholdSupported
			c.thresholdSupported = supported
		}
	}
	if v, ok := props["ChargeThresholdEnabled"]; ok {
		if enabled, ok := v.Value().(bool); ok {
			changed = changed || enabled != c.thresholdEnabled
			c.thresholdEnabled = enabled
		}
	}
	if v, ok := props["ChargeEndThreshold"]; ok {
		if end, ok := v.Value().(uint32); ok {
			changed = changed || int(end) != c.chargeEndThreshold
			c.chargeEndThreshold = int(end)
		}
	}
	c.ok = c.hasPercentage && c.hasState
	return changed
}

func (c *Client) watch() {
	for {
		select {
		case <-c.done:
			return
		case signal, open := <-c.signals:
			if !open {
				return
			}
			// Closing the connection also closes the signal channel, but a
			// closed done channel must win even if a queued signal is ready.
			select {
			case <-c.done:
				return
			default:
			}
			if signal.Name != "org.freedesktop.DBus.Properties.PropertiesChanged" {
				continue
			}
			changed, invalidated, ok := parsePropertiesChanged(signal.Body)
			if !ok {
				continue
			}
			c.mu.Lock()
			c.propertyGeneration++
			changedState := c.applyPropertiesLocked(changed)
			c.mu.Unlock()
			if invalidatedNeedsRefresh(invalidated) {
				refreshed, err := c.readAll()
				if err == nil {
					changedState = changedState || refreshed
				}
			}
			if changedState {
				c.notifyUpdate()
			}
		}
	}
}

// parsePropertiesChanged validates one PropertiesChanged body and extracts the
// changed map and the invalidated property-name list. Traditional signals have
// two body elements; a third []string lists names whose value must be re-read.
func parsePropertiesChanged(body []interface{}) (map[string]dbus.Variant, []string, bool) {
	if len(body) < 2 {
		return nil, nil, false
	}
	iface, ok := body[0].(string)
	if !ok || iface != "org.freedesktop.UPower.Device" {
		return nil, nil, false
	}
	changed, ok := body[1].(map[string]dbus.Variant)
	if !ok {
		return nil, nil, false
	}
	var invalidated []string
	if len(body) >= 3 {
		invalidated, _ = body[2].([]string)
	}
	return changed, invalidated, true
}

// invalidatedNeedsRefresh reports whether a PropertiesChanged invalidated list
// names any value the battery card or charge controls depend on.
func invalidatedNeedsRefresh(names []string) bool {
	for _, name := range names {
		switch name {
		case "Percentage", "State", "IsPresent", "NativePath",
			"ChargeThresholdSupported", "ChargeThresholdEnabled",
			"ChargeStartThreshold", "ChargeEndThreshold", "ChargeThresholdSettingsSupported":
			return true
		}
	}
	return false
}

// notifyUpdate posts one pending update without ever blocking an event
// handler. A closed client (nil channel) is a no-op.
func (c *Client) notifyUpdate() {
	if c.updates == nil {
		return
	}
	select {
	case c.updates <- struct{}{}:
	default:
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
