package battery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// withPowerSupplyRoot points the pure sysfs helpers at a temp directory and
// restores the kernel path after the test.
func withPowerSupplyRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	previous := powerSupplyRoot
	powerSupplyRoot = root
	t.Cleanup(func() { powerSupplyRoot = previous })
	return root
}

// writeFakeThreshold creates one fake power-supply attribute.
func writeFakeThreshold(t *testing.T, root, native, value string) string {
	t.Helper()
	dir := filepath.Join(root, native)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, thresholdFileName)
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestThresholdUnsupportedHardware(t *testing.T) {
	withPowerSupplyRoot(t)
	c := &Client{updates: make(chan struct{}, 1)}

	threshold := c.Threshold()
	if threshold.Supported {
		t.Fatalf("desktop threshold = %+v, want Supported: false", threshold)
	}
	if threshold.Enabled || threshold.End != 0 || threshold.UPowerMethod || threshold.WritableSysfs {
		t.Fatalf("desktop threshold = %+v, want an empty state", threshold)
	}
	if !errors.Is(c.SetChargeThreshold(80), ErrThresholdUnsupported) {
		t.Fatal("unsupported hardware did not return ErrThresholdUnsupported")
	}
	if !errors.Is(c.SetChargeThresholdEnabled(true), ErrThresholdUnsupported) {
		t.Fatal("unsupported hardware did not reject the boolean charge toggle")
	}
}

