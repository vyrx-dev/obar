package system

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const testBlockSize = 4096

// testDiskStat builds a statfs result with a low used ratio unless the test
// overrides it, so the warning flags come from the absolute free space.
func testDiskStat(total, avail uint64, usedPercent int) unix.Statfs_t {
	blocks := total / testBlockSize
	bfree := blocks * uint64(100-usedPercent) / 100
	return unix.Statfs_t{
		Blocks: blocks,
		Bfree:  bfree,
		Bavail: avail / testBlockSize,
		Bsize:  testBlockSize,
	}
}

func parseTestMounts(t *testing.T, table string, limit int, stats map[string]unix.Statfs_t) []DiskMount {
	t.Helper()
	return parseDiskMounts(strings.NewReader(table), limit, func(path string, st *unix.Statfs_t) error {
		value, ok := stats[path]
		if !ok {
			return fmt.Errorf("statfs %q: no fixture", path)
		}
		*st = value
		return nil
	})
}

func TestParseDiskMountsCollapsesBtrfsSubvolumes(t *testing.T) {
	table := strings.Join([]string{
		"/dev/dm-1 / btrfs rw,subvol=/ 0 0",
		"/dev/dm-1 /home btrfs rw,subvol=/home 0 0",
		"/dev/dm-1 /nix btrfs rw,subvol=/nix 0 0",
		"/dev/sda2 /boot vfat rw 0 0",
	}, "\n")
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		"/":     testDiskStat(500<<30, 250<<30, 50),
		"/boot": testDiskStat(500<<20, 300<<20, 10),
	})
	if len(mounts) != 2 {
		t.Fatalf("mounts = %+v, want one root row and one boot row", mounts)
	}
	root := mounts[0]
	if root.Mount != "/" || root.Source != "/dev/dm-1" || root.FSType != "btrfs" {
		t.Fatalf("root row = %+v, want / on /dev/dm-1", root)
	}
	if want := uint64(500 << 30); root.TotalBytes != want {
		t.Errorf("total = %d, want %d", root.TotalBytes, want)
	}
	if want := uint64(250 << 30); root.UsedBytes != want {
		t.Errorf("used = %d, want %d", root.UsedBytes, want)
	}
	if want := uint64(250 << 30); root.AvailBytes != want {
		t.Errorf("avail = %d, want %d", root.AvailBytes, want)
	}
	if root.Percent != 50 {
		t.Errorf("percent = %d, want 50 (diskPercent floor)", root.Percent)
	}
	if root.Warning || root.Critical {
		t.Errorf("root flags = warning %v critical %v, want clean", root.Warning, root.Critical)
	}
	if mounts[1].Mount != "/boot" {
		t.Errorf("second row = %q, want /boot", mounts[1].Mount)
	}
}

func TestParseMountEntriesKeepsSubvolumeRowsBeforeDedupe(t *testing.T) {
	table := strings.Join([]string{
		"/dev/dm-1 / btrfs rw,subvol=/ 0 0",
		"/dev/dm-1 /home btrfs rw,subvol=/home 0 0",
		"/dev/sda2 /boot vfat rw 0 0",
		"tmpfs /run tmpfs rw 0 0",
		"/dev/loop0 /nix/store squashfs ro 0 0",
	}, "\n")
	entries := parseMountEntries(strings.NewReader(table))
	want := []mountEntry{
		{mount: "/", source: "/dev/dm-1"},
		{mount: "/home", source: "/dev/dm-1"},
		{mount: "/boot", source: "/dev/sda2"},
		{mount: "/run", source: ""},
		{mount: "/nix/store", source: ""},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
	for index, entry := range want {
		if entries[index] != entry {
			t.Errorf("entry %d = %+v, want %+v", index, entries[index], entry)
		}
	}
}

func TestMountSourceForPathLongestPrefix(t *testing.T) {
	entries := []mountEntry{
		{mount: "/", source: "/dev/mapper/luks-root"},
		{mount: "/home", source: "/dev/nvme0n1p3"},
		{mount: "/home/u/Games", source: "/dev/sdb1"},
		{mount: "/home/u/Downloads", source: ""},
	}
	tests := map[string]string{
		"/":                     "/dev/mapper/luks-root",
		"/etc/nixos":            "/dev/mapper/luks-root",
		"/home":                 "/dev/nvme0n1p3",
		"/home/u/Documents":     "/dev/nvme0n1p3",
		"/home/u/Downloads":     "",
		"/home/u/Downloads/iso": "",
		"/home/u/Games/Steam":   "/dev/sdb1",
		"/home/u/Gamesomething": "/dev/nvme0n1p3",
		"/homework":             "/dev/mapper/luks-root",
		"":                      "",
	}
	for path, want := range tests {
		if got := mountSourceForPath(path, entries); got != want {
			t.Errorf("mountSourceForPath(%q) = %q, want %q", path, got, want)
		}
	}
	parsed := parseMountEntries(strings.NewReader("/dev/mapper/luks-root / btrfs rw 0 0\ntmpfs /home/u/Downloads tmpfs rw 0 0\n"))
	if got := mountSourceForPath("/home/u/Downloads", parsed); got != "" {
		t.Errorf("tmpfs overmount source = %q, want empty", got)
	}
}

func TestMountSourceForPathWithoutEntries(t *testing.T) {
	if got := mountSourceForPath("/home/u", nil); got != "" {
		t.Fatalf("source = %q, want empty without a mount table", got)
	}
}

func TestParseDiskMountsCarriesFilesystemID(t *testing.T) {
	stats := testDiskStat(100<<30, 50<<30, 50)
	stats.Fsid = unix.Fsid{Val: [2]int32{11, 22}}
	mounts := parseTestMounts(t, "/dev/sda1 / ext4 rw 0 0\n", 1, map[string]unix.Statfs_t{
		"/": stats,
	})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want one root row", mounts)
	}
	if !mounts[0].HasFSID || mounts[0].FSID != [2]int32{11, 22} {
		t.Fatalf("root fsid = %v (has %v), want {11 22}",
			mounts[0].FSID, mounts[0].HasFSID)
	}
}

