package system

import (
	"bufio"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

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
	// FSID identifies the filesystem pool behind the mount. It survives btrfs
	// subvolumes, which can carry distinct st_dev values while still sharing
	// one pool. HasFSID is false when statfs reported the all-zero id.
	FSID     [2]int32
	HasFSID  bool
	Warning  bool
	Critical bool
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

// mountEntry is one trusted row of the live mount table: the device column and
// the mount point it backs. It is kept undeduplicated so a folder mount
// (/home on the root device) still resolves to its pool after the device list
// has collapsed the subvolumes into one row.
type mountEntry struct {
	mount  string
	source string
}

// diskRealMountSource reports whether a /proc/mounts row describes real storage
// the card can size and attribute. A pseudo filesystem is dropped even when it
// prints a /dev/ source.
func diskRealMountSource(source, fstype string) bool {
	return strings.HasPrefix(source, "/dev/") && !diskVirtualFSTypes[fstype]
}

// readMountEntries parses the live mount table into the raw source lookup used
// to attribute a folder to a storage pool. A missing table is no lookup at all,
// never an error.
func readMountEntries() []mountEntry {
	file, err := os.Open(procMountsPath)
	if err != nil {
		return nil
	}
	defer file.Close()
	return parseMountEntries(file)
}

// parseMountEntries is the testable core of readMountEntries. Excluded and
// pseudo-mounts are kept with an empty source so a tmpfs or bind-overmount
// shadows its parent device instead of inheriting it during prefix lookup.
func parseMountEntries(r io.Reader) []mountEntry {
	entries := make([]mountEntry, 0, 16)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := asciiFields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		source := unescapeMountPath(fields[0])
		if !diskRealMountSource(source, fields[2]) {
			source = ""
		}
		entries = append(entries, mountEntry{
			mount:  unescapeMountPath(fields[1]),
			source: source,
		})
	}
	return entries
}

