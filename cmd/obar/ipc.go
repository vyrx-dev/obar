package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ipcCommand is one request from `obar --wall`. The socket carries command
// names so a later verb can be added without a second protocol.
type ipcCommand string

const (
	ipcWallpaperCommand ipcCommand = "wallpaper"
	ipcReplyTimeout                = 2 * time.Second
	ipcDialTimeout                 = 200 * time.Millisecond
	ipcClientTimeout               = time.Second
)

// ipcSocketName keys the socket by Wayland display, so one bar per session
// owns it and a second bar on the same display stays out of the way.
func ipcSocketName(waylandDisplay string) (string, error) {
	base := filepath.Base(waylandDisplay)
	if base == "" || base == "." || base == ".." {
		return "", errors.New("WAYLAND_DISPLAY is not set")
	}
	return "obar-" + base + ".sock", nil
}

// ipcSocketPath resolves the runtime socket. The caller passes the environment
// so tests never depend on the session that runs them.
func ipcSocketPath(runtimeDir, waylandDisplay string) (string, error) {
	if runtimeDir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	name, err := ipcSocketName(waylandDisplay)
	if err != nil {
		return "", err
	}
	return filepath.Join(runtimeDir, name), nil
}

// wallpaperCommandPath is the CLI's view of the same path the bar listens on.
func wallpaperCommandPath() (string, error) {
	return ipcSocketPath(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY"))
}

// listenIPC takes the display's socket for this bar. A live bar that already
// answers keeps the socket: the second bar logs once and runs without IPC.
// A stale inode is replaced, while any other file is left alone.
func listenIPC(path, display string) (<-chan ipcCommand, func(), error) {
	closeFn := func() {}

	if conn, err := net.DialTimeout("unix", path, ipcDialTimeout); err == nil {
		conn.Close()
		log.Printf("obar: ipc: a bar already owns %s; running without ipc", path)
		return nil, closeFn, nil
	}

	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			log.Printf("obar: ipc: %s exists and is not a socket; running without ipc", path)
			return nil, closeFn, nil
		}
		if err := os.Remove(path); err != nil {
			return nil, closeFn, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, closeFn, err
	}

	listener, err := net.Listen("unix", path)
	if err != nil {
		// Another bar may have won the race between the dial and the listen;
		// it owns the socket now.
		if errors.Is(err, syscall.EADDRINUSE) {
			log.Printf("obar: ipc: a bar already owns %s; running without ipc", path)
			return nil, closeFn, nil
		}
		return nil, closeFn, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		os.Remove(path)
		return nil, closeFn, err
	}

	commands := make(chan ipcCommand, 8)
	var once sync.Once
	closeFn = func() {
		once.Do(func() {
			listener.Close()
			os.Remove(path)
		})
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				continue
			}
			go handleIPCConn(conn, display, commands)
		}
	}()

	return commands, closeFn, nil
}

// handleIPCConn reads one line, hands a known command to the main loop and
// answers immediately. Input work never blocks the bar: a full queue is
// reported as an error instead of waiting.
func handleIPCConn(conn net.Conn, display string, commands chan<- ipcCommand) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(ipcReplyTimeout))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return
	}
	command := ipcCommand(strings.TrimSpace(line))
	switch command {
	case ipcWallpaperCommand:
		select {
		case commands <- command:
			fmt.Fprintf(conn, "ok %s\n", display)
		default:
			fmt.Fprintln(conn, "error busy")
		}
	case "":
		fmt.Fprintln(conn, "error empty command")
	default:
		fmt.Fprintf(conn, "error unknown command %q\n", string(command))
	}
}

// selectWallpaperOutput picks the bar the CLI opens the picker on: the focused
// output first, then the last bar the pointer entered, then the first output in
// connector order.
func selectWallpaperOutput(outputs []string, focused, lastEntered string) (string, bool) {
	if len(outputs) == 0 {
		return "", false
	}
	for _, name := range outputs {
		if name != "" && name == focused {
			return name, true
		}
	}
	for _, name := range outputs {
		if name != "" && name == lastEntered {
			return name, true
		}
	}
	sorted := append([]string(nil), outputs...)
	sort.Strings(sorted)
	return sorted[0], true
}

// registerWallpaperFlags adds the one-shot picker verbs. Both spellings mean
// the same request; they never start a bar.
func registerWallpaperFlags(fs *flag.FlagSet) (wall, wallpaper *bool) {
	wall = fs.Bool("wall", false, "ask a running bar to open the wallpaper picker, then exit")
	wallpaper = fs.Bool("wallpaper", false, "alias for -wall")
	return wall, wallpaper
}

// ipcDialMessage reports the two expected failures as the owner's one-line
// messages instead of raw syscall text.
func ipcDialMessage(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("not running")
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return errors.New("connection refused")
	}
	return err
}

// sendWallpaperCommand asks the running bar for the picker and returns its
// acknowledgement line.
func sendWallpaperCommand(path string) (string, error) {
	conn, err := net.DialTimeout("unix", path, ipcClientTimeout)
	if err != nil {
		return "", ipcDialMessage(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(ipcReplyTimeout))

	if _, err := io.WriteString(conn, string(ipcWallpaperCommand)+"\n"); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", errors.New("no answer from the bar")
	}
	reply := strings.TrimSpace(line)
	if strings.HasPrefix(reply, "ok ") {
		return reply, nil
	}
	if strings.HasPrefix(reply, "error ") {
		return "", errors.New(strings.TrimPrefix(reply, "error "))
	}
	return "", fmt.Errorf("unexpected reply %q", reply)
}

// runWallpaperCommand is the CLI branch: the ack goes to stdout, failures to
// stderr, and the return value is the process exit code.
func runWallpaperCommand(path string, stdout, stderr io.Writer) int {
	ack, err := sendWallpaperCommand(path)
	if err != nil {
		fmt.Fprintf(stderr, "obar: wallpaper: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}
