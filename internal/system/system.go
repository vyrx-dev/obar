// Package system reads CPU, memory and disk usage with the same calculations
// the owner's Waybar uses: CPU from the aggregate /proc/stat line over a delta,
// memory as Waybar's rounded GiB of MemTotal minus MemAvailable, and disk as the
// floored used-block percentage of "/". One 2 s ticker drives all three; disk is
// sampled every fifteenth tick, so no second timer exists. The same tick scans
// /proc for gpu-screen-recorder to drive the recording dot.
package system

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/bits"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	procStatPath  = "/proc/stat"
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
	CPUPercent  int
	CPUOK       bool
	MemoryGiB   float64
	MemoryOK    bool
	DiskPercent int
	DiskOK      bool
	Recording   bool
}

// Client keeps the last snapshot and signals Updates after every tick.
type Client struct {
	updates chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once

	mu       sync.Mutex
	snapshot Snapshot

	logMu     sync.Mutex
	lastError string

	// CPU delta state is only touched by New before the run goroutine starts,
	// then by that goroutine alone.
	previousIdle  uint64
	previousTotal uint64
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
			c.refreshCPU()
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
			c.refreshCPU()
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
	idle, total, err := readCPUStat(procStatPath)
	if err != nil {
		c.logOnce(fmt.Errorf("cpu baseline: %w", err))
		return
	}
	c.previousIdle, c.previousTotal, c.previousValid = idle, total, true
	c.clearLogError()
}

func (c *Client) refreshCPU() {
	idle, total, err := readCPUStat(procStatPath)
	if err != nil {
		// A one-off failure keeps the last good reading on screen; the label
		// only shows "cpu --" while no read has ever succeeded.
		c.logOnce(fmt.Errorf("cpu: %w", err))
		return
	}
	c.clearLogError()
	previousIdle, previousTotal := c.previousIdle, c.previousTotal
	hadPrevious := c.previousValid
	c.previousIdle, c.previousTotal, c.previousValid = idle, total, true
	if !hadPrevious {
		return
	}
	usage, ok := cpuUsage(previousIdle, previousTotal, idle, total)
	if ok {
		c.setCPU(usage, true)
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

func readCPUStat(path string) (idle, total uint64, err error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	return parseCPUStat(file)
}

// parseCPUStat reads the aggregate "cpu" line and returns idle+iowait and the
// sum of every field, exactly as Waybar's Linux CPU module does. guest and
// guest_nice are included because Waybar sums the whole line.
func parseCPUStat(r io.Reader) (idle, total uint64, err error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		return parseCPUCounterLine(strings.Fields(line)[1:])
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, err
	}
	return 0, 0, errors.New("no aggregate cpu line")
}

// parseCPUCounterLine parses the counter fields after the cpu label. idle is
// idle+iowait and total is the sum of the eight accounting fields, exactly as
// Waybar does. guest and guest_nice are deliberately ignored: Linux already
// includes them in user and nice, so summing the whole line would double-count
// virtual-machine time and inflate the busy share.
func parseCPUCounterLine(fields []string) (idle, total uint64, err error) {
	if len(fields) < 5 {
		return 0, 0, fmt.Errorf("cpu line has %d fields", len(fields))
	}
	accounting := len(fields)
	if accounting > 8 {
		accounting = 8
	}
	values := make([]uint64, accounting)
	for i := 0; i < accounting; i++ {
		value, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("cpu field %d: %w", i, err)
		}
		values[i] = value
		total = saturatingAdd(total, value)
	}
	// idle is field 3, iowait field 4 after the cpu label.
	return saturatingAdd(values[3], values[4]), total, nil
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
// Waybar reports used blocks, so this differs from df's percentage. The
// multiplication goes through bits.Mul64/bits.Div64 so an enormous block count
// cannot wrap and report a bogus reading.
func diskPercent(blocks, bfree uint64) (int, bool) {
	if blocks == 0 {
		return 0, false
	}
	if bfree > blocks {
		bfree = blocks
	}
	used := blocks - bfree
	if used == 0 {
		return 0, true
	}
	high, low := bits.Mul64(used, 100)
	percentage, _ := bits.Div64(high, low, blocks)
	if percentage > 100 {
		percentage = 100
	}
	return int(percentage), true
}
