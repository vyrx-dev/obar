package network

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// NetworkManager objects the Wi-Fi card reads. Everything is D-Bus; there is no
// polling loop and no subprocess.
const (
	settingsPath      = "/org/freedesktop/NetworkManager/Settings"
	settingsIface     = "org.freedesktop.NetworkManager.Settings"
	settingsConnIface = "org.freedesktop.NetworkManager.Settings.Connection"
	wirelessIface     = "org.freedesktop.NetworkManager.Device.Wireless"
	wifiDeviceType    = uint32(2)

	ip4ConfigInterface     = "org.freedesktop.NetworkManager.IP4Config"
	activeConnectionIface  = "org.freedesktop.NetworkManager.Connection.Active"
	activeStateActivated   = uint32(2)
	activeStateDeactivated = uint32(4)

	apFlagPrivacy = uint32(0x1)

	keyMgmtPSK   = uint32(0x100)
	keyMgmt8021X = uint32(0x200)
	keyMgmtSAE   = uint32(0x400)
	keyMgmtOWE   = uint32(0x800)
	keyMgmtOWETM = uint32(0x1000)

	// WiFiToggleID is the id of the card's radio row. Network ids are access
	// point object paths, so this cannot collide with a network.
	WiFiToggleID = "wifi:toggle"
	// WiFiDisconnectID is the current block's disconnect action.
	WiFiDisconnectID = "wifi:disconnect"
	// WiFiForgetID is the current block's forget action: it deletes the saved
	// profile after the card's inline confirmation.
	WiFiForgetID = "wifi:forget"
	// WiFiForgetIcon is fa-trash, verified in the installed Nerd Font. It sits
	// left of the power glyph and is only drawn when a profile exists.
	WiFiForgetIcon = '\uf1f8'
)

const activationTimeout = 13 * time.Second

// Short card problems. They are shown instead of raw D-Bus errors so the card
// never leaks paths or error text.
const (
	WiFiProblemNoManager = "network manager unavailable"
	WiFiProblemNoDevice  = "no wi-fi device"
	WiFiProblemOff       = "wi-fi is off"
	WiFiProblemScan      = "could not read networks"
)

// ErrWrongPassword marks a supplicant/secret failure, so the card can say
// "wrong password" instead of a generic connection error.
var ErrWrongPassword = errors.New("wrong password")

// ErrNotSaved marks a forget request for a network NetworkManager has no saved
// profile for; the card never offers the action in that case.
var ErrNotSaved = errors.New("network has no saved profile")

// WiFiNetwork is one access point as the card shows it. Several BSSIDs that
// share an SSID are collapsed into one row.
type WiFiNetwork struct {
	SSID      string
	Strength  uint8
	Security  string
	Known     bool
	Active    bool
	Frequency uint32
	IP        string
	APPath    dbus.ObjectPath
	SavedPath dbus.ObjectPath
}

// Signal is the right column's percentage.
func (n WiFiNetwork) Signal() string {
	return fmt.Sprintf("%d%%", n.Strength)
}

// Secured reports whether the card should draw a lock beside the signal.
func (n WiFiNetwork) Secured() bool {
	return n.Security != "open"
}

// NeedsPrompt reports whether the row must ask for a password. A saved profile
// never prompts, even after switching to another network; only a locked AP with
// no saved profile does.
func (n WiFiNetwork) NeedsPrompt() bool {
	return !n.CanActivate()
}

// PromptSupported reports whether the password prompt can build a profile for
// this security type. WEP and enterprise need dialogs this card does not have.
func (n WiFiNetwork) PromptSupported() bool {
	switch n.Security {
	case "wpa", "wpa2", "wpa3":
		return true
	default:
		return false
	}
}

// CanActivate reports whether clicking the row can connect without a secret:
// either a saved profile exists or the access point is open. Remembering a new
// password is deferred until a later phase.
func (n WiFiNetwork) CanActivate() bool {
	return n.SavedPath != "" || n.Security == "open"
}

// WiFiSnapshot is everything the Wi-Fi card needs from one scan.
type WiFiSnapshot struct {
	Ready    bool
	Enabled  bool
	Device   bool
	Scanning bool
	Current  string
	Networks []WiFiNetwork
	Problem  string
}

// scanSafetyTimeout bounds how long a scan may report Scanning when
// NetworkManager never advances LastScan. It is a variable so tests can shorten
// it; it only exists while a scan is running.
var scanSafetyTimeout = 5 * time.Second

