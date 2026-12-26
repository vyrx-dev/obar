package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/menu"
)

const (
	bluetoothToggleID     = "bluetooth:toggle"
	bluetoothRefreshID    = "bluetooth:refresh"
	bluetoothUnnamedID    = "bluetooth:unnamed"
	bluetoothForgetPrefix = "bluetooth:forget:"
)

const (
	// bluetoothDiscoveryTimeout bounds every discovery session obar owns. The
	// one-shot timer exists only while that session is owned and the card is
	// open, so a closed or idle card holds none.
	bluetoothDiscoveryTimeout = 15 * time.Second
	// bluetoothScanCooldown spaces automatic scans. It is a timestamp check,
	// never a background timer.
	bluetoothScanCooldown = 30 * time.Second
	// bluetoothPinnedConnected keeps the two first connected devices pinned
	// above the scrolling list. Further connected rows scroll with the rest,
	// so the card's 372 px cap still protects the paired section.
	bluetoothPinnedConnected = 2
)

// bluetoothScanIntent is what a Refresh click asks the client to do.
type bluetoothScanIntent int

const (
	// bluetoothScanLeave follows another client's live scan without claiming
	// ownership or arming a timer.
	bluetoothScanLeave bluetoothScanIntent = iota
	// bluetoothScanStart opens a fresh bounded session obar owns.
	bluetoothScanStart
	// bluetoothScanStop releases the session obar owns.
	bluetoothScanStop
)

// bluetoothManualScan maps a snapshot onto the Refresh click's intent. It reads
// ScanOwned rather than Discovering alone: a foreign scan is left alone, while
// obar's own live scan can be stopped immediately.
func bluetoothManualScan(snapshot bluetooth.Snapshot) bluetoothScanIntent {
	switch {
	case snapshot.ScanOwned:
		return bluetoothScanStop
	case snapshot.Discovering:
		return bluetoothScanLeave
	default:
		return bluetoothScanStart
	}
}

// bluetoothAutoScanAllowed reports whether an automatic scan may start now.
// Scanning waits while the radio is off or absent, while another client already
// scans, during the 30 s cooldown after obar's last automatic scan, and while a
// connected audio device is live so a scan never disturbs A2DP playback.
func bluetoothAutoScanAllowed(snapshot bluetooth.Snapshot, lastScan, now time.Time) bool {
	if !snapshot.Present || !snapshot.Powered {
		return false
	}
	if snapshot.Discovering {
		return false
	}
	if bluetoothHasConnectedAudio(snapshot) {
		return false
	}
	return lastScan.IsZero() || now.Sub(lastScan) >= bluetoothScanCooldown
}

// bluetoothHasConnectedAudio reports whether any connected device is an audio
// sink: headphones, a headset, earbuds or a speaker. It reuses the card's icon
// classification, so a new audio glyph only has to be added there.
func bluetoothHasConnectedAudio(snapshot bluetooth.Snapshot) bool {
	for _, device := range snapshot.Devices {
		if !device.Connected {
			continue
		}
		switch bluetoothKindIcon(device) {
		case bluetoothIconHeadphones, bluetoothIconHeadset, bluetoothIconEarbuds, bluetoothIconSpeaker:
			return true
		}
	}
	return false
}

// Row glyphs come from the CaskaydiaCove Nerd Font icon set; the fallback is
// the plain Bluetooth glyph, so an unknown device kind still reads.
const (
	bluetoothIconHeadphones rune = '\U000F02CB'
	bluetoothIconHeadset    rune = '\U000F02CE'
	bluetoothIconEarbuds    rune = '\U000F184F'
	bluetoothIconSpeaker    rune = '\U000F04C3'
	bluetoothIconKeyboard   rune = '\U000F030C'
	bluetoothIconMouse      rune = '\U000F037D'
	bluetoothIconGamepad    rune = '\U000F0297'
	bluetoothIconPhone      rune = '\U000F011C'
	bluetoothIconComputer   rune = '\U000F0322'
	bluetoothIconDevice     rune = '\U000F00AF'
	bluetoothIconRefresh    rune = '\U000F0450'
	bluetoothIconForget     rune = '\U0000F1F8'
	bluetoothIconConnected  rune = '\U0000F00C'
	bluetoothIconDisconnect rune = '\uf011'
)

