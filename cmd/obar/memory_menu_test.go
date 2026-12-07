package main

import (
	"fmt"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
)

const (
	testMiB = uint64(1024 * 1024)
	testGiB = uint64(1024 * 1024 * 1024)
)

func memoryTestItem(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("item %q not found in %d rows", id, len(items))
	return menu.Item{}
}

func memoryTestProcessRowID(index int) string {
	return fmt.Sprintf(memoryMenuProcessRowID, index)
}

func memoryTestAssertBorderless(t *testing.T, items []menu.Item) {
	t.Helper()
	for _, item := range items {
		if item.Box || item.BoxStart || item.BoxEnd {
			t.Errorf("row %q is boxed, want a borderless stack", item.ID)
		}
	}
}

func memoryTestHasItem(items []menu.Item, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func TestMemoryMenuUnavailable(t *testing.T) {
	header, items := memoryMenuItems(system.MemoryDetail{}, false)
	if header != (menu.Header{}) {
		t.Fatalf("header = %+v, want no title bar", header)
	}
	hero := memoryTestItem(t, items, memoryMenuHeroID)
	wantLabel := string(memoryMenuIcon) + "  memory unavailable"
	if hero.Label != wantLabel || hero.Trailing != "--" {
		t.Errorf("hero label = %q trailing = %q", hero.Label, hero.Trailing)
	}
	if hero.Level != 0 || hero.DetailWarning || hero.DetailCritical {
		t.Errorf("hero level/flags = %d/%v/%v, want 0/false/false", hero.Level, hero.DetailWarning, hero.DetailCritical)
	}
	if !hero.Meter || !hero.Static || hero.Height != 34 {
		t.Errorf("hero = %+v, want a 34 px static meter", hero)
	}
	if memoryTestHasItem(items, memoryMenuSwapID) {
		t.Error("an unavailable reading drew a swap row")
	}
	if memoryTestHasItem(items, memoryMenuProcessesID) {
		t.Error("an unavailable reading drew the process section")
	}
}

func TestMemoryMenuHeroCapacityAndZones(t *testing.T) {
	base := system.MemoryDetail{
		TotalBytes: 8 * testGiB,
		UsedBytes:  5 * testGiB,
		Percent:    62,
	}
	_, items := memoryMenuItems(base, true)
	hero := memoryTestItem(t, items, memoryMenuHeroID)
	wantLabel := string(memoryMenuIcon) + "  5.0 / 8.0 GiB"
	if hero.Label != wantLabel {
		t.Errorf("hero label = %q, want %q", hero.Label, wantLabel)
	}
	if hero.Trailing != "62%" || hero.Level != 62 {
		t.Errorf("hero trailing/level = %q/%d, want 62%%/62", hero.Trailing, hero.Level)
	}
	if hero.DetailWarning || hero.DetailCritical {
		t.Errorf("62%% flagged warning=%v critical=%v", hero.DetailWarning, hero.DetailCritical)
	}

	for _, tc := range []struct {
		percent  int
		warning  bool
		critical bool
	}{
		{percent: 79},
		{percent: 80, warning: true},
		{percent: 91, warning: true},
		{percent: 92, critical: true},
		{percent: 100, critical: true},
	} {
		detail := base
		detail.Percent = tc.percent
		_, rows := memoryMenuItems(detail, true)
		meter := memoryTestItem(t, rows, memoryMenuHeroID)
		if meter.DetailWarning != tc.warning || meter.DetailCritical != tc.critical {
			t.Errorf("%d%% warning=%v critical=%v, want %v/%v",
				tc.percent, meter.DetailWarning, meter.DetailCritical, tc.warning, tc.critical)
		}
		if meter.Level != tc.percent {
			t.Errorf("%d%% level = %d", tc.percent, meter.Level)
		}
	}
}

func TestMemoryMenuSwapOnlyWhileUsed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		detail   system.MemoryDetail
		swap     bool
		warning  bool
		critical bool
	}{
		{name: "no swap device", detail: system.MemoryDetail{}},
		{name: "swap configured but unused", detail: system.MemoryDetail{SwapTotalBytes: 2 * testGiB}, swap: true},
		{name: "swap used without a total", detail: system.MemoryDetail{SwapUsedBytes: testGiB}},
		{
			name:   "swap in use",
			detail: system.MemoryDetail{SwapTotalBytes: 2 * testGiB, SwapUsedBytes: 3 * testGiB / 2, SwapPercent: 40},
			swap:   true,
		},
		{
			name:    "swap warning",
			detail:  system.MemoryDetail{SwapTotalBytes: 2 * testGiB, SwapUsedBytes: testGiB, SwapPercent: 60},
			swap:    true,
			warning: true,
		},
		{
			name:     "swap critical",
			detail:   system.MemoryDetail{SwapTotalBytes: 2 * testGiB, SwapUsedBytes: 2 * testGiB, SwapPercent: 85},
			swap:     true,
			critical: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, items := memoryMenuItems(tc.detail, true)
			if memoryTestHasItem(items, memoryMenuSwapID) != tc.swap {
				t.Fatalf("swap row present = %v, want %v", !tc.swap, tc.swap)
			}
			if !tc.swap {
				return
			}
			row := memoryTestItem(t, items, memoryMenuSwapID)
			if row.Height != 34 || !row.Static || !row.Meter {
				t.Errorf("swap row = %+v, want a 34 px static meter", row)
			}
			if row.Level != tc.detail.SwapPercent {
				t.Errorf("swap level = %d, want %d", row.Level, tc.detail.SwapPercent)
			}
			if row.DetailWarning != tc.warning || row.DetailCritical != tc.critical {
				t.Errorf("swap flags = %v/%v, want %v/%v", row.DetailWarning, row.DetailCritical, tc.warning, tc.critical)
			}
		})
	}
}

