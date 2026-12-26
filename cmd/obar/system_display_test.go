package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

func allSystemEnabled() enabledSystemModules {
	return enabledSystemModules{
		cpu: true, memory: true, disk: true, recording: true,
		cpuMode: modules.ModeText, memoryMode: modules.ModeText, diskMode: modules.ModeText,
	}
}

func iconOnlySystemEnabled() enabledSystemModules {
	return enabledSystemModules{
		cpu: true, memory: true, disk: true, recording: true,
		cpuMode: modules.ModeIcon, memoryMode: modules.ModeIcon, diskMode: modules.ModeIcon,
	}
}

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
	enabled := allSystemEnabled()

	if got, want := systemDisplayFrom(drifted, enabled), systemDisplayFrom(base, enabled); got != want {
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
	enabled := allSystemEnabled()
	want := systemDisplayFrom(base, enabled)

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
			if got := systemDisplayFrom(changed, enabled); got == want {
				t.Fatalf("%s change was not detected: %+v", test.name, got)
			}
		})
	}
}

func TestSystemDisplayFromMatchesBankersRounding(t *testing.T) {
	// fmt.Sprintf("%.1f", 5.25) formats as "5.2" (banker's rounding) while
	// 5.26 formats as "5.3"; the repaint gate must not suppress the transition.
	a := system.Snapshot{MemoryGiB: 5.25, MemoryOK: true}
	b := system.Snapshot{MemoryGiB: 5.26, MemoryOK: true}
	enabled := enabledSystemModules{memory: true, memoryMode: modules.ModeText}
	if systemDisplayFrom(a, enabled) == systemDisplayFrom(b, enabled) {
		t.Fatalf("5.25 -> 5.26 GiB suppressed by repaint gate: %+v", systemDisplayFrom(a, enabled))
	}
}

func TestSystemDisplayFromZeroesDisabledModules(t *testing.T) {
	snapshot := system.Snapshot{
		CPUPercent:  42,
		CPUOK:       true,
		MemoryGiB:   7.7,
		MemoryOK:    true,
		DiskPercent: 66,
		DiskOK:      true,
		Recording:   true,
	}
	if got := systemDisplayFrom(snapshot, enabledSystemModules{}); got != (systemDisplayState{}) {
		t.Fatalf("disabled modules produced %+v, want the zero state", got)
	}
}

func TestSystemDisplayFromNormalisesUnavailableReadings(t *testing.T) {
	snapshot := system.Snapshot{
		CPUPercent:  42,
		CPUOK:       false,
		MemoryGiB:   7.7,
		MemoryOK:    false,
		DiskPercent: 66,
		DiskOK:      false,
		Recording:   true,
	}
	enabled := allSystemEnabled()
	got := systemDisplayFrom(snapshot, enabled)
	if got.cpuPercent != 0 || got.cpuOK || got.memLabel != "" || got.memOK || got.diskPercent != 0 || got.diskOK {
		t.Fatalf("unavailable readings were not normalised: %+v", got)
	}
	if !got.recording {
		t.Fatalf("recording was dropped: %+v", got)
	}
}

func TestSystemDisplayFromIgnoresCPUWhenDisabled(t *testing.T) {
	enabled := enabledSystemModules{memory: true, disk: true, recording: true}
	base := system.Snapshot{MemoryGiB: 5.6, MemoryOK: true, DiskPercent: 55, DiskOK: true}
	a := base
	b := base
	a.CPUPercent = 10
	b.CPUPercent = 90
	if got := systemDisplayFrom(a, enabled); got != systemDisplayFrom(b, enabled) {
		t.Fatalf("CPU change invalidated the display while CPU is disabled: %+v vs %+v",
			systemDisplayFrom(a, enabled), systemDisplayFrom(b, enabled))
	}
}

func TestSystemDisplayFromIconOnlySuppressesDetailUnlessCritical(t *testing.T) {
	enabled := iconOnlySystemEnabled()
	base := system.Snapshot{
		CPUPercent:  11,
		CPUOK:       true,
		MemoryGiB:   5.6,
		MemoryOK:    true,
		DiskPercent: 55,
		DiskOK:      true,
	}
	quiet := base
	quiet.CPUPercent = 90
	quiet.MemoryGiB = 8.2
	quiet.DiskPercent = 88
	if got, want := systemDisplayFrom(quiet, enabled), systemDisplayFrom(base, enabled); got != want {
		t.Fatalf("icon-only detail drift repainted: %+v, want %+v", got, want)
	}

	critical := base
	critical.CPUPercent = theme.CPUCriticalUsage
	if systemDisplayFrom(critical, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon-only CPU crossing the critical threshold was suppressed")
	}
	unavailable := base
	unavailable.CPUOK = false
	if systemDisplayFrom(unavailable, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon-only CPU availability change was suppressed")
	}
	noMemory := base
	noMemory.MemoryOK = false
	if systemDisplayFrom(noMemory, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon-only memory availability change was suppressed")
	}
	noDisk := base
	noDisk.DiskOK = false
	if systemDisplayFrom(noDisk, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon-only disk availability change was suppressed")
	}
}

func TestSystemDisplayFromIconTextKeepsValueDetail(t *testing.T) {
	enabled := enabledSystemModules{
		cpu: true, memory: true, disk: true,
		cpuMode: modules.ModeIconText, memoryMode: modules.ModeIconText, diskMode: modules.ModeIconText,
	}
	base := system.Snapshot{CPUPercent: 11, CPUOK: true, MemoryGiB: 5.6, MemoryOK: true, DiskPercent: 55, DiskOK: true}
	changed := base
	changed.CPUPercent = 12
	if systemDisplayFrom(changed, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon+text CPU percent change was suppressed")
	}
	changed = base
	changed.MemoryGiB = 5.7
	if systemDisplayFrom(changed, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon+text memory change was suppressed")
	}
	changed = base
	changed.DiskPercent = 56
	if systemDisplayFrom(changed, enabled) == systemDisplayFrom(base, enabled) {
		t.Fatal("icon+text disk change was suppressed")
	}
}
