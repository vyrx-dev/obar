package system

import (
	"bufio"
	"io"
	"math/bits"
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
// draws. It parses /proc/mounts and calls statfs once per usable device, so
// even a machine with many btrfs subvolumes costs well under a millisecond.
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
	devices := make(map[string]*diskMountDevice)
	sources := make([]string, 0, 16)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := asciiFields(scanner.Text())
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
		device, ok := devices[source]
		if !ok {
			device = &diskMountDevice{source: source}
			devices[source] = device
			sources = append(sources, source)
		}
		device.addCandidate(mount, fstype)
	}

	list := make([]*diskMountDevice, 0, len(sources))
	for _, source := range sources {
		device := devices[source]
		device.sortCandidates()
		list = append(list, device)
	}
	// Put the devices in the card's display order before probing, so a limit
	// stops after the rows the owner would actually see.
	sortDiskDevices(list)

	result := make([]DiskMount, 0, len(list))
	for _, device := range list {
		entry, stats, ok := device.probe(statfs)
		if !ok {
			continue
		}
		total, used, avail, percentage, ok := diskMountReading(&stats)
		if !ok {
			continue
		}
		mount := entry.mount
		warning, critical := diskMountFlags(mount, total, avail, percentage)
		result = append(result, DiskMount{
			Source:     device.source,
			Mount:      mount,
			FSType:     entry.fstype,
			TotalBytes: total,
			UsedBytes:  used,
			AvailBytes: avail,
			Percent:    percentage,
			Warning:    warning,
			Critical:   critical,
		})
		if limit > 0 && len(result) >= limit {
			break
		}
	}

	sortDiskMounts(result)
	return result
}

// mountCandidate is one mount path of a backing device. Very often the path
// statfs can answer for is not the shortest alias: a bind mount may be stale
// while the original mount still resolves.
type mountCandidate struct {
	mount  string
	fstype string
}

type diskMountDevice struct {
	source     string
	candidates []mountCandidate
}

func (d *diskMountDevice) addCandidate(mount, fstype string) {
	for _, candidate := range d.candidates {
		if candidate.mount == mount {
			return
		}
	}
	d.candidates = append(d.candidates, mountCandidate{mount: mount, fstype: fstype})
}

// sortCandidates keeps "/" above "/boot", then the shortest path, then the
// lexicographically smaller one, so the probed path is the one the owner
// recognises.
func (d *diskMountDevice) sortCandidates() {
	sort.SliceStable(d.candidates, func(i, j int) bool {
		left, right := d.candidates[i].mount, d.candidates[j].mount
		leftOrder, rightOrder := diskMountOrder(left), diskMountOrder(right)
		if leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		if len(left) != len(right) {
			return len(left) < len(right)
		}
		return left < right
	})
}

// probe tries every alias of the device until one statfs succeeds and returns
// a usable block count. The card never drops a device just because its first
// alias is stale.
func (d *diskMountDevice) probe(statfs func(string, *unix.Statfs_t) error) (mountCandidate, unix.Statfs_t, bool) {
	for _, candidate := range d.candidates {
		var stats unix.Statfs_t
		if err := statfs(candidate.mount, &stats); err != nil {
			continue
		}
		if stats.Blocks == 0 || statfsUnit(&stats) == 0 {
			continue
		}
		return candidate, stats, true
	}
	return mountCandidate{}, unix.Statfs_t{}, false
}

// sortDiskDevices orders devices by the path the probe will try first.
func sortDiskDevices(devices []*diskMountDevice) {
	sort.SliceStable(devices, func(i, j int) bool {
		left, right := devices[i].candidates[0].mount, devices[j].candidates[0].mount
		leftOrder, rightOrder := diskMountOrder(left), diskMountOrder(right)
		if leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		return left < right
	})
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

// statfsUnit is the block unit statfs counted in. Linux fills Frsize
// (fragment size) for the space calculation; Bsize is the older fallback and
// what a few filesystems still report instead.
func statfsUnit(stats *unix.Statfs_t) uint64 {
	if stats.Frsize > 0 {
		return uint64(stats.Frsize)
	}
	if stats.Bsize > 0 {
		return uint64(stats.Bsize)
	}
	return 0
}

// diskMountReading sizes one statfs result. Every product is checked against
// uint64 wrap: a filesystem that reports an absurd block count is skipped
// rather than drawn as a negative-looking value.
func diskMountReading(stats *unix.Statfs_t) (total, used, avail uint64, percent int, ok bool) {
	unit := statfsUnit(stats)
	if stats.Blocks == 0 || unit == 0 {
		return 0, 0, 0, 0, false
	}
	bfree := stats.Bfree
	if bfree > stats.Blocks {
		bfree = stats.Blocks
	}
	total, ok = diskByteCount(stats.Blocks, unit)
	if !ok {
		return 0, 0, 0, 0, false
	}
	used, ok = diskByteCount(stats.Blocks-bfree, unit)
	if !ok {
		return 0, 0, 0, 0, false
	}
	avail, ok = diskByteCount(stats.Bavail, unit)
	if !ok {
		return 0, 0, 0, 0, false
	}
	percent, ok = diskPercent(stats.Blocks, stats.Bfree)
	if !ok {
		return 0, 0, 0, 0, false
	}
	return total, used, avail, percent, true
}

// diskByteCount multiplies a block count by its unit size and reports false
// when the result would wrap uint64.
func diskByteCount(blocks, unit uint64) (uint64, bool) {
	high, low := bits.Mul64(blocks, unit)
	if high != 0 {
		return 0, false
	}
	return low, true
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

// asciiFields splits a mount-table line on ASCII spaces and tabs only. The
// kernel never uses another separator, and unicode whitespace inside a path
// (U+00A0 in a removable disk's label) must stay part of that field.
func asciiFields(line string) []string {
	fields := make([]string, 0, 6)
	start := -1
	for index := 0; index < len(line); index++ {
		if line[index] == ' ' || line[index] == '\t' {
			if start >= 0 {
				fields = append(fields, line[start:index])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = index
		}
	}
	if start >= 0 {
		fields = append(fields, line[start:])
	}
	return fields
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
