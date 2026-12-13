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
		if item.Heading && item.Label == "top processes" {
			return i
		}
	}
	t.Fatalf("no top processes heading in %+v", items)
	return -1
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
				nil, [3]float64{}, false, 0, false, nil, false)
			if first := items[0]; !first.Spacer || first.Height != 6 {
				t.Fatalf("first row = %+v, want a 6 px top spacer", first)
			}
			hero := items[1]
			if !hero.Meter || !hero.Static {
				t.Fatalf("hero flags = meter:%v static:%v", hero.Meter, hero.Static)
			}
			if hero.Box || hero.BoxStart || hero.BoxEnd {
				t.Fatalf("meter still carries a bordered box: %+v", hero)
			}
			if hero.Height != 34 || hero.Label != string(cpuMenuIcon)+"  cpu" {
				t.Fatalf("hero = %+v, want a 34 px icon cpu row", hero)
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
	items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 20}, nil, load, true, 55, true, nil, false)
	if len(items) < 3 {
		t.Fatalf("items = %+v, want a stat row", items)
	}
	stat := items[2]
	if !stat.Static || stat.Height != 22 {
		t.Fatalf("stat flags = %+v, want a 22 px static row", stat)
	}
	if stat.Box || stat.BoxStart || stat.BoxEnd {
		t.Fatalf("stat row still carries a bordered box: %+v", stat)
	}
	if stat.Label != "1.50  0.75  0.25" {
		t.Errorf("stat label = %q", stat.Label)
	}
	if stat.Trailing != "55°C" {
		t.Errorf("stat trailing = %q, want 55°C", stat.Trailing)
	}
	if stat.DetailWarning || stat.DetailCritical {
		t.Errorf("stat warning/critical = %v/%v, want both false at 55 C", stat.DetailWarning, stat.DetailCritical)
	}
	if separator := items[3]; !separator.Separator || separator.Height != 9 {
		t.Fatalf("row after stat = %+v, want a 9 px separator", separator)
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
		items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, load, true, test.celsius, true, nil, false)
		stat := items[2]
		if stat.DetailWarning != test.warning || stat.DetailCritical != test.critical {
			t.Errorf("%d C = warning:%v critical:%v, want %v/%v",
				test.celsius, stat.DetailWarning, stat.DetailCritical, test.warning, test.critical)
		}
	}
}

func TestCPUMenuMissingLoadOrTemperature(t *testing.T) {
	load := [3]float64{0.4, 0.3, 0.2}

	tempOnly := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, [3]float64{}, false, 44, true, nil, false)
	if len(tempOnly) < 3 || tempOnly[2].Label != "temperature" || tempOnly[2].Trailing != "44°C" {
		t.Fatalf("temperature-only stat = %+v", tempOnly)
	}

	loadOnly := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, load, true, 0, false, nil, false)
	if len(loadOnly) < 3 {
		t.Fatalf("items = %+v, want the load line without a temperature", loadOnly)
	}
	if got := loadOnly[2]; got.Trailing != "" || got.Label != "0.40  0.30  0.20" {
		t.Fatalf("load-only stat = %+v", got)
	}

	neither := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, [3]float64{}, false, 0, false, nil, false)
	if len(neither) != 6 {
		t.Fatalf("items = %+v, want spacer, meter, separator, heading, empty row, spacer", neither)
	}
	if !neither[2].Separator {
		t.Fatalf("row after the meter = %+v, want the separator when no stat row exists", neither[2])
	}
}

func TestFormatCPULoad(t *testing.T) {
	tests := []struct {
		name string
		load [3]float64
		want string
	}{
		{name: "normal", load: [3]float64{0.47, 0.56, 0.55}, want: "0.47  0.56  0.55"},
		{name: "idle", load: [3]float64{0, 0, 0}, want: "0.00  0.00  0.00"},
		{name: "large first", load: [3]float64{102.4, 98.12, 84.03}, want: "102.4  98.1  84.0"},
		{name: "large last", load: [3]float64{12.5, 98.1, 100.2}, want: "12.5  98.1  100.2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatCPULoad(test.load); got != test.want {
				t.Fatalf("formatCPULoad(%v) = %q, want %q", test.load, got, test.want)
			}
		})
	}
}