// mountSourceForPath finds the device that backs path through the longest
// mounting prefix, matching on path-component boundaries so "/homework" never
// resolves to a "/home" mount. An empty path, no matching mount, or a deeper
// pseudo-mount returns "".
func mountSourceForPath(path string, entries []mountEntry) string {
	if path == "" {
		return ""
	}
	path = filepath.Clean(path)
	source := ""
	longest := -1
	for _, entry := range entries {
		if entry.mount == "" {
			continue
		}
		mount := filepath.Clean(entry.mount)
		if path != mount && !strings.HasPrefix(path, strings.TrimSuffix(mount, "/")+"/") {
			continue
		}
		if len(mount) >= longest {
			source, longest = entry.source, len(mount)
		}
	}
	return source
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
		if !diskRealMountSource(source, fstype) {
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
		fsid := diskStatFSID(&stats)
		result = append(result, DiskMount{
			Source:     device.source,
			Mount:      mount,
			FSType:     entry.fstype,
			TotalBytes: total,
			UsedBytes:  used,
			AvailBytes: avail,
			Percent:    percentage,
			FSID:       fsid,
			HasFSID:    fsid != [2]int32{},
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

// diskStatFSID copies the kernel filesystem id into a comparable value. Every
// btrfs subvolume on one pool shares it, while a separate partition or drive
// does not.
func diskStatFSID(stats *unix.Statfs_t) [2]int32 {
	return [2]int32{stats.Fsid.Val[0], stats.Fsid.Val[1]}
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

// DiskFolder is one measured directory, either a default home folder or one
// from settings.diskPaths, and the disk space its tree actually occupies. A
// folder scan is slow by nature, so the disk card caches these rows and never
// walks while it is closed.
type DiskFolder struct {
	Name  string
	Path  string
	Bytes uint64
	// ResolvedPath is Path after filepath.EvalSymlinks, when the caller
	// resolved it. It keeps nested-folder ancestry accurate across symlink
	// aliases while Path and Name stay derived from the configured value.
	ResolvedPath string
	// Source is the /proc/mounts device backing the folder, resolved through
	// its longest mount prefix. It survives btrfs subvolumes, whose statfs ids
	// differ per subvolume while the pool stays one device; empty when the
	// folder lives on a pseudo filesystem the card cannot attribute.
	Source string
	// FSID identifies the filesystem holding this folder, so the disk card can
	// keep a separate /home partition or an external ~/Games drive out of the
	// root pool's meter. HasFSID is false when statfs reported the all-zero id.
	FSID    [2]int32
	HasFSID bool
}

// diskHomeFolderNames is the fixed set the card asks about. Downloads leads
// the candidate list because it is usually the largest; the result order comes
// from the measured sizes, not from this list.
var diskHomeFolderNames = []string{
	"Downloads",
	"Desktop",
	"Games",
	"Music",
	"Pictures",
	"Videos",
	"Documents",
}

// diskFolderEntryBudget bounds one whole readHomeFolders call, so a
// pathological tree can never keep the probe spinning.
const diskFolderEntryBudget = 200000

// ReadHomeFolders measures the largest home folders, largest first. The walk
// stays on the root filesystem and bails out at timeout, so a mounted network
// share or a runaway tree can never hang the bar. A missing or empty folder is
// omitted rather than drawn as a zero row.
func ReadHomeFolders(home string, limit int, timeout time.Duration) []DiskFolder {
	return readHomeFolders(home, limit, timeout, diskFolderEntryBudget)
}

// readHomeFolders is the testable core: budget is the remaining entry count.
func readHomeFolders(home string, limit int, timeout time.Duration, budget int) []DiskFolder {
	if home == "" || budget <= 0 {
		return nil
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	entries := readMountEntries()
	resolvedHome := home
	if resolved, err := filepath.EvalSymlinks(home); err == nil && resolved != "" {
		resolvedHome = resolved
	}
	folders := make([]DiskFolder, 0, len(diskHomeFolderNames))
	for _, name := range diskHomeFolderNames {
		if diskScanExpired(deadline) || budget <= 0 {
			break
		}
		path := filepath.Join(home, name)
		// Lstat keeps a symlinked root out of the scan: following it could
		// leave the home filesystem or loop, and the card is only a summary.
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			continue
		}
		// One instant statfs per folder root ties the folder to its pool: a
		// btrfs subvolume under the root shares the id, a separate /home
		// partition or an external ~/Games drive does not.
		fsid := [2]int32{}
		var fsStats unix.Statfs_t
		if err := unix.Statfs(path, &fsStats); err == nil {
			fsid = diskStatFSID(&fsStats)
		}
		bytes := diskFolderBytes(path, uint64(stat.Dev), deadline, &budget)
		if bytes == 0 {
			continue
		}
		resolvedPath := filepath.Join(resolvedHome, name)
		folders = append(folders, DiskFolder{
			Name:         name,
			Path:         path,
			ResolvedPath: resolvedPath,
			Bytes:        bytes,
			Source:       mountSourceForPath(resolvedPath, entries),
			FSID:         fsid,
			HasFSID:      fsid != [2]int32{},
		})
	}
	sortDiskFolders(folders)
	if limit > 0 && len(folders) > limit {
		folders = folders[:limit]
	}
	if len(folders) == 0 {
		return nil
	}
	return folders
}

// diskCustomEntryBudget bounds one whole custom-directory scan across every
// configured directory, so even a long list of huge trees cannot keep the
// probe spinning.
const diskCustomEntryBudget = 250000

// diskCustomScanTimeout bounds the custom-directory walk across every path.
const diskCustomScanTimeout = 2 * time.Second

// diskCustomCacheTTL matches the card's existing folder floor, so reopening a
// card within a minute never repeats a custom-directory walk.
const diskCustomCacheTTL = 60 * time.Second

// diskDefaultFolderLimit keeps the card's original six home rows when
// settings.diskPaths is empty.
const diskDefaultFolderLimit = 6

// DiskFolderCache keeps the last custom-directory measurement so reopening the
// disk card does not walk the same trees again. The zero value is ready.
type DiskFolderCache struct {
	mu      sync.Mutex
	key     string
	at      time.Time
	folders []DiskFolder
}

func (c *DiskFolderCache) lookup(key string, now time.Time) ([]DiskFolder, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != key || now.Before(c.at) || now.Sub(c.at) >= diskCustomCacheTTL {
		return nil, false
	}
	if len(c.folders) == 0 {
		return nil, true
	}
	folders := make([]DiskFolder, len(c.folders))
	copy(folders, c.folders)
	return folders, true
}

func (c *DiskFolderCache) store(key string, folders []DiskFolder, now time.Time) {
	if c == nil {
		return
	}
	var stored []DiskFolder
	if len(folders) > 0 {
		stored = make([]DiskFolder, len(folders))
		copy(stored, folders)
	}
	c.mu.Lock()
	c.key, c.at, c.folders = key, now, stored
	c.mu.Unlock()
}

// diskCustomDir is one configured directory after its symlink and device have
// been resolved, kept so the walk does not stat the root twice. Path stays the
// configured value for the card label; Resolved is the canonical target used
// for the walk, mount classification and nesting checks.
type diskCustomDir struct {
	path     string
	resolved string
	dev      uint64
	fsid     [2]int32
}

// diskMountMeta is the mount-table identity of one custom mount point.
type diskMountMeta struct {
	source string
	fstype string
}

// ExpandDiskPath expands a leading ~ or ~/ against home, cleans the result and
// rejects relative paths. An empty or untranslatable value returns "".
func ExpandDiskPath(raw, home string) string {
	path := strings.TrimSpace(raw)
	if path == "" {
		return ""
	}
	switch {
	case path == "~":
		if home == "" {
			return ""
		}
		path = home
	case strings.HasPrefix(path, "~/"):
		if home == "" {
			return ""
		}
		path = filepath.Join(home, path[2:])
	case !strings.HasPrefix(path, "/"):
		return ""
	}
	path = filepath.Clean(path)
	if path == "." || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

// ReadCustomDiskEntries resolves the owner's settings.diskPaths into instant
// mount meters and measured directory rows. Mount points answer with one
// statfs; directories are walked with the shared bounded walker and cached for
// a minute. A missing, unreadable or non-directory path is skipped without
// affecting the others. Empty paths fall back to the default home folders.
func ReadCustomDiskEntries(paths []string, mounts []DiskMount, cache *DiskFolderCache, now time.Time) (extraMounts []DiskMount, folders []DiskFolder) {
	home, _ := os.UserHomeDir()
	known := diskMountPointSet(mounts)
	addProcDiskMountPoints(known)
	return readCustomDiskEntries(paths, mounts, home, known, cache, now, unix.Statfs)
}

// readCustomDiskEntries is the testable core: home, the known mount-point set
// and statfs are supplied by the caller.
func readCustomDiskEntries(paths []string, mounts []DiskMount, home string, known map[string]struct{}, cache *DiskFolderCache, now time.Time, statfs func(string, *unix.Statfs_t) error) ([]DiskMount, []DiskFolder) {
	if len(paths) == 0 {
		key := "default\x00" + home
		if folders, ok := cache.lookup(key, now); ok {
			return nil, folders
		}
		folders := readHomeFolders(home, diskDefaultFolderLimit, diskCustomScanTimeout, diskFolderEntryBudget)
		cache.store(key, folders, now)
		return nil, folders
	}

	expanded := normalizeDiskPaths(paths, home)
	if len(expanded) == 0 {
		return nil, nil
	}
	mountByPath := diskMountMetaLookup(mounts)
	entries := readMountEntries()

	extraMounts := make([]DiskMount, 0, len(expanded))
	dirs := make([]diskCustomDir, 0, len(expanded))
	configuredDirs := make([]string, 0, len(expanded))
	resolvedDirs := make([]string, 0, len(expanded))
	seenMounts := make(map[string]bool, len(expanded))
	seenDirs := make(map[string]bool, len(expanded))
	for _, path := range expanded {
		// Resolution comes first: "/" through any alias is still the hero row,
		// and a mount alias must be compared by its real path.
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		resolved = filepath.Clean(resolved)
		if resolved == "/" {
			continue
		}
		dir, ok := diskCustomDirInfo(path, resolved, statfs)
		if !ok {
			continue
		}
		if diskCustomIsMount(resolved, known) {
			if seenMounts[resolved] {
				continue
			}
			seenMounts[resolved] = true
			meta := mountByPath[resolved]
			if meta.source == "" {
				meta.source = mountSourceForPath(resolved, entries)
			}
			if mount, ok := diskCustomMountEntry(resolved, meta, statfs); ok {
				extraMounts = append(extraMounts, mount)
			}
			continue
		}
		if seenDirs[resolved] {
			continue
		}
		seenDirs[resolved] = true
		dirs = append(dirs, dir)
		configuredDirs = append(configuredDirs, path)
		resolvedDirs = append(resolvedDirs, resolved)
	}

	// The cache is keyed by the configured paths and by the currently non-mount
	// resolved directories. If a drive is mounted over one of them, its
	// resolved path leaves this list and the old folder measurement can never
	// coexist with the new mount meter.
	key := "custom\x00" + home + "\x00" +
		strings.Join(configuredDirs, "\x00") + "\x00" + strings.Join(resolvedDirs, "\x00")
	if folders, ok := cache.lookup(key, now); ok {
		return extraMounts, folders
	}

	folders := make([]DiskFolder, 0, len(dirs))
	var deadline time.Time
	if diskCustomScanTimeout > 0 {
		deadline = time.Now().Add(diskCustomScanTimeout)
	}
	budget := diskCustomEntryBudget
	for _, dir := range dirs {
		if diskScanExpired(deadline) || budget <= 0 {
			break
		}
		bytes := diskFolderBytes(dir.resolved, dir.dev, deadline, &budget)
		if bytes == 0 {
			continue
		}
		folders = append(folders, DiskFolder{
			Path:         dir.path,
			ResolvedPath: dir.resolved,
			Bytes:        bytes,
			Source:       mountSourceForPath(dir.resolved, entries),
			FSID:         dir.fsid,
			HasFSID:      dir.fsid != [2]int32{},
		})
	}
	diskAssignFolderNames(folders, home)
	sortDiskFolders(folders)
	cache.store(key, folders, now)
	return extraMounts, folders
}

// normalizeDiskPaths expands every configured path and drops duplicates while
// preserving the owner's order.
func normalizeDiskPaths(paths []string, home string) []string {
	seen := make(map[string]bool, len(paths))
	list := make([]string, 0, len(paths))
	for _, raw := range paths {
		path := ExpandDiskPath(raw, home)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		list = append(list, path)
	}
	return list
}

// diskCustomDirInfo verifies one already-resolved path and reads its device and
// filesystem id. A missing or non-directory target returns false.
func diskCustomDirInfo(path, resolved string, statfs func(string, *unix.Statfs_t) error) (diskCustomDir, bool) {
	info, err := os.Lstat(resolved)
	if err != nil || !info.IsDir() {
		return diskCustomDir{}, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return diskCustomDir{}, false
	}
	dir := diskCustomDir{path: path, resolved: resolved, dev: uint64(stat.Dev)}
	if statfs != nil {
		var stats unix.Statfs_t
		if err := statfs(resolved, &stats); err == nil {
			dir.fsid = diskStatFSID(&stats)
		}
	}
	return dir, true
}

// diskCustomIsMount reports whether path is a real mount point: an entry in the
// live mount table, or a directory whose device differs from its parent's.
func diskCustomIsMount(path string, known map[string]struct{}) bool {
	if path == "/" {
		return true
	}
	if _, ok := known[path]; ok {
		return true
	}
	dev, ok := diskPathDevice(path)
	if !ok {
		return false
	}
	parentDev, ok := diskPathDevice(filepath.Dir(path))
	if !ok {
		return false
	}
	return dev != parentDev
}

func diskPathDevice(path string) (uint64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(stat.Dev), true
}

// diskCustomMountEntry sizes one configured mount point with a single statfs.
func diskCustomMountEntry(path string, meta diskMountMeta, statfs func(string, *unix.Statfs_t) error) (DiskMount, bool) {
	if statfs == nil {
		return DiskMount{}, false
	}
	var stats unix.Statfs_t
	if err := statfs(path, &stats); err != nil {
		return DiskMount{}, false
	}
	if stats.Blocks == 0 {
		return DiskMount{}, false
	}
	total, used, avail, percent, ok := diskMountReading(&stats)
	if !ok {
		return DiskMount{}, false
	}
	warning, critical := diskMountFlags(path, total, avail, percent)
	fsid := diskStatFSID(&stats)
	return DiskMount{
		Source:     meta.source,
		Mount:      path,
		FSType:     meta.fstype,
		TotalBytes: total,
		UsedBytes:  used,
		AvailBytes: avail,
		Percent:    percent,
		FSID:       fsid,
		HasFSID:    fsid != [2]int32{},
		Warning:    warning,
		Critical:   critical,
	}, true
}

// diskMountPointSet collects the mount points the card already probed.
func diskMountPointSet(mounts []DiskMount) map[string]struct{} {
	points := make(map[string]struct{}, len(mounts)+16)
	for _, mount := range mounts {
		if mount.Mount == "" {
			continue
		}
		points[filepath.Clean(mount.Mount)] = struct{}{}
	}
	return points
}

// addProcDiskMountPoints folds the full /proc/mounts table into the set, so a
// bind mount or a tmpfs the fixed mount scan ignores still counts as one.
func addProcDiskMountPoints(points map[string]struct{}) {
	file, err := os.Open(procMountsPath)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := asciiFields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		points[filepath.Clean(unescapeMountPath(fields[1]))] = struct{}{}
	}
}

func diskMountMetaLookup(mounts []DiskMount) map[string]diskMountMeta {
	meta := make(map[string]diskMountMeta, len(mounts))
	for _, mount := range mounts {
		if mount.Mount == "" {
			continue
		}
		meta[filepath.Clean(mount.Mount)] = diskMountMeta{source: mount.Source, fstype: mount.FSType}
	}
	return meta
}

// diskAssignFolderNames gives every measured directory a short, unique label:
// a home-relative path when possible, otherwise the base name. Duplicate base
// names are qualified so the meter's colour map never collides.
func diskAssignFolderNames(folders []DiskFolder, home string) {
	if len(folders) == 0 {
		return
	}
	names := make(map[string]int, len(folders))
	for index := range folders {
		folders[index].Name = diskFolderName(folders[index].Path, home)
		names[folders[index].Name]++
	}
	for index := range folders {
		if names[folders[index].Name] > 1 {
			folders[index].Name = diskFolderQualifiedName(folders[index].Path, home)
		}
	}
}

func diskFolderName(path, home string) string {
	if home != "" {
		if path == home {
			return "~"
		}
		if rel, ok := diskHomeRelative(path, home); ok {
			return rel
		}
	}
	return filepath.Base(path)
}

func diskFolderQualifiedName(path, home string) string {
	if home != "" {
		if path == home {
			return "~"
		}
		if rel, ok := diskHomeRelative(path, home); ok {
			return "~/" + rel
		}
	}
	return path
}

// diskHomeRelative returns path relative to home when it is a descendant, and
// never a ".." escape.
func diskHomeRelative(path, home string) (string, bool) {
	rel, err := filepath.Rel(home, path)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return "", false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// diskFileKey identifies one inode so a hardlinked file is counted once.
type diskFileKey struct {
	dev uint64
	ino uint64
}

// diskFolderReadBatch bounds one ReadDir allocation. A directory with a
// million entries is consumed in 256-entry slices, so the walker can stop on
// its shared budget or deadline without the runtime reading and sorting the
// whole directory first.
const diskFolderReadBatch = 256

// diskFolderBytes sums the allocated blocks of one folder tree. It never
// crosses to another device, never follows a symlink, and stops at the shared
// deadline or entry budget.
func diskFolderBytes(root string, dev uint64, deadline time.Time, budget *int) uint64 {
	if budget == nil || *budget <= 0 {
		return 0
	}
	// The walker's root counts as one visited entry, matching the old WalkDir
	// budget so a caller-supplied one-entry budget still stops immediately.
	*budget--
	var total uint64
	var seen map[diskFileKey]struct{}
	stack := []string{root}
	for len(stack) > 0 {
		if diskScanExpired(deadline) || *budget <= 0 {
			break
		}
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if diskFolderDirBytes(dir, dev, deadline, budget, &total, &seen, &stack) {
			break
		}
	}
	return total
}

// openWalkDir opens dir without following a trailing symlink or blocking on a
// replacement FIFO, and confirms the opened directory still lives on dev.
func openWalkDir(dir string, dev uint64) (*os.File, error) {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || uint64(st.Dev) != dev {
		_ = unix.Close(fd)
		if err != nil {
			return nil, err
		}
		return nil, syscall.EXDEV
	}
	return os.NewFile(uintptr(fd), dir), nil
}

// diskFolderDirBytes reads one directory in bounded batches and reports true
// when the shared budget or deadline ended the whole walk.
func diskFolderDirBytes(dir string, dev uint64, deadline time.Time, budget *int, total *uint64, seen *map[diskFileKey]struct{}, stack *[]string) bool {
	handle, err := openWalkDir(dir, dev)
	if err != nil {
		return false
	}
	defer handle.Close()
	dirFD := int(handle.Fd())
	for {
		if diskScanExpired(deadline) || *budget <= 0 {
			return true
		}
		entries, readErr := handle.ReadDir(diskFolderReadBatch)
		for _, entry := range entries {
			if diskScanExpired(deadline) || *budget <= 0 {
				return true
			}
			*budget--
			name := entry.Name()
			// Fstatat with AT_SYMLINK_NOFOLLOW inspects each entry relative to
			// the open directory descriptor and never follows symlinks.
			var stat unix.Stat_t
			if err := unix.Fstatat(dirFD, name, &stat, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				continue
			}
			if uint64(stat.Dev) != dev {
				continue
			}
			fileType := stat.Mode & unix.S_IFMT
			if fileType == unix.S_IFDIR {
				*stack = append(*stack, filepath.Join(dir, name))
				continue
			}
			if fileType != unix.S_IFREG {
				continue
			}
			if stat.Nlink > 1 {
				key := diskFileKey{dev: uint64(stat.Dev), ino: uint64(stat.Ino)}
				if *seen == nil {
					*seen = make(map[diskFileKey]struct{})
				}
				if _, duplicate := (*seen)[key]; duplicate {
					continue
				}
				(*seen)[key] = struct{}{}
			}
			var bytes uint64
			if stat.Blocks > 0 {
				value, ok := diskByteCount(uint64(stat.Blocks), 512)
				if !ok {
					continue
				}
				bytes = value
			} else if stat.Size > 0 {
				bytes = uint64(stat.Size)
			}
			*total = diskSaturatingAdd(*total, bytes)
		}
		if readErr != nil {
			return false
		}
	}
}

// diskScanExpired reports whether the shared scan deadline has passed. A zero
// deadline means the caller asked for no limit.
func diskScanExpired(deadline time.Time) bool {
	return !deadline.IsZero() && !time.Now().Before(deadline)
}

// diskSaturatingAdd never wraps: an absurd total pins at the uint64 maximum
// instead of looking small.
func diskSaturatingAdd(total, add uint64) uint64 {
	sum, carry := bits.Add64(total, add, 0)
	if carry != 0 {
		return ^uint64(0)
	}
	return sum
}

// sortDiskFolders orders by measured size, largest first, with the folder name
// breaking ties.
func sortDiskFolders(folders []DiskFolder) {
	sort.Slice(folders, func(i, j int) bool {
		if folders[i].Bytes != folders[j].Bytes {
			return folders[i].Bytes > folders[j].Bytes
		}
		return folders[i].Name < folders[j].Name
	})
}
