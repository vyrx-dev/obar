package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/testutil"
)

func TestMenuCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		name string
		list bool
		err  string
	}{
		{args: []string{"--menu"}, list: true},
		{args: []string{"--menu", "list"}, list: true},
		{args: []string{"--menu", "help"}, list: true},
		{args: []string{"--menu=help"}, list: true},
		{args: []string{"--menu=list"}, list: true},
		{args: []string{"--menu", "wifi"}, name: "wifi"},
		{args: []string{"--menu=wifi"}, name: "wifi"},
		{args: []string{"--menu", "audio"}, name: "volume"},
		{args: []string{"--menu=clock"}, name: "calendar"},
		{args: []string{"--menu", "power"}, name: "battery"},
		{args: []string{"--menu", "ram"}, name: "memory"},
		{args: []string{"--menu=memory"}, name: "memory"},
		{args: []string{"--menu", "bogus"}, err: "unknown menu"},
		{args: []string{"--menu", "wifi", "extra"}, err: "unexpected argument"},
		{args: []string{"--menu=wifi", "battery"}, err: "conflicting menu commands"},
	} {
		fs := flag.NewFlagSet("obar", flag.ContinueOnError)
		menu := registerMenuFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		name, list, err := menuCommandFromArgs(menu, fs.Args())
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
		if name != tc.name || list != tc.list {
			t.Errorf("%v = %q/%v, want %q/%v", tc.args, name, list, tc.name, tc.list)
		}
	}
}

func TestBarCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		action string
		err    string
	}{
		{args: []string{"--bar"}, action: "toggle"},
		{args: []string{"--bar", "toggle"}, action: "toggle"},
		{args: []string{"--bar", "show"}, action: "show"},
		{args: []string{"--bar=hide"}, action: "hide"},
		{args: []string{"--bar=show"}, action: "show"},
		{args: []string{"--bar", "bogus"}, err: "unknown bar command"},
		{args: []string{"--bar", "show", "x"}, err: "unexpected argument"},
		{args: []string{"--bar=show", "hide"}, err: "conflicting bar commands"},
	} {
		fs := flag.NewFlagSet("obar", flag.ContinueOnError)
		bar := registerBarFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		action, err := barCommandFromArgs(bar, fs.Args())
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

func TestMenuCatalogueIsSortedAndAliasesResolve(t *testing.T) {
	names := menuNames()
	if !sort.StringsAreSorted(names) {
		t.Fatalf("menu names are not sorted: %v", names)
	}
	want := []string{"ai", "battery", "bluetooth", "calendar", "cpu", "disk", "github", "layout", "media", "memory", "notifications", "timer", "updates", "volume", "wallpaper", "wifi"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("menu names = %v, want %v", names, want)
	}

	for alias, canonical := range map[string]string{
		"audio":       "volume",
		"clock":       "calendar",
		"history":     "notifications",
		"last-update": "updates",
		"nix":         "updates",
		"power":       "battery",
		"ram":         "memory",
	} {
		got, ok := canonicalMenuName(alias)
		if !ok || got != canonical {
			t.Errorf("alias %q = %q/%v, want %q", alias, got, ok, canonical)
		}
	}
	action, ok := cardActionForName("notifications")
	if !ok || action != cardNotifications {
		t.Fatalf("notifications action = %d/%v", action, ok)
	}
	if _, ok := canonicalMenuName("tray"); ok {
		t.Error("tray resolved as a card")
	}
	if action, ok := cardActionForName("cpu"); !ok || action != cardCPU {
		t.Errorf("cpu action = %d/%v, want cardCPU", action, ok)
	}
}

func TestEveryCardHasADispatchAction(t *testing.T) {
	seen := make(map[cardAction]bool)
	for _, command := range cardCommands {
		action, ok := cardActionForName(command.name)
		if !ok {
			t.Errorf("%q has no dispatch action", command.name)
			continue
		}
		if seen[action] {
			t.Errorf("%q shares a dispatch action", command.name)
		}
		seen[action] = true
	}
	if len(seen) != len(cardCommands) {
		t.Errorf("%d dispatch actions for %d cards", len(seen), len(cardCommands))
	}
	if _, ok := cardActionForName("tray"); ok {
		t.Error("tray has a dispatch action")
	}
}

func TestPrintMenuNamesListsEveryCardWithADescription(t *testing.T) {
	var out bytes.Buffer
	printMenuNames(&out)
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != len(cardCommands) {
		t.Fatalf("listed %d lines, want %d", len(lines), len(cardCommands))
	}
	for i, command := range cardCommands {
		if !strings.Contains(lines[i], command.name) || !strings.Contains(lines[i], command.description) {
			t.Errorf("line %d = %q, want %q and %q", i, lines[i], command.name, command.description)
		}
	}
	if !strings.Contains(out.String(), "alias: audio") {
		t.Error("the list does not name the volume alias")
	}
}

type fakeVisibilityBar struct {
	visible bool
	calls   []bool
}

func (f *fakeVisibilityBar) SetVisible(visible bool) {
	f.visible = visible
	f.calls = append(f.calls, visible)
}

func TestApplyBarVisibilityClosesCardsOnlyWhenHiding(t *testing.T) {
	closeCalls, cancelCalls := 0, 0
	closeCards := func() { closeCalls++ }
	cancelGesture := func() { cancelCalls++ }

	first, second := &fakeVisibilityBar{}, &fakeVisibilityBar{}
	applyBarVisibility(true, []barVisibility{first, second}, closeCards, cancelGesture)
	if closeCalls != 1 || cancelCalls != 1 {
		t.Fatalf("hiding closed cards %d and cancelled gestures %d, want 1 and 1", closeCalls, cancelCalls)
	}
	for i, bar := range []*fakeVisibilityBar{first, second} {
		if bar.visible || len(bar.calls) != 1 || bar.calls[0] {
			t.Errorf("bar %d = visible %v calls %v, want one hide", i, bar.visible, bar.calls)
		}
	}

	applyBarVisibility(false, []barVisibility{first, second}, closeCards, cancelGesture)
	if closeCalls != 1 || cancelCalls != 1 {
		t.Fatalf("showing touched cards (%d) or gestures (%d)", closeCalls, cancelCalls)
	}
	for i, bar := range []*fakeVisibilityBar{first, second} {
		if !bar.visible || len(bar.calls) != 2 || !bar.calls[1] {
			t.Errorf("bar %d = visible %v calls %v, want a show", i, bar.visible, bar.calls)
		}
	}
}

func TestBarStateReply(t *testing.T) {
	if got := barStateReply(true); got != "ok hidden" {
		t.Errorf("hidden reply = %q", got)
	}
	if got := barStateReply(false); got != "ok shown" {
		t.Errorf("shown reply = %q", got)
	}
	if got := barIPCCommand("toggle"); got != "bar toggle" {
		t.Errorf("toggle line = %q", got)
	}
	if got := menuIPCCommand("volume"); got != "menu volume" {
		t.Errorf("menu line = %q", got)
	}
}

func TestBarHiddenAfterConverges(t *testing.T) {
	hidden := false
	for i := 0; i < 10; i++ {
		hidden = barHiddenAfter("toggle", hidden)
	}
	if hidden {
		t.Fatal("ten toggles left the bar hidden, want visible")
	}
	for i := 0; i < 10; i++ {
		hidden = barHiddenAfter("toggle", hidden)
	}
	if hidden {
		t.Fatal("twenty toggles left the bar hidden, want visible")
	}

	hidden = barHiddenAfter("toggle", hidden)
	if !hidden {
		t.Fatal("one toggle did not hide the bar")
	}
	if !barHiddenAfter("hide", hidden) {
		t.Fatal("repeated hide must stay hidden")
	}
	if barHiddenAfter("show", true) {
		t.Fatal("show must clear the hidden state")
	}
	if barHiddenAfter("show", false) {
		t.Fatal("repeated show must stay visible")
	}
}

func TestParseMenuAndBarRequests(t *testing.T) {
	for _, tc := range []struct {
		line string
		kind string
		verb string
		err  string
	}{
		{line: "menu wifi", kind: ipcKindMenu, verb: "wifi"},
		{line: "menu audio", kind: ipcKindMenu, verb: "volume"},
		{line: "menu clock", kind: ipcKindMenu, verb: "calendar"},
		{line: "menu", err: "error menu needs a name"},
		{line: "menu bogus", err: "error unknown menu"},
		{line: "menu wifi extra", err: "error too many arguments"},
		{line: "bar", kind: ipcKindBar, verb: "toggle"},
		{line: "bar show", kind: ipcKindBar, verb: "show"},
		{line: "bar hide", kind: ipcKindBar, verb: "hide"},
		{line: "bar bogus", err: "error unknown bar command"},
		{line: "bar show extra", err: "error too many arguments"},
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
		if request.kind != tc.kind || request.verb != tc.verb {
			t.Errorf("%q parsed as %q/%q, want %q/%q", tc.line, request.kind, request.verb, tc.kind, tc.verb)
		}
	}
}

func TestCommandGateAllowsOneInFlight(t *testing.T) {
	gate := &commandGate{}
	if !gate.begin() {
		t.Fatal("first request was refused")
	}
	if gate.begin() {
		t.Fatal("a second request ran while the first was in flight")
	}
	gate.finish()
	if !gate.begin() {
		t.Fatal("the gate stayed busy after finish")
	}
	gate.finish()
}

func TestCommandConflict(t *testing.T) {
	for _, tc := range []struct {
		menu, bar, wall, notify, wiki, support, osd, switchCmd bool
		want                                                   string
	}{
		{menu: true},
		{menu: true, bar: true, want: "cannot combine --menu and --bar"},
		{menu: true, wall: true, want: "cannot combine --menu and --wall"},
		{bar: true, wall: true, want: "cannot combine --bar and --wall"},
		{notify: true},
		{notify: true, menu: true, want: "cannot combine --notify and --menu"},
		{notify: true, bar: true, want: "cannot combine --notify and --bar"},
		{notify: true, wall: true, want: "cannot combine --notify and --wall"},
		{osd: true},
		{osd: true, menu: true, want: "cannot combine --menu and --osd"},
		{osd: true, bar: true, want: "cannot combine --bar and --osd"},
		{osd: true, wall: true, want: "cannot combine --wall and --osd"},
		{osd: true, notify: true, want: "cannot combine --notify and --osd"},
		{wiki: true},
		{support: true},
		{wiki: true, support: true, want: "cannot combine --wiki and --support"},
		{wiki: true, menu: true, want: "cannot combine --wiki and --menu"},
		{support: true, bar: true, want: "cannot combine --support and --bar"},
		{support: true, notify: true, want: "cannot combine --support and --notify"},
		{wiki: true, wall: true, want: "cannot combine --wiki and --wall"},
		{wiki: true, osd: true, want: "cannot combine --wiki and --osd"},
		{support: true, osd: true, want: "cannot combine --support and --osd"},
		{switchCmd: true},
		{switchCmd: true, menu: true, want: "cannot combine --switch and --menu"},
		{wiki: true, switchCmd: true, want: "cannot combine --wiki and --switch"},
	} {
		if got := commandConflict(tc.menu, tc.bar, tc.wall, tc.notify, tc.wiki, tc.support, tc.osd, tc.switchCmd); got != tc.want {
			t.Errorf("commandConflict(%v,%v,%v,%v,%v,%v,%v,%v) = %q, want %q", tc.menu, tc.bar, tc.wall, tc.notify, tc.wiki, tc.support, tc.osd, tc.switchCmd, got, tc.want)
		}
	}
}

func fakeIPCListener(t *testing.T, reply string) (path string, lines <-chan string, closeFn func()) {
	t.Helper()
	path = filepath.Join(testutil.ShortTempDir(t), "obar-test.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		received <- line
		fmt.Fprint(conn, reply+"\n")
	}()
	return path, received, func() { listener.Close() }
}

func TestRunMenuCommandSendsCanonicalName(t *testing.T) {
	path, lines, closeFn := fakeIPCListener(t, "ok wifi")
	defer closeFn()

	var stdout, stderr bytes.Buffer
	if code := runMenuCommand(path, "wifi", &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok wifi\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	select {
	case line := <-lines:
		if line != "menu wifi\n" {
			t.Errorf("line = %q, want %q", line, "menu wifi\n")
		}
	case <-time.After(time.Second):
		t.Fatal("the fake listener saw no line")
	}
}

func TestRunMenuCommandReportsNoPlayer(t *testing.T) {
	path, _, closeFn := fakeIPCListener(t, "error no player")
	defer closeFn()

	var stdout, stderr bytes.Buffer
	if code := runMenuCommand(path, "media", &stdout, &stderr); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "obar: menu: no player") {
		t.Errorf("stderr = %q, want the clean no-player error", stderr.String())
	}
}

func TestRunBarCommandSendsActionAndReportsState(t *testing.T) {
	path, lines, closeFn := fakeIPCListener(t, "ok hidden")
	defer closeFn()

	var stdout, stderr bytes.Buffer
	if code := runBarCommand(path, "hide", &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got, want := stdout.String(), "ok hidden\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	select {
	case line := <-lines:
		if line != "bar hide\n" {
			t.Errorf("line = %q, want %q", line, "bar hide\n")
		}
	case <-time.After(time.Second):
		t.Fatal("the fake listener saw no line")
	}
}

func TestNotifyCommandFromArgs(t *testing.T) {
	for _, tc := range []struct {
		flag    notifyFlag
		args    []string
		command string
		arg     string
		list    bool
		err     string
	}{
		{flag: notifyFlag{set: true}, list: true},
		{flag: notifyFlag{set: true, command: "list"}, list: true},
		{flag: notifyFlag{set: true}, args: []string{"dismiss-all"}, command: "dismiss-all"},
		{flag: notifyFlag{set: true}, args: []string{"restore"}, command: "restore"},
		{flag: notifyFlag{set: true}, args: []string{"history"}, command: "history"},
		{flag: notifyFlag{set: true}, args: []string{"dnd"}, command: "dnd"},
		{flag: notifyFlag{set: true}, args: []string{"dnd", "on"}, command: "dnd", arg: "on"},
		{flag: notifyFlag{set: true, command: "dnd"}, args: []string{"off"}, command: "dnd", arg: "off"},
		{flag: notifyFlag{set: true, command: "dismiss-all"}, command: "dismiss-all"},
		{flag: notifyFlag{set: true}, args: []string{"dismiss-all", "extra"}, err: "dismiss-all takes no argument"},
		{flag: notifyFlag{set: true}, args: []string{"bogus"}, err: "unknown notify command"},
		{flag: notifyFlag{set: true}, args: []string{"dnd", "bogus"}, err: "unknown dnd command"},
	} {
		command, arg, list, err := notifyCommandFromArgs(&tc.flag, tc.args)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%+v error = %v, want %q", tc, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%+v error = %v", tc, err)
			continue
		}
		if command != tc.command || arg != tc.arg || list != tc.list {
			t.Errorf("%+v = %q %q %v, want %q %q %v", tc, command, arg, list, tc.command, tc.arg, tc.list)
		}
	}
}

