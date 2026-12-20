package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/system"
)

func TestModuleDemandWants(t *testing.T) {
	var demand moduleDemand
	if demand.wants(bar.ModuleCPU) {
		t.Fatal("empty demand wants cpu")
	}
	demand.enabled[bar.ModuleCPU] = true
	demand.cards[bar.ModuleMemory] = true
	if !demand.wants(bar.ModuleCPU) {
		t.Fatal("enabled module is not wanted")
	}
	if !demand.wants(bar.ModuleMemory) {
		t.Fatal("open hidden-module card is not wanted")
	}
	if demand.wants(bar.ModuleDisk) {
		t.Fatal("unrelated module is wanted")
	}
}

func TestEnabledModuleSetIgnoresOrder(t *testing.T) {
	first := bar.Layout{
		Left:   []bar.ModuleID{bar.ModuleWorkspaces},
		Center: []bar.ModuleID{bar.ModuleMedia},
		Right:  []bar.ModuleID{bar.ModuleCPU, bar.ModuleClock},
	}
	second := bar.Layout{
		Left:   []bar.ModuleID{bar.ModuleClock},
		Center: []bar.ModuleID{bar.ModuleCPU},
		Right:  []bar.ModuleID{bar.ModuleMedia, bar.ModuleWorkspaces},
	}
	if bar.EnabledModules(first) != bar.EnabledModules(second) {
		t.Fatal("reordered layout changed the enabled set")
	}
}

func TestSystemSamplingFollowsDemand(t *testing.T) {
	demand := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Right: []bar.ModuleID{bar.ModuleRecording},
	})}
	got := systemSamplingFor(demand)
	if got != (system.Sampling{Recording: true}) {
		t.Fatalf("sampling = %+v, want recording only", got)
	}
	if got.CPU || got.Memory || got.Disk {
		t.Fatalf("disabled samplers are active: %+v", got)
	}
}

func TestHiddenCardTemporarilyDemandsSampler(t *testing.T) {
	demand := moduleDemand{enabled: bar.EnabledModules(bar.Layout{})}
	if sampling := systemSamplingFor(demand); sampling.CPU {
		t.Fatal("hidden cpu card sampled before opening")
	}
	demand.cards[bar.ModuleCPU] = true
	if sampling := systemSamplingFor(demand); !sampling.CPU {
		t.Fatal("open hidden cpu card did not demand the sampler")
	}
	demand.cards[bar.ModuleCPU] = false
	if sampling := systemSamplingFor(demand); sampling.CPU {
		t.Fatal("closed hidden cpu card kept the sampler")
	}
}

func TestSamplingWithHeartbeatAvailability(t *testing.T) {
	ai := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Center: []bar.ModuleID{bar.ModuleAI},
	})}
	if samplingWithHeartbeat(ai, false, false).Heartbeat {
		t.Fatal("unavailable ai module requested a heartbeat")
	}
	if !samplingWithHeartbeat(ai, true, false).Heartbeat {
		t.Fatal("available ai module did not request a heartbeat")
	}
	if samplingWithHeartbeat(moduleDemand{}, true, true).Heartbeat {
		t.Fatal("hidden modules requested a heartbeat")
	}

	github := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Right: []bar.ModuleID{bar.ModuleGitHub},
	})}
	if samplingWithHeartbeat(github, false, false).Heartbeat {
		t.Fatal("unready github module requested a heartbeat")
	}
	if !samplingWithHeartbeat(github, false, true).Heartbeat {
		t.Fatal("ready github module did not request a heartbeat")
	}
}

func TestSamplingWithHeartbeatMediaCardAndProbes(t *testing.T) {
	media := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Center: []bar.ModuleID{bar.ModuleMedia},
	})}
	if samplingWithHeartbeat(media, false, false).Heartbeat {
		t.Fatal("enabled media module alone requested a heartbeat")
	}

	var carded moduleDemand
	carded.cards[bar.ModuleMedia] = true
	if !samplingWithHeartbeat(carded, false, false).Heartbeat {
		t.Fatal("open media card did not request a heartbeat")
	}

	// Heartbeat wraps systemSamplingFor without disturbing its probes.
	mixed := moduleDemand{enabled: bar.EnabledModules(bar.Layout{
		Center: []bar.ModuleID{bar.ModuleAI, bar.ModuleCPU},
	})}
	got := samplingWithHeartbeat(mixed, true, false)
	if got != (system.Sampling{CPU: true, Heartbeat: true}) {
		t.Fatalf("sampling = %+v, want cpu plus heartbeat", got)
	}
}

func TestLifecyclePlanDoesNotRestartOnReorder(t *testing.T) {
	var lifecycle moduleLifecycle
	first := bar.EnabledModules(bar.Layout{
		Right: []bar.ModuleID{bar.ModuleCPU, bar.ModuleBattery, bar.ModuleClock},
	})
	start, stop := lifecycle.plan(first)
	if !start[bar.ModuleBattery] || !start[bar.ModuleClock] {
		t.Fatalf("initial start = %v, want battery and clock", start)
	}
	if stop != (moduleSet{}) {
		t.Fatalf("initial stop = %v, want none", stop)
	}

	second := bar.EnabledModules(bar.Layout{
		Left:   []bar.ModuleID{bar.ModuleClock},
		Center: []bar.ModuleID{bar.ModuleCPU},
		Right:  []bar.ModuleID{bar.ModuleBattery},
	})
	start, stop = lifecycle.plan(second)
	if start != (moduleSet{}) || stop != (moduleSet{}) {
		t.Fatalf("reorder restarted backends: start=%v stop=%v", start, stop)
	}
}

func TestLifecyclePlanStopsAndRestartsExactlyOnce(t *testing.T) {
	var lifecycle moduleLifecycle
	enabled := bar.EnabledModules(bar.Layout{Right: []bar.ModuleID{bar.ModuleBattery}})
	if start, _ := lifecycle.plan(enabled); !start[bar.ModuleBattery] {
		t.Fatal("battery did not start")
	}
	if start, stop := lifecycle.plan(moduleSet{}); start != (moduleSet{}) || !stop[bar.ModuleBattery] {
		t.Fatalf("disable plan start=%v stop=%v", start, stop)
	}
	if start, stop := lifecycle.plan(enabled); !start[bar.ModuleBattery] || stop != (moduleSet{}) {
		t.Fatalf("re-enable plan start=%v stop=%v", start, stop)
	}
}

func TestLifecycleSetRunningReconcilesFailedOpen(t *testing.T) {
	var lifecycle moduleLifecycle
	lifecycle.setRunning(bar.ModuleBluetooth, true)
	start, stop := lifecycle.plan(moduleSet{})
	if start != (moduleSet{}) || !stop[bar.ModuleBluetooth] {
		t.Fatalf("failed open reconcile: start=%v stop=%v, want stop[Bluetooth]", start, stop)
	}
}
