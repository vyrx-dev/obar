package ipc

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// ErrAlreadyRunning means another instance holds the display-scoped instance
// lock.
var ErrAlreadyRunning = errors.New("another instance is already running")

// AcquireInstance takes a nonblocking exclusive lock beside socketPath so a
// second bar on the same display cannot run alongside the first. The returned
// file holds the lock until it is closed.
func AcquireInstance(socketPath string) (*os.File, error) {
	if socketPath == "" {
		return nil, errors.New("ipc: instance socket path is empty")
	}
	lockPath := socketPath + ".instance"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("ipc: open instance lock: %w", err)
	}
	for {
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("ipc: lock instance: %w", err)
	}
	return f, nil
}
