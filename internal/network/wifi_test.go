package network

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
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

func TestSecurityFor(t *testing.T) {
	tests := []struct {
		name            string
		flags, wpa, rsn uint32
		want            string
	}{
		{"open", 0, 0, 0, "open"},
		{"wep", apFlagPrivacy, 0, 0, "wep"},
		{"wpa personal", apFlagPrivacy, 0x4 | keyMgmtPSK, 0, "wpa"},
		{"wpa2 personal", apFlagPrivacy, 0, 0x8 | keyMgmtPSK, "wpa2"},
		{"wpa3 sae", apFlagPrivacy, 0, 0x8 | keyMgmtSAE, "wpa3"},
		{"owe", apFlagPrivacy, 0, 0x8 | keyMgmtOWE, "wpa3"},
		{"enterprise", apFlagPrivacy, 0, 0x8 | keyMgmt8021X, "enterprise"},
		{"wpa2 wins over wpa", apFlagPrivacy, 0x4 | keyMgmtPSK, 0x8 | keyMgmtPSK, "wpa2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := securityFor(test.flags, test.wpa, test.rsn); got != test.want {
				t.Fatalf("securityFor() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestSignalAndSecured(t *testing.T) {
	secured := WiFiNetwork{Strength: 80, Security: "wpa2"}
	if got := secured.Signal(); got != "80%" || !secured.Secured() {
		t.Fatalf("secured = %q / %v", got, secured.Secured())
	}
	open := WiFiNetwork{Strength: 44, Security: "open"}
	if got := open.Signal(); got != "44%" || open.Secured() {
		t.Fatalf("open = %q / %v", got, open.Secured())
	}
}

func TestWiFiNetworkCanActivate(t *testing.T) {
	saved := WiFiNetwork{SSID: "home", Security: "wpa2", SavedPath: "/settings/1"}
	open := WiFiNetwork{SSID: "cafe", Security: "open"}
	secured := WiFiNetwork{SSID: "other", Security: "wpa2"}
	if !saved.CanActivate() || !open.CanActivate() {
		t.Fatal("saved and open networks must be activatable")
	}
	if secured.CanActivate() {
		t.Fatal("an unsaved secured network must report that it needs a password")
	}
	if !secured.NeedsPrompt() || saved.NeedsPrompt() || open.NeedsPrompt() {
		t.Fatal("NeedsPrompt must be true only for the unsaved secured network")
	}
}

func TestCollapseNetworks(t *testing.T) {
	raw := []WiFiNetwork{
		{SSID: "alpha", Strength: 30, Security: "wpa2"},
		{SSID: "alpha", Strength: 70, Security: "wpa2"},
		{SSID: "beta", Strength: 60, Security: "open", Known: true},
		{SSID: "gamma", Strength: 20, Security: "wpa2", Active: true},
		{SSID: ""},
	}
	got := collapseNetworks(raw)
	want := []string{"gamma", "beta", "alpha"}
	if len(got) != len(want) {
		t.Fatalf("collapseNetworks returned %d rows, want %d", len(got), len(want))
	}
	for i, name := range want {
		if got[i].SSID != name {
			t.Fatalf("row %d = %q, want %q (order %v)", i, got[i].SSID, name, names(got))
		}
	}
	if got[2].Strength != 70 {
		t.Fatalf("alpha kept strength %d, want the strongest 70", got[2].Strength)
	}
}

func names(networks []WiFiNetwork) []string {
	out := make([]string, len(networks))
	for i, network := range networks {
		out[i] = network.SSID
	}
	return out
}

func TestWiFiSignalRelevant(t *testing.T) {
	tests := []struct {
		name   string
		signal *dbus.Signal
		want   bool
	}{
		{"properties", &dbus.Signal{Name: propertiesInterface + ".PropertiesChanged"}, true},
		{"state", &dbus.Signal{Name: managerInterface + ".StateChanged"}, true},
		{"ap added", &dbus.Signal{Name: wirelessIface + ".AccessPointAdded"}, true},
		{"ap removed", &dbus.Signal{Name: wirelessIface + ".AccessPointRemoved"}, true},
		{"owner", &dbus.Signal{Name: "org.freedesktop.DBus.NameOwnerChanged"}, true},
		{"unrelated", &dbus.Signal{Name: "org.freedesktop.DBus.Properties.Foo"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := wiFiSignalRelevant(test.signal); got != test.want {
				t.Fatalf("wiFiSignalRelevant() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestOpenWiFiSettings(t *testing.T) {
	settings := openWiFiSettings("cafe")
	wireless := settings["802-11-wireless"]
	if got := stringProperty(wireless, "mode"); got != "infrastructure" {
		t.Fatalf("mode = %q, want infrastructure", got)
	}
	ssid, _ := wireless["ssid"].Value().([]byte)
	if string(ssid) != "cafe" {
		t.Fatalf("ssid = %q, want cafe", ssid)
	}
	uuid := stringProperty(settings["connection"], "uuid")
	if len(uuid) != 36 || strings.Count(uuid, "-") != 4 {
		t.Fatalf("uuid = %q, want a 36-character UUID", uuid)
	}
	if newUUID() == uuid {
		t.Fatal("newUUID returned the same value twice")
	}
}

func TestWiFiSnapshotOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)

	session := openWiFi(testBus)
	t.Cleanup(session.Close)

	snapshot := waitForSnapshot(t, session, func(s WiFiSnapshot) bool { return len(s.Networks) == 2 })
	if !snapshot.Ready || !snapshot.Enabled || !snapshot.Device {
		t.Fatalf("snapshot not ready: %+v", snapshot)
	}
	if snapshot.Current != "home" {
		t.Fatalf("Current = %q, want home", snapshot.Current)
	}
	if got := snapshot.Networks[0].IP; got != "192.168.1.42" {
		t.Fatalf("current IP = %q, want 192.168.1.42", got)
	}
	if snapshot.Networks[0].SSID != "home" || !snapshot.Networks[0].Active || !snapshot.Networks[0].Known {
		t.Fatalf("active row = %+v, want the saved active home network", snapshot.Networks[0])
	}
	if snapshot.Networks[1].SSID != "cafe" || snapshot.Networks[1].Known {
		t.Fatalf("second row = %+v, want the open cafe network", snapshot.Networks[1])
	}

	// A strength signal refreshes the list while the card is open.
	fake.setStrength(t, 91)
	updated := waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && s.Networks[0].Strength == 91
	})
	if updated.Networks[0].Signal() != "91%" {
		t.Fatalf("row signal = %q", updated.Networks[0].Signal())
	}
}

// TestWiFiOpenOffDoesNotScan covers a card opened with the radio off: the first
// snapshot must be published without Scanning, and neither the open nor a
// refresh may ask NetworkManager for a scan it cannot run.
func TestWiFiOpenOffDoesNotScan(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)
	if err := fake.enabled.Set(managerInterface, "WirelessEnabled", dbus.MakeVariant(false)); err != nil {
		t.Fatalf("disable wi-fi: %v", err)
	}

	session := openWiFi(testBus)
	t.Cleanup(session.Close)

	snapshot := waitForSnapshot(t, session, func(s WiFiSnapshot) bool { return s.Ready })
	if snapshot.Problem != WiFiProblemOff || snapshot.Scanning || !snapshot.Device || snapshot.Enabled {
		t.Fatalf("off snapshot = %+v", snapshot)
	}

	session.Refresh()
	time.Sleep(200 * time.Millisecond)
	if got := fake.scanCount(); got != 0 {
		t.Fatalf("scans with the radio off = %d, want none", got)
	}
}

// TestWiFiRefreshOnPrivateBus covers the header refresh: one real scan per
// request, a real scanning state while it runs, completion when NetworkManager
// advances LastScan, and no second scan for a refresh sent mid-scan.
func TestWiFiRefreshOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)

	session := openWiFi(testBus)
	t.Cleanup(session.Close)

	// Opening the card requests one scan and reports it as scanning; only the
	// LastScan change ends it, so there is no fake minimum.
	fake.waitForScan(t, 1)
	opening := waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && s.Scanning
	})
	if opening.Current != "home" {
		t.Fatalf("scanning snapshot Current = %q, want home", opening.Current)
	}
	fake.finishScan(t)
	waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && !s.Scanning
	})

	// One refresh is exactly one new scan, and the current list is republished
	// with Scanning set while that scan runs.
	session.Refresh()
	fake.waitForScan(t, 2)
	refreshed := waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && s.Scanning
	})
	if refreshed.Current != "home" {
		t.Fatalf("refreshed snapshot Current = %q, want home", refreshed.Current)
	}

	// A second refresh while the scan is running must not queue another scan.
	session.Refresh()
	time.Sleep(100 * time.Millisecond)
	if got := fake.scanCount(); got != 2 {
		t.Fatalf("scans after a refresh during a scan = %d, want 2", got)
	}

	fake.finishScan(t)
	settled := waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && !s.Scanning
	})
	if settled.Current != "home" {
		t.Fatalf("settled snapshot Current = %q, want home", settled.Current)
	}
}

