package mpris

import (
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestParseArtists(t *testing.T) {
	tests := []struct {
		name  string
		value dbus.Variant
		want  []string
	}{
		{"string list", dbus.MakeVariant([]string{"A", "B"}), []string{"A", "B"}},
		{"any list", dbus.MakeVariant([]any{"A", "B"}), []string{"A", "B"}},
		{"plain string", dbus.MakeVariant("kensuke ushio"), []string{"kensuke ushio"}},
		{"blank plain string", dbus.MakeVariant("  "), nil},
		{"unsupported type", dbus.MakeVariant(42), nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := parseArtists(test.value); !slices.Equal(got, test.want) {
				t.Fatalf("parseArtists() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestParseLength(t *testing.T) {
	tests := []struct {
		name  string
		value dbus.Variant
		want  time.Duration
	}{
		{"int64 microseconds", dbus.MakeVariant(int64(4_500_000)), 4*time.Second + 500*time.Millisecond},
		{"uint64 microseconds", dbus.MakeVariant(uint64(2_000_000)), 2 * time.Second},
		{"float microseconds", dbus.MakeVariant(float64(1_500_000)), 1500 * time.Millisecond},
		{"zero", dbus.MakeVariant(int64(0)), 0},
		{"missing", dbus.Variant{}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := parseLength(test.value); got != test.want {
				t.Fatalf("parseLength() = %v, want %v", got, test.want)
			}
		})
	}
}
