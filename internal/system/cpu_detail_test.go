package system

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// procStatLine builds a synthetic /proc/<pid>/stat line with the fixed field
// offsets the parser relies on.
func procStatLine(pid int, comm string, utime, stime, startTime uint64) string {
	fields := make([]string, 20)
	for i := range fields {
		fields[i] = "0"
	}
	fields[0] = "S"
	fields[1] = "1"
	fields[11] = fmt.Sprint(utime)
	fields[12] = fmt.Sprint(stime)
	fields[19] = fmt.Sprint(startTime)
	return fmt.Sprintf("%d (%s) %s", pid, comm, strings.Join(fields, " "))
}

func TestParseProcStatLineKeepsNamesWithSpacesAndParentheses(t *testing.T) {
	for _, name := range []string{"Web Content", "foo (bar)", "a) b (c", "go"} {
		line := procStatLine(4242, name, 100, 20, 5000)
		proc, ok := parseProcStatLine(line)
		if !ok {
			t.Fatalf("parseProcStatLine(%q) failed", line)
		}
		if proc.name != name {
			t.Errorf("name = %q, want %q", proc.name, name)
		}
		if proc.jiffies != 120 {
			t.Errorf("jiffies = %d, want 120", proc.jiffies)
		}
		if proc.startTime != 5000 {
			t.Errorf("startTime = %d, want 5000", proc.startTime)
		}
	}
}

func TestParseProcStatLineRejectsShortAndMalformedLines(t *testing.T) {
	for _, line := range []string{
		"",
		"42 no parens",
		"42 (short) S 1 2 3",
		"42 (bad) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 x 20",
	} {
		if _, ok := parseProcStatLine(line); ok {
			t.Errorf("parseProcStatLine(%q) accepted a malformed line", line)
		}
	}
}

