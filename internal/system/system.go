// Package system reads CPU, memory and disk usage with the same calculations
// the owner's Waybar uses: CPU from the aggregate /proc/stat line over a delta,
// memory as Waybar's rounded GiB of MemTotal minus MemAvailable, and disk as the
// floored used-block percentage of "/". One 2 s ticker drives all three; disk is
// sampled every fifteenth tick, so no second timer exists.
//
// The same tick also feeds the CPU card: the cpuN lines are counted from the
// same /proc/stat read for the card's thread caption, and the aggregate
// percentage is appended to a fixed 30-sample ring for its graph. The card's remaining figures
// are read on demand only while it is open (the load average and the CPU package
// temperature), so no sensor is touched while every card is closed. The same tick scans /proc for
// gpu-screen-recorder to drive the recording dot.
package system

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	procStatPath  = "/proc/stat"
	procLoadPath  = "/proc/loadavg"
	procMemPath   = "/proc/meminfo"
	procRootPath  = "/proc"
	diskMountPath = "/"

	// The owner's screenrecording-indicator script looks for this process
	// with pgrep, so both a script launch and a direct run are detected.
	recordingProcess    = "gpu-screen-recorder"
	recordingCommPrefix = "gpu-screen-rec"

	tickInterval = 2 * time.Second
	// Waybar's CPU module takes a second sample 100 ms after its baseline so the
	// first delta is never a 2 s placeholder. This is a one-shot timer, not a
	// recurring one.
	cpuWarmup = 100 * time.Millisecond

	diskTicks = 15 // 15 * 2 s = the owner's 30 s disk interval
)

// Snapshot is the last reading of each module. An OK flag is false until its
// source has produced a readable value; a later read failure keeps the last
// good value rather than blanking the label.
type Snapshot struct {
	CPUPercent int
	CPUOK      bool
	// CPUThreads is the logical CPU count from the same /proc/stat read, for the
	// card's "12 threads" caption.
	CPUThreads  int
	MemoryGiB   float64
	MemoryOK    bool
	DiskPercent int
	DiskOK      bool
	Recording   bool
}

// LoadAverage is the kernel's 1, 5 and 15 minute run-queue average from
// /proc/loadavg.
type LoadAverage struct {
	One     float64
	Five    float64
	Fifteen float64
}

// Client keeps the last snapshot and signals Updates after every tick.
type Client struct {
	updates chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once

	mu       sync.Mutex
	snapshot Snapshot
	// history is the CPU card's sparkline ring, appended by the ticker under mu.
	history sampleRing

	logMu     sync.Mutex
	lastError string

	// CPU delta state is only touched by New before the run goroutine starts,
	// then by that goroutine alone.
	previous      cpuSample
	previousValid bool
}

// New reads the initial memory and disk values and a CPU baseline, then starts
// the single ticker. A second CPU sample follows 100 ms later so the label does
// not sit at "cpu --" until the first 2 s tick.
func New() *Client {
	c := &Client{
		updates: make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
		history: newSampleRing(CPUHistorySamples),
	}
	c.refreshMemory()
	c.refreshDisk()
	c.refreshRecording()
	c.baselineCPU()
	go c.run()
	return c
}

// Updates fires after each tick.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// Snapshot returns the last reading.
func (c *Client) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

// Close stops the ticker and waits for the goroutine to exit. Safe to call more
// than once.
func (c *Client) Close() {
	c.once.Do(func() { close(c.stop) })
	<-c.done
}

func (c *Client) run() {
	defer close(c.done)

	if c.previousValid {
		timer := time.NewTimer(cpuWarmup)
		select {
		case <-timer.C:
			// The warm-up sample covers only 100 ms, so it is published for the
			// label but not recorded: a 100 ms noise spike would ride the graph
			// for a full minute.
			c.refreshCPU(false)
			c.publish()
		case <-c.stop:
			timer.Stop()
			return
		}
	}

	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	ticks := 0
	for {
		select {
		case <-ticker.C:
			ticks++
			c.refreshCPU(true)
			c.refreshMemory()
			c.refreshRecording()
			if ticks%diskTicks == 0 {
				c.refreshDisk()
			}
			c.publish()
		case <-c.stop:
			return
		}
	}
}

