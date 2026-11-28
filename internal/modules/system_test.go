package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestCPULabel(t *testing.T) {
	tests := []struct {
		name  string
		usage int
		ok    bool
		want  string
	}{
		{"reading", 11, true, "cpu 11%"},
		{"placeholder", 0, false, "cpu --"},
		{"hundred", 100, true, "cpu 100%"},
	}
	for _, tt := range tests {
		if got := cpuLabel(tt.usage, tt.ok); got != tt.want {
			t.Errorf("%s: cpuLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestCPUForeground(t *testing.T) {
	normal := color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	danger := theme.CPUCriticalForeground
	if danger == (color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}) {
		t.Fatal("CPU danger still uses the unreadable #6b3a3a tone")
	}
	tests := []struct {
		name  string
		usage int
		ok    bool
		want  color.RGBA
	}{
		{"below critical", 91, true, normal},
		{"at critical", 92, true, danger},
		{"above critical", 100, true, danger},
		{"placeholder stays normal", 100, false, normal},
	}
	for _, tt := range tests {
		if got := cpuForeground(tt.usage, tt.ok); got != tt.want {
			t.Errorf("%s: cpuForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
	if theme.ModuleForeground != normal {
		t.Errorf("theme.ModuleForeground = %v, want %v", theme.ModuleForeground, normal)
	}
}

func TestMemoryLabel(t *testing.T) {
	tests := []struct {
		name    string
		usedGiB float64
		ok      bool
		want    string
	}{
		{"one decimal", 5.98, true, "mem 6.0gb"},
		{"zero", 0, true, "mem 0.0gb"},
		{"placeholder", 0, false, "mem --"},
	}
	for _, tt := range tests {
		if got := memoryLabel(tt.usedGiB, tt.ok); got != tt.want {
			t.Errorf("%s: memoryLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDiskLabel(t *testing.T) {
	tests := []struct {
		name       string
		percentage int
		ok         bool
		want       string
	}{
		{"reading", 63, true, "disk 63%"},
		{"placeholder", 0, false, "disk --"},
	}
	for _, tt := range tests {
		if got := diskLabel(tt.percentage, tt.ok); got != tt.want {
			t.Errorf("%s: diskLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