func TestThresholdLiveSysfsPrecedence(t *testing.T) {
	root := withPowerSupplyRoot(t)
	path := writeFakeThreshold(t, root, "BAT0", "85\n")
	c := &Client{
		updates:            make(chan struct{}, 1),
		nativePath:         "BAT0",
		thresholdSupported: true,
		thresholdEnabled:   false,
		chargeEndThreshold: 80,
	}

	threshold := c.Threshold()
	if !threshold.Supported || !threshold.Enabled || threshold.End != 85 {
		t.Fatalf("live threshold = %+v, want supported/enabled/85", threshold)
	}
	if threshold.UPowerEnd != 80 || !threshold.UPowerMethod {
		t.Fatalf("upower fields = %+v, want end 80 and method true", threshold)
	}
	if !threshold.WritableSysfs || threshold.SysfsPath != path {
		t.Fatalf("sysfs fields = %+v, want writable %s", threshold, path)
	}

	if err := os.WriteFile(path, []byte("100\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	threshold = c.Threshold()
	if threshold.Enabled || threshold.End != 100 {
		t.Fatalf("full charge threshold = %+v, want disabled/100", threshold)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	threshold = c.Threshold()
	if !threshold.Supported || threshold.Enabled || threshold.End != 80 {
		t.Fatalf("upower fallback = %+v, want supported/disabled/80", threshold)
	}
	if threshold.WritableSysfs {
		t.Fatalf("a missing sysfs file reported writable: %+v", threshold)
	}
}

func TestThresholdWritesPresets(t *testing.T) {
	root := withPowerSupplyRoot(t)
	path := writeFakeThreshold(t, root, "BAT0", "100\n")
	c := &Client{updates: make(chan struct{}, 1), nativePath: "BAT0"}

	for _, percent := range []int{60, 80, 100} {
		if err := c.SetChargeThreshold(percent); err != nil {
			t.Fatalf("SetChargeThreshold(%d): %v", percent, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("%d\n", percent); string(data) != want {
			t.Fatalf("SetChargeThreshold(%d) wrote %q, want %q", percent, data, want)
		}
		if !drainUpdates(c) {
			t.Fatalf("SetChargeThreshold(%d) did not signal an update", percent)
		}
		threshold := c.Threshold()
		if threshold.End != percent {
			t.Fatalf("SetChargeThreshold(%d) threshold end = %d", percent, threshold.End)
		}
		if want := percent < 100; threshold.Enabled != want {
			t.Fatalf("SetChargeThreshold(%d) enabled = %v, want %v", percent, threshold.Enabled, want)
		}
	}
	// A sysfs write never invents UPower capability or its configured end.
	if c.thresholdSupported || c.thresholdEnabled || c.chargeEndThreshold != 0 {
		t.Fatalf("sysfs write mutated UPower fields: supported=%v enabled=%v end=%d",
			c.thresholdSupported, c.thresholdEnabled, c.chargeEndThreshold)
	}
}

func TestThresholdRejectsOutOfRange(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1)}
	for _, percent := range []int{-1, 0, 19, 101, 150} {
		if err := c.SetChargeThreshold(percent); !errors.Is(err, ErrThresholdRange) {
			t.Fatalf("SetChargeThreshold(%d) = %v, want ErrThresholdRange", percent, err)
		}
	}
}

func TestReadSysfsThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), thresholdFileName)
	cases := []struct {
		body string
		want int
		ok   bool
	}{
		{"80\n", 80, true},
		{" 60 \n", 60, true},
		{"0", 0, true},
		{"100", 100, true},
		{"101", 0, false},
		{"-1", 0, false},
		{"not-a-number", 0, false},
		{"", 0, false},
	}
	for _, tc := range cases {
		if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		got, ok := readSysfsThreshold(path)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("readSysfsThreshold(%q) = %d/%v, want %d/%v", tc.body, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := readSysfsThreshold(filepath.Join(t.TempDir(), "missing")); ok {
		t.Fatal("a missing file parsed as a threshold")
	}
	if _, ok := readSysfsThreshold(""); ok {
		t.Fatal("an empty path parsed as a threshold")
	}
}

func TestThresholdNativePathValidation(t *testing.T) {
	root := withPowerSupplyRoot(t)

	want := filepath.Join(root, "BAT0", thresholdFileName)
	for _, native := range []string{"BAT0", ""} {
		if got := thresholdSysfsPath(native); got != want {
			t.Fatalf("thresholdSysfsPath(%q) = %q, want %q", native, got, want)
		}
	}
	if got, want := thresholdSysfsPath("macsmc-battery"), filepath.Join(root, "macsmc-battery", thresholdFileName); got != want {
		t.Fatalf("hyphenated native path = %q, want %q", got, want)
	}
	for _, native := range []string{"..", "../BAT0", "BAT0/../BAT1", "BAT/0", "bad name", "BAT0\n", "BAT0\x00"} {
		if got := thresholdSysfsPath(native); got != "" {
			t.Fatalf("thresholdSysfsPath(%q) = %q, want rejection", native, got)
		}
	}
}

func TestSysfsWritableUsesAccess(t *testing.T) {
	root := withPowerSupplyRoot(t)
	path := writeFakeThreshold(t, root, "BAT0", "80\n")
	if !sysfsWritable(path) {
		t.Fatalf("a temp attribute %s is not writable", path)
	}
	if sysfsWritable(filepath.Join(root, "missing")) {
		t.Fatal("a missing attribute reported writable")
	}
	if sysfsWritable("") {
		t.Fatal("an empty path reported writable")
	}
}

func TestThresholdCallErrorLabelsPermission(t *testing.T) {
	if thresholdCallError(nil) != nil {
		t.Fatal("nil D-Bus error was labelled")
	}
	permission := thresholdCallError(errors.New("org.freedesktop.DBus.Error.AccessDenied: not permitted"))
	if permission == nil || !strings.Contains(permission.Error(), "permission denied") {
		t.Fatalf("permission error = %v", permission)
	}
	generic := thresholdCallError(errors.New("input/output error"))
	if generic == nil || !strings.Contains(generic.Error(), "enable charge threshold") {
		t.Fatalf("generic error = %v", generic)
	}
}

func TestWatchAppliesThresholdProperties(t *testing.T) {
	root := withPowerSupplyRoot(t)
	writeFakeThreshold(t, root, "BAT0", "80\n")
	c := &Client{updates: make(chan struct{}, 1), signals: make(chan *dbus.Signal, 4)}
	go c.watch()
	defer close(c.signals)

	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"NativePath":               dbus.MakeVariant("BAT0"),
		"ChargeThresholdSupported": dbus.MakeVariant(true),
		"ChargeThresholdEnabled":   dbus.MakeVariant(true),
		"ChargeEndThreshold":       dbus.MakeVariant(uint32(80)),
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		c.mu.Lock()
		applied := c.nativePath == "BAT0" && c.thresholdSupported && c.thresholdEnabled && c.chargeEndThreshold == 80
		c.mu.Unlock()
		if applied {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("threshold properties were not applied")
		}
		time.Sleep(time.Millisecond)
	}
	if !drainUpdates(c) {
		t.Fatal("a threshold property change did not signal an update")
	}
	threshold := c.Threshold()
	if !threshold.Supported || !threshold.Enabled || threshold.End != 80 || !threshold.UPowerMethod {
		t.Fatalf("threshold after signal = %+v", threshold)
	}
}

func TestParsePropertiesChangedBody(t *testing.T) {
	changed := map[string]dbus.Variant{"Percentage": dbus.MakeVariant(42.0)}
	gotChanged, invalidated, ok := parsePropertiesChanged([]interface{}{
		"org.freedesktop.UPower.Device", changed, []string{"ChargeEndThreshold"},
	})
	if !ok || len(gotChanged) != 1 || len(invalidated) != 1 || invalidated[0] != "ChargeEndThreshold" {
		t.Fatalf("parsed = %+v / %+v / %v", gotChanged, invalidated, ok)
	}

	gotChanged, invalidated, ok = parsePropertiesChanged([]interface{}{
		"org.freedesktop.UPower.Device", changed,
	})
	if !ok || len(gotChanged) != 1 || invalidated != nil {
		t.Fatalf("two-element body = %+v / %+v / %v", gotChanged, invalidated, ok)
	}

	for _, body := range [][]interface{}{
		nil,
		{"org.freedesktop.UPower.Device"},
		{"org.example.Other", changed},
		{"org.freedesktop.UPower.Device", "not-a-map"},
	} {
		if _, _, ok := parsePropertiesChanged(body); ok {
			t.Fatalf("body %+v parsed successfully", body)
		}
	}
}

func TestInvalidatedNeedsRefresh(t *testing.T) {
	for _, name := range []string{
		"Percentage", "State", "IsPresent", "ChargeThresholdSupported",
		"ChargeThresholdEnabled", "ChargeStartThreshold", "ChargeEndThreshold",
		"ChargeThresholdSettingsSupported",
	} {
		if !invalidatedNeedsRefresh([]string{"Unrelated", name}) {
			t.Fatalf("invalidated %q did not request a refresh", name)
		}
	}
	if invalidatedNeedsRefresh([]string{"Brightness", "Unrelated"}) {
		t.Fatal("an unrelated invalidated name requested a refresh")
	}
	if invalidatedNeedsRefresh(nil) {
		t.Fatal("an empty invalidated list requested a refresh")
	}
}

func TestWatchHandlesInvalidatedPropertyList(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1), signals: make(chan *dbus.Signal, 4)}
	go c.watch()
	defer close(c.signals)

	c.signals <- &dbus.Signal{
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []interface{}{
			"org.freedesktop.UPower.Device",
			map[string]dbus.Variant{"Percentage": dbus.MakeVariant(64.0)},
			[]string{"ChargeEndThreshold", "ChargeThresholdEnabled"},
		},
	}
	waitForBattery(t, c, "percentage with invalidated threshold", func(percentage int, state uint32, ok bool) bool {
		return percentage == 64
	})
	if !drainUpdates(c) {
		t.Fatal("a signal with invalidated names did not signal an update")
	}
}

