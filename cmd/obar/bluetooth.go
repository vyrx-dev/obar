package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/bluetooth"
	"github.com/vyrx-dev/obar/internal/menu"
)

const (
	bluetoothToggleID     = "bluetooth:toggle"
	bluetoothRefreshID    = "bluetooth:refresh"
	bluetoothUnnamedID    = "bluetooth:unnamed"
	bluetoothForgetPrefix = "bluetooth:forget:"
)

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
// instead of being dropped; showUnnamed expands them.
func bluetoothMenuItems(snapshot bluetooth.Snapshot, pending map[dbus.ObjectPath]string, errorText string, showUnnamed bool) (menu.Header, []menu.Item) {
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
		ExtraActionDisabled: snapshot.Discovering && !snapshot.ScanOwned,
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

	connected, paired, available := bluetoothSections(snapshot)
	named, unnamed := splitUnnamedDevices(available)

	if len(connected) > 0 {
		items = append(items, menu.Item{Spacer: true, Height: 8, Pinned: true})
		for _, device := range connected {
			items = append(items, bluetoothHeroItems(device, pending)...)
		}
	}
	if len(paired) > 0 {
		if len(connected) == 0 {
			items = append(items, menu.Item{Spacer: true, Height: 6})
		}
		items = append(items, menu.Item{Heading: true, Label: "paired", Height: 22, Static: true})
		for _, device := range paired {
			items = append(items, bluetoothDeviceRow(device, false, pending))
		}
	}
	if len(named) > 0 || len(unnamed) > 0 {
		if len(connected) > 0 || len(paired) > 0 {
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
// or not, so a nameless one can still be paired from the card.
func bluetoothSections(snapshot bluetooth.Snapshot) (connected, paired, available []bluetooth.Device) {
	for _, device := range snapshot.Devices {
		switch {
		case device.Connected:
			connected = append(connected, device)
		case device.Known():
			paired = append(paired, device)
		case snapshot.Discovering:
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

// bluetoothHeroItems is one connected device's rounded box: a title row with
// the status dot and a quiet metadata row carrying disconnect and forget.
func bluetoothHeroItems(device bluetooth.Device, pending map[dbus.ObjectPath]string) []menu.Item {
	_, busy := pending[device.Path]
	title := menu.Item{
		ID:        string(device.Path),
		Icon:      bluetoothKindIcon(device),
		TightIcon: true,
		Label:     device.Name,
		TitleFace: true,
		Height:    28,
		Box:       true,
		Pinned:    true,
		KeepOpen:  true,
		NoHover:   true,
	}
	if busy {
		title.Disabled = true
	} else {
		title.EndDot = true
	}
	meta := menu.Item{
		ID:         string(device.Path),
		Label:      bluetoothConnectedMeta(device, pending),
		QuietLabel: true,
		Height:     30,
		Box:        true,
		Pinned:     true,
		KeepOpen:   true,
		NoHover:    true,
	}
	if busy {
		meta.Disabled = true
	} else {
		meta.ActionID = string(device.Path)
		meta.ActionIcon = bluetoothIconDisconnect
		if device.Known() {
			meta.ActionID2 = bluetoothForgetPrefix + string(device.Path)
			meta.ActionIcon2 = bluetoothIconForget
		}
	}
	return []menu.Item{
		{Spacer: true, Height: 6, Box: true, BoxStart: true, Pinned: true},
		title,
		meta,
		{Spacer: true, Height: 6, Box: true, BoxEnd: true, Pinned: true},
		{Spacer: true, Height: 6, Pinned: true},
	}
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

// bluetoothTextLabel is the short bar label for text mode: one connected
// device shows its kind, several show only the count, and none or a powered-off
// adapter shows plain `bt`. Full names and battery stay in the card.
func bluetoothTextLabel(snapshot bluetooth.Snapshot) string {
	if !snapshot.Powered {
		return "bt"
	}
	connected := 0
	kind := "bt"
	for _, device := range snapshot.Devices {
		if !device.Connected {
			continue
		}
		connected++
		kind = bluetoothTextKind(device)
	}
	switch {
	case connected > 1:
		return fmt.Sprintf("bt %d", connected)
	case connected == 1:
		return kind
	default:
		return "bt"
	}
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
	case "audio-card", "audio-speakers":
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
