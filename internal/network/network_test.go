package network

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestTrimSSID(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{"plain bytes", []byte("Airtel_vish_0449"), "Airtel_vish_0449"},
		{"nul padded", []byte("Airtel_vish_0449\x00\x00\x00"), "Airtel_vish_0449"},
		{"all nul", []byte("\x00\x00"), ""},
		{"empty", nil, ""},
		{"nul cuts the tail", []byte("a\x00b"), "a"},
	}
	for _, tt := range tests {
		if got := trimSSID(tt.raw); got != tt.want {
			t.Errorf("%s: trimSSID(%q) = %q, want %q", tt.name, tt.raw, got, tt.want)
		}
	}
}

func TestKindForType(t *testing.T) {
	tests := []struct {
		connectionType string
		want           Kind
	}{
		{"802-11-wireless", KindWiFi},
		{"802-3-ethernet", KindEthernet},
		{"", KindDisconnected},
		{"vpn", KindDisconnected},
		{"802-11-olpc-mesh", KindDisconnected},
		{"bluetooth", KindDisconnected},
	}
	for _, tt := range tests {
		if got := kindForType(tt.connectionType); got != tt.want {
			t.Errorf("kindForType(%q) = %v, want %v", tt.connectionType, got, tt.want)
		}
	}
}

func TestStateLabel(t *testing.T) {
	tests := []struct {
		name  string
		state State
		want  string
	}{
		{"wifi", State{Kind: KindWiFi, Name: "Airtel_vish_0449"}, "wifi Airtel_vish_0449"},
		{"wifi empty ssid", State{Kind: KindWiFi}, "wifi --"},
		{"ethernet", State{Kind: KindEthernet, Name: "enp5s0"}, "eth enp5s0"},
		{"ethernet without interface", State{Kind: KindEthernet}, "eth"},
		{"disconnected", State{Kind: KindDisconnected}, "wifi --"},
		{"zero value", State{}, "wifi --"},
	}
	for _, tt := range tests {
		if got := tt.state.Label(); got != tt.want {
			t.Errorf("%s: Label() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestStateDisconnected(t *testing.T) {
	tests := []struct {
		name  string
		state State
		want  bool
	}{
		{"wifi", State{Kind: KindWiFi, Name: "Airtel_vish_0449"}, false},
		{"wifi empty ssid", State{Kind: KindWiFi}, true},
		{"ethernet", State{Kind: KindEthernet, Name: "enp5s0"}, false},
		{"ethernet without interface", State{Kind: KindEthernet}, false},
		{"disconnected", State{Kind: KindDisconnected}, true},
		{"zero value", State{}, true},
	}
	for _, tt := range tests {
		if got := tt.state.Disconnected(); got != tt.want {
			t.Errorf("%s: Disconnected() = %v, want %v", tt.name, got, tt.want)
		}
		// The colour must follow the label: a placeholder is the only way to
		// show wifi --.
		if placeholder := tt.state.Label() == "wifi --"; placeholder != tt.want {
			t.Errorf("%s: Label() = %q but Disconnected() = %v", tt.name, tt.state.Label(), tt.want)
		}
	}
}

func TestPrimaryConnection(t *testing.T) {
	wirelessPath := dbus.ObjectPath("/org/freedesktop/NetworkManager/ActiveConnection/2")
	ethernetPath := dbus.ObjectPath("/org/freedesktop/NetworkManager/ActiveConnection/7")
	tests := []struct {
		name       string
		properties map[string]dbus.Variant
		wantKind   Kind
		wantPath   dbus.ObjectPath
	}{
		{
			"wireless",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(wirelessPath),
				"PrimaryConnectionType": dbus.MakeVariant(wirelessType),
			},
			KindWiFi,
			wirelessPath,
		},
		{
			"ethernet",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(ethernetPath),
				"PrimaryConnectionType": dbus.MakeVariant(ethernetType),
			},
			KindEthernet,
			ethernetPath,
		},
		{
			// A stale wireless type next to the empty root path is exactly the
			// mid-switch pair the single GetAll prevents.
			"no primary with stale type",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(dbus.ObjectPath("/")),
				"PrimaryConnectionType": dbus.MakeVariant(wirelessType),
			},
			KindDisconnected,
			"",
		},
		{
			"empty path",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(dbus.ObjectPath("")),
				"PrimaryConnectionType": dbus.MakeVariant(wirelessType),
			},
			KindDisconnected,
			"",
		},
		{
			"vpn primary",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(wirelessPath),
				"PrimaryConnectionType": dbus.MakeVariant("vpn"),
			},
			KindDisconnected,
			"",
		},
		{"no properties", map[string]dbus.Variant{}, KindDisconnected, ""},
		{"nil properties", nil, KindDisconnected, ""},
		{
			"wrong value types",
			map[string]dbus.Variant{
				"PrimaryConnection":     dbus.MakeVariant(uint32(1)),
				"PrimaryConnectionType": dbus.MakeVariant(dbus.ObjectPath("/")),
			},
			KindDisconnected,
			"",
		},
	}
	for _, tt := range tests {
		kind, path := primaryConnection(tt.properties)
		if kind != tt.wantKind || path != tt.wantPath {
			t.Errorf("%s: primaryConnection() = %v/%q, want %v/%q", tt.name, kind, path, tt.wantKind, tt.wantPath)
		}
	}
}

