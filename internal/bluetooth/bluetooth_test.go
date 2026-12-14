package bluetooth

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	adapterPath   = dbus.ObjectPath("/org/bluez/hci0")
	budsPath      = dbus.ObjectPath("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_FF")
	gamepadPath   = dbus.ObjectPath("/org/bluez/hci0/dev_11_22_33_44_55_66")
	otherDevice   = dbus.ObjectPath("/org/bluez/hci0/dev_00_00_00_00_00_01")
	secondAdapter = dbus.ObjectPath("/org/bluez/hci1")
)

func adapterFixture() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Powered":      dbus.MakeVariant(true),
		"Discovering":  dbus.MakeVariant(false),
		"Discoverable": dbus.MakeVariant(false),
		"Pairable":     dbus.MakeVariant(true),
		"Name":         dbus.MakeVariant("hci0"),
		"Address":      dbus.MakeVariant("00:11:22:33:44:55"),
	}
}

func budsFixture() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Address":   dbus.MakeVariant("AA:BB:CC:DD:EE:FF"),
		"Alias":     dbus.MakeVariant("OnePlus Buds 4"),
		"Name":      dbus.MakeVariant("OnePlus Buds 4 (old name)"),
		"Icon":      dbus.MakeVariant("audio-headphones"),
		"Class":     dbus.MakeVariant(uint32(0x00240418)),
		"Paired":    dbus.MakeVariant(true),
		"Bonded":    dbus.MakeVariant(true),
		"Trusted":   dbus.MakeVariant(true),
		"Connected": dbus.MakeVariant(true),
		"RSSI":      dbus.MakeVariant(int16(-55)),
	}
}

func gamepadFixture() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Address":   dbus.MakeVariant("11:22:33:44:55:66"),
		"Alias":     dbus.MakeVariant("Xbox Wireless Controller"),
		"Icon":      dbus.MakeVariant("input-gaming"),
		"Class":     dbus.MakeVariant(uint32(0x000508)),
		"Paired":    dbus.MakeVariant(false),
		"Bonded":    dbus.MakeVariant(false),
		"Connected": dbus.MakeVariant(false),
		"RSSI":      dbus.MakeVariant(int16(-70)),
	}
}

func batteryFixture() map[string]dbus.Variant {
	return map[string]dbus.Variant{"Percentage": dbus.MakeVariant(byte(30))}
}

func testClient() *Client {
	return &Client{
		adapters:   make(map[dbus.ObjectPath]adapter),
		devices:    make(map[dbus.ObjectPath]device),
		operations: make(map[dbus.ObjectPath]bool),
		update:     make(chan struct{}, 1),
		done:       make(chan struct{}),
	}
}

func (c *Client) publishForTest() {
	c.mu.Lock()
	c.publishLocked()
	c.mu.Unlock()
}

func hasUpdate(c *Client) bool {
	select {
	case <-c.update:
		return true
	default:
		return false
	}
}

func TestMergeAdapter(t *testing.T) {
	merged := mergeAdapter(adapter{}, adapterFixture())
	if !merged.powered || merged.discovering || merged.discoverable || !merged.pairable {
		t.Fatalf("adapter state = %+v", merged)
	}
	if merged.name != "hci0" || merged.address != "00:11:22:33:44:55" {
		t.Fatalf("adapter identity = %+v", merged)
	}

	// A partial update touches only the properties it carries.
	partial := mergeAdapter(merged, map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	if partial.powered || partial.name != merged.name || !partial.pairable {
		t.Fatalf("partial merge = %+v", partial)
	}

	// Wrongly typed properties are ignored rather than zeroed.
	bad := mergeAdapter(merged, map[string]dbus.Variant{
		"Powered": dbus.MakeVariant("yes"),
		"Name":    dbus.MakeVariant(42),
	})
	if !bad.powered || bad.name != "hci0" {
		t.Fatalf("bad types changed the adapter: %+v", bad)
	}
}

func TestMergeDevice(t *testing.T) {
	buds := mergeDevice(device{}, budsFixture())
	if buds.name != "OnePlus Buds 4" {
		t.Fatalf("Alias must win over Name, got %q", buds.name)
	}
	if buds.address != "AA:BB:CC:DD:EE:FF" || buds.icon != "audio-headphones" {
		t.Fatalf("device identity = %+v", buds)
	}
	if !buds.paired || !buds.bonded || !buds.trusted || !buds.connected {
		t.Fatalf("device flags = %+v", buds)
	}
	if !buds.hasRSSI || buds.rssi != -55 {
		t.Fatalf("RSSI = %d (present %v), want -55", buds.rssi, buds.hasRSSI)
	}

	gamepad := mergeDevice(device{}, gamepadFixture())
	if gamepad.hasRSSI != true || gamepad.rssi != -70 {
		t.Fatalf("gamepad RSSI = %d (present %v)", gamepad.rssi, gamepad.hasRSSI)
	}

	// BlueZ's Name is the fallback when an alias is missing.
	named := mergeDevice(device{}, map[string]dbus.Variant{"Name": dbus.MakeVariant("Old Name")})
	if named.name != "Old Name" {
		t.Fatalf("Name fallback = %q", named.name)
	}

	// A partial update keeps an RSSI that was already known.
	kept := mergeDevice(buds, map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)})
	if kept.connected || !kept.hasRSSI || kept.rssi != -55 {
		t.Fatalf("partial device merge = %+v", kept)
	}

	// Wrong types must not clear a known value.
	bad := mergeDevice(buds, map[string]dbus.Variant{
		"Class": dbus.MakeVariant("nope"),
		"RSSI":  dbus.MakeVariant("nope"),
	})
	if bad.class != buds.class || bad.rssi != buds.rssi || !bad.hasRSSI {
		t.Fatalf("bad types changed the device: %+v", bad)
	}
}