// bluetoothMenuItems builds the card for one snapshot. pending keeps a
// device's row in its operation state while the action runs; errorText is the
// one critical line a failed action leaves behind. Nearby devices that report
// no name are real and pairable, so they sit behind one collapsed toggle row
// instead of being dropped; showUnnamed expands them. retainScanned keeps the
// devices an earlier bounded scan found listed after the scan session stops.
func bluetoothMenuItems(snapshot bluetooth.Snapshot, pending map[dbus.ObjectPath]string, errorText string, showUnnamed, retainScanned bool) (menu.Header, []menu.Item) {
	header := menu.Header{
		Title:               "bluetooth",
		Icon:                bluetoothIconDevice,
		ActionID:            bluetoothToggleID,
		Switch:              true,
		SwitchOn:            snapshot.Powered,
		SwitchKeepOpen:      true,
		ActionDisabled:      !snapshot.Present,
		ExtraActionID:       bluetoothRefreshID,
		ExtraActionIcon:     bluetoothIconRefresh,
		ExtraActionSpin:     snapshot.Discovering,
		ExtraActionDisabled: !snapshot.Present || !snapshot.Powered || (snapshot.Discovering && !snapshot.ScanOwned),
	}
	if !snapshot.Present {
		return header, []menu.Item{{Label: "no adapter", Static: true}}
	}

	items := make([]menu.Item, 0, len(snapshot.Devices)+2)
	if errorText != "" {
		items = append(items, menu.Item{Label: errorText, DetailCritical: true, Static: true})
	}
	if !snapshot.Powered {
		items = append(items, menu.Item{Label: "bluetooth is off", Static: true})
		return header, items
	}

	connected, paired, available := bluetoothSections(snapshot, retainScanned)
	named, unnamed := splitUnnamedDevices(available)

	if len(connected) > 0 {
		// 4 px after the header, 2 px between active rows.
		items = append(items, menu.Item{Spacer: true, Height: 4, Pinned: true})
		for index, device := range connected {
			if index > 0 {
				items = append(items, menu.Item{Spacer: true, Height: 2, Pinned: index < bluetoothPinnedConnected})
			}
			items = append(items, bluetoothConnectedRow(device, pending, index < bluetoothPinnedConnected))
		}
	}
	if len(paired) > 0 {
		if len(items) > 0 {
			items = append(items, menu.Item{Spacer: true, Height: 6})
		}
		items = append(items, menu.Item{Heading: true, Label: "paired", Height: 22, Static: true})
		for _, device := range paired {
			items = append(items, bluetoothDeviceRow(device, false, pending))
		}
	}
	if len(named) > 0 || len(unnamed) > 0 {
		if len(items) > 0 {
			items = append(items, menu.Item{Spacer: true, Height: 6})
		}
		items = append(items, menu.Item{Heading: true, Label: "available", Height: 22, Static: true})
		for _, device := range named {
			items = append(items, bluetoothDeviceRow(device, false, pending))
		}
		if len(unnamed) > 0 {
			if showUnnamed {
				items = append(items, menu.Item{ID: bluetoothUnnamedID, Label: "hide unnamed devices", Height: 36, KeepOpen: true})
				for _, device := range unnamed {
					items = append(items, bluetoothDeviceRow(device, false, pending))
				}
			} else {
				plural := ""
				if len(unnamed) != 1 {
					plural = "s"
				}
				label := fmt.Sprintf("show %d unnamed device%s", len(unnamed), plural)
				items = append(items, menu.Item{ID: bluetoothUnnamedID, Label: label, Height: 36, KeepOpen: true, Submenu: true})
			}
		}
	}
	if len(connected) == 0 && len(paired) == 0 && len(available) == 0 {
		label := "no devices"
		if snapshot.Discovering {
			label = "no devices found"
		}
		items = append(items, menu.Item{Label: label, Static: true})
	}
	return header, items
}

// bluetoothSections splits the snapshot into the card's three lists. "Known"
// is Paired || Bonded: a cached discovery entry such as the unpaired gamepad is
// not a pairing. Every nearby device found while scanning is available, named
// or not, so a nameless one can still be paired from the card. retainScanned
// keeps those nearby rows listed after obar's bounded scan stops, so a finished
// scan does not make its results vanish.
func bluetoothSections(snapshot bluetooth.Snapshot, retainScanned bool) (connected, paired, available []bluetooth.Device) {
	for _, device := range snapshot.Devices {
		switch {
		case device.Connected:
			connected = append(connected, device)
		case device.Known():
			paired = append(paired, device)
		case snapshot.Discovering || retainScanned:
			// A nearby device that advertises no name is still a real,
			// pairable device, so it stays here; the card groups it behind its
			// unnamed toggle instead of hiding it.
			available = append(available, device)
		}
	}
	sortDevices(connected)
	sortDevices(paired)
	sortDevices(available)
	return connected, paired, available
}

