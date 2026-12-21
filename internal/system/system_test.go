package system

import (
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// newCountingClient builds a client whose probes only count. CPU counters
// advance on every read, so the second read always yields a 50 % delta.
func newCountingClient(t *testing.T) (*Client, *readCounts) {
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
		recording: func(string, int) (RecordingInfo, bool, error) {
			counts.recording.Add(1)
			return RecordingInfo{PID: 42, StartTicks: 99}, true, nil
		},
	}
	return c, counts
}

// startCountingClient starts a client with the default tick timings.
func startCountingClient(t *testing.T, sampling Sampling) (*Client, *readCounts) {
	t.Helper()
	c, counts := newCountingClient(t)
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

func drainUpdates(c *Client) {
	for {
		select {
		case <-c.Updates():
		default:
			return
		}
	}
}

func expectUpdate(t *testing.T, c *Client, what string) {
	t.Helper()
	synctest.Wait()
	select {
	case <-c.Updates():
	default:
		t.Fatalf("%s: no update", what)
	}
}

func expectNoUpdate(t *testing.T, c *Client, what string) {
	t.Helper()
	synctest.Wait()
	select {
	case <-c.Updates():
		t.Fatalf("%s: unexpected update", what)
	default:
	}
}

func TestHeartbeatOnlyTicksWithoutProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		c.start(Sampling{Heartbeat: true})
		defer c.Close()

		expectNoUpdate(t, c, "heartbeat startup")
		time.Sleep(tickInterval - time.Millisecond)
		synctest.Wait()
		expectNoUpdate(t, c, "heartbeat before 2 s")
		if cpu, memory, disk, recording := counts.all(); cpu != 0 || memory != 0 || disk != 0 || recording != 0 {
			t.Fatalf("heartbeat reads = cpu %d memory %d disk %d recording %d, want none", cpu, memory, disk, recording)
		}

		time.Sleep(time.Millisecond)
		expectUpdate(t, c, "heartbeat at 2 s")
		time.Sleep(tickInterval)
		expectUpdate(t, c, "heartbeat at 4 s")
		if cpu, memory, disk, recording := counts.all(); cpu != 0 || memory != 0 || disk != 0 || recording != 0 {
			t.Fatalf("heartbeat reads = cpu %d memory %d disk %d recording %d, want none", cpu, memory, disk, recording)
		}
	})
}

func TestSamplingTransitionsStopAndRestartCleanly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		c.start(Sampling{})
		defer c.Close()

		expectNoUpdate(t, c, "empty startup")
		time.Sleep(3 * tickInterval)
		expectNoUpdate(t, c, "empty idle")
		if cpu, memory, disk, recording := counts.all(); cpu != 0 || memory != 0 || disk != 0 || recording != 0 {
			t.Fatalf("empty reads = cpu %d memory %d disk %d recording %d, want none", cpu, memory, disk, recording)
		}

		for cycle := int64(1); cycle <= 2; cycle++ {
			c.SetSampling(SamplingAll)
			expectUpdate(t, c, "active immediate sample")
			cpu, memory, disk, recording := counts.all()
			if cpu != 2*cycle-1 || memory != cycle || disk != cycle || recording != cycle {
				t.Fatalf("cycle %d immediate reads = cpu %d memory %d disk %d recording %d", cycle, cpu, memory, disk, recording)
			}

			time.Sleep(cpuWarmup)
			expectUpdate(t, c, "cpu warm-up")
			if snapshot := c.Snapshot(); !snapshot.CPUOK || snapshot.CPUPercent != 50 {
				t.Fatalf("cycle %d snapshot = %+v, want CPU 50%%", cycle, snapshot)
			}

			c.SetSampling(Sampling{})
			synctest.Wait()
			drainUpdates(c)
			beforeCPU, beforeMemory, beforeDisk, beforeRecording := counts.all()
			time.Sleep(3 * tickInterval)
			expectNoUpdate(t, c, "disabled after active")
			if cpu, memory, disk, recording := counts.all(); cpu != beforeCPU || memory != beforeMemory || disk != beforeDisk || recording != beforeRecording {
				t.Fatalf("cycle %d reads after disabling = cpu %d memory %d disk %d recording %d, want %d/%d/%d/%d",
					cycle, cpu, memory, disk, recording, beforeCPU, beforeMemory, beforeDisk, beforeRecording)
			}
		}

		c.Close()
		select {
		case <-c.done:
		default:
			t.Fatal("Close returned with the idle worker still running")
		}
	})
}

func TestCPUReEnableHasNoStaleBaseline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		c.readers.cpu = func(string) (uint64, uint64, error) {
			switch counts.cpu.Add(1) {
			case 1:
				return 100, 200, nil
			case 2:
				return 110, 210, nil
			case 3:
				// Fresh baseline after a long busy disabled window.
				return 110, 10000, nil
			default:
				return 120, 10100, nil
			}
		}
		c.start(Sampling{CPU: true})
		defer c.Close()

		synctest.Wait()
		if counts.cpu.Load() != 1 {
			t.Fatalf("startup cpu reads = %d, want baseline", counts.cpu.Load())
		}
		time.Sleep(cpuWarmup)
		expectUpdate(t, c, "initial warm-up")
		if snapshot := c.Snapshot(); !snapshot.CPUOK || snapshot.CPUPercent != 0 {
			t.Fatalf("initial snapshot = %+v, want CPU 0%%", snapshot)
		}

		c.SetSampling(Sampling{})
		synctest.Wait()
		drainUpdates(c)
		time.Sleep(10 * tickInterval)
		synctest.Wait()
		if counts.cpu.Load() != 2 {
			t.Fatalf("cpu reads while disabled = %d, want 2", counts.cpu.Load())
		}

		c.SetSampling(Sampling{CPU: true})
		synctest.Wait()
		if counts.cpu.Load() != 3 {
			t.Fatalf("cpu reads after re-enable = %d, want fresh baseline", counts.cpu.Load())
		}
		time.Sleep(cpuWarmup)
		expectUpdate(t, c, "re-enabled warm-up")
		if counts.cpu.Load() != 4 {
			t.Fatalf("cpu reads after warm-up = %d, want 4", counts.cpu.Load())
		}
		if snapshot := c.Snapshot(); !snapshot.CPUOK || snapshot.CPUPercent != 90 {
			t.Fatalf("re-enabled snapshot = %+v, want fresh 90%% CPU, not stale 99%%", snapshot)
		}
	})
}

