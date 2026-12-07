package main

import (
	"image/color"
	"math"
	"testing"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/theme"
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

func assertNoDiskBoxes(t *testing.T, items []menu.Item) {
	t.Helper()
	for _, item := range items {
		if item.Box || item.BoxStart || item.BoxEnd {
			t.Fatalf("row %+v still draws box chrome", item)
		}
	}
}

func assertNoDiskMeters(t *testing.T, items []menu.Item) {
	t.Helper()
	for _, item := range items {
		if item.Meter {
			t.Fatalf("row %+v still draws a meter", item)
		}
	}
}

func diskMeterRow(t *testing.T, items []menu.Item) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.Meter {
			return item
		}
	}
	t.Fatalf("no meter row in %+v", items)
	return menu.Item{}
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
	assertNoDiskBoxes(t, items)

	root := diskMeterRow(t, items)
	if !root.Static || root.Height != diskStatusHeight {
		t.Fatalf("root row = %+v, want a %d px static hero meter", root, diskStatusHeight)
	}
	if root.Label != string(diskMenuIcon)+"  279G / 459G" {
		t.Errorf("root label = %q, want the disk glyph and used / total", root.Label)
	}
	if root.Detail != "176G free" {
		t.Errorf("root detail = %q, want the free space", root.Detail)
	}
	if root.Trailing != "60%" || root.Level != 60 {
		t.Errorf("root percent = trailing %q level %d, want 60", root.Trailing, root.Level)
	}
	if root.DetailWarning || root.DetailCritical {
		t.Errorf("root flags = warning %v critical %v, want clean", root.DetailWarning, root.DetailCritical)
	}
	if len(root.MeterSegments) != 1 || root.MeterSegments[0].Color != theme.DiskOtherFill {
		t.Fatalf("root segments = %+v, want one neutral other-used slice", root.MeterSegments)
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
		{"warning", system.DiskMount{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 88 << 30, AvailBytes: 12 << 30, Percent: 88, Warning: true}, string(diskMenuIcon) + "  88G / 100G", true, false},
		{"critical", system.DiskMount{Mount: "/", TotalBytes: 100 << 30, UsedBytes: 95 << 30, AvailBytes: 5 << 30, Percent: 95, Critical: true}, string(diskMenuIcon) + "  95G / 100G", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, items := diskMenuItems([]system.DiskMount{test.mount}, nil, false)
			row := diskRowByLabel(t, items, test.label)
			if row.DetailWarning != test.warning || row.DetailCritical != test.critical {
				t.Fatalf("flags = warning %v critical %v, want warning %v critical %v",
					row.DetailWarning, row.DetailCritical, test.warning, test.critical)
			}
			if row.Level != test.mount.Percent {
				t.Fatalf("level = %d, want %d", row.Level, test.mount.Percent)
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
	assertNoDiskBoxes(t, items)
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
	// Only folders at or above one percent of the whole disk get a meter
	// colour; the rest keep the same text edge through the empty slot.
	for name, colour := range map[string]color.RGBA{
		"Downloads": theme.DiskSegmentColors[0],
		"Desktop":   theme.DiskSegmentColors[1],
		"Music":     theme.DiskSegmentColors[2],
	} {
		if got := diskRowByLabel(t, items, name).LeadingDot; got != colour {
			t.Errorf("%s dot = %#v, want %#v", name, got, colour)
		}
	}
	for _, name := range []string{"Pictures", "Videos"} {
		row := diskRowByLabel(t, items, name)
		if row.LeadingDot.A != 0 || !row.LeadingDotSlot {
			t.Errorf("%s row = %+v, want an empty aligned dot slot", name, row)
		}
	}
}

func TestDiskStoragePlanSharesAndOtherUsed(t *testing.T) {
	root := diskTestRoot()
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 63 << 30},
		{Name: "Desktop", Bytes: 29 << 30},
		{Name: "Games", Bytes: 13 << 30},
		{Name: "Music", Bytes: 2 << 30},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 4 {
		t.Fatalf("segments = %+v, want three folder slices and one other-used slice", plan.segments)
	}
	for index, name := range []string{"Downloads", "Desktop", "Games"} {
		if plan.colors[name] != theme.DiskSegmentColors[index] {
			t.Errorf("%s colour = %#v, want %#v", name, plan.colors[name], theme.DiskSegmentColors[index])
		}
		if plan.segments[index].Color != theme.DiskSegmentColors[index] {
			t.Errorf("segment %d = %#v, want the matching folder colour", index, plan.segments[index])
		}
	}
	if _, ok := plan.colors["Music"]; ok {
		t.Error("Music is below one percent of the disk yet received a colour")
	}
	other := plan.segments[len(plan.segments)-1]
	if other.Color != theme.DiskOtherFill {
		t.Fatalf("last segment = %#v, want the neutral other-used fill", other)
	}
	wantOther := float64(root.UsedBytes-(63+29+13)<<30) / float64(root.TotalBytes) * 100
	if math.Abs(other.Percent-wantOther) > 1e-9 {
		t.Errorf("other share = %f, want %f", other.Percent, wantOther)
	}
}

func TestDiskStoragePlanClampsFolderSumToUsed(t *testing.T) {
	root := diskTestRoot()
	// btrfs reflinks and snapshots can make the scanned folder blocks sum
	// above the mount's own used figure; the meter must scale them down instead
	// of drawing more than the disk holds.
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 300 << 30},
		{Name: "Desktop", Bytes: 200 << 30},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 2 {
		t.Fatalf("segments = %+v, want only the two folder slices", plan.segments)
	}
	sum := 0.0
	for _, segment := range plan.segments {
		sum += segment.Percent
	}
	usedShare := float64(root.UsedBytes) / float64(root.TotalBytes) * 100
	if sum > usedShare+1e-9 {
		t.Fatalf("folder share = %f, want it clamped to the %f used share", sum, usedShare)
	}
	if ratio := plan.segments[0].Percent / plan.segments[1].Percent; math.Abs(ratio-1.5) > 1e-9 {
		t.Fatalf("clamped proportions = %f, want the original 3:2 ratio", ratio)
	}
}

