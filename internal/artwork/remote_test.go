package artwork

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const testWebPBase64 = "UklGRjoAAABXRUJQVlA4IC4AAADQAQCdASoEAAQAAgA0JaACdLoB+AADsAD+xO//mwK5rn6W//Z3fozfp3f3vgAA"

func testWebP(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(testWebPBase64)
	if err != nil {
		t.Fatalf("decode test webp: %v", err)
	}
	return data
}

func pngBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 0x80, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0x40, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngHeaderOnly builds a valid PNG signature+IHDR declaring enormous dimensions
// without downloading an equally enormous body. DecodeConfig accepts this and
// the preflight cap must reject it before Decode allocates pixels.
func pngHeaderOnly(width, height uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	chunk := make([]byte, 13)
	binary.BigEndian.PutUint32(chunk[0:4], width)
	binary.BigEndian.PutUint32(chunk[4:8], height)
	chunk[8] = 8 // bit depth
	chunk[9] = 2 // truecolor
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(chunk)))
	out.Write(length[:])
	out.WriteString("IHDR")
	out.Write(chunk)
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(chunk)
	var crcBytes [4]byte
	binary.BigEndian.PutUint32(crcBytes[:], crc.Sum32())
	out.Write(crcBytes[:])
	return out.Bytes()
}

type testHTTPSFixture struct {
	server    *httptest.Server
	deps      remoteDeps
	mu        sync.Mutex
	addresses []string
	headers   []http.Header
}

func newTestHTTPSFixture(t *testing.T, handler http.Handler) *testHTTPSFixture {
	t.Helper()
	fixture := &testHTTPSFixture{}
	fixture.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.mu.Lock()
		fixture.headers = append(fixture.headers, r.Header.Clone())
		fixture.mu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(fixture.server.Close)
	pool := x509.NewCertPool()
	pool.AddCert(fixture.server.Certificate())
	fixture.deps = remoteDeps{
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			if host != "example.com" && host != "cdn.example.com" {
				return nil, &net.DNSError{Err: "unexpected host", Name: host, IsNotFound: true}
			}
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		},
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			fixture.mu.Lock()
			fixture.addresses = append(fixture.addresses, addr)
			fixture.mu.Unlock()
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, fixture.server.Listener.Addr().String())
		},
		tls: &tls.Config{RootCAs: pool},
	}
	return fixture
}

func (f *testHTTPSFixture) dialed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.addresses...)
}

func TestFetchHTTPSSuccessImageTypesAndNumericDial(t *testing.T) {
	webp := testWebP(t)
	pngData := pngBytes(t, 32, 24)
	jpegData := jpegBytes(t, 32, 24)
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		case "/cover.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegData)
		case "/cover.webp":
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write(webp)
		case "/octet":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(pngData)
		case "/html":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		case "/declared-html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html></html>"))
		case "/encoded":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	}))

	for _, path := range []string{"/cover.png", "/cover.jpg", "/cover.webp", "/octet"} {
		data, err := fetchHTTPSWithDeps(context.Background(), "https://example.com"+path, fixture.deps)
		if err != nil {
			t.Fatalf("fetch %s: %v", path, err)
		}
		if len(data) == 0 {
			t.Fatalf("fetch %s returned no bytes", path)
		}
	}
	// WebP decodes through the shared pipeline, including the remote flag.
	cover, err := decodeThumbnail(context.Background(), webp, 96, true)
	if err != nil || cover == nil || cover.Bounds().Dx() != 96 || cover.Bounds().Dy() != 96 {
		t.Fatalf("WebP decode = %v, %v", cover, err)
	}
	// HTML masquerading as an image passes byte fetch but fails decode.
	htmlData, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/html", fixture.deps)
	if err != nil {
		t.Fatalf("html-as-png fetch error = %v", err)
	}
	if _, err := decodeThumbnail(context.Background(), htmlData, 96, true); !errors.Is(err, errInvalidImage) {
		t.Fatalf("html-as-png decode error = %v, want invalid image", err)
	}
	// Declared text/html and unsupported Content-Encoding are rejected.
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/declared-html", fixture.deps); !errors.Is(err, errInvalidResponse) {
		t.Fatalf("declared html error = %v, want invalid response", err)
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/encoded", fixture.deps); !errors.Is(err, errInvalidResponse) {
		t.Fatalf("content-encoding error = %v, want invalid response", err)
	}
	// Guarded dialing always dials the approved numeric address.
	for _, addr := range fixture.dialed() {
		if !strings.HasPrefix(addr, "93.184.216.34:") {
			t.Fatalf("dialed %q, want numeric approved IP", addr)
		}
	}
	if len(fixture.dialed()) == 0 {
		t.Fatal("fixture never dialed")
	}
}

