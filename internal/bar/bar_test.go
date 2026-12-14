package bar

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/battery"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/tray"
)

// countingTray records how often the bar asks the tray host for entries, so a
// hidden tray module is proven not to query it.
type countingTray struct {
	visibleCalls int
	entryCalls   int
}

func (t *countingTray) VisibleCount() int {
	t.visibleCalls++
	return 1
}

func (t *countingTray) Entries(int32) []tray.Entry {
	t.entryCalls++
	return nil
}

func TestSnapshotSkipsModulesTheLayoutDoesNotDraw(t *testing.T) {
	b := newLayoutBar(t)
	traySource := &countingTray{}
	b.tray = traySource
	clockCalls := 0
	b.timerLine = func() TimerLine {
		clockCalls++
		return TimerLine{Remaining: time.Minute, Total: time.Minute}
	}

	b.SetLayout(layoutWithout(defaultLayout(), ModuleTray, ModuleClock))
	drawLayoutBar(t, b)
	if traySource.visibleCalls != 0 || traySource.entryCalls != 0 {
		t.Fatalf("hidden tray queried: visible %d entries %d", traySource.visibleCalls, traySource.entryCalls)
	}
	if clockCalls != 0 {
		t.Fatalf("hidden clock queried %d times", clockCalls)
	}

	// Drawing both back proves the gate follows the layout instead of skipping
	// the clients permanently.
	b.SetLayout(defaultLayout())
	drawLayoutBar(t, b)
	if traySource.visibleCalls == 0 || traySource.entryCalls == 0 {
		t.Fatalf("drawn tray queried: visible %d entries %d", traySource.visibleCalls, traySource.entryCalls)
	}
	if clockCalls == 0 {
		t.Fatal("drawn clock was never queried")
	}
}

func TestSetBackendsRepaintsOnlyWhenAClientChanges(t *testing.T) {
	b := newLayoutBar(t)
	repaints := 0
	b.invalidateFn = func() { repaints++ }

	b.SetBackends(Backends{})
	if repaints != 0 {
		t.Fatalf("unchanged nil backends repainted %d times", repaints)
	}

	client := new(battery.Client)
	b.SetBackends(Backends{Battery: client})
	if repaints != 1 {
		t.Fatalf("new backend repainted %d times, want 1", repaints)
	}

	b.SetBackends(Backends{Battery: client})
	if repaints != 1 {
		t.Fatalf("same backend repainted again: %d", repaints)
	}

	b.SetBackends(Backends{})
	if repaints != 2 {
		t.Fatalf("removed backend repainted %d times, want 2", repaints)
	}
}

func TestSystemSnapshotSkipsWhenNoSystemModuleIsDrawn(t *testing.T) {
	client := system.NewWithSampling(system.Sampling{Memory: true})
	t.Cleanup(client.Close)
	if snapshot := client.Snapshot(); !snapshot.MemoryOK {
		t.Fatalf("memory read did not succeed: %+v", snapshot)
	}

	b := newLayoutBar(t)
	b.system = client
	b.SetLayout(layoutWithout(defaultLayout(), ModuleCPU, ModuleMemory, ModuleDisk, ModuleRecording))
	if enabled := enabledModules(b.currentLayout()); systemEnabled(enabled) {
		t.Fatal("layout without system modules reported one enabled")
	}
	if state := b.snapshot(1, enabledModules(b.currentLayout())); state.system.MemoryOK {
		t.Fatalf("hidden system module still read the client: %+v", state.system)
	}

	b.SetLayout(defaultLayout())
	if state := b.snapshot(1, enabledModules(b.currentLayout())); !state.system.MemoryOK {
		t.Fatalf("drawn system module did not read the client: %+v", state.system)
	}
}
