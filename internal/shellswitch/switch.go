package shellswitch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	gracefulStopTimeout = 2500 * time.Millisecond
	forceStopTimeout    = 500 * time.Millisecond
	lockRegisterPoll    = 15 * time.Millisecond

	// ReadyFDEnv names the inherited pipe fd (fd 3) a replacement shell writes
	// "ok\n" to once its Wayland surface is ready.
	ReadyFDEnv = "OBAR_SWITCH_READY_FD"
)

var (
	lockRegisterTimeout = 2500 * time.Millisecond
	notifyReadyOnce     sync.Once
)

// NotifyReady acknowledges startup readiness to the parent Switch process over
// the pipe fd named by ReadyFDEnv, if present. It is idempotent and a no-op
// when the environment variable is unset.
func NotifyReady() {
	notifyReadyOnce.Do(func() {
		raw := strings.TrimSpace(os.Getenv(ReadyFDEnv))
		if raw == "" {
			return
		}
		defer os.Unsetenv(ReadyFDEnv)

		fd, err := strconv.Atoi(raw)
		if err != nil || fd <= 2 {
			return
		}
		file := os.NewFile(uintptr(fd), "obar-switch-ready")
		if file == nil {
			return
		}
		_, _ = file.WriteString("ok\n")
		_ = file.Close()
	})
}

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
		readyRead, err := launchDetached(binary)
		if err != nil {
			return "", fmt.Errorf("shellswitch: launch %s: %w", resolved, err)
		}
		// Hold the switch mutex until the replacement acknowledges readiness
		// so a rapid follow-up Switch cannot observe neither shell running and
		// launch a duplicate instance.
		if err := waitForStartup(resolved, readyRead); err != nil {
			return "", err
		}
	}
	return resolved, nil
}

func waitForStartup(shell string, readyRead *os.File) error {
	timeout := lockRegisterTimeout
	start := time.Now()
	defer func() { _ = readyRead.Close() }()

	type ackResult struct {
		ack string
		err error
	}
	readyCh := make(chan ackResult, 1)
	go func() {
		ack, err := readReadyAck(readyRead)
		readyCh <- ackResult{ack: ack, err: err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case res := <-readyCh:
		if res.err != nil {
			return fmt.Errorf("shellswitch: read %s readiness acknowledgement: %w", shell, res.err)
		}
		if res.ack == "ok\n" {
			if waitRunningUntil(shell, start.Add(timeout)) {
				return nil
			}
			return fmt.Errorf("shellswitch: %s became ready but is not running", shell)
		}
		if res.ack == "" {
			if _, _, alive := Running(shell); alive {
				return fmt.Errorf("shellswitch: %s closed readiness pipe without acknowledgement", shell)
			}
			return fmt.Errorf("shellswitch: %s exited before becoming ready", shell)
		}
		return fmt.Errorf("shellswitch: %s sent invalid readiness acknowledgement %q", shell, res.ack)
	case <-timer.C:
		_ = readyRead.Close()
		return fmt.Errorf("shellswitch: %s did not become ready within %s", shell, timeout)
	}
}

func readReadyAck(r io.Reader) (string, error) {
	var single [1]byte
	out := make([]byte, 0, 16)
	for len(out) < 16 {
		n, err := r.Read(single[:])
		if n > 0 {
			out = append(out, single[0])
			if single[0] == '\n' {
				return string(out), nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return string(out), nil
			}
			return string(out), err
		}
	}
	return string(out), nil
}

func waitRunningUntil(shell string, deadline time.Time) bool {
	for {
		if _, _, alive := Running(shell); alive {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(lockRegisterPoll)
	}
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
	path, err := switchMutexPath()
	if err != nil {
		return nil, err
	}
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

func launchDetached(binary string) (*os.File, error) {
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = devNull.Close() }()

	readyRead, readyWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(binary)
	cmd.Stdin = devNull
	cmd.Stdout = devNull
	cmd.Stderr = devNull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{readyWrite}
	cmd.Env = append(envWithoutReadyFD(), ReadyFDEnv+"=3")
	if err := cmd.Start(); err != nil {
		_ = readyWrite.Close()
		_ = readyRead.Close()
		return nil, err
	}
	_ = readyWrite.Close()
	_ = cmd.Process.Release()
	return readyRead, nil
}

func envWithoutReadyFD() []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+1)
	prefix := ReadyFDEnv + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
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
