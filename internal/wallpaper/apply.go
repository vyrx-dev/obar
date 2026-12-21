package wallpaper

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type runningEntry struct {
	PID        int    `json:"pid"`
	StartTicks uint64 `json:"start_ticks"`
	Path       string `json:"path"`
}

type runningRegistry struct {
	Outputs map[string]runningEntry `json:"outputs"`
}

// Manager launches detached swaybg processes and tracks the active PID per
// output in a shared runtime file so obar and opill share live wallpaper state
// across restarts and shell switches without flicker or orphaned processes.
type Manager struct {
	mu           sync.Mutex
	children     map[string]*child
	closing      bool
	closeCh      chan struct{}
	pending      sync.WaitGroup
	registryPath string
}

type child struct {
	cmd        *exec.Cmd
	pid        int
	startTicks uint64
	done       chan struct{}
	exitErr    error
	stopping   atomic.Bool
}

// applyStartupGrace is how long Apply waits after starting swaybg to catch an
// immediate failure (bad image, compositor error) before retiring the previous
// wallpaper or updating the shared registry.
var applyStartupGrace = 120 * time.Millisecond

// NewManager returns a manager backed by the default shared runtime registry.
func NewManager() *Manager {
	return &Manager{
		children:     make(map[string]*child),
		closeCh:      make(chan struct{}),
		registryPath: defaultRegistryPath(),
	}
}

func (m *Manager) closeChannelLocked() chan struct{} {
	if m.closeCh == nil {
		m.closeCh = make(chan struct{})
	}
	return m.closeCh
}

func defaultRegistryPath() string {
	name := "obar-swaybg.json"
	if display := filepath.Base(strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY"))); display != "" &&
		display != "." && display != ".." && display != string(filepath.Separator) &&
		!strings.ContainsRune(display, filepath.Separator) {
		name = "obar-swaybg-" + display + ".json"
	}
	if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" {
		return filepath.Join(runtimeDir, name)
	}
	statePath, err := StatePath()
	if err != nil {
		return ""
	}
	dir := filepath.Join(filepath.Dir(statePath), "runtime")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

// IsActive reports whether a detached swaybg started by obar or opill is
// currently running on output with the exact wallpaper path.
func (m *Manager) IsActive(output, path string) bool {
	if output == "" || path == "" {
		return false
	}
	lockFile, err := m.lockRegistry(false)
	if err != nil {
		return false
	}
	defer unlockRegistry(lockFile)

	m.mu.Lock()
	reg := m.loadRegistryLocked()
	entry, ok := reg.Outputs[output]
	m.mu.Unlock()
	if !ok || entry.Path != path || entry.PID <= 0 {
		return false
	}
	return processMatches(entry.PID, entry.StartTicks)
}

// Apply starts a new detached swaybg showing path on output and then retires
// any previously tracked swaybg for that output (from this or a previous run).
func (m *Manager) Apply(output, path string) error {
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return errors.New("wallpaper: manager closed")
	}
	closeCh := m.closeChannelLocked()
	m.pending.Add(1)
	m.mu.Unlock()
	defer m.pending.Done()

	binary, err := exec.LookPath("swaybg")
	if err != nil {
		return fmt.Errorf("wallpaper: swaybg: %w", err)
	}

	cmd := exec.Command(binary, "-o", output, "-i", path, "-m", "fill")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("wallpaper: start swaybg for %s: %w", output, err)
	}
	pid := cmd.Process.Pid
	ticks, ok := waitProcStartTicks(pid)
	if !ok || ticks == 0 {
		killAndWait(cmd)
		return fmt.Errorf("wallpaper: read start time for swaybg pid %d", pid)
	}
	current := &child{
		cmd:        cmd,
		pid:        pid,
		startTicks: ticks,
		done:       make(chan struct{}),
	}
	started := make(chan struct{})
	go func() {
		err := cmd.Wait()
		current.exitErr = err
		close(current.done)
		<-started
		if err != nil && !current.stopping.Load() {
			log.Printf("wallpaper: swaybg for %s exited: %v", output, err)
		}
	}()

	// Wait briefly for the child to prove it stays alive. If it exits during
	// the grace window, fail without touching the registry or the previous
	// live wallpaper. If the manager closes mid-grace, terminate the
	// uncommitted child so shutdown never leaks an unregistered swaybg.
	timer := time.NewTimer(applyStartupGrace)
	defer timer.Stop()
	select {
	case <-current.done:
		current.stopping.Store(true)
		close(started)
		if current.exitErr != nil {
			return fmt.Errorf("wallpaper: swaybg for %s exited immediately: %w", output, current.exitErr)
		}
		return fmt.Errorf("wallpaper: swaybg for %s exited immediately", output)
	case <-closeCh:
		close(started)
		current.stop()
		return errors.New("wallpaper: manager closed")
	case <-timer.C:
		close(started)
	}

	lockFile, err := m.lockRegistry(true)
	if err != nil {
		current.stop()
		return fmt.Errorf("wallpaper: lock registry: %w", err)
	}
	defer unlockRegistry(lockFile)

	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		current.stop()
		return errors.New("wallpaper: manager closed")
	}
	previousChild := m.children[output]
	reg := m.loadRegistryLocked()
	previousEntry := reg.Outputs[output]
	reg.Outputs[output] = runningEntry{
		PID:        pid,
		StartTicks: ticks,
		Path:       path,
	}
	if err := m.saveRegistryLocked(reg); err != nil {
		m.mu.Unlock()
		current.stop()
		return fmt.Errorf("wallpaper: save registry: %w", err)
	}
	m.children[output] = current
	m.mu.Unlock()

	// Retire the previously tracked swaybg for this output after starting the
	// replacement so there is no black flash or leaked background process.
	if previousChild != nil && previousChild.pid != pid {
		previousChild.stop()
	}
	if previousEntry.PID > 0 && previousEntry.PID != pid &&
		(previousChild == nil || previousEntry.PID != previousChild.pid || previousEntry.StartTicks != previousChild.startTicks) {
		retireProcess(previousEntry.PID, previousEntry.StartTicks)
	}
	return nil
}