func TestStaleGetAllCannotOverwriteNewerSignal(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1)}
	c.mu.Lock()
	c.propertyGeneration = 1
	c.mu.Unlock()

	// A newer PropertiesChanged signal lands while GetAll is in flight.
	c.mu.Lock()
	c.propertyGeneration++
	c.applyPropertiesLocked(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(81.0),
		"State":      dbus.MakeVariant(uint32(2)),
	})
	c.mu.Unlock()

	changed, applied := c.applyFullProperties(1, map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(12.0),
		"State":      dbus.MakeVariant(uint32(1)),
	})
	if applied || changed {
		t.Fatalf("stale GetAll applied=%v changed=%v, want false/false", applied, changed)
	}
	percentage, state, ok := c.Snapshot()
	if percentage != 81 || state != 2 || !ok {
		t.Fatalf("snapshot = %d/%d/%v, want the newer signal 81/2/true", percentage, state, ok)
	}

	// A reply from the current generation is accepted.
	c.mu.Lock()
	generation := c.propertyGeneration
	c.mu.Unlock()
	changed, applied = c.applyFullProperties(generation, map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(90.0),
		"State":      dbus.MakeVariant(uint32(4)),
	})
	if !applied || !changed {
		t.Fatalf("current GetAll applied=%v changed=%v, want true/true", applied, changed)
	}
	if percentage, state, _ := c.Snapshot(); percentage != 90 || state != 4 {
		t.Fatalf("snapshot after current reply = %d/%d", percentage, state)
	}
}

