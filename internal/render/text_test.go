package render

import "testing"

// everyRuneTenPixels keeps the ellipsis arithmetic readable: each rune, the
// ellipsis included, is ten pixels wide.
func everyRuneTenPixels(rune) int32 { return 10 }

// cjkDoublePixels makes the multi-byte rune twice as wide as the ellipsis.
func cjkDoublePixels(r rune) int32 {
	if r > 0x2e80 {
		return 20
	}
	return 10
}

func TestEllipsize(t *testing.T) {
	cases := []struct {
		name     string
		measure  func(rune) int32
		text     string
		maxWidth int32
		want     string
	}{
		{"empty", everyRuneTenPixels, "", 100, ""},
		{"no width", everyRuneTenPixels, "abc", 0, ""},
		{"fits exactly", everyRuneTenPixels, "abcd", 40, "abcd"},
		{"fits with room", everyRuneTenPixels, "abc", 100, "abc"},
		{"truncates and reserves the ellipsis", everyRuneTenPixels, "abcdef", 40, "abc…"},
		{"one rune left before the ellipsis", everyRuneTenPixels, "abcdef", 20, "a…"},
		{"narrower than the ellipsis", everyRuneTenPixels, "abcdef", 9, ""},
		{"exactly the ellipsis", everyRuneTenPixels, "abcdef", 10, "…"},
		{"multi-byte stays whole", cjkDoublePixels, "日本語abc", 50, "日本…"},
		{"malformed utf8 does not panic", everyRuneTenPixels, "\xff\xfeabc", 20, "\xff…"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := Ellipsize(test.measure, test.text, test.maxWidth)
			if got != test.want {
				t.Fatalf("Ellipsize(%q, %d) = %q, want %q", test.text, test.maxWidth, got, test.want)
			}
		})
	}
}

func TestEllipsizeMiddle(t *testing.T) {
	cases := []struct {
		name     string
		measure  func(rune) int32
		text     string
		maxWidth int32
		want     string
	}{
		{"empty", everyRuneTenPixels, "", 100, ""},
		{"no width", everyRuneTenPixels, "abc", 0, ""},
		{"fits exactly", everyRuneTenPixels, "abcd", 40, "abcd"},
		{"keeps both ends", everyRuneTenPixels, "abcdefgh", 50, "ab…gh"},
		{"keeps a longer head", everyRuneTenPixels, "abcdefgh", 60, "abc…gh"},
		{"narrower than the ellipsis", everyRuneTenPixels, "abcdefgh", 9, ""},
		{"exactly the ellipsis", everyRuneTenPixels, "abcdefgh", 10, "…"},
		{"multi-byte stays whole", cjkDoublePixels, "日本語abc", 50, "日…c"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := EllipsizeMiddle(test.measure, test.text, test.maxWidth)
			if got != test.want {
				t.Fatalf("EllipsizeMiddle(%q, %d) = %q, want %q", test.text, test.maxWidth, got, test.want)
			}
		})
	}
}

// A middle ellipsis must never widen the label past its budget, whatever the
// rune widths, so the caller can keep drawing inside a fixed column.
func TestEllipsizeMiddleNeverExceedsTheBudget(t *testing.T) {
	measure := func(r rune) int32 {
		if r > 0x2e80 {
			return 17
		}
		return 3
	}
	const text = "Ryzen HD Audio Controller 日本語 Analog Stereo"
	for maxWidth := int32(0); maxWidth < 200; maxWidth++ {
		fitted := EllipsizeMiddle(measure, text, maxWidth)
		width := int32(0)
		for _, r := range fitted {
			width += measure(r)
		}
		if width > maxWidth {
			t.Fatalf("maxWidth %d produced %q at %d px", maxWidth, fitted, width)
		}
	}
}

func TestEllipsizeStopsInOnePassAndAvoidsOverflow(t *testing.T) {
	calls := 0
	measure := func(r rune) int32 {
		calls++
		if r == '…' {
			return 10
		}
		return 10
	}
	got := Ellipsize(measure, "abcdefghijklmnopqrstuvwxyz", 35)
	if got != "ab…" {
		t.Fatalf("Ellipsize = %q, want %q", got, "ab…")
	}
	// 1 ellipsis call + 4 rune calls ('a','b','c','d' where 'd' exceeds 35).
	if calls != 5 {
		t.Fatalf("measure called %d times, want 5 (single pass with early stop)", calls)
	}

	huge := func(r rune) int32 {
		if r == '…' {
			return 10
		}
		return 1 << 30
	}
	if got := Ellipsize(huge, "aaaa", 100); got != "…" {
		t.Fatalf("overflow Ellipsize = %q, want %q", got, "…")
	}
	if got := EllipsizeMiddle(huge, "aaaa", 100); got != "…" {
		t.Fatalf("overflow EllipsizeMiddle = %q, want %q", got, "…")
	}
}
