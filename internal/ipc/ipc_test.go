package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func tempDir(t *testing.T) string {
	t.Helper()
	base := ""
	if len(os.TempDir()) > 40 {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "ipc-")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

type logRecorder struct {
	mu    sync.Mutex
	lines []string
}

func (l *logRecorder) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logRecorder) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.lines)
}

func (l *logRecorder) joined() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func TestSocketNameAndPath(t *testing.T) {
	name, err := SocketName("obar", "wayland-1")
	if err != nil || name != "obar-wayland-1.sock" {
		t.Fatalf("SocketName = %q, %v; want obar-wayland-1.sock", name, err)
	}
	name, err = SocketName("app", "/run/user/1000/wayland-9")
	if err != nil || name != "app-wayland-9.sock" {
		t.Fatalf("SocketName with path = %q, %v; want app-wayland-9.sock", name, err)
	}
	for _, bad := range []string{"", ".", ".."} {
		if _, err := SocketName("obar", bad); err == nil || err.Error() != "WAYLAND_DISPLAY is not set" {
			t.Fatalf("SocketName(%q) error = %v; want WAYLAND_DISPLAY error", bad, err)
		}
	}
	if _, err := SocketName("", "wayland-1"); err == nil {
		t.Fatal("SocketName with empty app succeeded; want error")
	}

	path, err := SocketPath("/run/user/1000", "obar", "wayland-1")
	if err != nil || path != filepath.Join("/run/user/1000", "obar-wayland-1.sock") {
		t.Fatalf("SocketPath = %q, %v", path, err)
	}
	if _, err := SocketPath("", "obar", "wayland-1"); err == nil || err.Error() != "XDG_RUNTIME_DIR is not set" {
		t.Fatalf("SocketPath empty runtime error = %v", err)
	}
	if _, err := SocketPath("/tmp", "obar", ""); err == nil || err.Error() != "WAYLAND_DISPLAY is not set" {
		t.Fatalf("SocketPath missing display error = %v", err)
	}
}

