package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/nixupdate"
)

func TestNixLabel(t *testing.T) {
	tests := []struct {
		name   string
		status nixupdate.Status
		want   string
	}{
		{"ok", nixupdate.Status{Days: 8}, "\uf2dc  8d"},
		{"missing", nixupdate.Status{Missing: true}, "\uf2dc  ?"},
	}
	for _, tt := range tests {
		if got := nixLabel(tt.status); got != tt.want {
			t.Errorf("%s: nixLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNixUpdateForeground(t *testing.T) {
	tests := []struct {
		name   string
		status nixupdate.Status
		want   color.RGBA
	}{
		{"ok", nixupdate.Status{Days: 0}, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}},
		{"six days", nixupdate.Status{Days: 6}, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}},
		{"warning", nixupdate.Status{Days: 8}, color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}},
		{"thirteen days", nixupdate.Status{Days: 13}, color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}},
		{"critical", nixupdate.Status{Days: 14}, color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}},
		{"missing", nixupdate.Status{Missing: true}, color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}},
	}
	for _, tt := range tests {
		if got := nixUpdateForeground(tt.status); got != tt.want {
			t.Errorf("%s: nixUpdateForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
