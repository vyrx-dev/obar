package bluetooth

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// shortTempDir keeps socket paths well under Linux's 108-byte sun_path limit
// even when TMPDIR itself is long; /tmp is the shortest reliable parent.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "obar-test-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// startPrivateBus runs its own dbus-daemon and points both the session and the
// system bus at it, so the client's system-bus connect and the fake org.bluez
// never touch the owner's real buses.
func startPrivateBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	socket := filepath.Join(shortTempDir(t), "bus")
	command := exec.Command("dbus-daemon", "--session", "--print-address=1", "--nofork", "--nopidfile", "--address=unix:path="+socket)
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("dbus-daemon stdout: %v", err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start dbus-daemon: %v", err)
	}
	t.Cleanup(func() {
		if command.Process == nil {
			return
		}
		_ = command.Process.Signal(syscall.SIGTERM)
		waited := make(chan struct{})
		go func() {
			_ = command.Wait()
			close(waited)
		}()
		select {
		case <-waited:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-waited
		}
	})

	address, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("read dbus-daemon address: %v (%s)", err, stderr.String())
	}
	address = strings.TrimSpace(address)
	if address == "" {
		t.Fatalf("dbus-daemon printed no address (%s)", stderr.String())
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", address)
}

type fakeBluez struct {
	mu      sync.Mutex
	calls   []string
	conn    *dbus.Conn
	props   map[dbus.ObjectPath]*prop.Properties
	objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
}

func (f *fakeBluez) record(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeBluez) snapshotCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeBluez) hasCall(prefix string) bool {
	for _, call := range f.snapshotCalls() {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}
	return false
}

type fakeObjectManager struct {
	objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
}

func (f *fakeObjectManager) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return f.objects, nil
}

type fakeAdapterMethods struct{ fake *fakeBluez }

func (f *fakeAdapterMethods) StartDiscovery() *dbus.Error {
	f.fake.record("start")
	return nil
}

func (f *fakeAdapterMethods) StopDiscovery() *dbus.Error {
	f.fake.record("stop")
	return nil
}

func (f *fakeAdapterMethods) RemoveDevice(device dbus.ObjectPath) *dbus.Error {
	f.fake.record("remove:" + string(device))
	return nil
}

type fakeDeviceMethods struct {
	fake *fakeBluez
	path dbus.ObjectPath
}

func (f *fakeDeviceMethods) Pair() *dbus.Error {
	f.fake.record("pair:" + string(f.path))
	return nil
}

func (f *fakeDeviceMethods) Connect() *dbus.Error {
	f.fake.record("connect:" + string(f.path))
	return nil
}

func (f *fakeDeviceMethods) Disconnect() *dbus.Error {
	f.fake.record("disconnect:" + string(f.path))
	return nil
}

func (f *fakeDeviceMethods) CancelPairing() *dbus.Error {
	f.fake.record("cancel:" + string(f.path))
	return nil
}

type fakeAgentManager struct{ fake *fakeBluez }

func (f *fakeAgentManager) RegisterAgent(agent dbus.ObjectPath, capability string) *dbus.Error {
	f.fake.record("agent-register:" + string(agent) + ":" + capability)
	return nil
}

func (f *fakeAgentManager) UnregisterAgent(agent dbus.ObjectPath) *dbus.Error {
	f.fake.record("agent-unregister:" + string(agent))
	return nil
}