func TestEnvSocketPath(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	path, err := EnvSocketPath("obar")
	if err != nil || path != "/run/user/1000/obar-wayland-1.sock" {
		t.Fatalf("EnvSocketPath = %q, %v", path, err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := EnvSocketPath("obar"); err == nil || err.Error() != "XDG_RUNTIME_DIR is not set" {
		t.Fatalf("EnvSocketPath empty runtime error = %v", err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("WAYLAND_DISPLAY", "")
	if _, err := EnvSocketPath("obar"); err == nil || err.Error() != "WAYLAND_DISPLAY is not set" {
		t.Fatalf("EnvSocketPath empty display error = %v", err)
	}
}

func TestSanitizeLine(t *testing.T) {
	got := SanitizeLine("  a\rb\nc  ")
	if got != "a b c" {
		t.Fatalf("SanitizeLine = %q; want %q", got, "a b c")
	}
}

func TestListenReplacesStaleSocket(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")

	raw, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("raw listen: %v", err)
	}
	if ul, ok := raw.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	raw.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}

	logs := &logRecorder{}
	srv, err := Listen(path, func(line string) string { return "ok " + line }, logs.logf)
	if err != nil {
		t.Fatalf("Listen stale: %v", err)
	}
	if srv == nil {
		t.Fatal("Listen stale returned nil server")
	}
	defer srv.Close()

	got, err := Send(path, "  hello\nworld  ", time.Second)
	if err != nil {
		t.Fatalf("Send after stale replacement: %v", err)
	}
	if got != "hello world" {
		t.Fatalf("Send reply = %q; want %q", got, "hello world")
	}
}

func TestListenPreservesLiveOwner(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")

	srv1, err := Listen(path, func(line string) string { return "ok owner " + line }, nil)
	if err != nil || srv1 == nil {
		t.Fatalf("first Listen = %v, %v", srv1, err)
	}
	defer srv1.Close()

	logs := &logRecorder{}
	srv2, err := Listen(path, func(line string) string { return "ok second" }, logs.logf)
	if err != nil {
		t.Fatalf("second Listen error: %v", err)
	}
	if srv2 != nil {
		srv2.Close()
		t.Fatal("second Listen returned a server; want nil")
	}
	if logs.count() != 1 || !strings.Contains(logs.joined(), "already owns") {
		t.Fatalf("second Listen logs = %q; want single already-owns line", logs.joined())
	}

	got, err := Send(path, "ping", time.Second)
	if err != nil || got != "owner ping" {
		t.Fatalf("first owner reply = %q, %v; want owner ping", got, err)
	}
}

func TestListenPreservesNonSocket(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}

	logs := &logRecorder{}
	srv, err := Listen(path, func(string) string { return "ok" }, logs.logf)
	if err != nil {
		t.Fatalf("Listen non-socket error: %v", err)
	}
	if srv != nil {
		srv.Close()
		t.Fatal("Listen non-socket returned a server; want nil")
	}
	if logs.count() != 1 || !strings.Contains(logs.joined(), "not a socket") {
		t.Fatalf("non-socket logs = %q", logs.joined())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep me" {
		t.Fatalf("regular file changed: %q, %v", data, err)
	}
}

func TestListenRejectsOversizedLine(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")
	var calls atomic.Int32
	srv, err := Listen(path, func(line string) string {
		calls.Add(1)
		return "ok " + line
	}, nil)
	if err != nil || srv == nil {
		t.Fatalf("Listen = %v, %v", srv, err)
	}
	defer srv.Close()

	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatalf("dial raw: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte(strings.Repeat("a", MaxLineBytes+10))); err != nil {
		t.Fatalf("write oversized line: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read oversized reply: %v", err)
	}
	if reply != "error command too long\n" {
		t.Fatalf("oversized reply = %q; want %q", reply, "error command too long\n")
	}
	if calls.Load() != 0 {
		t.Fatalf("handler called %d times; want 0", calls.Load())
	}
}

func TestListenRejectsBusyAtMaxConnections(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")
	entered := make(chan struct{}, MaxConnections)
	release := make(chan struct{})
	srv, err := Listen(path, func(line string) string {
		entered <- struct{}{}
		<-release
		return "ok " + line
	}, nil)
	if err != nil || srv == nil {
		t.Fatalf("Listen = %v, %v", srv, err)
	}
	defer srv.Close()

	conns := make([]net.Conn, 0, MaxConnections)
	defer func() {
		for _, conn := range conns {
			conn.Close()
		}
	}()
	for i := 0; i < MaxConnections; i++ {
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		conns = append(conns, conn)
		if _, err := conn.Write([]byte("hold\n")); err != nil {
			t.Fatalf("write hold %d: %v", i, err)
		}
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatalf("handler %d did not start", i)
		}
	}

	busy, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatalf("dial busy: %v", err)
	}
	defer busy.Close()
	if _, err := busy.Write([]byte("ping\n")); err != nil && !errors.Is(err, syscall.EPIPE) && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("write busy: %v", err)
	}
	_ = busy.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, err := bufio.NewReader(busy).ReadString('\n')
	if err != nil {
		t.Fatalf("read busy reply: %v", err)
	}
	if reply != "error busy\n" {
		t.Fatalf("busy reply = %q; want %q", reply, "error busy\n")
	}
	if _, err := Send(path, "ping", time.Second); err == nil || err.Error() != "busy" {
		t.Fatalf("Send while busy = %v; want error %q", err, "busy")
	}

	close(release)
	for i, conn := range conns {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		reply, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			t.Fatalf("read held reply %d: %v", i, err)
		}
		if reply != "ok hold\n" {
			t.Fatalf("held reply %d = %q; want %q", i, reply, "ok hold\n")
		}
	}
}