// splitUnnamedDevices separates nearby devices that report a name from the
// ones BlueZ can only describe by address.
func splitUnnamedDevices(devices []bluetooth.Device) (named, unnamed []bluetooth.Device) {
	for _, device := range devices {
		if device.Named {
			named = append(named, device)
		} else {
			unnamed = append(unnamed, device)
		}
	}
	return named, unnamed
}

func sortDevices(devices []bluetooth.Device) {
	sort.Slice(devices, func(i, j int) bool {
		left, right := strings.ToLower(devices[i].Name), strings.ToLower(devices[j].Name)
		if left == right {
			return devices[i].Path < devices[j].Path
		}
		return left < right
	})
}

// bluetoothConnectedMeta is the quiet status line under a connected device's
// hero title: the pending operation, its battery, or plain "connected".
func bluetoothConnectedMeta(device bluetooth.Device, pending map[dbus.ObjectPath]string) string {
	if operation, busy := pending[device.Path]; busy {
		return operation
	}
	if device.HasBattery {
		return fmt.Sprintf("connected · %d%%", device.Battery)
	}
	return "connected"
}

// bluetoothClickDevice resolves the device a card row reports. A connected
// row's body is informational and carries no ID, so clicking the name resolves
// nothing and never disconnects; only the Disconnect/Forget buttons and the
// paired/available rows report a device.
func bluetoothClickDevice(snapshot bluetooth.Snapshot, id string) (bluetooth.Device, bool) {
	if id == "" {
		return bluetooth.Device{}, false
	}
	for _, device := range snapshot.Devices {
		if string(device.Path) == id {
			return device, true
		}
	}
	return bluetooth.Device{}, false
}

// bluetoothConnectedRow is one unboxed 46 px active-device row: the kind glyph,
// the ellipsized name with its sage active check mark, a quiet metadata line, and the
// disconnect and forget buttons. The row body is informational (no ID, no
// hover band), so a click on the name never disconnects the device; the two
// icon buttons still report their own actions.
func bluetoothConnectedRow(device bluetooth.Device, pending map[dbus.ObjectPath]string, pinned bool) menu.Item {
	_, busy := pending[device.Path]
	row := menu.Item{
		Icon:        bluetoothKindIcon(device),
		LargeIcon:   true,
		Label:       device.Name,
		ActiveMark:  true,
		Detail:      bluetoothConnectedMeta(device, pending),
		DetailQuiet: true,
		Height:      46,
		Pinned:      pinned,
		KeepOpen:    true,
		NoHover:     true,
	}
	if busy {
		// The pending label stays visible and both buttons stay disabled.
		row.Disabled = true
		return row
	}
	row.ActionID = string(device.Path)
	row.ActionIcon = bluetoothIconDisconnect
	if device.Known() {
		row.ActionID2 = bluetoothForgetPrefix + string(device.Path)
		row.ActionIcon2 = bluetoothIconForget
	}
	return row
}

func bluetoothDeviceRow(device bluetooth.Device, connected bool, pending map[dbus.ObjectPath]string) menu.Item {
	row := menu.Item{
		ID:        string(device.Path),
		Icon:      bluetoothKindIcon(device),
		TightIcon: true,
		Label:     device.Name,
		Height:    40,
		// A row action reports its progress and any error in the card, so the
		// card has to stay up while it runs.
		KeepOpen: true,
	}
	if connected {
		row.Suffix = string(bluetoothIconConnected)
	}
	if device.Known() {
		// Forget belongs to a known device; an available row is not paired yet.
		row.ActionID2 = bluetoothForgetPrefix + string(device.Path)
		row.ActionIcon2 = bluetoothIconForget
	}
	if device.HasBattery {
		row.Trailing = fmt.Sprintf("%d%%", device.Battery)
	}
	if operation, busy := pending[device.Path]; busy {
		row.Trailing = operation
		row.Disabled = true
		row.ActionID2, row.ActionIcon2 = "", 0
		row.Suffix = ""
	}
	return row
}