func startFakeBluez(t *testing.T) *fakeBluez {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("fake BlueZ connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	fake := &fakeBluez{conn: conn, props: map[dbus.ObjectPath]*prop.Properties{}}

	objects := map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		adapterPath: {
			adapterInterface: adapterFixture(),
		},
		budsPath: {
			deviceInterface:  budsFixture(),
			batteryInterface: batteryFixture(),
		},
		gamepadPath: {
			deviceInterface: gamepadFixture(),
		},
	}
	fake.objects = objects
	if err := conn.Export(&fakeObjectManager{objects: objects}, "/", objectManagerInterface); err != nil {
		t.Fatalf("export ObjectManager: %v", err)
	}

	adapterProps, err := prop.Export(conn, adapterPath, prop.Map{
		adapterInterface: {
			"Powered":      {Value: true, Writable: true, Emit: prop.EmitTrue},
			"Discovering":  {Value: false, Writable: true, Emit: prop.EmitTrue},
			"Discoverable": {Value: false, Writable: false},
			"Pairable":     {Value: true, Writable: false},
			"Name":         {Value: "hci0", Writable: false},
			"Address":      {Value: "00:11:22:33:44:55", Writable: false},
		},
	})
	if err != nil {
		t.Fatalf("export adapter properties: %v", err)
	}
	fake.props[adapterPath] = adapterProps
	if err := conn.Export(&fakeAdapterMethods{fake: fake}, adapterPath, adapterInterface); err != nil {
		t.Fatalf("export adapter methods: %v", err)
	}

	budsProps, err := prop.Export(conn, budsPath, prop.Map{
		deviceInterface: {
			"Address":   {Value: "AA:BB:CC:DD:EE:FF", Writable: false},
			"Alias":     {Value: "OnePlus Buds 4", Writable: false},
			"Name":      {Value: "OnePlus Buds 4", Writable: false},
			"Icon":      {Value: "audio-headphones", Writable: false},
			"Class":     {Value: uint32(0x00240418), Writable: false},
			"Paired":    {Value: true, Writable: false},
			"Bonded":    {Value: true, Writable: false},
			"Trusted":   {Value: true, Writable: true, Emit: prop.EmitTrue, Callback: fake.trustCallback(budsPath)},
			"Connected": {Value: true, Writable: true, Emit: prop.EmitTrue},
			"RSSI":      {Value: int16(-55), Writable: false},
		},
		batteryInterface: {
			"Percentage": {Value: byte(30), Writable: false},
		},
	})
	if err != nil {
		t.Fatalf("export buds properties: %v", err)
	}
	fake.props[budsPath] = budsProps
	if err := conn.Export(&fakeDeviceMethods{fake: fake, path: budsPath}, budsPath, deviceInterface); err != nil {
		t.Fatalf("export buds methods: %v", err)
	}

	gamepadProps, err := prop.Export(conn, gamepadPath, prop.Map{
		deviceInterface: {
			"Address":   {Value: "11:22:33:44:55:66", Writable: false},
			"Alias":     {Value: "Xbox Wireless Controller", Writable: false},
			"Icon":      {Value: "input-gaming", Writable: false},
			"Class":     {Value: uint32(0x000508), Writable: false},
			"Paired":    {Value: false, Writable: false},
			"Bonded":    {Value: false, Writable: false},
			"Trusted":   {Value: false, Writable: true, Emit: prop.EmitTrue, Callback: fake.trustCallback(gamepadPath)},
			"Connected": {Value: false, Writable: true, Emit: prop.EmitTrue},
			"RSSI":      {Value: int16(-70), Writable: false},
		},
	})
	if err != nil {
		t.Fatalf("export gamepad properties: %v", err)
	}
	fake.props[gamepadPath] = gamepadProps
	if err := conn.Export(&fakeDeviceMethods{fake: fake, path: gamepadPath}, gamepadPath, deviceInterface); err != nil {
		t.Fatalf("export gamepad methods: %v", err)
	}

	if err := conn.Export(&fakeAgentManager{fake: fake}, agentManagerPath, agentManagerInterface); err != nil {
		t.Fatalf("export AgentManager1: %v", err)
	}

	reply, err := conn.RequestName(service, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("request org.bluez: %v", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request org.bluez: reply %v", reply)
	}
	return fake
}

func (f *fakeBluez) trustCallback(path dbus.ObjectPath) func(*prop.Change) *dbus.Error {
	return func(change *prop.Change) *dbus.Error {
		f.record("trust:" + string(path))
		return nil
	}
}

func waitForBluetoothSnapshot(t *testing.T, client *Client, ready func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if snapshot := client.Snapshot(); ready(snapshot) {
			return snapshot
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("timed out waiting for a Bluetooth snapshot; last %+v", client.Snapshot())
		}
		select {
		case <-client.Updates():
		case <-time.After(remaining):
		}
	}
}

