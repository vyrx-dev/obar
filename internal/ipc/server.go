package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	DefaultReplyTimeout = 2 * time.Second
	ChangeReplyTimeout  = 30 * time.Second
	DialTimeout         = 200 * time.Millisecond
	ClientReadTimeout   = time.Second
	MaxLineBytes        = 4096
	MaxReplyBytes       = 16 * 1024
	MaxConnections      = 16
)

// Handler receives one trimmed, single-line command and returns one reply line
// such as "ok ..." or "error ...".
type Handler func(line string) string

// SanitizeLine flattens a reply to one line so filenames or joined errors can
// never inject extra protocol lines.
func SanitizeLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// Server owns one listening Unix socket and its bounded connection handlers.
type Server struct {
	listener net.Listener
	close    sync.Once
}

// Listen takes the display's socket for this instance. A live instance that
// already answers keeps the socket: the second instance logs once and runs
// without IPC. A stale inode is replaced, while any other file is left alone.
func Listen(path string, handler Handler, logf func(string, ...any)) (*Server, error) {
	if logf == nil {
		logf = log.Printf
	}

	// The lock file serialises the probe/unlink/listen sequence, so two
	// instances starting at once cannot both unlink and relisten on the same
	// socket.
	lockFile, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		lockFile.Close()
		return nil, err
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	conn, dialErr := net.DialTimeout("unix", path, DialTimeout)
	if dialErr == nil {
		conn.Close()
		logf("ipc: a bar already owns %s; running without ipc", path)
		return nil, nil
	}

	info, statErr := os.Lstat(path)
	switch {
	case statErr == nil && info.Mode()&os.ModeSocket == 0:
		logf("ipc: %s exists and is not a socket; running without ipc", path)
		return nil, nil
	case statErr == nil:
		// A socket is only ours to replace when the dial was refused: the
		// inode is stale. A timeout or any other failure means another
		// instance is starting up or owns the socket, so it is left alone.
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			logf("ipc: %s is owned or busy; running without ipc", path)
			return nil, nil
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	case errors.Is(statErr, fs.ErrNotExist):
		// Nothing there; fall through to listen.
	default:
		return nil, statErr
	}

	listener, err := net.Listen("unix", path)
	if err != nil {
		// Another instance may have won the race between the dial and the
		// listen; it owns the socket now.
		if errors.Is(err, syscall.EADDRINUSE) {
			logf("ipc: a bar already owns %s; running without ipc", path)
			return nil, nil
		}
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, err
	}

	server := &Server{listener: listener}
	slots := make(chan struct{}, MaxConnections)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				continue
			}
			select {
			case slots <- struct{}{}:
				go func() {
					defer func() { <-slots }()
					serveConn(conn, handler)
				}()
			default:
				_ = conn.SetWriteDeadline(time.Now().Add(DialTimeout))
				_, _ = io.WriteString(conn, "error busy\n")
				conn.Close()
			}
		}
	}()
	return server, nil
}

// Close closes the listener. UnixListener.Close unlinks its own socket by
// default, so removing the path again would delete a replacement listener's
// socket.
func (s *Server) Close() {
	if s == nil {
		return
	}
	s.close.Do(func() {
		_ = s.listener.Close()
	})
}

// serveConn reads one line, hands it to the handler and writes one sanitized
// reply line with a short write deadline.
func serveConn(conn net.Conn, handler Handler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(ClientReadTimeout))
	line, err := bufio.NewReader(io.LimitReader(conn, MaxLineBytes+1)).ReadString('\n')
	payload := strings.TrimSuffix(line, "\n")
	if len(payload) > MaxLineBytes {
		writeReply(conn, "error command too long")
		return
	}
	if err != nil {
		return
	}
	var reply string
	if handler != nil {
		reply = handler(strings.TrimSpace(payload))
	} else {
		reply = "error no handler"
	}
	writeReply(conn, reply)
}

func writeReply(conn net.Conn, reply string) {
	_ = conn.SetWriteDeadline(time.Now().Add(ClientReadTimeout))
	_, _ = fmt.Fprintln(conn, SanitizeLine(reply))
}