func TestOwnerChange(t *testing.T) {
	tests := []struct {
		name string
		body []any
		want ownerEvent
	}{
		{"networkmanager started", []any{networkManagerService, "", ":1.2"}, ownerArrived},
		{"networkmanager restarted", []any{networkManagerService, ":1.2", ":1.9"}, ownerArrived},
		{"networkmanager stopped", []any{networkManagerService, ":1.2", ""}, ownerGone},
		{"other service", []any{"org.freedesktop.UPower", ":1.2", ""}, ownerIgnored},
		{"short body", []any{networkManagerService}, ownerIgnored},
		{"empty body", nil, ownerIgnored},
	}
	for _, tt := range tests {
		if got := ownerChange(tt.body); got != tt.want {
			t.Errorf("%s: ownerChange() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestWarrantsRefresh(t *testing.T) {
	propertiesChanged := func(path, iface string, names ...string) *dbus.Signal {
		changed := map[string]dbus.Variant{}
		for _, name := range names {
			changed[name] = dbus.MakeVariant(uint32(0))
		}
		return &dbus.Signal{
			Name: propertiesInterface + ".PropertiesChanged",
			Path: dbus.ObjectPath(path),
			Body: []any{iface, changed, []string{}},
		}
	}
	tests := []struct {
		name   string
		signal *dbus.Signal
		want   bool
	}{
		{
			"primary connection changed",
			propertiesChanged(networkManagerPath, managerInterface, "PrimaryConnection"),
			true,
		},
		{
			"wireless enabled toggled",
			propertiesChanged(networkManagerPath, managerInterface, "WirelessEnabled"),
			true,
		},
		{
			"connectivity ignored",
			propertiesChanged(networkManagerPath, managerInterface, "Connectivity"),
			false,
		},
		{
			"device properties ignored",
			propertiesChanged("/org/freedesktop/NetworkManager/Devices/2", deviceInterface, "State"),
			false,
		},
		{
			"state changed",
			&dbus.Signal{
				Name: managerInterface + ".StateChanged",
				Path: networkManagerPath,
				Body: []any{uint32(70)},
			},
			true,
		},
		{
			"state changed elsewhere",
			&dbus.Signal{
				Name: managerInterface + ".StateChanged",
				Path: "/org/freedesktop/NetworkManager/Devices/2",
				Body: []any{uint32(70)},
			},
			false,
		},
		{
			"unrelated signal",
			&dbus.Signal{Name: "org.freedesktop.DBus.Properties.PropertiesChanged"},
			false,
		},
		{
			// Handled by ownerChange before warrantsRefresh is consulted.
			"name owner changed",
			&dbus.Signal{
				Name: "org.freedesktop.DBus.NameOwnerChanged",
				Path: "/org/freedesktop/DBus",
				Body: []any{networkManagerService, "", ":1.2"},
			},
			false,
		},
	}
	for _, tt := range tests {
		if got := warrantsRefresh(tt.signal); got != tt.want {
			t.Errorf("%s: warrantsRefresh() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