// WiFiSession follows one Wi-Fi card's lifetime: it connects, scans once,
// subscribes to NetworkManager while the card is open and closes the bus
// connection when the card goes away. It owns no timer when closed.
type WiFiSession struct {
	connect func() (*dbus.Conn, error)

	updates   chan WiFiSnapshot
	refresh   chan struct{}
	done      chan struct{}
	finished  chan struct{}
	closeOnce sync.Once

	logMu     sync.Mutex
	lastError string
}

// OpenWiFi starts a session on the system bus.
func OpenWiFi() *WiFiSession {
	return openWiFi(systemBus)
}

func systemBus() (*dbus.Conn, error) {
	return dbus.ConnectSystemBus()
}

// openWiFi lets tests supply a private bus connection.
func openWiFi(connect func() (*dbus.Conn, error)) *WiFiSession {
	s := &WiFiSession{
		connect:  connect,
		updates:  make(chan WiFiSnapshot, 1),
		refresh:  make(chan struct{}, 1),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
	}
	go s.run()
	return s
}

// Refresh asks for a fresh scan without blocking the caller. A request while a
// scan is already running is dropped, so a held-down refresh button cannot
// queue scans. It is safe to call once the session has finished.
func (s *WiFiSession) Refresh() {
	select {
	case s.refresh <- struct{}{}:
	default:
	}
}

// Updates carries the latest scan. It replaces an unread snapshot instead of
// queueing a burst, so a signal storm never backs up.
func (s *WiFiSession) Updates() <-chan WiFiSnapshot { return s.updates }

// Finished closes when the session goroutine exits, including a failed
// connect. Callers forward updates until then.
func (s *WiFiSession) Finished() <-chan struct{} { return s.finished }

// Close stops the session and its D-Bus signals. It is safe to call twice.
func (s *WiFiSession) Close() {
	s.closeOnce.Do(func() { close(s.done) })
}

func (s *WiFiSession) run() {
	defer close(s.finished)

	conn, err := s.connect()
	if err != nil {
		s.logFailure(err)
		s.publish(WiFiSnapshot{Ready: true, Problem: WiFiProblemNoManager})
		return
	}
	defer conn.Close()

	signals := make(chan *dbus.Signal, 32)
	conn.Signal(signals)
	if err := subscribeWiFiSignals(conn); err != nil {
		s.logFailure(err)
		s.publish(WiFiSnapshot{Ready: true, Problem: WiFiProblemNoManager})
		return
	}

	// Ask for a fresh scan so the card lists nearby networks, not only the
	// access point NM still had cached. This is the only request at open, and it
	// sets Scanning so the card's header follows a real scan; a LastScan change,
	// or the safety timer, ends it.
	//
	// published is the last snapshot handed to the card. Only this goroutine
	// touches it, so a refresh can republish the current list with Scanning set
	// while the new results are still on their way.
	var (
		published  WiFiSnapshot
		scanning   bool
		scanDevice dbus.ObjectPath
		scanStart  uint64
		safety     *time.Timer
		safetyC    <-chan time.Time
	)

	stopSafety := func() {
		if safety == nil {
			return
		}
		if !safety.Stop() {
			select {
			case <-safety.C:
			default:
			}
		}
		safetyC = nil
	}
	defer stopSafety()

	beginScan := func() {
		scanDevice, _ = findWirelessDevice(conn)
		// LastScan advances at 1 s resolution, so a second scan inside the same
		// second never moves it and falls through to the safety timeout.
		scanStart = wirelessLastScan(conn, scanDevice)
		scanning = true
		published.Scanning = true
		s.publish(published)
		if err := requestScan(conn); err != nil {
			s.logFailure(err)
		}
		if safety == nil {
			safety = time.NewTimer(scanSafetyTimeout)
		} else {
			safety.Reset(scanSafetyTimeout)
		}
		safetyC = safety.C
	}

	completeScan := func() {
		scanning = false
		stopSafety()
		// A refresh that arrived while this scan was running is dropped rather
		// than replayed as a second scan.
		select {
		case <-s.refresh:
		default:
		}
		published = s.scanAndPublish(conn, false)
	}

	// The first snapshot is published before any scan, so a card opened while
	// the radio is off or no device exists shows that state instead of spinning
	// a refresh button whose scan could only fail.
	published = s.scanAndPublish(conn, false)
	if scanAllowed(published) {
		beginScan()
		published = s.scanAndPublish(conn, true)
	}

	// Strength and access-point changes arrive in bursts. Coalesce them so a
	// busy radio costs one scan per burst, not one per signal.
	debounce := time.NewTimer(time.Hour)
	if !debounce.Stop() {
		<-debounce.C
	}
	defer debounce.Stop()
	pending := false

	for {
		select {
		case <-s.done:
			return
		case <-s.refresh:
			// A radio that is off or absent cannot answer a scan, so the request
			// is dropped rather than failing in the log and spinning the button.
			if scanning || !scanAllowed(published) {
				continue
			}
			beginScan()
		case <-safetyC:
			completeScan()
		case signal, ok := <-signals:
			if !ok {
				// A closed channel means the bus connection died; there is
				// nothing left to follow, so the card falls back through
				// Finished instead of spinning on nil signals.
				return
			}
			if !wiFiSignalRelevant(signal) {
				continue
			}
			// LastScan advancing is NetworkManager telling us the scan really
			// finished; signals that arrive before that keep the header spinning.
			if scanning && wirelessLastScan(conn, scanDevice) > scanStart {
				completeScan()
				continue
			}
			if !pending {
				pending = true
				debounce.Reset(300 * time.Millisecond)
			} else {
				debounce.Reset(300 * time.Millisecond)
			}
		case <-debounce.C:
			pending = false
			published = s.scanAndPublish(conn, scanning)
		}
	}
}

