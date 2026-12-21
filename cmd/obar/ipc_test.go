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

	"github.com/vyrx-dev/obar/internal/testutil"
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

func TestParseIPCRequest(t *testing.T) {
	for _, tc := range []struct {
		line string
		verb string
		arg  string
		err  string
	}{
		{"", "", "", "error empty command"},
		{"wallpaper", "open", "", ""},
		{"wallpaper next", "next", "", ""},
		{"wallpaper prev", "prev", "", ""},
		{"wallpaper random", "random", "", ""},
		{"wallpaper set 3", "set", "3", ""},
		{"wallpaper set", "", "", "error set needs an index"},
		{"wallpaper set -1", "", "", "error set needs a non-negative index"},
		{"wallpaper set x", "", "", "error set needs a non-negative index"},
		{"wallpaper next 1", "", "", "error next takes no argument"},
		{"wallpaper bogus", "", "", "error unknown wallpaper command"},
		{"not-a-command", "", "", "error unknown command"},
		{"wallpaper next 1 2", "", "", "error too many arguments"},
	} {
		request, problem := parseIPCRequest(tc.line)
		if tc.err != "" {
			if !strings.HasPrefix(problem, tc.err) {
				t.Errorf("%q error = %q, want prefix %q", tc.line, problem, tc.err)
			}
			continue
		}
		if problem != "" {
			t.Errorf("%q error = %q, want none", tc.line, problem)
			continue
		}
		if request.verb != tc.verb || request.arg != tc.arg {
			t.Errorf("%q parsed as %q/%q, want %q/%q", tc.line, request.verb, request.arg, tc.verb, tc.arg)
		}
	}
}

func TestWallpaperCommandWritesExactLineAndAcceptsAck(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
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
		conn.Write([]byte("ok /pictures/a.png\n"))
	}()

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(path, "next", "", &stdout, &stderr); code != 0 {
		t.Fatalf("runWallpaperCommand exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok /pictures/a.png\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	select {
	case line := <-lines:
		if line != "wallpaper next\n" {
			t.Errorf("line = %q, want %q", line, "wallpaper next\n")
		}
	case <-time.After(time.Second):
		t.Fatal("the fake listener saw no line")
	}
}

func TestWallpaperCommandOpenKeepsBareLine(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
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
	if code := runWallpaperCommand(path, "open", "", &stdout, &stderr); code != 0 {
		t.Fatalf("runWallpaperCommand exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok wayland-1\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if line := <-lines; line != "wallpaper\n" {
		t.Errorf("line = %q, want the bare wallpaper line", line)
	}
}

func TestWallpaperCommandReportsErrorReply(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		bufio.NewReader(conn).ReadString('\n')
		conn.Write([]byte("error no wallpapers\n"))
	}()

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(path, "random", "", &stdout, &stderr); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: no wallpapers") {
		t.Errorf("stderr = %q, want the bar's error", stderr.String())
	}
}

func TestListenIPCReplacesStaleSocket(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	stale, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("stale listen: %v", err)
	}
	// A crashed bar leaves its inode behind; Go's default close would unlink it.
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	stale.Close()

	requests, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	defer closeFn()
	if requests == nil {
		t.Fatal("listenIPC reported another owner for a stale socket")
	}

	type ack struct {
		reply string
		err   error
	}
	result := make(chan ack, 1)
	go func() {
		reply, err := sendWallpaperCommand(path, "open", "")
		result <- ack{reply, err}
	}()

	select {
	case request := <-requests:
		if request.verb != "open" {
			t.Errorf("verb = %q, want open", request.verb)
		}
		request.reply <- "ok wayland-1"
	case <-time.After(time.Second):
		t.Fatal("no request reached the channel")
	}
	got := <-result
	if got.err != nil || got.reply != "ok wayland-1" {
		t.Fatalf("sendWallpaperCommand = %q, %v; want ok wayland-1", got.reply, got.err)
	}

	closeFn()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("closer left the socket at %s", path)
	}
}

func TestListenIPCSkipsNonSocketFile(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	requests, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	closeFn()
	if requests != nil {
		t.Error("listenIPC took a normal file as its socket")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Errorf("the non-socket file changed: %q, %v", data, err)
	}
}

