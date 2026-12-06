package system

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	testGiB = uint64(1024 * 1024 * 1024)
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeTestProcess(t *testing.T, root, pid string, rssPages uint64, comm string) {
	t.Helper()
	writeTestFile(t, filepath.Join(root, pid, "statm"),
		fmt.Sprintf("%d %d 0 0 0 0 0\n", rssPages+1, rssPages))
	writeTestFile(t, filepath.Join(root, pid, "comm"), comm+"\n")
}

func TestParseMemoryDetailWithoutSwap(t *testing.T) {
	detail, err := parseMemoryDetail(strings.NewReader("MemTotal:       8388608 kB\nMemAvailable:   3145728 kB\n"))
	if err != nil {
		t.Fatalf("parseMemoryDetail: %v", err)
	}
	if detail.TotalBytes != 8*testGiB {
		t.Errorf("TotalBytes = %d, want %d", detail.TotalBytes, 8*testGiB)
	}
	if detail.UsedBytes != 5*testGiB {
		t.Errorf("UsedBytes = %d, want %d", detail.UsedBytes, 5*testGiB)
	}
	if detail.Percent != 62 {
		t.Errorf("Percent = %d, want 62", detail.Percent)
	}
	if detail.SwapTotalBytes != 0 || detail.SwapUsedBytes != 0 || detail.SwapPercent != 0 {
		t.Errorf("swap = %d/%d %d%%, want zero", detail.SwapUsedBytes, detail.SwapTotalBytes, detail.SwapPercent)
	}
}

func TestParseMemoryDetailWithSwap(t *testing.T) {
	detail, err := parseMemoryDetail(strings.NewReader(
		"MemTotal:       16777216 kB\n" +
			"MemAvailable:    8388608 kB\n" +
			"SwapTotal:       2097152 kB\n" +
			"SwapFree:         524288 kB\n"))
	if err != nil {
		t.Fatalf("parseMemoryDetail: %v", err)
	}
	if detail.SwapTotalBytes != 2*testGiB {
		t.Errorf("SwapTotalBytes = %d, want %d", detail.SwapTotalBytes, 2*testGiB)
	}
	if detail.SwapUsedBytes != 3*testGiB/2 {
		t.Errorf("SwapUsedBytes = %d, want %d", detail.SwapUsedBytes, 3*testGiB/2)
	}
	if detail.SwapPercent != 75 {
		t.Errorf("SwapPercent = %d, want 75", detail.SwapPercent)
	}
}

func TestParseMemoryDetailClampsOddValues(t *testing.T) {
	detail, err := parseMemoryDetail(strings.NewReader(
		"MemTotal:        1048576 kB\n" +
			"MemAvailable:    2097152 kB\n" +
			"SwapTotal:        262144 kB\n" +
			"SwapFree:         524288 kB\n"))
	if err != nil {
		t.Fatalf("parseMemoryDetail: %v", err)
	}
	if detail.UsedBytes != 0 || detail.Percent != 0 {
		t.Errorf("over-available memory = %d bytes / %d%%, want 0/0", detail.UsedBytes, detail.Percent)
	}
	if detail.SwapUsedBytes != 0 || detail.SwapPercent != 0 {
		t.Errorf("over-free swap = %d bytes / %d%%, want 0/0", detail.SwapUsedBytes, detail.SwapPercent)
	}
}

func TestParseMemoryDetailRequiresTotals(t *testing.T) {
	if _, err := parseMemoryDetail(strings.NewReader("MemTotal: 1048576 kB\n")); err == nil {
		t.Fatal("missing MemAvailable parsed without an error")
	}
	if _, err := parseMemoryDetail(strings.NewReader("MemAvailable: 1048576 kB\n")); err == nil {
		t.Fatal("missing MemTotal parsed without an error")
	}
}