func subscribeWiFiSignals(conn *dbus.Conn) error {
	matches := []dbus.MatchOption{
		dbus.WithMatchSender(networkManagerService),
	}
	for _, rule := range []struct {
		iface  string
		member string
	}{
		{propertiesInterface, "PropertiesChanged"},
		{managerInterface, "StateChanged"},
		{wirelessIface, "AccessPointAdded"},
		{wirelessIface, "AccessPointRemoved"},
	} {
		options := append(append([]dbus.MatchOption(nil), matches...),
			dbus.WithMatchInterface(rule.iface), dbus.WithMatchMember(rule.member))
		if err := conn.AddMatchSignal(options...); err != nil {
			return fmt.Errorf("match %s.%s: %w", rule.iface, rule.member, err)
		}
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, networkManagerService),
	); err != nil {
		return fmt.Errorf("match NameOwnerChanged: %w", err)
	}
	return nil
}

// wiFiSignalRelevant is deliberately broad: the bus match already limits the
// sender to NetworkManager, and the debounce bounds the scan rate.
func wiFiSignalRelevant(signal *dbus.Signal) bool {
	switch signal.Name {
	case propertiesInterface + ".PropertiesChanged",
		managerInterface + ".StateChanged",
		wirelessIface + ".AccessPointAdded",
		wirelessIface + ".AccessPointRemoved",
		"org.freedesktop.DBus.NameOwnerChanged":
		return true
	default:
		return false
	}
}

// scanAllowed reports whether NetworkManager can answer a scan at all: a request
// while the radio is off, has no device or failed to read only produces an error
// and a spinning refresh button.
func scanAllowed(snapshot WiFiSnapshot) bool {
	return snapshot.Ready && snapshot.Enabled && snapshot.Device && snapshot.Problem == ""
}

func requestScan(conn *dbus.Conn) error {
	device, err := findWirelessDevice(conn)
	if err != nil {
		return err
	}
	options := map[string]dbus.Variant{}
	if err := conn.Object(networkManagerService, device).
		Call(wirelessIface+".RequestScan", 0, options).Err; err != nil {
		return fmt.Errorf("request scan: %w", err)
	}
	return nil
}

func (s *WiFiSession) scanAndPublish(conn *dbus.Conn, scanning bool) WiFiSnapshot {
	snapshot, err := readWiFi(conn)
	if err != nil {
		s.logFailure(err)
		snapshot.Ready = true
		snapshot.Problem = WiFiProblemScan
	}
	snapshot.Scanning = scanning
	s.publish(snapshot)
	return snapshot
}

