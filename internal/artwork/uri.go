package artwork

import (
	"net/url"
	"strings"
)

const (
	// maxArtURILength bounds any raw URI before parsing, copying, lowercasing
	// or cache-key construction. Data URIs may use the full bound; remote and
	// file URIs are capped tighter below.
	maxArtURILength    = 3 << 20
	maxRemoteURILength = 8 << 10
)

// NormalizeURI validates bounds and syntax, canonicalizes supported local,
// data and HTTPS artwork URIs without I/O, and rewrites legacy Spotify image
// URLs to their public CDN host. Callbacks and cache keys use this normalized
// form except that the loader returns each caller's originally requested URI.
func NormalizeURI(raw string) (string, bool) {
	if raw == "" || len(raw) > maxArtURILength {
		return "", false
	}
	colon := strings.IndexByte(raw, ':')
	if colon <= 0 || colon > 32 {
		return "", false
	}
	schemeRaw := raw[:colon]
	for i := 0; i < len(schemeRaw); i++ {
		c := schemeRaw[i]
		if i == 0 {
			if !isASCIIAlpha(c) {
				return "", false
			}
			continue
		}
		if !isASCIIAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return "", false
		}
	}
	scheme := lowerASCII(schemeRaw)
	switch scheme {
	case "data":
		if strings.IndexByte(raw[colon+1:], ',') < 0 {
			return "", false
		}
		return "data:" + raw[colon+1:], true
	case "file":
		if len(raw) > maxRemoteURILength {
			return "", false
		}
		return normalizeFileURI(raw)
	case "https":
		if len(raw) > maxRemoteURILength {
			return "", false
		}
		return normalizeHTTPSRaw(raw)
	default:
		return "", false
	}
}

func isRemoteURI(uri string) bool {
	return strings.HasPrefix(uri, "https://")
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func lowerASCII(s string) string {
	buf := []byte(s)
	changed := false
	for i, c := range buf {
		if c >= 'A' && c <= 'Z' {
			buf[i] = c + ('a' - 'A')
			changed = true
		}
	}
	if !changed {
		return s
	}
	return string(buf)
}

func normalizeFileURI(raw string) (string, bool) {
	if len(raw) < len("file://") || !strings.EqualFold(raw[:len("file://")], "file://") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", false
	}
	if !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	host := ""
	if u.Host != "" {
		if u.Port() != "" || !strings.EqualFold(u.Host, "localhost") {
			return "", false
		}
		host = "localhost"
	}
	path := u.EscapedPath()
	if path == "" {
		return "", false
	}
	canonical := "file://" + host + path
	if u.RawQuery != "" {
		canonical += "?" + u.RawQuery
	}
	return canonical, true
}

func normalizeHTTPSRaw(raw string) (string, bool) {
	if strings.ContainsAny(raw, "\\\r\n\t ") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", false
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", false
	}
	if u.Host == "" {
		return "", false
	}
	port := u.Port()
	if port != "" && port != "443" {
		return "", false
	}
	host := u.Hostname()
	if host == "" || strings.Contains(host, "%") {
		return "", false
	}
	host = lowerASCII(host)
	checkHost := strings.TrimSuffix(host, ".")
	if checkHost == "localhost" || strings.HasSuffix(checkHost, ".localhost") {
		return "", false
	}
	// IPv6 literals need brackets in the rebuilt authority; malformed ones
	// are rejected by url.Parse/ParseAddr in the transport guard too.
	authorityHost := host
	if strings.Contains(host, ":") {
		authorityHost = "[" + host + "]"
	}
	path := u.EscapedPath()
	// Rewrite only the exact legacy Spotify artwork hostname with a single
	// nonempty safe ASCII-alphanumeric image ID; never substring-replace URLs.
	if host == "open.spotify.com" && port == "" {
		const prefix = "/image/"
		if strings.HasPrefix(u.Path, prefix) {
			id := u.Path[len(prefix):]
			if validSpotifyImageID(id) {
				authorityHost = "i.scdn.co"
				path = prefix + id
			}
		}
	}
	canonical := "https://" + authorityHost + path
	if u.RawQuery != "" {
		canonical += "?" + u.RawQuery
	}
	// Re-parse the canonical form to reject ambiguous or malformed output.
	if _, err := url.Parse(canonical); err != nil {
		return "", false
	}
	return canonical, true
}

func validSpotifyImageID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !isASCIIAlpha(c) && !isASCIIDigit(c) {
			return false
		}
	}
	return true
}