// Close stops accepting new wallpaper changes, aborts and drains any in-flight
// uncommitted Apply operations, and leaves already-committed detached swaybg
// processes running so switching between obar and opill never drops or
// flickers the desktop wallpaper.
func (m *Manager) Close() {
	m.mu.Lock()
	if !m.closing {
		m.closing = true
		if m.closeCh != nil {
			close(m.closeCh)
		}
	}
	m.children = make(map[string]*child)
	m.mu.Unlock()
	m.pending.Wait()
}

// StopAll terminates every tracked swaybg process and clears the runtime
// registry. Intended for tests and explicit teardown.
func (m *Manager) StopAll() {
	// Mark closing and drain in-flight Apply calls before taking the registry
	// lock so an in-flight Apply waiting for the registry cannot deadlock.
	m.mu.Lock()
	if !m.closing {
		m.closing = true
		if m.closeCh != nil {
			close(m.closeCh)
		}
	}
	m.mu.Unlock()
	m.pending.Wait()

	lockFile, err := m.lockRegistry(true)
	if err != nil {
		log.Printf("wallpaper: lock registry for StopAll: %v", err)
	}

	m.mu.Lock()
	children := m.children
	m.children = make(map[string]*child)
	reg := m.loadRegistryLocked()
	_ = os.Remove(m.registryPath)
	m.mu.Unlock()
	unlockRegistry(lockFile)

	stopped := make(map[int]bool, len(children))
	for _, current := range children {
		stopped[current.pid] = true
		current.stop()
	}
	for _, entry := range reg.Outputs {
		if entry.PID > 0 && !stopped[entry.PID] {
			retireProcess(entry.PID, entry.StartTicks)
		}
	}
}

