package system

import (
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestParseCPUStat(t *testing.T) {
	input := strings.Join([]string{
		"cpu  100 20 30 400 50 6 7 8 0 0",
		"cpu0 60 10 10 200 20 3 3 4 0 0",
		"intr 12345 0 0",
	}, "\n")
	idle, total, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if want := uint64(450); idle != want {
		t.Errorf("idle = %d, want %d (idle + iowait)", idle, want)
	}
	if want := uint64(621); total != want {
		t.Errorf("total = %d, want %d", total, want)
	}
}

func TestParseCPUStatMissingLine(t *testing.T) {
	if _, _, err := parseCPUStat(strings.NewReader("intr 1 2\n")); err == nil {
		t.Fatal("expected an error when the aggregate cpu line is missing")
	}
}

// TestParseCPUStatIgnoresGuestDoubleCount covers Linux's accounting rule:
// guest is already included in user and guest_nice in nice. Summing the whole
// line would count the 50 guest ticks again and report 66 % instead of 50 %.
func TestParseCPUStatIgnoresGuestDoubleCount(t *testing.T) {
	input := "cpu  50 0 0 50 0 0 0 0 50 0\n"
	idle, total, err := parseCPUStat(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseCPUStat: %v", err)
	}
	if idle != 50 || total != 100 {
		t.Fatalf("idle/total = %d/%d, want 50/100 (guest must not be summed)", idle, total)
	}
	usage, ok := cpuUsage(0, 0, idle, total)
	if !ok || usage != 50 {
		t.Fatalf("cpuUsage = %d/%v, want 50/true", usage, ok)
	}
}

func TestCPUUsage(t *testing.T) {
	tests := []struct {
		name                                     string
		previousIdle, previousTotal, idle, total uint64
		want                                     int
		ok                                       bool
	}{
		{"half busy", 1000, 2000, 1100, 2200, 50, true},
		{"fully idle", 1000, 2000, 1200, 2200, 0, true},
		{"fully busy", 1000, 2000, 1000, 2200, 100, true},
		{"idle greater than total", 0, 100, 200, 150, 0, true},
		{"counters did not advance", 1000, 2000, 1000, 2000, 0, false},
		{"counters went backwards", 1000, 2000, 900, 1900, 0, false},
	}
	for _, tt := range tests {
		got, ok := cpuUsage(tt.previousIdle, tt.previousTotal, tt.idle, tt.total)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: cpuUsage() = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseMemInfo(t *testing.T) {
	input := strings.Join([]string{
		"MemTotal:       15755208 kB",
		"MemFree:          970060 kB",
		"MemAvailable:    9482440 kB",
	}, "\n")
	total, available, err := parseMemInfo(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseMemInfo: %v", err)
	}
	if total != 15755208 || available != 9482440 {
		t.Errorf("got total=%d available=%d, want 15755208 and 9482440", total, available)
	}
}

func TestParseMemInfoMissingField(t *testing.T) {
	if _, _, err := parseMemInfo(strings.NewReader("MemTotal: 100 kB\n")); err == nil {
		t.Fatal("expected an error when MemAvailable is missing")
	}
}

func TestMemoryGiB(t *testing.T) {
	tests := []struct {
		name        string
		totalKB     uint64
		availableKB uint64
		want        float64
	}{
		{"live machine", 15755208, 9482440, 5.98},
		{"available above total is clamped", 1000, 2000, 0},
		{"zero used", 1048576, 1048576, 0},
	}
	for _, tt := range tests {
		got := memoryGiB(tt.totalKB, tt.availableKB)
		if math.Abs(got-tt.want) > 0.0001 {
			t.Errorf("%s: memoryGiB() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDiskPercent(t *testing.T) {
	tests := []struct {
		name          string
		blocks, bfree uint64
		want          int
		ok            bool
	}{
		{"live root", 120426304, 43508737, 63, true},
		{"exact half", 200, 100, 50, true},
		{"floor", 3, 1, 66, true},
		{"full", 100, 0, 100, true},
		{"empty", 100, 100, 0, true},
		{"bfree above blocks is clamped", 100, 150, 0, true},
		{"no blocks", 0, 0, 0, false},
	}
	for _, tt := range tests {
		got, ok := diskPercent(tt.blocks, tt.bfree)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: diskPercent() = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

// readCounts records how often each probe ran. The hooks replace the real
// readers, so a mask that disables a metric is proven to make no read at all
// rather than merely leaving its snapshot unchanged.
type readCounts struct {
	cpu       atomic.Int64
	memory    atomic.Int64
	disk      atomic.Int64
	recording atomic.Int64
}

func (c *readCounts) all() (cpu, memory, disk, recording int64) {
	return c.cpu.Load(), c.memory.Load(), c.disk.Load(), c.recording.Load()
}

// startCountingClient builds a client whose probes only count. CPU counters
// advance on every read, so the second read always yields a 50 % delta.
func startCountingClient(t *testing.T, sampling Sampling) (*Client, *readCounts) {
	t.Helper()
	counts := &readCounts{}
	c := newClient()
	c.readers = readers{
		cpu: func(string) (uint64, uint64, error) {
			call := uint64(counts.cpu.Add(1))
			return call * 100, call * 200, nil
		},
		memory: func(string) (uint64, uint64, error) {
			counts.memory.Add(1)
			return 16 << 20, 8 << 20, nil
		},
		disk: func(string) (unix.Statfs_t, error) {
			counts.disk.Add(1)
			return unix.Statfs_t{Blocks: 100, Bfree: 40}, nil
		},
		recording: func(string, int) (bool, error) {
			counts.recording.Add(1)
			return true, nil
		},
	}
	c.start(sampling)
	t.Cleanup(c.Close)
	return c, counts
}

func waitForSnapshot(t *testing.T, c *Client, what string, want func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot := c.Snapshot(); want(snapshot) {
			return snapshot
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s: snapshot = %+v", what, c.Snapshot())
	return Snapshot{}
}

func TestSamplingAllKeepsTheOriginalReads(t *testing.T) {
	c, counts := startCountingClient(t, SamplingAll)
	waitForSnapshot(t, c, "all metrics", func(snapshot Snapshot) bool {
		return snapshot.CPUOK && snapshot.MemoryOK && snapshot.DiskOK && snapshot.Recording
	})
	cpu, memory, disk, recording := counts.all()
	if cpu < 2 {
		t.Fatalf("cpu reads = %d, want a baseline and a warm-up read", cpu)
	}
	if memory != 1 || disk != 1 || recording != 1 {
		t.Fatalf("startup reads = cpu %d memory %d disk %d recording %d", cpu, memory, disk, recording)
	}
	if snapshot := c.Snapshot(); snapshot.CPUPercent != 50 || snapshot.DiskPercent != 60 {
		t.Fatalf("snapshot = %+v, want 50 %% CPU and 60 %% disk", snapshot)
	}
}

func TestDisabledSamplingReadsNothing(t *testing.T) {
	_, counts := startCountingClient(t, Sampling{})
	// One full 2 s tick proves the periodic path honours the mask too, not
	// just startup.
	time.Sleep(tickInterval + 300*time.Millisecond)
	if cpu, memory, disk, recording := counts.all(); cpu != 0 || memory != 0 || disk != 0 || recording != 0 {
		t.Fatalf("disabled reads = cpu %d memory %d disk %d recording %d, want none", cpu, memory, disk, recording)
	}
}

func TestSetSamplingSamplesNewlyEnabledMetricsImmediately(t *testing.T) {
	c, counts := startCountingClient(t, Sampling{})
	wait := func(what string) {
		t.Helper()
		select {
		case <-c.Updates():
		case <-time.After(time.Second):
			t.Fatalf("%s: no immediate update within 1 s", what)
		}
	}

	c.SetSampling(Sampling{Memory: true})
	wait("memory")
	if counts.memory.Load() != 1 {
		t.Fatalf("memory reads = %d, want the immediate sample", counts.memory.Load())
	}
	if snapshot := c.Snapshot(); !snapshot.MemoryOK {
		t.Fatalf("memory snapshot = %+v, want OK", snapshot)
	}

	c.SetSampling(Sampling{Memory: true, Disk: true})
	wait("disk")
	if counts.disk.Load() != 1 {
		t.Fatalf("disk reads = %d, want the immediate sample", counts.disk.Load())
	}
	if snapshot := c.Snapshot(); !snapshot.DiskOK {
		t.Fatalf("disk snapshot = %+v, want OK", snapshot)
	}

	c.SetSampling(Sampling{Memory: true, Disk: true, Recording: true})
	wait("recording")
	if counts.recording.Load() != 1 {
		t.Fatalf("recording scans = %d, want the immediate scan", counts.recording.Load())
	}
	if snapshot := c.Snapshot(); !snapshot.Recording {
		t.Fatal("recording snapshot is false, want the immediate scan's result")
	}

	if counts.cpu.Load() != 0 {
		t.Fatalf("cpu reads = %d while CPU sampling stayed off", counts.cpu.Load())
	}
}

func TestCPUReEnableResetsTheBaseline(t *testing.T) {
	c, counts := startCountingClient(t, Sampling{CPU: true})
	waitForSnapshot(t, c, "first cpu reading", func(snapshot Snapshot) bool { return snapshot.CPUOK })
	if cpu := counts.cpu.Load(); cpu != 2 {
		t.Fatalf("cpu reads = %d, want baseline plus warm-up", cpu)
	}

	c.SetSampling(Sampling{})
	time.Sleep(2 * cpuWarmup)
	if cpu := counts.cpu.Load(); cpu != 2 {
		t.Fatalf("cpu reads after disabling = %d, want no further reads", cpu)
	}

	// A re-enable must not turn the whole disabled window into one busy delta:
	// it takes a fresh baseline and a fresh warm-up read.
	c.SetSampling(Sampling{CPU: true})
	time.Sleep(4 * cpuWarmup)
	if cpu := counts.cpu.Load(); cpu != 4 {
		t.Fatalf("cpu reads after re-enabling = %d, want one baseline and one warm-up", cpu)
	}
	if snapshot := c.Snapshot(); !snapshot.CPUOK {
		t.Fatalf("cpu snapshot after re-enabling = %+v, want OK", snapshot)
	}
}

func TestCloseStopsTheWorkerAndIsIdempotent(t *testing.T) {
	c, counts := startCountingClient(t, Sampling{})
	c.Close()
	c.Close()
	select {
	case <-c.done:
	default:
		t.Fatal("Close returned with the worker goroutine still running")
	}
	// No worker is left to receive a mask, but the control channel is buffered
	// and coalesced, so a late SetSampling must not block.
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.SetSampling(SamplingAll)
		c.SetSampling(Sampling{})
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("SetSampling blocked after Close")
	}
	if cpu, memory, disk, recording := counts.all(); cpu != 0 || memory != 0 || disk != 0 || recording != 0 {
		t.Fatalf("reads after Close = cpu %d memory %d disk %d recording %d", cpu, memory, disk, recording)
	}
}
