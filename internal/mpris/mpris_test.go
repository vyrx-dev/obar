package mpris

import (
	"slices"
	"testing"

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