func TestListenIPCPreservesSocketWhenDialFails(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	// With no write permission the dial fails with something other than
	// ECONNREFUSED (or, as root, succeeds); either way the socket is owned by
	// another process and must be left alone, not unlinked.
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}

	requests, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	closeFn()
	if requests != nil {
		t.Error("listenIPC took a socket it could not own")
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("the busy socket was removed: %v", err)
	}
}

func TestSendIPCCommandRejectsOversizedReply(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = bufio.NewReader(conn).ReadString('\n')
		_, _ = conn.Write([]byte("ok " + strings.Repeat("x", maxIPCReplyBytes+128) + "\n"))
	}()

	reply, err := sendIPCCommand(path, "wallpaper", ipcReplyTimeout)
	if err == nil || !strings.Contains(err.Error(), "size cap") {
		t.Fatalf("sendIPCCommand() = %q, %v; want an over-the-cap error", reply, err)
	}
}

func TestRunWallpaperCommandReportsMissingAndRefused(t *testing.T) {
	missing := filepath.Join(testutil.ShortTempDir(t), "obar-missing.sock")
	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(missing, "open", "", &stdout, &stderr); code != 1 {
		t.Errorf("missing socket exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("missing socket stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: neither obar nor opill is running") {
		t.Errorf("missing socket stderr = %q, want neither shell diagnostic", stderr.String())
	}

	path := filepath.Join(testutil.ShortTempDir(t), "obar-refused.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()
	stdout.Reset()
	stderr.Reset()
	if code := runWallpaperCommand(path, "open", "", &stdout, &stderr); code != 1 {
		t.Errorf("refused socket exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("refused socket stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: neither obar nor opill is running") {
		t.Errorf("refused socket stderr = %q, want neither shell diagnostic", stderr.String())
	}
}

func TestUnknownIPCCommandRepliesWithError(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	requests, closeFn, err := listenIPC(path, "wayland-1")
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
	select {
	case request := <-requests:
		t.Errorf("unknown command reached the channel: %q", request.verb)
	default:
	}
}

func TestOversizedIPCRequestIsRejected(t *testing.T) {
	path := filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	requests, closeFn, err := listenIPC(path, "wayland-1")
	if err != nil {
		t.Fatalf("listenIPC: %v", err)
	}
	defer closeFn()

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))

	oversized := strings.Repeat("a", maxIPCLineBytes+16) + "\n"
	if _, err := conn.Write([]byte(oversized)); err != nil {
		t.Fatalf("write: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if got, want := strings.TrimSpace(line), "error command too long"; got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
	select {
	case request := <-requests:
		t.Errorf("oversized request reached the channel: %q", request.verb)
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

func TestWallpaperCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		verb string
		arg  string
		err  string
	}{
		{[]string{"--wall"}, "open", "", ""},
		{[]string{"-wall"}, "open", "", ""},
		{[]string{"--wall", "next"}, "next", "", ""},
		{[]string{"--wall=prev"}, "prev", "", ""},
		{[]string{"--wall", "random"}, "random", "", ""},
		{[]string{"--wall", "set", "3"}, "set", "3", ""},
		{[]string{"--wall=set", "2"}, "set", "2", ""},
		{[]string{"--wall", "set", "-1"}, "", "", "set needs a non-negative index"},
		{[]string{"--wall", "set", "x"}, "", "", "set needs a non-negative index"},
		{[]string{"--wall", "set"}, "", "", "set needs one index"},
		{[]string{"--wall", "bogus"}, "", "", "unknown wallpaper command"},
		{[]string{"--wall=open", "next"}, "", "", "conflicting wallpaper commands"},
		{[]string{"--wall", "next", "x"}, "", "", "unexpected argument"},
	} {
		fs := flag.NewFlagSet("obar", flag.ContinueOnError)
		wall := registerWallpaperFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		verb, arg, err := wallpaperCommandFromArgs(wall, fs.Args())
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%v error = %v, want %q", tc.args, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v: %v", tc.args, err)
			continue
		}
		if verb != tc.verb || arg != tc.arg {
			t.Errorf("%v = %q/%q, want %q/%q", tc.args, verb, arg, tc.verb, tc.arg)
		}
	}
}

func TestRegisterWallpaperFlagsAcceptsBareAndValue(t *testing.T) {
	for _, tc := range []struct {
		args []string
		verb string
	}{
		{[]string{"--wall"}, "open"},
		{[]string{"--wall=next"}, "next"},
		{[]string{"--wall", "random"}, "open"},
	} {
		fs := flag.NewFlagSet("obar", flag.ContinueOnError)
		wall := registerWallpaperFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if !wall.set || wall.verb != tc.verb {
			t.Errorf("%v set=%v verb=%q, want true/%q", tc.args, wall.set, wall.verb, tc.verb)
		}
	}
}

func fakeSocketReply(t *testing.T, path, reply string) <-chan string {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen %s: %v", path, err)
	}
	t.Cleanup(func() { listener.Close() })
	lines := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		lines <- line
		_, _ = conn.Write([]byte(reply + "\n"))
	}()
	return lines
}

