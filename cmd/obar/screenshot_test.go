package main

import (
	"reflect"
	"testing"
)

func TestParseScreenshotMode(t *testing.T) {
	cases := map[string]screenshotMode{
		"":         screenshotRegion,
		"region":   screenshotRegion,
		"output":   screenshotOutput,
		"all":      screenshotAll,
		"annotate": screenshotAnnotate,
		" OUTPUT ": screenshotOutput,
	}
	for value, want := range cases {
		got, err := parseScreenshotMode(value)
		if err != nil {
			t.Errorf("%q: %v", value, err)
			continue
		}
		if got != want {
			t.Errorf("%q = %v, want %v", value, got, want)
		}
	}
	if _, err := parseScreenshotMode("everything"); err == nil {
		t.Error("unknown mode was accepted")
	}
}

func TestNormalizeScreenshotArgsDefaultsABareFlag(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"bare at end", []string{"obar", "--screenshot"}, []string{"obar", "--screenshot=region"}},
		{"bare before flag", []string{"obar", "-screenshot", "-position", "top"}, []string{"obar", "-screenshot=region", "-position", "top"}},
		{"explicit mode", []string{"obar", "--screenshot", "all"}, []string{"obar", "--screenshot", "all"}},
		{"equals form", []string{"obar", "--screenshot=output"}, []string{"obar", "--screenshot=output"}},
		{"no flag", []string{"obar", "-position", "top"}, []string{"obar", "-position", "top"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeScreenshotArgs(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
