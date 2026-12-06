package niri

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortTempDir keeps socket paths well under Linux's 108-byte sun_path limit
// even when TMPDIR itself is long; /tmp is the shortest reliable parent.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "obar-test-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// serveAction starts a Unix socket that reads one action line, reports it and
// answers with reply.
func serveAction(t *testing.T, reply string) (socket string, lines <-chan string) {
	t.Helper()
	socket = filepath.Join(shortTempDir(t), "niri.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			return
		}
		received <- line
		_, _ = io.WriteString(conn, reply)
	}()
	return socket, received
}

func TestFocusWorkspaceSendsTheExactAction(t *testing.T) {
	socket, lines := serveAction(t, "{\"Ok\":\"Handled\"}\n")
	t.Setenv("NIRI_SOCKET", socket)

	if err := FocusWorkspace(42); err != nil {
		t.Fatalf("FocusWorkspace() = %v", err)
	}
	select {
	case line := <-lines:
		want := "{\"Action\":{\"FocusWorkspace\":{\"reference\":{\"Id\":42}}}}\n"
		if line != want {
			t.Fatalf("request = %q, want %q", line, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("niri never received the action")
	}
}

func TestFocusWorkspaceReportsAnErrorReply(t *testing.T) {
	socket, _ := serveAction(t, "{\"Err\":\"workspace 9 not found\"}\n")
	t.Setenv("NIRI_SOCKET", socket)

	err := FocusWorkspace(9)
	if err == nil || !strings.Contains(err.Error(), "workspace 9 not found") {
		t.Fatalf("FocusWorkspace() = %v, want the niri error", err)
	}
}

func TestFocusWorkspaceNeedsASocket(t *testing.T) {
	t.Setenv("NIRI_SOCKET", "")
	if err := FocusWorkspace(1); err == nil {
		t.Fatal("FocusWorkspace() succeeded without NIRI_SOCKET")
	}
}

func TestValidateActionReply(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		ok    bool
		match string
	}{
		{"handled", "{\"Ok\":\"Handled\"}\n", true, ""},
		{"error", "{\"Err\":\"no such workspace\"}\n", false, "no such workspace"},
		{"unexpected ok", "{\"Ok\":\"SomethingElse\"}\n", false, "SomethingElse"},
		{"empty object", "{}\n", false, "no Ok or Err"},
		{"not json", "Handled\n", false, "niri reply"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateActionReply(test.line)
			if test.ok {
				if err != nil {
					t.Fatalf("validateActionReply() = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.match) {
				t.Fatalf("validateActionReply() = %v, want %q", err, test.match)
			}
		})
	}
}
