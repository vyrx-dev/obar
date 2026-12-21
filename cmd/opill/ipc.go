package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/ipc"
	"github.com/vyrx-dev/obar/internal/timer"
)

const (
	ipcKindPill      = "pill"
	ipcKindMedia     = "media"
	ipcKindWallpaper = "wallpaper"
	ipcKindOSD       = "osd"
	ipcKindRecording = "recording"
	ipcKindTimer     = "timer"

	ipcPillVerb      = "pill"
	ipcMediaVerb     = "media"
	ipcWallpaperVerb = "wallpaper"
	ipcOSDVerb       = "osd"
	ipcOSDBrightness = "brightness"
	ipcRecordingVerb = "recording"
	ipcTimerVerb     = "timer"

	// ipcMediaTimeout leaves headroom over mpris's 2 s D-Bus call timeout.
	ipcMediaTimeout = 3 * time.Second
)

var errNeitherRunning = errors.New("neither opill nor obar is running")

// ipcRequest is one parsed command line. The main loop answers through reply,
// which is buffered because the client may have timed out already. deadline and
// ctx are captured at IPC ingress so queued work can be rejected once expired.
type ipcRequest struct {
	kind       string
	verb       string
	arg        string
	percent    int
	generation uint64
	seekOpID   uint64
	issuedAt   time.Time
	reply      chan string
	deadline   time.Time
	ctx        context.Context
}

// parseIPCRequest validates one protocol line and turns it into a request.
// Invalid lines are answered immediately without waking the main loop.
func parseIPCRequest(line string) (ipcRequest, string) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ipcRequest{}, "error empty command"
	}
	switch fields[0] {
	case ipcPillVerb:
		if len(fields) > 2 {
			return ipcRequest{}, "error too many arguments"
		}
		action := "toggle"
		if len(fields) == 2 {
			action = strings.ToLower(fields[1])
		}
		if action == "wallpaper" {
			return ipcRequest{kind: ipcKindWallpaper, verb: "open", reply: make(chan string, 1)}, ""
		}
		if validPillCommand(action) {
			return ipcRequest{kind: ipcKindPill, verb: action, reply: make(chan string, 1)}, ""
		}
		return ipcRequest{}, fmt.Sprintf("error unknown pill command %q (want %s)", fields[1], pillCommandHelp)
	case ipcMediaVerb:
		if len(fields) < 2 {
			return ipcRequest{}, "error media needs play-pause, next, prev or seek"
		}
		if strings.EqualFold(fields[1], "seek") {
			if len(fields) < 3 {
				return ipcRequest{}, "error media seek needs an argument"
			}
			if len(fields) > 3 {
				return ipcRequest{}, "error too many arguments"
			}
			operand := strings.TrimSpace(fields[2])
			if _, err := parseMediaSeek(operand); err != nil {
				return ipcRequest{}, "error " + err.Error()
			}
			return ipcRequest{kind: ipcKindMedia, verb: "seek", arg: operand, reply: make(chan string, 1)}, ""
		}
		if len(fields) > 2 {
			return ipcRequest{}, "error too many arguments"
		}
		verb, ok := canonicalMediaVerb(fields[1])
		if !ok {
			return ipcRequest{}, fmt.Sprintf("error unknown media command %q (want play-pause, next, prev or seek)", fields[1])
		}
		return ipcRequest{kind: ipcKindMedia, verb: verb, reply: make(chan string, 1)}, ""
	case ipcWallpaperVerb:
		if len(fields) > 3 {
			return ipcRequest{}, "error too many arguments"
		}
		verb := "open"
		if len(fields) >= 2 {
			verb = strings.ToLower(fields[1])
		}
		request := ipcRequest{kind: ipcKindWallpaper, verb: verb, reply: make(chan string, 1)}
		switch verb {
		case "open", "next", "prev", "random":
			if len(fields) == 3 {
				return ipcRequest{}, fmt.Sprintf("error %s takes no argument", verb)
			}
		case "set":
			if len(fields) < 3 {
				return ipcRequest{}, "error set needs an index"
			}
			index, err := strconv.Atoi(fields[2])
			if err != nil || index < 0 {
				return ipcRequest{}, fmt.Sprintf("error set needs a non-negative index, got %q", fields[2])
			}
			request.arg = strconv.Itoa(index)
		default:
			return ipcRequest{}, fmt.Sprintf("error unknown wallpaper command %q (want open, next, prev, random or set <index>)", fields[1])
		}
		return request, ""
	case ipcOSDVerb:
		percent, err := osdCommandFromArgs(fields[1:])
		if err != nil {
			return ipcRequest{}, "error " + err.Error()
		}
		return ipcRequest{kind: ipcKindOSD, percent: percent, reply: make(chan string, 1)}, ""
	case ipcRecordingVerb:
		if len(fields) < 2 {
			return ipcRequest{}, "error recording needs stop"
		}
		if len(fields) > 2 {
			return ipcRequest{}, "error too many arguments"
		}
		verb := strings.ToLower(fields[1])
		if verb != "stop" {
			return ipcRequest{}, fmt.Sprintf("error unknown recording command %q (want stop)", fields[1])
		}
		return ipcRequest{kind: ipcKindRecording, verb: "stop", reply: make(chan string, 1)}, ""
	case ipcTimerVerb:
		if len(fields) < 2 {
			return ipcRequest{}, "error timer needs open, start <duration>, pause, resume or cancel"
		}
		verb := strings.ToLower(fields[1])
		request := ipcRequest{kind: ipcKindTimer, verb: verb, reply: make(chan string, 1)}
		switch verb {
		case "open", "pause", "resume", "cancel":
			if len(fields) > 2 {
				return ipcRequest{}, fmt.Sprintf("error %s takes no argument", verb)
			}
		case "start":
			if len(fields) < 3 {
				return ipcRequest{}, "error start needs a duration"
			}
			if len(fields) > 3 {
				return ipcRequest{}, "error too many arguments"
			}
			duration := strings.TrimSpace(fields[2])
			if _, err := timer.ParseDuration(duration); err != nil {
				return ipcRequest{}, "error " + err.Error()
			}
			request.arg = duration
		default:
			return ipcRequest{}, fmt.Sprintf("error unknown timer command %q (want open, start <duration>, pause, resume or cancel)", fields[1])
		}
		return request, ""
	default:
		return ipcRequest{}, fmt.Sprintf("error unknown command %q", line)
	}
}