func TestDeviceKnownIsPairedOrBonded(t *testing.T) {
	buds := mergeDevice(device{}, budsFixture())
	gamepad := mergeDevice(device{}, gamepadFixture())
	if !(Device{Paired: buds.paired, Bonded: buds.bonded}).Known() {
		t.Fatal("the paired/bonded buds must be known")
	}
	if (Device{Paired: gamepad.paired, Bonded: gamepad.bonded}).Known() {
		t.Fatal("the cached unpaired gamepad must not be known")
	}
	if !(Device{Paired: false, Bonded: true}).Known() {
		t.Fatal("a bonded-only device must be known")
	}
	if (Device{Paired: false, Bonded: false, Connected: true}).Known() {
		t.Fatal("a connection alone must not make a device known")
	}
}

func TestApplyBattery(t *testing.T) {
	current := device{}
	applyBattery(&current, batteryFixture())
	if !current.hasBattery || current.battery != 30 {
		t.Fatalf("battery = %d (present %v), want 30", current.battery, current.hasBattery)
	}

	fallback := device{}
	applyBattery(&fallback, map[string]dbus.Variant{"Battery": dbus.MakeVariant(byte(45))})
	if !fallback.hasBattery || fallback.battery != 45 {
		t.Fatalf("Battery fallback = %+v", fallback)
	}

	// Percentage wins when BlueZ publishes both keys.
	both := device{}
	applyBattery(&both, map[string]dbus.Variant{
		"Percentage": dbus.MakeVariant(byte(30)),
		"Battery":    dbus.MakeVariant(byte(99)),
	})
	if both.battery != 30 {
		t.Fatalf("battery = %d, want Percentage 30", both.battery)
	}

	// A wrong type leaves the previous value alone.
	ignored := device{battery: 30, hasBattery: true}
	applyBattery(&ignored, map[string]dbus.Variant{"Percentage": dbus.MakeVariant(int32(12))})
	if !ignored.hasBattery || ignored.battery != 30 {
		t.Fatalf("wrong type changed the battery: %+v", ignored)
	}

	// No key at all leaves the previous value alone.
	applyBattery(&ignored, map[string]dbus.Variant{"Other": dbus.MakeVariant(true)})
	if !ignored.hasBattery || ignored.battery != 30 {
		t.Fatalf("missing key changed the battery: %+v", ignored)
	}
}

