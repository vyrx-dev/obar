// Package shellswitch coordinates seamless switching between obar and opill
// using non-blocking XDG_RUNTIME_DIR flock session locks and race-free Linux
// pidfd shutdowns so the two shells never collide or leave behind stale
// exclusive zones.
package shellswitch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	ShellObar  = "obar"
	ShellOpill = "opill"
)

// ErrAlreadyRunning is returned by Register when a live instance of the same
// shell already holds the session lock.
var ErrAlreadyRunning = errors.New("shellswitch: another instance is already running")

type lockPayload struct {
	PID        int    `json:"pid"`
	StartTicks uint64 `json:"start_ticks"`
	Shell      string `json:"shell"`
}

// Handle represents a held session lock for a running obar or opill instance.
type Handle struct {
	mu   sync.Mutex
	file *os.File
}

// Close releases the session lock. It is safe to call on a nil Handle or
// multiple times.
func (h *Handle) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	file := h.file
	h.file = nil
	h.mu.Unlock()
	if file == nil {
		return
	}
	_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
	_ = file.Close()
}

func runtimeDir() (string, error) {
	dir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR"))
	if dir == "" {
		return "", errors.New("shellswitch: XDG_RUNTIME_DIR is not set")
	}
	return dir, nil
}

func waylandDisplayScope() string {
	base := filepath.Base(strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")))
	if base == "" || base == "." || base == ".." || strings.ContainsRune(base, filepath.Separator) {
		return ""
	}
	return base
}

func lockPath(shell string) (string, error) {
	dir, err := runtimeDir()
	if err != nil {
		return "", err
	}
	if display := waylandDisplayScope(); display != "" {
		return filepath.Join(dir, fmt.Sprintf("obar-shell-%s-%s.lock", display, shell)), nil
	}
	return filepath.Join(dir, fmt.Sprintf("obar-shell-%s.lock", shell)), nil
}

func switchMutexPath() (string, error) {
	dir, err := runtimeDir()
	if err != nil {
		return "", err
	}
	if display := waylandDisplayScope(); display != "" {
		return filepath.Join(dir, fmt.Sprintf("obar-shell-%s-switch.lock", display)), nil
	}
	return filepath.Join(dir, "obar-shell-switch.lock"), nil
}

// Register acquires the non-blocking advisory session lock for shell ("obar"
// or "opill") and records the current process PID and start-time ticks.
//
// If another live instance of shell already holds the lock, Register returns
// (nil, ErrAlreadyRunning) so callers can distinguish duplicate startup.
func Register(shell string) (*Handle, error) {
	if shell != ShellObar && shell != ShellOpill {
		return nil, fmt.Errorf("shellswitch: unknown shell %q", shell)
	}
	path, err := lockPath(shell)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("shellswitch: create runtime dir: %w", err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("shellswitch: open lock %s: %w", path, err)
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("shellswitch: flock %s: %w", path, err)
	}

	pid := os.Getpid()
	ticks, ok := procStartTicks(pid)
	if !ok || ticks == 0 {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		_ = file.Close()
		return nil, fmt.Errorf("shellswitch: read start time for pid %d", pid)
	}
	payload, err := json.Marshal(lockPayload{
		PID:        pid,
		StartTicks: ticks,
		Shell:      shell,
	})
	if err != nil {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	payload = append(payload, '\n')
	if err := file.Truncate(0); err != nil {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	if _, err := file.WriteAt(payload, 0); err != nil {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	return &Handle{file: file}, nil
}

// Running reports whether a live registered instance of shell currently holds
// its session lock, returning its verified PID and start-time ticks.
func Running(shell string) (pid int, startTicks uint64, alive bool) {
	if shell != ShellObar && shell != ShellOpill {
		return 0, 0, false
	}
	path, err := lockPath(shell)
	if err != nil {
		return 0, 0, false
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = file.Close() }()

	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err == nil {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		return 0, 0, false
	} else if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EAGAIN) {
		return 0, 0, false
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, false
	}
	var p lockPayload
	if err := json.Unmarshal(data, &p); err != nil || p.PID <= 0 || p.StartTicks == 0 {
		return 0, 0, false
	}
	if !processMatches(p.PID, p.StartTicks) {
		return 0, 0, false
	}
	return p.PID, p.StartTicks, true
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
	if pid <= 0 || !procOwnedByCurrentUID(pid) {
		return false
	}
	gotTicks, ok := procStartTicks(pid)
	if !ok {
		return false
	}
	return wantTicks > 0 && gotTicks == wantTicks
}
