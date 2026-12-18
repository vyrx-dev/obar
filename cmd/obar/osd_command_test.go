package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestBrightnessRequests(t *testing.T) {
	for _, tc := range []struct {
		line string
		want int
	}{
		{"osd brightness 0", 0}, {"osd brightness 100", 100}, {"osd brightness 007", 7},
	} {
		req, problem := parseIPCRequest(tc.line)
		if problem != "" || req.kind != ipcKindOSD || req.percent != tc.want || req.reply == nil {
			t.Errorf("%q: got %+v (%s), want brightness %d", tc.line, req, problem, tc.want)
		}
	}
	for _, line := range []string{"osd", "osd brightness", "osd bogus 42", "osd brightness 101", "osd brightness -1", "osd brightness +1", "osd brightness 10.4", "osd brightness 42 extra", "osd brightness " + strings.Repeat("9", 32)} {
		if _, problem := parseIPCRequest(line); problem == "" {
			t.Errorf("accepted %q", line)
		}
	}
}
func TestBrightnessUnavailable(t *testing.T) {
	path, _, closeFn := fakeIPCListener(t, "error no outputs")
	defer closeFn()
	var stdout, stderr bytes.Buffer
	if code := runOSDCommand(path, 40, &stdout, &stderr); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "no outputs") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}