func TestPublishLockedSortsAndDerivesState(t *testing.T) {
	c := testClient()
	c.adapters[secondAdapter] = mergeAdapter(adapter{}, adapterFixture())
	c.adapters[adapterPath] = adapter{powered: true, discovering: true, pairable: true}
	c.devices[otherDevice] = mergeDevice(device{}, map[string]dbus.Variant{"Alias": dbus.MakeVariant("Phone"), "Paired": dbus.MakeVariant(true)})
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())
	c.devices[gamepadPath] = mergeDevice(device{}, gamepadFixture())
	c.publishForTest()

	snapshot := c.Snapshot()
	if !snapshot.Present || !snapshot.Powered || !snapshot.Discovering {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapshot.AdapterPath != adapterPath {
		t.Fatalf("primary adapter = %q, want the sorted first %q", snapshot.AdapterPath, adapterPath)
	}
	if len(snapshot.Devices) != 3 {
		t.Fatalf("devices = %d, want 3", len(snapshot.Devices))
	}
	wantOrder := []dbus.ObjectPath{otherDevice, gamepadPath, budsPath}
	for i, want := range wantOrder {
		if snapshot.Devices[i].Path != want {
			t.Fatalf("device %d = %q, want %q (order %v)", i, snapshot.Devices[i].Path, want, pathsOf(snapshot.Devices))
		}
	}
	if !snapshot.ConnectedDevice() {
		t.Fatal("ConnectedDevice must be true while the buds are connected")
	}
	if !hasUpdate(c) {
		t.Fatal("a changed snapshot must signal an update")
	}
	if hasUpdate(c) {
		t.Fatal("one publish signalled twice")
	}

	// A name-less device falls back to its address.
	addressOnly := mergeDevice(device{}, map[string]dbus.Variant{"Address": dbus.MakeVariant("AA:AA:AA:AA:AA:AA")})
	if addressOnly.name != "" {
		t.Fatalf("fixture unexpectedly has a name: %q", addressOnly.name)
	}
	c.mu.Lock()
	c.devices[gamepadPath] = addressOnly
	c.publishLocked()
	c.mu.Unlock()
	if got, ok := c.Device(gamepadPath); !ok || got.Name != "AA:AA:AA:AA:AA:AA" {
		t.Fatalf("name fallback = %q (ok=%v)", got.Name, ok)
	}

	// Disconnecting every device makes ConnectedDevice false.
	c.mu.Lock()
	c.devices[budsPath] = mergeDevice(c.devices[budsPath], map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)})
	c.publishLocked()
	c.mu.Unlock()
	if c.Snapshot().ConnectedDevice() {
		t.Fatal("ConnectedDevice stayed true with no connected device")
	}
}

func TestPublishLockedReportsNamedDevices(t *testing.T) {
	c := testClient()
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())

	unnamed := mergeDevice(device{}, map[string]dbus.Variant{
		"Address": dbus.MakeVariant("42:F2:B4:39:72:5E"),
		"Alias":   dbus.MakeVariant("42-F2-B4-39-72-5E"),
	})
	if unnamed.name != "42-F2-B4-39-72-5E" {
		t.Fatalf("an address-only alias became the name: %q", unnamed.name)
	}
	c.devices[gamepadPath] = unnamed

	// BlueZ can report the address as the Alias while a real Name exists; the
	// dash and colon spellings of one address must not hide that Name.
	renamed := mergeDevice(device{}, map[string]dbus.Variant{
		"Address": dbus.MakeVariant("11:22:33:44:55:66"),
		"Alias":   dbus.MakeVariant("11-22-33-44-55-66"),
		"Name":    dbus.MakeVariant("JBL Flip 6"),
	})
	if renamed.name != "JBL Flip 6" {
		t.Fatalf("Name behind an address alias = %q", renamed.name)
	}
	c.devices[otherDevice] = renamed

	c.publishForTest()
	snapshot := c.Snapshot()

	byPath := make(map[dbus.ObjectPath]Device, len(snapshot.Devices))
	for _, device := range snapshot.Devices {
		byPath[device.Path] = device
	}
	if buds := byPath[budsPath]; !buds.Named {
		t.Fatalf("a real alias must be named: %+v", buds)
	}
	if pad := byPath[gamepadPath]; pad.Named || pad.Name != "42-F2-B4-39-72-5E" {
		t.Fatalf("an address alias must not be named: %+v", pad)
	}
	if flip := byPath[otherDevice]; !flip.Named || flip.Name != "JBL Flip 6" {
		t.Fatalf("a Name behind an address alias = %+v", flip)
	}
	// A nameless device stays in the snapshot; the card groups it, not the client.
	if len(snapshot.Devices) != 3 {
		t.Fatalf("devices = %v, want the unnamed device kept", pathsOf(snapshot.Devices))
	}
}

func TestPublishLockedHidesTheModuleWithoutAnAdapter(t *testing.T) {
	c := testClient()
	c.scanOwned = true
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())
	c.publishForTest()

	snapshot := c.Snapshot()
	if snapshot.Present {
		t.Fatal("Present must be false with no adapter")
	}
	if snapshot.AdapterPath != "" || snapshot.Powered || snapshot.Discovering {
		t.Fatalf("adapter state leaked without an adapter: %+v", snapshot)
	}
	// Cached devices stay in the snapshot; the glyph is hidden by Present.
	if len(snapshot.Devices) != 1 {
		t.Fatalf("cached devices = %d, want 1", len(snapshot.Devices))
	}
}