func TestMemoryMenuSwapValues(t *testing.T) {
	_, items := memoryMenuItems(system.MemoryDetail{
		SwapTotalBytes: 2 * testGiB,
		SwapUsedBytes:  3 * testGiB / 2,
		SwapPercent:    75,
	}, true)
	row := memoryTestItem(t, items, memoryMenuSwapID)
	if row.Label != "swap  1.5 / 2.0 GiB" {
		t.Errorf("swap label = %q", row.Label)
	}
	if row.Trailing != "75%" || row.Level != 75 {
		t.Errorf("swap trailing/level = %q/%d", row.Trailing, row.Level)
	}
}

func TestFormatPairBytes(t *testing.T) {
	for _, tc := range []struct {
		used, total uint64
		want        string
	}{
		{used: 8 * testGiB, total: 15 * testGiB, want: "8.0 / 15.0 GiB"},
		{used: 420 * testMiB, total: 16 * testGiB, want: "420 MiB / 16.0 GiB"},
		{used: 3 * testGiB / 2, total: 2 * testGiB, want: "1.5 / 2.0 GiB"},
		{used: 512 * testMiB, total: 900 * testMiB, want: "512 MiB / 900 MiB"},
	} {
		if got := formatPairBytes(tc.used, tc.total); got != tc.want {
			t.Errorf("formatPairBytes(%d, %d) = %q, want %q", tc.used, tc.total, got, tc.want)
		}
	}
}

func TestMemoryMenuTopProcesses(t *testing.T) {
	detail := system.MemoryDetail{Top: []system.ProcMem{
		{Name: "browser", Bytes: 4*testGiB + testGiB/10},
		{Name: "editor", Bytes: 420 * testMiB},
		{Name: "obar", Bytes: 12 * testMiB},
		{Name: "terminal", Bytes: 9 * testMiB},
		{Name: "fifth", Bytes: 6 * testMiB},
		{Name: "overflow", Bytes: testMiB},
	}}
	_, items := memoryMenuItems(detail, true)
	memoryTestAssertBorderless(t, items)
	separator := memoryTestItem(t, items, memoryMenuSeparatorID)
	if !separator.Separator || separator.Height != 9 {
		t.Errorf("separator = %+v, want a 9 px hairline", separator)
	}
	heading := memoryTestItem(t, items, memoryMenuProcessesID)
	if heading.Label != "top processes" || !heading.Heading || heading.Section || !heading.Static || heading.Height != 20 {
		t.Errorf("heading = %+v", heading)
	}
	for index, want := range []struct {
		name     string
		trailing string
	}{
		{name: "browser", trailing: "4.1 GiB"},
		{name: "editor", trailing: "420 MiB"},
		{name: "obar", trailing: "12 MiB"},
		{name: "terminal", trailing: "9 MiB"},
		{name: "fifth", trailing: "6 MiB"},
	} {
		row := memoryTestItem(t, items, memoryTestProcessRowID(index))
		if row.Label != want.name || row.Trailing != want.trailing {
			t.Errorf("row %d = %+v, want %q %q", index, row, want.name, want.trailing)
		}
		if row.Height != 22 || !row.Static {
			t.Errorf("row %d = %+v, want a 22 px static line", index, row)
		}
	}
	if memoryTestHasItem(items, memoryTestProcessRowID(5)) {
		t.Error("a sixth process row was drawn")
	}
	if items[len(items)-1].ID != memoryMenuBottomGapID {
		t.Errorf("last row = %q, want the bottom spacer", items[len(items)-1].ID)
	}
}

func TestFormatMemBytes(t *testing.T) {
	for _, tc := range []struct {
		bytes uint64
		want  string
	}{
		{bytes: 0, want: "0 MiB"},
		{bytes: testMiB, want: "1 MiB"},
		{bytes: 1023 * testMiB, want: "1023 MiB"},
		{bytes: testGiB, want: "1.0 GiB"},
		{bytes: 4*testGiB + testGiB/10, want: "4.1 GiB"},
	} {
		if got := formatMemBytes(tc.bytes); got != tc.want {
			t.Errorf("formatMemBytes(%d) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}
