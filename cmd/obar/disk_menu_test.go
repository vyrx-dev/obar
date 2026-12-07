package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
)

func diskTestRoot() system.DiskMount {
	return system.DiskMount{
		Mount:      "/",
		TotalBytes: 459 << 30,
		UsedBytes:  279 << 30,
		AvailBytes: 176 << 30,
		Percent:    60,
	}
}

func diskRowByLabel(t *testing.T, items []menu.Item, label string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Label == label {
			return item
		}
	}
	t.Fatalf("no row labelled %q in %+v", label, items)
	return menu.Item{}
}

func assertNoDiskBoxesOrMeters(t *testing.T, items []menu.Item) {
	t.Helper()
	for _, item := range items {
		if item.Box || item.BoxStart || item.BoxEnd {
			t.Fatalf("row %+v still draws box chrome", item)
		}
		if item.Meter {
			t.Fatalf("row %+v still draws a meter", item)
		}
	}
}

func TestDiskMenuRootSummaryIsCalmAndUnboxed(t *testing.T) {
	mounts := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 900 << 20, Percent: 4},
	}
	header, items := diskMenuItems(mounts, nil, false)
	if header.Title != "" || header.Icon != 0 {
		t.Fatalf("header = %+v, want the calm empty battery-style header", header)
	}
	assertNoDiskBoxesOrMeters(t, items)

	root := diskRowByLabel(t, items, "279G / 459G")
	if !root.Static || !root.TightIcon || root.Height != 42 {
		t.Fatalf("root row = %+v, want a 42 px static tight-icon summary", root)
	}
	if root.Icon != diskMenuIcon {
		t.Errorf("root icon = %q, want the disk glyph", root.Icon)
	}
	if root.Detail != "176G free" {
		t.Errorf("root detail = %q, want the free space", root.Detail)
	}
	if root.Trailing != "60%" {
		t.Errorf("root trailing = %q, want 60%%", root.Trailing)
	}
	if root.DetailWarning || root.DetailCritical {
		t.Errorf("root flags = warning %v critical %v, want clean", root.DetailWarning, root.DetailCritical)
	}
}

func TestDiskMenuRootWarningsTintTheSummary(t *testing.T) {
	for _, test := range []struct {
		name     string
		mount    system.DiskMount
		label    string
		warning  bool
		critical bool
	}{
		{"warning", system.DiskMount{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 88 << 30, AvailBytes: 12 << 30, Percent: 88, Warning: true}, "88G / 100G", true, false},
		{"critical", system.DiskMount{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 95 << 30, AvailBytes: 5 << 30, Percent: 95, Critical: true}, "95G / 100G", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, items := diskMenuItems([]system.DiskMount{test.mount}, nil, false)
			row := diskRowByLabel(t, items, test.label)
			if row.DetailWarning != test.warning || row.DetailCritical != test.critical {
				t.Fatalf("flags = warning %v critical %v, want warning %v critical %v",
					row.DetailWarning, row.DetailCritical, test.warning, test.critical)
			}
		})
	}
}

func TestDiskMenuShowsBootOnlyWhenLow(t *testing.T) {
	healthy := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 900 << 20, Percent: 4},
	}
	_, items := diskMenuItems(healthy, nil, false)
	if hasDiskLabel(items, "/boot low") {
		t.Fatalf("healthy /boot still has a warning row: %+v", items)
	}

	warning := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 120 << 20, Percent: 70, Warning: true},
	}
	_, items = diskMenuItems(warning, nil, false)
	row := diskRowByLabel(t, items, "/boot low")
	if row.Trailing != "120M free" || !row.DetailWarning || row.DetailCritical {
		t.Fatalf("warning row = %+v, want an amber 120M free line", row)
	}

	critical := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 60 << 20, Percent: 90, Critical: true},
	}
	_, items = diskMenuItems(critical, nil, false)
	row = diskRowByLabel(t, items, "/boot low")
	if row.Trailing != "60M free" || !row.DetailCritical {
		t.Fatalf("critical row = %+v, want a red 60M free line", row)
	}
}