func TestHandleInterfacesAdded(t *testing.T) {
	c := testClient()
	c.handleInterfacesAdded([]interface{}{
		budsPath,
		map[string]map[string]dbus.Variant{deviceInterface: budsFixture()},
	})
	if !hasUpdate(c) {
		t.Fatal("adding a device must signal an update")
	}
	buds, ok := c.Device(budsPath)
	if !ok || !buds.Connected || buds.Name != "OnePlus Buds 4" {
		t.Fatalf("added device = %+v (ok=%v)", buds, ok)
	}
	if buds.HasBattery {
		t.Fatal("a device without Battery1 must start without a battery")
	}

	// Battery1 arrives as its own interface on the same object.
	c.handleInterfacesAdded([]interface{}{
		budsPath,
		map[string]map[string]dbus.Variant{batteryInterface: batteryFixture()},
	})
	if buds, _ := c.Device(budsPath); !buds.HasBattery || buds.Battery != 30 {
		t.Fatalf("battery after InterfacesAdded = %+v", buds)
	}

	// A Battery1-only add for a path with no Device1 is not a device.
	c.handleInterfacesAdded([]interface{}{
		otherDevice,
		map[string]map[string]dbus.Variant{batteryInterface: batteryFixture()},
	})
	if _, ok := c.Device(otherDevice); ok {
		t.Fatal("a Battery1-only signal invented a phantom device")
	}

	c.handleInterfacesAdded([]interface{}{
		adapterPath,
		map[string]map[string]dbus.Variant{adapterInterface: adapterFixture()},
	})
	snapshot := c.Snapshot()
	if !snapshot.Present || !snapshot.Powered || snapshot.AdapterPath != adapterPath {
		t.Fatalf("adapter after InterfacesAdded = %+v", snapshot)
	}

	// Malformed bodies are ignored, not panics.
	before := len(c.Snapshot().Devices)
	c.handleInterfacesAdded([]interface{}{"not-a-path", map[string]map[string]dbus.Variant{}})
	c.handleInterfacesAdded([]interface{}{gamepadPath, "not-interfaces"})
	c.handleInterfacesAdded(nil)
	if got := len(c.Snapshot().Devices); got != before {
		t.Fatalf("malformed signal changed the device count to %d", got)
	}
}

func TestHandleInterfacesRemoved(t *testing.T) {
	c := testClient()
	c.adapters[adapterPath] = mergeAdapter(adapter{}, adapterFixture())
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())
	applyBatteryInto(c, budsPath, batteryFixture())
	c.publishForTest()
	_ = hasUpdate(c)

	// Removing Battery1 keeps the device but drops the percentage.
	c.handleInterfacesRemoved([]interface{}{budsPath, []string{batteryInterface}})
	if buds, ok := c.Device(budsPath); !ok || buds.HasBattery {
		t.Fatalf("device after Battery1 removal = %+v (ok=%v)", buds, ok)
	}

	// Removing Device1 drops the row.
	c.handleInterfacesRemoved([]interface{}{budsPath, []string{deviceInterface}})
	if _, ok := c.Device(budsPath); ok {
		t.Fatal("device survived InterfacesRemoved")
	}

	// Removing the adapter hides the module and forgets scan ownership.
	c.scanOwned = true
	c.handleInterfacesRemoved([]interface{}{adapterPath, []string{adapterInterface}})
	if snapshot := c.Snapshot(); snapshot.Present || snapshot.ScanOwned {
		t.Fatalf("snapshot after adapter removal = %+v", snapshot)
	}

	// Malformed bodies are ignored.
	c.handleInterfacesRemoved([]interface{}{budsPath, "not-a-list"})
	c.handleInterfacesRemoved(nil)
}

func applyBatteryInto(c *Client, path dbus.ObjectPath, properties map[string]dbus.Variant) {
	c.mu.Lock()
	current := c.devices[path]
	applyBattery(&current, properties)
	c.devices[path] = current
	c.mu.Unlock()
}

