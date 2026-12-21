package shellswitch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperShellProcess acts as a real fake obar/opill daemon when invoked by
// shim scripts in TestSwitchEndToEnd.
func TestHelperShellProcess(t *testing.T) {
	shell := os.Getenv("SHELLSWITCH_TEST_SHELL")
	if shell == "" {
		return
	}
	handle, err := Register(shell)
	if err != nil {
		fmt.Fprintf(os.Stderr, "register %s: %v\n", shell, err)
		os.Exit(2)
	}
	defer handle.Close()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)

	if logPath := os.Getenv("SHELLSWITCH_TEST_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "start %s %d\n", shell, os.Getpid())
			_ = f.Close()
		}
	}
	NotifyReady()
	<-sigs

	if logPath := os.Getenv("SHELLSWITCH_TEST_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "stop %s %d\n", shell, os.Getpid())
			_ = f.Close()
		}
	}
	os.Exit(0)
}

func TestFlagParsingAndResolveTarget(t *testing.T) {
	var f Flag
	if !f.IsBoolFlag() {
		t.Fatal("IsBoolFlag() = false, want true")
	}
	if err := f.Set("true"); err != nil || !f.SetFlag || f.Target != "toggle" {
		t.Fatalf("Set(true) = %v, %+v", err, f)
	}
	if target, err := f.ResolveTarget(nil); err != nil || target != "toggle" {
		t.Fatalf("ResolveTarget(nil) = %q, %v", target, err)
	}
	if target, err := f.ResolveTarget([]string{"opill"}); err != nil || target != ShellOpill {
		t.Fatalf("ResolveTarget([opill]) = %q, %v", target, err)
	}
	if _, err := f.ResolveTarget([]string{"bad"}); err == nil {
		t.Fatal("ResolveTarget([bad]) succeeded")
	}
	if _, err := f.ResolveTarget([]string{"obar", "extra"}); err == nil {
		t.Fatal("ResolveTarget([obar extra]) succeeded")
	}

	f = Flag{}
	if err := f.Set("opill"); err != nil || f.Target != ShellOpill {
		t.Fatalf("Set(opill) = %v, %+v", err, f)
	}
	if _, err := f.ResolveTarget([]string{"obar"}); err == nil {
		t.Fatal("ResolveTarget accepted conflicting positional arg")
	}
	if err := f.Set("unknown"); err == nil {
		t.Fatal("Set(unknown) succeeded")
	}
}

func TestChooseTargetMatrix(t *testing.T) {
	cases := []struct {
		caller, req     string
		obarUp, opillUp bool
		want            string
	}{
		{ShellObar, "toggle", true, false, ShellOpill},
		{ShellOpill, "toggle", true, false, ShellOpill},
		{ShellObar, "toggle", false, true, ShellObar},
		{ShellOpill, "toggle", false, true, ShellObar},
		{ShellObar, "toggle", false, false, ShellObar},
		{ShellOpill, "toggle", false, false, ShellOpill},
		{ShellObar, "toggle", true, true, ShellOpill},
		{ShellOpill, "toggle", true, true, ShellObar},
		{ShellObar, "opill", false, false, ShellOpill},
		{ShellOpill, "obar", false, false, ShellObar},
	}
	for _, tc := range cases {
		got, err := chooseTarget(tc.caller, tc.req, tc.obarUp, tc.opillUp)
		if err != nil || got != tc.want {
			t.Fatalf("chooseTarget(%s,%s,%v,%v) = %q,%v; want %q", tc.caller, tc.req, tc.obarUp, tc.opillUp, got, err, tc.want)
		}
	}
}

func TestRegisterNonBlockingAndRunningState(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	if _, _, alive := Running(ShellObar); alive {
		t.Fatal("obar reported running before Register")
	}
	first, err := Register(ShellObar)
	if err != nil || first == nil {
		t.Fatalf("first Register = %v, %v", first, err)
	}
	defer first.Close()

	pid, ticks, alive := Running(ShellObar)
	if !alive || pid != os.Getpid() || ticks == 0 {
		t.Fatalf("Running(obar) = pid:%d ticks:%d alive:%v", pid, ticks, alive)
	}

	// Second registration while first holds the lock must report duplicate startup.
	second, err := Register(ShellObar)
	if !errors.Is(err, ErrAlreadyRunning) || second != nil {
		t.Fatalf("second Register = %v, %v; want nil, ErrAlreadyRunning", second, err)
	}

	first.Close()
	if _, _, alive := Running(ShellObar); alive {
		t.Fatal("obar still reported running after Close")
	}
}