// TestWiFiScanSafetyTimeout covers the fallback: when NetworkManager never
// advances LastScan, the safety timer still ends the scan instead of leaving
// the header spinning.
func TestWiFiScanSafetyTimeout(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)
	previousTimeout := scanSafetyTimeout
	scanSafetyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { scanSafetyTimeout = previousTimeout })

	session := openWiFi(testBus)
	t.Cleanup(session.Close)

	fake.waitForScan(t, 1)
	waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && !s.Scanning
	})

	session.Refresh()
	fake.waitForScan(t, 2)
	settled := waitForSnapshot(t, session, func(s WiFiSnapshot) bool {
		return len(s.Networks) == 2 && !s.Scanning
	})
	if settled.Scanning {
		t.Fatal("the safety timer left the scan running")
	}
}

func TestWiFiActivationOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)

	saved := WiFiNetwork{
		SSID: "home", Security: "wpa2", SavedPath: "/org/freedesktop/NetworkManager/Settings/1",
		APPath: "/org/freedesktop/NetworkManager/AccessPoint/1",
	}
	if err := activateWiFi(testBus, saved); err != nil {
		t.Fatalf("activate saved: %v", err)
	}
	if got := fake.activations(); len(got) != 1 || got[0] != "activate:/org/freedesktop/NetworkManager/Settings/1" {
		t.Fatalf("saved activation calls = %v", got)
	}

	open := WiFiNetwork{
		SSID: "cafe", Security: "open",
		APPath: "/org/freedesktop/NetworkManager/AccessPoint/2",
	}
	if err := activateWiFi(testBus, open); err != nil {
		t.Fatalf("activate open: %v", err)
	}
	if got := fake.activations(); len(got) != 2 || got[1] != "add:cafe" {
		t.Fatalf("open activation calls = %v", got)
	}

	secured := WiFiNetwork{SSID: "other", Security: "wpa2"}
	if err := activateWiFi(testBus, secured); err == nil {
		t.Fatal("an unsaved secured network must not be activated")
	}

	if err := setWiFiEnabled(testBus, false); err != nil {
		t.Fatalf("disable wi-fi: %v", err)
	}
	if fake.wirelessEnabled() {
		t.Fatal("WirelessEnabled stayed true")
	}
}