func (c *Client) publish() {
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

// baselineCPU records the first /proc/stat read. The first usage needs a second
// read, which run takes after the warmup delay.
func (c *Client) baselineCPU() {
	sample, err := readCPUStat(procStatPath)
	if err != nil {
		c.logOnce(fmt.Errorf("cpu baseline: %w", err))
		return
	}
	c.previous, c.previousValid = sample, true
	c.clearLogError()
}

func (c *Client) refreshCPU(record bool) {
	sample, err := readCPUStat(procStatPath)
	if err != nil {
		// A one-off failure keeps the last good reading on screen; the label
		// only shows "cpu --" while no read has ever succeeded.
		c.logOnce(fmt.Errorf("cpu: %w", err))
		return
	}
	c.clearLogError()
	previous := c.previous
	hadPrevious := c.previousValid
	c.previous, c.previousValid = sample, true
	if !hadPrevious {
		return
	}
	usage, ok := cpuUsage(previous.aggregate.idle, previous.aggregate.total,
		sample.aggregate.idle, sample.aggregate.total)
	if ok {
		c.setCPU(usage, true)
	}
	// The per-core lines came from the same read, so the card's grid costs no
	// extra syscall and no extra tick.
	// The logical CPU count comes from the same read for the card's caption.
	if sample.threads > 0 {
		c.mu.Lock()
		c.snapshot.CPUThreads = sample.threads
		c.mu.Unlock()
	}
	// Record the same tick for the card's graph. A closed card reads nothing,
	// but the history is already there when it opens.
	if ok && record {
		c.mu.Lock()
		c.history.push(usage)
		c.mu.Unlock()
	}
}

func (c *Client) refreshMemory() {
	totalKB, availableKB, err := readMemInfo(procMemPath)
	if err != nil {
		c.logOnce(fmt.Errorf("memory: %w", err))
		return
	}
	c.clearLogError()
	c.setMemory(memoryGiB(totalKB, availableKB), true)
}

func (c *Client) refreshDisk() {
	var stats unix.Statfs_t
	if err := unix.Statfs(diskMountPath, &stats); err != nil {
		c.logOnce(fmt.Errorf("disk: %w", err))
		return
	}
	c.clearLogError()
	percentage, ok := diskPercent(stats.Blocks, stats.Bfree)
	c.setDisk(percentage, ok)
}

// refreshRecording runs on the same 2 s tick as CPU and memory, so the dot
// appears and disappears within one Waybar interval without a second timer.
func (c *Client) refreshRecording() {
	active, err := recordingRunning(procRootPath, os.Getpid())
	if err != nil {
		c.logOnce(fmt.Errorf("recording: %w", err))
		return
	}
	c.setRecording(active)
}

// recordingRunning looks for the recorder process the owner's pgrep check
// finds. obar's own pid is skipped because the scan belongs to obar. It reads
// /proc/<pid>/comm first and only opens the full cmdline for a name that could
// be the recorder; reading every cmdline makes the 2 s scan noticeably more
// expensive because procfs has to copy another process's argv.
func recordingRunning(root string, selfPID int) (bool, error) {
	directory, err := os.Open(root)
	if err != nil {
		return false, err
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return false, err
	}
	buffer := make([]byte, 4096)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil || pid == selfPID {
			continue
		}
		if !bytes.Contains(readProcFile(root+"/"+name+"/comm", buffer), []byte(recordingCommPrefix)) {
			continue
		}
		if cmdlineHasRecorder(readProcFile(root+"/"+name+"/cmdline", buffer)) {
			return true, nil
		}
	}
	return false, nil
}

// readProcFile reads the first buffer-sized chunk of path. Processes come and
// go during the scan and other users' files may be unreadable, so a failed
// read is simply empty.
func readProcFile(path string, buffer []byte) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	n, _ := file.Read(buffer)
	file.Close()
	if n <= 0 {
		return nil
	}
	return buffer[:n]
}

// cmdlineHasRecorder matches any argument, mirroring pgrep -f: a wrapper such
// as "bash -c 'gpu-screen-recorder ...'" counts as much as the binary itself.
func cmdlineHasRecorder(cmdline []byte) bool {
	for _, argument := range bytes.Split(cmdline, []byte{0}) {
		if bytes.Contains(argument, []byte(recordingProcess)) {
			return true
		}
	}
	return false
}

func (c *Client) setCPU(percentage int, ok bool) {
	c.mu.Lock()
	c.snapshot.CPUPercent, c.snapshot.CPUOK = percentage, ok
	c.mu.Unlock()
}

func (c *Client) setMemory(gib float64, ok bool) {
	c.mu.Lock()
	c.snapshot.MemoryGiB, c.snapshot.MemoryOK = gib, ok
	c.mu.Unlock()
}

func (c *Client) setDisk(percentage int, ok bool) {
	c.mu.Lock()
	c.snapshot.DiskPercent, c.snapshot.DiskOK = percentage, ok
	c.mu.Unlock()
}

