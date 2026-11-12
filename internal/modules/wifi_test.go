package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestWiFiForeground(t *testing.T) {
	normal := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	dim := color.RGBA{R: 0x8a, G: 0x8a, B: 0x8a, A: 0xff}
	danger := color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	tests := []struct {
		name         string
		disconnected bool
		strength     uint8
		hasStrength  bool
		want         color.RGBA
	}{
		{"strong", false, 80, true, normal},
		{"strong at 50", false, 50, true, normal},
		{"weak", false, 49, true, dim},
		{"unknown", false, 0, false, normal},
		{"disconnected", true, 80, true, danger},
	}
	for _, tt := range tests {
		if got := wifiForeground(tt.disconnected, tt.strength, tt.hasStrength); got != tt.want {
			t.Errorf("%s: wifiForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
	if theme.NetworkDisconnectedForeground != danger {
		t.Errorf("theme.NetworkDisconnectedForeground = %v, want %v", theme.NetworkDisconnectedForeground, danger)
	}
	if theme.ModuleDimForeground != dim {
		t.Errorf("theme.ModuleDimForeground = %v, want %v", theme.ModuleDimForeground, dim)
	}
}