// TestSavedActivationSecretFailureIsClassified: a saved profile whose secrets
// are gone fails with NO_SECRETS, which must come back as ErrWrongPassword so
// the card can reopen its password prompt; a generic failure must not.
func TestSavedActivationSecretFailureIsClassified(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)
	saved := WiFiNetwork{
		SSID: "home", Security: "wpa2", SavedPath: "/org/freedesktop/NetworkManager/Settings/1",
		APPath: "/org/freedesktop/NetworkManager/AccessPoint/1",
	}
	fake.manager.failActivation(dbus.NewError("org.freedesktop.NetworkManager.Error.NoSecrets", nil))
	if err := activateWiFi(testBus, saved); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("NoSecrets error = %v, want ErrWrongPassword", err)
	}
	fake.manager.failActivation(dbus.NewError("org.freedesktop.NetworkManager.Error.UnknownDevice", nil))
	if err := activateWiFi(testBus, saved); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Fatalf("generic activation error = %v, want a plain failure", err)
	}
	fake.manager.failActivation(nil)
	if err := activateWiFi(testBus, saved); err != nil {
		t.Fatalf("activation after recovery: %v", err)
	}
}

func TestPSKActivationAndWatcherOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)

	target := WiFiNetwork{
		SSID:     "home",
		Security: "wpa2",
		APPath:   "/org/freedesktop/NetworkManager/AccessPoint/1",
	}
	active, err := activateWiFiWithPassword(testBus, target, "not-a-real-password")
	if err != nil {
		t.Fatalf("psk activation: %v", err)
	}
	if active != "/org/freedesktop/NetworkManager/ActiveConnection/2" {
		t.Fatalf("active path = %q", active)
	}
	calls := fake.activations()
	if len(calls) != 1 || calls[0] != "psk:wpa-psk:not-a-real-password" {
		t.Fatalf("activation calls = %v", calls)
	}

	if _, err := activateWiFiWithPassword(testBus, WiFiNetwork{Security: "open"}, "x"); err == nil {
		t.Fatal("open security must not build a PSK profile")
	}

	// Fail the activation the way NM does for a wrong PSK: the ActiveConnection
	// moves to deactivated while the watcher is listening.
	done := make(chan error, 1)
	go func() { done <- waitWiFiActivation(testBus, active) }()
	time.Sleep(100 * time.Millisecond)
	if err := fake.active.Set(activeConnectionIface, "State", dbus.MakeVariant(uint32(4))); err != nil {
		t.Fatalf("fail activation: %v", err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("deactivated connection reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("activation watcher timed out")
	}
}

// TestSavedProfilesMatchSSIDAndKeyMgmt proves the row lookup uses both the SSID
// and the profile's key management, including several profiles for one SSID.
func TestSavedProfilesMatchSSIDAndKeyMgmt(t *testing.T) {
	profiles := []savedProfile{
		{path: "/settings/enterprise", keyMgmt: "wpa-eap"},
		{path: "/settings/psk", keyMgmt: "wpa-psk"},
		{path: "/settings/sae", keyMgmt: "sae"},
		{path: "/settings/open", keyMgmt: ""},
	}
	tests := []struct {
		name     string
		security string
		want     dbus.ObjectPath
		ok       bool
	}{
		{"wpa2 uses the psk profile", "wpa2", "/settings/psk", true},
		{"wpa uses the psk profile", "wpa", "/settings/psk", true},
		{"wpa3 uses the sae profile", "wpa3", "/settings/sae", true},
		{"open uses the open profile", "open", "/settings/open", true},
		{"enterprise uses the eap profile", "enterprise", "/settings/enterprise", true},
		{"wep has no compatible profile", "wep", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path, ok := savedProfileFor(profiles, test.security)
			if ok != test.ok || path != test.want {
				t.Fatalf("savedProfileFor() = (%q, %v), want (%q, %v)", path, ok, test.want, test.ok)
			}
		})
	}
	// An enterprise-only profile must not mark a WPA2 AP as saved.
	if _, ok := savedProfileFor([]savedProfile{{path: "/settings/eap", keyMgmt: "wpa-eap"}}, "wpa2"); ok {
		t.Fatal("an enterprise profile marked a WPA2 AP as saved")
	}
	if _, ok := savedProfileFor(nil, "wpa2"); ok {
		t.Fatal("no profile must not be saved")
	}
}