func TestParseDiskMountsBootThresholds(t *testing.T) {
	tests := []struct {
		name        string
		avail       uint64
		wantWarning bool
		wantCrit    bool
	}{
		{"plenty", 300 << 20, false, false},
		{"tight", 120 << 20, true, false},
		{"about to fail a rebuild", 60 << 20, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table := "/dev/nvme0n1p1 /boot vfat rw 0 0\n/dev/nvme0n1p2 / ext4 rw 0 0\n"
			mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
				"/boot": testDiskStat(512<<20, test.avail, 10),
				"/":     testDiskStat(500<<30, 300<<30, 10),
			})
			if len(mounts) != 2 || mounts[0].Mount != "/" || mounts[1].Mount != "/boot" {
				t.Fatalf("mounts = %+v, want / then /boot", mounts)
			}
			boot := mounts[1]
			if boot.Critical != test.wantCrit || boot.Warning != test.wantWarning {
				t.Fatalf("boot flags = warning %v critical %v, want warning %v critical %v",
					boot.Warning, boot.Critical, test.wantWarning, test.wantCrit)
			}
		})
	}
}

func TestParseDiskMountsLargeDiskLowFreeGiB(t *testing.T) {
	tests := []struct {
		name        string
		total       uint64
		avail       uint64
		wantWarning bool
		wantCrit    bool
	}{
		{"100 GiB with 4 GiB free", 100 << 30, 4 << 30, false, true},
		{"100 GiB with 10 GiB free", 100 << 30, 10 << 30, true, false},
		{"100 GiB with 40 GiB free", 100 << 30, 40 << 30, false, false},
		{"10 GiB with 4 GiB free is not large", 10 << 30, 4 << 30, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table := "/dev/sda1 /mnt/data ext4 rw 0 0\n"
			mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
				"/mnt/data": testDiskStat(test.total, test.avail, 10),
			})
			if len(mounts) != 1 {
				t.Fatalf("mounts = %+v, want one row", mounts)
			}
			got := mounts[0]
			if got.Critical != test.wantCrit || got.Warning != test.wantWarning {
				t.Fatalf("flags = warning %v critical %v, want warning %v critical %v",
					got.Warning, got.Critical, test.wantWarning, test.wantCrit)
			}
		})
	}
}

func TestParseDiskMountsSkipsVirtualFilesystems(t *testing.T) {
	table := strings.Join([]string{
		"tmpfs /dev/shm tmpfs rw 0 0",
		"/dev/loop0 /mnt/snap squashfs ro 0 0",
		"/dev/sdb1 /mnt/portal fuse.portal rw 0 0",
		"proc /dev/proc proc rw 0 0",
		"/dev/sda1 / ext4 rw 0 0",
	}, "\n")
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		"/":           testDiskStat(100<<30, 50<<30, 50),
		"/dev/shm":    testDiskStat(8<<30, 8<<30, 0),
		"/mnt/snap":   testDiskStat(2<<30, 1<<30, 50),
		"/mnt/portal": testDiskStat(1<<30, 1<<30, 0),
	})
	if len(mounts) != 1 || mounts[0].Mount != "/" {
		t.Fatalf("mounts = %+v, want only the ext4 root", mounts)
	}
}

func TestParseDiskMountsUnescapesSpaces(t *testing.T) {
	table := "/dev/sda1 /run/media/vyrx/My\\040Disk ext4 rw 0 0\n"
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		"/run/media/vyrx/My Disk": testDiskStat(64<<30, 32<<30, 50),
	})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want one USB row", mounts)
	}
	if want := "/run/media/vyrx/My Disk"; mounts[0].Mount != want {
		t.Fatalf("mount = %q, want %q", mounts[0].Mount, want)
	}
}

