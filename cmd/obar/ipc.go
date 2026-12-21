package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/ipc"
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
	ipcReplyTimeout  = ipc.DefaultReplyTimeout
	ipcChangeTimeout = ipc.ChangeReplyTimeout

	// maxIPCLineBytes bounds one request line before parsing, so a client
	// cannot make the bar allocate an arbitrarily large string.
	maxIPCLineBytes = ipc.MaxLineBytes
	// maxIPCReplyBytes bounds one reply line, so a misbehaving or compromised
	// bar cannot make the CLI allocate without limit.
	maxIPCReplyBytes = ipc.MaxReplyBytes
)

var wallpaperVerbs = map[string]bool{
	"open":   true,
	"next":   true,
	"prev":   true,
	"random": true,
	"set":    true,
}

// ipcSocketPath resolves the runtime socket. The caller passes the environment
// so tests never depend on the session that runs them.
func ipcSocketPath(runtimeDir, waylandDisplay string) (string, error) {
	return ipc.SocketPath(runtimeDir, "obar", waylandDisplay)
}

// appCommandSocketPath resolves one shell's runtime socket from the session.
func appCommandSocketPath(app string) (string, error) {
	return ipc.SocketPath(os.Getenv("XDG_RUNTIME_DIR"), app, os.Getenv("WAYLAND_DISPLAY"))
}

// wallpaperCommandPath is the CLI's view of the same path the bar listens on.
func wallpaperCommandPath() (string, error) {
	return ipcSocketPath(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY"))
}

// opillCommandSocketPath is the shared-command fallback socket.
func opillCommandSocketPath() (string, error) {
	return appCommandSocketPath("opill")
}

// companionSocketPath maps the obar socket path to the same display's socket
// for another shell. Explicit test paths keep the same obar-/opill- convention.
func companionSocketPath(primaryPath, app string) string {
	base := filepath.Base(primaryPath)
	if !strings.HasPrefix(base, "obar-") {
		return ""
	}
	return filepath.Join(filepath.Dir(primaryPath), app+"-"+strings.TrimPrefix(base, "obar-"))
}

// commandSocketPath is the shared socket for every CLI command: the wallpaper
// picker, `--menu` and `--bar` all talk to the one running bar.
func commandSocketPath() (string, error) {
	return wallpaperCommandPath()
}

// listenIPC takes the display's socket for this bar. The shared listener
// handles the display-scoped probe, stale-socket cleanup and bounded
// connections; this wrapper bridges each parsed line onto the event loop.
func listenIPC(path, display string) (<-chan ipcRequest, func(), error) {
	requests := make(chan ipcRequest, 8)
	closeFn := func() {}

	handler := func(line string) string {
		request, problem := parseIPCRequest(line)
		if problem != "" {
			return problem
		}
		select {
		case requests <- request:
		default:
			return "error busy"
		}
		timeout := ipcReplyTimeout
		if request.kind == ipcKindWallpaper && request.verb != "open" {
			timeout = ipcChangeTimeout
		}
		select {
		case reply := <-request.reply:
			return reply
		case <-time.After(timeout):
			return "error timeout"
		}
	}

	server, err := ipc.Listen(path, handler, func(format string, args ...any) {
		log.Printf("obar: "+format, args...)
	})
	if err != nil {
		return nil, closeFn, err
	}
	if server == nil {
		return nil, closeFn, nil
	}
	return requests, server.Close, nil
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

// formatIPCError reports the two expected dial failures as the owner's
// one-line messages instead of raw shared transport text.
func formatIPCError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ipc.ErrNotRunning) {
		if strings.Contains(err.Error(), "connection refused") {
			return errors.New("connection refused")
		}
		return errors.New("not running")
	}
	return err
}

// ipcAck restores the wire reply line the CLI prints from the shared client's
// detail-only return value.
func ipcAck(detail string) string {
	if detail == "" {
		return "ok"
	}
	return "ok " + detail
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
	detail, err := ipc.Send(path, line, timeout)
	if err != nil {
		return "", formatIPCError(err)
	}
	return ipcAck(detail), nil
}

// sendIPCCommandWithFallback retries on the companion shell's socket only when
// no server owned the primary socket, so a sent command is never replayed.
func sendIPCCommandWithFallback(primaryPath, fallbackPath, line string, timeout time.Duration) (string, error) {
	detail, usedFallback, err := ipc.SendWithFallback(primaryPath, fallbackPath, line, timeout)
	if err != nil {
		if usedFallback && errors.Is(err, ipc.ErrNotRunning) {
			return "", errors.New("neither obar nor opill is running")
		}
		return "", formatIPCError(err)
	}
	return ipcAck(detail), nil
}

// sendWallpaperCommandWithFallback sends one wallpaper action. The picker-open
// command is obar-only, while next/prev/random/set share the companion fallback.
func sendWallpaperCommandWithFallback(primaryPath, fallbackPath, verb, arg string) (string, error) {
	timeout := ipcReplyTimeout
	open := verb == "" || verb == "open"
	if !open {
		timeout = ipcChangeTimeout
	}
	line := wallpaperIPCCommand(verb, arg)
	if open {
		return sendIPCCommand(primaryPath, line, timeout)
	}
	return sendIPCCommandWithFallback(primaryPath, fallbackPath, line, timeout)
}

// sendWallpaperCommand asks the running bar for one wallpaper action and
// returns its acknowledgement line.
func sendWallpaperCommand(path, verb, arg string) (string, error) {
	return sendWallpaperCommandWithFallback(path, companionSocketPath(path, "opill"), verb, arg)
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
	return runWallpaperCommandWithFallback(path, companionSocketPath(path, "opill"), verb, arg, stdout, stderr)
}

// runWallpaperCommandWithFallback lets the entry point pass the opill socket
// resolved from the session environment while tests keep explicit paths.
func runWallpaperCommandWithFallback(primaryPath, fallbackPath, verb, arg string, stdout, stderr io.Writer) int {
	ack, err := sendWallpaperCommandWithFallback(primaryPath, fallbackPath, verb, arg)
	if err != nil {
		fmt.Fprintf(stderr, "obar: wallpaper: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runOSDCommand(path string, percent int, stdout, stderr io.Writer) int {
	return runOSDCommandWithFallback(path, companionSocketPath(path, "opill"), percent, stdout, stderr)
}

func runOSDCommandWithFallback(primaryPath, fallbackPath string, percent int, stdout, stderr io.Writer) int {
	line := ipcOSDVerb + " " + ipcOSDBrightness + " " + strconv.Itoa(percent)
	ack, err := sendIPCCommandWithFallback(primaryPath, fallbackPath, line, ipcReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "obar: osd: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}