func TestCompatibleSavedProfile(t *testing.T) {
	if !compatibleSavedProfile("wpa-psk", "wpa2") || !compatibleSavedProfile("sae", "wpa3") {
		t.Fatal("matching security must be saved")
	}
	if compatibleSavedProfile("wpa-eap", "wpa2") || compatibleSavedProfile("wpa-psk", "enterprise") {
		t.Fatal("enterprise and personal profiles must not cross-match")
	}
	if !compatibleSavedProfile("", "open") {
		t.Fatal("an open profile must match an open AP")
	}
}

func TestPromptSupported(t *testing.T) {
	for _, s := range []string{"wpa", "wpa2", "wpa3"} {
		if !(WiFiNetwork{Security: s}).PromptSupported() {
			t.Fatalf("%s must support the prompt", s)
		}
	}
	for _, s := range []string{"wep", "enterprise", "open"} {
		if (WiFiNetwork{Security: s}).PromptSupported() {
			t.Fatalf("%s must not open the prompt", s)
		}
	}
}

func TestActivationErrorClassification(t *testing.T) {
	if !wrongPasswordReason(7) || !wrongPasswordReason(8) || !wrongPasswordReason(11) {
		t.Fatal("NO_SECRETS/SUPPLICANT reasons must map to wrong password")
	}
	if wrongPasswordReason(5) || wrongPasswordReason(54) || wrongPasswordReason(57) {
		t.Fatal("IP_CONFIG_UNAVAILABLE and 54-57 are not wrong password")
	}
	if !errors.Is(classifyConnectError(fmt.Errorf("supplicant failed")), ErrWrongPassword) {
		t.Fatal("supplicant text must map to wrong password")
	}
	if errors.Is(classifyConnectError(fmt.Errorf("timeout")), ErrWrongPassword) {
		t.Fatal("generic errors must not map to wrong password")
	}
}

func TestWiFiDisconnectOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)

	if err := disconnectWiFi(testBus); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	calls := fake.activations()
	if len(calls) != 1 || calls[0] != "deactivate:/org/freedesktop/NetworkManager/ActiveConnection/2" {
		t.Fatalf("disconnect calls = %v", calls)
	}
}

func testBus() (*dbus.Conn, error) { return dbus.ConnectSessionBus() }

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

// startPrivateBus runs its own dbus-daemon and points DBUS_SESSION_BUS_ADDRESS
// at it, so no fake service ever reaches the owner's real bus.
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
}

type fakeNetworkManager struct {
	mu      sync.Mutex
	calls   []string
	enabled *prop.Properties
	homeAP  *prop.Properties
	active  *prop.Properties
	manager *fakeManagerMethods
	// settings is the exported Settings object and connections the per-profile
	// objects, so Delete can drop the profile from ListConnections.
	settings    *fakeSettings
	connections map[dbus.ObjectPath]*fakeSettingsConnection

	// lastScan is the Wi-Fi device's LastScan property. The fake advances it only
	// when a test says the scan finished, so a test can watch the scanning state.
	lastScan      *prop.Properties
	scanMu        sync.Mutex
	scans         int
	lastScanValue uint64
}

func (f *fakeNetworkManager) activations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeNetworkManager) record(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeNetworkManager) scanCount() int {
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	return f.scans
}

// waitForScan waits until NetworkManager has been asked for want scans.
func (f *fakeNetworkManager) waitForScan(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f.scanCount() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for scan %d, have %d", want, f.scanCount())
}

// finishScan advances LastScan, which is how NetworkManager reports that the
// requested scan really completed.
func (f *fakeNetworkManager) finishScan(t *testing.T) {
	t.Helper()
	f.scanMu.Lock()
	f.lastScanValue++
	value := f.lastScanValue
	f.scanMu.Unlock()
	if err := f.lastScan.Set(wirelessIface, "LastScan", dbus.MakeVariant(value)); err != nil {
		t.Fatalf("advance LastScan: %v", err)
	}
}

func (f *fakeNetworkManager) wirelessEnabled() bool {
	enabled, _ := f.enabled.GetMust(managerInterface, "WirelessEnabled").(bool)
	return enabled
}

func (f *fakeNetworkManager) setStrength(t *testing.T, strength uint8) {
	t.Helper()
	if err := f.homeAP.Set(accessPointInterface, "Strength", dbus.MakeVariant(strength)); err != nil {
		t.Fatalf("set strength: %v", err)
	}
}