func (c *child) stop() {
	c.stopping.Store(true)
	if c.pid > 0 {
		retireProcess(c.pid, c.startTicks)
	}
	select {
	case <-c.done:
	case <-time.After(750 * time.Millisecond):
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		select {
		case <-c.done:
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (m *Manager) loadRegistryLocked() runningRegistry {
	reg := runningRegistry{Outputs: make(map[string]runningEntry)}
	if m.registryPath == "" {
		return reg
	}
	data, err := os.ReadFile(m.registryPath)
	if err != nil {
		return reg
	}
	var loaded runningRegistry
	if err := json.Unmarshal(data, &loaded); err != nil || loaded.Outputs == nil {
		return reg
	}
	return loaded
}

func (m *Manager) saveRegistryLocked(reg runningRegistry) error {
	if m.registryPath == "" {
		return nil
	}
	data, err := json.Marshal(reg)
	if err != nil {
		return fmt.Errorf("encode registry: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(m.registryPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create registry directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".obar-swaybg-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary registry: %w", err)
	}
	temp := file.Name()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return fmt.Errorf("write registry: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return fmt.Errorf("sync registry: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("close registry: %w", err)
	}
	if err := os.Rename(temp, m.registryPath); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("replace registry: %w", err)
	}
	return nil
}

// lockRegistry serializes registry access across processes with an advisory
// flock on a sibling lock file. Exclusive locks guard read-modify-write
// operations; shared locks guard reads.
func (m *Manager) lockRegistry(exclusive bool) (*os.File, error) {
	if m.registryPath == "" {
		return nil, nil
	}
	dir := filepath.Dir(m.registryPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(m.registryPath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	op := unix.LOCK_SH
	if exclusive {
		op = unix.LOCK_EX
	}
	for {
		err = unix.Flock(int(file.Fd()), op)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func unlockRegistry(file *os.File) {
	if file == nil {
		return
	}
	_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
	_ = file.Close()
}

func waitProcStartTicks(pid int) (uint64, bool) {
	deadline := time.Now().Add(10 * time.Millisecond)
	for {
		ticks, ok := procStartTicks(pid)
		if ok && ticks > 0 {
			return ticks, true
		}
		if time.Now().After(deadline) {
			return 0, false
		}
		time.Sleep(500 * time.Microsecond)
	}
}

func killAndWait(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func procStartTicks(pid int) (uint64, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, false
	}
	line := string(data)
	closeParen := strings.LastIndexByte(line, ')')
	if closeParen < 0 || closeParen+1 >= len(line) {
		return 0, false
	}
	fields := strings.Fields(line[closeParen+1:])
	// fields[0] is field 3 (state); field 22 (starttime) is fields[19].
	if len(fields) <= 19 || fields[0] == "Z" || fields[0] == "X" {
		return 0, false
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0, false
	}
	return ticks, true
}

func procOwnedByCurrentUID(pid int) bool {
	info, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return int(stat.Uid) == os.Getuid()
}

func processMatches(pid int, wantTicks uint64) bool {
	if pid <= 0 || wantTicks == 0 || !procOwnedByCurrentUID(pid) {
		return false
	}
	gotTicks, ok := procStartTicks(pid)
	if !ok {
		return false
	}
	return gotTicks == wantTicks
}

// retireProcess sends SIGTERM to pid race-freely via pidfd after verifying
// process UID and start-time ticks, escalating to SIGKILL if it ignores SIGTERM.
func retireProcess(pid int, wantTicks uint64) {
	if pid <= 0 {
		return
	}
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return
	}
	defer func() { _ = unix.Close(pidfd) }()

	// Re-verify identity AFTER opening pidfd so PID reuse cannot be signaled.
	if !processMatches(pid, wantTicks) {
		return
	}
	if err := unix.PidfdSendSignal(pidfd, unix.SIGTERM, nil, 0); err != nil {
		return
	}
	if waitPidfdExit(pidfd, 500*time.Millisecond) {
		return
	}
	_ = unix.PidfdSendSignal(pidfd, unix.SIGKILL, nil, 0)
	waitPidfdExit(pidfd, 250*time.Millisecond)
}

func waitPidfdExit(pidfd int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		ms := int(remaining / time.Millisecond)
		if ms < 1 {
			ms = 1
		}
		fds := []unix.PollFd{{Fd: int32(pidfd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, ms)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return false
		}
		if n > 0 {
			return true
		}
	}
}
