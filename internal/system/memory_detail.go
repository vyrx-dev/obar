package system

import (
	"bufio"
	"errors"
	"io"
	"math"
	"math/bits"
	"os"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// The memory card reads its detail on demand, never from the shared 2 s tick:
// the idle path keeps its existing snapshot and this file adds no timer.
const (
	memInfoDetailPath = "/proc/meminfo"
	procDetailRoot    = "/proc"
	bytesPerKiB       = uint64(1024)
)

// ProcMem is one aggregated process row: every pid sharing a comm name sums
// into a single entry so a browser or an Electron app never repeats a row.
type ProcMem struct {
	Name  string
	Bytes uint64
}

// MemoryDetail is one on-demand memory reading for the card: bounded capacity,
// optional swap use and the largest resident processes.
type MemoryDetail struct {
	TotalBytes     uint64
	UsedBytes      uint64
	Percent        int
	SwapTotalBytes uint64
	SwapUsedBytes  uint64
	SwapPercent    int
	Top            []ProcMem
}

// ReadMemoryDetail samples /proc/meminfo and the resident set of every process.
// A missing or unreadable process is skipped; only a broken meminfo is fatal.
func ReadMemoryDetail(limit int) (MemoryDetail, error) {
	return readMemoryDetail(memInfoDetailPath, procDetailRoot, limit)
}

// readMemoryDetail takes the two paths so tests can supply a fixture tree.
func readMemoryDetail(memInfoPath, procRoot string, limit int) (MemoryDetail, error) {
	file, err := os.Open(memInfoPath)
	if err != nil {
		return MemoryDetail{}, err
	}
	defer file.Close()
	detail, err := parseMemoryDetail(file)
	if err != nil {
		return MemoryDetail{}, err
	}
	detail.Top = topProcessMemory(procRoot, limit)
	return detail, nil
}

// parseMemoryDetail reads the four /proc/meminfo values the card draws. Swap is
// optional because a swap-less kernel simply omits it, but both fields are
// required before a swap line is reported: a lone SwapTotal with a missing or
// malformed SwapFree must not read as 100% used.
func parseMemoryDetail(r io.Reader) (MemoryDetail, error) {
	var (
		detail                                        MemoryDetail
		totalKB, availableKB, swapTotalKB, swapFreeKB uint64
		hasTotal, hasAvailable                        bool
		hasSwapTotal, hasSwapFree                     bool
	)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, parseErr := strconv.ParseUint(fields[1], 10, 64)
		if parseErr != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB, hasTotal = value, true
		case "MemAvailable:":
			availableKB, hasAvailable = value, true
		case "SwapTotal:":
			swapTotalKB, hasSwapTotal = value, true
		case "SwapFree:":
			swapFreeKB, hasSwapFree = value, true
		}
	}
	if err := scanner.Err(); err != nil {
		return MemoryDetail{}, err
	}
	if !hasTotal || !hasAvailable || totalKB == 0 {
		return MemoryDetail{}, errors.New("MemTotal or MemAvailable missing")
	}
	if availableKB > totalKB {
		availableKB = totalKB
	}
	detail.TotalBytes = saturatingMul(totalKB, bytesPerKiB)
	detail.UsedBytes = saturatingMul(totalKB-availableKB, bytesPerKiB)
	detail.Percent = memoryDetailPercent(detail.UsedBytes, detail.TotalBytes)
	if hasSwapTotal && hasSwapFree {
		if swapFreeKB > swapTotalKB {
			swapFreeKB = swapTotalKB
		}
		detail.SwapTotalBytes = saturatingMul(swapTotalKB, bytesPerKiB)
		detail.SwapUsedBytes = saturatingMul(swapTotalKB-swapFreeKB, bytesPerKiB)
		detail.SwapPercent = memoryDetailPercent(detail.SwapUsedBytes, detail.SwapTotalBytes)
	}
	return detail, nil
}

// memoryDetailPercent floors used/total to 0..100 without overflowing the
// 128-bit product. A zero total is 0%.
func memoryDetailPercent(used, total uint64) int {
	if total == 0 || used == 0 {
		return 0
	}
	if used >= total {
		return 100
	}
	hi, lo := bits.Mul64(used, 100)
	// used < total keeps the quotient below 100, so the division cannot panic
	// and cannot exceed the card's range.
	quotient, _ := bits.Div64(hi, lo, total)
	if quotient > 100 {
		return 100
	}
	return int(quotient)
}

// saturatingMul multiplies two counters, pinning at MaxUint64 instead of
// wrapping when a hostile or broken fixture overflows.
func saturatingMul(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi != 0 {
		return math.MaxUint64
	}
	return lo
}

// saturatingAdd sums two counters, pinning at MaxUint64 on overflow.
func saturatingAdd(a, b uint64) uint64 {
	sum, carry := bits.Add64(a, b, 0)
	if carry != 0 {
		return math.MaxUint64
	}
	return sum
}

// topProcessMemory scans every numeric /proc entry, sums resident pages by comm
// name and returns the largest limit entries. Kernel threads (rss 0) and
// processes that vanish mid-scan are skipped. limit <= 0 yields no rows.
func topProcessMemory(root string, limit int) []ProcMem {
	if limit <= 0 {
		return nil
	}
	directory, err := os.Open(root)
	if err != nil {
		return nil
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return nil
	}
	pageSize := uint64(os.Getpagesize())
	totals := make(map[string]uint64)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil || pid <= 0 {
			continue
		}
		rssPages, comm, ok := readProcessUsage(root, name)
		if !ok || rssPages == 0 {
			continue
		}
		totals[comm] = saturatingAdd(totals[comm], saturatingMul(rssPages, pageSize))
	}
	if len(totals) == 0 {
		return nil
	}
	entries := make([]ProcMem, 0, len(totals))
	for name, bytes := range totals {
		entries = append(entries, ProcMem{Name: name, Bytes: bytes})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Bytes != entries[j].Bytes {
			return entries[i].Bytes > entries[j].Bytes
		}
		return entries[i].Name < entries[j].Name
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

// readProcessUsage opens the pid directory once and reads statm and comm
// through that descriptor, so both files describe the same process even if the
// pid is reused mid-scan. A vanished or unreadable entry is skipped.
func readProcessUsage(root, name string) (rssPages uint64, comm string, ok bool) {
	dirFD, err := unix.Open(root+"/"+name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, "", false
	}
	defer unix.Close(dirFD)

	statmFD, err := unix.Openat(dirFD, "statm", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, "", false
	}
	resident, statmErr := readStatmRSS(statmFD)
	unix.Close(statmFD)
	if statmErr != nil || resident == 0 {
		return 0, "", false
	}

	commFD, err := unix.Openat(dirFD, "comm", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, "", false
	}
	buffer := make([]byte, 4096)
	n, _ := unix.Read(commFD, buffer)
	unix.Close(commFD)
	if n <= 0 {
		return 0, "", false
	}
	comm = strings.TrimSpace(string(buffer[:n]))
	if comm == "" {
		return 0, "", false
	}
	return resident, comm, true
}

// readStatmRSS returns the resident page count from an open
// /proc/<pid>/statm. The file is "size resident shared text lib data dt", so
// the second field is RSS.
func readStatmRSS(fd int) (uint64, error) {
	buffer := make([]byte, 128)
	n, err := unix.Read(fd, buffer)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, errors.New("empty statm")
	}
	fields := strings.Fields(string(buffer[:n]))
	if len(fields) < 2 {
		return 0, errors.New("statm has too few fields")
	}
	resident, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0, err
	}
	return resident, nil
}