func hasDiskLabel(items []menu.Item, label string) bool {
	for _, item := range items {
		if item.Label == label {
			return true
		}
	}
	return false
}

func TestDiskMenuFolderRows(t *testing.T) {
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 63 << 30},
		{Name: "Desktop", Bytes: 29 << 30},
		{Name: "Music", Bytes: 13 << 30},
		{Name: "Pictures", Bytes: 2 << 30},
		{Name: "Videos", Bytes: 617 << 20},
	}
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, folders, false)
	assertNoDiskBoxesOrMeters(t, items)
	if !hasDiskLabel(items, "folders") {
		t.Fatalf("missing folders heading: %+v", items)
	}
	want := []string{"Downloads", "Desktop", "Music", "Pictures", "Videos"}
	last := -1
	for _, name := range want {
		index := -1
		for i, item := range items {
			if item.Label == name {
				index = i
				break
			}
		}
		if index < 0 {
			t.Fatalf("missing folder row %q in %+v", name, items)
		}
		if index <= last {
			t.Fatalf("folder %q is not below the previous row: %+v", name, items)
		}
		last = index
	}
	downloads := diskRowByLabel(t, items, "Downloads")
	if downloads.Trailing != "63G" || downloads.Height != diskRowHeight || !downloads.Static {
		t.Fatalf("Downloads row = %+v, want a clean 63G line", downloads)
	}
}

func TestDiskMenuScanningState(t *testing.T) {
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, true)
	assertNoDiskBoxesOrMeters(t, items)
	if !hasDiskLabel(items, "folders") {
		t.Fatalf("missing folders heading: %+v", items)
	}
	row := diskRowByLabel(t, items, "scanning…")
	if !row.Static || !row.Disabled || row.Height != diskRowHeight {
		t.Fatalf("scanning row = %+v, want a quiet 24 px line", row)
	}
}

func TestDiskMenuHidesFolderSectionWhenEmpty(t *testing.T) {
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, false)
	if hasDiskLabel(items, "folders") || hasDiskLabel(items, "scanning…") {
		t.Fatalf("empty loaded folders still draw a section: %+v", items)
	}
}

func TestDiskMenuEmptyState(t *testing.T) {
	header, items := diskMenuItems(nil, nil, true)
	if header.Title != "" || header.Icon != 0 {
		t.Fatalf("header = %+v, want no title bar", header)
	}
	row := diskRowByLabel(t, items, "no storage mounts")
	if !row.Static || !row.Disabled || row.Height != 28 {
		t.Fatalf("empty row = %+v, want a quiet 28 px status line", row)
	}
	assertNoDiskBoxesOrMeters(t, items)
}

func TestDiskMenuLoadingState(t *testing.T) {
	header, items := diskMenuLoadingItems()
	if header.Title != "" || header.Icon != 0 {
		t.Fatalf("header = %+v, want no title bar", header)
	}
	row := diskRowByLabel(t, items, "reading disks…")
	if !row.Static || !row.Disabled || row.Height != 28 {
		t.Fatalf("loading row = %+v, want a quiet 28 px status line", row)
	}
	assertNoDiskBoxesOrMeters(t, items)
}

func TestFormatDiskBytes(t *testing.T) {
	tests := map[uint64]string{
		0:         "0B",
		512:       "512B",
		1 << 10:   "1K",
		1536:      "1.5K",
		1 << 20:   "1M",
		20 << 30:  "20G",
		100 << 30: "100G",
		465 << 30: "465G",
		3 << 39:   "1.5T",
		2 << 40:   "2T",
	}
	for bytes, want := range tests {
		if got := formatDiskBytes(bytes); got != want {
			t.Errorf("formatDiskBytes(%d) = %q, want %q", bytes, got, want)
		}
	}
}