func TestReadMemoryDetailAggregatesByComm(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "meminfo"),
		"MemTotal:       8388608 kB\nMemAvailable:   4194304 kB\n")
	proc := filepath.Join(root, "proc")
	writeTestProcess(t, proc, "10", 100, "firefox")
	writeTestProcess(t, proc, "11", 50, "firefox")
	writeTestProcess(t, proc, "12", 25, "obar")

	detail, err := readMemoryDetail(filepath.Join(root, "meminfo"), proc, 3)
	if err != nil {
		t.Fatalf("readMemoryDetail: %v", err)
	}
	pageSize := uint64(os.Getpagesize())
	want := []ProcMem{
		{Name: "firefox", Bytes: 150 * pageSize},
		{Name: "obar", Bytes: 25 * pageSize},
	}
	if !reflect.DeepEqual(detail.Top, want) {
		t.Fatalf("Top = %+v, want %+v", detail.Top, want)
	}
}

func TestTopProcessMemorySkipsKernelThreadsAndVanishedEntries(t *testing.T) {
	proc := t.TempDir()
	writeTestProcess(t, proc, "20", 0, "kthreadd")
	writeTestProcess(t, proc, "21", 40, "bash")
	// A pid entry without statm, as if it exited between readdir and open.
	if err := os.MkdirAll(filepath.Join(proc, "22"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeTestFile(t, filepath.Join(proc, "22", "comm"), "gone\n")
	writeTestFile(t, filepath.Join(proc, "notapid", "statm"), "1 1 0 0 0 0 0\n")

	top := topProcessMemory(proc, 3)
	want := []ProcMem{{Name: "bash", Bytes: 40 * uint64(os.Getpagesize())}}
	if !reflect.DeepEqual(top, want) {
		t.Fatalf("topProcessMemory = %+v, want %+v", top, want)
	}
}

func TestTopProcessMemorySortsAndLimits(t *testing.T) {
	proc := t.TempDir()
	writeTestProcess(t, proc, "30", 10, "alpha")
	writeTestProcess(t, proc, "31", 40, "beta")
	writeTestProcess(t, proc, "32", 20, "gamma")
	writeTestProcess(t, proc, "33", 40, "delta")
	writeTestProcess(t, proc, "34", 5, "epsilon")

	top := topProcessMemory(proc, 3)
	pageSize := uint64(os.Getpagesize())
	want := []ProcMem{
		{Name: "beta", Bytes: 40 * pageSize},
		{Name: "delta", Bytes: 40 * pageSize},
		{Name: "gamma", Bytes: 20 * pageSize},
	}
	if !reflect.DeepEqual(top, want) {
		t.Fatalf("topProcessMemory = %+v, want %+v", top, want)
	}
	if got := topProcessMemory(proc, 0); got != nil {
		t.Errorf("limit 0 top = %+v, want nil", got)
	}
}

func TestMemoryDetailPercent(t *testing.T) {
	for _, tc := range []struct {
		used, total uint64
		want        int
	}{
		{0, 100, 0},
		{50, 100, 50},
		{99, 100, 99},
		{100, 100, 100},
		{150, 100, 100},
		{1, 0, 0},
	} {
		if got := memoryDetailPercent(tc.used, tc.total); got != tc.want {
			t.Errorf("memoryDetailPercent(%d, %d) = %d, want %d", tc.used, tc.total, got, tc.want)
		}
	}
}

func TestParseMemoryDetailOmitsIncompleteSwap(t *testing.T) {
	base := "MemTotal:       16777216 kB\n" +
		"MemAvailable:    8388608 kB\n"
	for _, tc := range []struct {
		name    string
		meminfo string
	}{
		{name: "missing SwapFree", meminfo: base + "SwapTotal: 2097152 kB\n"},
		{name: "malformed SwapFree", meminfo: base + "SwapTotal: 2097152 kB\nSwapFree: not-a-number kB\n"},
		{name: "missing SwapTotal", meminfo: base + "SwapFree: 524288 kB\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			detail, err := parseMemoryDetail(strings.NewReader(tc.meminfo))
			if err != nil {
				t.Fatalf("parseMemoryDetail: %v", err)
			}
			if detail.SwapTotalBytes != 0 || detail.SwapUsedBytes != 0 || detail.SwapPercent != 0 {
				t.Fatalf("swap = %d/%d %d%%, want zero for incomplete metadata",
					detail.SwapUsedBytes, detail.SwapTotalBytes, detail.SwapPercent)
			}
		})
	}
}

func TestParseMemoryDetailSaturatesByteConversion(t *testing.T) {
	detail, err := parseMemoryDetail(strings.NewReader(fmt.Sprintf(
		"MemTotal:       %d kB\n"+
			"MemAvailable:   0 kB\n"+
			"SwapTotal:      %d kB\n"+
			"SwapFree:       0 kB\n",
		uint64(math.MaxUint64), uint64(math.MaxUint64))))
	if err != nil {
		t.Fatalf("parseMemoryDetail: %v", err)
	}
	if detail.TotalBytes != math.MaxUint64 || detail.UsedBytes != math.MaxUint64 {
		t.Errorf("memory bytes = %d/%d, want MaxUint64", detail.UsedBytes, detail.TotalBytes)
	}
	if detail.Percent != 100 {
		t.Errorf("Percent = %d, want 100", detail.Percent)
	}
	if detail.SwapTotalBytes != math.MaxUint64 || detail.SwapUsedBytes != math.MaxUint64 {
		t.Errorf("swap bytes = %d/%d, want MaxUint64", detail.SwapUsedBytes, detail.SwapTotalBytes)
	}
	if detail.SwapPercent != 100 {
		t.Errorf("SwapPercent = %d, want 100", detail.SwapPercent)
	}
}

func TestMemoryDetailPercentHandlesWideValues(t *testing.T) {
	for _, tc := range []struct {
		name        string
		used, total uint64
		want        int
	}{
		{name: "simple third", used: 1, total: 3, want: 33},
		{name: "half of max", used: math.MaxUint64 / 2, total: math.MaxUint64, want: 49},
		{name: "all but one of max", used: math.MaxUint64 - 1, total: math.MaxUint64, want: 99},
		{name: "max", used: math.MaxUint64, total: math.MaxUint64, want: 100},
	} {
		if got := memoryDetailPercent(tc.used, tc.total); got != tc.want {
			t.Errorf("%s: memoryDetailPercent(%d, %d) = %d, want %d",
				tc.name, tc.used, tc.total, got, tc.want)
		}
	}
}

func TestSaturatingArithmetic(t *testing.T) {
	if got := saturatingMul(math.MaxUint64, 2); got != math.MaxUint64 {
		t.Errorf("saturatingMul max*2 = %d, want MaxUint64", got)
	}
	if got := saturatingMul(4, 8); got != 32 {
		t.Errorf("saturatingMul 4*8 = %d, want 32", got)
	}
	if got := saturatingAdd(math.MaxUint64-1, 8); got != math.MaxUint64 {
		t.Errorf("saturatingAdd max-1+8 = %d, want MaxUint64", got)
	}
	if got := saturatingAdd(4, 8); got != 12 {
		t.Errorf("saturatingAdd 4+8 = %d, want 12", got)
	}
}

func TestTopProcessMemorySaturatesAccumulation(t *testing.T) {
	proc := t.TempDir()
	for _, pid := range []string{"40", "41"} {
		writeTestFile(t, filepath.Join(proc, pid, "statm"),
			fmt.Sprintf("%d %d 0 0 0 0 0\n", uint64(math.MaxUint64), uint64(math.MaxUint64)))
		writeTestFile(t, filepath.Join(proc, pid, "comm"), "hog\n")
	}
	top := topProcessMemory(proc, 3)
	want := []ProcMem{{Name: "hog", Bytes: math.MaxUint64}}
	if !reflect.DeepEqual(top, want) {
		t.Fatalf("topProcessMemory = %+v, want %+v", top, want)
	}
}
