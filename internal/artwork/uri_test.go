package artwork

import (
	"strings"
	"testing"
)

func TestNormalizeURIMatrix(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"file absolute", "file:///tmp/cover.jpg", "file:///tmp/cover.jpg", true},
		{"file localhost", "file://localhost/tmp/cover.jpg", "file://localhost/tmp/cover.jpg", true},
		{"file uppercase scheme", "FILE:///tmp/cover.jpg", "file:///tmp/cover.jpg", true},
		{"file remote host rejected", "file://remote-host/cover.jpg", "", false},
		{"file missing path", "file://localhost", "", false},
		{"data png", "data:image/png;base64,AAAA", "data:image/png;base64,AAAA", true},
		{"data uppercase scheme preserves payload", "DATA:image/png;base64,QUJD", "data:image/png;base64,QUJD", true},
		{"data missing comma", "data:image/png", "", false},
		{"https direct spotify cdn", "https://i.scdn.co/image/abc123", "https://i.scdn.co/image/abc123", true},
		{"https spotify legacy rewrite", "https://open.spotify.com/image/ab67616d00001e02d56e829cb8db19f77b1c79d1", "https://i.scdn.co/image/ab67616d00001e02d56e829cb8db19f77b1c79d1", true},
		{"https spotify explicit 443 rewrite", "https://open.spotify.com:443/image/abc123", "https://i.scdn.co/image/abc123", true},
		{"https spotify invalid id not rewritten", "https://open.spotify.com/image/not-valid!", "https://open.spotify.com/image/not-valid!", true},
		{"https other path", "https://example.com/art/cover.webp?size=large", "https://example.com/art/cover.webp?size=large", true},
		{"https default port removed", "https://example.com:443/a.png", "https://example.com/a.png", true},
		{"https host lowercased", "https://EXAMPLE.COM/Art.PNG", "https://example.com/Art.PNG", true},
		{"https fragment discarded", "https://example.com/a.png#frag", "https://example.com/a.png", true},
		{"https escaped path preserved", "https://example.com/a%20b.png?q=%2F", "https://example.com/a%20b.png?q=%2F", true},
		{"http rejected", "http://example.com/cover.jpg", "", false},
		{"http loopback rejected", "http://127.0.0.1/cover.jpg", "", false},
		{"https localhost rejected", "https://localhost/cover.jpg", "", false},
		{"https sub localhost rejected", "https://foo.localhost/cover.jpg", "", false},
		{"https userinfo rejected", "https://user:pass@example.com/a.png", "", false},
		{"https nondefault port rejected", "https://example.com:8443/a.png", "", false},
		{"https ipv6 zone rejected", "https://[fe80::1%25eth0]/a.png", "", false},
		{"ftp rejected", "ftp://example.com/cover.jpg", "", false},
		{"blob rejected", "blob:https://example.com/id", "", false},
		{"javascript rejected", "javascript:alert(1)", "", false},
		{"empty rejected", "", "", false},
		{"remote over 8KiB rejected", "https://example.com/" + strings.Repeat("a", maxRemoteURILength), "", false},
		{"data over 3MiB rejected", "data:image/png;base64," + strings.Repeat("A", maxArtURILength), "", false},
		{"ambiguous backslash rejected", "https://example.com\\@evil.com/a.png", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NormalizeURI(tc.in)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("NormalizeURI(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestNormalizeURISpotifyIsIdempotentAndExplicit443MatchesCacheKey(t *testing.T) {
	inputs := []string{
		"https://open.spotify.com/image/abc123",
		"https://open.spotify.com:443/image/abc123",
		"https://i.scdn.co/image/abc123",
	}
	for _, input := range inputs {
		first, ok := NormalizeURI(input)
		if !ok || first != "https://i.scdn.co/image/abc123" {
			t.Fatalf("NormalizeURI(%q) = (%q, %v)", input, first, ok)
		}
		second, ok := NormalizeURI(first)
		if !ok || second != first {
			t.Fatalf("NormalizeURI not idempotent for %q: %q -> %q", input, first, second)
		}
	}
}
