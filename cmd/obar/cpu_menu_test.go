package main

import (
	"fmt"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
)

func cpuTopHeading(t *testing.T, items []menu.Item) int {
	t.Helper()
	for i, item := range items {
		if item.Section && item.Label == "top processes" {
			return i
		}
	}
	t.Fatalf("no top processes section in %+v", items)
	return -1
}

func TestCPUHeader(t *testing.T) {
	header := cpuMenuHeader()
	if header.Title != "cpu" {
		t.Errorf("title = %q, want cpu", header.Title)
	}
	if header.Icon != '\U000F061A' {
		t.Errorf("icon = %U, want U+F061A", header.Icon)
	}
	if header.ActionID != "" {
		t.Errorf("read-only card has header action %q", header.ActionID)
	}
}

func TestCPUMenuUsageMeter(t *testing.T) {
	tests := []struct {
		name     string
		percent  int
		ok       bool
		trailing string
		warning  bool
		critical bool
	}{
		{name: "unavailable", percent: 0, ok: false, trailing: "--"},
		{name: "zero", percent: 0, ok: true, trailing: "0%"},
		{name: "below warning", percent: 74, ok: true, trailing: "74%"},
		{name: "warning edge", percent: 75, ok: true, trailing: "75%", warning: true},
		{name: "warning top", percent: 91, ok: true, trailing: "91%", warning: true},
		{name: "critical edge", percent: 92, ok: true, trailing: "92%", critical: true},
		{name: "critical", percent: 100, ok: true, trailing: "100%", critical: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items := cpuMenuItems(system.Snapshot{CPUPercent: test.percent, CPUOK: test.ok},
				[3]float64{}, false, 0, false, nil, false)
			hero := items[0]
			if !hero.Meter || !hero.Static || !hero.Box || !hero.BoxStart {
				t.Fatalf("hero flags = meter:%v static:%v box:%v start:%v",
					hero.Meter, hero.Static, hero.Box, hero.BoxStart)
			}
			if hero.Height != 34 || hero.Label != "usage" {
				t.Fatalf("hero = %+v, want 34 px usage row", hero)
			}
			if hero.Trailing != test.trailing {
				t.Errorf("trailing = %q, want %q", hero.Trailing, test.trailing)
			}
			if hero.Level != test.percent {
				t.Errorf("level = %d, want %d", hero.Level, test.percent)
			}
			if hero.DetailWarning != test.warning {
				t.Errorf("warning = %v, want %v", hero.DetailWarning, test.warning)
			}
			if hero.DetailCritical != test.critical {
				t.Errorf("critical = %v, want %v", hero.DetailCritical, test.critical)
			}
		})
	}
}

func TestCPUMenuLoadAndTemperatureLine(t *testing.T) {
	load := [3]float64{1.5, 0.75, 0.25}
	items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 20}, load, true, 55, true, nil, false)
	if len(items) < 2 {
		t.Fatalf("items = %+v, want a stat row", items)
	}
	stat := items[1]
	if !stat.Static || !stat.Box || !stat.BoxEnd || stat.Height != 22 {
		t.Fatalf("stat flags = %+v, want a 22 px closing box row", stat)
	}
	if stat.Label != "load 1.50 · 0.75 · 0.25" {
		t.Errorf("stat label = %q", stat.Label)
	}
	if stat.Trailing != "55°C" {
		t.Errorf("stat trailing = %q, want 55°C", stat.Trailing)
	}
	if stat.DetailWarning || stat.DetailCritical {
		t.Errorf("stat warning/critical = %v/%v, want both false at 55 C", stat.DetailWarning, stat.DetailCritical)
	}
	if items[0].BoxEnd {
		t.Error("the meter closed the hero box before its stat row")
	}
}