func TestParseNotifyRequests(t *testing.T) {
	for _, tc := range []struct {
		line    string
		command string
		arg     string
		err     string
	}{
		{line: "notify dismiss-all", command: "dismiss-all"},
		{line: "notify restore", command: "restore"},
		{line: "notify history", command: "history"},
		{line: "notify dnd", command: "dnd"},
		{line: "notify dnd on", command: "dnd", arg: "on"},
		{line: "notify dnd off", command: "dnd", arg: "off"},
		{line: "notify dnd toggle", command: "dnd", arg: "toggle"},
		{line: "notify dnd bogus", err: "error unknown dnd command"},
		{line: "notify bogus", err: "error unknown notify command"},
		{line: "notify", err: "error notify needs"},
		{line: "notify restore extra", err: "error too many arguments"},
	} {
		request, problem := parseIPCRequest(tc.line)
		if tc.err != "" {
			if !strings.HasPrefix(problem, tc.err) {
				t.Errorf("%q error = %q, want prefix %q", tc.line, problem, tc.err)
			}
			continue
		}
		if problem != "" {
			t.Errorf("%q error = %q", tc.line, problem)
			continue
		}
		if request.kind != ipcKindNotify || request.verb != tc.command || request.arg != tc.arg {
			t.Errorf("%q parsed %q/%q/%q", tc.line, request.kind, request.verb, request.arg)
		}
	}
}