func (c *Client) setRecording(active bool) {
	c.mu.Lock()
	c.snapshot.Recording = active
	c.mu.Unlock()
}

// logOnce logs one message per distinct failure, so a permanently missing
// source does not fill the journal every 2 s.
func (c *Client) logOnce(err error) {
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.lastError == err.Error() {
		return
	}
	c.lastError = err.Error()
	log.Printf("obar: system: %v", err)
}

// clearLogError arms logOnce again after a successful read, so a later repeat
// of the same failure is reported once more.
func (c *Client) clearLogError() {
	c.logMu.Lock()
	c.lastError = ""
	c.logMu.Unlock()
}

// cpuTimes holds the two counters cpuUsage needs from the aggregate
// /proc/stat line.
type cpuTimes struct {
	idle  uint64
	total uint64
}

// cpuSample is one /proc/stat read: the aggregate "cpu" line and the number of
// logical CPUs. The per-core lines are counted, not parsed, because the card
// shows one aggregate graph and a thread count.
type cpuSample struct {
	aggregate cpuTimes
	threads   int
}

func readCPUStat(path string) (cpuSample, error) {
	file, err := os.Open(path)
	if err != nil {
		return cpuSample{}, err
	}
	defer file.Close()
	return parseCPUStat(file)
}

// parseCPUStat reads the aggregate "cpu" line and counts the cpuN lines,
// returning idle+iowait and the sum of every field, exactly as Waybar's Linux
// CPU module does. guest and guest_nice are included because Waybar sums the
// whole line. The scan stops at the first line that is not a CPU line.
func parseCPUStat(r io.Reader) (cpuSample, error) {
	var sample cpuSample
	var found bool
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu") {
			break
		}
		label, _, _ := strings.Cut(line, " ")
		if label != "cpu" {
			sample.threads++
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			return cpuSample{}, fmt.Errorf("cpu line has %d fields", len(fields)-1)
		}
		values := make([]uint64, len(fields)-1)
		var total uint64
		for i, field := range fields[1:] {
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return cpuSample{}, fmt.Errorf("cpu field %d: %w", i, err)
			}
			values[i] = value
			total += value
		}
		// idle is field 3, iowait field 4 after the label.
		sample.aggregate, found = cpuTimes{idle: values[3] + values[4], total: total}, true
	}
	if err := scanner.Err(); err != nil {
		return cpuSample{}, err
	}
	if !found {
		return cpuSample{}, errors.New("no aggregate cpu line")
	}
	return sample, nil
}

// cpuUsage is 100 * (1 - Δ(idle+iowait)/Δtotal), floored to an integer and
// clamped to 0..100. The boolean is false when the counters did not advance.
func cpuUsage(previousIdle, previousTotal, idle, total uint64) (int, bool) {
	if total <= previousTotal || idle < previousIdle {
		return 0, false
	}
	deltaTotal := total - previousTotal
	deltaIdle := idle - previousIdle
	if deltaIdle > deltaTotal {
		deltaIdle = deltaTotal
	}
	usage := int((deltaTotal - deltaIdle) * 100 / deltaTotal)
	if usage > 100 {
		usage = 100
	}
	return usage, true
}

func readMemInfo(path string) (totalKB, availableKB uint64, err error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	return parseMemInfo(file)
}

func parseMemInfo(r io.Reader) (totalKB, availableKB uint64, err error) {
	var hasTotal, hasAvailable bool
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
		}
		if hasTotal && hasAvailable {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, err
	}
	if !hasTotal || !hasAvailable {
		return 0, 0, errors.New("MemTotal or MemAvailable missing")
	}
	return totalKB, availableKB, nil
}

// memoryGiB reproduces Waybar's internal value: used kB rounded to 0.01 GiB.
// The label prints one decimal but the unit is GiB even though Waybar writes
// "gb".
func memoryGiB(totalKB, availableKB uint64) float64 {
	if availableKB > totalKB {
		availableKB = totalKB
	}
	usedKB := float64(totalKB - availableKB)
	return 0.01 * math.Round(usedKB/10485.76)
}

// diskPercent is (blocks - bfree) * 100 / blocks with integer division, the
// same floor Waybar's disk module uses. bfree rather than bavail is deliberate:
// Waybar reports used blocks, so this differs from df's percentage.
func diskPercent(blocks, bfree uint64) (int, bool) {
	if blocks == 0 {
		return 0, false
	}
	if bfree > blocks {
		bfree = blocks
	}
	return int((blocks - bfree) * 100 / blocks), true
}
