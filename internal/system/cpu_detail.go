package system

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	loadAvgPath = "/proc/loadavg"
	hwmonRoot   = "/sys/class/hwmon"
)

// cpuTempNames is the sensor priority order for the CPU package temperature.
// The first name that exists with a readable temp1_input wins; acpitz is the
// last resort because many machines expose it without a real package sensor.
var cpuTempNames = []string{"k10temp", "coretemp", "zenpower", "cpu_thermal", "acpitz"}

// cpuTempCache keeps the discovered hwmon temp1_input path. A successful open
// refresh is then one tiny read; a failed read clears the path so the next
// call rescans the sensors.
var cpuTempCache struct {
	mu   sync.Mutex
	root string
	path string
}

// ProcCPU is one row of the CPU card's process list. Percent is the process
// share of the whole machine over the sample interval, so it uses the same
// scale as the bar's aggregate CPU percentage.
type ProcCPU struct {
	Name    string
	Percent int
}

// CoreCPU is one online core's cumulative counters from /proc/stat. ID is the
// kernel's cpuN suffix, so a topology with an offline core keeps its real IDs
// instead of shifting every later core into a synthetic gap. Active is the busy
// tick count (total minus idle and iowait), so a later sample yields the core's
// usage without keeping the idle fields.
type CoreCPU struct {
	ID     int
	Active uint64
	Total  uint64
}

// ProcCPUSample is one on-demand snapshot of the aggregate CPU counters, every
// core's counters and every process's cumulative CPU time. Keeping the reads
// together lets a later sample produce per-core and per-process deltas against
// the same interval; the per-core rows come from the same /proc/stat read as
// the aggregate, so they add no syscall of their own.
type ProcCPUSample struct {
	Total uint64
	Cores []CoreCPU
	procs map[int]procCPU
}

type procCPU struct {
	name      string
	jiffies   uint64
	startTime uint64
}

// ReadLoadAvg reads the 1, 5 and 15 minute load averages from /proc/loadavg.
func ReadLoadAvg() ([3]float64, bool) {
	return readLoadAvg(loadAvgPath)
}

func readLoadAvg(path string) ([3]float64, bool) {
	file, err := os.Open(path)
	if err != nil {
		return [3]float64{}, false
	}
	defer file.Close()
	return parseLoadAvg(file)
}

func parseLoadAvg(r io.Reader) ([3]float64, bool) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		return [3]float64{}, false
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 3 {
		return [3]float64{}, false
	}
	var load [3]float64
	for i := range load {
		value, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return [3]float64{}, false
		}
		load[i] = value
	}
	return load, true
}

// ReadCPUTemp reads the CPU package temperature in whole degrees Celsius. It
// checks k10temp, coretemp, zenpower, cpu_thermal and acpitz in that order and
// caches the discovered hwmon path behind a mutex.
func ReadCPUTemp() (int, bool) {
	return readCPUTemp(hwmonRoot)
}

func readCPUTemp(root string) (int, bool) {
	cpuTempCache.mu.Lock()
	defer cpuTempCache.mu.Unlock()

	if cpuTempCache.root == root && cpuTempCache.path != "" {
		if celsius, ok := readMillidegrees(cpuTempCache.path); ok {
			return celsius, true
		}
		cpuTempCache.path = ""
	}

	path, celsius, ok := discoverCPUTemp(root)
	if !ok {
		return 0, false
	}
	cpuTempCache.root, cpuTempCache.path = root, path
	return celsius, true
}

// discoverCPUTemp scans hwmon directories and returns the highest-priority
// sensor whose temp1_input parses. Directory order is filesystem order, so a
// priority rank rather than the first match decides the winner. Real systems
// expose /sys/class/hwmon/hwmon* as symlinks, so the name file is read directly
// through filepath.Join: os.ReadFile follows the link, and a regular directory
// still works because the same path resolves normally.
func discoverCPUTemp(root string) (string, int, bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", 0, false
	}
	type candidate struct {
		path     string
		priority int
	}
	candidates := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		dir := filepath.Join(root, entry.Name())
		data, err := os.ReadFile(filepath.Join(dir, "name"))
		if err != nil {
			continue
		}
		priority, ok := cpuTempPriority(strings.TrimSpace(string(data)))
		if !ok {
			continue
		}
		candidates = append(candidates, candidate{
			path:     filepath.Join(dir, "temp1_input"),
			priority: priority,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].priority < candidates[j].priority
	})
	for _, candidate := range candidates {
		if celsius, ok := readMillidegrees(candidate.path); ok {
			return candidate.path, celsius, true
		}
	}
	return "", 0, false
}

