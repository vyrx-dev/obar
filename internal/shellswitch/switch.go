package shellswitch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	gracefulStopTimeout = 2500 * time.Millisecond
	forceStopTimeout    = 500 * time.Millisecond
	lockRegisterPoll    = 15 * time.Millisecond
)

var lockRegisterTimeout = 2500 * time.Millisecond

// Flag implements flag.Value (with IsBoolFlag) so binaries can accept
// --switch, --switch=toggle, --switch=obar, or --switch=opill.
type Flag struct {
	SetFlag bool
	Target  string
}

func (f *Flag) String() string {
	return f.Target
}

func (f *Flag) IsBoolFlag() bool {
	return true
}

func (f *Flag) Set(value string) error {
	f.SetFlag = true
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "", "true", "toggle":
		f.Target = "toggle"
		return nil
	case ShellObar, ShellOpill:
		f.Target = v
		return nil
	default:
		return fmt.Errorf("invalid switch target %q (want toggle, obar, or opill)", value)
	}
}

// ResolveTarget combines the parsed Flag and optional trailing positional arg
// (e.g. `obar --switch opill`) into a validated target ("toggle", "obar", or
// "opill").
func (f *Flag) ResolveTarget(args []string) (string, error) {
	if len(args) == 0 {
		if f.Target == "" {
			return "toggle", nil
		}
		return f.Target, nil
	}
	if len(args) > 1 {
		return "", fmt.Errorf("unexpected extra argument %q", args[1])
	}
	if f.Target != "" && f.Target != "toggle" {
		return "", fmt.Errorf("unexpected argument %q", args[0])
	}
	v := strings.ToLower(strings.TrimSpace(args[0]))
	switch v {
	case "toggle", ShellObar, ShellOpill:
		return v, nil
	default:
		return "", fmt.Errorf("invalid switch target %q (want toggle, obar, or opill)", args[0])
	}
}

// Switch gracefully transitions the active desktop shell between obar and
// opill. It serializes concurrent invocations, verifies the target binary is
// available before stopping any running shell, waits via pidfd for full exit
// (so the compositor releases its layer-shell exclusive zone cleanly), and
// launches the target detached with Setsid.
//
// Returns the name of the active shell after switching ("obar" or "opill").
func Switch(currentShell, target string) (string, error) {
	if currentShell != ShellObar && currentShell != ShellOpill {
		return "", fmt.Errorf("shellswitch: invalid caller shell %q", currentShell)
	}

	release, err := acquireSwitchMutex()
	if err != nil {
		return "", err
	}
	defer release()

	obarPID, obarTicks, obarRunning := Running(ShellObar)
	opillPID, opillTicks, opillRunning := Running(ShellOpill)

	resolved, err := chooseTarget(currentShell, target, obarRunning, opillRunning)
	if err != nil {
		return "", err
	}

	// Idempotent no-op if only the requested target is already running.
	if resolved == ShellObar && obarRunning && !opillRunning {
		return ShellObar, nil
	}
	if resolved == ShellOpill && opillRunning && !obarRunning {
		return ShellOpill, nil
	}

	needLaunch := (resolved == ShellObar && !obarRunning) || (resolved == ShellOpill && !opillRunning)
	var binary string
	if needLaunch {
		binary, err = resolveBinary(resolved)
		if err != nil {
			return "", fmt.Errorf("shellswitch: locate %s: %w", resolved, err)
		}
	}

	// Stop the non-target shell and wait for complete Wayland surface teardown
	// before starting the replacement so exclusive zones never overlap.
	if resolved == ShellOpill && obarRunning {
		if err := stopProcess(obarPID, obarTicks); err != nil {
			return "", fmt.Errorf("shellswitch: stop obar (pid %d): %w", obarPID, err)
		}
	}
	if resolved == ShellObar && opillRunning {
		if err := stopProcess(opillPID, opillTicks); err != nil {
			return "", fmt.Errorf("shellswitch: stop opill (pid %d): %w", opillPID, err)
		}
	}

	if needLaunch {
		if err := launchDetached(binary); err != nil {
			return "", fmt.Errorf("shellswitch: launch %s: %w", resolved, err)
		}
		// Hold the switch mutex until the replacement publishes its session
		// lock so a rapid follow-up Switch cannot observe neither shell running
		// and launch a duplicate instance.
		registered := false
		deadline := time.Now().Add(lockRegisterTimeout)
		for {
			if _, _, alive := Running(resolved); alive {
				registered = true
				break
			}
			if !time.Now().Before(deadline) {
				break
			}
			time.Sleep(lockRegisterPoll)
		}
		if !registered {
			return "", fmt.Errorf("shellswitch: %s did not register within %s", resolved, lockRegisterTimeout)
		}
	}
	return resolved, nil
}

func chooseTarget(currentShell, requested string, obarRunning, opillRunning bool) (string, error) {
	switch strings.ToLower(strings.TrimSpace(requested)) {
	case "", "toggle":
		switch {
		case obarRunning && !opillRunning:
			return ShellOpill, nil
		case opillRunning && !obarRunning:
			return ShellObar, nil
		case obarRunning && opillRunning:
			if currentShell == ShellObar {
				return ShellOpill, nil
			}
			return ShellObar, nil
		default:
			return currentShell, nil
		}
	case ShellObar:
		return ShellObar, nil
	case ShellOpill:
		return ShellOpill, nil
	default:
		return "", fmt.Errorf("shellswitch: invalid target %q (want toggle, obar, or opill)", requested)
	}
}

func acquireSwitchMutex() (func(), error) {
	path := switchMutexPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("shellswitch: create runtime dir: %w", err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("shellswitch: open switch mutex: %w", err)
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("shellswitch: lock switch mutex: %w", err)
	}
	return func() {
		_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
		_ = file.Close()
	}, nil
}

func resolveBinary(name string) (string, error) {
	if exe, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exe), name)
		if info, statErr := os.Stat(sibling); statErr == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return sibling, nil
		}
	}
	return exec.LookPath(name)
}

func launchDetached(binary string) error {
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = devNull.Close() }()

	cmd := exec.Command(binary)
	cmd.Stdin = devNull
	cmd.Stdout = devNull
	cmd.Stderr = devNull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func stopProcess(pid int, wantTicks uint64) error {
	if pid <= 0 {
		return nil
	}
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		if errors.Is(err, unix.ESRCH) {
			return nil
		}
		return err
	}
	defer func() { _ = unix.Close(pidfd) }()

	// Re-verify identity after opening pidfd so PID reuse is impossible.
	if !processMatches(pid, wantTicks) {
		return nil
	}
	if err := unix.PidfdSendSignal(pidfd, unix.SIGTERM, nil, 0); err != nil {
		if errors.Is(err, unix.ESRCH) {
			return nil
		}
		return err
	}
	if waitPidfdExit(pidfd, gracefulStopTimeout) {
		return nil
	}
	if err := unix.PidfdSendSignal(pidfd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
		return err
	}
	if !waitPidfdExit(pidfd, forceStopTimeout) {
		return fmt.Errorf("process %d did not exit after SIGKILL", pid)
	}
	return nil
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
