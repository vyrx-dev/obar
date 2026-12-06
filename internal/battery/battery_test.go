package battery

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func batteryPropertiesChanged(changed map[string]dbus.Variant) *dbus.Signal {
	return &dbus.Signal{
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []interface{}{"org.freedesktop.UPower.Device", changed, []string{}},
	}
}

func waitForBattery(t *testing.T, c *Client, what string, want func(int, uint32, bool) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if want(c.Snapshot()) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	percentage, state, ok := c.Snapshot()
	t.Fatalf("%s: snapshot = %d, %d, %v", what, percentage, state, ok)
}

func drainUpdates(c *Client) bool {
	select {
	case <-c.updates:
		return true
	default:
		return false
	}
}

func TestWatchAppliesPercentageAndState(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1), signals: make(chan *dbus.Signal, 4)}
	go c.watch()
	defer close(c.signals)

	percentage, state, ok := c.Snapshot()
	if percentage != 0 || state != 0 || ok {
		t.Fatalf("initial snapshot = %d, %d, %v", percentage, state, ok)
	}

	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(79.6),
		"State":      dbus.MakeVariant(uint32(2)), // discharging
	})
	waitForBattery(t, c, "discharging", func(percentage int, state uint32, ok bool) bool {
		return percentage == 80 && state == 2 && ok
	})
	if !drainUpdates(c) {
		t.Fatal("a changed reading did not signal an update")
	}

	// A charging laptop at a low level keeps the rounded value and state.
	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(9.4),
		"State":      dbus.MakeVariant(uint32(1)), // charging
	})
	waitForBattery(t, c, "charging", func(percentage int, state uint32, ok bool) bool {
		return percentage == 9 && state == 1 && ok
	})
	if !drainUpdates(c) {
		t.Fatal("the charging change did not signal an update")
	}
}

func TestWatchIgnoresUnchangedWrongTypedAndMissingValues(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1), signals: make(chan *dbus.Signal, 4)}
	go c.watch()
	defer close(c.signals)

	// A value with no state is not a usable reading yet.
	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(50.0),
	})
	waitForBattery(t, c, "percentage only", func(percentage int, state uint32, ok bool) bool {
		return percentage == 50 && !ok
	})
	drainUpdates(c)

	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"State": dbus.MakeVariant(uint32(4)), // fully charged
	})
	waitForBattery(t, c, "state completes the reading", func(percentage int, state uint32, ok bool) bool {
		return percentage == 50 && state == 4 && ok
	})
	drainUpdates(c)

	// Repeating the same values is not a change.
	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(50.0),
		"State":      dbus.MakeVariant(uint32(4)),
	})
	time.Sleep(20 * time.Millisecond)
	if drainUpdates(c) {
		t.Fatal("an unchanged reading signalled an update")
	}

	// A wrong type is ignored instead of zeroing a known value.
	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant("fifty"),
		"State":      dbus.MakeVariant("charging"),
	})
	time.Sleep(20 * time.Millisecond)
	if percentage, state, ok := c.Snapshot(); percentage != 50 || state != 4 || !ok {
		t.Fatalf("wrong types changed the snapshot: %d, %d, %v", percentage, state, ok)
	}
	if drainUpdates(c) {
		t.Fatal("a wrong-typed reading signalled an update")
	}

	// Unrelated interfaces, short bodies and unknown signals are ignored.
	c.signals <- &dbus.Signal{
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []interface{}{"org.example.Other", map[string]dbus.Variant{
			"Percentage": dbus.MakeVariant(1.0),
		}, []string{}},
	}
	c.signals <- &dbus.Signal{
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []interface{}{"org.freedesktop.UPower.Device"},
	}
	c.signals <- &dbus.Signal{Name: "org.example.Other"}
	time.Sleep(20 * time.Millisecond)
	if percentage, state, ok := c.Snapshot(); percentage != 50 || state != 4 || !ok {
		t.Fatalf("unrelated signals changed the snapshot: %d, %d, %v", percentage, state, ok)
	}
	if drainUpdates(c) {
		t.Fatal("an unrelated signal signalled an update")
	}
}

func TestSnapshotWithoutAReadingIsUnavailable(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1)}
	if percentage, state, ok := c.Snapshot(); percentage != 0 || state != 0 || ok {
		t.Fatalf("empty client = %d, %d, %v, want unavailable zeros", percentage, state, ok)
	}
	if c.Updates() == nil {
		t.Fatal("Updates() returned a nil channel")
	}
}