func TestDiskStoragePlanCutoffAfterNormalization(t *testing.T) {
	root := system.DiskMount{
		Mount:      "/",
		TotalBytes: 100 << 30,
		UsedBytes:  10 << 30,
		Percent:    10,
	}
	// Reflinked snapshots report 100 GiB of folder blocks on a 10 GiB-used
	// disk. Normalized against used, the folders are 9.9% and 0.1% of the
	// whole disk: only the first clears the one-percent cutoff.
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 99 << 30},
		{Name: "Games", Bytes: 1 << 30},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 2 {
		t.Fatalf("segments = %+v, want Downloads plus other-used", plan.segments)
	}
	if got := plan.segments[0].Percent; math.Abs(got-9.9) > 1e-9 {
		t.Fatalf("Downloads share = %f, want 9.9%% after normalization", got)
	}
	if _, ok := plan.colors["Games"]; ok {
		t.Errorf("Games = %f%% after normalization yet still received a colour", plan.segments[1].Percent)
	}
	other := plan.segments[1]
	if other.Color != theme.DiskOtherFill || math.Abs(other.Percent-0.1) > 1e-9 {
		t.Fatalf("other-used slice = %+v, want the dropped 0.1%% share", other)
	}
}

func TestDiskMenuExcludesOtherFilesystemFoldersFromMeter(t *testing.T) {
	root := diskTestRoot()
	root.FSID = [2]int32{1, 2}
	root.HasFSID = true
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 63 << 30, FSID: [2]int32{1, 2}, HasFSID: true},
		{Name: "Games", Bytes: 50 << 30, FSID: [2]int32{7, 8}, HasFSID: true},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 2 {
		t.Fatalf("segments = %+v, want Downloads plus other-used only", plan.segments)
	}
	if plan.colors["Downloads"] != theme.DiskSegmentColors[0] {
		t.Errorf("Downloads dot = %#v, want the first segment colour", plan.colors["Downloads"])
	}
	if _, ok := plan.colors["Games"]; ok {
		t.Error("Games is on a separate filesystem yet contributed to the root meter")
	}

	_, items := diskMenuItems([]system.DiskMount{root}, folders, false)
	games := diskRowByLabel(t, items, "Games")
	if games.Trailing != "50G" || games.LeadingDot.A != 0 || !games.LeadingDotSlot {
		t.Fatalf("Games row = %+v, want a listed row with an aligned empty slot", games)
	}
	if downloads := diskRowByLabel(t, items, "Downloads"); downloads.LeadingDot != theme.DiskSegmentColors[0] {
		t.Fatalf("Downloads row = %+v, want the root-pool segment colour", downloads)
	}
}

func TestDiskStoragePlanEmptyWithoutStorage(t *testing.T) {
	folders := []system.DiskFolder{{Name: "Downloads", Bytes: 1 << 30}}
	if plan := diskStoragePlan(folders, system.DiskMount{}); len(plan.segments) != 0 || len(plan.colors) != 0 {
		t.Fatalf("plan = %+v, want no slices without used or total bytes", plan)
	}
}

func TestDiskMenuScanningState(t *testing.T) {
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, true)
	assertNoDiskBoxes(t, items)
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
	assertNoDiskBoxes(t, items)
	assertNoDiskMeters(t, items)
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
	assertNoDiskBoxes(t, items)
	assertNoDiskMeters(t, items)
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