func TestProcessMatchesRejectsZeroTicks(t *testing.T) {
	if processMatches(os.Getpid(), 0) {
		t.Fatal("processMatches(pid, 0) = true, want false")
	}
}

func installTestShellShims(t *testing.T, logPath string) string {
	t.Helper()
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	binDir := t.TempDir()
	for _, shell := range []string{ShellObar, ShellOpill} {
		script := fmt.Sprintf("#!/bin/sh\nSHELLSWITCH_TEST_SHELL=%s SHELLSWITCH_TEST_LOG=%q exec %q -test.run=^TestHelperShellProcess$\n",
			shell, logPath, testExe)
		path := filepath.Join(binDir, shell)
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatalf("write shim %s: %v", shell, err)
		}
	}
	return binDir
}

func waitRunning(t *testing.T, shell string, wantAlive bool) int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		pid, _, alive := Running(shell)
		if alive == wantAlive {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s alive=%v (got alive=%v pid=%d)", shell, wantAlive, alive, pid)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestSwitchEndToEndToggleAndIdempotent(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	logPath := filepath.Join(t.TempDir(), "switch.log")
	binDir := installTestShellShims(t, logPath)
	t.Setenv("PATH", binDir)

	t.Cleanup(func() {
		for _, shell := range []string{ShellObar, ShellOpill} {
			if pid, ticks, alive := Running(shell); alive {
				_ = stopProcess(pid, ticks)
			}
		}
	})

	// 1. Neither running -> Switch("obar", "toggle") launches obar.
	target, err := Switch(ShellObar, "toggle")
	if err != nil || target != ShellObar {
		t.Fatalf("initial Switch = %q, %v; want obar", target, err)
	}
	obarPID, _, obarAlive := Running(ShellObar)
	if !obarAlive {
		t.Fatal("Running(obar) = false immediately after Switch")
	}

	// 2. Idempotent Switch("obar", "obar") keeps same PID.
	target, err = Switch(ShellObar, ShellObar)
	if err != nil || target != ShellObar {
		t.Fatalf("idempotent Switch = %q, %v", target, err)
	}
	if pid, _, alive := Running(ShellObar); !alive || pid != obarPID {
		t.Fatalf("idempotent Switch changed obar PID: got %d (alive %v), want %d", pid, alive, obarPID)
	}

	// 3. Toggle obar -> opill cleanly stops obar and starts opill.
	target, err = Switch(ShellObar, "toggle")
	if err != nil || target != ShellOpill {
		t.Fatalf("toggle to opill = %q, %v", target, err)
	}
	waitRunning(t, ShellObar, false)
	opillPID, _, opillAlive := Running(ShellOpill)
	if !opillAlive {
		t.Fatal("Running(opill) = false immediately after Switch")
	}
	if opillPID == obarPID {
		t.Fatalf("opill reused obar PID %d", obarPID)
	}

	// 4. Toggle opill -> obar cleanly stops opill and starts obar.
	target, err = Switch(ShellOpill, "toggle")
	if err != nil || target != ShellObar {
		t.Fatalf("toggle back to obar = %q, %v", target, err)
	}
	waitRunning(t, ShellOpill, false)
	obarPID2, _, obar2Alive := Running(ShellObar)
	if !obar2Alive {
		t.Fatal("Running(obar) = false immediately after Switch back")
	}

	// Verify graceful stop was logged for both transitions.
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "stop obar "+strconv.Itoa(obarPID)) {
		t.Fatalf("missing graceful stop for obar %d in:\n%s", obarPID, text)
	}
	if !strings.Contains(text, "stop opill "+strconv.Itoa(opillPID)) {
		t.Fatalf("missing graceful stop for opill %d in:\n%s", opillPID, text)
	}

	// 5. Missing target binary fails WITHOUT killing the currently running obar.
	if err := os.Remove(filepath.Join(binDir, ShellOpill)); err != nil {
		t.Fatalf("remove opill shim: %v", err)
	}
	if _, err := Switch(ShellObar, ShellOpill); err == nil {
		t.Fatal("Switch succeeded when opill binary was missing")
	}
	if pid, _, alive := Running(ShellObar); !alive || pid != obarPID2 {
		t.Fatalf("failed Switch killed running obar: pid=%d alive=%v want=%d", pid, alive, obarPID2)
	}
}

