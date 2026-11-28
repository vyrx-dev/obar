package wallpaper

import (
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
	return syscall.Kill(pid, 0) == nil
}

func TestManagerAppliesAndRestartsInOrder(t *testing.T) {
	logPath, pidPath := installSwaybgShim(t)
	manager := NewManager()
	defer manager.Close()

	if err := manager.Apply("eDP-1", "/wallpapers/a.jpg"); err != nil {
		t.Fatal(err)
	}
	first := waitPIDs(t, pidPath, 1)[0]
	if err := manager.Apply("eDP-1", "/wallpapers/b.jpg"); err != nil {
		t.Fatal(err)
	}
	pids := waitPIDs(t, pidPath, 2)
	if processAlive(first) {
		t.Fatalf("first child %d still alive after restart", first)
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

	manager.Close()
	if processAlive(pids[1]) {
		t.Fatalf("child %d still alive after Close", pids[1])
	}
}

func TestManagerMissingSwaybg(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	manager := NewManager()
	defer manager.Close()
	if err := manager.Apply("eDP-1", "/wallpapers/a.jpg"); err == nil {
		t.Fatal("expected a missing swaybg error")
	}
}