const fakeBatteryPath = dbus.ObjectPath("/org/freedesktop/UPower/devices/battery_BAT0")

// fakeObject answers the one D-Bus call a test cares about.
type fakeObject struct {
	call func(method string) *dbus.Call
}

func (o fakeObject) Call(method string, _ dbus.Flags, _ ...any) *dbus.Call {
	return o.call(method)
}

func (o fakeObject) CallWithContext(_ context.Context, method string, _ dbus.Flags, _ ...any) *dbus.Call {
	return o.call(method)
}

func (o fakeObject) Go(method string, _ dbus.Flags, _ chan *dbus.Call, _ ...any) *dbus.Call {
	return o.call(method)
}

func (o fakeObject) GoWithContext(_ context.Context, method string, _ dbus.Flags, _ chan *dbus.Call, _ ...any) *dbus.Call {
	return o.call(method)
}

func (o fakeObject) AddMatchSignal(string, string, ...dbus.MatchOption) *dbus.Call {
	return &dbus.Call{}
}
func (o fakeObject) RemoveMatchSignal(string, string, ...dbus.MatchOption) *dbus.Call {
	return &dbus.Call{}
}
func (o fakeObject) GetProperty(string) (dbus.Variant, error) { return dbus.Variant{}, nil }
func (o fakeObject) StoreProperty(string, any) error          { return nil }
func (o fakeObject) SetProperty(string, any) error            { return nil }
func (o fakeObject) Destination() string                      { return "org.freedesktop.UPower" }
func (o fakeObject) Path() dbus.ObjectPath                    { return fakeBatteryPath }

// fakeConn stands in for the dedicated system-bus connection so the failed
// initialization cleanup can be observed without a live UPower daemon.
type fakeConn struct {
	object     func(dest string, path dbus.ObjectPath) dbus.BusObject
	matchErr   error
	closeCount int
}

func (f *fakeConn) Object(dest string, path dbus.ObjectPath) dbus.BusObject {
	if f.object != nil {
		return f.object(dest, path)
	}
	return fakeObject{call: func(string) *dbus.Call { return &dbus.Call{Err: errors.New("unexpected call")} }}
}

func (f *fakeConn) AddMatchSignal(...dbus.MatchOption) error { return f.matchErr }
func (f *fakeConn) Signal(chan<- *dbus.Signal)               {}
func (f *fakeConn) Close() error                             { f.closeCount++; return nil }

func withFakeBus(t *testing.T, conn *fakeConn) {
	t.Helper()
	previous := connectSystemBus
	connectSystemBus = func() (dbusConn, error) { return conn, nil }
	t.Cleanup(func() { connectSystemBus = previous })
}

