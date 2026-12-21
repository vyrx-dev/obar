package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
)

// ErrNotRunning means the dial failed because no server owned the socket, so
// the caller can safely decide whether to run a pre-send fallback.
var ErrNotRunning = errors.New("ipc: server is not running")

// Send writes one sanitized command line to the server at path and returns the
// reply detail. The protocol is one line in, one line out.
func Send(path, line string, replyTimeout time.Duration) (string, error) {
	conn, err := net.DialTimeout("unix", path, DialTimeout)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
			return "", fmt.Errorf("%w: %v", ErrNotRunning, err)
		}
		return "", err
	}
	defer conn.Close()

	_ = conn.SetWriteDeadline(time.Now().Add(DialTimeout))
	_, writeErr := io.WriteString(conn, SanitizeLine(line)+"\n")
	_ = conn.SetReadDeadline(time.Now().Add(replyTimeout))
	replyLine, err := bufio.NewReader(io.LimitReader(conn, MaxReplyBytes+1)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		if writeErr != nil {
			return "", writeErr
		}
		return "", errors.New("no answer from the bar")
	}
	reply := strings.TrimSpace(replyLine)
	if len(reply) > MaxReplyBytes {
		return "", errors.New("reply over the size cap")
	}
	if reply == "" {
		if writeErr != nil {
			return "", writeErr
		}
		return "", errors.New("no answer from the bar")
	}
	if reply == "ok" {
		return "", nil
	}
	if strings.HasPrefix(reply, "ok ") {
		return strings.TrimPrefix(reply, "ok "), nil
	}
	if strings.HasPrefix(reply, "error ") {
		return "", errors.New(strings.TrimPrefix(reply, "error "))
	}
	return "", fmt.Errorf("unexpected reply %q", reply)
}

// SendWithFallback tries the primary path and retries on the fallback path
// only when the primary server was not running, so a command that may already
// have been sent is never replayed.
func SendWithFallback(primaryPath, fallbackPath, line string, replyTimeout time.Duration) (reply string, usedFallback bool, err error) {
	reply, err = Send(primaryPath, line, replyTimeout)
	if err == nil {
		return reply, false, nil
	}
	if !errors.Is(err, ErrNotRunning) || fallbackPath == "" || fallbackPath == primaryPath {
		return "", false, err
	}
	reply, err = Send(fallbackPath, line, replyTimeout)
	return reply, true, err
}
