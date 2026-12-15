package main

import (
	"fmt"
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
	header, items := diskMenuItems(mounts, nil, nil, false)
	if header.Title != "" || header.Icon != 0 {
		t.Fatalf("header = %+v, want the calm empty battery-style header", header)
	}
	assertNoDiskBoxes(t, items)

	root := diskMeterRow(t, items)
	if !root.Static || root.Height != diskStatusHeight {
		t.Fatalf("root row = %+v, want a %d px static hero meter", root, diskStatusHeight)
	}
	if diskStatusHeight != 34 {
		t.Errorf("diskStatusHeight = %d, want the compact 34 px single-line meter", diskStatusHeight)
	}
	if root.Label != string(diskMenuIcon)+"  279G / 459G" {
		t.Errorf("root label = %q, want the disk glyph and used / total", root.Label)
	}
	// The bar module above the card already shows the percentage, so the hero
	// row drops both its redundant percent and its second detail line.
	if root.Detail != "" {
		t.Errorf("root detail = %q, want no second line", root.Detail)
	}
	if root.Trailing != "176G available" || root.Level != 60 {
		t.Errorf("root available = trailing %q level %d, want 176G available at level 60", root.Trailing, root.Level)
	}
	// available (statfs Bavail) is writable space, not total - used: the 4G
	// difference is filesystem overhead/reserved blocks, not rounding.
	fixture := diskTestRoot()
	if fixture.UsedBytes+fixture.AvailBytes == fixture.TotalBytes {
		t.Fatal("root fixture must keep used and available intentionally below total")
	}
	if got := fixture.UsedBytes + fixture.AvailBytes; got != 455<<30 {
		t.Errorf("root used + available = %d, want 455 GiB below the 459 GiB total", got)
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
			_, items := diskMenuItems([]system.DiskMount{test.mount}, nil, nil, false)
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
	_, items := diskMenuItems(healthy, nil, nil, false)
	if hasDiskLabel(items, "/boot low") {
		t.Fatalf("healthy /boot still has a warning row: %+v", items)
	}

	warning := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 120 << 20, Percent: 70, Warning: true},
	}
	_, items = diskMenuItems(warning, nil, nil, false)
	row := diskRowByLabel(t, items, "/boot low")
	if row.Trailing != "120M available" || !row.DetailWarning || row.DetailCritical {
		t.Fatalf("warning row = %+v, want an amber 120M available line", row)
	}

	critical := []system.DiskMount{
		diskTestRoot(),
		{Mount: "/boot", AvailBytes: 60 << 20, Percent: 90, Critical: true},
	}
	_, items = diskMenuItems(critical, nil, nil, false)
	row = diskRowByLabel(t, items, "/boot low")
	if row.Trailing != "60M available" || !row.DetailCritical {
		t.Fatalf("critical row = %+v, want a red 60M available line", row)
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
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, folders, false)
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
	// Every root-pool folder gets its own categorical colour, even a folder
	// below one percent of the whole disk, so its row dot always matches a
	// meter slice.
	for index, name := range want {
		if got := diskRowByLabel(t, items, name).LeadingDot; got != theme.DiskSegmentColors[index] {
			t.Errorf("%s dot = %#v, want %#v", name, got, theme.DiskSegmentColors[index])
		}
		if row := diskRowByLabel(t, items, name); row.LeadingDotSlot {
			t.Errorf("%s row = %+v, want its own dot, not an empty slot", name, row)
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
	if len(plan.segments) != 5 {
		t.Fatalf("segments = %+v, want four folder slices and one other-used slice", plan.segments)
	}
	for index, name := range []string{"Downloads", "Desktop", "Games", "Music"} {
		if plan.colors[name] != theme.DiskSegmentColors[index] {
			t.Errorf("%s colour = %#v, want %#v", name, plan.colors[name], theme.DiskSegmentColors[index])
		}
		if plan.segments[index].Color != theme.DiskSegmentColors[index] {
			t.Errorf("segment %d = %#v, want the matching folder colour", index, plan.segments[index])
		}
	}
	other := plan.segments[len(plan.segments)-1]
	if other.Color != theme.DiskOtherFill {
		t.Fatalf("last segment = %#v, want the neutral other-used fill", other)
	}
	wantOther := float64(root.UsedBytes-(63+29+13+2)<<30) / float64(root.TotalBytes) * 100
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

func TestDiskStoragePlanKeepsTinyFolders(t *testing.T) {
	root := system.DiskMount{
		Mount:      "/",
		TotalBytes: 100 << 30,
		UsedBytes:  10 << 30,
		Percent:    10,
	}
	// Reflinked snapshots report 100 GiB of folder blocks on a 10 GiB-used
	// disk. Normalized against used, the folders are 9.9% and 0.1% of the
	// whole disk: both keep a colour and a slice, however small.
	folders := []system.DiskFolder{
		{Name: "Downloads", Bytes: 99 << 30},
		{Name: "Games", Bytes: 1 << 30},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 2 {
		t.Fatalf("segments = %+v, want both folder slices and no other-used", plan.segments)
	}
	if got := plan.segments[0].Percent; math.Abs(got-9.9) > 1e-9 {
		t.Fatalf("Downloads share = %f, want 9.9%% after normalization", got)
	}
	if plan.colors["Games"] != theme.DiskSegmentColors[1] {
		t.Fatalf("Games colour = %#v, want the second categorical tone", plan.colors["Games"])
	}
	if got := plan.segments[1].Percent; math.Abs(got-0.1) > 1e-9 {
		t.Fatalf("Games share = %f, want its tiny 0.1%% slice", got)
	}
}

// TestDiskStoragePlanUsesAllSixSegmentColors: six root-pool folders consume the
// whole categorical palette, so each row keeps a distinct dot.
func TestDiskStoragePlanUsesAllSixSegmentColors(t *testing.T) {
	root := diskTestRoot()
	folders := make([]system.DiskFolder, 0, 6)
	for index, gib := range []uint64{100, 60, 50, 30, 25, 14} {
		folders = append(folders, system.DiskFolder{
			Name:  fmt.Sprintf("folder%d", index),
			Bytes: gib << 30,
		})
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 6 {
		t.Fatalf("segments = %+v, want one slice per folder", plan.segments)
	}
	seen := make(map[color.RGBA]bool, 6)
	for index, folder := range folders {
		colour := plan.colors[folder.Name]
		if colour != theme.DiskSegmentColors[index] {
			t.Fatalf("%s colour = %#v, want %#v", folder.Name, colour, theme.DiskSegmentColors[index])
		}
		if seen[colour] {
			t.Fatalf("%s reused colour %#v", folder.Name, colour)
		}
		seen[colour] = true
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

	_, items := diskMenuItems([]system.DiskMount{root}, nil, folders, false)
	games := diskRowByLabel(t, items, "Games")
	if games.Trailing != "50G" || games.LeadingDot.A != 0 || !games.LeadingDotSlot {
		t.Fatalf("Games row = %+v, want a listed row with an aligned empty slot", games)
	}
	if downloads := diskRowByLabel(t, items, "Downloads"); downloads.LeadingDot != theme.DiskSegmentColors[0] {
		t.Fatalf("Downloads row = %+v, want the root-pool segment colour", downloads)
	}
}

func TestDiskMenuBtrfsSubvolumesShareTheRootPool(t *testing.T) {
	// NixOS root: / and /home are subvolumes of one LUKS device, so statfs
	// reports a different f_fsid per subvolume. The backing device must win and
	// keep every home folder on the segmented meter.
	root := diskTestRoot()
	root.Source = "/dev/mapper/luks-root"
	root.FSID = [2]int32{10, 1}
	root.HasFSID = true
	folders := []system.DiskFolder{
		{Name: "Downloads", Path: "/home/u/Downloads", Bytes: 63 << 30,
			Source: root.Source, FSID: [2]int32{20, 2}, HasFSID: true},
		{Name: "Pictures", Path: "/home/u/Pictures", Bytes: 29 << 30,
			Source: root.Source, FSID: [2]int32{30, 3}, HasFSID: true},
	}
	plan := diskStoragePlan(folders, root)
	if len(plan.segments) != 3 {
		t.Fatalf("segments = %+v, want both folders plus other-used, not a flat gray bar", plan.segments)
	}
	for index, name := range []string{"Downloads", "Pictures"} {
		if plan.colors[name] != theme.DiskSegmentColors[index] {
			t.Errorf("%s colour = %#v, want %#v", name, plan.colors[name], theme.DiskSegmentColors[index])
		}
	}
	if plan.segments[2].Color != theme.DiskOtherFill {
		t.Errorf("last segment = %+v, want the neutral other-used fill", plan.segments[2])
	}

	_, items := diskMenuItems([]system.DiskMount{root}, nil, folders, false)
	for _, name := range []string{"Downloads", "Pictures"} {
		row := diskRowByLabel(t, items, name)
		if row.LeadingDot.A == 0 || row.LeadingDotSlot {
			t.Fatalf("%s row = %+v, want its pool segment dot", name, row)
		}
	}
}

func TestDiskMenuSeparateDevicesStayOutOfRootPool(t *testing.T) {
	root := diskTestRoot()
	root.Source = "/dev/nvme0n1p2"
	folders := []system.DiskFolder{
		{Name: "Downloads", Path: "/home/u/Downloads", Bytes: 63 << 30, Source: root.Source},
		{Name: "Games", Path: "/mnt/games", Bytes: 200 << 30, Source: "/dev/sdb1"},
	}
	plan := diskStoragePlan(folders, root)
	if plan.colors["Downloads"] != theme.DiskSegmentColors[0] {
		t.Fatalf("Downloads colour = %#v, want the first segment colour", plan.colors["Downloads"])
	}
	if _, ok := plan.colors["Games"]; ok {
		t.Fatalf("Games (on /dev/sdb1) contributed to the /dev/nvme0n1p2 root meter: %+v", plan.colors)
	}
	if len(plan.segments) != 2 || plan.segments[1].Color != theme.DiskOtherFill {
		t.Fatalf("segments = %+v, want Downloads plus other-used", plan.segments)
	}
}

func TestDiskFolderOnRootPoolFallsBackToFSID(t *testing.T) {
	root := system.DiskMount{Source: "/dev/sda1", FSID: [2]int32{1, 2}, HasFSID: true}
	// No folder source: the filesystem id decides, as before.
	same := system.DiskFolder{Source: "", FSID: [2]int32{1, 2}, HasFSID: true}
	if !diskFolderOnRootPool(same, root) {
		t.Error("a folder with the root filesystem id was dropped from the pool")
	}
	separate := system.DiskFolder{Source: "", FSID: [2]int32{7, 8}, HasFSID: true}
	if diskFolderOnRootPool(separate, root) {
		t.Error("a folder on another filesystem id joined the root pool")
	}
	// Both sources known: the device decides even with a matching id.
	otherDevice := system.DiskFolder{Source: "/dev/sdb1", FSID: root.FSID, HasFSID: true}
	if diskFolderOnRootPool(otherDevice, root) {
		t.Error("a folder on another device joined the root pool")
	}
}

func TestDiskStoragePlanEmptyWithoutStorage(t *testing.T) {
	folders := []system.DiskFolder{{Name: "Downloads", Bytes: 1 << 30}}
	if plan := diskStoragePlan(folders, system.DiskMount{}); len(plan.segments) != 0 || len(plan.colors) != 0 {
		t.Fatalf("plan = %+v, want no slices without used or total bytes", plan)
	}
}

func TestDiskMenuScanningState(t *testing.T) {
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, nil, true)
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
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, nil, false)
	if hasDiskLabel(items, "folders") || hasDiskLabel(items, "scanning…") {
		t.Fatalf("empty loaded folders still draw a section: %+v", items)
	}
}

func TestDiskMenuEmptyState(t *testing.T) {
	header, items := diskMenuItems(nil, nil, nil, true)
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

func TestDiskMenuCustomMountMeters(t *testing.T) {
	extra := []system.DiskMount{
		{
			Mount:      "/mnt/games",
			TotalBytes: 2 << 40,
			UsedBytes:  3 << 39,
			AvailBytes: 1<<39 - 4<<30,
			Percent:    75,
			Warning:    true,
		},
		{
			Mount:      "/data",
			TotalBytes: 1 << 40,
			UsedBytes:  1 << 39,
			AvailBytes: 1 << 39,
			Percent:    50,
		},
	}
	folders := []system.DiskFolder{{Name: "Downloads", Path: "/home/u/Downloads", Bytes: 63 << 30}}
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, extra, folders, false)
	assertNoDiskBoxes(t, items)

	games := diskRowByLabel(t, items, "/mnt/games")
	if !games.Static || !games.Meter || games.Height != diskMountRowHeight {
		t.Fatalf("games row = %+v, want a %d px static meter", games, diskMountRowHeight)
	}
	if games.Trailing != "75%" || games.Level != 75 {
		t.Errorf("games meter = trailing %q level %d, want 75", games.Trailing, games.Level)
	}
	if games.Detail != "1.5T / 2T · 508G available" {
		t.Errorf("games detail = %q, want used / total and available", games.Detail)
	}
	gamesMount := extra[0]
	if gamesMount.UsedBytes+gamesMount.AvailBytes == gamesMount.TotalBytes {
		t.Fatal("custom mount fixture must keep used and available intentionally below total")
	}
	if !games.DetailWarning || games.DetailCritical {
		t.Errorf("games flags = warning %v critical %v, want amber", games.DetailWarning, games.DetailCritical)
	}
	if data := diskRowByLabel(t, items, "/data"); data.Trailing != "50%" || data.Level != 50 {
		t.Errorf("data meter = %+v, want 50%%", data)
	}

	rootIndex := -1
	gamesIndex := -1
	dataIndex := -1
	foldersIndex := -1
	for index, item := range items {
		switch {
		case item.Label == string(diskMenuIcon)+"  279G / 459G":
			rootIndex = index
		case item.Label == "/mnt/games":
			gamesIndex = index
		case item.Label == "/data":
			dataIndex = index
		case item.Label == "folders":
			foldersIndex = index
		}
	}
	if !(rootIndex >= 0 && rootIndex < gamesIndex && gamesIndex < dataIndex && dataIndex < foldersIndex) {
		t.Fatalf("row order = root %d games %d data %d folders %d, want custom meters between root and folders",
			rootIndex, gamesIndex, dataIndex, foldersIndex)
	}
}

func TestDiskMenuShowsAllCustomFolders(t *testing.T) {
	folders := make([]system.DiskFolder, 0, 9)
	for index := 0; index < 9; index++ {
		folders = append(folders, system.DiskFolder{
			Name:  "project-" + string(rune('a'+index)),
			Path:  "/home/u/project-" + string(rune('a'+index)),
			Bytes: uint64(index+1) << 30,
		})
	}
	_, items := diskMenuItems([]system.DiskMount{diskTestRoot()}, nil, folders, false)
	if !hasDiskLabel(items, "folders") {
		t.Fatalf("missing folders heading: %+v", items)
	}
	for _, folder := range folders {
		if !hasDiskLabel(items, folder.Name) {
			t.Fatalf("missing folder row %q in %+v", folder.Name, items)
		}
	}
}

func TestDiskMenuNestedFoldersCountOnceOnTheMeter(t *testing.T) {
	root := diskTestRoot()
	root.FSID = [2]int32{1, 2}
	root.HasFSID = true
	work := system.DiskFolder{
		Name: "work", Path: "/home/u/work", Bytes: 100 << 30,
		FSID: root.FSID, HasFSID: true,
	}
	nested := system.DiskFolder{
		Name: "work/app", Path: "/home/u/work/app", Bytes: 60 << 30,
		FSID: root.FSID, HasFSID: true,
	}
	folders := []system.DiskFolder{work, nested}

	plan := diskStoragePlan(folders, root)
	if _, ok := plan.colors["work/app"]; ok {
		t.Fatalf("plan colours = %+v, want the nested folder excluded from the meter", plan.colors)
	}
	if plan.colors["work"] != theme.DiskSegmentColors[0] {
		t.Fatalf("work colour = %#v, want the first segment colour", plan.colors["work"])
	}
	if len(plan.segments) != 2 || plan.segments[1].Color != theme.DiskOtherFill {
		t.Fatalf("segments = %+v, want work plus other-used", plan.segments)
	}

	_, items := diskMenuItems([]system.DiskMount{root}, nil, folders, false)
	parent := diskRowByLabel(t, items, "work")
	if parent.LeadingDot != theme.DiskSegmentColors[0] {
		t.Fatalf("work row = %+v, want its meter colour", parent)
	}
	child := diskRowByLabel(t, items, "work/app")
	if child.LeadingDot.A != 0 || !child.LeadingDotSlot {
		t.Fatalf("work/app row = %+v, want an aligned empty dot slot", child)
	}
	if child.Trailing != "60G" {
		t.Fatalf("work/app trailing = %q, want its measured 60G", child.Trailing)
	}
}

func TestDiskStoragePlanUsesResolvedPathForAliasNesting(t *testing.T) {
	root := diskTestRoot()
	alias := system.DiskFolder{
		Name: "alias", Path: "/home/u/alias", ResolvedPath: "/home/u/work", Bytes: 100 << 30,
	}
	nested := system.DiskFolder{
		Name: "work/app", Path: "/home/u/work/app", ResolvedPath: "/home/u/work/app", Bytes: 60 << 30,
	}
	folders := []system.DiskFolder{alias, nested}

	plan := diskStoragePlan(folders, root)
	if _, ok := plan.colors["work/app"]; ok {
		t.Fatalf("plan colours = %+v, want the nested resolved path excluded", plan.colors)
	}
	if plan.colors["alias"] != theme.DiskSegmentColors[0] {
		t.Fatalf("alias colour = %#v, want the first segment colour", plan.colors["alias"])
	}

	_, items := diskMenuItems([]system.DiskMount{root}, nil, folders, false)
	if row := diskRowByLabel(t, items, "alias"); row.LeadingDot != theme.DiskSegmentColors[0] {
		t.Fatalf("alias row = %+v, want its meter colour", row)
	}
	if row := diskRowByLabel(t, items, "work/app"); row.LeadingDot.A != 0 || !row.LeadingDotSlot {
		t.Fatalf("work/app row = %+v, want an aligned empty dot slot", row)
	}
}

func TestDiskStoragePlanKeepsSymlinkOutsideSeparate(t *testing.T) {
	root := diskTestRoot()
	work := system.DiskFolder{
		Name: "work", Path: "/home/u/work", ResolvedPath: "/home/u/work", Bytes: 100 << 30,
	}
	outside := system.DiskFolder{
		Name: "work/link", Path: "/home/u/work/link", ResolvedPath: "/outside", Bytes: 60 << 30,
	}
	plan := diskStoragePlan([]system.DiskFolder{work, outside}, root)
	if plan.colors["work"] != theme.DiskSegmentColors[0] {
		t.Fatalf("work colour = %#v, want the first segment colour", plan.colors["work"])
	}
	if plan.colors["work/link"] != theme.DiskSegmentColors[1] {
		t.Fatalf("link colour = %#v, want the second segment colour for its separate resolved path",
			plan.colors["work/link"])
	}
	if len(plan.segments) != 3 || plan.segments[2].Color != theme.DiskOtherFill {
		t.Fatalf("segments = %+v, want both folders plus other-used", plan.segments)
	}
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