func TestParseDiskMountsSkipsStatfsFailuresAndEmptyDevices(t *testing.T) {
	table := strings.Join([]string{
		"/dev/sda1 / ext4 rw 0 0",
		"/dev/sdb1 /mnt/stale ext4 rw 0 0",
		"/dev/sdc1 /mnt/empty ext4 rw 0 0",
	}, "\n")
	mounts := parseDiskMounts(strings.NewReader(table), 6, func(path string, st *unix.Statfs_t) error {
		switch path {
		case "/":
			*st = testDiskStat(100<<30, 50<<30, 50)
		case "/mnt/empty":
			*st = unix.Statfs_t{Bsize: testBlockSize}
		default:
			return fmt.Errorf("stale mount %q", path)
		}
		return nil
	})
	if len(mounts) != 1 || mounts[0].Mount != "/" {
		t.Fatalf("mounts = %+v, want only the root row", mounts)
	}
}

func TestParseDiskMountsOrdersRootBootThenAlphabeticalAndCaps(t *testing.T) {
	table := strings.Join([]string{
		"/dev/sdd1 /mnt/d ext4 rw 0 0",
		"/dev/sdc1 /c ext4 rw 0 0",
		"/dev/sdb1 /a ext4 rw 0 0",
		"/dev/sda2 /boot vfat rw 0 0",
		"/dev/sda1 / ext4 rw 0 0",
		"/dev/sde1 /b ext4 rw 0 0",
		"/dev/sdf1 /mnt/e ext4 rw 0 0",
	}, "\n")
	stats := map[string]unix.Statfs_t{}
	for _, mount := range []string{"/", "/boot", "/a", "/b", "/c", "/mnt/d", "/mnt/e"} {
		stats[mount] = testDiskStat(100<<30, 50<<30, 50)
	}
	mounts := parseTestMounts(t, table, 6, stats)
	if len(mounts) != 6 {
		t.Fatalf("parsed %d mounts, want the 6 row cap", len(mounts))
	}
	want := []string{"/", "/boot", "/a", "/b", "/c", "/mnt/d"}
	for i, mount := range want {
		if mounts[i].Mount != mount {
			t.Fatalf("mount %d = %q, want %q (%+v)", i, mounts[i].Mount, mount, mounts)
		}
	}
}

func TestUnescapeMountPath(t *testing.T) {
	tests := map[string]string{
		"/":                        "/",
		"/run/media/u/My\\040Disk": "/run/media/u/My Disk",
		"/mnt/a\\011b":             "/mnt/a\tb",
		"/mnt/back\\134slash":      "/mnt/back\\slash",
		"/mnt/broken\\04":          "/mnt/broken\\04",
	}
	for input, want := range tests {
		if got := unescapeMountPath(input); got != want {
			t.Errorf("unescapeMountPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseDiskMountsPrefersBootOverShorterAlias(t *testing.T) {
	// A bind mount of /boot at /b must not win by being shorter: /boot carries
	// the tight NixOS thresholds, and /b looks comfortably empty here.
	table := strings.Join([]string{
		"/dev/sda1 /b ext4 rw 0 0",
		"/dev/sda1 /boot ext4 rw 0 0",
	}, "\n")
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		"/b":    testDiskStat(512<<20, 400<<20, 10),
		"/boot": testDiskStat(512<<20, 60<<20, 10),
	})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want one deduplicated row", mounts)
	}
	if mounts[0].Mount != "/boot" {
		t.Fatalf("mount = %q, want /boot over the shorter /b alias", mounts[0].Mount)
	}
	if !mounts[0].Critical {
		t.Fatalf("flags = warning %v critical %v, want the /boot critical threshold",
			mounts[0].Warning, mounts[0].Critical)
	}
}

func TestParseDiskMountsFallsBackToWorkingAlias(t *testing.T) {
	table := strings.Join([]string{
		"/dev/sda1 /mnt/a ext4 rw 0 0",
		"/dev/sda1 /mnt/backup ext4 rw 0 0",
	}, "\n")
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		// /mnt/a is the preferred (shortest) alias and has no fixture, so its
		// statfs fails; the stale primary must fall back to /mnt/backup.
		"/mnt/backup": testDiskStat(64<<30, 32<<30, 50),
	})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want the fallback alias", mounts)
	}
	if mounts[0].Mount != "/mnt/backup" || mounts[0].Source != "/dev/sda1" {
		t.Fatalf("row = %+v, want /mnt/backup on /dev/sda1", mounts[0])
	}
}

func TestParseDiskMountsKeepsUnicodeSpacesInPaths(t *testing.T) {
	longSpacePath := "/mnt/My\u00a0Disk"
	table := "/dev/sda1 " + longSpacePath + " ext4 rw 0 0\n"
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		longSpacePath: testDiskStat(32<<30, 16<<30, 50),
	})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want one row for the U+00A0 path", mounts)
	}
	if mounts[0].Mount != longSpacePath {
		t.Fatalf("mount = %q, want %q (unicode whitespace must not split the field)",
			mounts[0].Mount, longSpacePath)
	}
}