func TestWallpaperSharedCommandFallsBackToOpill(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	primary := filepath.Join(dir, "obar-wayland-1.sock")
	fallback := filepath.Join(dir, "opill-wayland-1.sock")
	lines := fakeSocketReply(t, fallback, "ok /pictures/fallback.png")

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(primary, "random", "", &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok /pictures/fallback.png\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	select {
	case line := <-lines:
		if line != "wallpaper random\n" {
			t.Errorf("opill line = %q, want %q", line, "wallpaper random\n")
		}
	case <-time.After(time.Second):
		t.Fatal("opill socket saw no line")
	}
}

func TestOSDBrightnessFallsBackToOpill(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	primary := filepath.Join(dir, "obar-wayland-1.sock")
	fallback := filepath.Join(dir, "opill-wayland-1.sock")
	lines := fakeSocketReply(t, fallback, "ok brightness 65")

	var stdout, stderr bytes.Buffer
	if code := runOSDCommand(primary, 65, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok brightness 65\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	select {
	case line := <-lines:
		if line != "osd brightness 65\n" {
			t.Errorf("opill line = %q, want %q", line, "osd brightness 65\n")
		}
	case <-time.After(time.Second):
		t.Fatal("opill socket saw no line")
	}
}

func TestWallpaperOpenFallsBackToOpillSymmetrically(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	primary := filepath.Join(dir, "obar-wayland-1.sock")
	fallback := filepath.Join(dir, "opill-wayland-1.sock")
	lines := fakeSocketReply(t, fallback, "ok HDMI-A-1")

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(primary, "open", "", &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q, want 0", code, stderr.String())
	}
	if got, want := stdout.String(), "ok HDMI-A-1\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	select {
	case line := <-lines:
		if line != "wallpaper\n" {
			t.Errorf("opill line = %q, want bare wallpaper", line)
		}
	case <-time.After(time.Second):
		t.Fatal("opill socket saw no open line")
	}
}

func TestWallpaperServerErrorDoesNotFallBackToOpill(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	primary := filepath.Join(dir, "obar-wayland-1.sock")
	fallback := filepath.Join(dir, "opill-wayland-1.sock")
	fakeSocketReply(t, primary, "error no wallpapers")
	lines := fakeSocketReply(t, fallback, "ok /pictures/fallback.png")

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(primary, "random", "", &stdout, &stderr); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: wallpaper: no wallpapers") {
		t.Errorf("stderr = %q, want no wallpapers", stderr.String())
	}
	select {
	case line := <-lines:
		t.Fatalf("server error fell back to opill: %q", line)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSharedCommandsReportNeitherShellRunning(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	primary := filepath.Join(dir, "obar-wayland-1.sock")

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCommand(primary, "random", "", &stdout, &stderr); code != 1 {
		t.Fatalf("wallpaper exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "neither obar nor opill is running") {
		t.Errorf("wallpaper stderr = %q, want neither shell error", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runOSDCommand(primary, 65, &stdout, &stderr); code != 1 {
		t.Fatalf("osd exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "neither obar nor opill is running") {
		t.Errorf("osd stderr = %q, want neither shell error", stderr.String())
	}
}
