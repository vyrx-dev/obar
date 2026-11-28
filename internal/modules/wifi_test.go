package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestWiFiForeground(t *testing.T) {
	normal := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	danger := theme.NetworkDisconnectedForeground
	if danger == (color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}) {
		t.Fatal("disconnected Wi-Fi still uses the unreadable #6b3a3a tone")
	}
	tests := []struct {
		name         string
		disconnected bool
		want         color.RGBA
	}{
		{"connected", false, normal},
		{"disconnected", true, danger},
	}
	for _, tt := range tests {
		if got := wifiForeground(tt.disconnected); got != tt.want {
			t.Errorf("%s: wifiForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
	if theme.NetworkDisconnectedForeground != danger {
		t.Errorf("theme.NetworkDisconnectedForeground = %v, want %v", theme.NetworkDisconnectedForeground, danger)
	}
}