func TestParseDiskMountsUsesFrsizeForBoot(t *testing.T) {
	// 512 MiB at 1024-byte fragments. A Bsize of 4096 would report 2 GiB total
	// and 240 MiB free, hiding the low-space warning entirely.
	stats := unix.Statfs_t{
		Blocks: 524288,
		Bfree:  524288 - 4096,
		Bavail: (60 << 20) / 1024,
		Bsize:  4096,
		Frsize: 1024,
	}
	mounts := parseDiskMounts(strings.NewReader("/dev/sda1 /boot vfat rw 0 0\n"), 6,
		func(path string, st *unix.Statfs_t) error {
			*st = stats
			return nil
		})
	if len(mounts) != 1 {
		t.Fatalf("mounts = %+v, want one /boot row", mounts)
	}
	boot := mounts[0]
	if want := uint64(512 << 20); boot.TotalBytes != want {
		t.Fatalf("total = %d, want %d from Frsize", boot.TotalBytes, want)
	}
	if want := uint64(60 << 20); boot.AvailBytes != want {
		t.Fatalf("avail = %d, want %d from Frsize", boot.AvailBytes, want)
	}
	if !boot.Critical {
		t.Fatalf("flags = warning %v critical %v, want critical from Frsize sizing",
			boot.Warning, boot.Critical)
	}
}

func TestParseDiskMountsSkipsOverflowingCounts(t *testing.T) {
	table := strings.Join([]string{
		"/dev/sda1 / ext4 rw 0 0",
		"/dev/sdb1 /big ext4 rw 0 0",
		"/dev/sdc1 /avail ext4 rw 0 0",
	}, "\n")
	mounts := parseTestMounts(t, table, 6, map[string]unix.Statfs_t{
		"/":      testDiskStat(100<<30, 50<<30, 50),
		"/big":   {Blocks: math.MaxUint64 / 2, Bsize: 4096},
		"/avail": {Blocks: 1, Bfree: 1, Bavail: math.MaxUint64, Bsize: 2},
	})
	if len(mounts) != 1 || mounts[0].Mount != "/" {
		t.Fatalf("mounts = %+v, want the overflowed devices skipped", mounts)
	}
}

func TestParseDiskMountsProbesInDisplayOrderAndStopsAtLimit(t *testing.T) {
	table := strings.Join([]string{
		"/dev/sdd1 /mnt/z ext4 rw 0 0",
		"/dev/sda1 / ext4 rw 0 0",
		"/dev/sda2 /boot vfat rw 0 0",
		"/dev/sdb1 /a ext4 rw 0 0",
		"/dev/sdc1 /mnt/y ext4 rw 0 0",
	}, "\n")
	probed := make([]string, 0, 3)
	statfs := func(path string, st *unix.Statfs_t) error {
		probed = append(probed, path)
		*st = testDiskStat(100<<30, 50<<30, 50)
		return nil
	}
	mounts := parseDiskMounts(strings.NewReader(table), 3, statfs)
	want := []string{"/", "/boot", "/a"}
	if strings.Join(probed, ",") != strings.Join(want, ",") {
		t.Fatalf("probed %v, want %v (display order, stop at the limit)", probed, want)
	}
	if len(mounts) != len(want) {
		t.Fatalf("mounts = %+v, want %d rows", mounts, len(want))
	}
	for index, mount := range want {
		if mounts[index].Mount != mount {
			t.Fatalf("row %d = %q, want %q", index, mounts[index].Mount, mount)
		}
	}
}

func TestDiskPercentLargeCounts(t *testing.T) {
	tests := []struct {
		blocks uint64
		bfree  uint64
		want   int
	}{
		{math.MaxUint64, 0, 100},
		{math.MaxUint64, math.MaxUint64 / 2, 50},
		{math.MaxUint64, math.MaxUint64 - 1, 0},
		{1 << 63, 1 << 62, 50},
		{1000, 850, 15},
	}
	for _, test := range tests {
		got, ok := diskPercent(test.blocks, test.bfree)
		if !ok {
			t.Fatalf("diskPercent(%d, %d) not ok", test.blocks, test.bfree)
		}
		if got != test.want {
			t.Errorf("diskPercent(%d, %d) = %d, want %d", test.blocks, test.bfree, got, test.want)
		}
	}
	if _, ok := diskPercent(0, 0); ok {
		t.Error("diskPercent(0, 0) reported a percentage")
	}
}

func writeDiskTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// allocatedTestBytes mirrors the scanner's per-file accounting so a folder
// total can be compared with the one file it contains.
func allocatedTestBytes(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("no syscall stat for %s", path)
	}
	if stat.Blocks > 0 {
		return uint64(stat.Blocks) * 512
	}
	return uint64(info.Size())
}

func TestReadHomeFoldersSkipsMissingAndEmpty(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 2<<20)
	writeDiskTestFile(t, filepath.Join(home, "Documents", "doc.bin"), 1<<20)
	if err := os.MkdirAll(filepath.Join(home, "Music"), 0o755); err != nil {
		t.Fatalf("mkdir Music: %v", err)
	}
	folders := ReadHomeFolders(home, 5, 5*time.Second)
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want only the two non-empty ones", folders)
	}
	if folders[0].Name != "Downloads" || folders[1].Name != "Documents" {
		t.Fatalf("folders = %+v, want largest first", folders)
	}
	if want := allocatedTestBytes(t, filepath.Join(home, "Downloads", "big.bin")); folders[0].Bytes != want {
		t.Errorf("Downloads = %d bytes, want %d", folders[0].Bytes, want)
	}
	if want := allocatedTestBytes(t, filepath.Join(home, "Documents", "doc.bin")); folders[1].Bytes != want {
		t.Errorf("Documents = %d bytes, want %d", folders[1].Bytes, want)
	}
}

