// Package system reads CPU, memory and disk usage with the same calculations
// the owner's Waybar uses: CPU from the aggregate /proc/stat line over a delta,
// memory as Waybar's rounded GiB of MemTotal minus MemAvailable, and disk as the
// floored used-block percentage of "/". One worker samples CPU, memory and recording
// every 2 s, disk every 30 s, and wakes for scheduled refreshes. Without fast
// consumers it sleeps until the earliest deadline.
//
// Sampling selects which of those reads the shared worker performs, so a bar
// layout without the matching modules costs no /proc reads at all.
package system

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	procStatPath  = "/proc/stat"
	procMemPath   = "/proc/meminfo"
	procRootPath  = "/proc"
	diskMountPath = "/"

	tickInterval = 2 * time.Second
	diskInterval = 30 * time.Second
	// Waybar's CPU module takes a second sample 100 ms after its baseline so the
	// first delta is never a 2 s placeholder. This is a one-shot timer, not a
	// recurring one.
	cpuWarmup = 100 * time.Millisecond
)

// recordingProcesses lists the Linux Wayland screen recorders the bar detects
// and can stop. Linux truncates /proc/<pid>/comm to 15 bytes (TASK_COMM_LEN-1).
var recordingProcesses = []struct {
	name []byte
	comm []byte
}{
	{name: []byte("gpu-screen-recorder"), comm: []byte("gpu-screen-reco")},
	{name: []byte("wf-recorder"), comm: []byte("wf-recorder")},
	{name: []byte("wl-screenrec"), comm: []byte("wl-screenrec")},
}

// Sampling chooses which system metrics the shared worker actually reads.
// Heartbeat asks for the shared 2 s tick and Updates signal without probing any
// metric, for open cards. WakeAt requests a single update for slower consumers.
type Sampling struct {
	CPU       bool
	Memory    bool
	Disk      bool
	Recording bool
	Heartbeat bool
	WakeAt    time.Time
}

// SamplingAll keeps the original behaviour: New reads every metric.
var SamplingAll = Sampling{CPU: true, Memory: true, Disk: true, Recording: true}

func (s Sampling) fast() bool {
	return s.CPU || s.Memory || s.Recording || s.Heartbeat
}

// readers holds the side-effecting probes. Production uses the package
// functions; tests replace them so a disabled mask can be proven to make no
// read at all.
type readers struct {
	cpu             func(path string) (idle, total uint64, err error)
	memory          func(path string) (totalKB, availableKB uint64, err error)
	disk            func(path string) (unix.Statfs_t, error)
	recording       func(root string, selfPID int) (bool, error)
	recordingDetail func(root string, selfPID int) (RecordingInfo, bool, error)
}

// Snapshot is the last reading of each module. An OK flag is false until its
// source has produced a readable value; a later read failure keeps the last
// good value rather than blanking the label.
type Snapshot struct {
	CPUPercent    int
	CPUOK         bool
	MemoryGiB     float64
	MemoryOK      bool
	DiskPercent   int
	DiskOK        bool
	Recording     bool
	RecordingInfo RecordingInfo
}

// Client keeps the last snapshot and signals Updates after every tick.
type Client struct {
	updates chan struct{}
	stop    chan struct{}
	done    chan struct{}
	// samplingCh carries a newer mask to the worker. It is buffered and
	// coalesced: the main loop never blocks on it and only the last mask
	// matters.
	samplingCh chan Sampling
	once       sync.Once

	readers readers

	mu       sync.Mutex
	snapshot Snapshot

	logMu     sync.Mutex
	lastError string

	// CPU delta state is only touched by New before the run goroutine starts,
	// then by that goroutine alone.
	previousIdle  uint64
	previousTotal uint64
	previousValid bool

	// Owned by the same worker and allocated only on recording demand.
	recorderPID string
	procBuffer  []byte
}

// NewWithSampling reads only the metrics the mask enables and starts the shared
// worker. A second CPU sample follows 100 ms later so the label does not sit at
// "cpu --" until the first 2 s tick.
func NewWithSampling(sampling Sampling) *Client {
	c := newClient()
	c.start(sampling)
	return c
}

