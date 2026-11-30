package mpris

import (
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name    string
		artists []string
		title   string
		want    string
		visible bool
	}{
		{"artist and title", []string{"kensuke ushio"}, "in the pool", "kensuke ushio • in the pool", true},
		{"multiple artists", []string{"A", "B"}, "T", "A, B • T", true},
		{"artist only", []string{"A"}, "", "A", true},
		{"title only", nil, "T", "T", true},
		{"empty artist entries", []string{"", " ", "A"}, "T", "A • T", true},
		{"no fields", nil, "", "", false},
		{"whitespace only", []string{"  "}, "   ", "", false},
		{"title whitespace trimmed", nil, "  T  ", "T", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, visible := Format(test.artists, test.title)
			if got != test.want || visible != test.visible {
				t.Fatalf("Format(%v, %q) = (%q, %v), want (%q, %v)", test.artists, test.title, got, visible, test.want, test.visible)
			}
		})
	}
}

func TestFormatTitle(t *testing.T) {
	long := strings.Repeat("a", maxMediaRunes+10)

	tests := []struct {
		name    string
		title   string
		want    string
		visible bool
	}{
		{"title", "in the pool", "in the pool", true},
		{"whitespace trimmed", "  in the pool  ", "in the pool", true},
		{"no title", "", "", false},
		{"whitespace only", "   ", "", false},
		{"capped to the owner's 55 runes", long, capRunes(long, maxMediaRunes), true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, visible := FormatTitle(test.title)
			if got != test.want || visible != test.visible {
				t.Fatalf("FormatTitle(%q) = (%q, %v), want (%q, %v)", test.title, got, visible, test.want, test.visible)
			}
		})
	}

	got, _ := FormatTitle(long)
	if runes := []rune(got); len(runes) != maxMediaRunes {
		t.Fatalf("FormatTitle long length = %d runes, want %d", len(runes), maxMediaRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("FormatTitle(%q) = %q, want an ellipsis", long, got)
	}
}

func TestCapRunes(t *testing.T) {
	exact := strings.Repeat("a", maxMediaRunes)
	if got := capRunes(exact, maxMediaRunes); got != exact {
		t.Fatalf("capRunes changed a label that already fits: %q", got)
	}

	long := strings.Repeat("a", maxMediaRunes+10)
	got := capRunes(long, maxMediaRunes)
	if runes := []rune(got); len(runes) != maxMediaRunes {
		t.Fatalf("capRunes length = %d runes, want %d", len(runes), maxMediaRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("capRunes(%q) = %q, want an ellipsis", long, got)
	}

	multibyte := strings.Repeat("é", maxMediaRunes+1)
	got = capRunes(multibyte, maxMediaRunes)
	if runes := []rune(got); len(runes) != maxMediaRunes {
		t.Fatalf("multi-byte capRunes length = %d runes, want %d", len(runes), maxMediaRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("multi-byte capRunes = %q, want an ellipsis", got)
	}
}
