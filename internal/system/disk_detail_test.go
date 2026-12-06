package system

import (
	"fmt"
	"strings"
	"testing"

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
