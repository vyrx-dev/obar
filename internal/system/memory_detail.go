package system

import (
	"bufio"
	"errors"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The memory card reads its detail on demand, never from the shared 2 s tick:
// the idle path keeps its existing snapshot and this file adds no timer.
const (
	memInfoDetailPath = "/proc/meminfo"
	procDetailRoot    = "/proc"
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
// optional because a swap-less kernel simply omits it.
func parseMemoryDetail(r io.Reader) (MemoryDetail, error) {
	var (
		detail                                        MemoryDetail
		totalKB, availableKB, swapTotalKB, swapFreeKB uint64
		hasTotal, hasAvailable                        bool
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
			swapTotalKB = value
		case "SwapFree:":
			swapFreeKB = value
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
	if swapFreeKB > swapTotalKB {
		swapFreeKB = swapTotalKB
	}
	detail.TotalBytes = totalKB * 1024
	detail.UsedBytes = (totalKB - availableKB) * 1024
	detail.Percent = memoryDetailPercent(detail.UsedBytes, detail.TotalBytes)
	detail.SwapTotalBytes = swapTotalKB * 1024
	detail.SwapUsedBytes = (swapTotalKB - swapFreeKB) * 1024
	detail.SwapPercent = memoryDetailPercent(detail.SwapUsedBytes, detail.SwapTotalBytes)
	return detail, nil
}

// memoryDetailPercent floors used/total to 0..100. A zero total is 0%.
func memoryDetailPercent(used, total uint64) int {
	if total == 0 || used == 0 {
		return 0
	}
	if used >= total {
		return 100
	}
	return int(used * 100 / total)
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
	buffer := make([]byte, 4096)
	totals := make(map[string]uint64)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil || pid <= 0 {
			continue
		}
		rssPages, err := readProcessRSS(root + "/" + name + "/statm")
		if err != nil || rssPages == 0 {
			continue
		}
		comm := strings.TrimSpace(string(readProcFile(root+"/"+name+"/comm", buffer)))
		if comm == "" {
			continue
		}
		totals[comm] += rssPages * pageSize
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

// readProcessRSS returns the resident page count from /proc/<pid>/statm. The
// file is "size resident shared text lib data dt", so the second field is RSS.
func readProcessRSS(path string) (uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return 0, err
		}
		return 0, errors.New("empty statm")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 2 {
		return 0, errors.New("statm has too few fields")
	}
	resident, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0, err
	}
	return resident, nil
}
