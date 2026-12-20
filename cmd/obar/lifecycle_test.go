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

func TestOnlyLiveCardsNeedHeartbeat(t *testing.T) {
	var d moduleDemand
	d.enabled[bar.ModuleAI] = true
	d.enabled[bar.ModuleGitHub] = true
	d.enabled[bar.ModuleMedia] = true
	if systemSamplingFor(d).Heartbeat {
		t.Fatal("closed cards requested a 2 s heartbeat")
	}
	for _, id := range []bar.ModuleID{bar.ModuleMedia, bar.ModuleAI} {
		d.cards[id] = true
		if !systemSamplingFor(d).Heartbeat {
			t.Fatalf("open card %v did not request a heartbeat", id)
		}
		d.cards[id] = false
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
