package artwork

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	remoteTimeout          = 5 * time.Second
	dialTimeout            = 2 * time.Second
	tlsHandshakeTimeout    = 2 * time.Second
	responseHeaderTimeout  = 3 * time.Second
	maxRedirects           = 3
	maxResponseHeaderBytes = 32 << 10
	maxRemoteBytes         = 2 << 20
	networkCooldown        = 10 * time.Second
	maxDialAttempts        = 4
)

var (
	errBlockedDestination = errors.New("artwork: blocked destination")
	errNetworkFailure     = errors.New("artwork: network failure")
	errInvalidResponse    = errors.New("artwork: invalid response")
)

type remoteDeps struct {
	lookup        func(context.Context, string) ([]netip.Addr, error)
	dial          func(context.Context, string, string) (net.Conn, error)
	tls           *tls.Config
	transportHook func(*http.Transport)
}

func rawDial(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: dialTimeout, KeepAlive: -1}
	return dialer.DialContext(ctx, network, address)
}

func defaultLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

var (
	publicDialDeps    = remoteDeps{lookup: defaultLookup, dial: rawDial}
	defaultRemoteDeps = remoteDeps{lookup: defaultLookup, dial: dialPublic}
)

type httpStatusError struct {
	code       int
	retryAfter time.Duration
}

func (e *httpStatusError) Error() string {
	if e.code == http.StatusTooManyRequests {
		return "artwork: http status 429"
	}
	return fmt.Sprintf("artwork: http status %d", e.code)
}

type blockedDestinationError struct {
	addr netip.Addr
	why  string
}

func (e *blockedDestinationError) Error() string {
	if e.addr.IsValid() {
		return fmt.Sprintf("artwork: blocked destination %s", e.addr)
	}
	if e.why != "" {
		return "artwork: blocked destination: " + e.why
	}
	return "artwork: blocked destination"
}

func (e *blockedDestinationError) Is(target error) bool { return target == errBlockedDestination }

func (e *blockedDestinationError) Unwrap() error { return errBlockedDestination }

type networkFailureError struct {
	err error
}

func (e *networkFailureError) Error() string {
	if e.err == nil {
		return "artwork: network failure"
	}
	return "artwork: network failure: " + e.err.Error()
}

func (e *networkFailureError) Is(target error) bool { return target == errNetworkFailure }

func (e *networkFailureError) Unwrap() error {
	if e.err == nil {
		return errNetworkFailure
	}
	return e.err
}

// specialPurposePrefixes are reserved, documentation, benchmarking and
// translation ranges rejected in addition to netip's helper predicates.
var specialPurposePrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::ffff:0:0/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

// publicAddress reports whether addr is a globally routable unicast address
// that is safe for outbound artwork requests. Private, loopback, link-local,
// carrier-grade NAT, multicast, unspecified, reserved and mapped addresses are
// all rejected.
func publicAddress(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" || addr.Is4In6() {
		return false
	}
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsMulticast() ||
		!addr.IsGlobalUnicast() {
		return false
	}
	for _, prefix := range specialPurposePrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func guardedDialer(fetchCtx context.Context, deps remoteDeps) func(context.Context, string, string) (net.Conn, error) {
	return func(dialCtx context.Context, network, addr string) (net.Conn, error) {
		ctx := fetchCtx
		if ctx == nil {
			ctx = dialCtx
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, &blockedDestinationError{why: "malformed authority"}
		}
		if port == "" {
			port = "443"
		}
		if port != "443" {
			return nil, &blockedDestinationError{why: "non-default port"}
		}
		var addrs []netip.Addr
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			if ip.Zone() != "" {
				return nil, &blockedDestinationError{why: "IPv6 zone"}
			}
			if ip.Is4In6() {
				return nil, &blockedDestinationError{addr: ip}
			}
			addrs = []netip.Addr{ip}
		} else {
			if deps.lookup == nil {
				return nil, &networkFailureError{err: errors.New("missing resolver")}
			}
			resolved, lookupErr := deps.lookup(ctx, host)
			if lookupErr != nil {
				return nil, &networkFailureError{err: lookupErr}
			}
			addrs = make([]netip.Addr, 0, len(resolved))
			for _, addr := range resolved {
				if addr.Is4In6() {
					addr = addr.Unmap()
				}
				addrs = append(addrs, addr)
			}
		}
		if len(addrs) == 0 {
			return nil, &networkFailureError{err: errors.New("no addresses")}
		}
		approved := make([]netip.Addr, 0, len(addrs))
		for _, candidate := range addrs {
			if !candidate.IsValid() || candidate.Zone() != "" || !publicAddress(candidate) {
				return nil, &blockedDestinationError{addr: candidate}
			}
			approved = append(approved, candidate)
		}
		attempts := len(approved)
		if attempts > maxDialAttempts {
			attempts = maxDialAttempts
		}
		var lastErr error
		for attempt := 0; attempt < attempts; attempt++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			ip := approved[attempt]
			conn, dialErr := deps.dial(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
			if errors.Is(dialErr, context.Canceled) || errors.Is(dialErr, context.DeadlineExceeded) {
				return nil, dialErr
			}
		}
		return nil, &networkFailureError{err: lastErr}
	}
}