func TestDiskOnlyUses30sCadence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		c.start(Sampling{Disk: true})
		defer c.Close()

		synctest.Wait()
		if counts.disk.Load() != 1 {
			t.Fatalf("startup disk reads = %d, want 1", counts.disk.Load())
		}
		if snapshot := c.Snapshot(); !snapshot.DiskOK {
			t.Fatalf("disk snapshot = %+v, want OK", snapshot)
		}
		time.Sleep(diskInterval - time.Millisecond)
		synctest.Wait()
		expectNoUpdate(t, c, "disk before 30 s")
		if counts.disk.Load() != 1 {
			t.Fatalf("disk reads before 30 s = %d, want 1", counts.disk.Load())
		}

		time.Sleep(time.Millisecond)
		expectUpdate(t, c, "disk at 30 s")
		if counts.disk.Load() != 2 {
			t.Fatalf("disk reads at 30 s = %d, want 2", counts.disk.Load())
		}
		time.Sleep(diskInterval)
		expectUpdate(t, c, "disk at 60 s")
		if counts.disk.Load() != 3 {
			t.Fatalf("disk reads at 60 s = %d, want 3", counts.disk.Load())
		}
		if cpu, memory, _, recording := counts.all(); cpu != 0 || memory != 0 || recording != 0 {
			t.Fatalf("disk-only reads = cpu %d memory %d recording %d, want none", cpu, memory, recording)
		}
	})
}

func TestSlowDeadlinesSurviveFastSampling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		s := Sampling{Disk: true, Memory: true, WakeAt: time.Now().Add(45 * time.Second)}
		c.start(s)
		defer c.Close()
		synctest.Wait()
		time.Sleep(10 * time.Second)
		s.Memory = false
		c.SetSampling(s)
		synctest.Wait()
		drainUpdates(c)
		time.Sleep(20*time.Second - time.Millisecond)
		expectNoUpdate(t, c, "before original disk deadline")
		time.Sleep(time.Millisecond)
		expectUpdate(t, c, "disk at 30 s")
		time.Sleep(15*time.Second - time.Millisecond)
		expectNoUpdate(t, c, "before scheduled wake")
		time.Sleep(time.Millisecond)
		expectUpdate(t, c, "scheduled wake at 45 s")
		if counts.disk.Load() != 2 {
			t.Fatal("scheduled wake sampled disk early")
		}
		time.Sleep(15 * time.Second)
		expectUpdate(t, c, "disk at 60 s")
		if counts.disk.Load() != 3 {
			t.Fatal("scheduled wake moved the disk deadline")
		}
	})
}

func TestMixedSamplingSamplesDiskOnDeadlineAcrossDemandChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, counts := newCountingClient(t)
		c.start(Sampling{Memory: true, Disk: true})
		defer c.Close()

		synctest.Wait()
		time.Sleep(10 * tickInterval) // t = 20 s
		synctest.Wait()
		if memory, disk := counts.memory.Load(), counts.disk.Load(); memory != 11 || disk != 1 {
			t.Fatalf("at 20 s memory=%d disk=%d, want 11/1", memory, disk)
		}

		// Toggling demand changes the ticker interval but must keep the 30 s
		// disk deadline intact instead of restarting it.
		c.SetSampling(Sampling{Disk: true})
		synctest.Wait()
		drainUpdates(c)
		time.Sleep(tickInterval) // t = 22 s
		expectNoUpdate(t, c, "disk-only after mixed")
		if counts.disk.Load() != 1 {
			t.Fatalf("disk reads during toggle = %d, want 1", counts.disk.Load())
		}

		c.SetSampling(Sampling{Memory: true, Disk: true})
		expectUpdate(t, c, "memory re-enabled")
		time.Sleep(4 * tickInterval) // t = 30 s
		expectUpdate(t, c, "disk deadline")
		if memory, disk := counts.memory.Load(), counts.disk.Load(); memory != 16 || disk != 2 {
			t.Fatalf("at 30 s memory=%d disk=%d, want 16/2", memory, disk)
		}

		time.Sleep(15 * tickInterval) // t = 60 s
		expectUpdate(t, c, "next disk deadline")
		if memory, disk := counts.memory.Load(), counts.disk.Load(); memory != 31 || disk != 3 {
			t.Fatalf("at 60 s memory=%d disk=%d, want 31/3", memory, disk)
		}
		if cpu, _, _, recording := counts.all(); cpu != 0 || recording != 0 {
			t.Fatalf("mixed reads = cpu %d recording %d, want none", cpu, recording)
		}
	})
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
	c, counts := startCountingClient(t, Sampling{})
	// Re-posting an empty mask (for example when demand is reconciled again)
	// must keep the worker dormant too.
	c.SetSampling(Sampling{})
	// One full 2 s tick proves the periodic path honours the mask too, not
	// just startup, and that an idle client never publishes.
	select {
	case <-c.Updates():
		t.Fatal("disabled sampling published an update")
	case <-time.After(tickInterval + 300*time.Millisecond):
	}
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