func TestTopCPUProcessesAggregatesNamesAndGuardsPIDReuse(t *testing.T) {
	prev := ProcCPUSample{
		Total: 1000,
		procs: map[int]procCPU{
			7:  {name: "chromium", jiffies: 100, startTime: 1},
			8:  {name: "chromium", jiffies: 50, startTime: 2},
			9:  {name: "go", jiffies: 0, startTime: 3},
			10: {name: "reused", jiffies: 100, startTime: 1},
			11: {name: "regressed", jiffies: 200, startTime: 1},
			13: {name: "tiny", jiffies: 0, startTime: 1},
			14: {name: "alpha", jiffies: 0, startTime: 1},
			15: {name: "beta", jiffies: 0, startTime: 1},
		},
	}
	curr := ProcCPUSample{
		Total: 2000,
		procs: map[int]procCPU{
			7:  {name: "chromium", jiffies: 250, startTime: 1},
			8:  {name: "chromium", jiffies: 100, startTime: 2},
			9:  {name: "go", jiffies: 100, startTime: 3},
			10: {name: "reused", jiffies: 200, startTime: 2}, // PID reused
			11: {name: "regressed", jiffies: 150, startTime: 1},
			12: {name: "new", jiffies: 100, startTime: 1}, // no baseline
			13: {name: "tiny", jiffies: 5, startTime: 1},
			14: {name: "alpha", jiffies: 50, startTime: 1},
			15: {name: "beta", jiffies: 50, startTime: 1},
		},
	}

	got := TopCPUProcesses(prev, curr, 10)
	want := []ProcCPU{
		{Name: "chromium", Percent: 20},
		{Name: "go", Percent: 10},
		{Name: "alpha", Percent: 5},
		{Name: "beta", Percent: 5},
	}
	if len(got) != len(want) {
		t.Fatalf("TopCPUProcesses() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTopCPUProcessesHonoursLimitAndStopsOnNoDelta(t *testing.T) {
	prev := ProcCPUSample{
		Total: 100,
		procs: map[int]procCPU{
			1: {name: "one", jiffies: 0, startTime: 1},
			2: {name: "two", jiffies: 0, startTime: 1},
			3: {name: "three", jiffies: 0, startTime: 1},
		},
	}
	curr := ProcCPUSample{
		Total: 500,
		procs: map[int]procCPU{
			1: {name: "one", jiffies: 100, startTime: 1},
			2: {name: "two", jiffies: 75, startTime: 1},
			3: {name: "three", jiffies: 50, startTime: 1},
		},
	}
	if got := TopCPUProcesses(prev, curr, 2); len(got) != 2 || got[0].Name != "one" || got[1].Name != "two" {
		t.Fatalf("TopCPUProcesses(limit 2) = %+v", got)
	}
	if got := TopCPUProcesses(curr, curr, 3); got != nil {
		t.Fatalf("TopCPUProcesses(same sample) = %+v, want nil", got)
	}
	if got := TopCPUProcesses(prev, curr, 0); got != nil {
		t.Fatalf("TopCPUProcesses(limit 0) = %+v, want nil", got)
	}
}

func TestReadLoadAvg(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loadavg")
	if err := os.WriteFile(path, []byte("0.42 0.31 0.22 1/1234 5678\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	load, ok := readLoadAvg(path)
	if !ok {
		t.Fatal("readLoadAvg failed")
	}
	if load != [3]float64{0.42, 0.31, 0.22} {
		t.Fatalf("load = %v, want [0.42 0.31 0.22]", load)
	}
}

func TestReadLoadAvgRejectsShortOrUnparsableInput(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"short":      "0.42 0.31\n",
		"unparsable": "0.42 x 0.22 1/1234 5678\n",
		"empty":      "",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := readLoadAvg(path); ok {
			t.Errorf("%s: readLoadAvg accepted invalid input", name)
		}
	}
}

func resetCPUTempCache(t *testing.T) {
	t.Helper()
	cpuTempCache.mu.Lock()
	cpuTempCache.root, cpuTempCache.path = "", ""
	cpuTempCache.mu.Unlock()
	t.Cleanup(func() {
		cpuTempCache.mu.Lock()
		cpuTempCache.root, cpuTempCache.path = "", ""
		cpuTempCache.mu.Unlock()
	})
}

func writeHwmon(t *testing.T, root, dir, name string, millidegrees int) string {
	t.Helper()
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "name"), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(path, "temp1_input")
	if err := os.WriteFile(input, []byte(fmt.Sprintf("%d\n", millidegrees)), 0o644); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestReadCPUTempUsesSensorPriorityAndRescansAfterFailure(t *testing.T) {
	resetCPUTempCache(t)
	root := t.TempDir()
	writeHwmon(t, root, "hwmon0", "acpitz", 43000)
	writeHwmon(t, root, "hwmon1", "coretemp", 51000)
	k10temp := writeHwmon(t, root, "hwmon2", "k10temp", 60500)

	celsius, ok := readCPUTemp(root)
	if !ok || celsius != 61 {
		t.Fatalf("readCPUTemp() = %d/%v, want 61/true (k10temp rounded)", celsius, ok)
	}

	// A cached path whose sensor disappears must trigger a rescan instead of
	// returning the stale reading.
	if err := os.Remove(k10temp); err != nil {
		t.Fatal(err)
	}
	celsius, ok = readCPUTemp(root)
	if !ok || celsius != 51 {
		t.Fatalf("readCPUTemp() after failure = %d/%v, want 51/true (coretemp)", celsius, ok)
	}
}

func TestReadCPUTempFallsBackWhenPrioritySensorHasNoTempInput(t *testing.T) {
	resetCPUTempCache(t)
	root := t.TempDir()
	writeHwmon(t, root, "hwmon0", "coretemp", 51000)
	writeHwmon(t, root, "hwmon1", "cpu_thermal", 48000)
	if err := os.Remove(filepath.Join(root, "hwmon0", "temp1_input")); err != nil {
		t.Fatal(err)
	}
	celsius, ok := readCPUTemp(root)
	if !ok || celsius != 48 {
		t.Fatalf("readCPUTemp() = %d/%v, want 48/true from the next sensor", celsius, ok)
	}
}

func TestReadCPUTempIgnoresUnknownSensors(t *testing.T) {
	resetCPUTempCache(t)
	root := t.TempDir()
	writeHwmon(t, root, "hwmon0", "nvme", 70000)
	if celsius, ok := readCPUTemp(root); ok {
		t.Fatalf("readCPUTemp() = %d/true, want an unknown sensor ignored", celsius)
	}
}

func TestSaturatingAddKeepsExtremeJiffiesBounded(t *testing.T) {
	max := ^uint64(0)
	if got := saturatingAdd(10, 20); got != 30 {
		t.Fatalf("saturatingAdd(10, 20) = %d, want 30", got)
	}
	if got := saturatingAdd(max, 1); got != max {
		t.Fatalf("saturatingAdd(max, 1) = %d, want max", got)
	}
	proc, ok := parseProcStatLine(procStatLine(7, "burst", max, 1, 1))
	if !ok {
		t.Fatal("parseProcStatLine rejected an extreme jiffies line")
	}
	if proc.jiffies != max {
		t.Fatalf("jiffies = %d, want saturation at max", proc.jiffies)
	}
}

func TestTopCPUProcessesDoesNotOverflowWideCounters(t *testing.T) {
	max := ^uint64(0)
	half := max / 2

	prev := ProcCPUSample{
		Total: 0,
		procs: map[int]procCPU{
			1: {name: "wide", jiffies: 0, startTime: 1},
		},
	}
	curr := ProcCPUSample{
		Total: max,
		procs: map[int]procCPU{
			1: {name: "wide", jiffies: half, startTime: 1},
		},
	}
	got := TopCPUProcesses(prev, curr, 1)
	if len(got) != 1 || got[0].Percent != 49 {
		t.Fatalf("wide delta = %+v, want a non-wrapping 49%%", got)
	}

	// Two same-named processes whose deltas both saturate would wrap to max-1
	// with plain addition; saturating aggregation keeps the row at 100 %.
	prev = ProcCPUSample{
		Total: 0,
		procs: map[int]procCPU{
			1: {name: "same", jiffies: 0, startTime: 1},
			2: {name: "same", jiffies: 0, startTime: 1},
		},
	}
	curr = ProcCPUSample{
		Total: max,
		procs: map[int]procCPU{
			1: {name: "same", jiffies: max, startTime: 1},
			2: {name: "same", jiffies: max, startTime: 1},
		},
	}
	got = TopCPUProcesses(prev, curr, 1)
	if len(got) != 1 || got[0].Percent != 100 {
		t.Fatalf("saturated aggregate = %+v, want 100%%", got)
	}
}

// TestReadCPUTempFollowsHwmonSymlinks covers real /sys/class/hwmon, where every
// hwmon entry is a symlink to the device directory. A DirEntry for a symlink
// reports IsDir() == false even though the target is a directory, so the
// discovery path must read through the link instead of filtering on IsDir.
func TestReadCPUTempFollowsHwmonSymlinks(t *testing.T) {
	resetCPUTempCache(t)
	root := t.TempDir()
	source := t.TempDir()
	writeHwmon(t, source, "hwmon0", "coretemp", 58000)
	if err := os.Symlink(filepath.Join(source, "hwmon0"), filepath.Join(root, "hwmon0")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	celsius, ok := readCPUTemp(root)
	if !ok || celsius != 58 {
		t.Fatalf("readCPUTemp() through a symlink = %d/%v, want 58/true", celsius, ok)
	}
}

// cpuStatLine builds one /proc/stat cpu row. The five meaningful counters are
// followed by the remaining zeros the parser sums.
func cpuStatLine(label string, user, nice, system, idle, iowait uint64) string {
	return fmt.Sprintf("%s %d %d %d %d %d 0 0 0 0", label, user, nice, system, idle, iowait)
}

func writeProcStat(t *testing.T, root string, lines ...string) {
	t.Helper()
	path := filepath.Join(root, "stat")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSampleProcCPUReadsPerCoreFromTheSameStat(t *testing.T) {
	root := t.TempDir()
	writeProcStat(t, root,
		cpuStatLine("cpu", 400, 0, 0, 400, 0),
		cpuStatLine("cpu0", 0, 0, 0, 100, 0),
		cpuStatLine("cpu1", 0, 0, 0, 100, 0),
		cpuStatLine("cpu2", 0, 0, 0, 100, 0),
		cpuStatLine("cpu3", 0, 0, 0, 100, 0),
	)
	prev, err := sampleProcCPU(root)
	if err != nil {
		t.Fatalf("sampleProcCPU: %v", err)
	}
	if len(prev.Cores) != 4 {
		t.Fatalf("cores = %+v, want four", prev.Cores)
	}
	if prev.Cores[0] != (CoreCPU{ID: 0, Active: 0, Total: 100}) {
		t.Fatalf("core 0 = %+v, want idle 100 total", prev.Cores[0])
	}

	writeProcStat(t, root,
		cpuStatLine("cpu", 500, 0, 0, 500, 0),
		cpuStatLine("cpu0", 100, 0, 0, 100, 0),
		cpuStatLine("cpu1", 0, 0, 0, 200, 0),
		cpuStatLine("cpu2", 0, 0, 0, 200, 0),
		cpuStatLine("cpu3", 0, 0, 0, 200, 0),
	)
	curr, err := sampleProcCPU(root)
	if err != nil {
		t.Fatalf("sampleProcCPU: %v", err)
	}
	if curr.Cores[0] != (CoreCPU{ID: 0, Active: 100, Total: 200}) {
		t.Fatalf("core 0 = %+v, want one pegged interval", curr.Cores[0])
	}

	got := CoreCPUUsage(prev, curr)
	want := []int{100, 0, 0, 0}
	if len(got) != len(want) {
		t.Fatalf("CoreCPUUsage() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("core %d usage = %d, want %d (all: %v)", i, got[i], want[i], got)
		}
	}
}

// TestSampleProcCPUPreservesOnlineCoreIDs covers a hotplug-style topology where
// cpu1 is offline: the sample must keep cpu0 and cpu2 as two rows, never insert
// a synthetic zero-valued cpu1 or compare cpu2 against cpu1's old counters.
func TestSampleProcCPUPreservesOnlineCoreIDs(t *testing.T) {
	root := t.TempDir()
	writeProcStat(t, root,
		cpuStatLine("cpu", 200, 0, 0, 200, 0),
		cpuStatLine("cpu0", 0, 0, 0, 100, 0),
		cpuStatLine("cpu2", 0, 0, 0, 100, 0),
	)
	prev, err := sampleProcCPU(root)
	if err != nil {
		t.Fatalf("sampleProcCPU: %v", err)
	}
	if len(prev.Cores) != 2 || prev.Cores[0].ID != 0 || prev.Cores[1].ID != 2 {
		t.Fatalf("online cores = %+v, want IDs 0 and 2 with no gap", prev.Cores)
	}

	writeProcStat(t, root,
		cpuStatLine("cpu", 300, 0, 0, 300, 0),
		cpuStatLine("cpu0", 100, 0, 0, 100, 0),
		cpuStatLine("cpu2", 0, 0, 0, 200, 0),
	)
	curr, err := sampleProcCPU(root)
	if err != nil {
		t.Fatalf("sampleProcCPU: %v", err)
	}
	got := CoreCPUUsage(prev, curr)
	want := []int{100, 0}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("CoreCPUUsage() = %v, want %v for cpu0/cpu2", got, want)
	}
}

// TestSampleProcCPUStopsBeforeHugeIntrLine makes the tail deliberately larger
// than bufio.Scanner's 64 KiB token cap: the parser must stop at the end of the
// cpu block instead of trying to read the intr row.
func TestSampleProcCPUStopsBeforeHugeIntrLine(t *testing.T) {
	root := t.TempDir()
	hugeIntr := "intr " + strings.Repeat("1 ", 40*1024)
	if len(hugeIntr) <= 70*1024 {
		t.Fatalf("fixture intr line = %d bytes, want >70 KiB", len(hugeIntr))
	}
	writeProcStat(t, root,
		cpuStatLine("cpu", 200, 0, 0, 200, 0),
		cpuStatLine("cpu0", 0, 0, 0, 100, 0),
		cpuStatLine("cpu1", 0, 0, 0, 100, 0),
		hugeIntr,
	)
	sample, err := sampleProcCPU(root)
	if err != nil {
		t.Fatalf("sampleProcCPU with a huge intr line: %v", err)
	}
	if len(sample.Cores) != 2 {
		t.Fatalf("cores = %+v, want cpu0 and cpu1 before the intr tail", sample.Cores)
	}
}

func TestCoreCPUUsageRejectsInvalidSamples(t *testing.T) {
	base := []CoreCPU{{Active: 10, Total: 20}, {Active: 5, Total: 10}}

	if got := CoreCPUUsage(ProcCPUSample{}, ProcCPUSample{}); got != nil {
		t.Errorf("empty sample = %v, want nil", got)
	}
	if got := CoreCPUUsage(ProcCPUSample{Cores: base}, ProcCPUSample{Cores: base[:1]}); got != nil {
		t.Errorf("mismatched core counts = %v, want nil", got)
	}
	if got := CoreCPUUsage(
		ProcCPUSample{Cores: []CoreCPU{{ID: 0, Active: 10, Total: 20}, {ID: 1, Active: 5, Total: 10}}},
		ProcCPUSample{Cores: []CoreCPU{{ID: 0, Active: 20, Total: 40}, {ID: 2, Active: 10, Total: 20}}},
	); got != nil {
		t.Errorf("topology change = %v, want nil", got)
	}
	if got := CoreCPUUsage(
		ProcCPUSample{Cores: base},
		ProcCPUSample{Cores: []CoreCPU{{Active: 5, Total: 30}, {Active: 5, Total: 20}}},
	); got != nil {
		t.Errorf("active counter regression = %v, want nil", got)
	}
	if got := CoreCPUUsage(
		ProcCPUSample{Cores: base},
		ProcCPUSample{Cores: []CoreCPU{{Active: 15, Total: 19}, {Active: 5, Total: 20}}},
	); got != nil {
		t.Errorf("total counter regression = %v, want nil", got)
	}

	same := ProcCPUSample{Cores: []CoreCPU{{Active: 10, Total: 20}}}
	if got := CoreCPUUsage(same, same); len(got) != 1 || got[0] != 0 {
		t.Errorf("unchanged counters = %v, want [0]", got)
	}
}