func cpuTempPriority(name string) (int, bool) {
	for i, candidate := range cpuTempNames {
		if name == candidate {
			return i, true
		}
	}
	return 0, false
}

func readMillidegrees(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	milli, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, false
	}
	return int(math.Round(float64(milli) / 1000)), true
}

// SampleProcCPU reads /proc/stat and every /proc/<pid>/stat in one pass. It runs
// only when the CPU card is open: no background loop calls it.
func SampleProcCPU() (ProcCPUSample, error) {
	return sampleProcCPU(procRootPath)
}

func sampleProcCPU(root string) (ProcCPUSample, error) {
	stat, err := os.Open(filepath.Join(root, "stat"))
	if err != nil {
		return ProcCPUSample{}, fmt.Errorf("cpu aggregate: %w", err)
	}
	total, cores, err := parseCPUStatSample(stat)
	stat.Close()
	if err != nil {
		return ProcCPUSample{}, fmt.Errorf("cpu aggregate: %w", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return ProcCPUSample{}, err
	}
	sample := ProcCPUSample{
		Total: total,
		Cores: cores,
		procs: make(map[int]procCPU, len(entries)),
	}
	buffer := make([]byte, 4096)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		line := readProcFile(filepath.Join(root, entry.Name(), "stat"), buffer)
		if len(line) == 0 {
			continue
		}
		proc, ok := parseProcStatLine(string(line))
		if !ok {
			continue
		}
		sample.procs[pid] = proc
	}
	return sample, nil
}

// parseCPUStatSample reads the aggregate and every online per-core cpu line in
// one pass over the same reader. It stops as soon as the cpu block ends, so a
// huge intr line never has to be read. Cores keep their kernel IDs (cpu0, cpu2
// after a hotplug) and are sorted by ID; offline cores produce no gap row.
func parseCPUStatSample(r io.Reader) (total uint64, cores []CoreCPU, err error) {
	reader := bufio.NewReader(r)
	haveAggregate := false
	for {
		// /proc/stat puts the aggregate line and every cpuN line first, then
		// intr/ctxt/btime. Peek at the next line's prefix and leave the rest
		// of the file unread instead of buffering an arbitrarily long tail.
		if haveAggregate {
			prefix, _ := reader.Peek(3)
			if len(prefix) < 3 || string(prefix) != "cpu" {
				break
			}
		}
		line, readErr := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "cpu "):
			_, lineTotal, parseErr := parseCPUCounterLine(strings.Fields(line)[1:])
			if parseErr != nil {
				return 0, nil, parseErr
			}
			total = lineTotal
			haveAggregate = true
		case isCoreCPULine(line):
			fields := strings.Fields(line)
			id, idErr := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
			if idErr != nil {
				break
			}
			idle, coreTotal, parseErr := parseCPUCounterLine(fields[1:])
			if parseErr != nil || idle > coreTotal {
				break
			}
			cores = append(cores, CoreCPU{ID: id, Active: coreTotal - idle, Total: coreTotal})
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return 0, nil, readErr
		}
	}

	if !haveAggregate {
		return 0, nil, fmt.Errorf("no aggregate cpu line")
	}
	sort.Slice(cores, func(i, j int) bool { return cores[i].ID < cores[j].ID })
	return total, cores, nil
}

// isCoreCPULine matches cpu0, cpu1, ... but not the aggregate "cpu " line or an
// unrelated field such as cpu_usage.
func isCoreCPULine(line string) bool {
	return strings.HasPrefix(line, "cpu") && len(line) > 3 && line[3] >= '0' && line[3] <= '9'
}