// batteryObject answers EnumerateDevices with one battery and GetAll with a
// full reading.
func batteryObject() func(string, dbus.ObjectPath) dbus.BusObject {
	return func(string, dbus.ObjectPath) dbus.BusObject {
		return fakeObject{call: func(method string) *dbus.Call {
			switch method {
			case "org.freedesktop.UPower.EnumerateDevices":
				return &dbus.Call{Body: []any{[]dbus.ObjectPath{fakeBatteryPath}}}
			case "org.freedesktop.DBus.Properties.GetAll":
				return &dbus.Call{Body: []any{map[string]dbus.Variant{
					"Percentage": dbus.MakeVariant(87.0),
					"State":      dbus.MakeVariant(uint32(2)),
					"NativePath": dbus.MakeVariant("BAT0"),
				}}}
			}
			return &dbus.Call{Err: fmt.Errorf("unexpected call %s", method)}
		}}
	}
}

func TestFailedInitClosesTheBusConnection(t *testing.T) {
	tests := []struct {
		name string
		conn *fakeConn
	}{
		{
			name: "enumeration fails",
			conn: &fakeConn{object: func(string, dbus.ObjectPath) dbus.BusObject {
				return fakeObject{call: func(string) *dbus.Call { return &dbus.Call{Err: errors.New("no upower")} }}
			}},
		},
		{
			name: "no battery device",
			conn: &fakeConn{object: func(string, dbus.ObjectPath) dbus.BusObject {
				return fakeObject{call: func(string) *dbus.Call {
					return &dbus.Call{Body: []any{[]dbus.ObjectPath{"/org/freedesktop/UPower/devices/line_power_AC"}}}
				}}
			}},
		},
		{
			name: "match signal fails",
			conn: &fakeConn{object: batteryObject(), matchErr: errors.New("match failed")},
		},
		{
			name: "property read fails",
			conn: &fakeConn{object: func(string, dbus.ObjectPath) dbus.BusObject {
				return fakeObject{call: func(method string) *dbus.Call {
					if method == "org.freedesktop.UPower.EnumerateDevices" {
						return &dbus.Call{Body: []any{[]dbus.ObjectPath{fakeBatteryPath}}}
					}
					return &dbus.Call{Err: errors.New("get all failed")}
				}}
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withFakeBus(t, tt.conn)
			c := New()
			c.Close()
			if tt.conn.closeCount != 1 {
				t.Fatalf("close calls = %d, want the failed connection closed exactly once", tt.conn.closeCount)
			}
			if c.conn != nil {
				t.Fatalf("failed client kept a connection: %v", c.conn)
			}
		})
	}
}

func TestCloseReleasesTheBusConnectionAndJoinsTheWatcher(t *testing.T) {
	conn := &fakeConn{object: batteryObject()}
	withFakeBus(t, conn)
	c := New()
	if percentage, state, ok := c.Snapshot(); !ok || percentage != 87 || state != 2 {
		t.Fatalf("live snapshot = %d, %d, %v, want 87, 2, true", percentage, state, ok)
	}
	if conn.closeCount != 0 {
		t.Fatal("a healthy connection was closed before Close")
	}

	c.Close()
	c.Close()
	if conn.closeCount != 1 {
		t.Fatalf("close calls = %d, want one", conn.closeCount)
	}
}

func TestCloseUnblocksTheWatcherWithoutAClosedSignalChannel(t *testing.T) {
	c := &Client{updates: make(chan struct{}, 1), signals: make(chan *dbus.Signal, 4), done: make(chan struct{})}
	c.startWatch()
	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(42.5),
		"State":      dbus.MakeVariant(uint32(1)),
	})
	waitForBattery(t, c, "watcher alive", func(percentage int, state uint32, ok bool) bool {
		return percentage == 43 && state == 1 && ok
	})

	// Close must join the watcher even though no connection ever closed the
	// signal channel. A second Close must return immediately too.
	c.Close()
	c.Close()

	c.signals <- batteryPropertiesChanged(map[string]dbus.Variant{"Percentage": dbus.MakeVariant(1.0)})
	time.Sleep(20 * time.Millisecond)
	if percentage, _, _ := c.Snapshot(); percentage != 43 {
		t.Fatalf("snapshot = %d after Close, want the watcher to be gone", percentage)
	}
}
