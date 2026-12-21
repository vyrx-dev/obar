package wallpaper

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func installSwaybgShim(t *testing.T) (logPath, pidPath string) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	dir := t.TempDir()
	shim := filepath.Join(dir, "swaybg")
	logPath = filepath.Join(t.TempDir(), "swaybg.log")
	pidPath = filepath.Join(t.TempDir(), "swaybg.pids")
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"echo \"start $$ $*\" >> \"$SWAYBG_LOG\"\n" +
		"echo \"$$\" >> \"$SWAYBG_PID_LOG\"\n" +
		"exec " + sleepPath + " 30\n"
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SWAYBG_LOG", logPath)
	t.Setenv("SWAYBG_PID_LOG", pidPath)
	return logPath, pidPath
}

func waitPIDs(t *testing.T, path string, count int) []int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			lines := strings.Fields(string(data))
			if len(lines) >= count {
				pids := make([]int, count)
				for i := 0; i < count; i++ {
					pid, err := strconv.Atoi(lines[i])
					if err != nil {
						t.Fatalf("pid %q: %v", lines[i], err)
					}
					pids[i] = pid
				}
				return pids
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d pids", count)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func processAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	_, alive := procStartTicks(pid)
	return alive
}

func TestManagerDetachesAcrossCloseAndSharesReplacement(t *testing.T) {
	logPath, pidPath := installSwaybgShim(t)
	manager1 := NewManager()
	t.Cleanup(manager1.StopAll)

	if err := manager1.Apply("eDP-1", "/wallpapers/a.jpg"); err != nil {
		t.Fatal(err)
	}
	first := waitPIDs(t, pidPath, 1)[0]
	if !manager1.IsActive("eDP-1", "/wallpapers/a.jpg") {
		t.Fatal("IsActive(a.jpg) = false right after Apply")
	}

	if err := manager1.Apply("eDP-1", "/wallpapers/b.jpg"); err != nil {
		t.Fatal(err)
	}
	pids := waitPIDs(t, pidPath, 2)
	if processAlive(first) {
		t.Fatalf("first child %d still alive after replacement", first)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("swaybg log = %q", data)
	}
	want := []string{"start", strconv.Itoa(pids[1]), "-o", "eDP-1", "-i", "/wallpapers/b.jpg", "-m", "fill"}
	if got := strings.Fields(lines[1]); !reflect.DeepEqual(got, want) {
		t.Fatalf("second invocation = %v, want %v", got, want)
	}

	// Close() must leave detached swaybg running so switching between obar and
	// opill never drops or flickers the wallpaper.
	manager1.Close()
	if !processAlive(pids[1]) {
		t.Fatalf("detached swaybg %d was killed by Close()", pids[1])
	}

	// A second Manager (e.g. opill or restarted obar) recognizes the live
	// detached wallpaper and can replace it cleanly without leaks.
	manager2 := NewManager()
	t.Cleanup(manager2.StopAll)
	if !manager2.IsActive("eDP-1", "/wallpapers/b.jpg") {
		t.Fatal("second manager did not recognize active detached wallpaper")
	}
	if manager2.IsActive("eDP-1", "/wallpapers/c.jpg") {
		t.Fatal("IsActive matched wrong path")
	}

	if err := manager2.Apply("eDP-1", "/wallpapers/c.jpg"); err != nil {
		t.Fatal(err)
	}
	pids = waitPIDs(t, pidPath, 3)
	if processAlive(pids[1]) {
		t.Fatalf("previous detached swaybg %d still alive after cross-manager Apply", pids[1])
	}
	if !processAlive(pids[2]) {
		t.Fatalf("new detached swaybg %d not alive", pids[2])
	}

	manager2.StopAll()
	if processAlive(pids[2]) {
		t.Fatalf("child %d still alive after StopAll", pids[2])
	}
}

