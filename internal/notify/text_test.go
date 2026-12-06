package notify

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestPrepareTextStripsMarkupAndEntities(t *testing.T) {
	cases := map[string]string{
		`<b>hello</b> <i>world</i>`:        "hello world",
		`a &amp; b &lt; c &gt; d`:          "a & b < c > d",
		`&quot;quoted&quot; &apos;x&apos;`: `"quoted" 'x'`,
		`&#65;&#x42;`:                      "AB",
		`<3 no close`:                      "<3 no close",
		`unknown &bogus; entity`:           "unknown &bogus; entity",
		"  spaced\n text  ":                "spaced\n text",
	}
	for input, want := range cases {
		if got := prepareText(input); got != want {
			t.Errorf("prepareText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSummaryAndBodyLimits(t *testing.T) {
	if got := summaryText("first\nsecond"); strings.Contains(got, "\n") {
		t.Fatalf("summary kept a newline: %q", got)
	}
	long := strings.Repeat("a", theme.NotifyTextBytes+100)
	if got := summaryText(long); len(got) > theme.NotifyTextBytes {
		t.Fatalf("summary len = %d", len(got))
	}
	body := "one\ntwo\nthree\nfour"
	lines := bodyLines(body)
	if len(lines) != theme.NotifyBodyLines {
		t.Fatalf("body lines = %q", lines)
	}
	if lines[0] != "one" || lines[2] != "three" {
		t.Fatalf("body lines = %q", lines)
	}
	if lines := bodyLines("one\n\n"); len(lines) != 1 {
		t.Fatalf("trailing blank lines = %q", lines)
	}
	if lines := bodyLines("one\n\ntwo"); len(lines) != 3 || lines[1] != "" {
		t.Fatalf("inner blank line = %q", lines)
	}
}

func TestCapTextKeepsNewlinesAndDropsControlBytes(t *testing.T) {
	input := "a\x01b\nc\x7f"
	if got := capText(input, 100); got != "ab\nc" {
		t.Fatalf("capText = %q", got)
	}
	if got := capText("héllo", 2); got != "h" {
		t.Fatalf("utf8 boundary = %q", got)
	}
}

func TestParseActionsPairsAndCaps(t *testing.T) {
	actions := parseActions([]string{"default", "Open", "reply", "Reply", "orphan"})
	if len(actions) != 2 {
		t.Fatalf("actions = %+v", actions)
	}
	if actions[0].Key != "default" || actions[1].Label != "Reply" {
		t.Fatalf("actions = %+v", actions)
	}
	if got := parseActions([]string{"", "empty key"}); len(got) != 0 {
		t.Fatalf("empty key kept: %+v", got)
	}
}

func TestFitLineEllipsisesAtRuneBoundary(t *testing.T) {
	measure := func(text string) int { return len([]rune(text)) * 10 }
	if got := fitLine(measure, "short", 100); got != "short" {
		t.Fatalf("fitted short = %q", got)
	}
	if got := fitLine(measure, "abcdef", 35); got != "ab…" {
		t.Fatalf("fitted = %q", got)
	}
	if got := fitLine(measure, "abcdef", 5); got != "" {
		t.Fatalf("no room = %q", got)
	}
	if got := fitLine(measure, "abc", 0); got != "" {
		t.Fatalf("zero width = %q", got)
	}
}

func TestParseActionsCapsCountAndKeys(t *testing.T) {
	raw := make([]string, 0, (maxNotificationActions+4)*2)
	for index := 0; index < maxNotificationActions+4; index++ {
		raw = append(raw, fmt.Sprintf("key-%d", index), fmt.Sprintf("Label %d", index))
	}
	actions := parseActions(raw)
	if len(actions) != maxNotificationActions {
		t.Fatalf("actions = %d, want %d", len(actions), maxNotificationActions)
	}
	if actions[0].Key != "key-0" || actions[len(actions)-1].Key != fmt.Sprintf("key-%d", maxNotificationActions-1) {
		t.Fatalf("action keys trimmed to %q..%q", actions[0].Key, actions[len(actions)-1].Key)
	}
	// A key longer than the cap is truncated on a rune boundary.
	longKey := strings.Repeat("k", theme.NotifyTextBytes+16)
	actions = parseActions([]string{longKey, "L"})
	if len(actions) != 1 {
		t.Fatalf("actions = %+v", actions)
	}
	if len(actions[0].Key) > theme.NotifyTextBytes {
		t.Fatalf("key len = %d, want <= %d", len(actions[0].Key), theme.NotifyTextBytes)
	}
}

func TestStripEntitiesBoundedScanAndCorrectness(t *testing.T) {
	cases := map[string]string{
		"a &amp; b":       "a & b",
		"&lt;tag&gt;":     "<tag>",
		"&quot;&apos;":    "\"'",
		"&#65;&#x42;":     "AB",
		"unknown &bogus;": "unknown &bogus;",
		"no entity":       "no entity",
		"ampersands &&&":  "ampersands &&&",
	}
	for input, want := range cases {
		if got := stripEntities(input); got != want {
			t.Errorf("stripEntities(%q) = %q, want %q", input, got, want)
		}
	}
	// An '&' whose ';' lies beyond maxEntitySpan is left literal, never decoded.
	overLong := "&" + strings.Repeat("a", maxEntitySpan+20) + ";"
	if got := stripEntities(overLong); got != overLong {
		t.Fatalf("over-long entity changed: %q", got)
	}
	// A dense run of '&' with no ';' stays intact: the bounded window keeps the
	// pass O(n) instead of rescanning the whole tail per ampersand.
	dense := strings.Repeat("&", 4096)
	if got := stripEntities(dense); got != dense {
		t.Fatalf("dense ampersands changed")
	}
}
