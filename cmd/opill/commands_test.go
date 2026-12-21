package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/ipc"
	"github.com/vyrx-dev/obar/internal/shellswitch"
	"github.com/vyrx-dev/obar/internal/system"
	"github.com/vyrx-dev/obar/internal/testutil"
)

func TestPillCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		action string
		err    string
	}{
		{args: []string{"--pill"}, action: "toggle"},
		{args: []string{"-pill"}, action: "toggle"},
		{args: []string{"--pill=toggle"}, action: "toggle"},
		{args: []string{"--pill", "expand"}, action: "expand"},
		{args: []string{"--pill=expand"}, action: "expand"},
		{args: []string{"--pill", "collapse"}, action: "collapse"},
		{args: []string{"--pill", "clock"}, action: "clock"},
		{args: []string{"--pill=media"}, action: "media"},
		{args: []string{"--pill", "player"}, action: "player"},
		{args: []string{"--pill=clock", "media"}, err: "conflicting pill commands"},
		{args: []string{"--pill=bogus"}, err: "unknown pill command"},
		{args: []string{"--pill", "bogus"}, err: "unknown pill command"},
		{args: []string{"--pill", "toggle", "extra"}, err: "unexpected argument"},
		{args: []string{"--pill=expand", "collapse"}, err: "conflicting pill commands"},
	} {
		fs := flag.NewFlagSet("opill", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		pill := registerPillFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		action, err := pillCommandFromArgs(pill, fs.Args())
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
		if action != tc.action {
			t.Errorf("%v = %q, want %q", tc.args, action, tc.action)
		}
	}
}

func TestWallpaperCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		verb string
		arg  string
		err  string
	}{
		{args: []string{"--wall", "next"}, verb: "next"},
		{args: []string{"--wall=prev"}, verb: "prev"},
		{args: []string{"--wall", "random"}, verb: "random"},
		{args: []string{"--wall", "set", "3"}, verb: "set", arg: "3"},
		{args: []string{"--wall=set", "2"}, verb: "set", arg: "2"},
		{args: []string{"--wall=set3"}, err: "unknown wallpaper command"},
		{args: []string{"--wall"}, verb: "open"},
		{args: []string{"--wall", "open"}, verb: "open"},
		{args: []string{"--wall=open"}, verb: "open"},
		{args: []string{"--wall", "set", "-1"}, err: "set needs a non-negative index"},
		{args: []string{"--wall", "set", "x"}, err: "set needs a non-negative index"},
		{args: []string{"--wall", "set"}, err: "set needs one index"},
		{args: []string{"--wall", "next", "x"}, err: "unexpected argument"},
		{args: []string{"--wall=next", "prev"}, err: "conflicting wallpaper commands"},
	} {
		fs := flag.NewFlagSet("opill", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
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

func TestMediaRecordingAndOSDCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		command string
		args    []string
		verb    string
		err     string
	}{
		{command: "play-pause", verb: "play-pause"},
		{command: "playpause", verb: "play-pause"},
		{command: "next", verb: "next"},
		{command: "prev", verb: "prev"},
		{command: "", err: "media needs"},
		{command: "bogus", err: "unknown media command"},
		{command: "next", args: []string{"extra"}, err: "unexpected argument"},
	} {
		verb, _, err := mediaCommandFromArgs(tc.command, tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("media %q %v error = %v, want %q", tc.command, tc.args, err, tc.err)
			}
			continue
		}
		if err != nil || verb != tc.verb {
			t.Errorf("media %q %v = %q, %v; want %q", tc.command, tc.args, verb, err, tc.verb)
		}
	}

	for _, tc := range []struct {
		command string
		args    []string
		verb    string
		err     string
	}{
		{command: "stop", verb: "stop"},
		{command: "STOP", verb: "stop"},
		{command: "", err: "recording needs"},
		{command: "bogus", err: "unknown recording command"},
		{command: "stop", args: []string{"extra"}, err: "unexpected argument"},
	} {
		verb, err := recordingCommandFromArgs(tc.command, tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("recording %q %v error = %v, want %q", tc.command, tc.args, err, tc.err)
			}
			continue
		}
		if err != nil || verb != tc.verb {
			t.Errorf("recording %q %v = %q, %v; want %q", tc.command, tc.args, verb, err, tc.verb)
		}
	}

	for _, tc := range []struct {
		args    []string
		percent int
		err     string
	}{
		{args: []string{"brightness", "0"}, percent: 0},
		{args: []string{"brightness", "75"}, percent: 75},
		{args: []string{"brightness", "007"}, percent: 7},
		{args: []string{"brightness", "100"}, percent: 100},
		{args: []string{}, err: "osd needs a command"},
		{args: []string{"bogus", "75"}, err: "unknown osd command"},
		{args: []string{"brightness"}, err: "needs a percentage"},
		{args: []string{"brightness", "101"}, err: "0 to 100"},
		{args: []string{"brightness", "-1"}, err: "0 to 100"},
		{args: []string{"brightness", "75", "extra"}, err: "unexpected argument"},
	} {
		percent, err := osdCommandFromArgs(tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("osd %v error = %v, want %q", tc.args, err, tc.err)
			}
			continue
		}
		if err != nil || percent != tc.percent {
			t.Errorf("osd %v = %d, %v; want %d", tc.args, percent, err, tc.percent)
		}
	}
}

