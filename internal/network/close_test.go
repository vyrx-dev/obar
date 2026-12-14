package network

import (
	"bufio"
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/testutil"
)

func startPrivateSystemBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	socket := filepath.Join(testutil.ShortTempDir(t), "bus")
	command := exec.Command("dbus-daemon", "--session", "--print-address=1", "--nofork", "--nopidfile", "--address=unix:path="+socket)
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("dbus-daemon stdout: %v", err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start dbus-daemon: %v", err)
	}
	t.Cleanup(func() {
		if command.Process == nil {
			return
		}
		_ = command.Process.Signal(syscall.SIGTERM)
		waited := make(chan struct{})
		go func() {
			_ = command.Wait()
			close(waited)
		}()
		select {
		case <-waited:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-waited
		}
	})
	address, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("read dbus-daemon address: %v (%s)", err, stderr.String())
	}
	address = strings.TrimSpace(address)
	if address == "" {
		t.Fatalf("dbus-daemon printed no address (%s)", stderr.String())
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", address)
}

func TestCloseJoinsWatcher(t *testing.T) {
	startPrivateSystemBus(t)
	client := New()
	done := make(chan struct{})
	go func() {
		client.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not join the signal watcher")
	}
	// A second Close must stay safe after the goroutine is gone.
	client.Close()
}

func TestRepeatedCloseCyclesLeakNoWatchers(t *testing.T) {
	startPrivateSystemBus(t)
	before := runtime.NumGoroutine()
	const cycles = 20
	for i := 0; i < cycles; i++ {
		client := New()
		client.Close()
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before+2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > before+2 {
		t.Fatalf("goroutines = %d after %d cycles, want <= %d", got, cycles, before+2)
	}
}
