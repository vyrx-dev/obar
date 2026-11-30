package notify

import (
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