func TestHandlePropertiesChanged(t *testing.T) {
	c := testClient()
	c.adapters[adapterPath] = adapter{powered: true, discovering: true}
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())
	c.devices[gamepadPath] = mergeDevice(device{}, gamepadFixture())
	c.scanOwned = true
	c.publishForTest()
	_ = hasUpdate(c)

	// A device property change lands on its own row.
	c.handlePropertiesChanged(budsPath, []interface{}{
		deviceInterface,
		map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)},
		[]string{},
	})
	if buds, _ := c.Device(budsPath); buds.Connected {
		t.Fatal("Connected=false was not applied")
	}
	if !hasUpdate(c) {
		t.Fatal("a device property change must signal an update")
	}

	// An absent RSSI leaves the known value alone; a present one replaces it.
	c.handlePropertiesChanged(gamepadPath, []interface{}{
		deviceInterface,
		map[string]dbus.Variant{"Alias": dbus.MakeVariant("Pad")},
		[]string{},
	})
	if pad, _ := c.Device(gamepadPath); !pad.HasRSSI || pad.RSSI != -70 || pad.Name != "Pad" {
		t.Fatalf("gamepad after alias change = %+v", pad)
	}
	c.handlePropertiesChanged(gamepadPath, []interface{}{
		deviceInterface,
		map[string]dbus.Variant{"RSSI": dbus.MakeVariant(int16(-42))},
		[]string{},
	})
	if pad, _ := c.Device(gamepadPath); !pad.HasRSSI || pad.RSSI != -42 {
		t.Fatalf("gamepad after RSSI change = %+v", pad)
	}

	// Discovering=false clears obar's scan ownership.
	c.handlePropertiesChanged(adapterPath, []interface{}{
		adapterInterface,
		map[string]dbus.Variant{"Discovering": dbus.MakeVariant(false)},
		[]string{},
	})
	if c.Snapshot().ScanOwned {
		t.Fatal("Discovering=false did not clear ScanOwned")
	}

	// Battery1's byte percentage updates the row.
	c.handlePropertiesChanged(budsPath, []interface{}{
		batteryInterface,
		batteryFixture(),
		[]string{},
	})
	if buds, _ := c.Device(budsPath); !buds.HasBattery || buds.Battery != 30 {
		t.Fatalf("battery after PropertiesChanged = %+v", buds)
	}

	// An unknown interface, an unknown path and a short body are ignored.
	_ = hasUpdate(c)
	c.handlePropertiesChanged(budsPath, []interface{}{"org.example.Other", map[string]dbus.Variant{}, []string{}})
	c.handlePropertiesChanged("/org/bluez/hci0/dev_FF", []interface{}{deviceInterface, map[string]dbus.Variant{}, []string{}})
	c.handlePropertiesChanged(budsPath, nil)
	if hasUpdate(c) {
		t.Fatal("an ignored signal still published an update")
	}
}

func TestHandleOwnerChange(t *testing.T) {
	c := testClient()
	c.adapters[adapterPath] = mergeAdapter(adapter{}, adapterFixture())
	c.devices[budsPath] = mergeDevice(device{}, budsFixture())
	c.scanOwned = true
	c.publishForTest()
	_ = hasUpdate(c)

	// BlueZ disappearing clears the tree and the scan it owned.
	c.handleOwner([]interface{}{service, ":1.23", ""})
	snapshot := c.Snapshot()
	if snapshot.Present || snapshot.ScanOwned || len(snapshot.Devices) != 0 {
		t.Fatalf("snapshot after BlueZ left = %+v", snapshot)
	}

	// NameOwnerChanged for another name is ignored.
	c.handleOwner([]interface{}{"org.example.Other", ":1.1", ""})
	c.handleOwner([]interface{}{service})
}

func pathsOf(devices []Device) []dbus.ObjectPath {
	paths := make([]dbus.ObjectPath, len(devices))
	for i, device := range devices {
		paths[i] = device.Path
	}
	return paths
}

// TestSetWithoutAConnectionReportsUnavailable: a client closed while an action
// was in flight has no connection left, so the property write reports it
// instead of dereferencing a nil bus.
func TestSetWithoutAConnectionReportsUnavailable(t *testing.T) {
	c := testClient()
	err := c.set(budsPath, deviceInterface, "Trusted", dbus.MakeVariant(true), propertyTimeout)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("set without a connection = %v, want ErrUnavailable", err)
	}
}

// fakeScanRunner stands in for the BlueZ discovery calls. A test can gate Start
// to hold the call in flight and drive the close race deterministically.
type fakeScanRunner struct {
	mu        sync.Mutex
	startErr  error
	stopErr   error
	started   chan struct{}
	release   chan struct{}
	starts    []dbus.ObjectPath
	stops     []dbus.ObjectPath
	refreshes int
}

func (f *fakeScanRunner) Start(adapter dbus.ObjectPath) error {
	f.mu.Lock()
	f.starts = append(f.starts, adapter)
	started, release, err := f.started, f.release, f.startErr
	f.mu.Unlock()
	if started != nil {
		close(started)
	}
	if release != nil {
		<-release
	}
	return err
}

func (f *fakeScanRunner) Stop(adapter dbus.ObjectPath) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops = append(f.stops, adapter)
	return f.stopErr
}

func (f *fakeScanRunner) Refresh() error {
	f.mu.Lock()
	f.refreshes++
	f.mu.Unlock()
	return nil
}