// wirelessLastScan reads the device's LastScan property, the monotonic
// timestamp NetworkManager advances when a scan completes. It is read rather
// than guessed, so the header reflects a real scan, never a fake minimum.
func wirelessLastScan(conn *dbus.Conn, device dbus.ObjectPath) uint64 {
	if device == "" {
		return 0
	}
	var properties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, device).
		Call(propertiesInterface+".GetAll", 0, wirelessIface).Store(&properties); err != nil {
		return 0
	}
	return uint64Property(properties, "LastScan")
}

func (s *WiFiSession) publish(snapshot WiFiSnapshot) {
	select {
	case s.updates <- snapshot:
		return
	default:
	}
	select {
	case <-s.updates:
	default:
	}
	select {
	case s.updates <- snapshot:
	default:
	}
}

// logFailure prints a card failure once per distinct message. The same D-Bus
// error repeats on every signal burst, so only a new message is worth a line.
func (s *WiFiSession) logFailure(err error) {
	if err == nil {
		return
	}
	message := err.Error()
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.lastError == message {
		return
	}
	s.lastError = message
	log.Printf("obar: wifi menu: %s", message)
}

// readWiFi is one atomic read of the manager, the Wi-Fi device and its access
// points, joined with the saved profiles so known networks can be marked.
func readWiFi(conn *dbus.Conn) (WiFiSnapshot, error) {
	snapshot := WiFiSnapshot{Ready: true}
	manager := conn.Object(networkManagerService, networkManagerPath)
	var managerProperties map[string]dbus.Variant
	if err := manager.Call(propertiesInterface+".GetAll", 0, managerInterface).Store(&managerProperties); err != nil {
		return snapshot, fmt.Errorf("read manager properties: %w", err)
	}
	snapshot.Enabled = boolProperty(managerProperties, "WirelessEnabled")

	device, err := findWirelessDevice(conn)
	if err != nil {
		if err == errNoWirelessDevice {
			snapshot.Problem = WiFiProblemNoDevice
			return snapshot, nil
		}
		return snapshot, err
	}
	snapshot.Device = true

	var deviceProperties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, device).
		Call(propertiesInterface+".GetAll", 0, deviceInterface).Store(&deviceProperties); err != nil {
		return snapshot, fmt.Errorf("read wi-fi device: %w", err)
	}

	// ActiveAccessPoint lives on the Device.Wireless interface, not on the
	// common Device interface.
	var wirelessProperties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, device).
		Call(propertiesInterface+".GetAll", 0, wirelessIface).Store(&wirelessProperties); err != nil {
		return snapshot, fmt.Errorf("read wi-fi device: %w", err)
	}
	activeAP := objectPath(wirelessProperties, "ActiveAccessPoint")

	if !snapshot.Enabled {
		snapshot.Problem = WiFiProblemOff
		return snapshot, nil
	}

	ipAddress := ipv4Address(conn, deviceProperties)
	saved, err := savedWiFiProfiles(conn)
	if err != nil {
		return snapshot, err
	}

	var accessPoints []dbus.ObjectPath
	if err := conn.Object(networkManagerService, device).
		Call(wirelessIface+".GetAccessPoints", 0).Store(&accessPoints); err != nil {
		return snapshot, fmt.Errorf("list access points: %w", err)
	}

	var raw []WiFiNetwork
	for _, path := range accessPoints {
		var properties map[string]dbus.Variant
		if err := conn.Object(networkManagerService, path).
			Call(propertiesInterface+".GetAll", 0, accessPointInterface).Store(&properties); err != nil {
			continue
		}
		name := trimSSID(bytesProperty(properties, "Ssid"))
		if name == "" {
			continue
		}
		network := WiFiNetwork{
			SSID:     name,
			Strength: uint8Property(properties, "Strength"),
			Security: securityFor(
				uint32Property(properties, "Flags"),
				uint32Property(properties, "WpaFlags"),
				uint32Property(properties, "RsnFlags"),
			),
			Active:    path == activeAP,
			Frequency: uint32Property(properties, "Frequency"),
			APPath:    path,
		}
		if profilePath, ok := savedProfileFor(saved[name], network.Security); ok {
			network.Known = true
			network.SavedPath = profilePath
		}
		raw = append(raw, network)
	}

	snapshot.Networks = collapseNetworks(raw)
	for i := range snapshot.Networks {
		if snapshot.Networks[i].Active {
			snapshot.Networks[i].IP = ipAddress
		}
	}
	if activeAP != "" && activeAP != "/" {
		var activeProperties map[string]dbus.Variant
		if err := conn.Object(networkManagerService, activeAP).
			Call(propertiesInterface+".GetAll", 0, accessPointInterface).Store(&activeProperties); err == nil {
			snapshot.Current = trimSSID(bytesProperty(activeProperties, "Ssid"))
		}
	}
	return snapshot, nil
}