func startFakeNetworkManager(t *testing.T) *fakeNetworkManager {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("fake NetworkManager connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	fake := &fakeNetworkManager{}
	const (
		devicePath = "/org/freedesktop/NetworkManager/Devices/2"
		homePath   = "/org/freedesktop/NetworkManager/AccessPoint/1"
		cafePath   = "/org/freedesktop/NetworkManager/AccessPoint/2"
		settings1  = "/org/freedesktop/NetworkManager/Settings/1"
	)

	managerProps, err := prop.Export(conn, networkManagerPath, prop.Map{
		managerInterface: {
			"WirelessEnabled":       {Value: true, Writable: true},
			"PrimaryConnection":     {Value: dbus.ObjectPath("/org/freedesktop/NetworkManager/ActiveConnection/2"), Writable: false},
			"PrimaryConnectionType": {Value: wirelessType, Writable: false},
		},
	})
	if err != nil {
		t.Fatalf("export manager properties: %v", err)
	}
	fake.enabled = managerProps

	manager := &fakeManagerMethods{
		devices: []dbus.ObjectPath{devicePath},
		activate: func(call dbus.ObjectPath, device dbus.ObjectPath, ap dbus.ObjectPath) {
			fake.record(string(call))
		},
	}
	if err := conn.Export(manager, networkManagerPath, managerInterface); err != nil {
		t.Fatalf("export manager: %v", err)
	}
	fake.manager = manager

	deviceProperties, err := prop.Export(conn, devicePath, prop.Map{
		deviceInterface: {
			"DeviceType": {Value: wifiDeviceType, Writable: false},
			"Interface":  {Value: "wlan0", Writable: false},
			"State":      {Value: uint32(100), Writable: false},
			"Ip4Config":  {Value: dbus.ObjectPath("/org/freedesktop/NetworkManager/IP4Config/1"), Writable: false},
		},
		wirelessIface: {
			"ActiveAccessPoint": {Value: dbus.ObjectPath(homePath), Writable: false},
			"LastScan":          {Value: uint64(0), Writable: true, Emit: prop.EmitTrue},
		},
	})
	if err != nil {
		t.Fatalf("export device properties: %v", err)
	}
	fake.lastScan = deviceProperties
	wireless := &fakeWirelessDevice{
		accessPoints: []dbus.ObjectPath{homePath, cafePath},
		onScan: func() {
			fake.scanMu.Lock()
			fake.scans++
			fake.scanMu.Unlock()
		},
	}
	if err := conn.Export(wireless, devicePath, wirelessIface); err != nil {
		t.Fatalf("export wireless device: %v", err)
	}
	if _, err := prop.Export(conn, "/org/freedesktop/NetworkManager/IP4Config/1", prop.Map{
		ip4ConfigInterface: {
			"AddressData": {Value: []map[string]dbus.Variant{
				{"address": dbus.MakeVariant("192.168.1.42")},
			}, Writable: false},
		},
	}); err != nil {
		t.Fatalf("export IP4 config: %v", err)
	}

	home, err := prop.Export(conn, homePath, prop.Map{
		accessPointInterface: {
			"Ssid":      {Value: []byte("home"), Writable: false},
			"Strength":  {Value: uint8(80), Writable: true, Emit: prop.EmitTrue},
			"Frequency": {Value: uint32(5180), Writable: false},
			"Flags":     {Value: apFlagPrivacy, Writable: false},
			"WpaFlags":  {Value: uint32(0x8 | keyMgmtPSK), Writable: false},
			"RsnFlags":  {Value: uint32(0x8 | keyMgmtPSK), Writable: false},
		},
	})
	if err != nil {
		t.Fatalf("export home AP: %v", err)
	}
	fake.homeAP = home
	if _, err := prop.Export(conn, cafePath, prop.Map{
		accessPointInterface: {
			"Ssid":     {Value: []byte("cafe"), Writable: false},
			"Strength": {Value: uint8(55), Writable: false},
			"Flags":    {Value: uint32(0), Writable: false},
			"WpaFlags": {Value: uint32(0), Writable: false},
			"RsnFlags": {Value: uint32(0), Writable: false},
		},
	}); err != nil {
		t.Fatalf("export cafe AP: %v", err)
	}

	active, err := prop.Export(conn, "/org/freedesktop/NetworkManager/ActiveConnection/2", prop.Map{
		activeConnectionIface: {
			"State": {Value: uint32(1), Writable: true, Emit: prop.EmitTrue},
		},
	})
	if err != nil {
		t.Fatalf("export active connection: %v", err)
	}
	fake.active = active

	fake.settings = &fakeSettings{paths: []dbus.ObjectPath{settings1}}
	fake.connections = make(map[dbus.ObjectPath]*fakeSettingsConnection)
	if err := conn.Export(fake.settings, settingsPath, settingsIface); err != nil {
		t.Fatalf("export settings: %v", err)
	}
	// NetworkManager exposes a profile's settings through GetSettings(), not
	// through object properties; the fake must do the same or a broken lookup
	// would still pass.
	homeConnection := &fakeSettingsConnection{path: settings1, settings: map[string]map[string]dbus.Variant{
		"connection": {
			"id":   dbus.MakeVariant("home"),
			"type": dbus.MakeVariant(wirelessType),
			"uuid": dbus.MakeVariant("11111111-2222-4333-8444-555555555555"),
		},
		"802-11-wireless": {
			"ssid": dbus.MakeVariant([]byte("home")),
		},
		"802-11-wireless-security": {
			"key-mgmt": dbus.MakeVariant("wpa-psk"),
		},
	}}
	homeConnection.onDelete = func() { fake.settings.remove(settings1) }
	fake.connections[settings1] = homeConnection
	if err := conn.Export(homeConnection, settings1, settingsConnIface); err != nil {
		t.Fatalf("export saved connection: %v", err)
	}

	reply, err := conn.RequestName(networkManagerService, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("request NetworkManager name: %v", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request NetworkManager name: reply %v", reply)
	}
	return fake
}

type fakeManagerMethods struct {
	mu          sync.Mutex
	devices     []dbus.ObjectPath
	activate    func(settings, device, ap dbus.ObjectPath)
	activateErr *dbus.Error
}

func (f *fakeManagerMethods) failActivation(err *dbus.Error) {
	f.mu.Lock()
	f.activateErr = err
	f.mu.Unlock()
}

func (f *fakeManagerMethods) GetDevices() ([]dbus.ObjectPath, *dbus.Error) { return f.devices, nil }

func (f *fakeManagerMethods) ActivateConnection(settings, device, ap dbus.ObjectPath) *dbus.Error {
	f.mu.Lock()
	failure := f.activateErr
	f.mu.Unlock()
	if failure != nil {
		return failure
	}
	f.activate(dbus.ObjectPath("activate:"+string(settings)), device, ap)
	return nil
}

func (f *fakeManagerMethods) DeactivateConnection(connection dbus.ObjectPath) *dbus.Error {
	f.activate(dbus.ObjectPath("deactivate:"+string(connection)), "", "")
	return nil
}

func (f *fakeManagerMethods) AddAndActivateConnection(settings map[string]map[string]dbus.Variant, device, ap dbus.ObjectPath) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	if security, ok := settings["802-11-wireless-security"]; ok {
		keyManagement, _ := security["key-mgmt"].Value().(string)
		password, _ := security["psk"].Value().(string)
		f.activate(dbus.ObjectPath("psk:"+keyManagement+":"+password), device, ap)
		return "/org/freedesktop/NetworkManager/ActiveConnection/2", "/org/freedesktop/NetworkManager/ActiveConnection/2", nil
	}
	ssid, _ := settings["802-11-wireless"]["ssid"].Value().([]byte)
	f.activate(dbus.ObjectPath("add:"+string(ssid)), device, ap)
	return "/org/freedesktop/NetworkManager/ActiveConnection/1", "/org/freedesktop/NetworkManager/ActiveConnection/1", nil
}

type fakeWirelessDevice struct {
	accessPoints []dbus.ObjectPath
	onScan       func()
}

func (f *fakeWirelessDevice) GetAccessPoints() ([]dbus.ObjectPath, *dbus.Error) {
	return f.accessPoints, nil
}

func (f *fakeWirelessDevice) RequestScan(options map[string]dbus.Variant) *dbus.Error {
	if f.onScan != nil {
		f.onScan()
	}
	return nil
}

type fakeSettings struct {
	mu    sync.Mutex
	paths []dbus.ObjectPath
}

func (f *fakeSettings) ListConnections() ([]dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]dbus.ObjectPath(nil), f.paths...), nil
}