func TestCPUMenuTopProcessRows(t *testing.T) {
	sampling := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, [3]float64{}, false, 0, false, nil, true)
	heading := cpuTopHeading(t, sampling)
	if got := sampling[heading+1]; !got.Static || !got.Disabled || got.Height != 24 || got.Label != "sampling..." {
		t.Fatalf("sampling row = %+v", got)
	}
	if bottom := sampling[len(sampling)-1]; !bottom.Spacer || bottom.Height != 6 {
		t.Fatalf("bottom row = %+v, want a 6 px spacer", bottom)
	}

	idle := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, [3]float64{}, false, 0, false, nil, false)
	heading = cpuTopHeading(t, idle)
	if got := idle[heading+1]; !got.Static || !got.Disabled || got.Height != 24 || got.Label != "idle" {
		t.Fatalf("idle row = %+v", got)
	}

	procs := []system.ProcCPU{
		{Name: "chromium", Percent: 34},
		{Name: "go", Percent: 12},
		{Name: "foo (bar)", Percent: 4},
		{Name: "extra", Percent: 2},
		{Name: "fifth", Percent: 1},
		{Name: "overflow", Percent: 1},
	}
	items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 10}, nil, [3]float64{}, false, 0, false, procs, false)
	heading = cpuTopHeading(t, items)
	if got := items[heading-1]; !got.Separator || got.Height != 9 {
		t.Fatalf("row before heading = %+v, want a 9 px separator", got)
	}
	rows := items[heading+1 : len(items)-1]
	if len(rows) != 5 {
		t.Fatalf("process rows = %+v, want exactly five", rows)
	}
	for i, want := range procs[:5] {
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
	if bottom := items[len(items)-1]; !bottom.Spacer || bottom.Height != 6 {
		t.Fatalf("bottom row = %+v, want a 6 px spacer", bottom)
	}
}

func TestCPUMenuThemeCaps(t *testing.T) {
	if theme.CPUMenuWidth != 280 {
		t.Errorf("CPUMenuWidth = %d, want 280", theme.CPUMenuWidth)
	}
	if theme.CPUMenuMaxHeight != 400 {
		t.Errorf("CPUMenuMaxHeight = %d, want 400", theme.CPUMenuMaxHeight)
	}
	if theme.CPUMenuMaxHeight < theme.CPUMenuWidth {
		t.Error("the CPU card cap is narrower than its width")
	}
}

func TestCPUMenuCoreStripOnlyForMultiCore(t *testing.T) {
	cores := []int{0, 50, 80, 100}
	items := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 57}, cores,
		[3]float64{}, false, 0, false, nil, false)
	if len(items) < 3 {
		t.Fatalf("items = %+v, want the core strip after the meter", items)
	}
	strip := items[2]
	if strip.ID != cpuMenuCoresID || !strip.Static || strip.Height != 24 {
		t.Fatalf("core strip = %+v, want a 24 px static row", strip)
	}
	if len(strip.CoreBars) != len(cores) {
		t.Fatalf("core strip bars = %v, want %v", strip.CoreBars, cores)
	}
	for i := range cores {
		if strip.CoreBars[i] != cores[i] {
			t.Errorf("core %d bar = %d, want %d", i, strip.CoreBars[i], cores[i])
		}
	}

	single := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 57}, []int{57},
		[3]float64{}, false, 0, false, nil, false)
	for _, item := range single {
		if item.ID == cpuMenuCoresID {
			t.Fatal("a single-core VM drew a redundant core strip")
		}
	}
	none := cpuMenuItems(system.Snapshot{CPUOK: true, CPUPercent: 57}, nil,
		[3]float64{}, false, 0, false, nil, false)
	for _, item := range none {
		if item.ID == cpuMenuCoresID {
			t.Fatal("an unknown core count drew a core strip")
		}
	}
}