func TestFetchHTTPSResponseCapsAndMalformedImages(t *testing.T) {
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/declared":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", strconv.Itoa(maxSourceBytes+1))
			w.WriteHeader(http.StatusOK)
		case "/chunked":
			w.Header().Set("Content-Type", "image/png")
			chunk := bytes.Repeat([]byte{0x41}, 64*1024)
			for i := 0; i < 40; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/declared", fixture.deps); !errors.Is(err, errTooLarge) {
		t.Fatalf("declared oversized error = %v, want errTooLarge", err)
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/chunked", fixture.deps); !errors.Is(err, errTooLarge) {
		t.Fatalf("chunked oversized error = %v, want errTooLarge", err)
	}

	// Tiny compressed image with huge declared dimensions is rejected during
	// preflight for both remote (4096 px / 4 MP) and local (16 MP) limits.
	unit := pngHeaderOnly(5000, 5000)
	if _, err := decodeThumbnail(context.Background(), unit, 96, true); !errors.Is(err, errTooLarge) {
		t.Fatalf("oversized remote dimension error = %v, want errTooLarge", err)
	}
	if _, err := decodeThumbnail(context.Background(), unit, 96, false); !errors.Is(err, errTooLarge) {
		t.Fatalf("oversized local pixel error = %v, want errTooLarge", err)
	}
	if _, err := decodeThumbnail(context.Background(), pngHeaderOnly(3000, 2000), 96, true); !errors.Is(err, errTooLarge) {
		t.Fatalf("oversized remote pixels error = %v, want errTooLarge", err)
	}
	// Malformed and truncated encoded data fail closed.
	for name, data := range map[string][]byte{
		"malformed webp": []byte("RIFF0000WEBPbad"),
		"truncated png":  pngBytes(t, 32, 32)[:30],
		"truncated webp": testWebP(t)[:20],
		"not an image":   []byte("plain text"),
	} {
		if cover, err := decodeThumbnail(context.Background(), data, 96, true); err == nil || cover != nil {
			t.Fatalf("%s decoded unexpectedly: %v %v", name, cover, err)
		}
	}
}

func TestFetchHTTPSRedirectPolicyAndSensitiveHeaders(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	var observedHeaders []http.Header
	var mu sync.Mutex
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/r1":
			http.Redirect(w, r, "https://example.com/r2", http.StatusFound)
		case "/r2":
			http.Redirect(w, r, "https://cdn.example.com/r3", http.StatusFound)
		case "/r3":
			http.Redirect(w, r, "https://example.com/cover.png", http.StatusFound)
		case "/too0":
			http.Redirect(w, r, "https://example.com/too1", http.StatusFound)
		case "/too1":
			http.Redirect(w, r, "https://example.com/too2", http.StatusFound)
		case "/too2":
			http.Redirect(w, r, "https://example.com/too3", http.StatusFound)
		case "/too3":
			http.Redirect(w, r, "https://example.com/cover.png", http.StatusFound)
		case "/downgrade":
			http.Redirect(w, r, "http://example.com/cover.png", http.StatusFound)
		case "/private":
			http.Redirect(w, r, "https://10.0.0.1/cover.png", http.StatusFound)
		case "/headers":
			http.Redirect(w, r, "https://cdn.example.com/headers-check", http.StatusFound)
		case "/headers-check":
			mu.Lock()
			observedHeaders = append(observedHeaders, r.Header.Clone())
			mu.Unlock()
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	}))
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/r1", fixture.deps); err != nil {
		t.Fatalf("three redirects rejected: %v", err)
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/too0", fixture.deps); err == nil {
		t.Fatal("fourth redirect accepted")
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/downgrade", fixture.deps); err == nil {
		t.Fatal("HTTPS downgrade redirect accepted")
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/private", fixture.deps); !errors.Is(err, errBlockedDestination) {
		t.Fatalf("private redirect error = %v, want blocked destination", err)
	}
	for _, addr := range fixture.dialed() {
		if strings.HasPrefix(addr, "10.0.0.1") {
			t.Fatalf("private redirect reached the dialer: %q", addr)
		}
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/headers", fixture.deps); err != nil {
		t.Fatalf("header redirect fetch: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(observedHeaders) == 0 {
		t.Fatal("redirected request never arrived")
	}
	for _, forbidden := range []string{"Authorization", "Cookie", "Proxy-Authorization", "Referer"} {
		if got := observedHeaders[0].Get(forbidden); got != "" {
			t.Fatalf("redirected request carried %s=%q", forbidden, got)
		}
	}

	// checkRedirect rebuilds headers from the allowlist on every hop.
	via := []*http.Request{{}}
	next, _ := http.NewRequest(http.MethodGet, "https://example.com/next", nil)
	next.Header.Set("Authorization", "secret")
	next.Header.Set("Cookie", "a=b")
	next.Header.Set("Proxy-Authorization", "proxy")
	next.Header.Set("Referer", "https://referrer")
	next.Header.Set("X-Custom", "drop")
	if err := checkRedirect(next, via); err != nil {
		t.Fatalf("checkRedirect: %v", err)
	}
	for _, key := range []string{"Authorization", "Cookie", "Proxy-Authorization", "Referer", "X-Custom"} {
		if next.Header.Get(key) != "" {
			t.Fatalf("checkRedirect kept %s", key)
		}
	}
	if next.Header.Get("Accept") == "" {
		t.Fatal("checkRedirect dropped Accept allowlist header")
	}
	if !strings.HasPrefix(next.URL.String(), "https://example.com/") {
		t.Fatalf("checkRedirect URL = %q", next.URL)
	}
}