func TestReplySanitization(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")
	var gotLine string
	var mu sync.Mutex
	srv, err := Listen(path, func(line string) string {
		mu.Lock()
		gotLine = line
		mu.Unlock()
		return "ok first\nsecond\rthird"
	}, nil)
	if err != nil || srv == nil {
		t.Fatalf("Listen = %v, %v", srv, err)
	}
	defer srv.Close()

	reply, err := Send(path, "  ping  ", time.Second)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if reply != "first second third" {
		t.Fatalf("sanitized reply = %q; want %q", reply, "first second third")
	}
	mu.Lock()
	line := gotLine
	mu.Unlock()
	if line != "ping" {
		t.Fatalf("handler line = %q; want %q", line, "ping")
	}
}

func TestSendNotRunning(t *testing.T) {
	dir := tempDir(t)
	if _, err := Send(filepath.Join(dir, "missing.sock"), "ping", time.Second); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("missing socket error = %v; want ErrNotRunning", err)
	}

	stale := filepath.Join(dir, "stale.sock")
	raw, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatalf("raw listen: %v", err)
	}
	if ul, ok := raw.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	raw.Close()
	if _, err := Send(stale, "ping", time.Second); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("stale socket error = %v; want ErrNotRunning", err)
	}
}

func TestSendParsesReplies(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "obar-wayland-1.sock")
	srv, err := Listen(path, func(line string) string {
		switch line {
		case "bare":
			return "ok"
		case "detail":
			return "ok hello world"
		case "fail":
			return "error bad thing"
		case "weird":
			return "weird reply"
		case "empty":
			return ""
		case "huge":
			return "ok " + strings.Repeat("x", MaxReplyBytes+10)
		default:
			return "error unknown"
		}
	}, nil)
	if err != nil || srv == nil {
		t.Fatalf("Listen = %v, %v", srv, err)
	}
	defer srv.Close()

	if got, err := Send(path, "bare", time.Second); err != nil || got != "" {
		t.Fatalf("bare = %q, %v; want empty nil", got, err)
	}
	if got, err := Send(path, "detail", time.Second); err != nil || got != "hello world" {
		t.Fatalf("detail = %q, %v; want hello world", got, err)
	}
	if got, err := Send(path, "fail", time.Second); err == nil || err.Error() != "bad thing" || errors.Is(err, ErrNotRunning) {
		t.Fatalf("fail = %q, %v; want server error", got, err)
	}
	if _, err := Send(path, "weird", time.Second); err == nil || !strings.Contains(err.Error(), "unexpected reply") {
		t.Fatalf("weird error = %v; want unexpected reply", err)
	}
	if _, err := Send(path, "empty", time.Second); err == nil {
		t.Fatal("empty reply succeeded; want error")
	}
	if _, err := Send(path, "huge", time.Second); err == nil || !strings.Contains(err.Error(), "size cap") {
		t.Fatalf("huge reply error = %v; want size cap", err)
	}
}