// bluetoothTextLabel derives the short bar label and connected device info in
// one traversal: one connected device shows its kind, several show only the
// count, and none or a powered-off adapter shows plain `bt`. Name is the first
// connected named device in device-path order; unnamed devices are skipped so
// a bare BlueZ address fallback never reaches the bar. Full names and battery
// stay in the card.
func bluetoothTextLabel(snapshot bluetooth.Snapshot) bar.BluetoothLabel {
	label := bar.BluetoothLabel{Text: "bt"}
	if !snapshot.Powered {
		return label
	}
	connected := 0
	kind := "bt"
	var namePath dbus.ObjectPath
	for _, device := range snapshot.Devices {
		if !device.Connected {
			continue
		}
		connected++
		kind = bluetoothTextKind(device)
		if device.Named && device.Name != "" && (label.Name == "" || device.Path < namePath) {
			label.Name = device.Name
			namePath = device.Path
		}
	}
	label.Connected = connected
	switch {
	case connected > 1:
		label.Text = fmt.Sprintf("bt %d", connected)
	case connected == 1:
		label.Text = kind
	default:
		label.Text = "bt"
	}
	return label
}

// bluetoothTextKind maps one connected device's BlueZ Icon onto its short word.
func bluetoothTextKind(device bluetooth.Device) string {
	switch strings.ToLower(device.Icon) {
	case "audio-headset", "audio-earbuds":
		return "bt buds"
	case "audio-headphones":
		return "bt phones"
	case "audio-speaker", "audio-speakers", "audio-card":
		return "bt speaker"
	case "input-gaming":
		return "bt pad"
	case "input-keyboard":
		return "bt kb"
	case "input-mouse":
		return "bt mouse"
	case "phone":
		return "bt phone"
	case "computer":
		return "bt pc"
	}
	return "bt"
}

// bluetoothKindIcon maps BlueZ's Icon string onto a verified Nerd Font glyph.
func bluetoothKindIcon(device bluetooth.Device) rune {
	switch device.Icon {
	case "audio-headphones":
		return bluetoothIconHeadphones
	case "audio-headset":
		return bluetoothIconHeadset
	case "audio-card", "audio-speakers", "audio-speaker":
		return bluetoothIconSpeaker
	case "input-keyboard":
		return bluetoothIconKeyboard
	case "input-mouse":
		return bluetoothIconMouse
	case "input-gaming":
		return bluetoothIconGamepad
	case "phone":
		return bluetoothIconPhone
	case "computer":
		return bluetoothIconComputer
	}
	if strings.EqualFold(device.Icon, "audio-earbuds") || strings.Contains(strings.ToLower(device.Icon), "earbud") {
		return bluetoothIconEarbuds
	}
	return bluetoothIconDevice
}

// bluetoothDeviceName is the alias the agent prompt uses for one path.
func bluetoothDeviceName(snapshot bluetooth.Snapshot, path dbus.ObjectPath) string {
	for _, device := range snapshot.Devices {
		if device.Path == path {
			return device.Name
		}
	}
	return "this device"
}

// bluetoothServiceName names the common BlueZ services in the pairing prompt.
// Anything else stays "this service"; there is no UUID table in obar.
func bluetoothServiceName(uuid string) string {
	switch strings.ToLower(uuid) {
	case "0000110b-0000-1000-8000-00805f9b34fb":
		return "audio sink"
	case "0000110a-0000-1000-8000-00805f9b34fb":
		return "audio source"
	case "00001108-0000-1000-8000-00805f9b34fb":
		return "headset"
	case "0000110e-0000-1000-8000-00805f9b34fb":
		return "remote control"
	case "00001124-0000-1000-8000-00805f9b34fb":
		return "input device"
	}
	return "this service"
}

// bluetoothScanQueue runs start and stop discovery requests strictly in FIFO
// submission order without keeping an idle goroutine around. Each Enqueue bumps
// the generation synchronously on the main loop so a stop queued right after a
// start always skips the stale start before it touches BlueZ, or runs
// immediately after an in-flight start returns.
type bluetoothScanQueue struct {
	mu      sync.Mutex
	gen     uint64
	running bool
	queue   []func(latestGen func() uint64)
}

func (q *bluetoothScanQueue) enqueue(fn func(gen uint64, latestGen func() uint64)) uint64 {
	q.mu.Lock()
	q.gen++
	gen := q.gen
	q.queue = append(q.queue, func(latest func() uint64) { fn(gen, latest) })
	if !q.running {
		q.running = true
		go q.drain()
	}
	q.mu.Unlock()
	return gen
}

func (q *bluetoothScanQueue) latestGen() uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.gen
}

func (q *bluetoothScanQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.queue) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		op := q.queue[0]
		q.queue[0] = nil
		q.queue = q.queue[1:]
		if len(q.queue) == 0 {
			q.queue = q.queue[:0]
		}
		q.mu.Unlock()
		op(q.latestGen)
	}
}