func TestReadHomeFoldersIncludesGames(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Games", "game.bin"), 2<<20)
	folders := ReadHomeFolders(home, 6, 5*time.Second)
	if len(folders) != 1 || folders[0].Name != "Games" {
		t.Fatalf("folders = %+v, want the non-empty Games folder", folders)
	}
	if want := allocatedTestBytes(t, filepath.Join(home, "Games", "game.bin")); folders[0].Bytes != want {
		t.Errorf("Games = %d bytes, want %d", folders[0].Bytes, want)
	}
}

func TestReadHomeFoldersOmitsMissingGames(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 1<<20)
	folders := ReadHomeFolders(home, 6, 5*time.Second)
	if len(folders) != 1 || folders[0].Name != "Downloads" {
		t.Fatalf("folders = %+v, want no Games row when the folder is absent", folders)
	}
}

func TestReadHomeFoldersCarriesFilesystemID(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "Games")
	writeDiskTestFile(t, filepath.Join(path, "game.bin"), 1<<20)
	folders := ReadHomeFolders(home, 6, 5*time.Second)
	if len(folders) != 1 {
		t.Fatalf("folders = %+v, want the Games row", folders)
	}
	var stats unix.Statfs_t
	if err := unix.Statfs(path, &stats); err != nil {
		t.Skipf("statfs %s: %v", path, err)
	}
	want := [2]int32{stats.Fsid.Val[0], stats.Fsid.Val[1]}
	if want == [2]int32{} {
		t.Skip("this filesystem reports an all-zero fsid")
	}
	if folders[0].FSID != want || !folders[0].HasFSID {
		t.Fatalf("Games fsid = %v (has %v), want %v", folders[0].FSID, folders[0].HasFSID, want)
	}
}

func TestReadHomeFoldersLimitsLargestFirst(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 3<<20)
	writeDiskTestFile(t, filepath.Join(home, "Desktop", "mid.bin"), 2<<20)
	writeDiskTestFile(t, filepath.Join(home, "Documents", "small.bin"), 1<<20)
	folders := ReadHomeFolders(home, 2, 5*time.Second)
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want the two largest", folders)
	}
	if folders[0].Name != "Downloads" || folders[1].Name != "Desktop" {
		t.Fatalf("folders = %+v, want Downloads then Desktop", folders)
	}
}

func TestDiskFolderBytesDeduplicatesHardlinks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Videos")
	file := filepath.Join(dir, "clip.bin")
	writeDiskTestFile(t, file, 256<<10)
	if err := os.Link(file, filepath.Join(dir, "clip-link.bin")); err != nil {
		t.Fatalf("hardlink: %v", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat dir: %v", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("no syscall stat for the folder root")
	}
	budget := 100
	got := diskFolderBytes(dir, uint64(stat.Dev), time.Time{}, &budget)
	if want := allocatedTestBytes(t, file); got != want {
		t.Fatalf("folder bytes = %d, want %d (hardlink counted once)", got, want)
	}
}

func TestReadHomeFoldersTimeoutStopsTheWalk(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 1<<20)
	if folders := ReadHomeFolders(home, 5, time.Nanosecond); len(folders) != 0 {
		t.Fatalf("folders = %+v, want the expired deadline to stop the scan", folders)
	}
	dir := filepath.Join(home, "Downloads")
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat %s: %v", dir, err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	budget := 100
	if got := diskFolderBytes(dir, uint64(stat.Dev), time.Now().Add(-time.Second), &budget); got != 0 {
		t.Fatalf("folder bytes = %d, want 0 after the deadline", got)
	}
}

func TestReadHomeFoldersEntryBudgetStopsTheWalk(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 1<<20)
	if folders := readHomeFolders(home, 5, time.Minute, 1); len(folders) != 0 {
		t.Fatalf("folders = %+v, want the entry budget to stop the scan", folders)
	}
	if folders := readHomeFolders(home, 5, time.Minute, 0); folders != nil {
		t.Fatalf("folders = %+v, want nil for a zero budget", folders)
	}
}

func TestReadHomeFoldersSkipsSymlinkedRoot(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "real-downloads")
	writeDiskTestFile(t, filepath.Join(target, "big.bin"), 1<<20)
	if err := os.Symlink(target, filepath.Join(home, "Downloads")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if folders := ReadHomeFolders(home, 5, 5*time.Second); len(folders) != 0 {
		t.Fatalf("folders = %+v, want the symlinked root skipped", folders)
	}
}

