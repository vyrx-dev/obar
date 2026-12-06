package system

import (
	"bufio"
	"io"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

// procMountsPath is the kernel's live mount table. It is parsed on demand when
// the disk card opens; the idle tick never touches it.
const procMountsPath = "/proc/mounts"

// DiskMount is one real storage mount and its statfs reading. The disk card
// only needs a bounded 0..100 ratio, so it is read and thrown away rather than
// cached in the idle snapshot.
type DiskMount struct {
	Source     string
	Mount      string
	FSType     string
	TotalBytes uint64
	UsedBytes  uint64
	AvailBytes uint64
	Percent    int
	Warning    bool
	Critical   bool
}

// diskVirtualFSTypes are pseudo or image filesystems that are not real
// storage even when a /dev/ source is printed. Everything here is read-only
// bookkeeping, not space the owner can reclaim.
var diskVirtualFSTypes = map[string]bool{
	"tmpfs":           true,
	"devtmpfs":        true,
	"squashfs":        true,
	"overlay":         true,
	"efivarfs":        true,
	"proc":            true,
	"sysfs":           true,
	"cgroup":          true,
	"cgroup2":         true,
	"autofs":          true,
	"debugfs":         true,
	"tracefs":         true,
	"securityfs":      true,
	"pstore":          true,
	"mqueue":          true,
	"hugetlbfs":       true,
	"ramfs":           true,
	"rpc_pipefs":      true,
	"nsfs":            true,
	"bpf":             true,
	"binfmt_misc":     true,
	"configfs":        true,
	"fusectl":         true,
	"fuse.gvfsd-fuse": true,
	"fuse.portal":     true,
}

// ReadDiskMounts returns the bounded list of real storage mounts the disk card
// draws. It parses /proc/mounts and calls statfs once per deduplicated mount,
// so even a machine with many btrfs subvolumes costs well under a millisecond.
// A missing or unreadable mount table is an empty card, never an error: the
// card is read-only and must not fail just because a stale mount vanished.
func ReadDiskMounts(limit int) []DiskMount {
	file, err := os.Open(procMountsPath)
	if err != nil {
		return nil
	}
	defer file.Close()
	return parseDiskMounts(file, limit, unix.Statfs)
}

// parseDiskMounts is the deterministic core of ReadDiskMounts: it takes the
// mount table and the statfs syscall so tests can supply both.
func parseDiskMounts(r io.Reader, limit int, statfs func(string, *unix.Statfs_t) error) []DiskMount {
	if statfs == nil {
		return nil
	}
	mounts := make(map[string]mountEntry)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		source := unescapeMountPath(fields[0])
		mount := unescapeMountPath(fields[1])
		fstype := fields[2]
		// A real block device is the only thing the card can size. The
		// pseudo filesystem list catches images and devtmpfs that still
		// print a /dev/ source.
		if !strings.HasPrefix(source, "/dev/") || diskVirtualFSTypes[fstype] {
			continue
		}
		// btrfs presents /, /nix and /home as three mounts of one device.
		// Keeping the shortest path (and "/" above all) collapses them to
		// the one row the owner recognises.
		current, ok := mounts[source]
		if !ok || preferDiskMount(mount, current.mount) {
			mounts[source] = mountEntry{source: source, mount: mount, fstype: fstype}
		}
	}

	entries := make([]mountEntry, 0, len(mounts))
	for _, entry := range mounts {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].mount < entries[j].mount })

	result := make([]DiskMount, 0, len(entries))
	for _, entry := range entries {
		mount := entry.mount
		var stats unix.Statfs_t
		if err := statfs(mount, &stats); err != nil {
			continue
		}
		if stats.Blocks == 0 || stats.Bsize <= 0 {
			continue
		}
		blockSize := uint64(stats.Bsize)
		bfree := stats.Bfree
		if bfree > stats.Blocks {
			bfree = stats.Blocks
		}
		total := stats.Blocks * blockSize
		used := (stats.Blocks - bfree) * blockSize
		avail := stats.Bavail * blockSize
		percentage, ok := diskPercent(stats.Blocks, stats.Bfree)
		if !ok {
			continue
		}
		warning, critical := diskMountFlags(mount, total, avail, percentage)
		result = append(result, DiskMount{
			Source:     entry.source,
			Mount:      mount,
			FSType:     entry.fstype,
			TotalBytes: total,
			UsedBytes:  used,
			AvailBytes: avail,
			Percent:    percentage,
			Warning:    warning,
			Critical:   critical,
		})
	}

	sortDiskMounts(result)
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}

type mountEntry struct {
	source string
	mount  string
	fstype string
}

// preferDiskMount reports whether candidate should replace existing for the
// same backing device. "/" always wins, then the shortest path, then the
// lexicographically smaller one.
func preferDiskMount(candidate, existing string) bool {
	if existing == "/" {
		return false
	}
	if candidate == "/" {
		return true
	}
	if len(candidate) != len(existing) {
		return len(candidate) < len(existing)
	}
	return candidate < existing
}

// diskMountOrder ranks the mounts the card always keeps at the top: the root
// filesystem first, then the boot partition that fills up before a NixOS
// rebuild fails. Every other mount follows alphabetically.
func diskMountOrder(mount string) int {
	switch mount {
	case "/":
		return 0
	case "/boot":
		return 1
	default:
		return 2
	}
}

func sortDiskMounts(mounts []DiskMount) {
	sort.Slice(mounts, func(i, j int) bool {
		left, right := diskMountOrder(mounts[i].Mount), diskMountOrder(mounts[j].Mount)
		if left != right {
			return left < right
		}
		return mounts[i].Mount < mounts[j].Mount
	})
}

// diskMountFlags turns a full ratio plus absolute free space into the card's
// two warning levels. The /boot thresholds are intentionally tight: a NixOS
// generation needs roughly one kernel plus initrd, and running out there
// breaks the next rebuild instead of merely a download.
func diskMountFlags(mount string, total, avail uint64, percent int) (warning, critical bool) {
	const (
		gib          = uint64(1) << 30
		mib          = uint64(1) << 20
		largeDisk    = 20 * gib
		criticalFree = 5 * gib
		warningFree  = 15 * gib
		bootCritical = 80 * mib
		bootWarning  = 150 * mib
	)
	critical = percent >= 92 ||
		(total >= largeDisk && avail < criticalFree) ||
		(mount == "/boot" && avail < bootCritical)
	if critical {
		return false, true
	}
	warning = percent >= 85 ||
		(total >= largeDisk && avail < warningFree) ||
		(mount == "/boot" && avail < bootWarning)
	return warning, false
}

// unescapeMountPath decodes the octal escapes /proc/mounts uses for space, tab
// and newline (\040, \011, \012) plus a literal backslash (\134).
func unescapeMountPath(path string) string {
	if !strings.ContainsRune(path, '\\') {
		return path
	}
	var builder strings.Builder
	builder.Grow(len(path))
	for i := 0; i < len(path); i++ {
		if path[i] != '\\' || i+3 >= len(path) {
			builder.WriteByte(path[i])
			continue
		}
		value := 0
		valid := true
		for j := i + 1; j <= i+3; j++ {
			digit := path[j]
			if digit < '0' || digit > '7' {
				valid = false
				break
			}
			value = value*8 + int(digit-'0')
		}
		if !valid || value > 0xff {
			builder.WriteByte(path[i])
			continue
		}
		builder.WriteByte(byte(value))
		i += 3
	}
	return builder.String()
}
