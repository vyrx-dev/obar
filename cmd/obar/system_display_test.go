package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/system"
)

func TestSystemDisplayFromIgnoresSubTenthMemoryDrift(t *testing.T) {
	base := system.Snapshot{
		CPUPercent:  11,
		CPUOK:       true,
		MemoryGiB:   5.60,
		MemoryOK:    true,
		DiskPercent: 55,
		DiskOK:      true,
		Recording:   false,
	}
	drifted := base
	drifted.MemoryGiB = 5.604

	if got, want := systemDisplayFrom(drifted), systemDisplayFrom(base); got != want {
		t.Fatalf("systemDisplayFrom() = %+v, want %+v for drift below one tenth", got, want)
	}
}

func TestSystemDisplayFromDetectsEveryPaintedChange(t *testing.T) {
	base := system.Snapshot{
		CPUPercent:  11,
		CPUOK:       true,
		MemoryGiB:   5.6,
		MemoryOK:    true,
		DiskPercent: 55,
		DiskOK:      true,
		Recording:   false,
	}
	want := systemDisplayFrom(base)

	tests := []struct {
		name   string
		change func(*system.Snapshot)
	}{
		{"cpu percent", func(s *system.Snapshot) { s.CPUPercent++ }},
		{"cpu ok", func(s *system.Snapshot) { s.CPUOK = false }},
		{"memory tenth", func(s *system.Snapshot) { s.MemoryGiB += 0.1 }},
		{"memory ok", func(s *system.Snapshot) { s.MemoryOK = false }},
		{"disk percent", func(s *system.Snapshot) { s.DiskPercent++ }},
		{"disk ok", func(s *system.Snapshot) { s.DiskOK = false }},
		{"recording", func(s *system.Snapshot) { s.Recording = true }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			changed := base
			test.change(&changed)
			if got := systemDisplayFrom(changed); got == want {
				t.Fatalf("%s change was not detected: %+v", test.name, got)
			}
		})
	}
}