func TestRunNotifyCommandPrintsDNDStateOnly(t *testing.T) {
	path, lines, closeFn := fakeIPCListener(t, "ok on")
	defer closeFn()

	var stdout, stderr bytes.Buffer
	if code := runNotifyCommand(path, "dnd", "", &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); got != "on\n" {
		t.Errorf("stdout = %q, want on", got)
	}
	select {
	case line := <-lines:
		if line != "notify dnd\n" {
			t.Errorf("line = %q", line)
		}
	case <-time.After(time.Second):
		t.Fatal("the fake listener saw no line")
	}
}

func TestRecordingCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, "Scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	legacyScript := filepath.Join(home, "Scripts", "screenrecord")
	if err := os.WriteFile(legacyScript, []byte("#!/bin/sh\nprintf 'screenrecord' >> \"$HOME/log\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	direct := filepath.Join(home, "custom recorder")
	if err := os.WriteFile(direct, []byte("#!/bin/sh\nprintf '%s' \"${0##*/}\" >> \"$HOME/log\"\n"), 0755); err != nil {
		t.Fatal(err)
	}

	originalActive := recordingActive
	t.Cleanup(func() { recordingActive = originalActive })

	// Inactive live probe must skip OBAR_RECORD_CMD so a toggle script never
	// accidentally starts recording after the recorder already exited.
	recordingActive = func() (bool, error) { return false, nil }
	t.Setenv("OBAR_RECORD_CMD", direct)
	stopOrRunRecording()
	if _, err := os.Stat(filepath.Join(home, "log")); !os.IsNotExist(err) {
		t.Fatalf("inactive live probe ran OBAR_RECORD_CMD: %v", err)
	}

	recordingActive = func() (bool, error) { return true, nil }
	for _, command := range []string{direct, `printf ' with args' >> "$HOME/log"`} {
		t.Setenv("OBAR_RECORD_CMD", command)
		stopOrRunRecording()
	}
	if got, err := os.ReadFile(filepath.Join(home, "log")); err != nil || string(got) != "custom recorder with args" {
		t.Fatalf("recorder log = %q, err = %v", got, err)
	}

	originalStop := recordingStop
	t.Cleanup(func() { recordingStop = originalStop })
	stopCalls := 0
	var stopTimeout time.Duration
	recordingStop = func(ctx context.Context) error {
		stopCalls++
		if deadline, ok := ctx.Deadline(); ok {
			stopTimeout = time.Until(deadline)
		}
		return nil
	}
	t.Setenv("OBAR_RECORD_CMD", "")
	stopOrRunRecording()
	if stopCalls != 1 {
		t.Fatalf("native stop calls = %d, want 1", stopCalls)
	}
	if stopTimeout <= 0 || stopTimeout > 10*time.Second+time.Second {
		t.Fatalf("native stop timeout = %v, want about 10s", stopTimeout)
	}
	if got, err := os.ReadFile(filepath.Join(home, "log")); err != nil || string(got) != "custom recorder with args" {
		t.Fatalf("empty OBAR_RECORD_CMD changed recorder log to %q, err = %v", got, err)
	}
}

func TestRecordingStopInFlightPreventsOverlap(t *testing.T) {
	originalStop := recordingStop
	originalActive := recordingActive
	t.Cleanup(func() {
		recordingStop = originalStop
		recordingActive = originalActive
	})
	recordingActive = func() (bool, error) { return true, nil }
	t.Setenv("OBAR_RECORD_CMD", "")

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	recordingStop = func(context.Context) error {
		calls.Add(1)
		close(started)
		<-release
		return nil
	}

	done := make(chan struct{})
	go func() {
		stopOrRunRecording()
		close(done)
	}()
	<-started
	stopOrRunRecording()
	if got := calls.Load(); got != 1 {
		t.Errorf("native stop calls while one is in flight = %d, want 1", got)
	}
	close(release)
	<-done
}