func TestSendWithFallback(t *testing.T) {
	dir := tempDir(t)
	missing := filepath.Join(dir, "missing.sock")
	primaryPath := filepath.Join(dir, "primary.sock")
	fallbackPath := filepath.Join(dir, "fallback.sock")

	t.Run("primary not running uses fallback", func(t *testing.T) {
		fb, err := Listen(fallbackPath, func(line string) string { return "ok fallback " + line }, nil)
		if err != nil || fb == nil {
			t.Fatalf("fallback Listen = %v, %v", fb, err)
		}
		defer fb.Close()

		reply, usedFallback, err := SendWithFallback(missing, fallbackPath, "cmd", time.Second)
		if err != nil || !usedFallback || reply != "fallback cmd" {
			t.Fatalf("fallback result = %q, %v, %v; want fallback cmd, true, nil", reply, usedFallback, err)
		}
	})

	t.Run("primary success does not touch fallback", func(t *testing.T) {
		var fallbackCalls atomic.Int32
		p, err := Listen(primaryPath, func(line string) string { return "ok primary " + line }, nil)
		if err != nil || p == nil {
			t.Fatalf("primary Listen = %v, %v", p, err)
		}
		defer p.Close()
		fb, err := Listen(fallbackPath, func(line string) string {
			fallbackCalls.Add(1)
			return "ok fallback"
		}, nil)
		if err != nil || fb == nil {
			t.Fatalf("fallback Listen = %v, %v", fb, err)
		}
		defer fb.Close()

		reply, usedFallback, err := SendWithFallback(primaryPath, fallbackPath, "cmd", time.Second)
		if err != nil || usedFallback || reply != "primary cmd" {
			t.Fatalf("primary result = %q, %v, %v", reply, usedFallback, err)
		}
		if fallbackCalls.Load() != 0 {
			t.Fatalf("fallback called %d times; want 0", fallbackCalls.Load())
		}
	})

	t.Run("server error does not fall back", func(t *testing.T) {
		var fallbackCalls atomic.Int32
		p, err := Listen(primaryPath, func(line string) string { return "error rejected" }, nil)
		if err != nil || p == nil {
			t.Fatalf("primary Listen = %v, %v", p, err)
		}
		defer p.Close()
		fb, err := Listen(fallbackPath, func(line string) string {
			fallbackCalls.Add(1)
			return "ok fallback"
		}, nil)
		if err != nil || fb == nil {
			t.Fatalf("fallback Listen = %v, %v", fb, err)
		}
		defer fb.Close()

		reply, usedFallback, err := SendWithFallback(primaryPath, fallbackPath, "cmd", time.Second)
		if err == nil || err.Error() != "rejected" || usedFallback || reply != "" {
			t.Fatalf("server error result = %q, %v, %v; want rejected, false", reply, usedFallback, err)
		}
		if fallbackCalls.Load() != 0 {
			t.Fatalf("fallback called %d times after server error; want 0", fallbackCalls.Load())
		}
	})

	t.Run("timeout does not fall back", func(t *testing.T) {
		var fallbackCalls atomic.Int32
		release := make(chan struct{})
		p, err := Listen(primaryPath, func(line string) string {
			<-release
			return "ok too late"
		}, nil)
		if err != nil || p == nil {
			t.Fatalf("primary Listen = %v, %v", p, err)
		}
		defer p.Close()
		fb, err := Listen(fallbackPath, func(line string) string {
			fallbackCalls.Add(1)
			return "ok fallback"
		}, nil)
		if err != nil || fb == nil {
			t.Fatalf("fallback Listen = %v, %v", fb, err)
		}
		defer fb.Close()

		reply, usedFallback, err := SendWithFallback(primaryPath, fallbackPath, "cmd", 80*time.Millisecond)
		close(release)
		if err == nil || errors.Is(err, ErrNotRunning) || usedFallback || reply != "" {
			t.Fatalf("timeout result = %q, %v, %v; want timeout error, false", reply, usedFallback, err)
		}
		if fallbackCalls.Load() != 0 {
			t.Fatalf("fallback called %d times after timeout; want 0", fallbackCalls.Load())
		}
	})

	t.Run("same or empty fallback is not retried", func(t *testing.T) {
		reply, usedFallback, err := SendWithFallback(missing, missing, "cmd", time.Second)
		if !errors.Is(err, ErrNotRunning) || usedFallback || reply != "" {
			t.Fatalf("same path result = %q, %v, %v; want ErrNotRunning false", reply, usedFallback, err)
		}
		reply, usedFallback, err = SendWithFallback(missing, "", "cmd", time.Second)
		if !errors.Is(err, ErrNotRunning) || usedFallback || reply != "" {
			t.Fatalf("empty fallback result = %q, %v, %v; want ErrNotRunning false", reply, usedFallback, err)
		}
	})

	t.Run("fallback also not running returns usedFallback true", func(t *testing.T) {
		otherMissing := filepath.Join(dir, "missing2.sock")
		reply, usedFallback, err := SendWithFallback(missing, otherMissing, "cmd", time.Second)
		if !errors.Is(err, ErrNotRunning) || !usedFallback || reply != "" {
			t.Fatalf("both missing result = %q, %v, %v; want ErrNotRunning true", reply, usedFallback, err)
		}
	})
}