func TestCLIFlagParsingForms(t *testing.T) {
	parse := func(args ...string) (*flag.FlagSet, *pillFlag, *wallpaperFlag, *string, *string, *string, *shellswitch.Flag) {
		t.Helper()
		fs := flag.NewFlagSet("opill", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		pill := registerPillFlags(fs)
		media := fs.String("media", "", "")
		wall := registerWallpaperFlags(fs)
		osd := fs.String("osd", "", "")
		recording := fs.String("recording", "", "")
		var sw shellswitch.Flag
		fs.Var(&sw, "switch", "")
		fs.String("config", "", "")
		fs.String("opacity", "", "")
		fs.String("output", "", "")
		fs.Duration("bench-morph", 0, "")
		fs.Int("bench-hz", 60, "")
		if err := fs.Parse(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return fs, pill, wall, media, osd, recording, &sw
	}

	for _, tc := range []struct {
		args []string
		verb string
	}{
		{args: []string{"--media", "next"}, verb: "next"},
		{args: []string{"--media=playpause"}, verb: "play-pause"},
	} {
		fs, _, _, media, _, _, _ := parse(tc.args...)
		verb, _, err := mediaCommandFromArgs(*media, fs.Args())
		if err != nil || verb != tc.verb {
			t.Errorf("%v media = %q, %v; want %q", tc.args, verb, err, tc.verb)
		}
	}
	for _, tc := range []struct {
		args []string
		verb string
	}{
		{args: []string{"--recording", "stop"}, verb: "stop"},
		{args: []string{"--recording=stop"}, verb: "stop"},
	} {
		fs, _, _, _, _, recording, _ := parse(tc.args...)
		verb, err := recordingCommandFromArgs(*recording, fs.Args())
		if err != nil || verb != tc.verb {
			t.Errorf("%v recording = %q, %v; want %q", tc.args, verb, err, tc.verb)
		}
	}
	for _, tc := range []struct {
		args    []string
		percent int
	}{
		{args: []string{"--osd", "brightness", "50"}, percent: 50},
		{args: []string{"--osd=brightness", "50"}, percent: 50},
	} {
		fs, _, _, _, osd, _, _ := parse(tc.args...)
		percent, err := osdCommandFromArgs(append([]string{*osd}, fs.Args()...))
		if err != nil || percent != tc.percent {
			t.Errorf("%v osd = %d, %v; want %d", tc.args, percent, err, tc.percent)
		}
	}
	for _, tc := range []struct {
		args   []string
		target string
	}{
		{args: []string{"--switch"}, target: "toggle"},
		{args: []string{"--switch", "obar"}, target: "obar"},
		{args: []string{"--switch=opill"}, target: "opill"},
	} {
		fs, _, _, _, _, _, sw := parse(tc.args...)
		target, err := sw.ResolveTarget(fs.Args())
		if err != nil || target != tc.target {
			t.Errorf("%v switch = %q, %v; want %q", tc.args, target, err, tc.target)
		}
	}
	// Daemon flags remain freely combinable with each other.
	parse("--config", "c.toml", "--opacity", "dim", "--output", "eDP-1", "--bench-morph", "1s", "--bench-hz", "120")
}

func TestCommandConflict(t *testing.T) {
	for _, tc := range []struct {
		pill, media, wall, osd, recording, timerCmd, switchCmd bool
		config, opacity, output, benchMorph, benchHz           bool
		want                                                   string
	}{
		{want: ""},
		{pill: true, want: ""},
		{pill: true, media: true, want: "cannot combine --pill and --media"},
		{pill: true, wall: true, want: "cannot combine --pill and --wall"},
		{media: true, osd: true, want: "cannot combine --media and --osd"},
		{wall: true, recording: true, want: "cannot combine --wall and --recording"},
		{recording: true, switchCmd: true, want: "cannot combine --recording and --switch"},
		{pill: true, timerCmd: true, want: "cannot combine --pill and --timer"},
		{timerCmd: true, media: true, want: "cannot combine --media and --timer"},
		{timerCmd: true, config: true, want: "cannot combine --timer and --config"},
		{osd: true, switchCmd: true, want: "cannot combine --osd and --switch"},
		{pill: true, config: true, want: "cannot combine --pill and --config"},
		{media: true, opacity: true, want: "cannot combine --media and --opacity"},
		{wall: true, output: true, want: "cannot combine --wall and --output"},
		{osd: true, benchMorph: true, want: "cannot combine --osd and --bench-morph"},
		{recording: true, benchHz: true, want: "cannot combine --recording and --bench-hz"},
		{switchCmd: true, config: true, want: "cannot combine --switch and --config"},
		{config: true, opacity: true, output: true, benchMorph: true, benchHz: true, want: ""},
	} {
		got := commandConflict(
			tc.pill, tc.media, tc.wall, tc.osd, tc.recording, tc.timerCmd, tc.switchCmd,
			tc.config, tc.opacity, tc.output, tc.benchMorph, tc.benchHz,
		)
		if got != tc.want {
			t.Errorf("commandConflict(%+v) = %q, want %q", tc, got, tc.want)
		}
	}
}

func TestParseMediaSeekGrammarAndCommandAliases(t *testing.T) {
	for _, valid := range []struct {
		arg     string
		kind    mediaSeekKind
		seconds time.Duration
		percent int
	}{
		{arg: "+10", kind: mediaSeekSeconds, seconds: 10 * time.Second},
		{arg: "-10", kind: mediaSeekSeconds, seconds: -10 * time.Second},
		{arg: "+0", kind: mediaSeekSeconds, seconds: 0},
		{arg: "-0", kind: mediaSeekSeconds, seconds: 0},
		{arg: "+010", kind: mediaSeekSeconds, seconds: 10 * time.Second},
		{arg: "0%", kind: mediaSeekPercent, percent: 0},
		{arg: "50%", kind: mediaSeekPercent, percent: 50},
		{arg: "100%", kind: mediaSeekPercent, percent: 100},
		{arg: "050%", kind: mediaSeekPercent, percent: 50},
	} {
		spec, err := parseMediaSeek(valid.arg)
		if err != nil {
			t.Errorf("parseMediaSeek(%q) error = %v", valid.arg, err)
			continue
		}
		if spec.kind != valid.kind || spec.seconds != valid.seconds || spec.percent != valid.percent {
			t.Errorf("parseMediaSeek(%q) = %+v, want %+v", valid.arg, spec, valid)
		}
	}
	for _, invalid := range []string{
		"", " ", "+", "-", "%", "10", "0", "1.5", "+1.5", "-1.5",
		"50", "50.5%", "-10%", "+10%", "10%%", "101%", "256%",
		"9223372037", "+9223372037", "-9223372037",
		"+999999999999999999999999", "--10", "+-10", "abc",
	} {
		if _, err := parseMediaSeek(invalid); err == nil {
			t.Errorf("parseMediaSeek(%q) accepted malformed input", invalid)
		}
	}

	for _, tc := range []struct {
		command string
		args    []string
		verb    string
		arg     string
		err     string
	}{
		{command: "seek", args: []string{"+10"}, verb: "seek", arg: "+10"},
		{command: "seek", args: []string{"-10"}, verb: "seek", arg: "-10"},
		{command: "seek", args: []string{"50%"}, verb: "seek", arg: "50%"},
		{command: "seek 100%", verb: "seek", arg: "100%"},
		{command: "play-pause", verb: "play-pause"},
		{command: "playpause", verb: "play-pause"},
		{command: "seek", args: []string{"10"}, err: "invalid seek"},
		{command: "seek", err: "media seek needs an argument"},
		{command: "seek", args: []string{"+10", "extra"}, err: "unexpected argument"},
		{command: "next", args: []string{"extra"}, err: "unexpected argument"},
	} {
		verb, arg, err := mediaCommandFromArgs(tc.command, tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("mediaCommandFromArgs(%q,%v) error = %v, want %q", tc.command, tc.args, err, tc.err)
			}
			continue
		}
		if err != nil || verb != tc.verb || arg != tc.arg {
			t.Errorf("mediaCommandFromArgs(%q,%v) = (%q,%q,%v), want (%q,%q)", tc.command, tc.args, verb, arg, err, tc.verb, tc.arg)
		}
	}
}

func TestNegativeMediaSeekOperandThroughRealFlagSet(t *testing.T) {
	for _, tc := range []struct {
		args []string
		arg  string
	}{
		{args: []string{"--media", "seek", "-10"}, arg: "-10"},
		{args: []string{"-media", "seek", "-10"}, arg: "-10"},
		{args: []string{"--media=seek", "-10"}, arg: "-10"},
		{args: []string{"--opacity", "dim", "--media", "seek", "-10"}, arg: "-10"},
		{args: []string{"--media", "seek", "+10"}, arg: "+10"},
		{args: []string{"--media", "seek", "50%"}, arg: "50%"},
	} {
		fs := flag.NewFlagSet("opill", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		media := fs.String("media", "", "")
		fs.String("opacity", "", "")
		fs.String("pill", "", "")
		normalized := normalizeMediaSeekArgs(tc.args)
		if err := fs.Parse(normalized); err != nil {
			t.Fatalf("%v normalized %v: %v", tc.args, normalized, err)
		}
		verb, arg, err := mediaCommandFromArgs(*media, fs.Args())
		if err != nil || verb != "seek" || arg != tc.arg {
			t.Fatalf("%v => verb=%q arg=%q err=%v, want seek/%q", tc.args, verb, arg, err, tc.arg)
		}
	}

	// Existing aliases and conflict detection survive normalization.
	fs := flag.NewFlagSet("opill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	media := fs.String("media", "", "")
	if err := fs.Parse(normalizeMediaSeekArgs([]string{"--media", "playpause"})); err != nil {
		t.Fatal(err)
	}
	if verb, _, err := mediaCommandFromArgs(*media, fs.Args()); err != nil || verb != "play-pause" {
		t.Fatalf("playpause alias = %q/%v", verb, err)
	}
	raw := []string{"--media", "seek", "-10", "--pill", "toggle"}
	if conflict := commandConflict(
		explicitFlags(raw)["pill"], explicitFlags(raw)["media"], explicitFlags(raw)["wall"], explicitFlags(raw)["osd"],
		explicitFlags(raw)["recording"], explicitFlags(raw)["timer"], explicitFlags(raw)["switch"], explicitFlags(raw)["config"],
		explicitFlags(raw)["opacity"], explicitFlags(raw)["output"], explicitFlags(raw)["bench-morph"], explicitFlags(raw)["bench-hz"],
	); conflict != "cannot combine --pill and --media" {
		t.Fatalf("conflict after normalization = %q", conflict)
	}
	// Malformed negative percentages are normalized and rejected by the parser.
	if got := normalizeMediaSeekArgs([]string{"--media", "seek", "-10%"}); len(got) < 4 || got[2] != "--" || got[3] != "-10%" {
		t.Fatalf("signed percentage normalization = %v", got)
	}
	fs = flag.NewFlagSet("opill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	media = fs.String("media", "", "")
	if err := fs.Parse(normalizeMediaSeekArgs([]string{"--media", "seek", "-10%"})); err != nil {
		t.Fatal(err)
	}
	if _, _, err := mediaCommandFromArgs(*media, fs.Args()); err == nil {
		t.Fatal("signed percentage operand was accepted")
	}
}

func TestParseIPCSeekRequestAndMediaWireAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		line    string
		arg     string
		problem string
	}{
		{line: "media seek +10", arg: "+10"},
		{line: "media seek -10", arg: "-10"},
		{line: "media seek 50%", arg: "50%"},
		{line: "media seek 0%", arg: "0%"},
		{line: "media seek 100%", arg: "100%"},
		{line: "media seek 10", problem: "error invalid seek"},
		{line: "media seek -10%", problem: "error invalid seek"},
		{line: "media seek", problem: "error media seek needs an argument"},
		{line: "media seek +10 extra", problem: "error too many arguments"},
		{line: "media seek 101%", problem: "error seek percentage"},
	} {
		request, problem := parseIPCRequest(tc.line)
		if tc.problem != "" {
			if !strings.HasPrefix(problem, tc.problem) {
				t.Errorf("%q problem = %q, want prefix %q", tc.line, problem, tc.problem)
			}
			continue
		}
		if problem != "" || request.kind != ipcKindMedia || request.verb != "seek" || request.arg != tc.arg || request.reply == nil {
			t.Errorf("%q parsed = %+v problem=%q", tc.line, request, problem)
		}
	}

	dir := testutil.ShortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	opillPath, err := ipc.SocketPath(dir, "opill", "wayland-1")
	if err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 4)
	server := startFakeIPC(t, opillPath, func(line string) string {
		lines <- line
		if line == "media seek -10" {
			return "ok seek"
		}
		return "ok"
	})
	defer server.Close()
	var stdout, stderr bytes.Buffer
	if code := runMediaCLI("seek", "-10", &stdout, &stderr); code != 0 {
		t.Fatalf("runMediaCLI seek failed code=%d stderr=%q", code, stderr.String())
	}
	if stdout.String() != "ok seek\n" {
		t.Fatalf("runMediaCLI stdout = %q, want ok seek", stdout.String())
	}
	select {
	case line := <-lines:
		if line != "media seek -10" {
			t.Fatalf("wire line = %q, want media seek -10", line)
		}
	case <-time.After(time.Second):
		t.Fatal("fake opill socket saw no seek command")
	}
}

func TestParseIPCRequest(t *testing.T) {
	for _, tc := range []struct {
		line    string
		kind    string
		verb    string
		arg     string
		percent int
		problem string
	}{
		{line: "", problem: "error empty command"},
		{line: "pill", kind: ipcKindPill, verb: "toggle"},
		{line: "pill toggle", kind: ipcKindPill, verb: "toggle"},
		{line: "pill expand", kind: ipcKindPill, verb: "expand"},
		{line: "pill collapse", kind: ipcKindPill, verb: "collapse"},
		{line: "pill clock", kind: ipcKindPill, verb: "clock"},
		{line: "pill media", kind: ipcKindPill, verb: "media"},
		{line: "pill player", kind: ipcKindPill, verb: "player"},
		{line: "pill bogus", problem: "error unknown pill command"},
		{line: "pill expand extra", problem: "error too many arguments"},
		{line: "media", problem: "error media needs"},
		{line: "media play-pause", kind: ipcKindMedia, verb: "play-pause"},
		{line: "media playpause", kind: ipcKindMedia, verb: "play-pause"},
		{line: "media next", kind: ipcKindMedia, verb: "next"},
		{line: "media prev", kind: ipcKindMedia, verb: "prev"},
		{line: "media bogus", problem: "error unknown media command"},
		{line: "media next extra", problem: "error too many arguments"},
		{line: "wallpaper", kind: ipcKindWallpaper, verb: "open"},
		{line: "wallpaper open", kind: ipcKindWallpaper, verb: "open"},
		{line: "pill wallpaper", kind: ipcKindWallpaper, verb: "open"},
		{line: "wallpaper next", kind: ipcKindWallpaper, verb: "next"},
		{line: "wallpaper prev", kind: ipcKindWallpaper, verb: "prev"},
		{line: "wallpaper random", kind: ipcKindWallpaper, verb: "random"},
		{line: "wallpaper set 3", kind: ipcKindWallpaper, verb: "set", arg: "3"},
		{line: "wallpaper set -1", problem: "error set needs a non-negative index"},
		{line: "wallpaper set x", problem: "error set needs a non-negative index"},
		{line: "wallpaper set", problem: "error set needs an index"},
		{line: "wallpaper next 1", problem: "error next takes no argument"},
		{line: "wallpaper open 1", problem: "error open takes no argument"},
		{line: "wallpaper bogus", problem: "error unknown wallpaper command"},
		{line: "wallpaper next 1 2", problem: "error too many arguments"},
		{line: "osd", problem: "error osd needs a command"},
		{line: "osd brightness 75", kind: ipcKindOSD, percent: 75},
		{line: "osd brightness 0", kind: ipcKindOSD, percent: 0},
		{line: "osd brightness 101", problem: "error brightness percentage"},
		{line: "osd brightness", problem: "error brightness needs a percentage"},
		{line: "recording", problem: "error recording needs stop"},
		{line: "recording stop", kind: ipcKindRecording, verb: "stop"},
		{line: "recording bogus", problem: "error unknown recording command"},
		{line: "recording stop extra", problem: "error too many arguments"},
		{line: "not-a-command", problem: "error unknown command"},
	} {
		request, problem := parseIPCRequest(tc.line)
		if tc.problem != "" {
			if !strings.HasPrefix(problem, tc.problem) {
				t.Errorf("%q error = %q, want prefix %q", tc.line, problem, tc.problem)
			}
			continue
		}
		if problem != "" {
			t.Errorf("%q error = %q, want none", tc.line, problem)
			continue
		}
		if request.kind != tc.kind || request.verb != tc.verb || request.arg != tc.arg || request.percent != tc.percent || request.reply == nil {
			t.Errorf("%q parsed = %+v, want kind=%q verb=%q arg=%q percent=%d", tc.line, request, tc.kind, tc.verb, tc.arg, tc.percent)
		}
	}
}

func TestIPCRoundTripOverRealServer(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	path := filepath.Join(dir, "opill-wayland-1.sock")
	requests := make(chan ipcRequest, 8)
	server, err := ipc.Listen(path, ipcListenerHandler(requests), nil)
	if err != nil || server == nil {
		t.Fatalf("ipc.Listen = %v, %v", server, err)
	}
	defer server.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for request := range requests {
			reply := "error unknown"
			switch request.kind {
			case ipcKindPill:
				switch request.verb {
				case "collapse":
					reply = "ok collapsed"
				case "clock":
					reply = "ok clock"
				case "media":
					reply = "ok media"
				case "player":
					reply = "ok expanded"
				default:
					reply = "ok expanded"
				}
			case ipcKindMedia:
				reply = "ok " + request.verb
			case ipcKindWallpaper:
				reply = "ok /pictures/chosen.png"
			case ipcKindOSD:
				reply = "ok brightness 75"
			case ipcKindRecording:
				reply = "ok stopping"
			}
			request.reply <- reply
		}
	}()

	for _, tc := range []struct {
		line  string
		reply string
	}{
		{line: "pill toggle", reply: "expanded"},
		{line: "pill expand", reply: "expanded"},
		{line: "pill collapse", reply: "collapsed"},
		{line: "pill clock", reply: "clock"},
		{line: "pill media", reply: "media"},
		{line: "pill player", reply: "expanded"},
		{line: "media play-pause", reply: "play-pause"},
		{line: "media next", reply: "next"},
		{line: "media prev", reply: "prev"},
		{line: "wallpaper next", reply: "/pictures/chosen.png"},
		{line: "wallpaper set 3", reply: "/pictures/chosen.png"},
		{line: "osd brightness 75", reply: "brightness 75"},
		{line: "recording stop", reply: "stopping"},
	} {
		reply, err := ipc.Send(path, tc.line, time.Second)
		if err != nil {
			t.Errorf("%q: %v", tc.line, err)
			continue
		}
		if reply != tc.reply {
			t.Errorf("%q reply = %q, want %q", tc.line, reply, tc.reply)
		}
	}

	// A malformed line is answered by the server handler without reaching the
	// main-loop channel.
	if _, err := ipc.Send(path, "pill bogus", time.Second); err == nil || !strings.Contains(err.Error(), "unknown pill command") {
		t.Errorf("pill bogus error = %v, want unknown pill command", err)
	}

	server.Close()
	close(requests)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("fake main loop did not exit")
	}
}

