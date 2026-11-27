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
		if got := bluetoothTextLabel(bluetoothConnected(tt.icon)); got != tt.want {
			t.Errorf("%s: label = %q, want %q", tt.name, got, tt.want)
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
		if got := bluetoothTextLabel(tt.snapshot); got != tt.want {
			t.Errorf("%s: label = %q, want %q", tt.name, got, tt.want)
		}
	}
}
