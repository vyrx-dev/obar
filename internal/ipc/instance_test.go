package ipc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireInstanceRejectsLockContentionAndReacquires(t *testing.T) {
	dir := tempDir(t)
	socket := filepath.Join(dir, "obar-wayland-1.sock")

	if _, err := AcquireInstance(""); err == nil {
		t.Fatal("AcquireInstance with empty path succeeded; want error")
	}

	first, err := AcquireInstance(socket)
	if err != nil {
		t.Fatalf("first AcquireInstance: %v", err)
	}
	if _, err := AcquireInstance(socket); !errors.Is(err, ErrAlreadyRunning) {
		first.Close()
		t.Fatalf("contending AcquireInstance error = %v; want ErrAlreadyRunning", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first lock: %v", err)
	}

	reacquired, err := AcquireInstance(socket)
	if err != nil {
		t.Fatalf("AcquireInstance after close: %v", err)
	}
	defer reacquired.Close()

	info, err := os.Stat(socket + ".instance")
	if err != nil {
		t.Fatalf("instance lock file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("instance lock mode = %o; want 0600", info.Mode().Perm())
	}
	if info.Size() != 0 {
		t.Fatalf("instance lock size = %d; want 0", info.Size())
	}
}

func TestAcquireInstanceDistinctDisplaysDoNotContend(t *testing.T) {
	dir := tempDir(t)
	one, err := AcquireInstance(filepath.Join(dir, "obar-wayland-1.sock"))
	if err != nil {
		t.Fatalf("first display lock: %v", err)
	}
	defer one.Close()

	two, err := AcquireInstance(filepath.Join(dir, "obar-wayland-2.sock"))
	if err != nil {
		t.Fatalf("second display lock: %v", err)
	}
	defer two.Close()
}

func TestAcquireInstanceCoexistsWithListen(t *testing.T) {
	dir := tempDir(t)
	socket := filepath.Join(dir, "obar-wayland-1.sock")

	lock, err := AcquireInstance(socket)
	if err != nil {
		t.Fatalf("AcquireInstance: %v", err)
	}
	defer lock.Close()

	srv, err := Listen(socket, func(line string) string { return "ok " + line }, nil)
	if err != nil || srv == nil {
		lock.Close()
		t.Fatalf("Listen beside instance lock = %v, %v", srv, err)
	}

	lockInfo, err := os.Stat(socket + ".instance")
	if err != nil {
		t.Fatalf("stat instance lock: %v", err)
	}
	socketInfo, err := os.Stat(socket)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if os.SameFile(lockInfo, socketInfo) {
		t.Fatal("instance lock and listener socket share an inode")
	}
	if reply, err := Send(socket, "ping", time.Second); err != nil || reply != "ping" {
		t.Fatalf("Send beside instance lock = %q, %v; want ping", reply, err)
	}

	srv.Close()
	if _, err := os.Lstat(socket); err == nil {
		t.Fatal("listener socket remained after Close")
	}
	if _, err := os.Lstat(socket + ".instance"); err != nil {
		t.Fatalf("instance lock file removed with listener: %v", err)
	}
}