func (f *fakeScanRunner) setStopErr(err error) {
	f.mu.Lock()
	f.stopErr = err
	f.mu.Unlock()
}

func (f *fakeScanRunner) startCalls() []dbus.ObjectPath {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]dbus.ObjectPath(nil), f.starts...)
}

func (f *fakeScanRunner) stopCalls() []dbus.ObjectPath {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]dbus.ObjectPath(nil), f.stops...)
}

func (f *fakeScanRunner) refreshCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshes
}

func discoveryClient(t *testing.T) (*Client, *fakeScanRunner) {
	t.Helper()
	c := testClient()
	c.adapters[adapterPath] = mergeAdapter(adapter{}, adapterFixture())
	runner := &fakeScanRunner{}
	c.runner = runner
	return c, runner
}

func waitForCondition(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestStartDiscoveryRequiresAPoweredAdapter(t *testing.T) {
	c, runner := discoveryClient(t)
	c.mu.Lock()
	c.adapters[adapterPath] = mergeAdapter(c.adapters[adapterPath], map[string]dbus.Variant{
		"Powered": dbus.MakeVariant(false),
	})
	c.publishLocked()
	c.mu.Unlock()

	if err := c.StartDiscovery(); !errors.Is(err, ErrAdapterOff) {
		t.Fatalf("start on an off adapter = %v, want ErrAdapterOff", err)
	}
	if got := runner.startCalls(); len(got) != 0 {
		t.Fatalf("StartDiscovery reached BlueZ: %v", got)
	}

	empty := testClient()
	empty.runner = runner
	if err := empty.StartDiscovery(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("start without an adapter = %v, want ErrUnavailable", err)
	}
}

// A card that closes while BlueZ's StartDiscovery is still in flight must not
// leave discovery running: the reply is stale, so obar immediately releases the
// session it was just handed instead of recording it.
func TestStopDiscoveryReleasesStartInFlight(t *testing.T) {
	c, runner := discoveryClient(t)
	runner.started = make(chan struct{})
	runner.release = make(chan struct{})

	started := make(chan error, 1)
	go func() { started <- c.StartDiscovery() }()
	<-runner.started

	stopped := make(chan error, 1)
	go func() { stopped <- c.StopDiscovery() }()
	waitForCondition(t, "stop intent", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.scanDesired
	})
	close(runner.release)

	if err := <-started; err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	if err := <-stopped; err != nil {
		t.Fatalf("stop discovery: %v", err)
	}
	if got := runner.startCalls(); len(got) != 1 || got[0] != adapterPath {
		t.Fatalf("start calls = %v, want one on %s", got, adapterPath)
	}
	if got := runner.stopCalls(); len(got) != 1 || got[0] != adapterPath {
		t.Fatalf("the stale session was not released: stop calls = %v", got)
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("a stale start claimed discovery ownership")
	}
	c.mu.Lock()
	owned, desired, adapter := c.scanOwned, c.scanDesired, c.scanAdapter
	c.mu.Unlock()
	if owned || desired || adapter != "" {
		t.Fatalf("local discovery state = owned %v desired %v adapter %q", owned, desired, adapter)
	}

	// The release happened once; a later stop has nothing left to call.
	if err := c.StopDiscovery(); err != nil {
		t.Fatalf("second stop discovery: %v", err)
	}
	if got := runner.stopCalls(); len(got) != 1 {
		t.Fatalf("second stop called BlueZ again: %v", got)
	}
}

// A radio that powers off while the start is in flight makes that start stale
// too, so the acquired session is released and no ownership is recorded.
func TestPowerOffDuringStartReleasesTheSession(t *testing.T) {
	c, runner := discoveryClient(t)
	runner.started = make(chan struct{})
	runner.release = make(chan struct{})

	started := make(chan error, 1)
	go func() { started <- c.StartDiscovery() }()
	<-runner.started

	c.handlePropertiesChanged(adapterPath, []interface{}{
		adapterInterface,
		map[string]dbus.Variant{"Powered": dbus.MakeVariant(false), "Discovering": dbus.MakeVariant(false)},
		[]string{},
	})
	close(runner.release)

	if err := <-started; err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	if got := runner.stopCalls(); len(got) != 1 || got[0] != adapterPath {
		t.Fatalf("the stale session was not released: stop calls = %v", got)
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("a start that raced a power-off claimed ownership")
	}
}