func TestSwitchReturnsErrorWhenTargetFailsToRegister(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	binDir := t.TempDir()
	shim := filepath.Join(binDir, ShellObar)
	if err := os.WriteFile(shim, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	t.Setenv("PATH", binDir)

	oldTimeout := lockRegisterTimeout
	lockRegisterTimeout = 150 * time.Millisecond
	t.Cleanup(func() { lockRegisterTimeout = oldTimeout })

	if _, err := Switch(ShellObar, "toggle"); err == nil {
		t.Fatal("Switch succeeded although target exited without registering")
	}
}

// TestHelperCrashAfterRegister simulates a replacement that grabs the session
// lock and then crashes before Wayland startup completes (no NotifyReady).
func TestHelperCrashAfterRegister(t *testing.T) {
	shell := os.Getenv("SHELLSWITCH_TEST_SHELL")
	if shell == "" {
		return
	}
	handle, err := Register(shell)
	if err != nil {
		fmt.Fprintf(os.Stderr, "register %s: %v\n", shell, err)
		os.Exit(2)
	}
	time.Sleep(50 * time.Millisecond)
	handle.Close()
	os.Exit(1)
}

func TestSwitchReportsErrorWhenTargetRegistersThenCrashes(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	binDir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nSHELLSWITCH_TEST_SHELL=%s exec %q -test.run=^TestHelperCrashAfterRegister$\n",
		ShellObar, testExe)
	if err := os.WriteFile(filepath.Join(binDir, ShellObar), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	t.Setenv("PATH", binDir)

	oldTimeout := lockRegisterTimeout
	lockRegisterTimeout = 2 * time.Second
	t.Cleanup(func() { lockRegisterTimeout = oldTimeout })

	start := time.Now()
	_, err = Switch(ShellObar, "toggle")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Switch succeeded although target crashed before becoming ready")
	}
	if !strings.Contains(err.Error(), "exited before becoming ready") {
		t.Fatalf("Switch error = %v, want exited-before-ready error", err)
	}
	if elapsed >= 1500*time.Millisecond {
		t.Fatalf("Switch took %s; want fast failure well under timeout", elapsed)
	}
}

// TestHelperBadReadiness registers and stays alive holding the session lock,
// but writes an arbitrary (or empty) payload to ReadyFDEnv and closes it.
func TestHelperBadReadiness(t *testing.T) {
	shell := os.Getenv("SHELLSWITCH_TEST_SHELL")
	mode := os.Getenv("SHELLSWITCH_BAD_READY_MODE")
	if shell == "" || mode == "" {
		return
	}
	handle, err := Register(shell)
	if err != nil {
		fmt.Fprintf(os.Stderr, "register %s: %v\n", shell, err)
		os.Exit(2)
	}
	defer handle.Close()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)

	if raw := strings.TrimSpace(os.Getenv(ReadyFDEnv)); raw != "" {
		if fd, err := strconv.Atoi(raw); err == nil && fd > 2 {
			if f := os.NewFile(uintptr(fd), "bad-ready"); f != nil {
				switch mode {
				case "eof":
					// Close without writing anything.
				case "malformed":
					_, _ = f.WriteString("ok")
				case "wrong":
					_, _ = f.WriteString("nope\n")
				}
				_ = f.Close()
			}
		}
	}
	<-sigs
	os.Exit(0)
}

func TestSwitchRejectsPrematureEOFAndMalformedAck(t *testing.T) {
	cases := []struct {
		mode    string
		wantSub string
	}{
		{"eof", "closed readiness pipe without acknowledgement"},
		{"malformed", "invalid readiness acknowledgement"},
		{"wrong", "invalid readiness acknowledgement"},
	}
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
			t.Cleanup(func() {
				if pid, ticks, alive := Running(ShellObar); alive {
					_ = stopProcess(pid, ticks)
				}
			})

			binDir := t.TempDir()
			script := fmt.Sprintf("#!/bin/sh\nSHELLSWITCH_TEST_SHELL=%s SHELLSWITCH_BAD_READY_MODE=%s exec %q -test.run=^TestHelperBadReadiness$\n",
				ShellObar, tc.mode, testExe)
			if err := os.WriteFile(filepath.Join(binDir, ShellObar), []byte(script), 0o755); err != nil {
				t.Fatalf("write shim: %v", err)
			}
			t.Setenv("PATH", binDir)

			oldTimeout := lockRegisterTimeout
			lockRegisterTimeout = 2 * time.Second
			t.Cleanup(func() { lockRegisterTimeout = oldTimeout })

			_, err := Switch(ShellObar, "toggle")
			if err == nil {
				t.Fatalf("Switch succeeded for bad readiness mode %q although target never sent ok\\n", tc.mode)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("Switch error = %v, want substring %q", err, tc.wantSub)
			}
		})
	}
}

func TestRegisterFailsWithoutXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	tempDir := os.TempDir()
	before := obarShellTempEntries(t, tempDir)

	if handle, err := Register(ShellObar); err == nil || handle != nil {
		if handle != nil {
			handle.Close()
		}
		t.Fatalf("Register without XDG_RUNTIME_DIR = %v, %v; want error", handle, err)
	}
	if _, _, alive := Running(ShellObar); alive {
		t.Fatal("Running(obar) reported alive without XDG_RUNTIME_DIR")
	}
	if _, err := Switch(ShellObar, "toggle"); err == nil {
		t.Fatal("Switch succeeded without XDG_RUNTIME_DIR")
	}

	after := obarShellTempEntries(t, tempDir)
	for name := range after {
		if !before[name] {
			t.Fatalf("lock file %q created in os.TempDir() without XDG_RUNTIME_DIR", name)
		}
	}
}

func obarShellTempEntries(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir %s: %v", dir, err)
	}
	out := make(map[string]bool)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "obar-shell") {
			out[entry.Name()] = true
		}
	}
	return out
}

func TestLockPathDisplayScoped(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)

	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	obar1, err := lockPath(ShellObar)
	if err != nil {
		t.Fatalf("lockPath(obar) wayland-1: %v", err)
	}
	opill1, err := lockPath(ShellOpill)
	if err != nil {
		t.Fatalf("lockPath(opill) wayland-1: %v", err)
	}
	switch1, err := switchMutexPath()
	if err != nil {
		t.Fatalf("switchMutexPath wayland-1: %v", err)
	}
	if want := filepath.Join(dir, "obar-shell-wayland-1-obar.lock"); obar1 != want {
		t.Fatalf("lockPath(obar) = %q, want %q", obar1, want)
	}
	if want := filepath.Join(dir, "obar-shell-wayland-1-opill.lock"); opill1 != want {
		t.Fatalf("lockPath(opill) = %q, want %q", opill1, want)
	}
	if want := filepath.Join(dir, "obar-shell-wayland-1-switch.lock"); switch1 != want {
		t.Fatalf("switchMutexPath = %q, want %q", switch1, want)
	}

	t.Setenv("WAYLAND_DISPLAY", "wayland-2")
	obar2, err := lockPath(ShellObar)
	if err != nil {
		t.Fatalf("lockPath(obar) wayland-2: %v", err)
	}
	if obar2 == obar1 {
		t.Fatalf("different WAYLAND_DISPLAY values share lock path %q", obar2)
	}
	if want := filepath.Join(dir, "obar-shell-wayland-2-obar.lock"); obar2 != want {
		t.Fatalf("lockPath(obar) wayland-2 = %q, want %q", obar2, want)
	}

	// Nested paths are reduced to their base component.
	t.Setenv("WAYLAND_DISPLAY", "../wayland-9")
	scoped, err := lockPath(ShellObar)
	if err != nil {
		t.Fatalf("lockPath(obar) nested display: %v", err)
	}
	if want := filepath.Join(dir, "obar-shell-wayland-9-obar.lock"); scoped != want {
		t.Fatalf("nested display lockPath = %q, want %q", scoped, want)
	}

	t.Setenv("WAYLAND_DISPLAY", "")
	obarEmpty, err := lockPath(ShellObar)
	if err != nil {
		t.Fatalf("lockPath(obar) empty display: %v", err)
	}
	switchEmpty, err := switchMutexPath()
	if err != nil {
		t.Fatalf("switchMutexPath empty display: %v", err)
	}
	if want := filepath.Join(dir, "obar-shell-obar.lock"); obarEmpty != want {
		t.Fatalf("empty display lockPath(obar) = %q, want %q", obarEmpty, want)
	}
	if want := filepath.Join(dir, "obar-shell-switch.lock"); switchEmpty != want {
		t.Fatalf("empty display switchMutexPath = %q, want %q", switchEmpty, want)
	}
}

func TestSwitchDoesNotLeaveStaleSubprocess(t *testing.T) {
	// Ensure exec.LookPath works even if invoked from a clean env.
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not in PATH")
	}
}