// newClient builds the channels every client needs. Tests fill the read hooks
// before start.
func newClient() *Client {
	c := &Client{
		updates:    make(chan struct{}, 1),
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
		samplingCh: make(chan Sampling, 1),
		readers: readers{
			cpu:    readCPUStat,
			memory: readMemInfo,
			disk: func(path string) (unix.Statfs_t, error) {
				var stats unix.Statfs_t
				err := unix.Statfs(path, &stats)
				return stats, err
			},
		},
	}
	c.readers.recording = c.recordingRunning
	c.readers.recordingDetail = c.recordingDetail
	return c
}

// start takes the startup samples the mask allows, then runs the shared worker.
func (c *Client) start(sampling Sampling) {
	if sampling.CPU {
		c.baselineCPU()
	}
	if sampling.Memory {
		c.refreshMemory()
	}
	if sampling.Disk {
		c.refreshDisk()
	}
	if sampling.Recording {
		c.refreshRecording()
	}
	go c.run(sampling)
}

// Updates fires after each tick.
func (c *Client) Updates() <-chan struct{} { return c.updates }

// SetSampling switches which metrics the shared worker reads. It is safe to
// call from the main loop while the worker samples: the mask travels over a
// coalesced buffered channel, so a newer value simply replaces a pending one.
// The worker samples a newly enabled metric at once instead of waiting for the
// next 2 s or 30 s tick.
func (c *Client) SetSampling(sampling Sampling) {
	// Drop a pending mask; this one supersedes it. Then offer the newest value
	// without blocking, even after Close when no worker is left to receive it.
	select {
	case <-c.samplingCh:
	default:
	}
	select {
	case c.samplingCh <- sampling:
	default:
	}
}

// Snapshot returns the last reading.
func (c *Client) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

// Close stops sampling and waits for the goroutine to exit. Safe to call more
// than once.
func (c *Client) Close() {
	c.once.Do(func() { close(c.stop) })
	<-c.done
}