// dialPublic resolves hostname with DNS validated at dial time for every
// candidate and connects to a previously approved numeric address only.
func dialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	return guardedDialer(ctx, publicDialDeps)(ctx, network, addr)
}

// checkRedirect enforces the HTTPS-only, bounded redirect policy and rebuilds
// headers from a small allowlist at every hop.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return &httpStatusError{code: http.StatusLoopDetected}
	}
	if req == nil || req.URL == nil {
		return &blockedDestinationError{why: "missing redirect URL"}
	}
	normalized, ok := NormalizeURI(req.URL.String())
	if !ok || !isRemoteURI(normalized) {
		return &blockedDestinationError{why: "redirect destination"}
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return &blockedDestinationError{why: "redirect destination"}
	}
	req.URL = parsed
	req.Host = ""
	req.RequestURI = ""
	headers := make(http.Header)
	headers.Set("Accept", "image/*")
	headers.Set("User-Agent", "obar-artwork/1.0")
	req.Header = headers
	req.Close = true
	return nil
}

func newRemoteTransport(fetchCtx context.Context, deps remoteDeps) *http.Transport {
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            guardedDialer(fetchCtx, deps),
		DisableKeepAlives:      true,
		DisableCompression:     true,
		ForceAttemptHTTP2:      false,
		TLSHandshakeTimeout:    tlsHandshakeTimeout,
		ResponseHeaderTimeout:  responseHeaderTimeout,
		MaxResponseHeaderBytes: maxResponseHeaderBytes,
		TLSClientConfig:        deps.tls,
	}
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	transport.Protocols = &protocols
	if deps.transportHook != nil {
		deps.transportHook(transport)
	}
	return transport
}

func fetchHTTPS(ctx context.Context, uri string) ([]byte, error) {
	return fetchHTTPSWithDeps(ctx, uri, defaultRemoteDeps)
}

func fetchHTTPSWithDeps(ctx context.Context, uri string, deps remoteDeps) ([]byte, error) {
	normalized, ok := NormalizeURI(uri)
	if !ok || !isRemoteURI(normalized) {
		return nil, errUnsupported
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()

	transport := newRemoteTransport(fetchCtx, deps)
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: checkRedirect,
		Jar:           nil,
	}
	request, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, normalized, nil)
	if err != nil {
		return nil, errUnsupported
	}
	request.Close = true
	request.Header.Set("Accept", "image/*")
	request.Header.Set("User-Agent", "obar-artwork/1.0")

	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, &networkFailureError{err: context.DeadlineExceeded}
		}
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		var retryAfter time.Duration
		if response.StatusCode == http.StatusTooManyRequests {
			retryAfter = parseRetryAfter(response.Header.Get("Retry-After"))
		}
		return nil, &httpStatusError{code: response.StatusCode, retryAfter: retryAfter}
	}
	if response.ContentLength > maxRemoteBytes {
		return nil, errTooLarge
	}
	if encoding := strings.ToLower(strings.TrimSpace(response.Header.Get("Content-Encoding"))); encoding != "" && encoding != "identity" {
		return nil, errInvalidResponse
	}
	if contentType := strings.TrimSpace(response.Header.Get("Content-Type")); contentType != "" {
		mediaType, _, parseErr := mime.ParseMediaType(contentType)
		if parseErr != nil {
			return nil, errInvalidResponse
		}
		mediaType = strings.ToLower(mediaType)
		if mediaType != "application/octet-stream" && !strings.HasPrefix(mediaType, "image/") {
			return nil, errInvalidResponse
		}
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, maxRemoteBytes+1))
	if readErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(readErr, context.DeadlineExceeded) || errors.Is(readErr, context.Canceled) {
			return nil, &networkFailureError{err: readErr}
		}
		return nil, &networkFailureError{err: readErr}
	}
	if len(data) > maxRemoteBytes {
		return nil, errTooLarge
	}
	if len(data) == 0 {
		return nil, errInvalidResponse
	}
	return data, nil
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		duration := time.Duration(seconds) * time.Second
		if duration > 5*time.Minute {
			duration = 5 * time.Minute
		}
		return duration
	}
	if when, err := http.ParseTime(value); err == nil {
		duration := time.Until(when)
		if duration <= 0 {
			return 0
		}
		if duration > 5*time.Minute {
			duration = 5 * time.Minute
		}
		return duration
	}
	return 0
}
