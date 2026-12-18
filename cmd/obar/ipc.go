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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ipcRequest is one parsed command from the CLI. reply carries the one line the
// bar sends back; it is buffered because the client may have timed out already.
type ipcRequest struct {
	kind    string
	verb    string
	arg     string
	percent int
	reply   chan string
}

const (
	ipcKindWallpaper = "wallpaper"
	ipcKindMenu      = "menu"
	ipcKindBar       = "bar"
	ipcKindNotify    = "notify"
	ipcKindOSD       = "osd"

	ipcWallpaperVerb = "wallpaper"
	ipcMenuVerb      = "menu"
	ipcBarVerb       = "bar"
	ipcNotifyVerb    = "notify"
	ipcOSDVerb       = "osd"
	ipcOSDBrightness = "brightness"
	// ipcReplyTimeout covers an open or a rejected request. A change scans the
	// directory and restarts swaybg, so it gets the longer budget.
	ipcReplyTimeout  = 2 * time.Second
	ipcChangeTimeout = 30 * time.Second
	ipcDialTimeout   = 200 * time.Millisecond
	ipcClientTimeout = time.Second

	// maxIPCLineBytes bounds one request line before parsing, so a client
	// cannot make the bar allocate an arbitrarily large string.
	maxIPCLineBytes = 4096
	// maxIPCReplyBytes bounds one reply line, so a misbehaving or compromised
	// bar cannot make the CLI allocate without limit.
	maxIPCReplyBytes = 16 * 1024
	// maxIPCConnections bounds the live handler goroutines. Further clients
	// get one busy line instead of growing the process without limit.
	maxIPCConnections = 16
)

var wallpaperVerbs = map[string]bool{
	"open":   true,
	"next":   true,
	"prev":   true,
	"random": true,
	"set":    true,
}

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

// commandSocketPath is the shared socket for every CLI command: the wallpaper
// picker, `--menu` and `--bar` all talk to the one running bar.
func commandSocketPath() (string, error) {
	return wallpaperCommandPath()
}

// listenIPC takes the display's socket for this bar. A live bar that already
// answers keeps the socket: the second bar logs once and runs without IPC.
// A stale inode is replaced, while any other file is left alone.
func listenIPC(path, display string) (<-chan ipcRequest, func(), error) {
	closeFn := func() {}

	// The lock file serialises the probe/unlink/listen sequence, so two bars
	// starting at once cannot both unlink and relisten on the same socket.
	lockFile, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, closeFn, err
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		lockFile.Close()
		return nil, closeFn, err
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()

	conn, dialErr := net.DialTimeout("unix", path, ipcDialTimeout)
	if dialErr == nil {
		conn.Close()
		log.Printf("obar: ipc: a bar already owns %s; running without ipc", path)
		return nil, closeFn, nil
	}

	info, statErr := os.Lstat(path)
	switch {
	case statErr == nil && info.Mode()&os.ModeSocket == 0:
		log.Printf("obar: ipc: %s exists and is not a socket; running without ipc", path)
		return nil, closeFn, nil
	case statErr == nil:
		// A socket is only ours to replace when the dial was refused: the
		// inode is stale. A timeout or any other failure means another bar is
		// starting up or owns the socket, so it is left alone.
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			log.Printf("obar: ipc: %s is owned or busy; running without ipc", path)
			return nil, closeFn, nil
		}
		if err := os.Remove(path); err != nil {
			return nil, closeFn, err
		}
	case errors.Is(statErr, fs.ErrNotExist):
		// Nothing there; fall through to listen.
	default:
		return nil, closeFn, statErr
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
		return nil, closeFn, err
	}

	requests := make(chan ipcRequest, 8)
	var once sync.Once
	closeFn = func() {
		once.Do(func() {
			// UnixListener.Close unlinks its own socket by default, so removing
			// the path again would delete a replacement listener's socket.
			listener.Close()
		})
	}

	slots := make(chan struct{}, maxIPCConnections)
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
					handleIPCConn(conn, display, requests)
				}()
			default:
				_ = conn.SetWriteDeadline(time.Now().Add(ipcDialTimeout))
				fmt.Fprintln(conn, "error busy")
				conn.Close()
			}
		}
	}()

	return requests, closeFn, nil
}

