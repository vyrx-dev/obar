// Package github is a client for the optional GitHub CLI. It runs `gh api`
// through exec.CommandContext, parses only the fields the bar draws and never
// reads, passes or logs a token. All reads are GETs; the only writes are the
// explicit MarkAllRead PUT and the per-thread MarkThreadRead PATCH. The token
// stays inside gh's own credential store.
package github

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrNoCLI reports that the gh binary is not on PATH.
	ErrNoCLI = errors.New("gh is not installed")
)

const (
	// notificationsTimeout bounds one notifications poll, including page
	// follow-ups.
	notificationsTimeout = 30 * time.Second
	// profileTimeout bounds the followers or stars read.
	profileTimeout = 15 * time.Second
	// authTimeout bounds the local `gh auth status` check.
	authTimeout = 5 * time.Second
	// maxPages keeps a runaway Link chain from spawning children forever.
	maxPages = 5
	// maxCommandOutputBytes bounds one gh api reply, so a runaway response
	// cannot exhaust memory.
	maxCommandOutputBytes = 4 << 20
	// maxCommandStderrBytes bounds diagnostics; gh's errors are classified by
	// exit code and status, never by their text.
	maxCommandStderrBytes = 64 << 10
	// commandWaitDelay bounds how long gh may linger after its pipes close
	// before Wait kills it, so an inherited pipe cannot hang the bar.
	commandWaitDelay = 2 * time.Second
)

type runnerFunc func(ctx context.Context, args ...string) ([]byte, error)

// Client runs gh one command at a time and keeps no credential state.
type Client struct {
	runner    runnerFunc
	commandMu sync.Mutex
}

// New returns a client that runs the gh binary found on PATH.
func New() *Client {
	return newWithRunner(runCommand)
}

func newWithRunner(runner runnerFunc) *Client {
	return &Client{runner: runner}
}

// commandBuffer is a bounded write sink. Once full it keeps draining without
// growing, and records overflow so the caller can fail instead of reading a
// truncated reply as a real one.
type commandBuffer struct {
	limit    int
	buf      bytes.Buffer
	overflow bool
}

