package ipc

import (
	"errors"
	"os"
	"path/filepath"
)

// SocketName keys the socket by Wayland display, so one instance per session
// owns it and a second instance on the same display stays out of the way.
func SocketName(app, waylandDisplay string) (string, error) {
	if app == "" {
		return "", errors.New("app name is not set")
	}
	base := filepath.Base(waylandDisplay)
	if base == "" || base == "." || base == ".." {
		return "", errors.New("WAYLAND_DISPLAY is not set")
	}
	return app + "-" + base + ".sock", nil
}

// SocketPath resolves the runtime socket under runtimeDir. Callers pass the
// environment so tests never depend on the session that runs them.
func SocketPath(runtimeDir, app, waylandDisplay string) (string, error) {
	if runtimeDir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	name, err := SocketName(app, waylandDisplay)
	if err != nil {
		return "", err
	}
	return filepath.Join(runtimeDir, name), nil
}

// EnvSocketPath resolves the runtime socket from XDG_RUNTIME_DIR and
// WAYLAND_DISPLAY.
func EnvSocketPath(app string) (string, error) {
	return SocketPath(os.Getenv("XDG_RUNTIME_DIR"), app, os.Getenv("WAYLAND_DISPLAY"))
}