var errNoWirelessDevice = fmt.Errorf("no wireless device")

func findWirelessDevice(conn *dbus.Conn) (dbus.ObjectPath, error) {
	var devices []dbus.ObjectPath
	if err := conn.Object(networkManagerService, networkManagerPath).
		Call(managerInterface+".GetDevices", 0).Store(&devices); err != nil {
		return "", fmt.Errorf("list devices: %w", err)
	}
	for _, path := range devices {
		var properties map[string]dbus.Variant
		if err := conn.Object(networkManagerService, path).
			Call(propertiesInterface+".GetAll", 0, deviceInterface).Store(&properties); err != nil {
			continue
		}
		if uint32Property(properties, "DeviceType") == wifiDeviceType {
			return path, nil
		}
	}
	return "", errNoWirelessDevice
}

// savedProfile is one stored connection profile: the path to activate and the
// key management its security setting declares.
type savedProfile struct {
	path    dbus.ObjectPath
	keyMgmt string
}

// savedProfileFor picks the profile whose key management matches the access
// point's security. Several profiles can share an SSID (for example a WPA2 and
// an enterprise one), so an incompatible profile must never make a row look
// saved.
func savedProfileFor(profiles []savedProfile, apSecurity string) (dbus.ObjectPath, bool) {
	for _, profile := range profiles {
		if compatibleSavedProfile(profile.keyMgmt, apSecurity) {
			return profile.path, true
		}
	}
	return "", false
}

// compatibleSavedProfile avoids treating an enterprise profile as the saved
// profile for a WPA2 AP (and vice versa).
func compatibleSavedProfile(profileKeyMgmt, apSecurity string) bool {
	switch apSecurity {
	case "wpa", "wpa2":
		return profileKeyMgmt == "wpa-psk"
	case "wpa3":
		return profileKeyMgmt == "sae"
	case "enterprise":
		return profileKeyMgmt == "wpa-eap"
	case "open":
		return profileKeyMgmt == ""
	default:
		return false
	}
}

// savedWiFiProfiles maps an SSID to every stored profile for it. The settings
// live behind Settings.Connection.GetSettings(), not the object's properties:
// GetAll there only returns Unsaved/Flags/Filename/VersionId, which is why a
// saved profile was never recognised before.
func savedWiFiProfiles(conn *dbus.Conn) (map[string][]savedProfile, error) {
	var paths []dbus.ObjectPath
	if err := conn.Object(networkManagerService, settingsPath).
		Call(settingsIface+".ListConnections", 0).Store(&paths); err != nil {
		return nil, fmt.Errorf("list saved connections: %w", err)
	}
	saved := make(map[string][]savedProfile, len(paths))
	for _, path := range paths {
		var settings map[string]map[string]dbus.Variant
		if err := conn.Object(networkManagerService, path).
			Call(settingsConnIface+".GetSettings", 0).Store(&settings); err != nil {
			continue
		}
		connection, ok := settings["connection"]
		if !ok || stringProperty(connection, "type") != wirelessType {
			continue
		}
		name := trimSSID(bytesProperty(settings["802-11-wireless"], "ssid"))
		if name == "" {
			continue
		}
		saved[name] = append(saved[name], savedProfile{
			path:    path,
			keyMgmt: stringProperty(settings["802-11-wireless-security"], "key-mgmt"),
		})
	}
	return saved, nil
}

// collapseNetworks folds multiple BSSIDs of one SSID into the strongest, and
// preferably the active or saved, row.
func collapseNetworks(raw []WiFiNetwork) []WiFiNetwork {
	byName := make(map[string]WiFiNetwork, len(raw))
	for _, network := range raw {
		if network.SSID == "" {
			continue
		}
		existing, ok := byName[network.SSID]
		if !ok || betterNetwork(network, existing) {
			byName[network.SSID] = network
		}
	}
	networks := make([]WiFiNetwork, 0, len(byName))
	for _, network := range byName {
		networks = append(networks, network)
	}
	sort.Slice(networks, func(i, j int) bool {
		a, b := networks[i], networks[j]
		if a.Active != b.Active {
			return a.Active
		}
		if a.Known != b.Known {
			return a.Known
		}
		if a.Strength != b.Strength {
			return a.Strength > b.Strength
		}
		return a.SSID < b.SSID
	})
	return networks
}

