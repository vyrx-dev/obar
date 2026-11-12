package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestWiFiForeground(t *testing.T) {
	normal := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	danger := color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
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
