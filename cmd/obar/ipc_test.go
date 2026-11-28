package main

import (
	"bufio"
	"bytes"
	"flag"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIPCSocketPathUsesSanitisedDisplay(t *testing.T) {
	path, err := ipcSocketPath("/run/user/1000", "/tmp/wayland-1")
	if err != nil {
		t.Fatalf("ipcSocketPath: %v", err)
	}
	if want := "/run/user/1000/obar-wayland-1.sock"; path != want {
		t.Errorf("path = %q, want %q", path, want)
	}

	for _, tc := range []struct{ runtimeDir, display string }{
		{"", "wayland-1"},
		{"/run/user/1000", ""},
	} {
		if _, err := ipcSocketPath(tc.runtimeDir, tc.display); err == nil {
			t.Errorf("ipcSocketPath(%q, %q) accepted a missing value", tc.runtimeDir, tc.display)
		}
	}
}

func TestWallpaperCommandWritesExactLineAndAcceptsAck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obar-test.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	lines := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		lines <- line
		conn.Write([]byte("ok wayland-1\n"))
	}()

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(path, &stdout, &stderr); code != 0 {
		t.Fatalf("runWallpaperCommand exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok wayland-1\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	select {
	case line := <-lines:
		if line != "wallpaper\n" {
			t.Errorf("line = %q, want %q", line, "wallpaper\n")
		}
	case <-time.After(time.Second):
		t.Fatal("the fake listener saw no line")
	}
}

func TestListenIPCReplacesStaleSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obar-test.sock")
	stale, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("stale listen: %v", err)
	}
	// A crashed bar leaves its inode behind; Go's default close would unlink it.
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()

	commands, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	defer closeFn()
	if commands == nil {
		t.Fatal("listenIPC reported another owner for a stale socket")
	}

	if ack, err := sendWallpaperCommand(path); err != nil || ack != "ok wayland-1" {
		t.Fatalf("sendWallpaperCommand = %q, %v; want ok wayland-1", ack, err)
	}
	select {
	case command := <-commands:
		if command != ipcWallpaperCommand {
			t.Errorf("command = %q, want %q", command, ipcWallpaperCommand)
		}
	case <-time.After(time.Second):
		t.Fatal("no command reached the channel")
	}

	closeFn()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("closer left the socket at %s", path)
	}
}

func TestListenIPCSkipsNonSocketFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obar-test.sock")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	commands, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	closeFn()
	if commands != nil {
		t.Error("listenIPC took a normal file as its socket")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Errorf("the non-socket file changed: %q, %v", data, err)
	}
}

func TestRunWallpaperCommandReportsMissingAndRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "obar-missing.sock")
	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(missing, &stdout, &stderr); code != 1 {
		t.Errorf("missing socket exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("missing socket stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: not running") {
		t.Errorf("missing socket stderr = %q, want not running", stderr.String())
	}

	path := filepath.Join(t.TempDir(), "obar-refused.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()
	stdout.Reset()
	stderr.Reset()
	if code := runWallpaperCommand(path, &stdout, &stderr); code != 1 {
		t.Errorf("refused socket exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("refused socket stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: connection refused") {
		t.Errorf("refused socket stderr = %q, want connection refused", stderr.String())
	}
}

func TestUnknownIPCCommandRepliesWithError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obar-test.sock")
	commands, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	defer closeFn()

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte("not-a-command\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if !strings.HasPrefix(line, "error unknown command") {
		t.Errorf("reply = %q, want an unknown-command error", line)
	}
	if commands == nil {
		t.Error("listenIPC returned no channel")
	}
	select {
	case command := <-commands:
		t.Errorf("unknown command reached the channel: %q", command)
	default:
	}
}

func TestSelectWallpaperOutputOrder(t *testing.T) {
	// Empty bars never select anything.
	if _, ok := selectWallpaperOutput(nil, "eDP-1", ""); ok {
		t.Error("empty outputs selected one")
	}

	outputs := []string{"HDMI-A-1", "eDP-1"}
	if got, ok := selectWallpaperOutput(outputs, "eDP-1", "HDMI-A-1"); !ok || got != "eDP-1" {
		t.Errorf("focused selection = %q, %v; want eDP-1", got, ok)
	}
	if got, ok := selectWallpaperOutput(outputs, "", "HDMI-A-1"); !ok || got != "HDMI-A-1" {
		t.Errorf("last-entered selection = %q, %v; want HDMI-A-1", got, ok)
	}
	if got, ok := selectWallpaperOutput(outputs, "", ""); !ok || got != "HDMI-A-1" {
		t.Errorf("fallback selection = %q, %v; want the sorted first", got, ok)
	}
	if got, ok := selectWallpaperOutput(outputs, "DP-9", "DP-8"); !ok || got != "HDMI-A-1" {
		t.Errorf("unknown names selection = %q, %v; want HDMI-A-1", got, ok)
	}
}

func TestRegisterWallpaperFlagsAcceptsBothSpellings(t *testing.T) {
	for _, arg := range []string{"-wall", "--wall", "-wallpaper", "--wallpaper"} {
		fs := flag.NewFlagSet("obar", flag.ContinueOnError)
		wall, wallpaper := registerWallpaperFlags(fs)
		if err := fs.Parse([]string{arg}); err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
		if !*wall && !*wallpaper {
			t.Errorf("%s did not request the picker", arg)
		}
	}
}