func findDevice(snapshot Snapshot, path dbus.ObjectPath) (Device, bool) {
	for _, device := range snapshot.Devices {
		if device.Path == path {
			return device, true
		}
	}
	return Device{}, false
}

func TestBluetoothSnapshotOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeBluez(t)
	client := newClient(systemBus)
	t.Cleanup(client.Close)

	snapshot := waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return len(s.Devices) == 2 })
	if !snapshot.Present || !snapshot.Powered {
		t.Fatalf("adapter snapshot = %+v", snapshot)
	}
	if snapshot.AdapterPath != adapterPath || snapshot.Name != "hci0" {
		t.Fatalf("adapter = %q / %q", snapshot.AdapterPath, snapshot.Name)
	}
	buds, ok := findDevice(snapshot, budsPath)
	if !ok || !buds.Connected || !buds.Known() {
		t.Fatalf("buds = %+v (ok=%v)", buds, ok)
	}
	if !buds.HasBattery || buds.Battery != 30 {
		t.Fatalf("buds battery = %d (present %v), want 30", buds.Battery, buds.HasBattery)
	}
	gamepad, ok := findDevice(snapshot, gamepadPath)
	if !ok || gamepad.Known() {
		t.Fatalf("cached gamepad = %+v (ok=%v), want not known", gamepad, ok)
	}

	// A PropertyChanged through the fake's Properties object reaches the client.
	if err := fake.props[budsPath].Set(deviceInterface, "Connected", dbus.MakeVariant(false)); err != nil {
		t.Fatalf("emit buds Connected=false: %v", err)
	}
	disconnected := waitForBluetoothSnapshot(t, client, func(s Snapshot) bool {
		device, ok := findDevice(s, budsPath)
		return ok && !device.Connected
	})
	if disconnected.ConnectedDevice() {
		t.Fatal("ConnectedDevice stayed true after the buds disconnected")
	}
}

func TestDiscoverOwnershipOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeBluez(t)
	client := newClient(systemBus)
	t.Cleanup(client.Close)
	waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return s.Present })

	if err := client.StartDiscovery(); err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	if !client.Snapshot().ScanOwned {
		t.Fatal("StartDiscovery did not record ScanOwned")
	}
	if !fake.hasCall("start") {
		t.Fatalf("fake adapter calls = %v, want start", fake.snapshotCalls())
	}

	if err := fake.props[adapterPath].Set(adapterInterface, "Discovering", dbus.MakeVariant(true)); err != nil {
		t.Fatalf("emit Discovering=true: %v", err)
	}
	waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return s.Discovering })

	// A scan that ends, whoever ended it, clears obar's ownership.
	if err := fake.props[adapterPath].Set(adapterInterface, "Discovering", dbus.MakeVariant(false)); err != nil {
		t.Fatalf("emit Discovering=false: %v", err)
	}
	waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return !s.Discovering && !s.ScanOwned })

	// Another client's scan is not stopped by obar.
	if err := client.StopDiscovery(); err != nil {
		t.Fatalf("stop discovery without ownership: %v", err)
	}
	if fake.hasCall("stop") {
		t.Fatalf("StopDiscovery called the adapter while not owned: %v", fake.snapshotCalls())
	}
}

func TestPairTrustConnectOrderOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeBluez(t)
	client := newClient(systemBus)
	t.Cleanup(client.Close)
	waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return s.Present })

	if err := client.Pair(gamepadPath); err != nil {
		t.Fatalf("pair: %v", err)
	}
	if err := client.SetTrusted(gamepadPath, true); err != nil {
		t.Fatalf("set trusted: %v", err)
	}
	if err := client.Connect(gamepadPath); err != nil {
		t.Fatalf("connect: %v", err)
	}

	want := []string{
		"pair:" + string(gamepadPath),
		"trust:" + string(gamepadPath),
		"connect:" + string(gamepadPath),
	}
	got := fake.snapshotCalls()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("call %d = %q, want %q (all %v)", i, got[i], want[i], got)
		}
	}
	if trusted, ok := fake.props[gamepadPath].GetMust(deviceInterface, "Trusted").(bool); !ok || !trusted {
		t.Fatalf("Trusted property = %v", trusted)
	}
}

func TestForgetDisconnectsFirstOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeBluez(t)
	client := newClient(systemBus)
	t.Cleanup(client.Close)
	waitForBluetoothSnapshot(t, client, func(s Snapshot) bool { return s.Present })

	if err := client.Forget(budsPath); err != nil {
		t.Fatalf("forget connected device: %v", err)
	}
	got := fake.snapshotCalls()
	want := []string{"disconnect:" + string(budsPath), "remove:" + string(budsPath)}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("forget calls = %v, want %v", got, want)
	}

	// A device that is not connected is removed without a disconnect.
	fake.mu.Lock()
	fake.calls = nil
	fake.mu.Unlock()
	if err := client.Forget(gamepadPath); err != nil {
		t.Fatalf("forget cached device: %v", err)
	}
	if got := fake.snapshotCalls(); len(got) != 1 || got[0] != "remove:"+string(gamepadPath) {
		t.Fatalf("forget cached calls = %v, want one remove", got)
	}
}

// callAgent asks the exported agent object over a second bus connection. The
// agent owns no well-known name, so the destination is its unique name; sending
// to org.bluez would land on the fake service's connection instead.
func callAgent(t *testing.T, caller *dbus.Conn, agent *Agent, method string, args ...interface{}) *dbus.Call {
	t.Helper()
	names := agent.conn.Names()
	if len(names) == 0 {
		t.Fatal("agent connection has no names")
	}
	return caller.Object(names[0], agentPath).Go(agentInterface+"."+method, 0, nil, args...)
}

func waitCall(t *testing.T, call *dbus.Call) error {
	t.Helper()
	select {
	case <-call.Done:
		return call.Err
	case <-time.After(5 * time.Second):
		t.Fatal("agent D-Bus call timed out")
		return nil
	}
}

func TestAgentConfirmationOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeBluez(t)
	agent, err := openAgent(systemBus)
	if err != nil {
		t.Fatalf("open agent: %v", err)
	}
	t.Cleanup(agent.Close)

	if !fake.hasCall("agent-register:" + string(agentPath) + ":" + agentCapability) {
		t.Fatalf("agent registration = %v", fake.snapshotCalls())
	}

	caller, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Fatalf("caller connection: %v", err)
	}
	t.Cleanup(func() { _ = caller.Close() })

	// Accept returns no error and carries the six-digit code.
	call := callAgent(t, caller, agent, "RequestConfirmation", gamepadPath, uint32(123456))
	var request Request
	select {
	case request = <-agent.Requests():
	case <-time.After(5 * time.Second):
		t.Fatal("agent never surfaced RequestConfirmation")
	}
	if request.Kind != RequestConfirmation || request.Device != gamepadPath || request.Code != "123456" {
		t.Fatalf("request = %+v", request)
	}
	request.Accept("")
	if err := waitCall(t, call); err != nil {
		t.Fatalf("accepted confirmation returned %v", err)
	}

	// Reject answers with org.bluez.Error.Canceled.
	call = callAgent(t, caller, agent, "RequestConfirmation", gamepadPath, uint32(654321))
	select {
	case request = <-agent.Requests():
	case <-time.After(5 * time.Second):
		t.Fatal("agent never surfaced the second RequestConfirmation")
	}
	request.Reject()
	err = waitCall(t, call)
	if err == nil {
		t.Fatal("rejected confirmation returned no error")
	}
	dbusErr, ok := err.(dbus.Error)
	if !ok || dbusErr.Name != canceledError {
		t.Fatalf("rejected confirmation error = %v, want %s", err, canceledError)
	}

	// Closing the agent rejects a request the card never answered.
	call = callAgent(t, caller, agent, "RequestConfirmation", gamepadPath, uint32(111111))
	select {
	case <-agent.Requests():
	case <-time.After(5 * time.Second):
		t.Fatal("agent never surfaced the pending RequestConfirmation")
	}
	agent.Close()
	if err := waitCall(t, call); err == nil {
		t.Fatal("Close left a pending request unanswered")
	}
}