func TestFetchHTTPSMixedDNSAndSSRFClassification(t *testing.T) {
	// Mixed public/private DNS answers are rejected conservatively before dial.
	dialed := false
	lookupCalls := 0
	deps := remoteDeps{
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			lookupCalls++
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("10.0.0.5")}, nil
		},
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("must not dial")
		},
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/cover.png", deps); !errors.Is(err, errBlockedDestination) {
		t.Fatalf("mixed DNS error = %v, want blocked destination", err)
	}
	if dialed || lookupCalls != 1 {
		t.Fatalf("mixed DNS dialed=%v lookup=%d", dialed, lookupCalls)
	}
	// A resolver returning a public IPv4-mapped answer is canonicalized and
	// dialed as the numeric IPv4 address.
	var gotAddr string
	deps = remoteDeps{
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("::ffff:93.184.216.34")}, nil
		},
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			gotAddr = addr
			return nil, errors.New("dial stop")
		},
	}
	_, _ = fetchHTTPSWithDeps(context.Background(), "https://example.com/a.png", deps)
	if gotAddr != "93.184.216.34:443" {
		t.Fatalf("mapped DNS dial addr = %q, want 93.184.216.34:443", gotAddr)
	}
	// Explicit mapped IPv6 literal is rejected at dial time.
	dialed = false
	deps.lookup = nil
	deps.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed = true
		return nil, errors.New("must not dial")
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://[::ffff:93.184.216.34]/a.png", deps); !errors.Is(err, errBlockedDestination) {
		t.Fatalf("mapped literal error = %v, want blocked", err)
	}
	if dialed {
		t.Fatal("mapped literal reached dialer")
	}

	for _, tc := range []struct {
		addr string
		ok   bool
	}{
		{"93.184.216.34", true},
		{"8.8.8.8", true},
		{"2606:2800:220:1:248:1893:25c8:1946", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"100.64.0.1", false},
		{"169.254.169.254", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"255.255.255.255", false},
		{"192.0.2.1", false},
		{"198.18.0.1", false},
		{"::1", false},
		{"::", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"ff02::1", false},
		{"::ffff:127.0.0.1", false},
		{"2001:db8::1", false},
	} {
		addr := netip.MustParseAddr(tc.addr)
		if got := publicAddress(addr); got != tc.ok {
			t.Fatalf("publicAddress(%s) = %v, want %v", tc.addr, got, tc.ok)
		}
	}
}

func TestFetchHTTPSContextCancellationAndTLSValidation(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
	}))
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := fetchHTTPSWithDeps(ctx, "https://example.com/block", fixture.deps)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("request never reached handler")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled fetch error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled fetch did not return promptly")
	}

	// Cancellation during DNS resolution also returns promptly.
	lookupBlocked := make(chan struct{})
	deps := remoteDeps{
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			close(lookupBlocked)
			<-ctx.Done()
			return nil, ctx.Err()
		},
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return nil, errors.New("must not dial")
		},
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan error, 1)
	go func() {
		_, err := fetchHTTPSWithDeps(ctx2, "https://example.com/dns", deps)
		done2 <- err
	}()
	select {
	case <-lookupBlocked:
	case <-time.After(time.Second):
		t.Fatal("lookup not called")
	}
	cancel2()
	select {
	case err := <-done2:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled lookup error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled lookup did not return promptly")
	}

	// Invalid certificate (untrusted test cert) fails TLS verification.
	badTrust := fixture.deps
	badTrust.tls = &tls.Config{}
	badTrust.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, fixture.server.Listener.Addr().String())
	}
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/cert", badTrust); err == nil {
		t.Fatal("untrusted TLS certificate was accepted")
	}
}