func TestManagerRetiresExternalReplacementOnReapply(t *testing.T) {
	_, pidPath := installSwaybgShim(t)
	managerA := NewManager()
	managerB := NewManager()
	t.Cleanup(managerA.StopAll)
	t.Cleanup(managerB.StopAll)

	// A applies -> A tracks its own child as previousChild.
	if err := managerA.Apply("eDP-1", "/wallpapers/a.jpg"); err != nil {
		t.Fatal(err)
	}
	pidA1 := waitPIDs(t, pidPath, 1)[0]

	// B applies -> external replacement, retiring A's child and taking over the
	// registry entry. A's children map still points at the stale pidA1 child.
	if err := managerB.Apply("eDP-1", "/wallpapers/b.jpg"); err != nil {
		t.Fatal(err)
	}
	pidB := waitPIDs(t, pidPath, 2)[1]
	if processAlive(pidA1) {
		t.Fatalf("A child %d still alive after B replacement", pidA1)
	}
	if !processAlive(pidB) {
		t.Fatalf("B child %d not alive after B Apply", pidB)
	}

	// A applies again -> must retire B's live process from the registry rather
	// than stopping only its stale previousChild.
	if err := managerA.Apply("eDP-1", "/wallpapers/a.jpg"); err != nil {
		t.Fatal(err)
	}
	pidA2 := waitPIDs(t, pidPath, 3)[2]
	if processAlive(pidB) {
		t.Fatalf("B child %d still alive after A reapplied", pidB)
	}
	if !processAlive(pidA2) {
		t.Fatalf("A replacement child %d not alive", pidA2)
	}
	if !managerA.IsActive("eDP-1", "/wallpapers/a.jpg") {
		t.Fatal("IsActive(eDP-1) = false after A reapplied")
	}
}

func TestManagerMissingSwaybg(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	manager := NewManager()
	defer manager.Close()
	if err := manager.Apply("eDP-1", "/wallpapers/a.jpg"); err == nil {
		t.Fatal("expected a missing swaybg error")
	}
}

func TestProcessMatchesRequiresNonzeroTicks(t *testing.T) {
	pid := os.Getpid()
	if processMatches(pid, 0) {
		t.Fatal("processMatches(pid, 0) = true, want false")
	}
	ticks, ok := procStartTicks(pid)
	if !ok || ticks == 0 {
		t.Fatalf("procStartTicks(%d) = %d, %v", pid, ticks, ok)
	}
	if !processMatches(pid, ticks) {
		t.Fatalf("processMatches(%d, %d) = false, want true", pid, ticks)
	}
}

func TestManagersConcurrentApplyPreservesRegistryEntries(t *testing.T) {
	_, pidPath := installSwaybgShim(t)
	manager1 := NewManager()
	manager2 := NewManager()
	t.Cleanup(manager1.StopAll)
	t.Cleanup(manager2.StopAll)

	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() {
		<-start
		errs <- manager1.Apply("eDP-1", "/wallpapers/a.jpg")
	}()
	go func() {
		<-start
		errs <- manager2.Apply("HDMI-A-1", "/wallpapers/b.jpg")
	}()
	close(start)

	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	waitPIDs(t, pidPath, 2)

	data, err := os.ReadFile(manager1.registryPath)
	if err != nil {
		t.Fatal(err)
	}
	var reg runningRegistry
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	if len(reg.Outputs) != 2 {
		t.Fatalf("registry outputs = %#v, want both eDP-1 and HDMI-A-1", reg.Outputs)
	}
	if entry := reg.Outputs["eDP-1"]; entry.Path != "/wallpapers/a.jpg" || entry.PID <= 0 || entry.StartTicks == 0 {
		t.Fatalf("eDP-1 entry = %+v", entry)
	}
	if entry := reg.Outputs["HDMI-A-1"]; entry.Path != "/wallpapers/b.jpg" || entry.PID <= 0 || entry.StartTicks == 0 {
		t.Fatalf("HDMI-A-1 entry = %+v", entry)
	}
	if !manager1.IsActive("eDP-1", "/wallpapers/a.jpg") {
		t.Fatal("IsActive(eDP-1) = false")
	}
	if !manager2.IsActive("HDMI-A-1", "/wallpapers/b.jpg") {
		t.Fatal("IsActive(HDMI-A-1) = false")
	}
}