// parseIPCRequest turns one socket line into a request. Every command keeps
// one verb namespace: wallpaper, menu or bar. An invalid line is answered
// without waking the main loop.
func parseIPCRequest(line string) (ipcRequest, string) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ipcRequest{}, "error empty command"
	}
	switch fields[0] {
	case ipcMenuVerb:
		if len(fields) < 2 {
			return ipcRequest{}, fmt.Sprintf("error menu needs a name (want %s)", strings.Join(menuNames(), ", "))
		}
		if len(fields) > 2 {
			return ipcRequest{}, "error too many arguments"
		}
		name, ok := canonicalMenuName(fields[1])
		if !ok {
			return ipcRequest{}, fmt.Sprintf("error unknown menu %q (want %s)", fields[1], strings.Join(menuNames(), ", "))
		}
		return ipcRequest{kind: ipcKindMenu, verb: name, reply: make(chan string, 1)}, ""
	case ipcNotifyVerb:
		if len(fields) < 2 {
			return ipcRequest{}, "error notify needs dismiss-all, restore, history or dnd"
		}
		command := strings.ToLower(fields[1])
		switch command {
		case "dismiss-all", "restore", "history":
			if len(fields) > 2 {
				return ipcRequest{}, "error too many arguments"
			}
			return ipcRequest{kind: ipcKindNotify, verb: command, reply: make(chan string, 1)}, ""
		case "dnd":
			if len(fields) > 3 {
				return ipcRequest{}, "error too many arguments"
			}
			action := ""
			if len(fields) == 3 {
				action = strings.ToLower(fields[2])
			}
			switch action {
			case "", "toggle", "on", "off":
				return ipcRequest{kind: ipcKindNotify, verb: command, arg: action, reply: make(chan string, 1)}, ""
			default:
				return ipcRequest{}, fmt.Sprintf("error unknown dnd command %q (want toggle, on or off)", fields[2])
			}
		default:
			return ipcRequest{}, fmt.Sprintf("error unknown notify command %q (want dismiss-all, restore, history or dnd)", fields[1])
		}
	case ipcBarVerb:
		if len(fields) > 2 {
			return ipcRequest{}, "error too many arguments"
		}
		action := "toggle"
		if len(fields) == 2 {
			action = strings.ToLower(fields[1])
		}
		switch action {
		case "toggle", "show", "hide":
			return ipcRequest{kind: ipcKindBar, verb: action, reply: make(chan string, 1)}, ""
		default:
			return ipcRequest{}, fmt.Sprintf("error unknown bar command %q (want toggle, show or hide)", fields[1])
		}
	case ipcOSDVerb:
		percent, err := osdCommandFromArgs(fields[1:])
		if err != nil {
			return ipcRequest{}, "error " + err.Error()
		}
		return ipcRequest{kind: ipcKindOSD, percent: percent, reply: make(chan string, 1)}, ""
	}
	if fields[0] != ipcWallpaperVerb {
		return ipcRequest{}, fmt.Sprintf("error unknown command %q", line)
	}
	request := ipcRequest{kind: ipcKindWallpaper, verb: "open", reply: make(chan string, 1)}
	if len(fields) >= 2 {
		request.verb = fields[1]
	}
	if len(fields) >= 3 {
		request.arg = fields[2]
	}
	if len(fields) > 3 {
		return ipcRequest{}, "error too many arguments"
	}
	switch request.verb {
	case "open", "next", "prev", "random":
		if request.arg != "" {
			return ipcRequest{}, fmt.Sprintf("error %s takes no argument", request.verb)
		}
	case "set":
		if request.arg == "" {
			return ipcRequest{}, "error set needs an index"
		}
		index, err := strconv.Atoi(request.arg)
		if err != nil || index < 0 {
			return ipcRequest{}, fmt.Sprintf("error set needs a non-negative index, got %q", request.arg)
		}
	default:
		return ipcRequest{}, fmt.Sprintf("error unknown wallpaper command %q (want open, next, prev, random or set)", request.verb)
	}
	return request, ""
}

// writeIPCReply sends one acknowledgement line back to a connected client with
// a short write deadline so a client that has already gone away cannot block
// the handler.
func writeIPCReply(conn net.Conn, reply string) {
	_ = conn.SetWriteDeadline(time.Now().Add(ipcReplyTimeout))
	fmt.Fprintln(conn, reply)
}