func TestReadHomeFoldersEmptyHome(t *testing.T) {
	if folders := ReadHomeFolders("", 5, time.Second); folders != nil {
		t.Fatalf("folders = %+v, want nil without a home directory", folders)
	}
	if folders := ReadHomeFolders(filepath.Join(t.TempDir(), "missing"), 5, time.Second); folders != nil {
		t.Fatalf("folders = %+v, want nil when home does not exist", folders)
	}
}

func TestSortDiskFoldersBreaksSizeTiesByName(t *testing.T) {
	folders := []DiskFolder{
		{Name: "b", Bytes: 10},
		{Name: "c", Bytes: 20},
		{Name: "a", Bytes: 10},
	}
	sortDiskFolders(folders)
	want := []string{"c", "a", "b"}
	for index, name := range want {
		if folders[index].Name != name {
			t.Fatalf("folders = %+v, want %v", folders, want)
		}
	}
}

func TestExpandDiskPath(t *testing.T) {
	tests := []struct {
		raw  string
		home string
		want string
	}{
		{"", "/home/u", ""},
		{"   ", "/home/u", ""},
		{"~", "/home/u", "/home/u"},
		{"~", "", ""},
		{"~/Projects", "/home/u", "/home/u/Projects"},
		{"~/work/../Projects/", "/home/u", "/home/u/Projects"},
		{"/mnt/data/", "/home/u", "/mnt/data"},
		{"/", "/home/u", "/"},
		{"relative/path", "/home/u", ""},
		{"~other/path", "/home/u", ""},
		{"~", "relative/home", ""},
		{"~/Projects", "relative/home", ""},
		{"/mnt/data", "relative/home", "/mnt/data"},
	}
	for _, test := range tests {
		if got := ExpandDiskPath(test.raw, test.home); got != test.want {
			t.Errorf("ExpandDiskPath(%q, %q) = %q, want %q", test.raw, test.home, got, test.want)
		}
	}
}