// An externally running scan already produces the rows the card wants. obar
// must follow it without acquiring (and later stopping) a second session.
func TestStartDiscoveryFollowsAnExternalScan(t *testing.T) {
	c, runner := discoveryClient(t)
	c.mu.Lock()
	c.adapters[adapterPath] = mergeAdapter(c.adapters[adapterPath], map[string]dbus.Variant{"Discovering": dbus.MakeVariant(true)})
	c.publishLocked()
	c.mu.Unlock()

	if err := c.StartDiscovery(); err != nil {
		t.Fatalf("start while another client scans: %v", err)
	}
	if got := runner.startCalls(); len(got) != 0 {
		t.Fatalf("StartDiscovery acquired its own session: %v", got)
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("an external scan was adopted")
	}
	if err := c.StopDiscovery(); err != nil {
		t.Fatalf("stop an external scan: %v", err)
	}
	if got := runner.stopCalls(); len(got) != 0 {
		t.Fatalf("StopDiscovery touched an external scan: %v", got)
	}
}

// BlueZ answering InProgress means a session already exists that obar did not
// create. The call stays quiet, refreshes the snapshot and claims nothing.
func TestStartDiscoveryInProgressClaimsNothing(t *testing.T) {
	c, runner := discoveryClient(t)
	busy := dbus.Error{Name: inProgressError, Body: []interface{}{"Operation already in progress"}}
	runner.startErr = busy
	if !IsInProgress(busy) {
		t.Fatal("IsInProgress missed org.bluez.Error.InProgress")
	}
	if IsInProgress(errors.New("no discovery")) {
		t.Fatal("IsInProgress reported a plain error as busy")
	}

	for i := 0; i < 3; i++ {
		if err := c.StartDiscovery(); err != nil {
			t.Fatalf("start %d on a busy adapter: %v", i, err)
		}
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("InProgress claimed discovery ownership")
	}
	if got := runner.stopCalls(); len(got) != 0 {
		t.Fatalf("InProgress released a session obar never owned: %v", got)
	}
	if got := runner.refreshCalls(); got != 3 {
		t.Fatalf("refresh calls = %d, want the snapshot refreshed after each busy reply", got)
	}
}

// Adapter removal and power-off bump the generation, which invalidates a start
// in flight, and clear every local discovery field.
func TestAdapterLossInvalidatesDiscovery(t *testing.T) {
	c, _ := discoveryClient(t)
	if err := c.StartDiscovery(); err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	c.mu.Lock()
	generation := c.scanGen
	c.mu.Unlock()
	if !c.Snapshot().ScanOwned {
		t.Fatal("a successful start did not claim ownership")
	}

	c.handlePropertiesChanged(adapterPath, []interface{}{
		adapterInterface,
		map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)},
		[]string{},
	})
	c.mu.Lock()
	if c.scanOwned || c.scanDesired || c.scanAdapter != "" {
		t.Fatalf("power-off left discovery state: owned %v desired %v adapter %q", c.scanOwned, c.scanDesired, c.scanAdapter)
	}
	if c.scanGen <= generation {
		t.Fatalf("power-off did not bump the generation: %d -> %d", generation, c.scanGen)
	}
	generation = c.scanGen
	c.mu.Unlock()
	if c.Snapshot().ScanOwned {
		t.Fatal("the snapshot kept scanning ownership after power-off")
	}

	// Power returns and obar owns a fresh session; removing the adapter then
	// clears the state again.
	c.mu.Lock()
	c.adapters[adapterPath] = mergeAdapter(c.adapters[adapterPath], map[string]dbus.Variant{
		"Powered":     dbus.MakeVariant(true),
		"Discovering": dbus.MakeVariant(false),
	})
	c.publishLocked()
	c.mu.Unlock()
	if err := c.StartDiscovery(); err != nil {
		t.Fatalf("start after power-on: %v", err)
	}
	if !c.Snapshot().ScanOwned {
		t.Fatal("the restart did not claim ownership")
	}

	c.handleInterfacesRemoved([]interface{}{adapterPath, []string{adapterInterface}})
	c.mu.Lock()
	if c.scanOwned || c.scanDesired || c.scanAdapter != "" {
		t.Fatalf("adapter removal left discovery state: owned %v desired %v adapter %q", c.scanOwned, c.scanDesired, c.scanAdapter)
	}
	if c.scanGen <= generation {
		t.Fatalf("adapter removal did not bump the generation: %d -> %d", generation, c.scanGen)
	}
	c.mu.Unlock()
	if snapshot := c.Snapshot(); snapshot.Present || snapshot.ScanOwned {
		t.Fatalf("snapshot after adapter removal = %+v", snapshot)
	}
}

