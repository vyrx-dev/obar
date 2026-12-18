package main

import (
	"testing"
	"time"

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

func TestResolveOutputFinalTier(t *testing.T) {
	names := []string{"eDP-1", "HDMI-A-1"}
	if got, ok := resolveOutput(names, "", "", fallbackSoleOutput); ok {
		t.Fatalf("sole tier resolved %q with two outputs", got)
	}
	if got, ok := resolveOutput(names[:1], "", "", fallbackSoleOutput); !ok || got != "eDP-1" {
		t.Fatalf("sole tier = (%q, %v), want (eDP-1, true)", got, ok)
	}
	if got, ok := resolveOutput(names, "", "", fallbackFirstOutput); !ok || got != "HDMI-A-1" {
		t.Fatalf("first tier = (%q, %v), want (HDMI-A-1, true)", got, ok)
	}
	if _, ok := resolveOutput(nil, "", "", fallbackFirstOutput); ok {
		t.Fatal("first tier resolved an empty output list")
	}
}

func TestPostOSDHideDeliversTheCurrentGeneration(t *testing.T) {
	hides := make(chan uint64, 1)
	postOSDHide(hides, 1)
	returned := make(chan struct{})
	go func() {
		postOSDHide(hides, 2)
		close(returned)
	}()
	select {
	case <-returned:
		t.Fatal("a full hide slot dropped the current generation")
	case <-time.After(50 * time.Millisecond):
	}
	if got := <-hides; got != 1 {
		t.Fatalf("first queued hide = %d, want the stale 1", got)
	}
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("the blocked current hide was not released after the drain")
	}
	if got := <-hides; got != 2 {
		t.Fatalf("current hide = %d, want 2", got)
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

func TestOSDLevelHelpersCarryTheSource(t *testing.T) {
	brightness := osdBrightnessLevel(50)
	volume := osdVolumeLevel(50, false)
	if brightness != (osd.Level{Percent: 50, Source: osd.SourceBrightness}) {
		t.Fatalf("brightness level = %+v", brightness)
	}
	if volume != (osd.Level{Percent: 50, Source: osd.SourceVolume}) {
		t.Fatalf("volume level = %+v", volume)
	}
	if brightness == volume {
		t.Fatal("same percent brightness and volume levels compare equal")
	}
	muted := osdVolumeLevel(50, true)
	if muted.Source != osd.SourceVolume || !muted.Muted || muted == volume {
		t.Fatalf("muted volume level = %+v, want distinct muted volume source", muted)
	}
}
