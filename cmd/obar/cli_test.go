package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLICommands(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "obar")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building obar: %v\n%s", err, out)
	}

	stubDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	successScript := "#!/bin/sh\n{ printf '%s\\n' \"$#\"; printf '%s\\n' \"$@\"; } > \"$OBAR_ARGS\"\n"
	if err := os.WriteFile(filepath.Join(stubDir, "xdg-open"), []byte(successScript), 0o755); err != nil {
		t.Fatal(err)
	}
	failDir := filepath.Join(dir, "fail-bin")
	if err := os.Mkdir(failDir, 0o755); err != nil {
		t.Fatal(err)
	}
	failScript := "#!/bin/sh\n{ printf '%s\\n' \"$#\"; printf '%s\\n' \"$@\"; } > \"$OBAR_ARGS\"\nexit 7\n"
	if err := os.WriteFile(filepath.Join(failDir, "xdg-open"), []byte(failScript), 0o755); err != nil {
		t.Fatal(err)
	}
	missingDir := filepath.Join(dir, "missing-bin")
	if err := os.Mkdir(missingDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runs := 0
	run := func(pathEnv string, args ...string) (stdout, stderr string, exitCode int, argsContent string) {
		t.Helper()
		runs++
		argsPath := filepath.Join(dir, fmt.Sprintf("args-%d", runs))
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY=", "XDG_CONFIG_HOME="+filepath.Join(dir, "config"), "PATH="+pathEnv, "OBAR_ARGS="+argsPath)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()
		exitCode = 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				t.Fatalf("running obar %v: %v", args, err)
			}
		}
		if data, err := os.ReadFile(argsPath); err == nil {
			argsContent = string(data)
		}
		return outBuf.String(), errBuf.String(), exitCode, argsContent
	}

	for _, section := range []string{"setup", "services", "ai", "fonts", "github"} {
		page := "troubleshooting.html"
		if section == "setup" || section == "services" {
			page = "installation.html"
		}
		_, stderr, code, args := run(stubDir, "--wiki", section)
		if code != 0 || args != "1\n"+wikiURL+page+"#"+section+"\n" {
			t.Errorf("wiki %s: %d %q %q", section, code, stderr, args)
		}
	}
	for _, args := range [][]string{{"--setup"}, {"--setup", "all"}, {"--setup", "--all"}} {
		out, stderr, code, _ := run(missingDir, args...)
		if code != 0 || stderr != "" || !strings.Contains(out, "wpctl") || strings.Contains(out, "ai-usagebar") != (len(args) == 2) {
			t.Errorf("%q: %d %q %q", args, code, out, stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "config", "obar", "config.toml")); !os.IsNotExist(err) {
			t.Fatal("setup seeded config")
		}
	}
	for _, args := range [][]string{{"--all"}, {"--setup", "bogus"}, {"--setup", "--wiki"}, {"--wiki", "fonts", "ai"}} {
		if _, _, code, _ := run(stubDir, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}

	for _, tc := range []struct {
		flag string
		url  string
	}{
		{"--wiki", wikiURL},
		{"--support", supportURL},
	} {
		stdout, stderr, code, args := run(stubDir, tc.flag)
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s: code=%d stdout=%q stderr=%q, want clean exit 0", tc.flag, code, stdout, stderr)
		}
		if want := "1\n" + tc.url + "\n"; args != want {
			t.Errorf("%s xdg-open invocation = %q, want %q", tc.flag, args, want)
		}

		_, stderr, code, args = run(failDir, tc.flag)
		if code != 1 {
			t.Errorf("%s failing xdg-open exit = %d, want 1", tc.flag, code)
		}
		if !strings.Contains(stderr, tc.url) || !strings.Contains(stderr, "exit status 7") {
			t.Errorf("%s failing xdg-open stderr = %q, want URL and exit status", tc.flag, stderr)
		}
		if want := "1\n" + tc.url + "\n"; args != want {
			t.Errorf("%s failing xdg-open invocation = %q, want %q", tc.flag, args, want)
		}

		_, stderr, code, _ = run(missingDir, tc.flag)
		if code != 1 || !strings.Contains(stderr, tc.url) {
			t.Errorf("%s missing xdg-open: code=%d stderr=%q, want exit 1 with URL", tc.flag, code, stderr)
		}

		_, stderr, code, args = run(stubDir, tc.flag, "https://evil.example/")
		if code != 2 || !strings.Contains(stderr, "unexpected argument") {
			t.Errorf("%s arbitrary URL: code=%d stderr=%q, want exit 2 rejection", tc.flag, code, stderr)
		}
		if args != "" {
			t.Errorf("%s arbitrary URL invoked xdg-open with %q", tc.flag, args)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--wiki", "--support"}, "cannot combine --wiki and --support"},
		{[]string{"--support", "--wiki"}, "cannot combine --wiki and --support"},
		{[]string{"--wiki", "--menu", "wifi"}, "cannot combine --wiki and --menu"},
		{[]string{"--support", "--bar"}, "cannot combine --support and --bar"},
	} {
		_, stderr, code, args := run(stubDir, tc.args...)
		if code != 2 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code=%d stderr=%q, want exit 2 with %q", tc.args, code, stderr, tc.want)
		}
		if args != "" {
			t.Errorf("%v invoked xdg-open with %q despite conflict", tc.args, args)
		}
	}

	stdout, stderr, code, _ := run(stubDir, "--help")
	help := stdout + stderr
	if code != 0 {
		t.Errorf("--help exit = %d, want 0", code)
	}
	for _, want := range []string{
		"obar --wiki",
		"obar --support",
		"obar --osd brightness <percent>",
		"-opacity opaque|dim",
		"Ko-fi support page",
		"documentation wiki",
		"https://ko-fi.com/vyrxx",
		"https://vyrx-dev.github.io/obar/",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("--help missing %q:\n%s", want, help)
		}
	}

	stdout, stderr, code, _ = run(stubDir, "--version")
	if code != 0 || stderr != "" || stdout != "obar "+version+"\n" {
		t.Errorf("--version: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--osd="}, "osd needs a command"},
		{[]string{"--osd", "", "brightness", "75"}, "osd needs a command"},
		{[]string{"--osd", "bogus", "75"}, "unknown osd command"},
		{[]string{"--osd", "brightness"}, "needs a percentage"},
		{[]string{"--osd", "brightness", "101"}, "0 to 100"},
		{[]string{"--osd", "brightness", "75.5"}, "0 to 100"},
		{[]string{"--osd", "brightness", "75", "extra"}, "unexpected argument"},
		{[]string{"--menu=wifi", "--osd", "brightness", "75"}, "cannot combine --menu and --osd"},
		{[]string{"--bar", "--osd", "brightness", "75"}, "cannot combine --bar and --osd"},
		{[]string{"--wiki", "--osd", "brightness", "75"}, "cannot combine --wiki and --osd"},
		{[]string{"-opacity", "hazy"}, `invalid -opacity "hazy" (want "opaque" or "dim")`},
		{[]string{"-opacity", "transparent"}, `invalid -opacity "transparent" (want "opaque" or "dim")`},
		{[]string{"-opacity", "dim", "--menu", "wifi"}, "cannot combine --opacity and --menu"},
		{[]string{"-opacity", "opaque", "--bar"}, "cannot combine --opacity and --bar"},
		{[]string{"-opacity", "dim", "--wall", "next"}, "cannot combine --opacity and --wall"},
		{[]string{"-opacity", "dim", "--notify", "history"}, "cannot combine --opacity and --notify"},
		{[]string{"-opacity", "dim", "--osd", "brightness", "75"}, "cannot combine --opacity and --osd"},
	} {
		_, stderr, code, args := run(stubDir, tc.args...)
		if code != 2 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code=%d stderr=%q, want exit 2 with %q", tc.args, code, stderr, tc.want)
		}
		if args != "" {
			t.Errorf("%v invoked xdg-open with %q despite invalid input", tc.args, args)
		}
	}

	socketPath, ipcLines, closeFn := fakeIPCListener(t, "ok brightness 75")
	defer closeFn()
	runtimeDir := filepath.Dir(socketPath)
	cmd := exec.CommandContext(ctx, exe, "--osd", "brightness", "75")
	cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY=test", "XDG_RUNTIME_DIR="+runtimeDir, "XDG_CONFIG_HOME="+dir)
	var osdOut, osdErr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &osdOut, &osdErr
	if err := cmd.Run(); err != nil {
		t.Fatalf("--osd brightness 75: %v (stderr %q)", err, osdErr.String())
	}
	if got, want := osdOut.String(), "ok brightness 75\n"; got != want || osdErr.Len() != 0 {
		t.Errorf("--osd brightness 75: stdout=%q stderr=%q, want %q", got, osdErr.String(), want)
	}
	select {
	case line := <-ipcLines:
		if line != "osd brightness 75\n" {
			t.Errorf("--osd sent %q, want %q", line, "osd brightness 75\n")
		}
	case <-time.After(time.Second):
		t.Fatal("the OSD socket saw no line")
	}
}