func startFakeIPC(t *testing.T, path string, handler ipc.Handler) *ipc.Server {
	t.Helper()
	server, err := ipc.Listen(path, handler, nil)
	if err != nil || server == nil {
		t.Fatalf("ipc.Listen(%s) = %v, %v", path, server, err)
	}
	t.Cleanup(server.Close)
	return server
}

func TestCrossShellFallback(t *testing.T) {
	dir := testutil.ShortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	opillPath, err := ipc.SocketPath(dir, "opill", "wayland-1")
	if err != nil {
		t.Fatal(err)
	}
	obarPath, err := ipc.SocketPath(dir, "obar", "wayland-1")
	if err != nil {
		t.Fatal(err)
	}

	obarLines := make(chan string, 8)
	obar := startFakeIPC(t, obarPath, func(line string) string {
		obarLines <- line
		switch {
		case strings.HasPrefix(line, "wallpaper "):
			return "ok /pictures/next.png"
		case strings.HasPrefix(line, "osd "):
			return "ok brightness 50"
		default:
			return "ok"
		}
	})

	var stdout, stderr bytes.Buffer
	if code := runWallpaperCLI("random", "", &stdout, &stderr); code != 0 {
		t.Fatalf("runWallpaperCLI fallback exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok /pictures/next.png\n"; got != want {
		t.Errorf("wallpaper fallback stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("wallpaper fallback stderr = %q, want empty", stderr.String())
	}
	select {
	case line := <-obarLines:
		if line != "wallpaper random" {
			t.Errorf("obar saw %q, want wallpaper random", line)
		}
	case <-time.After(time.Second):
		t.Fatal("obar socket saw no wallpaper line")
	}

	stdout.Reset()
	stderr.Reset()
	if code := runOSDCLI(50, &stdout, &stderr); code != 0 {
		t.Fatalf("runOSDCLI fallback exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok brightness 50\n"; got != want {
		t.Errorf("osd fallback stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("osd fallback stderr = %q, want empty", stderr.String())
	}
	select {
	case line := <-obarLines:
		if line != "osd brightness 50" {
			t.Errorf("obar saw %q, want osd brightness 50", line)
		}
	case <-time.After(time.Second):
		t.Fatal("obar socket saw no osd line")
	}

	// --pill is opill-only and must not fall back to an obar socket.
	stdout.Reset()
	stderr.Reset()
	if code := runPillCLI("toggle", &stdout, &stderr); code != 1 {
		t.Fatalf("runPillCLI without opill exit = %d, want 1", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "not running") {
		t.Errorf("runPillCLI stdout=%q stderr=%q, want clean not-running error", stdout.String(), stderr.String())
	}
	select {
	case line := <-obarLines:
		t.Errorf("opill-only --pill fell back to obar: %q", line)
	default:
	}

	// A primary opill command error is returned as-is, never replayed to obar.
	opillServer := startFakeIPC(t, opillPath, func(line string) string {
		return "error no wallpapers"
	})
	stdout.Reset()
	stderr.Reset()
	if code := runWallpaperCLI("next", "", &stdout, &stderr); code != 1 {
		t.Fatalf("runWallpaperCLI opill error exit = %d, want 1", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "no wallpapers") {
		t.Errorf("opill error stdout=%q stderr=%q, want no wallpapers", stdout.String(), stderr.String())
	}
	select {
	case line := <-obarLines:
		t.Errorf("a primary opill error was replayed to obar: %q", line)
	default:
	}

	// Neither running produces the shared clear message.
	opillServer.Close()
	obar.Close()
	stdout.Reset()
	stderr.Reset()
	if code := runWallpaperCLI("next", "", &stdout, &stderr); code != 1 {
		t.Fatalf("neither-running filename exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "neither opill nor obar is running") {
		t.Errorf("neither-running stderr = %q, want clear message", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runOSDCLI(50, &stdout, &stderr); code != 1 {
		t.Fatalf("neither-running osd exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "neither opill nor obar is running") {
		t.Errorf("neither-running osd stderr = %q, want clear message", stderr.String())
	}
}

func TestGuardedRecordingStopInactiveDoesNotInvokeCommand(t *testing.T) {
	marker := filepath.Join(testutil.ShortTempDir(t), "recording-ran")
	t.Setenv("OBAR_RECORD_CMD", "touch "+marker)

	var calls atomic.Int32
	var inFlight atomic.Bool
	var wg sync.WaitGroup
	notRecording := func() (bool, error) { return false, nil }
	reply := requestRecordingStop(context.Background(), notRecording, &inFlight, &wg, func(ctx context.Context) error {
		calls.Add(1)
		return system.StopOrRunRecording(ctx, nil)
	}, nil)
	wg.Wait()
	if reply != "ok not recording" {
		t.Fatalf("inactive recording reply = %q, want ok not recording", reply)
	}
	if calls.Load() != 0 {
		t.Fatalf("inactive recording invoked the stop command %d times", calls.Load())
	}
	if inFlight.Load() {
		t.Fatal("inactive recording left stop in flight")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("inactive recording ran OBAR_RECORD_CMD: %v", err)
	}

	probeErr := func() (bool, error) { return false, errors.New("proc unreadable") }
	if reply := requestRecordingStop(context.Background(), probeErr, &inFlight, &wg, func(ctx context.Context) error {
		calls.Add(1)
		return nil
	}, nil); reply != "error proc unreadable" {
		t.Fatalf("probe error reply = %q, want error proc unreadable", reply)
	}
	if calls.Load() != 0 || inFlight.Load() {
		t.Fatalf("probe error left calls=%d inFlight=%v, want 0, false", calls.Load(), inFlight.Load())
	}
}

func TestRequestRecordingStopSingleFlight(t *testing.T) {
	var calls atomic.Int32
	var inFlight atomic.Bool
	var wg sync.WaitGroup
	started := make(chan struct{})
	release := make(chan struct{})
	stop := func(context.Context) error {
		calls.Add(1)
		close(started)
		<-release
		return nil
	}
	recording := func() (bool, error) { return true, nil }

	if reply := requestRecordingStop(context.Background(), recording, &inFlight, &wg, stop, nil); reply != "ok stopping" {
		t.Fatalf("first stop reply = %q, want ok stopping", reply)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("stop worker did not start")
	}
	if !inFlight.Load() {
		t.Fatal("stop in flight flag not set")
	}
	if reply := requestRecordingStop(context.Background(), recording, &inFlight, &wg, stop, nil); reply != "error busy" {
		t.Fatalf("second stop reply = %q, want error busy", reply)
	}
	if calls.Load() != 1 {
		t.Fatalf("stop called %d times while in flight, want 1", calls.Load())
	}
	close(release)
	wg.Wait()
	if inFlight.Load() {
		t.Fatal("stop guard stayed busy after finish")
	}
	if calls.Load() != 1 {
		t.Fatalf("stop called %d times total, want 1", calls.Load())
	}
}

func TestCLIHelpConflictAndOneShotDispatch(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "opill")
	buildCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(buildCtx, "go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building opill: %v\n%s", err, out)
	}

	configHome := t.TempDir()
	cacheHome := t.TempDir()
	baseEnv := append(os.Environ(),
		"XDG_CONFIG_HOME="+configHome,
		"XDG_CACHE_HOME="+cacheHome,
		"XDG_RUNTIME_DIR="+testutil.ShortTempDir(t),
		"WAYLAND_DISPLAY=",
	)
	run := func(env []string, args ...string) (stdout, stderr string, code int) {
		t.Helper()
		cmd := exec.CommandContext(buildCtx, exe, args...)
		cmd.Env = env
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		err := cmd.Run()
		if err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("running opill %v: %v", args, err)
			}
			code = exitErr.ExitCode()
		}
		return outBuf.String(), errBuf.String(), code
	}

	stdout, stderr, code := run(baseEnv, "--version")
	if code != 0 || stdout != "opill "+version+"\n" || stderr != "" {
		t.Errorf("--version: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	helpOut, helpErr, code := run(baseEnv, "--help")
	help := helpOut + helpErr
	if code != 0 {
		t.Errorf("--help exit = %d, want 0", code)
	}
	for _, want := range []string{
		"opill --pill [toggle|expand|collapse|wallpaper|clock|media|player|timer]",
		"clock/media/timer choose the resting view",
		"player opens the media card",
		"opill --timer <open|start <duration>|pause|resume|cancel>",
		"opill --media <play-pause|next|prev|seek ±seconds|percent>",
		"opill --wall [open|next|prev|random|set <index>]",
		"opill --osd brightness <0..100>",
		"opill --recording stop",
		"opill --switch [toggle|obar|opill]",
		"Compositor keybindings",
		`spawn "opill" "--pill" "toggle"`,
	} {
		if !strings.Contains(help, want) {
			t.Errorf("--help missing %q:\n%s", want, help)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{args: []string{"--pill", "toggle", "--media", "next"}, want: "cannot combine --pill and --media"},
		{args: []string{"--wall", "next", "--bench-morph", "1s"}, want: "cannot combine --wall and --bench-morph"},
		{args: []string{"--wall", "next", "--pill", "toggle"}, want: "cannot combine --pill and --wall"},
		{args: []string{"--osd", "brightness", "50", "--recording", "stop"}, want: "cannot combine --osd and --recording"},
		{args: []string{"--osd", "brightness", "50", "--config", "other.toml"}, want: "cannot combine --osd and --config"},
		{args: []string{"--recording", "stop", "--opacity", "dim"}, want: "cannot combine --recording and --opacity"},
		{args: []string{"--switch", "obar", "--output", "eDP-1"}, want: "cannot combine --switch and --output"},
		{args: []string{"--media", "next", "--bench-hz", "120"}, want: "cannot combine --media and --bench-hz"},
		{args: []string{"--switch", "bogus"}, want: "invalid switch target"},
		{args: []string{"--pill", "bogus"}, want: "unknown pill command"},
		{args: []string{"--pill", "clock", "extra"}, want: "unexpected argument"},
		{args: []string{"--pill=media", "clock"}, want: "conflicting pill commands"},
		{args: []string{"--pill", "clock", "--media", "next"}, want: "cannot combine --pill and --media"},
		{args: []string{"--wall", "bogus"}, want: "unknown wallpaper command"},
		{args: []string{"--wall", "open", "1"}, want: "unexpected argument"},
		{args: []string{"--wall", "set", "-1"}, want: "non-negative index"},
		{args: []string{"--osd", "brightness", "101"}, want: "0 to 100"},
		{args: []string{"--recording", "bogus"}, want: "unknown recording command"},
	} {
		_, errOut, code := run(baseEnv, tc.args...)
		if code != 2 || !strings.Contains(errOut, tc.want) {
			t.Errorf("%v: code=%d stderr=%q, want exit 2 containing %q", tc.args, code, errOut, tc.want)
		}
	}
	if _, err := os.Stat(filepath.Join(configHome, "opill", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("one-shot/conflict invocations seeded config.toml: %v", err)
	}

	// Cross-shell fallback through the real CLI flag dispatch.
	runtimeDir := testutil.ShortTempDir(t)
	obarPath := filepath.Join(runtimeDir, "obar-wayland-1.sock")
	lines := make(chan string, 8)
	startFakeIPC(t, obarPath, func(line string) string {
		lines <- line
		switch {
		case strings.HasPrefix(line, "wallpaper "):
			return "ok /pictures/random.png"
		case strings.HasPrefix(line, "osd "):
			return "ok brightness 50"
		default:
			return "ok"
		}
	})
	oneShotEnv := append(os.Environ(),
		"XDG_RUNTIME_DIR="+runtimeDir,
		"WAYLAND_DISPLAY=wayland-1",
		"XDG_CONFIG_HOME="+configHome,
		"XDG_CACHE_HOME="+cacheHome,
	)

	stdout, stderr, code = run(oneShotEnv, "--wall", "random")
	if code != 0 || stdout != "ok /pictures/random.png\n" || stderr != "" {
		t.Errorf("CLI --wall random fallback: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	select {
	case line := <-lines:
		if line != "wallpaper random" {
			t.Errorf("obar saw %q, want wallpaper random", line)
		}
	case <-time.After(time.Second):
		t.Fatal("obar saw no CLI wallpaper line")
	}

	stdout, stderr, code = run(oneShotEnv, "--osd", "brightness", "50")
	if code != 0 || stdout != "ok brightness 50\n" || stderr != "" {
		t.Errorf("CLI --osd brightness fallback: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	select {
	case line := <-lines:
		if line != "osd brightness 50" {
			t.Errorf("obar saw %q, want osd brightness 50", line)
		}
	case <-time.After(time.Second):
		t.Fatal("obar saw no CLI osd line")
	}

	for _, verb := range []string{"toggle", "clock", "media", "player"} {
		stdout, stderr, code = run(oneShotEnv, "--pill", verb)
		if code != 1 || stdout != "" || !strings.Contains(stderr, "opill: pill: not running") {
			t.Errorf("CLI --pill %s without opill: code=%d stdout=%q stderr=%q", verb, code, stdout, stderr)
		}
		select {
		case line := <-lines:
			t.Errorf("CLI --pill %s fell back to obar: %q", verb, line)
		default:
		}
	}
	if _, err := os.Stat(filepath.Join(configHome, "opill", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("a one-shot CLI command seeded config.toml: %v", err)
	}

	// New pill verbs travel over the private opill socket and return replies.
	opillPath := filepath.Join(runtimeDir, "opill-wayland-1.sock")
	pillLines := make(chan string, 4)
	pillServer := startFakeIPC(t, opillPath, func(line string) string {
		pillLines <- line
		switch line {
		case "pill clock":
			return "ok clock"
		case "pill media":
			return "error no playing media"
		case "pill player":
			return "ok expanded"
		default:
			return "error unexpected"
		}
	})
	for _, tc := range []struct {
		verb   string
		stdout string
		stderr string
		code   int
	}{
		{"clock", "ok clock\n", "", 0},
		{"media", "", "no playing media", 1},
		{"player", "ok expanded\n", "", 0},
	} {
		stdout, stderr, code = run(oneShotEnv, "--pill", tc.verb)
		if code != tc.code || stdout != tc.stdout || (tc.stderr != "" && !strings.Contains(stderr, tc.stderr)) ||
			(tc.stderr == "" && stderr != "") {
			t.Errorf("CLI --pill %s: code=%d stdout=%q stderr=%q, want code=%d stdout=%q stderr~%q",
				tc.verb, code, stdout, stderr, tc.code, tc.stdout, tc.stderr)
		}
		select {
		case line := <-pillLines:
			if line != "pill "+tc.verb {
				t.Errorf("opill socket saw %q, want pill %s", line, tc.verb)
			}
		case <-time.After(time.Second):
			t.Errorf("opill socket saw no CLI pill %s line", tc.verb)
		}
	}
	pillServer.Close()

	// Negative seek operands pass through the real flag parser without a --
	// separator and travel over the wire as `media seek -10`.
	mediaLines := make(chan string, 4)
	startFakeIPC(t, opillPath, func(line string) string {
		mediaLines <- line
		if line == "media seek -10" {
			return "ok seek"
		}
		return "error unexpected"
	})
	stdout, stderr, code = run(oneShotEnv, "--media", "seek", "-10")
	if code != 0 || stdout != "ok seek\n" || stderr != "" {
		t.Errorf("CLI --media seek -10: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	select {
	case line := <-mediaLines:
		if line != "media seek -10" {
			t.Errorf("opill socket saw %q, want media seek -10", line)
		}
	case <-time.After(time.Second):
		t.Fatal("opill socket saw no CLI media seek line")
	}
}

func TestHandleIPCRequestCapturesDeadlineAndContextAtIngress(t *testing.T) {
	requests := make(chan ipcRequest, 1)
	result := make(chan string, 1)
	started := time.Now()
	go func() {
		result <- handleIPCRequest("media next", requests)
	}()
	var request ipcRequest
	select {
	case request = <-requests:
	case <-time.After(time.Second):
		t.Fatal("request was not posted to the main loop")
	}
	if request.reply == nil {
		t.Fatal("posted request has nil reply channel")
	}
	if request.ctx == nil {
		t.Fatal("posted request has nil ingress context")
	}
	if request.deadline.IsZero() {
		t.Fatal("posted request has zero ingress deadline")
	}
	wantDeadline := started.Add(ipcMediaTimeout)
	if request.deadline.Before(wantDeadline.Add(-500*time.Millisecond)) ||
		request.deadline.After(wantDeadline.Add(500*time.Millisecond)) {
		t.Fatalf("ingress deadline = %v, want about %v", request.deadline, wantDeadline)
	}
	if _, ok := request.ctx.Deadline(); !ok {
		t.Fatal("ingress context has no deadline")
	}
	request.reply <- "ok next"
	select {
	case reply := <-result:
		if reply != "ok next" {
			t.Fatalf("reply = %q, want ok next", reply)
		}
	case <-time.After(time.Second):
		t.Fatal("handler did not return reply")
	}
}

func TestRecordingDotAndIPCStopShareSingleFlight(t *testing.T) {
	var calls atomic.Int32
	var inFlight atomic.Bool
	var wg sync.WaitGroup
	started := make(chan struct{})
	release := make(chan struct{})
	dotStop := func(context.Context) error {
		calls.Add(1)
		close(started)
		<-release
		return nil
	}
	ipcStop := func(context.Context) error {
		calls.Add(1)
		return nil
	}
	recording := func() (bool, error) { return true, nil }

	// The compact dot's targeted request enters the shared single-flight guard.
	if reply := requestRecordingStop(context.Background(), recording, &inFlight, &wg, dotStop, nil); reply != "ok stopping" {
		t.Fatalf("dot stop reply = %q, want ok stopping", reply)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("dot stop did not start")
	}
	// The IPC stop while the dot request is in flight is rejected without
	// dispatching its global stop.
	if reply := requestRecordingStop(context.Background(), recording, &inFlight, &wg, ipcStop, nil); reply != "error busy" {
		t.Fatalf("IPC stop during dot stop reply = %q, want error busy", reply)
	}
	if calls.Load() != 1 {
		t.Fatalf("stop calls while dot in flight = %d, want 1", calls.Load())
	}
	close(release)
	wg.Wait()
	if inFlight.Load() || calls.Load() != 1 {
		t.Fatalf("after dot stop inFlight=%v calls=%d, want false/1", inFlight.Load(), calls.Load())
	}
	// Once the dot request finishes the shared guard admits IPC stop again.
	if reply := requestRecordingStop(context.Background(), recording, &inFlight, &wg, ipcStop, nil); reply != "ok stopping" {
		t.Fatalf("IPC stop after dot reply = %q, want ok stopping", reply)
	}
	wg.Wait()
	if calls.Load() != 2 || inFlight.Load() {
		t.Fatalf("final calls=%d inFlight=%v, want 2/false", calls.Load(), inFlight.Load())
	}
}