func betterNetwork(candidate, existing WiFiNetwork) bool {
	if candidate.Active != existing.Active {
		return candidate.Active
	}
	if candidate.Known != existing.Known {
		return candidate.Known
	}
	return candidate.Strength > existing.Strength
}

// securityFor turns the access point flag words into one short label.
func securityFor(flags, wpaFlags, rsnFlags uint32) string {
	combined := wpaFlags | rsnFlags
	switch {
	case flags&apFlagPrivacy == 0 && combined == 0:
		return "open"
	case combined&(keyMgmtSAE|keyMgmtOWE|keyMgmtOWETM) != 0:
		return "wpa3"
	case combined&keyMgmt8021X != 0:
		return "enterprise"
	case rsnFlags&keyMgmtPSK != 0:
		return "wpa2"
	case wpaFlags&keyMgmtPSK != 0:
		return "wpa"
	default:
		return "wep"
	}
}

// ActivateWiFi connects a network the card says can be activated without a
// secret. It runs on its own short-lived system-bus connection so closing the
// card cannot cancel a pending activation.
func ActivateWiFi(network WiFiNetwork) error {
	return activateWiFi(systemBus, network)
}

func activateWiFi(connect func() (*dbus.Conn, error), network WiFiNetwork) error {
	if !network.CanActivate() {
		return fmt.Errorf("network %q needs a password; the card only activates saved or open networks", network.SSID)
	}
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	device, err := findWirelessDevice(conn)
	if err != nil {
		return err
	}
	manager := conn.Object(networkManagerService, networkManagerPath)
	if network.SavedPath != "" {
		if err := manager.Call(managerInterface+".ActivateConnection", 0,
			network.SavedPath, device, network.APPath).Err; err != nil {
			return classifyConnectError(fmt.Errorf("activate %q: %w", network.SSID, err))
		}
		return nil
	}
	settings := openWiFiSettings(network.SSID)
	if err := manager.Call(managerInterface+".AddAndActivateConnection", 0,
		settings, device, network.APPath).Err; err != nil {
		return classifyConnectError(fmt.Errorf("connect %q: %w", network.SSID, err))
	}
	return nil
}

// openWiFiSettings is the minimal profile NetworkManager needs for an open
// access point. A secured network is never reached here.
func openWiFiSettings(ssid string) map[string]map[string]dbus.Variant {
	return map[string]map[string]dbus.Variant{
		"connection": {
			"id":   dbus.MakeVariant("obar " + ssid),
			"type": dbus.MakeVariant(wirelessType),
			"uuid": dbus.MakeVariant(newUUID()),
		},
		"802-11-wireless": {
			"ssid":     dbus.MakeVariant([]byte(ssid)),
			"mode":     dbus.MakeVariant("infrastructure"),
			"security": dbus.MakeVariant(""),
		},
		"ipv4": {"method": dbus.MakeVariant("auto")},
		"ipv6": {"method": dbus.MakeVariant("auto")},
	}
}

// SetWiFiEnabled turns the radio on or off. The card calls it from one row and
// never during a scan.
func SetWiFiEnabled(enabled bool) error {
	return setWiFiEnabled(systemBus, enabled)
}

func setWiFiEnabled(connect func() (*dbus.Conn, error), enabled bool) error {
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Object(networkManagerService, networkManagerPath).
		Call(propertiesInterface+".Set", 0, managerInterface, "WirelessEnabled", dbus.MakeVariant(enabled)).Err
}

// ipv4Address reads the device's first IPv4 address from its Ip4Config.
func ipv4Address(conn *dbus.Conn, deviceProperties map[string]dbus.Variant) string {
	path := objectPath(deviceProperties, "Ip4Config")
	if path == "" || path == "/" {
		return ""
	}
	var properties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, path).
		Call(propertiesInterface+".GetAll", 0, ip4ConfigInterface).Store(&properties); err != nil {
		return ""
	}
	if value, ok := properties["AddressData"]; ok {
		entries, _ := value.Value().([]map[string]dbus.Variant)
		for _, entry := range entries {
			if address, ok := entry["address"].Value().(string); ok && address != "" {
				return address
			}
		}
	}
	return ""
}