func ipcRequestTimeout(request ipcRequest) time.Duration {
	switch request.kind {
	case ipcKindWallpaper:
		if request.verb == "open" {
			return ipc.DefaultReplyTimeout
		}
		return ipc.ChangeReplyTimeout
	case ipcKindMedia:
		return ipcMediaTimeout
	default:
		return ipc.DefaultReplyTimeout
	}
}

// handleIPCRequest is the ipc.Server handler: it parses the line, posts the
// request to the main loop and waits for the bounded one-line reply.
func handleIPCRequest(line string, requests chan<- ipcRequest) string {
	request, problem := parseIPCRequest(line)
	if problem != "" {
		return problem
	}
	timeout := ipcRequestTimeout(request)
	now := time.Now()
	request.issuedAt = now
	request.deadline = now.Add(timeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	request.ctx = ctx
	select {
	case requests <- request:
	default:
		return "error busy"
	}
	select {
	case reply := <-request.reply:
		return reply
	case <-ctx.Done():
		return "error timeout"
	}
}

// ipcRequestExpired reports whether an ingress request's deadline or cancel
// context elapsed before it could be executed.
func ipcRequestExpired(request ipcRequest, now time.Time) bool {
	if request.ctx != nil && request.ctx.Err() != nil {
		return true
	}
	return !request.deadline.IsZero() && !now.Before(request.deadline)
}

func ipcListenerHandler(requests chan<- ipcRequest) ipc.Handler {
	return func(line string) string {
		return handleIPCRequest(line, requests)
	}
}

// recordingStopTarget is one displayed recorder instance captured by a compact
// recording dot press so stop stays pinned to that exact process identity.
type recordingStopTarget struct {
	pid        int
	startTicks uint64
}

// requestRecordingStop guards the recording stop action: it checks single-flight
// state first, revalidates live recorder presence via isRecording (never trusting
// a stale 2 s snapshot before invoking a toggle-style OBAR_RECORD_CMD), and runs
// stop off the caller's goroutine.
func requestRecordingStop(ctx context.Context, isRecording func() (bool, error), inFlight *atomic.Bool, wg *sync.WaitGroup, stop func(context.Context) error, logFailure func(error)) string {
	if !inFlight.CompareAndSwap(false, true) {
		return "error busy"
	}
	active, err := false, error(nil)
	if isRecording != nil {
		active, err = isRecording()
	}
	if err != nil {
		inFlight.Store(false)
		return "error " + err.Error()
	}
	if !active {
		inFlight.Store(false)
		return "ok not recording"
	}
	if wg != nil {
		wg.Add(1)
	}
	go func() {
		if wg != nil {
			defer wg.Done()
		}
		defer inFlight.Store(false)
		if err := stop(ctx); err != nil && (ctx == nil || ctx.Err() == nil) {
			if logFailure != nil {
				logFailure(err)
			}
		}
	}()
	return "ok stopping"
}

func pillIPCCommand(action string) string {
	if action == "" {
		action = "toggle"
	}
	return ipcPillVerb + " " + action
}

func mediaIPCCommand(verb, arg string) string {
	if verb == "seek" {
		return ipcMediaVerb + " " + verb + " " + arg
	}
	return ipcMediaVerb + " " + verb
}

func wallpaperIPCCommand(verb, arg string) string {
	if verb == "" || verb == "open" {
		return ipcWallpaperVerb
	}
	if arg != "" {
		return ipcWallpaperVerb + " " + verb + " " + arg
	}
	return ipcWallpaperVerb + " " + verb
}

func osdIPCCommand(percent int) string {
	return ipcOSDVerb + " " + ipcOSDBrightness + " " + strconv.Itoa(percent)
}

func recordingIPCCommand(verb string) string {
	if verb == "" {
		verb = "stop"
	}
	return ipcRecordingVerb + " " + verb
}

func timerIPCCommand(verb, arg string) string {
	if verb == "" {
		verb = "open"
	}
	if verb == "start" && arg != "" {
		return ipcTimerVerb + " start " + arg
	}
	return ipcTimerVerb + " " + verb
}

// commandSocketPaths resolves the opill socket and the sibling obar fallback
// socket for the current runtime directory and display.
func commandSocketPaths() (opillPath, obarPath string, err error) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	display := os.Getenv("WAYLAND_DISPLAY")
	opillPath, err = ipc.SocketPath(runtimeDir, "opill", display)
	if err != nil {
		return "", "", err
	}
	obarPath, err = ipc.SocketPath(runtimeDir, "obar", display)
	if err != nil {
		return "", "", err
	}
	return opillPath, obarPath, nil
}