// handleIPCConn reads one line, hands it to the main loop and waits for the one
// reply line. A full queue or a main loop that never answers is reported as an
// error instead of blocking the bar.
func handleIPCConn(conn net.Conn, display string, requests chan<- ipcRequest) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(ipcReplyTimeout))
	line, err := bufio.NewReader(io.LimitReader(conn, maxIPCLineBytes+1)).ReadString('\n')
	payload := strings.TrimSuffix(line, "\n")
	if len(payload) > maxIPCLineBytes {
		writeIPCReply(conn, "error request too long")
		return
	}
	if err != nil {
		return
	}
	request, problem := parseIPCRequest(strings.TrimSpace(payload))
	if problem != "" {
		writeIPCReply(conn, problem)
		return
	}
	select {
	case requests <- request:
	default:
		writeIPCReply(conn, "error busy")
		return
	}
	timeout := ipcReplyTimeout
	if request.kind == ipcKindWallpaper && request.verb != "open" {
		timeout = ipcChangeTimeout
	}
	select {
	case reply := <-request.reply:
		writeIPCReply(conn, reply)
	case <-time.After(timeout):
		writeIPCReply(conn, "error timeout")
	}
}

// selectWallpaperOutput picks the bar the CLI opens the picker on: the focused
// output first, then the last bar the pointer entered, then the first output in
// connector order.
func selectWallpaperOutput(outputs []string, focused, lastEntered string) (string, bool) {
	return resolveOutput(outputs, focused, lastEntered, fallbackFirstOutput)
}

// wallpaperFlag is the `--wall` flag. It is a bool-flag value so a bare --wall
// still means open, while --wall=next and --wall next both parse. Validation is
// deferred so an unknown word gets the same one-line message as a bad argument.
type wallpaperFlag struct {
	set      bool
	explicit bool
	verb     string
}

func (w *wallpaperFlag) String() string {
	if w == nil || !w.set {
		return "false"
	}
	return w.verb
}

func (w *wallpaperFlag) IsBoolFlag() bool { return true }

func (w *wallpaperFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		w.set = false
		w.explicit = false
		w.verb = ""
		return nil
	}
	w.set = true
	if value == "" || value == "true" {
		w.explicit = false
		w.verb = "open"
		return nil
	}
	w.explicit = true
	w.verb = value
	return nil
}

// registerWallpaperFlags adds the one-shot picker and change verbs. It never
// starts a bar.
func registerWallpaperFlags(fs *flag.FlagSet) *wallpaperFlag {
	wall := &wallpaperFlag{}
	fs.Var(wall, "wall", "ask a running bar to open or change the wallpaper: open, next, prev, random or set <index>")
	return wall
}