func (b *commandBuffer) Write(p []byte) (int, error) {
	if b.overflow {
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.limit {
		b.overflow = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *commandBuffer) Bytes() []byte { return b.buf.Bytes() }

func runCommand(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.WaitDelay = commandWaitDelay
	stdout := &commandBuffer{limit: maxCommandOutputBytes}
	stderr := &commandBuffer{limit: maxCommandStderrBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if stdout.overflow {
		return nil, errors.New("gh api output over the size cap")
	}
	return stdout.Bytes(), err
}

// Available reports whether gh is on PATH.
func (c *Client) Available() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

// Authenticated reports whether gh already has a usable account. It runs the
// local `gh auth status` command and reads only its exit code, so the token
// prefix the command prints on older versions is never captured or logged.
func (c *Client) Authenticated(ctx context.Context) bool {
	c.commandMu.Lock()
	defer c.commandMu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	_, err := c.runner(callCtx, "auth", "status")
	return err == nil
}

// apiResponse is one `gh api -i` reply: the status line, headers and body.
type apiResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

// call runs one gh api request with the given timeout and returns a 2xx or 304
// response. Any other status becomes a classified Failure.
func (c *Client) call(ctx context.Context, timeout time.Duration, args ...string) (apiResponse, error) {
	c.commandMu.Lock()
	defer c.commandMu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	output, err := c.runner(callCtx, args...)
	response, parseErr := parseResponse(output)
	if parseErr == nil {
		if response.Status == http.StatusNotModified {
			return response, nil
		}
		if response.Status >= 200 && response.Status < 300 {
			return response, nil
		}
		failure := Failure{Kind: classifyStatus(response), Status: response.Status}
		if failure.Kind == KindRateLimit {
			failure.Reset = parseRateLimitReset(response.Header)
		}
		return response, failure
	}

	if callCtx.Err() != nil {
		return apiResponse{}, Failure{Kind: KindTimeout}
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return apiResponse{}, Failure{Kind: KindUnavailable}
		}
		return apiResponse{}, Failure{Kind: KindOther}
	}
	return apiResponse{}, Failure{Kind: KindDecode}
}

// classifyStatus maps an HTTP error status to the card's failure classes. A
// 403 carrying a valid Retry-After (secondary rate limit) or an exhausted
// X-RateLimit-Remaining is a rate limit, not a missing scope.
func classifyStatus(response apiResponse) FailureKind {
	switch response.Status {
	case http.StatusUnauthorized:
		return KindAuth
	case http.StatusTooManyRequests:
		return KindRateLimit
	case http.StatusForbidden:
		if _, ok := parseRetryAfter(response.Header, time.Now()); ok {
			return KindRateLimit
		}
		if strings.TrimSpace(response.Header.Get("X-RateLimit-Remaining")) == "0" {
			return KindRateLimit
		}
		return KindScope
	default:
		return KindOther
	}
}

// parseResponse splits `gh api -i` output into headers and body. gh exits
// non-zero for 304 and error statuses, so the body is parsed even when the
// command reports an error.
func parseResponse(data []byte) (apiResponse, error) {
	headerEnd := bytes.Index(data, []byte("\r\n\r\n"))
	separator := 4
	if headerEnd < 0 {
		headerEnd = bytes.Index(data, []byte("\n\n"))
		separator = 2
	}
	if headerEnd < 0 {
		return apiResponse{}, errors.New("response has no header block")
	}

	lines := strings.Split(strings.ReplaceAll(string(data[:headerEnd]), "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return apiResponse{}, errors.New("response has no status line")
	}
	status, ok := parseStatusLine(lines[0])
	if !ok {
		return apiResponse{}, errors.New("response has no status line")
	}

	header := make(http.Header)
	for _, line := range lines[1:] {
		name, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
	}

	bodyStart := headerEnd + separator
	if bodyStart > len(data) {
		bodyStart = len(data)
	}
	return apiResponse{Status: status, Header: header, Body: data[bodyStart:]}, nil
}

// parseRateLimitReset derives the next allowed request time. A secondary rate
// limit's Retry-After header wins over the primary X-RateLimit-Reset value; a
// missing or malformed value is zero and the caller falls back to a short
// local backoff.
func parseRateLimitReset(header http.Header) time.Time {
	now := time.Now()
	if reset, ok := parseRetryAfter(header, now); ok {
		return reset
	}
	raw := strings.TrimSpace(header.Get("X-RateLimit-Reset"))
	if raw == "" {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

// parseRetryAfter reads the secondary rate-limit hint as either integer delay
// seconds or an RFC1123 HTTP-date. A syntactically valid header is reported
// even when the date has already passed, so the caller can still classify the
// response as a rate limit.
func parseRetryAfter(header http.Header, now time.Time) (time.Time, bool) {
	raw := strings.TrimSpace(header.Get("Retry-After"))
	if raw == "" {
		return time.Time{}, false
	}
	if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if seconds < 0 {
			return time.Time{}, false
		}
		return now.Add(time.Duration(seconds) * time.Second), true
	}
	if when, err := http.ParseTime(raw); err == nil {
		return when, true
	}
	return time.Time{}, false
}

func parseStatusLine(line string) (int, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/") {
		return 0, false
	}
	status, err := strconv.Atoi(fields[1])
	if err != nil || status < 100 || status > 599 {
		return 0, false
	}
	return status, true
}

// nextLink returns the rel="next" URL from a Link header, if any.
func nextLink(header http.Header) string {
	for _, value := range header.Values("Link") {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if !strings.Contains(part, `rel="next"`) {
				continue
			}
			start := strings.IndexByte(part, '<')
			end := strings.IndexByte(part, '>')
			if start < 0 || end <= start {
				continue
			}
			return part[start+1 : end]
		}
	}
	return ""
}

// getArgs builds the GET request form used by every read in this package.
func getArgs(endpoint string) []string {
	return []string{"api", "-i", "--method", "GET", endpoint}
}

// MarkAllRead marks every notification read with one PUT. It runs only from the
// card's explicit tick button.
func (c *Client) MarkAllRead(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, notificationsTimeout)
	defer cancel()
	_, err := c.call(ctx, notificationsTimeout, "api", "-i", "--method", "PUT", "notifications")
	return err
}

// MarkThreadRead marks one notification thread read with a PATCH. The thread id
// is validated as a numeric segment before any gh call, so a crafted row id can
// never steer the request to another endpoint.
func (c *Client) MarkThreadRead(ctx context.Context, threadID string) error {
	if !numericSegment(threadID) {
		return Failure{Kind: KindDecode}
	}
	ctx, cancel := context.WithTimeout(ctx, notificationsTimeout)
	defer cancel()
	_, err := c.call(ctx, notificationsTimeout, "api", "-i", "--method", "PATCH", "notifications/threads/"+threadID)
	return err
}