// run owns the sampling mask. SetSampling only posts to samplingCh, so the
// mask and the CPU baseline have a single writer and need no locking. With no
// demand the timer is stopped and its channel nil, leaving the worker blocked
// on stop and samplingCh with no timer or wakeups at all.
func (c *Client) run(sampling Sampling) {
	defer close(c.done)

	var timer *time.Timer
	var tickC <-chan time.Time
	var nextFast, nextDisk time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	schedule := func() {
		// Fast consumers already wake every 2 s. Fold slow reads into that
		// tick, but retain their deadlines when fast demand disappears.
		next := nextFast
		if next.IsZero() {
			next = nextDisk
			if wake := sampling.WakeAt; !wake.IsZero() && (next.IsZero() || wake.Before(next)) {
				next = wake
			}
		}
		if next.IsZero() {
			if timer != nil {
				timer.Stop()
				tickC = nil
			}
			return
		}
		if timer == nil {
			timer = time.NewTimer(time.Until(next))
		} else {
			timer.Reset(time.Until(next))
		}
		tickC = timer.C
	}

	// The warm-up is a one-shot timer, only armed while CPU sampling is on.
	var warmup *time.Timer
	var warmupC <-chan time.Time
	stopWarmup := func() {
		if warmup != nil {
			warmup.Stop()
			warmup = nil
			warmupC = nil
		}
	}
	startWarmup := func() {
		stopWarmup()
		warmup = time.NewTimer(cpuWarmup)
		warmupC = warmup.C
	}
	// start already took a CPU baseline when the mask enabled it; the delayed
	// second read is what turns that baseline into a reading.
	if sampling.CPU && c.previousValid {
		startWarmup()
	}
	// start already sampled disk when the mask enabled it.
	now := time.Now()
	if sampling.fast() {
		nextFast = now.Add(tickInterval)
	}
	if sampling.Disk {
		nextDisk = now.Add(diskInterval)
	}
	schedule()

	for {
		select {
		case <-tickC:
			now := time.Now()
			if sampling.fast() {
				nextFast = now.Add(tickInterval)
			}
			if !now.Before(sampling.WakeAt) {
				sampling.WakeAt = time.Time{}
			}
			if sampling.CPU && warmupC == nil {
				c.refreshCPU()
			}
			if sampling.Memory {
				c.refreshMemory()
			}
			if sampling.Recording {
				c.refreshRecording()
			}
			if sampling.Disk && (nextDisk.IsZero() || !now.Before(nextDisk)) {
				c.refreshDisk()
				nextDisk = now.Add(diskInterval)
			}
			schedule()
			c.publish()
		case <-warmupC:
			warmup = nil
			warmupC = nil
			if sampling.CPU {
				c.refreshCPU()
				c.publish()
			}
		case next := <-c.samplingCh:
			if next == sampling {
				continue
			}
			old := sampling
			now := time.Now()
			if next.CPU && !old.CPU {
				// A stale baseline would report the whole disabled window as
				// one busy delta, so start over and take the first reading
				// after the same 100 ms warm-up a fresh client uses.
				c.previousValid = false
				c.baselineCPU()
				if c.previousValid {
					startWarmup()
				}
			}
			if !next.CPU {
				c.previousValid = false
				stopWarmup()
			}
			sampled := false
			if next.Memory && !old.Memory {
				c.refreshMemory()
				sampled = true
			}
			if next.Disk && (!old.Disk || nextDisk.IsZero() || !now.Before(nextDisk)) {
				c.refreshDisk()
				nextDisk = now.Add(diskInterval)
				sampled = true
			}
			if !next.Disk {
				nextDisk = time.Time{}
			}
			if next.Recording && !old.Recording {
				c.refreshRecording()
				sampled = true
			}
			if !next.fast() {
				nextFast = time.Time{}
			} else if !old.fast() {
				nextFast = now.Add(tickInterval)
			}
			sampling = next
			schedule()
			if sampled {
				c.publish()
			}
		case <-c.stop:
			stopWarmup()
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
	idle, total, err := c.readers.cpu(procStatPath)
	if err != nil {
		c.logOnce(fmt.Errorf("cpu baseline: %w", err))
		return
	}
	c.previousIdle, c.previousTotal, c.previousValid = idle, total, true
	c.clearLogError()
}

func (c *Client) refreshCPU() {
	idle, total, err := c.readers.cpu(procStatPath)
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
	totalKB, availableKB, err := c.readers.memory(procMemPath)
	if err != nil {
		c.logOnce(fmt.Errorf("memory: %w", err))
		return
	}
	c.clearLogError()
	c.setMemory(memoryGiB(totalKB, availableKB), true)
}

func (c *Client) refreshDisk() {
	stats, err := c.readers.disk(diskMountPath)
	if err != nil {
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
	var info RecordingInfo
	active := false
	var err error
	if c.readers.recordingDetail != nil {
		info, active, err = c.readers.recordingDetail(procRootPath, os.Getpid())
	} else if c.readers.recording != nil {
		active, err = c.readers.recording(procRootPath, os.Getpid())
	}
	if err != nil {
		c.logOnce(fmt.Errorf("recording: %w", err))
		return
	}
	if !active {
		info = RecordingInfo{}
	}
	c.setRecording(active, info)
}

// recordingRunning checks the last match first. Recheck process identity,
// ownership, and liveness because the process may have exited or its PID may
// now belong to another program.
func (c *Client) recordingRunning(root string, selfPID int) (bool, error) {
	return c.recordingRunningForUID(root, selfPID, os.Getuid())
}

// recordingDetail returns the system snapshot's detailed recorder identity.
func (c *Client) recordingDetail(root string, selfPID int) (RecordingInfo, bool, error) {
	return c.recordingDetailForUID(root, selfPID, os.Getuid())
}

// IsRecording performs a live /proc scan for any supported screen recorder
// owned by the current user, independent of the 2 s worker snapshot.
func IsRecording() (bool, error) {
	return isRecording(procRootPath, os.Getpid(), os.Getuid())
}

func isRecording(root string, selfPID, selfUID int) (bool, error) {
	buffer := make([]byte, 4096)
	self := strconv.Itoa(selfPID)
	directory, err := os.Open(root)
	if err != nil {
		return false, err
	}
	defer directory.Close()
	for {
		names, err := directory.Readdirnames(64)
		for _, name := range names {
			if name != self && isPID(name) &&
				procIsRecorder(root, name, buffer) &&
				procOwnedAndAlive(root, name, selfUID, buffer) {
				return true, nil
			}
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
}

func (c *Client) recordingRunningForUID(root string, selfPID, selfUID int) (bool, error) {
	_, active, err := c.recordingDetailForUID(root, selfPID, selfUID)
	return active, err
}

// recordingDetailForUID reuses the cached matching recorder PID and returns
// its process identity plus start timestamp when readable. It performs the
// same single /proc scan as before; stat parsing runs only for a match.
func (c *Client) recordingDetailForUID(root string, selfPID, selfUID int) (RecordingInfo, bool, error) {
	if c.procBuffer == nil {
		c.procBuffer = make([]byte, 4096)
	}
	self := strconv.Itoa(selfPID)
	matches := func(pid string) bool {
		return procIsRecorder(root, pid, c.procBuffer) &&
			procOwnedAndAlive(root, pid, selfUID, c.procBuffer)
	}
	if pid := c.recorderPID; pid != "" && pid != self && matches(pid) {
		return c.inspectRecorder(root, pid), true, nil
	}
	c.recorderPID = ""

	directory, err := os.Open(root)
	if err != nil {
		return RecordingInfo{}, false, err
	}
	defer directory.Close()
	for {
		names, err := directory.Readdirnames(64)
		for _, name := range names {
			if name != self && isPID(name) && matches(name) {
				c.recorderPID = name
				return c.inspectRecorder(root, name), true, nil
			}
		}
		if err == io.EOF {
			return RecordingInfo{}, false, nil
		}
		if err != nil {
			return RecordingInfo{}, false, err
		}
	}
}

// procIsRecorder checks comm first because reading argv is more expensive; a
// cmdline read only happens for an exact match on the truncated Linux comm.
func procIsRecorder(root, pid string, buffer []byte) bool {
	comm := bytes.TrimSuffix(readProcFile(root+"/"+pid+"/comm", buffer), []byte{'\n'})
	for _, recorder := range recordingProcesses {
		if bytes.Equal(comm, recorder.comm) {
			return cmdlineMatchesExact(readProcFile(root+"/"+pid+"/cmdline", buffer), recorder.name)
		}
	}
	return false
}

// cmdlineMatchesExact verifies argv[0]'s executable basename matches name
// exactly, so unrelated tools like wf-recorder-gui or wrapper shells never match.
func cmdlineMatchesExact(cmdline, name []byte) bool {
	if len(cmdline) == 0 {
		return false
	}
	argv0 := cmdline
	if nul := bytes.IndexByte(cmdline, 0); nul >= 0 {
		argv0 = cmdline[:nul]
	}
	if len(argv0) == 0 {
		return false
	}
	if slash := bytes.LastIndexByte(argv0, '/'); slash >= 0 {
		argv0 = argv0[slash+1:]
	}
	return bytes.Equal(argv0, name)
}

// procOwnedAndAlive verifies real UID matches selfUID and the process is not a
// zombie or dead.
func procOwnedAndAlive(root, pid string, selfUID int, buffer []byte) bool {
	status := readProcFile(root+"/"+pid+"/status", buffer)
	uid, ok := procUID(status)
	if !ok || uid != selfUID {
		return false
	}
	state, ok := procState(status)
	return ok && state != 'Z' && state != 'X' && state != 'x'
}

// recordingTarget pins a specific recorder process instance across SIGINT,
// exit polling, and SIGKILL escalation.
type recordingTarget interface {
	Signal(sig unix.Signal) error
	Exited() bool
	Close()
}

type targetOpener func(procRoot string, pid, selfUID int, buffer []byte) (recordingTarget, error)

// RunRecordCommand executes a custom OBAR_RECORD_CMD override in its own
// process group with bounded cleanup on cancellation.
func RunRecordCommand(ctx context.Context, command string) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	var cmd *exec.Cmd
	if path, err := exec.LookPath(command); err == nil {
		cmd = exec.CommandContext(ctx, path)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// StopOrRunRecording runs OBAR_RECORD_CMD when set (with a 30 s cap) or
// otherwise stops active owned recorders natively (with a 10 s cap). An
// optional stopFn overrides StopRecording for tests.
func StopOrRunRecording(ctx context.Context, stopFn func(context.Context) error) error {
	if command := strings.TrimSpace(os.Getenv("OBAR_RECORD_CMD")); command != "" {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return RunRecordCommand(runCtx, command)
	}
	if stopFn == nil {
		stopFn = StopRecording
	}
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return stopFn(runCtx)
}

// StopRecording asks every running screen recorder owned by the current user
// to stop gracefully with SIGINT, escalating to SIGKILL after a grace period.
func StopRecording(ctx context.Context) error {
	return stopRecording(ctx, procRootPath, os.Getpid(), os.Getuid(), openLiveRecorderTarget, 100*time.Millisecond, 5*time.Second)
}

// stopRecording is the testable core of StopRecording. Targets are pinned via
// pidfd at discovery time so a reused PID or newly started recorder can never
// receive stale signals.
func stopRecording(ctx context.Context, procRoot string, selfPID, selfUID int, openTarget targetOpener, pollInterval, gracePeriod time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pollInterval <= 0 {
		pollInterval = 100 * time.Millisecond
	}
	if gracePeriod < 0 {
		gracePeriod = 0
	}
	targets, err := openRecorderTargets(ctx, procRoot, selfPID, selfUID, openTarget)
	if err != nil {
		return err
	}
	defer func() {
		for _, target := range targets {
			target.Close()
		}
	}()
	return stopRecordingTargets(ctx, targets, pollInterval, gracePeriod)
}

// stopRecordingTargets runs the shared graceful SIGINT then bounded SIGKILL
// escalation against already pinned targets.
func stopRecordingTargets(ctx context.Context, targets []recordingTarget, pollInterval, gracePeriod time.Duration) error {
	if len(targets) == 0 {
		return nil
	}
	var signalErr error
	recordSignalErr := func(err error) {
		if err != nil && !errors.Is(err, unix.ESRCH) && signalErr == nil {
			signalErr = err
		}
	}
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		recordSignalErr(target.Signal(unix.SIGINT))
	}

	remaining := append([]recordingTarget(nil), targets...)
	timer := time.NewTimer(gracePeriod)
	defer timer.Stop()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		remaining = filterRemainingTargets(remaining)
		if len(remaining) == 0 {
			return signalErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			for _, target := range remaining {
				if err := ctx.Err(); err != nil {
					return err
				}
				if target.Exited() {
					continue
				}
				recordSignalErr(target.Signal(unix.SIGKILL))
			}
			return signalErr
		case <-ticker.C:
		}
	}
}

func openRecorderTargets(ctx context.Context, procRoot string, selfPID, selfUID int, openTarget targetOpener) ([]recordingTarget, error) {
	directory, err := os.Open(procRoot)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	self := strconv.Itoa(selfPID)
	buffer := make([]byte, 4096)
	var targets []recordingTarget
	closeAll := func() {
		for _, target := range targets {
			target.Close()
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			closeAll()
			return nil, err
		}
		names, err := directory.Readdirnames(64)
		for _, name := range names {
			if ctxErr := ctx.Err(); ctxErr != nil {
				closeAll()
				return nil, ctxErr
			}
			if name == self || !isPID(name) {
				continue
			}
			if !procIsRecorder(procRoot, name, buffer) || !procOwnedAndAlive(procRoot, name, selfUID, buffer) {
				continue
			}
			pid, convErr := strconv.Atoi(name)
			if convErr != nil {
				continue
			}
			target, openErr := openTarget(procRoot, pid, selfUID, buffer)
			if openErr != nil {
				closeAll()
				return nil, openErr
			}
			if target != nil {
				targets = append(targets, target)
			}
		}
		if err == io.EOF {
			return targets, nil
		}
		if err != nil {
			closeAll()
			return nil, err
		}
	}
}

func filterRemainingTargets(targets []recordingTarget) []recordingTarget {
	alive := targets[:0]
	for _, target := range targets {
		if !target.Exited() {
			alive = append(alive, target)
		}
	}
	return alive
}

// openLiveRecorderTarget pins a live recorder via Linux pidfd (5.3+) and
// re-verifies identity and ownership after opening the handle so PID reuse
// between scan and signal is impossible. If pidfd_open is unavailable or fails
// for a reason other than ESRCH (process exited), it fails closed rather than
// falling back to a racy PID kill.
func openLiveRecorderTarget(procRoot string, pid, selfUID int, buffer []byte) (recordingTarget, error) {
	return openPidfdRecorderTarget(procRoot, pid, selfUID, unix.PidfdOpen, buffer)
}

func openPidfdRecorderTarget(procRoot string, pid, selfUID int, pidfdOpen func(int, int) (int, error), buffer []byte) (recordingTarget, error) {
	pidText := strconv.Itoa(pid)
	fd, err := pidfdOpen(pid, 0)
	if err != nil {
		if errors.Is(err, unix.ESRCH) {
			return nil, nil
		}
		return nil, fmt.Errorf("pidfd_open(%d): %w", pid, err)
	}
	// Re-verify AFTER opening the pidfd: because fd pins the exact struct pid
	// instance in the kernel, a post-open match guarantees fd points to our
	// recorder for its entire lifetime.
	if !procIsRecorder(procRoot, pidText, buffer) || !procOwnedAndAlive(procRoot, pidText, selfUID, buffer) {
		_ = unix.Close(fd)
		return nil, nil
	}
	return &pidfdTarget{fd: fd}, nil
}

type pidfdTarget struct {
	fd int
}

func (t *pidfdTarget) Signal(sig unix.Signal) error {
	return unix.PidfdSendSignal(t.fd, sig, nil, 0)
}

func (t *pidfdTarget) Exited() bool {
	fds := []unix.PollFd{{Fd: int32(t.fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, 0)
	if err != nil {
		return errors.Is(err, unix.EBADF)
	}
	return n > 0 && (fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL)) != 0
}

func (t *pidfdTarget) Close() {
	if t.fd >= 0 {
		_ = unix.Close(t.fd)
		t.fd = -1
	}
}

// procUID returns the real UID from the first Uid: line of /proc/<pid>/status.
func procUID(status []byte) (int, bool) {
	for _, line := range bytes.Split(status, []byte{'\n'}) {
		if !bytes.HasPrefix(line, []byte("Uid:")) {
			continue
		}
		fields := strings.Fields(string(line))
		if len(fields) < 2 {
			return 0, false
		}
		uid, err := strconv.Atoi(fields[1])
		if err != nil {
			return 0, false
		}
		return uid, true
	}
	return 0, false
}

// procState returns the single-letter process state from /proc/<pid>/status.
func procState(status []byte) (byte, bool) {
	for _, line := range bytes.Split(status, []byte{'\n'}) {
		if !bytes.HasPrefix(line, []byte("State:")) {
			continue
		}
		fields := strings.Fields(string(line))
		if len(fields) < 2 || len(fields[1]) == 0 {
			return 0, false
		}
		return fields[1][0], true
	}
	return 0, false
}

func isPID(name string) bool {
	for i := 0; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return name != ""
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

func (c *Client) setRecording(active bool, info RecordingInfo) {
	c.mu.Lock()
	c.snapshot.Recording = active
	c.snapshot.RecordingInfo = info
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