// wallpaperCommandFromArgs resolves the flag value plus the words Go's flag
// package leaves as bare arguments. `--wall next` and `--wall=next` agree.
func wallpaperCommandFromArgs(wall *wallpaperFlag, args []string) (verb, arg string, err error) {
	verb = "open"
	explicit := false
	if wall != nil && wall.set {
		verb = wall.verb
		explicit = wall.explicit
	}
	if len(args) > 0 {
		if wallpaperVerbs[args[0]] {
			if explicit && wall.verb != args[0] {
				return "", "", fmt.Errorf("conflicting wallpaper commands %q and %q", wall.verb, args[0])
			}
			verb = args[0]
			explicit = true
			args = args[1:]
		} else if !explicit {
			return "", "", fmt.Errorf("unknown wallpaper command %q (want open, next, prev, random or set)", args[0])
		}
	}
	switch verb {
	case "open", "next", "prev", "random":
		if len(args) > 0 {
			return "", "", fmt.Errorf("unexpected argument %q after %s", args[0], verb)
		}
		return verb, "", nil
	case "set":
		if len(args) != 1 {
			return "", "", errors.New("set needs one index")
		}
		index, err := strconv.Atoi(args[0])
		if err != nil || index < 0 {
			return "", "", fmt.Errorf("set needs a non-negative index, got %q", args[0])
		}
		return "set", strconv.Itoa(index), nil
	default:
		return "", "", fmt.Errorf("unknown wallpaper command %q (want open, next, prev, random or set)", verb)
	}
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

// wallpaperIPCCommand builds the line for one request. A bare `wallpaper` stays
// the open form so an older bar keeps answering it.
func wallpaperIPCCommand(verb, arg string) string {
	if verb == "" || verb == "open" {
		return ipcWallpaperVerb
	}
	if arg != "" {
		return ipcWallpaperVerb + " " + verb + " " + arg
	}
	return ipcWallpaperVerb + " " + verb
}

// sendIPCCommand writes one line to the running bar and returns its
// acknowledgement line. The protocol is one line in, one line out.
func sendIPCCommand(path, line string, timeout time.Duration) (string, error) {
	conn, err := net.DialTimeout("unix", path, ipcClientTimeout)
	if err != nil {
		return "", ipcDialMessage(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))

	if _, err := io.WriteString(conn, line+"\n"); err != nil {
		return "", err
	}
	replyLine, err := bufio.NewReader(io.LimitReader(conn, maxIPCReplyBytes+1)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("no answer from the bar")
	}
	reply := strings.TrimSpace(replyLine)
	if len(reply) > maxIPCReplyBytes {
		return "", errors.New("reply over the size cap")
	}
	if reply == "" {
		return "", errors.New("no answer from the bar")
	}
	if strings.HasPrefix(reply, "ok ") {
		return reply, nil
	}
	if strings.HasPrefix(reply, "error ") {
		return "", errors.New(strings.TrimPrefix(reply, "error "))
	}
	return "", fmt.Errorf("unexpected reply %q", reply)
}

// sendWallpaperCommand asks the running bar for one wallpaper action and
// returns its acknowledgement line.
func sendWallpaperCommand(path, verb, arg string) (string, error) {
	timeout := ipcReplyTimeout
	if verb != "" && verb != "open" {
		timeout = ipcChangeTimeout
	}
	return sendIPCCommand(path, wallpaperIPCCommand(verb, arg), timeout)
}

// menuIPCCommand builds the line for one card open. The bar resolves the name
// against the same catalogue the CLI lists.
func menuIPCCommand(name string) string {
	return ipcMenuVerb + " " + name
}

// barIPCCommand builds the line for one visibility action. The bar answers with
// the resulting state, so toggle is sent explicitly too.
func barIPCCommand(action string) string {
	if action == "" {
		action = "toggle"
	}
	return ipcBarVerb + " " + action
}

// notifyIPCCommand builds the line for one notification command. A bare dnd
// asks for the current state, which is what `--notify dnd` prints.
func notifyIPCCommand(command, arg string) string {
	if arg != "" {
		return ipcNotifyVerb + " " + command + " " + arg
	}
	return ipcNotifyVerb + " " + command
}

// runNotifyCommand is the CLI branch for the notification commands. A bare
// `dnd` prints only on|off; every other command prints the bar's ack line.
func runNotifyCommand(path, command, arg string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, notifyIPCCommand(command, arg), ipcReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "obar: notify: %v\n", err)
		return 1
	}
	if command == "dnd" && arg == "" {
		fmt.Fprintln(stdout, strings.TrimPrefix(ack, "ok "))
		return 0
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

// runMenuCommand is the CLI branch for `--menu <name>`: the ack goes to
// stdout, failures to stderr, and the return value is the process exit code.
func runMenuCommand(path, name string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, menuIPCCommand(name), ipcReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "obar: menu: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

// runBarCommand is the CLI branch for `--bar show|hide|toggle`.
func runBarCommand(path, action string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, barIPCCommand(action), ipcReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "obar: bar: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

// runWallpaperCommand is the CLI branch: the ack goes to stdout, failures to
// stderr, and the return value is the process exit code.
func runWallpaperCommand(path, verb, arg string, stdout, stderr io.Writer) int {
	ack, err := sendWallpaperCommand(path, verb, arg)
	if err != nil {
		fmt.Fprintf(stderr, "obar: wallpaper: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runOSDCommand(path string, percent int, stdout, stderr io.Writer) int {
	line := ipcOSDVerb + " " + ipcOSDBrightness + " " + strconv.Itoa(percent)
	ack, err := sendIPCCommand(path, line, ipcReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "obar: osd: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}