func TestCPUMenuTemperatureZones(t *testing.T) {
	load := [3]float64{0.1, 0.2, 0.3}
	tests := []struct {
		celsius  int
		warning  bool
		critical bool
	}{
		{celsius: 79},
		{celsius: 80, warning: true},
		{celsius: 91, warning: true},
		{celsius: 92, critical: true},
		{celsius: 100, critical: true},
	}
	for _, test := range tests {
		items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, load, true, test.celsius, true, nil, false)
		stat := items[1]
		if stat.DetailWarning != test.warning || stat.DetailCritical != test.critical {
			t.Errorf("%d C = warning:%v critical:%v, want %v/%v",
				test.celsius, stat.DetailWarning, stat.DetailCritical, test.warning, test.critical)
		}
	}
}

func TestCPUMenuMissingLoadOrTemperature(t *testing.T) {
	load := [3]float64{0.4, 0.3, 0.2}

	tempOnly := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, [3]float64{}, false, 44, true, nil, false)
	if len(tempOnly) < 2 || tempOnly[1].Label != "temperature" || tempOnly[1].Trailing != "44°C" {
		t.Fatalf("temperature-only stat = %+v", tempOnly)
	}

	loadOnly := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, load, true, 0, false, nil, false)
	if len(loadOnly) < 2 {
		t.Fatalf("items = %+v, want the load line without a temperature", loadOnly)
	}
	if got := loadOnly[1]; got.Trailing != "" || got.Label != "load 0.40 · 0.30 · 0.20" {
		t.Fatalf("load-only stat = %+v", got)
	}

	neither := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, [3]float64{}, false, 0, false, nil, false)
	if len(neither) != 3 {
		t.Fatalf("items = %+v, want hero, section and empty row", neither)
	}
	if !neither[0].BoxStart || !neither[0].BoxEnd {
		t.Fatalf("hero box not closed when no stat row: %+v", neither[0])
	}
}

func TestCPUMenuTopProcessRows(t *testing.T) {
	sampling := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, [3]float64{}, false, 0, false, nil, true)
	heading := cpuTopHeading(t, sampling)
	if got := sampling[heading+1]; !got.Static || !got.Disabled || got.Height != 22 || got.Label != "sampling..." {
		t.Fatalf("sampling row = %+v", got)
	}

	idle := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, [3]float64{}, false, 0, false, nil, false)
	heading = cpuTopHeading(t, idle)
	if got := idle[heading+1]; !got.Static || !got.Disabled || got.Height != 22 || got.Label != "idle" {
		t.Fatalf("idle row = %+v", got)
	}

	procs := []system.ProcCPU{
		{Name: "chromium", Percent: 34},
		{Name: "go", Percent: 12},
		{Name: "foo (bar)", Percent: 4},
		{Name: "extra", Percent: 1},
	}
	items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, [3]float64{}, false, 0, false, procs, false)
	heading = cpuTopHeading(t, items)
	rows := items[heading+1:]
	if len(rows) != 3 {
		t.Fatalf("process rows = %+v, want exactly three", rows)
	}
	for i, want := range procs[:3] {
		if !rows[i].Static || rows[i].Height != 22 {
			t.Errorf("row %d flags = %+v", i, rows[i])
		}
		if rows[i].Label != want.Name {
			t.Errorf("row %d label = %q, want %q", i, rows[i].Label, want.Name)
		}
		if rows[i].Trailing != fmt.Sprintf("%d%%", want.Percent) {
			t.Errorf("row %d trailing = %q, want %d%%", i, rows[i].Trailing, want.Percent)
		}
	}
}

func TestCPUMenuThemeCaps(t *testing.T) {
	if theme.CPUMenuWidth != 280 {
		t.Errorf("CPUMenuWidth = %d, want 280", theme.CPUMenuWidth)
	}
	if theme.CPUMenuMaxHeight != 360 {
		t.Errorf("CPUMenuMaxHeight = %d, want 360", theme.CPUMenuMaxHeight)
	}
	if theme.CPUMenuMaxHeight < theme.CPUMenuWidth {
		t.Error("the CPU card cap is narrower than its width")
	}
}