func TestTLSProviderHeadersAndStatusRetryAfter(t *testing.T) {
	var retryAfter string
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/429":
			retryAfter = "7"
			w.Header().Set("Retry-After", retryAfter)
			w.WriteHeader(http.StatusTooManyRequests)
		case "/429-huge":
			w.Header().Set("Retry-After", "9223372036")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/404":
			w.WriteHeader(http.StatusNotFound)
		case "/500":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	_, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/429", fixture.deps)
	var status *httpStatusError
	if !errors.As(err, &status) || status.code != 429 {
		t.Fatalf("429 error = %v", err)
	}
	if cooldown, network := classifyArtFailure(err); cooldown != 7*time.Second || network {
		t.Fatalf("429 Retry-After cooldown = %v network=%v", cooldown, network)
	}
	_, err = fetchHTTPSWithDeps(context.Background(), "https://example.com/429-huge", fixture.deps)
	if cooldown, network := classifyArtFailure(err); cooldown != 5*time.Minute || network {
		t.Fatalf("huge 429 Retry-After cooldown = %v network=%v err=%v", cooldown, network, err)
	}
	_, err = fetchHTTPSWithDeps(context.Background(), "https://example.com/404", fixture.deps)
	if cooldown, network := classifyArtFailure(err); cooldown != 5*time.Minute || network {
		t.Fatalf("404 cooldown = %v network=%v err=%v", cooldown, network, err)
	}
	_, err = fetchHTTPSWithDeps(context.Background(), "https://example.com/500", fixture.deps)
	if cooldown, network := classifyArtFailure(err); cooldown != 30*time.Second || network {
		t.Fatalf("500 cooldown = %v network=%v err=%v", cooldown, network, err)
	}
	_, _ = fetchHTTPSWithDeps(context.Background(), "https://[::1]/x", fixture.deps)
}

func TestParseRetryAfterClampsSecondsBeforeMultiplication(t *testing.T) {
	max := 5 * time.Minute
	for _, value := range []string{"300", "301", "9223372036", "9223372036854775807", "99999999999999999999"} {
		got := parseRetryAfter(value)
		if value == "99999999999999999999" {
			if got != 0 {
				t.Fatalf("parseRetryAfter(%q) = %v, want 0 for non-int overflow", value, got)
			}
			continue
		}
		if got != max {
			t.Fatalf("parseRetryAfter(%q) = %v, want clamped %v", value, got, max)
		}
	}
	if got := parseRetryAfter("7"); got != 7*time.Second {
		t.Fatalf("parseRetryAfter(7) = %v, want 7s", got)
	}
	if got := parseRetryAfter("0"); got != 0 {
		t.Fatalf("parseRetryAfter(0) = %v, want 0", got)
	}
}

func TestRepeatedTLSCancelAndFetchReturnsFDsToBaseline(t *testing.T) {
	pngData := pngBytes(t, 16, 16)
	entered := make(chan struct{}, 1)
	fixture := newTestHTTPSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		case "/slow":
			select {
			case entered <- struct{}{}:
			default:
			}
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	countFDs := func() int {
		entries, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Skipf("cannot inspect /proc/self/fd: %v", err)
		}
		return len(entries)
	}
	// Warm the test server and TLS client once before taking the baseline.
	if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/cover.png", fixture.deps); err != nil {
		t.Fatalf("warm fetch: %v", err)
	}
	baseline := countFDs()
	for i := 0; i < 8; i++ {
		if _, err := fetchHTTPSWithDeps(context.Background(), "https://example.com/cover.png", fixture.deps); err != nil {
			t.Fatalf("repeat fetch %d: %v", i, err)
		}
	}
	for i := 0; i < 6; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, err := fetchHTTPSWithDeps(ctx, "https://example.com/slow", fixture.deps)
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("slow request did not reach handler")
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				cancel()
				t.Fatalf("cancelled request %d error = %v, want context.Canceled", i, err)
			}
		case <-time.After(time.Second):
			cancel()
			t.Fatal("cancelled request did not return")
		}
	}
	deadline := time.Now().Add(time.Second)
	for {
		if count := countFDs(); count <= baseline {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("open FDs after repeated fetch/cancel = %d, baseline %d", countFDs(), baseline)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Repeated loader Cancel/Release calls with no work are harmless.
	loader := NewLoader()
	for i := 0; i < 10; i++ {
		loader.Cancel()
		loader.Release()
	}
}