// ActivateWiFiWithPassword builds the minimal PSK settings and asks
// NetworkManager to add and activate a profile for the access point. This
// mirrors Noctalia's minimal settings: NM fills the SSID from the AP object,
// and only the key management and psk are supplied. The password is used once
// and never stored in this package.
func ActivateWiFiWithPassword(network WiFiNetwork, password string) (dbus.ObjectPath, error) {
	return activateWiFiWithPassword(systemBus, network, password)
}

func activateWiFiWithPassword(connect func() (*dbus.Conn, error), network WiFiNetwork, password string) (dbus.ObjectPath, error) {
	if password == "" {
		return "", fmt.Errorf("empty password")
	}
	var keyManagement string
	switch network.Security {
	case "wpa", "wpa2":
		keyManagement = "wpa-psk"
	case "wpa3":
		keyManagement = "sae"
	default:
		return "", fmt.Errorf("network %q uses %s security, which the password prompt does not handle", network.SSID, network.Security)
	}
	conn, err := connect()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	device, err := findWirelessDevice(conn)
	if err != nil {
		return "", err
	}
	settings := map[string]map[string]dbus.Variant{
		"802-11-wireless-security": {
			"key-mgmt": dbus.MakeVariant(keyManagement),
			"psk":      dbus.MakeVariant(password),
		},
	}
	var connectionPath, activePath dbus.ObjectPath
	if err := conn.Object(networkManagerService, networkManagerPath).
		Call(managerInterface+".AddAndActivateConnection", 0, settings, device, network.APPath).
		Store(&connectionPath, &activePath); err != nil {
		return "", fmt.Errorf("connect %q: %w", network.SSID, classifyConnectError(err))
	}
	return activePath, nil
}

// WaitWiFiActivation follows the ActiveConnection returned by an activation
// until NM reports activated or deactivated. This is Noctalia's pending
// activation idea, cut down to one path and one signal: it is how a wrong PSK
// becomes an inline error after AddAndActivateConnection accepted the request.
func WaitWiFiActivation(active dbus.ObjectPath) error {
	return waitWiFiActivation(systemBus, active)
}

func waitWiFiActivation(connect func() (*dbus.Conn, error), active dbus.ObjectPath) error {
	if active == "" || active == "/" {
		return fmt.Errorf("activation failed")
	}
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(networkManagerService),
		dbus.WithMatchObjectPath(active),
		dbus.WithMatchInterface(propertiesInterface),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		return err
	}
	state := func() (uint32, bool) {
		var properties map[string]dbus.Variant
		if err := conn.Object(networkManagerService, active).
			Call(propertiesInterface+".GetAll", 0, activeConnectionIface).Store(&properties); err != nil {
			return 0, false
		}
		return uint32Property(properties, "State"), true
	}
	if current, ok := state(); ok {
		if current == activeStateActivated {
			return nil
		}
		if current == activeStateDeactivated {
			return activationFailure(conn, active)
		}
	}
	timer := time.NewTimer(activationTimeout)
	defer timer.Stop()
	for {
		select {
		case signal, ok := <-signals:
			if !ok {
				return fmt.Errorf("connection closed")
			}
			if signal.Path != active || len(signal.Body) < 2 {
				continue
			}
			changed, ok := signal.Body[1].(map[string]dbus.Variant)
			if !ok {
				continue
			}
			value, present := changed["State"]
			if !present {
				continue
			}
			currentState, _ := value.Value().(uint32)
			if currentState == activeStateActivated {
				return nil
			}
			if currentState == activeStateDeactivated {
				return activationFailure(conn, active)
			}
		case <-timer.C:
			return fmt.Errorf("connection timed out")
		}
	}
}

// activationFailure inspects the device StateReason after an ActiveConnection
// deactivates. Supplicant and no-secrets reasons map to ErrWrongPassword; the
// rest stay generic. Reason codes are from NetworkManager's Device interface.
func activationFailure(conn *dbus.Conn, active dbus.ObjectPath) error {
	var properties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, active).
		Call(propertiesInterface+".GetAll", 0, activeConnectionIface).Store(&properties); err == nil {
		if devices := objectPaths(properties, "Devices"); len(devices) > 0 {
			var deviceProperties map[string]dbus.Variant
			if err := conn.Object(networkManagerService, devices[0]).
				Call(propertiesInterface+".GetAll", 0, deviceInterface).Store(&deviceProperties); err == nil {
				if wrongPasswordReason(uint32Property(deviceProperties, "StateReason")) {
					return ErrWrongPassword
				}
			}
		}
	}
	return fmt.Errorf("could not connect")
}