func TestReadCustomDiskEntriesSkipsMissingAndUnreadablePaths(t *testing.T) {
	home := t.TempDir()
	valid := filepath.Join(home, "Projects")
	writeDiskTestFile(t, filepath.Join(valid, "app.bin"), 1<<20)
	file := filepath.Join(home, "notes.txt")
	writeDiskTestFile(t, file, 1)

	paths := []string{
		filepath.Join(home, "missing"),
		file,
		valid,
	}
	blocked := filepath.Join(home, "blocked")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf("mkdir blocked: %v", err)
	}
	writeDiskTestFile(t, filepath.Join(blocked, "hidden.bin"), 1<<20)
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatalf("chmod blocked: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o755) })
	if os.Geteuid() != 0 {
		paths = append(paths, blocked)
	}

	_, folders := readCustomDiskEntries(paths, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 1 {
		t.Fatalf("folders = %+v, want only the readable Project directory", folders)
	}
	if folders[0].Path != valid || folders[0].Bytes == 0 {
		t.Fatalf("folder = %+v, want %s with measured bytes", folders[0], valid)
	}
}

func TestReadCustomDiskEntriesHasNoFolderCap(t *testing.T) {
	home := t.TempDir()
	paths := make([]string, 0, 8)
	for index := 0; index < 8; index++ {
		dir := filepath.Join(home, fmt.Sprintf("dir%d", index))
		writeDiskTestFile(t, filepath.Join(dir, "file.bin"), (index+1)<<20)
		paths = append(paths, dir)
	}
	_, folders := readCustomDiskEntries(paths, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != len(paths) {
		t.Fatalf("folders = %d, want all %d configured directories", len(folders), len(paths))
	}
	seen := make(map[string]bool, len(folders))
	for _, folder := range folders {
		seen[folder.Name] = true
	}
	for index := 0; index < 8; index++ {
		name := fmt.Sprintf("dir%d", index)
		if !seen[name] {
			t.Fatalf("missing row %q in %+v", name, folders)
		}
	}
}

func TestReadCustomDiskEntriesListsNestedDirectories(t *testing.T) {
	home := t.TempDir()
	work := filepath.Join(home, "work")
	nested := filepath.Join(work, "app")
	writeDiskTestFile(t, filepath.Join(work, "notes.bin"), 1<<20)
	writeDiskTestFile(t, filepath.Join(nested, "app.bin"), 2<<20)

	_, folders := readCustomDiskEntries([]string{work, nested}, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want both nested directories listed", folders)
	}
	byPath := make(map[string]DiskFolder, len(folders))
	for _, folder := range folders {
		byPath[folder.Path] = folder
	}
	if byPath[work].Name != "work" || byPath[nested].Name != "work/app" {
		t.Fatalf("names = %q/%q, want work and work/app", byPath[work].Name, byPath[nested].Name)
	}
}

func TestReadCustomDiskEntriesBuildsMountMeter(t *testing.T) {
	home := t.TempDir()
	mountPath := filepath.Join(home, "games")
	if err := os.MkdirAll(mountPath, 0o755); err != nil {
		t.Fatalf("mkdir mount: %v", err)
	}
	mounts := []DiskMount{{
		Source: "/dev/sdb1",
		Mount:  mountPath,
		FSType: "ext4",
	}}
	known := map[string]struct{}{mountPath: {}}

	extra, folders := readCustomDiskEntries([]string{mountPath}, mounts, home, known, nil, time.Now(), unix.Statfs)
	if len(extra) != 1 || len(folders) != 0 {
		t.Fatalf("extra = %+v folders = %+v, want one mount row and no folder walk", extra, folders)
	}
	mount := extra[0]
	resolvedMount, err := filepath.EvalSymlinks(mountPath)
	if err != nil {
		t.Fatalf("resolve mount: %v", err)
	}
	if mount.Mount != resolvedMount || mount.Source != "/dev/sdb1" || mount.FSType != "ext4" {
		t.Fatalf("mount = %+v, want the configured mount point", mount)
	}
	if mount.TotalBytes == 0 || mount.UsedBytes > mount.TotalBytes || mount.Percent < 0 || mount.Percent > 100 {
		t.Fatalf("mount sizing = %+v, want a usable statfs reading", mount)
	}
}

func TestReadCustomDiskEntriesSkipsRootAndZeroBlockMounts(t *testing.T) {
	home := t.TempDir()
	mountPath := filepath.Join(home, "empty")
	if err := os.MkdirAll(mountPath, 0o755); err != nil {
		t.Fatalf("mkdir mount: %v", err)
	}
	statfs := func(path string, st *unix.Statfs_t) error {
		*st = unix.Statfs_t{Bsize: testBlockSize}
		return nil
	}
	extra, folders := readCustomDiskEntries([]string{"/", mountPath}, nil, home,
		map[string]struct{}{mountPath: {}}, nil, time.Now(), statfs)
	if len(extra) != 0 || len(folders) != 0 {
		t.Fatalf("extra = %+v folders = %+v, want root and empty mounts skipped", extra, folders)
	}
}

func TestReadCustomDiskEntriesFollowsConfiguredSymlinkRoot(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "real-projects")
	writeDiskTestFile(t, filepath.Join(target, "app.bin"), 1<<20)
	link := filepath.Join(home, "Projects")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	_, folders := readCustomDiskEntries([]string{link}, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 1 {
		t.Fatalf("folders = %+v, want the configured symlink measured once", folders)
	}
	if folders[0].Path != link || folders[0].Bytes == 0 {
		t.Fatalf("folder = %+v, want the configured path and its target's bytes", folders[0])
	}
	if folders[0].ResolvedPath != target {
		t.Fatalf("resolved path = %q, want %q", folders[0].ResolvedPath, target)
	}
}

func TestReadCustomDiskEntriesResolvesSymlinkAliasForNesting(t *testing.T) {
	home := t.TempDir()
	work := filepath.Join(home, "work")
	nested := filepath.Join(work, "app")
	writeDiskTestFile(t, filepath.Join(work, "notes.bin"), 1<<20)
	writeDiskTestFile(t, filepath.Join(nested, "app.bin"), 2<<20)
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(work, alias); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	_, folders := readCustomDiskEntries([]string{alias, nested}, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want the alias and its nested target", folders)
	}
	byPath := make(map[string]DiskFolder, len(folders))
	for _, folder := range folders {
		byPath[folder.Path] = folder
	}
	if byPath[alias].ResolvedPath != work {
		t.Fatalf("alias resolved path = %q, want %q", byPath[alias].ResolvedPath, work)
	}
	if byPath[nested].ResolvedPath != nested {
		t.Fatalf("nested resolved path = %q, want %q", byPath[nested].ResolvedPath, nested)
	}
	if byPath[alias].Name != "alias" || byPath[nested].Name != "work/app" {
		t.Fatalf("names = %q/%q, want alias and work/app", byPath[alias].Name, byPath[nested].Name)
	}
}

func TestReadCustomDiskEntriesResolvesSymlinkOutsideHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	outside := filepath.Join(root, "outside")
	writeDiskTestFile(t, filepath.Join(outside, "data.bin"), 1<<20)
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("mkdir work: %v", err)
	}
	link := filepath.Join(work, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	_, folders := readCustomDiskEntries([]string{link}, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 1 {
		t.Fatalf("folders = %+v, want the symlinked directory", folders)
	}
	if folders[0].Path != link || folders[0].ResolvedPath != outside || folders[0].Bytes == 0 {
		t.Fatalf("folder = %+v, want configured link and resolved outside target", folders[0])
	}
}

func TestReadCustomDiskEntriesClassifiesSymlinkByResolvedMountPoint(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	link := filepath.Join(home, "mounted")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	mounts := []DiskMount{{Mount: outside, Source: "/dev/sdc1", FSType: "ext4"}}

	extra, folders := readCustomDiskEntries([]string{link}, mounts, home,
		map[string]struct{}{outside: {}}, nil, time.Now(), unix.Statfs)
	if len(folders) != 0 {
		t.Fatalf("folders = %+v, want the mount classified by its resolved target", folders)
	}
	if len(extra) != 1 || extra[0].Mount != outside {
		t.Fatalf("extra = %+v, want the resolved outside mount point", extra)
	}
}

func TestReadCustomDiskEntriesInvalidatesCacheWhenDirectoryBecomesMount(t *testing.T) {
	home := t.TempDir()
	data := filepath.Join(home, "data")
	writeDiskTestFile(t, filepath.Join(data, "file.bin"), 1<<20)
	cache := &DiskFolderCache{}
	base := time.Unix(1_700_000_000, 0)

	extra, folders := readCustomDiskEntries([]string{data}, nil, home, nil, cache, base, unix.Statfs)
	if len(extra) != 0 || len(folders) != 1 {
		t.Fatalf("initial extra = %+v folders = %+v, want one folder", extra, folders)
	}

	mounts := []DiskMount{{Mount: data, Source: "/dev/sdb1", FSType: "ext4"}}
	extra, folders = readCustomDiskEntries([]string{data}, mounts, home,
		map[string]struct{}{data: {}}, cache, base.Add(10*time.Second), unix.Statfs)
	if len(folders) != 0 {
		t.Fatalf("folders = %+v, want the cached folder invalidated by the new mount", folders)
	}
	if len(extra) != 1 || extra[0].Mount != data {
		t.Fatalf("extra = %+v, want the same path shown only as a mount", extra)
	}
}

func TestDiskFolderBytesReadsLargeDirectoryInBatches(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "many")
	writeDiskTestFile(t, filepath.Join(dir, "first.bin"), 512)
	for index := 0; index < 300; index++ {
		path := filepath.Join(dir, fmt.Sprintf("file-%03d.bin", index))
		if err := os.WriteFile(path, make([]byte, 512), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat dir: %v", err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	perFile := allocatedTestBytes(t, filepath.Join(dir, "first.bin"))
	budget := 10000
	got := diskFolderBytes(dir, uint64(stat.Dev), time.Time{}, &budget)
	if want := perFile * 301; got != want {
		t.Fatalf("folder bytes = %d, want %d across multiple ReadDir batches", got, want)
	}
}

func TestReadCustomDiskEntriesCachesForAMinute(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Projects")
	writeDiskTestFile(t, filepath.Join(dir, "first.bin"), 1<<20)
	cache := &DiskFolderCache{}
	base := time.Unix(1_700_000_000, 0)

	_, first := readCustomDiskEntries([]string{dir}, nil, home, nil, cache, base, unix.Statfs)
	if len(first) != 1 {
		t.Fatalf("folders = %+v, want one measured directory", first)
	}
	writeDiskTestFile(t, filepath.Join(dir, "second.bin"), 4<<20)

	_, cached := readCustomDiskEntries([]string{dir}, nil, home, nil, cache, base.Add(30*time.Second), unix.Statfs)
	if len(cached) != 1 || cached[0].Bytes != first[0].Bytes {
		t.Fatalf("cached folders = %+v, want the first %d-byte measurement", cached, first[0].Bytes)
	}

	_, rescanned := readCustomDiskEntries([]string{dir}, nil, home, nil, cache, base.Add(2*time.Minute), unix.Statfs)
	if len(rescanned) != 1 || rescanned[0].Bytes <= first[0].Bytes {
		t.Fatalf("rescanned folders = %+v, want the newly added file counted", rescanned)
	}
}

func TestReadCustomDiskEntriesEmptyFallsBackToHomeFolders(t *testing.T) {
	home := t.TempDir()
	writeDiskTestFile(t, filepath.Join(home, "Downloads", "big.bin"), 3<<20)
	writeDiskTestFile(t, filepath.Join(home, "Desktop", "mid.bin"), 2<<20)
	writeDiskTestFile(t, filepath.Join(home, "Games", "game.bin"), 1<<20)

	_, folders := readCustomDiskEntries(nil, nil, home, nil, nil, time.Now(), unix.Statfs)
	want := ReadHomeFolders(home, diskDefaultFolderLimit, 5*time.Second)
	if len(folders) != len(want) {
		t.Fatalf("folders = %+v, want the default home rows %+v", folders, want)
	}
	for index := range want {
		if folders[index].Name != want[index].Name || folders[index].Path != want[index].Path {
			t.Fatalf("folders = %+v, want the default home rows %+v", folders, want)
		}
	}
}

func TestDiskFolderNamesDisambiguateDuplicateBases(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	first := filepath.Join(root, "one", "app")
	second := filepath.Join(root, "two", "app")
	writeDiskTestFile(t, filepath.Join(first, "a.bin"), 1<<20)
	writeDiskTestFile(t, filepath.Join(second, "b.bin"), 2<<20)

	_, folders := readCustomDiskEntries([]string{first, second}, nil, home, nil, nil, time.Now(), unix.Statfs)
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want both duplicate-base directories", folders)
	}
	if folders[0].Name == folders[1].Name {
		t.Fatalf("names = %q/%q, want unique labels", folders[0].Name, folders[1].Name)
	}
	for _, folder := range folders {
		if folder.Name != first && folder.Name != second {
			t.Fatalf("name = %q, want a qualified path for a duplicate base", folder.Name)
		}
	}
}