// CoreCPUUsage compares two samples and returns each core's 0..100 busy share.
// It returns nil when either sample has no core rows, the online core counts
// differ, the IDs at an index do not match or a counter went backwards. A
// topology change therefore drops the strip for one sample instead of painting
// a newly onlined core as a bogus 100 % spike against zero.
func CoreCPUUsage(prev, curr ProcCPUSample) []int {
	if len(prev.Cores) == 0 || len(prev.Cores) != len(curr.Cores) {
		return nil
	}
	usage := make([]int, len(prev.Cores))
	for i := range prev.Cores {
		before, after := prev.Cores[i], curr.Cores[i]
		if before.ID != after.ID || after.Total < before.Total || after.Active < before.Active {
			return nil
		}
		deltaTotal := after.Total - before.Total
		deltaActive := after.Active - before.Active
		if deltaActive > deltaTotal {
			deltaActive = deltaTotal
		}
		usage[i] = cpuSharePercent(deltaActive, deltaTotal)
	}
	return usage
}

// parseProcStatLine parses one /proc/<pid>/stat line. The process name may
// contain spaces and parentheses, so the closing parenthesis must be located
// with LastIndexByte before the fixed fields are split: splitting the whole
// line would shift every field after a name like "Web Content".
func parseProcStatLine(line string) (procCPU, bool) {
	open := strings.IndexByte(line, '(')
	close := strings.LastIndexByte(line, ')')
	if open < 0 || close <= open || close+1 >= len(line) {
		return procCPU{}, false
	}
	fields := strings.Fields(line[close+1:])
	// After ") ": 0 state, ..., 11 utime, 12 stime, ..., 19 starttime.
	if len(fields) < 20 {
		return procCPU{}, false
	}
	utime, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		return procCPU{}, false
	}
	stime, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		return procCPU{}, false
	}
	startTime, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return procCPU{}, false
	}
	return procCPU{
		name:      line[open+1 : close],
		jiffies:   saturatingAdd(utime, stime),
		startTime: startTime,
	}, true
}

// saturatingAdd keeps synthetic or extreme counters from wrapping. Real
// /proc values are far below the ceiling, but the helper makes the parser and
// the aggregation total monotonic by construction.
func saturatingAdd(a, b uint64) uint64 {
	sum := a + b
	if sum < a {
		return ^uint64(0)
	}
	return sum
}

// cpuSharePercent is delta*100/total without overflowing the intermediate
// product. A process delta at or above the machine delta is already 100 %.
func cpuSharePercent(delta, total uint64) int {
	if total == 0 || delta == 0 {
		return 0
	}
	if delta >= total {
		return 100
	}
	high, low := bits.Mul64(delta, 100)
	percent, _ := bits.Div64(high, low, total)
	if percent > 100 {
		percent = 100
	}
	return int(percent)
}

// TopCPUProcesses compares two samples and returns the busiest process names,
// descending by share with an alphabetical tie-break. Rows whose percentage
// floors to zero are dropped. Multi-process applications are aggregated by
// comm so they occupy one row instead of repeating.
func TopCPUProcesses(prev, curr ProcCPUSample, limit int) []ProcCPU {
	if limit <= 0 || curr.Total <= prev.Total {
		return nil
	}
	deltaTotal := curr.Total - prev.Total
	deltas := make(map[string]uint64)
	for pid, current := range curr.procs {
		previous, ok := prev.procs[pid]
		if !ok || previous.startTime != current.startTime || current.jiffies < previous.jiffies {
			continue
		}
		delta := current.jiffies - previous.jiffies
		if delta == 0 {
			continue
		}
		deltas[current.name] = saturatingAdd(deltas[current.name], delta)
	}
	procs := make([]ProcCPU, 0, len(deltas))
	for name, delta := range deltas {
		percent := cpuSharePercent(delta, deltaTotal)
		if percent < 1 {
			continue
		}
		procs = append(procs, ProcCPU{Name: name, Percent: percent})
	}
	sort.Slice(procs, func(i, j int) bool {
		if procs[i].Percent != procs[j].Percent {
			return procs[i].Percent > procs[j].Percent
		}
		return procs[i].Name < procs[j].Name
	})
	if len(procs) > limit {
		procs = procs[:limit]
	}
	return procs
}