func (f *fakeSettings) remove(path dbus.ObjectPath) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.paths[:0]
	for _, existing := range f.paths {
		if existing != path {
			kept = append(kept, existing)
		}
	}
	f.paths = kept
}

// fakeSettingsConnection serves one profile's settings the way NM does.
type fakeSettingsConnection struct {
	path     dbus.ObjectPath
	settings map[string]map[string]dbus.Variant
	onDelete func()
}

func (f *fakeSettingsConnection) GetSettings() (map[string]map[string]dbus.Variant, *dbus.Error) {
	return f.settings, nil
}

// Delete mirrors Settings.Connection.Delete: NetworkManager forgets the
// profile, so ListConnections no longer lists it.
func (f *fakeSettingsConnection) Delete() *dbus.Error {
	if f.onDelete != nil {
		f.onDelete()
	}
	return nil
}

func waitForSnapshot(t *testing.T, session *WiFiSession, ready func(WiFiSnapshot) bool) WiFiSnapshot {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case snapshot := <-session.Updates():
			if ready(snapshot) {
				return snapshot
			}
		case <-deadline:
			t.Fatal("timed out waiting for a Wi-Fi snapshot")
		}
	}
}

// TestForgetWiFiOnPrivateBus covers the forget action end to end: the profile
// is deleted once after the card's confirmation, the live connection is
// disconnected first, a network without a profile is refused, and the deleted
// profile is gone from saved detection.
func TestForgetWiFiOnPrivateBus(t *testing.T) {
	startPrivateBus(t)
	fake := startFakeNetworkManager(t)
	saved := WiFiNetwork{
		SSID: "home", Security: "wpa2", SavedPath: "/org/freedesktop/NetworkManager/Settings/1",
		APPath: "/org/freedesktop/NetworkManager/AccessPoint/1", Active: true,
	}
	if err := forgetWiFi(testBus, saved); err != nil {
		t.Fatalf("forget: %v", err)
	}
	calls := fake.activations()
	if len(calls) != 1 || calls[0] != "deactivate:/org/freedesktop/NetworkManager/ActiveConnection/2" {
		t.Fatalf("forget calls = %v, want one disconnect first", calls)
	}
	if _, listed := fake.connections[saved.SavedPath]; !listed {
		t.Fatal("the fake lost its connection object")
	}
	if paths, _ := fake.settings.ListConnections(); len(paths) != 0 {
		t.Fatalf("saved profiles after forget = %v, want none", paths)
	}

	// The SSID is no longer known, so it becomes an available network.
	conn, err := testBus()
	if err != nil {
		t.Fatalf("bus after forget: %v", err)
	}
	defer conn.Close()
	snapshot, err := readWiFi(conn)
	if err != nil {
		t.Fatalf("read after forget: %v", err)
	}
	for _, network := range snapshot.Networks {
		if network.SSID == "home" && network.SavedPath != "" {
			t.Fatalf("forgotten network still saved: %+v", network)
		}
	}

	// A network with no profile is refused and deletes nothing.
	before := fake.activations()
	if err := forgetWiFi(testBus, WiFiNetwork{SSID: "nowhere", Security: "wpa2"}); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("forget without a profile = %v, want ErrNotSaved", err)
	}
	if len(fake.activations()) != len(before) {
		t.Fatal("a refused forget still talked to the manager")
	}
}
