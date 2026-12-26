package main

import (
	"fmt"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/vyrx-dev/obar/internal/bluetooth"
)

func bluetoothConnected(icons ...string) bluetooth.Snapshot {
	snapshot := bluetooth.Snapshot{Present: true, Powered: true}
	for i, icon := range icons {
		snapshot.Devices = append(snapshot.Devices, bluetooth.Device{
			Path:      dbus.ObjectPath(fmt.Sprintf("/org/bluez/hci0/dev_%d", i)),
			Name:      "Kitchen speaker with a very long name",
			Named:     true,
			Connected: true,
			Icon:      icon,
		})
	}
	return snapshot
}

func TestBluetoothTextLabelKinds(t *testing.T) {
	tests := []struct {
		name string
		icon string
		want string
	}{
		{"headset", "audio-headset", "bt buds"},
		{"earbuds", "audio-earbuds", "bt buds"},
		{"headphones", "audio-headphones", "bt phones"},
		{"speaker", "audio-speaker", "bt speaker"},
		{"speakers", "audio-speakers", "bt speaker"},
		{"card", "audio-card", "bt speaker"},
		{"gamepad", "input-gaming", "bt pad"},
		{"keyboard", "input-keyboard", "bt kb"},
		{"mouse", "input-mouse", "bt mouse"},
		{"phone", "phone", "bt phone"},
		{"computer", "computer", "bt pc"},
		{"unknown", "printer", "bt"},
		{"empty", "", "bt"},
	}
	for _, tt := range tests {
		if got := bluetoothTextLabel(bluetoothConnected(tt.icon)); got.Text != tt.want {
			t.Errorf("%s: label = %q, want %q", tt.name, got.Text, tt.want)
		}
	}
}

func TestBluetoothTextLabelCountsAndStates(t *testing.T) {
	tests := []struct {
		name     string
		snapshot bluetooth.Snapshot
		want     string
	}{
		{"no adapter", bluetooth.Snapshot{}, "bt"},
		{"on, nothing connected", bluetooth.Snapshot{Present: true, Powered: true}, "bt"},
		{"off, nothing connected", bluetooth.Snapshot{Present: true}, "bt"},
		{"off with a stale connection", bluetoothConnected("audio-headset"), "bt"},
		{"two connected", bluetoothConnected("audio-headset", "input-keyboard"), "bt 2"},
		{"three connected", bluetoothConnected("phone", "computer", "input-gaming"), "bt 3"},
	}
	tests[3].snapshot.Powered = false
	for _, tt := range tests {
		if got := bluetoothTextLabel(tt.snapshot); got.Text != tt.want {
			t.Errorf("%s: label = %q, want %q", tt.name, got.Text, tt.want)
		}
	}
}

func TestBluetoothTextLabelConnectedNameAndOrdering(t *testing.T) {
	snapshot := bluetooth.Snapshot{
		Present: true,
		Powered: true,
		Devices: []bluetooth.Device{
			{
				Path:      "/org/bluez/hci0/dev_02",
				Name:      "Second Speaker",
				Named:     true,
				Connected: true,
				Icon:      "audio-speaker",
			},
			{
				Path:      "/org/bluez/hci0/dev_01",
				Name:      "AA:BB:CC:DD:EE:FF",
				Connected: true,
				Icon:      "phone",
			},
			{
				Path:      "/org/bluez/hci0/dev_00",
				Name:      "First Buds",
				Named:     true,
				Connected: true,
				Icon:      "audio-headset",
			},
			{
				Path:  "/org/bluez/hci0/dev_03",
				Name:  "Paired Only",
				Named: true,
				Icon:  "phone",
			},
		},
	}
	label := bluetoothTextLabel(snapshot)
	if label.Text != "bt 3" || label.Connected != 3 {
		t.Fatalf("label = %+v, want bt 3 connected 3", label)
	}
	if label.Name != "First Buds" {
		t.Fatalf("Name = %q, want the first connected named device by path", label.Name)
	}

	unnamed := bluetooth.Snapshot{
		Present: true,
		Powered: true,
		Devices: []bluetooth.Device{
			{
				Path:      "/org/bluez/hci0/dev_01",
				Address:   "AA:BB:CC:DD:EE:FF",
				Name:      "AA:BB:CC:DD:EE:FF",
				Connected: true,
				Icon:      "phone",
			},
		},
	}
	if got := bluetoothTextLabel(unnamed); got.Name != "" || got.Connected != 1 || got.Text != "bt phone" {
		t.Fatalf("unnamed label = %+v, want no leaked address", got)
	}
}