func ipcCommandAck(detail string) string {
	if detail == "" {
		return "ok"
	}
	return "ok " + detail
}

func sendIPCCommand(path, line string, timeout time.Duration) (string, error) {
	detail, err := ipc.Send(path, line, timeout)
	if err != nil {
		if errors.Is(err, ipc.ErrNotRunning) {
			return "", errors.New("not running")
		}
		return "", err
	}
	return ipcCommandAck(detail), nil
}

func sendIPCCommandWithFallback(primaryPath, fallbackPath, line string, timeout time.Duration) (string, error) {
	detail, _, err := ipc.SendWithFallback(primaryPath, fallbackPath, line, timeout)
	if err != nil {
		if errors.Is(err, ipc.ErrNotRunning) {
			return "", errNeitherRunning
		}
		return "", err
	}
	return ipcCommandAck(detail), nil
}

func runPillCommand(path, action string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, pillIPCCommand(action), ipc.DefaultReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "opill: pill: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runMediaIPCCommand(path, verb, arg string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, mediaIPCCommand(verb, arg), ipcMediaTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "opill: media: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func wallpaperReplyTimeout(verb string) time.Duration {
	if verb == "" || verb == "open" {
		return ipc.DefaultReplyTimeout
	}
	return ipc.ChangeReplyTimeout
}

func runWallpaperCommand(primaryPath, fallbackPath, verb, arg string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommandWithFallback(primaryPath, fallbackPath, wallpaperIPCCommand(verb, arg), wallpaperReplyTimeout(verb))
	if err != nil {
		fmt.Fprintf(stderr, "opill: wallpaper: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runOSDCommand(primaryPath, fallbackPath string, percent int, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommandWithFallback(primaryPath, fallbackPath, osdIPCCommand(percent), ipc.DefaultReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "opill: osd: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runRecordingCommand(path, verb string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, recordingIPCCommand(verb), ipc.DefaultReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "opill: recording: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runTimerCommand(path, verb, arg string, stdout, stderr io.Writer) int {
	ack, err := sendIPCCommand(path, timerIPCCommand(verb, arg), ipc.DefaultReplyTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "opill: timer: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, ack)
	return 0
}

func runPillCLI(action string, stdout, stderr io.Writer) int {
	primary, _, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: pill: %v\n", err)
		return 1
	}
	return runPillCommand(primary, action, stdout, stderr)
}

func runMediaCLI(verb, arg string, stdout, stderr io.Writer) int {
	primary, _, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: media: %v\n", err)
		return 1
	}
	return runMediaIPCCommand(primary, verb, arg, stdout, stderr)
}

func runWallpaperCLI(verb, arg string, stdout, stderr io.Writer) int {
	primary, fallback, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: wallpaper: %v\n", err)
		return 1
	}
	return runWallpaperCommand(primary, fallback, verb, arg, stdout, stderr)
}

func runOSDCLI(percent int, stdout, stderr io.Writer) int {
	primary, fallback, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: osd: %v\n", err)
		return 1
	}
	return runOSDCommand(primary, fallback, percent, stdout, stderr)
}

func runRecordingCLI(verb string, stdout, stderr io.Writer) int {
	primary, _, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: recording: %v\n", err)
		return 1
	}
	return runRecordingCommand(primary, verb, stdout, stderr)
}

func runTimerCLI(verb, arg string, stdout, stderr io.Writer) int {
	primary, _, err := commandSocketPaths()
	if err != nil {
		fmt.Fprintf(stderr, "opill: timer: %v\n", err)
		return 1
	}
	return runTimerCommand(primary, verb, arg, stdout, stderr)
}