// wrongPasswordReason covers NO_SECRETS (43) and the supplicant failures that
// a missing or bad PSK produces.
func wrongPasswordReason(reason uint32) bool {
	switch reason {
	case 7, 8, 9, 10, 11, 43:
		return true
	default:
		return false
	}
}

// classifyConnectError maps a synchronous NM error text to ErrWrongPassword
// without ever exposing the text or the password.
func classifyConnectError(err error) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	for _, hint := range []string{"secret", "supplicant", "802-1x", "psk", "pre-shared"} {
		if strings.Contains(text, hint) {
			return ErrWrongPassword
		}
	}
	return err
}

// ForgetWiFi deletes the saved profile for a network and disconnects it first
// when it is the current connection. The card calls it only after its inline
// confirmation; tests never run it against the real radio.
func ForgetWiFi(target WiFiNetwork) error {
	return forgetWiFi(systemBus, target)
}

func forgetWiFi(connect func() (*dbus.Conn, error), target WiFiNetwork) error {
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	path := target.SavedPath
	if path == "" {
		saved, err := savedWiFiProfiles(conn)
		if err != nil {
			return err
		}
		if compatible, ok := savedProfileFor(saved[target.SSID], target.Security); ok {
			path = compatible
		}
	}
	if path == "" {
		return ErrNotSaved
	}
	// Disconnect and forget stay separate actions: forget drops the profile too,
	// so the live connection has to go first.
	if target.Active {
		if err := disconnectWiFiConn(conn); err != nil {
			return err
		}
	}
	if err := conn.Object(networkManagerService, path).
		Call(settingsConnIface+".Delete", 0).Err; err != nil {
		return fmt.Errorf("forget %q: %w", target.SSID, err)
	}
	return nil
}

// DisconnectWiFi drops the active Wi-Fi connection. The card calls it from the
// current block's action; tests never run it against the real radio.
func DisconnectWiFi() error {
	return disconnectWiFi(systemBus)
}

func disconnectWiFi(connect func() (*dbus.Conn, error)) error {
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	return disconnectWiFiConn(conn)
}

func disconnectWiFiConn(conn *dbus.Conn) error {
	var properties map[string]dbus.Variant
	if err := conn.Object(networkManagerService, networkManagerPath).
		Call(propertiesInterface+".GetAll", 0, managerInterface).Store(&properties); err != nil {
		return fmt.Errorf("read manager properties: %w", err)
	}
	kind, primary := primaryConnection(properties)
	if kind != KindWiFi || primary == "" {
		return fmt.Errorf("no active Wi-Fi connection")
	}
	if err := conn.Object(networkManagerService, networkManagerPath).
		Call(managerInterface+".DeactivateConnection", 0, primary).Err; err != nil {
		return fmt.Errorf("disconnect: %w", err)
	}
	return nil
}

func newUUID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

func uint32Property(properties map[string]dbus.Variant, key string) uint32 {
	value, ok := properties[key]
	if !ok {
		return 0
	}
	number, _ := value.Value().(uint32)
	return number
}

func uint8Property(properties map[string]dbus.Variant, key string) uint8 {
	value, ok := properties[key]
	if !ok {
		return 0
	}
	number, _ := value.Value().(uint8)
	return number
}

func uint64Property(properties map[string]dbus.Variant, key string) uint64 {
	value, ok := properties[key]
	if !ok {
		return 0
	}
	number, _ := value.Value().(uint64)
	return number
}

func bytesProperty(properties map[string]dbus.Variant, key string) []byte {
	value, ok := properties[key]
	if !ok {
		return nil
	}
	data, _ := value.Value().([]byte)
	return data
}

func boolProperty(properties map[string]dbus.Variant, key string) bool {
	value, ok := properties[key]
	if !ok {
		return false
	}
	flag, _ := value.Value().(bool)
	return flag
}

func variantMap(properties map[string]dbus.Variant, key string) (map[string]dbus.Variant, bool) {
	value, ok := properties[key]
	if !ok {
		return nil, false
	}
	nested, ok := value.Value().(map[string]dbus.Variant)
	return nested, ok
}
