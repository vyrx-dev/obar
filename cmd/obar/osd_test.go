package main

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/osd"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestSelectOSDOutput(t *testing.T) {
	names := []string{"eDP-1", "HDMI-A-1"}
	cases := []struct {
		name        string
		focused     string
		lastEntered string
		want        string
		ok          bool
	}{
		{"focused wins", "HDMI-A-1", "eDP-1", "HDMI-A-1", true},
		{"focused stale falls back to pointer", "DP-9", "eDP-1", "eDP-1", true},
		{"focused and pointer unknown", "DP-9", "DP-8", "", false},
		{"focused not among outputs", "", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := selectOSDOutput(names, tc.focused, tc.lastEntered)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("selectOSDOutput = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSelectOSDOutputSoleFallback(t *testing.T) {
	if got, ok := selectOSDOutput([]string{"eDP-1"}, "", ""); !ok || got != "eDP-1" {
		t.Fatalf("sole output = (%q, %v), want (eDP-1, true)", got, ok)
	}
	if _, ok := selectOSDOutput(nil, "", ""); ok {
		t.Fatal("empty output list resolved a target")
	}
}

func TestOSDTargetsPicksOneBar(t *testing.T) {
	edp := &wl.Output{}
	hdmi := &wl.Output{}
	available := []osd.Target{
		{Output: edp, Info: wl.OutputInfo{DisplayName: "eDP-1", Width: 1920, Height: 1080, Scale: 1}},
		{Output: hdmi, Info: wl.OutputInfo{DisplayName: "HDMI-A-1", Width: 1920, Height: 1080, Scale: 1}},
	}
	targets := osdTargets(available, "HDMI-A-1", "eDP-1")
	if len(targets) != 1 || targets[0].Output != hdmi {
		t.Fatalf("targets = %+v, want only HDMI-A-1", targets)
	}
	if targets := osdTargets(available, "", "eDP-1"); len(targets) != 1 || targets[0].Output != edp {
		t.Fatalf("pointer target = %+v, want only eDP-1", targets)
	}
	if targets := osdTargets(available, "DP-9", "DP-8"); targets != nil {
		t.Fatalf("unknown outputs produced %+v", targets)
	}
	unnamed := []osd.Target{{Output: edp, Info: wl.OutputInfo{}}}
	if targets := osdTargets(unnamed, "", ""); targets != nil {
		t.Fatalf("an unnamed output produced %+v", targets)
	}
}