// A busy stop must not pretend the live session was released: InProgress keeps
// ownership so a later stop retries, while NotReady/gone means nothing is left.
func TestStopDiscoveryKeepsOwnershipOnBusy(t *testing.T) {
	c, runner := discoveryClient(t)
	if err := c.StartDiscovery(); err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	runner.setStopErr(dbus.Error{Name: inProgressError, Body: []interface{}{"Operation already in progress"}})

	err := c.StopDiscovery()
	if err == nil {
		t.Fatal("a busy stop reported success")
	}
	if !IsInProgress(err) {
		t.Fatalf("busy stop error = %v, want InProgress", err)
	}
	if !c.Snapshot().ScanOwned {
		t.Fatal("a busy stop cleared ownership of a live session")
	}
	c.mu.Lock()
	adapter := c.scanAdapter
	c.mu.Unlock()
	if adapter != adapterPath {
		t.Fatalf("busy stop forgot the owning adapter: %q", adapter)
	}

	// This time BlueZ says there is no discovery to stop; the state goes.
	runner.setStopErr(dbus.Error{Name: notReadyError})
	if err := c.StopDiscovery(); err != nil {
		t.Fatalf("stop with no session left: %v", err)
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("ownership survived a stop BlueZ reported as gone")
	}
}

func TestStopDiscoveryClearsWhenBlueZHasNoSession(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"not ready", dbus.Error{Name: notReadyError}},
		{"does not exist", dbus.Error{Name: doesNotExistError}},
		{"no discovery started", dbus.Error{Name: failedError, Body: []interface{}{"No discovery started"}}},
		{"unknown object", dbus.Error{Name: unknownObjectError}},
		{"service unknown", dbus.Error{Name: serviceUnknownError}},
		{"bus unavailable", ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, runner := discoveryClient(t)
			if err := c.StartDiscovery(); err != nil {
				t.Fatalf("start discovery: %v", err)
			}
			runner.setStopErr(tc.err)
			if err := c.StopDiscovery(); err != nil {
				t.Fatalf("stop with %v: %v", tc.err, err)
			}
			if c.Snapshot().ScanOwned {
				t.Fatal("ownership survived a stop BlueZ reported as gone")
			}
		})
	}
}

func TestUnrelatedAdapterPropertyDoesNotAbortInFlightStart(t *testing.T) {
	c, runner := discoveryClient(t)
	runner.started = make(chan struct{})
	runner.release = make(chan struct{})

	started := make(chan error, 1)
	go func() { started <- c.StartDiscovery() }()
	<-runner.started

	c.handlePropertiesChanged(adapterPath, []interface{}{
		adapterInterface,
		map[string]dbus.Variant{"Alias": dbus.MakeVariant("laptop")},
		[]string{},
	})
	close(runner.release)

	if err := <-started; err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	if got := runner.stopCalls(); len(got) != 0 {
		t.Fatalf("unrelated property caused spurious stop: %v", got)
	}
	if !c.Snapshot().ScanOwned {
		t.Fatal("unrelated property prevented ownership")
	}
}

func TestFailedStaleCleanupRetainsOwnershipForWaitingStop(t *testing.T) {
	c, runner := discoveryClient(t)
	runner.started = make(chan struct{})
	runner.release = make(chan struct{})
	runner.setStopErr(dbus.Error{Name: inProgressError, Body: []interface{}{"Operation already in progress"}})

	started := make(chan error, 1)
	go func() { started <- c.StartDiscovery() }()
	<-runner.started

	stopped := make(chan error, 1)
	go func() { stopped <- c.StopDiscovery() }()
	// Let StopDiscovery clear scanDesired before releasing StartDiscovery.
	for {
		c.mu.Lock()
		desired := c.scanDesired
		c.mu.Unlock()
		if !desired {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(runner.release)

	if err := <-started; err == nil {
		t.Fatal("stale start cleanup succeeded despite InProgress")
	}
	if err := <-stopped; err == nil {
		t.Fatal("waiting stop succeeded despite InProgress")
	}
	if !c.Snapshot().ScanOwned {
		t.Fatal("failed stale cleanup leaked session by clearing ownership")
	}
	runner.setStopErr(nil)
	if err := c.StopDiscovery(); err != nil {
		t.Fatalf("retry stop: %v", err)
	}
	if c.Snapshot().ScanOwned {
		t.Fatal("ownership survived confirmed stop")
	}
}

func TestGenericFailedStopKeepsOwnership(t *testing.T) {
	c, runner := discoveryClient(t)
	if err := c.StartDiscovery(); err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	runner.setStopErr(dbus.Error{Name: failedError, Body: []interface{}{"Controller busy"}})
	if err := c.StopDiscovery(); err == nil {
		t.Fatal("generic Failed error was treated as stopped")
	}
	if !c.Snapshot().ScanOwned {
		t.Fatal("generic Failed error cleared ownership")
	}
}
