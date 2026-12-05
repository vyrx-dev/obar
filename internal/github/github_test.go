package github

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func response(status int, headers map[string]string, body []byte) []byte {
	text := fmt.Sprintf("HTTP/2.0 %d %s\r\n", status, statusText(status))
	for name, value := range headers {
		text += name + ": " + value + "\r\n"
	}
	text += "\r\n"
	return append([]byte(text), body...)
}

func statusText(status int) string {
	switch status {
	case 200:
		return "OK"
	case 304:
		return "Not Modified"
	case 401:
		return "Unauthorized"
	case 403:
		return "Forbidden"
	case 429:
		return "Too Many Requests"
	case 500:
		return "Internal Server Error"
	default:
		return "Status"
	}
}

func TestNotificationsParsesUnreadAndDerivesWebURLs(t *testing.T) {
	var seen [][]string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		seen = append(seen, args)
		return response(200, map[string]string{
			"ETag":          `W/"abc"`,
			"Last-Modified": "Fri, 05 Dec 2026 10:00:00 GMT",
		}, fixture(t, "notifications_page1.json")), nil
	})

	result, err := client.Notifications(context.Background(), Condition{})
	if err != nil {
		t.Fatalf("Notifications() = %v", err)
	}
	if len(seen) != 1 || strings.Join(seen[0], " ") != "api -i --method GET notifications?all=true&per_page=100" {
		t.Fatalf("args = %v", seen)
	}
	if result.NotModified || result.ETag != `W/"abc"` || result.LastModified == "" {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Threads) != 5 {
		t.Fatalf("threads = %d, want 5 (4 unread + 1 read)", len(result.Threads))
	}
	want := []struct {
		id, url string
	}{
		{"101", "https://github.com/vyrx-dev/obar/pull/88"},
		{"102", "https://github.com/vyrx-dev/obar/issues/72"},
		{"103", "https://github.com/jackyzha0/quartz/releases"},
		{"104", "https://github.com/vyrx-dev/tarang"},
	}
	for index, expected := range want {
		thread := result.Threads[index]
		if thread.ID != expected.id || thread.URL != expected.url {
			t.Fatalf("thread %d = %+v, want id %s url %s", index, thread, expected.id, expected.url)
		}
	}
	if result.Threads[0].Reason != "review_requested" || result.Threads[0].Repo != "vyrx-dev/obar" {
		t.Fatalf("first thread = %+v", result.Threads[0])
	}
}

func TestNotificationsETagReturnsCached(t *testing.T) {
	call := 0
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		call++
		if call == 1 {
			return response(200, map[string]string{"ETag": `W/"abc"`}, fixture(t, "notifications_page1.json")), nil
		}
		if !containsArg(args, `If-None-Match: W/"abc"`) {
			t.Fatalf("second call args = %v, want If-None-Match", args)
		}
		// A real 304 makes gh exit non-zero; the parsed headers still win.
		return response(304, nil, nil), errors.New("exit status 1")
	})

	first, err := client.Notifications(context.Background(), Condition{})
	if err != nil || first.ETag == "" {
		t.Fatalf("first Notifications() = %+v, %v", first, err)
	}
	second, err := client.Notifications(context.Background(), Condition{ETag: first.ETag})
	if err != nil {
		t.Fatalf("second Notifications() = %v", err)
	}
	if !second.NotModified || second.Threads != nil {
		t.Fatalf("second result = %+v, want an unchanged sentinel", second)
	}
	if call != 2 {
		t.Fatalf("calls = %d, want 2", call)
	}
}

func TestNotificationsFollowsPagination(t *testing.T) {
	var seen [][]string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		seen = append(seen, args)
		if len(seen) == 1 {
			return response(200, map[string]string{
				"Link": `<https://api.github.com/notifications?per_page=100&page=2>; rel="next"`,
			}, fixture(t, "notifications_page1.json")), nil
		}
		return response(200, nil, fixture(t, "notifications_page2.json")), nil
	})

	result, err := client.Notifications(context.Background(), Condition{})
	if err != nil {
		t.Fatalf("Notifications() = %v", err)
	}
	if len(seen) != 2 {
		t.Fatalf("calls = %d, want 2", len(seen))
	}
	if seen[1][len(seen[1])-1] != "https://api.github.com/notifications?per_page=100&page=2" {
		t.Fatalf("page 2 args = %v", seen[1])
	}
	if len(result.Threads) != 6 {
		t.Fatalf("threads = %d, want 5 + 1", len(result.Threads))
	}
	if result.Threads[5].URL != "https://github.com/vyrx-dev/obar/discussions/17" {
		t.Fatalf("last thread = %+v", result.Threads[5])
	}
}

func TestNotificationsIgnoresAForeignNextLink(t *testing.T) {
	for _, link := range []string{
		`<https://evil.example/notifications?page=2>; rel="next"`,
		`<https://api.github.com/user?page=2>; rel="next"`,
		`<http://api.github.com/notifications?page=2>; rel="next"`,
	} {
		calls := 0
		client := newWithRunner(func(_ context.Context, _ ...string) ([]byte, error) {
			calls++
			return response(200, map[string]string{"Link": link}, fixture(t, "notifications_page1.json")), nil
		})
		if _, err := client.Notifications(context.Background(), Condition{}); err != nil {
			t.Fatalf("Notifications() = %v", err)
		}
		if calls != 1 {
			t.Fatalf("link %q made %d calls, want 1", link, calls)
		}
	}
}

func TestThreadWebURL(t *testing.T) {
	tests := []struct {
		name    string
		subject string
		repo    string
		html    string
		want    string
	}{
		{"pull", "https://api.github.com/repos/o/r/pulls/12", "o/r", "https://github.com/o/r", "https://github.com/o/r/pull/12"},
		{"issue", "https://api.github.com/repos/o/r/issues/3", "o/r", "", "https://github.com/o/r/issues/3"},
		{"discussion", "https://api.github.com/repos/o/r/discussions/7", "o/r", "", "https://github.com/o/r/discussions/7"},
		{"commit", "https://api.github.com/repos/o/r/commits/abc123", "o/r", "", "https://github.com/o/r/commit/abc123"},
		{"release", "https://api.github.com/repos/o/r/releases/99", "o/r", "", "https://github.com/o/r/releases"},
		{"check suite", "https://api.github.com/repos/o/r/check-suites/5", "o/r", "", "https://github.com/o/r"},
		{"no subject", "", "o/r", "", "https://github.com/o/r"},
		{"html fallback", "", "", "https://github.com/o/r", "https://github.com/o/r"},
		{"foreign subject", "https://evil.example/repos/o/r/issues/1", "o/r", "", "https://github.com/o/r"},
		{"javascript", "javascript:alert(1)", "", "", ""},
		{"userinfo", "", "", "https://user@github.com/o/r", ""},
		{"bad repo", "https://api.github.com/repos/o/../issues/1", "../r", "https://github.com/o/r", "https://github.com/o/r"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := threadWebURL(test.subject, test.repo, test.html); got != test.want {
				t.Fatalf("threadWebURL() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "now"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{2 * 24 * time.Hour, "2d"},
		{3 * 7 * 24 * time.Hour, "3w"},
		{60 * 24 * time.Hour, "Oct 6"},
	}
	for _, test := range tests {
		if got := RelativeTime(now.Add(-test.ago), now); got != test.want {
			t.Fatalf("RelativeTime(%v) = %q, want %q", test.ago, got, test.want)
		}
	}
	if got := RelativeTime(time.Time{}, now); got != "" {
		t.Fatalf("zero time = %q, want empty", got)
	}
	if got := RelativeTime(now.Add(time.Hour), now); got != "now" {
		t.Fatalf("future time = %q, want now", got)
	}
}

func TestErrorClassification(t *testing.T) {
	tests := []struct {
		name   string
		output []byte
		want   FailureKind
		status int
	}{
		{"unauthorized", response(401, nil, nil), KindAuth, 401},
		{"rate limited", response(403, map[string]string{"X-RateLimit-Remaining": "0"}, nil), KindRateLimit, 403},
		{"scope", response(403, map[string]string{"X-RateLimit-Remaining": "42"}, nil), KindScope, 403},
		{"too many", response(429, nil, nil), KindRateLimit, 429},
		{"server", response(500, nil, nil), KindOther, 500},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := newWithRunner(func(_ context.Context, _ ...string) ([]byte, error) {
				return test.output, errors.New("exit status 1")
			})
			_, err := client.Notifications(context.Background(), Condition{})
			if got := KindOf(err); got != test.want {
				t.Fatalf("KindOf(%v) = %d, want %d", err, got, test.want)
			}
			var failure Failure
			if !errors.As(err, &failure) || failure.Status != test.status {
				t.Fatalf("failure = %#v, want status %d", err, test.status)
			}
		})
	}
}

func TestTimeoutClassification(t *testing.T) {
	client := newWithRunner(func(ctx context.Context, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.Notifications(ctx, Condition{})
	if got := KindOf(err); got != KindTimeout {
		t.Fatalf("KindOf(%v) = %d, want timeout", err, got)
	}
}

func TestMissingBinaryAndMalformedOutput(t *testing.T) {
	missing := newWithRunner(func(context.Context, ...string) ([]byte, error) {
		return nil, exec.ErrNotFound
	})
	if _, err := missing.Notifications(context.Background(), Condition{}); KindOf(err) != KindUnavailable {
		t.Fatalf("missing binary = %v", err)
	}

	malformed := newWithRunner(func(context.Context, ...string) ([]byte, error) {
		return []byte("not a response"), nil
	})
	if _, err := malformed.Notifications(context.Background(), Condition{}); KindOf(err) != KindDecode {
		t.Fatalf("malformed = %v", err)
	}
}

func TestFollowersAndStars(t *testing.T) {
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		endpoint := args[len(args)-1]
		switch {
		case endpoint == "user":
			return response(200, nil, fixture(t, "user.json")), nil
		case strings.HasPrefix(endpoint, "user/followers"):
			return response(200, nil, fixture(t, "followers.json")), nil
		case strings.HasPrefix(endpoint, "user/repos"):
			return response(200, nil, fixture(t, "repos.json")), nil
		case strings.Contains(endpoint, "/stargazers"):
			return response(200, nil, fixture(t, "stargazers.json")), nil
		default:
			t.Fatalf("unexpected endpoint %q", endpoint)
			return nil, nil
		}
	})

	followers, err := client.Followers(context.Background())
	if err != nil {
		t.Fatalf("Followers() = %v", err)
	}
	if followers.Total != 42 || strings.Join(followers.Logins, ",") != "alice,bob,carol" {
		t.Fatalf("followers = %+v", followers)
	}

	stars, err := client.Stars(context.Background())
	if err != nil {
		t.Fatalf("Stars() = %v", err)
	}
	if len(stars) != 3 {
		t.Fatalf("stars = %d, want the top 3", len(stars))
	}
	if stars[0].Repo != "vyrx-dev/tarang" || stars[0].Total != 31 ||
		len(stars[0].Recent) != 2 ||
		stars[0].Recent[0].Login != "erin" || stars[0].Recent[1].Login != "dave" {
		t.Fatalf("top star = %+v", stars[0])
	}
	if stars[1].Repo != "vyrx-dev/obar" || stars[2].Repo != "vyrx-dev/aaa" {
		t.Fatalf("star order = %+v", stars)
	}
}

func TestAvailableUsesPath(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	if New().Available() {
		t.Fatal("Available() found gh in an empty PATH")
	}
	binary := filepath.Join(directory, "gh")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	if !New().Available() {
		t.Fatal("Available() missed the shim")
	}
}

func TestAuthenticatedReadsOnlyTheExitCode(t *testing.T) {
	for _, authenticated := range []bool{true, false} {
		t.Run(fmt.Sprintf("authenticated=%v", authenticated), func(t *testing.T) {
			directory := t.TempDir()
			code := 1
			if authenticated {
				code = 0
			}
			script := fmt.Sprintf("#!/bin/sh\nprintf 'Token: gho_secret\\n'\nexit %d\n", code)
			if err := os.WriteFile(filepath.Join(directory, "gh"), []byte(script), 0o755); err != nil {
				t.Fatalf("write shim: %v", err)
			}
			t.Setenv("PATH", directory)
			if got := New().Authenticated(context.Background()); got != authenticated {
				t.Fatalf("Authenticated() = %v, want %v", got, authenticated)
			}
		})
	}
}

func TestNewRunsExactArgsAndNeverPassesAToken(t *testing.T) {
	directory := t.TempDir()
	logPath := filepath.Join(directory, "calls.log")
	t.Setenv("PATH", directory)
	t.Setenv("OBAR_GH_TEST_LOG", logPath)
	t.Setenv("GH_TOKEN", "secret-sentinel")

	script := `#!/bin/sh
{
  printf 'argv=%s\n' "$*"
} >> "$OBAR_GH_TEST_LOG"
printf 'HTTP/2.0 200 OK\r\nEtag: W/"shim"\r\n\r\n[]'
`
	if err := os.WriteFile(filepath.Join(directory, "gh"), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}

	result, err := New().Notifications(context.Background(), Condition{})
	if err != nil {
		t.Fatalf("Notifications() = %v", err)
	}
	if result.ETag != `W/"shim"` || len(result.Threads) != 0 {
		t.Fatalf("result = %+v", result)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read call log: %v", err)
	}
	if got := string(data); got != "argv=api -i --method GET notifications?all=true&per_page=100\n" {
		t.Fatalf("calls = %q", got)
	}
	if strings.Contains(string(data), "secret-sentinel") || strings.Contains(string(data), "token") {
		t.Fatalf("call log leaked credentials: %q", data)
	}
}

func TestDefaultTimeouts(t *testing.T) {
	tests := []struct {
		name  string
		run   func(*Client) error
		least time.Duration
		most  time.Duration
	}{
		{"notifications", func(c *Client) error {
			_, err := c.Notifications(context.Background(), Condition{})
			return err
		}, 25 * time.Second, 31 * time.Second},
		{"followers", func(c *Client) error {
			_, err := c.Followers(context.Background())
			return err
		}, 10 * time.Second, 16 * time.Second},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := newWithRunner(func(ctx context.Context, args ...string) ([]byte, error) {
				deadline, ok := ctx.Deadline()
				if !ok {
					return nil, errors.New("no deadline")
				}
				remaining := time.Until(deadline)
				if remaining < test.least || remaining > test.most {
					return nil, fmt.Errorf("deadline %v outside %v..%v", remaining, test.least, test.most)
				}
				body := []byte("[]")
				if args[len(args)-1] == "user" {
					body = []byte(`{"followers":0}`)
				}
				return response(200, nil, body), nil
			})
			if err := test.run(client); err != nil {
				t.Fatalf("%s = %v", test.name, err)
			}
		})
	}
}

func TestClientSerializesCommands(t *testing.T) {
	var mu sync.Mutex
	active, peak := 0, 0
	client := newWithRunner(func(context.Context, ...string) ([]byte, error) {
		mu.Lock()
		active++
		if active > peak {
			peak = active
		}
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		return response(200, nil, []byte("[]")), nil
	})

	var wait sync.WaitGroup
	for i := 0; i < 4; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, _ = client.Notifications(context.Background(), Condition{})
		}()
	}
	wait.Wait()
	if peak != 1 {
		t.Fatalf("peak concurrent gh calls = %d, want 1", peak)
	}
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

// TestLiveReadOnly exercises the real gh when explicitly enabled. It never
// prints a title, login or token, only counts and error classes, and performs
// GET requests only.
func TestLiveReadOnly(t *testing.T) {
	if os.Getenv("OBAR_GH_LIVE") != "1" {
		t.Skip("set OBAR_GH_LIVE=1 for the read-only live check")
	}
	client := New()
	if !client.Available() {
		t.Skip("gh is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if !client.Authenticated(ctx) {
		t.Skip("gh is not authenticated")
	}

	result, err := client.Notifications(ctx, Condition{})
	if err != nil {
		t.Fatalf("live Notifications() = %v (kind %d)", err, KindOf(err))
	}
	t.Logf("notifications: unread=%d etag=%v", len(result.Threads), result.ETag != "")

	if result.ETag != "" {
		second, err := client.Notifications(ctx, Condition{ETag: result.ETag, LastModified: result.LastModified})
		if err != nil {
			t.Fatalf("live conditional Notifications() = %v (kind %d)", err, KindOf(err))
		}
		t.Logf("conditional read: not-modified=%v unread=%d", second.NotModified, len(second.Threads))
	}

	followers, err := client.Followers(ctx)
	if err != nil {
		t.Fatalf("live Followers() = %v (kind %d)", err, KindOf(err))
	}
	t.Logf("followers: total=%d recent=%d", followers.Total, len(followers.Logins))

	stars, err := client.Stars(ctx)
	if err != nil {
		t.Fatalf("live Stars() = %v (kind %d)", err, KindOf(err))
	}
	t.Logf("stars: repos=%d", len(stars))
}

func TestNotificationsSendsIfModifiedSince(t *testing.T) {
	var seen []string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		seen = append(seen, args...)
		return response(304, nil, nil), errors.New("exit status 1")
	})
	result, err := client.Notifications(context.Background(), Condition{LastModified: "Fri, 05 Dec 2026 10:00:00 GMT"})
	if err != nil {
		t.Fatalf("Notifications() = %v", err)
	}
	if !result.NotModified {
		t.Fatal("304 did not report NotModified")
	}
	if !containsArg(seen, "If-Modified-Since: Fri, 05 Dec 2026 10:00:00 GMT") {
		t.Fatalf("args = %v, want If-Modified-Since", seen)
	}
}

func TestMarkAllReadSendsOnePut(t *testing.T) {
	var seen []string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		seen = append(seen, args...)
		return response(205, nil, nil), nil
	})
	if err := client.MarkAllRead(context.Background()); err != nil {
		t.Fatalf("MarkAllRead() = %v", err)
	}
	if got := strings.Join(seen, " "); got != "api -i --method PUT notifications" {
		t.Fatalf("args = %q", got)
	}
}

func TestOnlyMarkAllReadIsAWrite(t *testing.T) {
	var calls [][]string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, args)
		endpoint := args[len(args)-1]
		switch {
		case strings.HasPrefix(endpoint, "notifications"):
			return response(200, nil, []byte("[]")), nil
		case endpoint == "user":
			return response(200, nil, []byte(`{"followers":0}`)), nil
		case strings.HasPrefix(endpoint, "user/followers"):
			return response(200, nil, []byte("[]")), nil
		case strings.HasPrefix(endpoint, "user/repos"):
			return response(200, nil, []byte("[]")), nil
		default:
			return response(205, nil, nil), nil
		}
	})

	if _, err := client.Notifications(context.Background(), Condition{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Followers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stars(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := client.MarkAllRead(context.Background()); err != nil {
		t.Fatal(err)
	}

	puts := 0
	for _, args := range calls {
		method := ""
		for index, arg := range args {
			if arg == "--method" && index+1 < len(args) {
				method = args[index+1]
			}
		}
		switch method {
		case "GET":
		case "PUT":
			puts++
			if args[len(args)-1] != "notifications" {
				t.Fatalf("PUT endpoint = %q, want notifications", args[len(args)-1])
			}
		default:
			t.Fatalf("unexpected method in %v", args)
		}
	}
	if puts != 1 {
		t.Fatalf("PUT calls = %d, want exactly the mark-all-read", puts)
	}
}

func TestRateLimitResetIsParsed(t *testing.T) {
	reset := time.Now().Add(2 * time.Minute).Truncate(time.Second)
	client := newWithRunner(func(_ context.Context, _ ...string) ([]byte, error) {
		return response(403, map[string]string{
			"X-RateLimit-Remaining": "0",
			"X-RateLimit-Reset":     fmt.Sprintf("%d", reset.Unix()),
		}, nil), errors.New("exit status 1")
	})
	_, err := client.Notifications(context.Background(), Condition{})
	var failure Failure
	if !errors.As(err, &failure) || failure.Kind != KindRateLimit || !failure.Reset.Equal(reset) {
		t.Fatalf("failure = %#v, want reset %v", err, reset)
	}
}

func TestFollowersKeepsTheTotalWhenRecentsFail(t *testing.T) {
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		if args[len(args)-1] == "user" {
			return response(200, nil, []byte(`{"followers":42}`)), nil
		}
		return response(403, map[string]string{"X-RateLimit-Remaining": "42"}, nil), errors.New("exit status 1")
	})
	followers, err := client.Followers(context.Background())
	if err == nil {
		t.Fatal("Followers() hid the recent-list failure")
	}
	if followers.Total != 42 || len(followers.Logins) != 0 {
		t.Fatalf("followers = %+v, want the total without logins", followers)
	}
}

func TestMarkAllReadThroughThePathShim(t *testing.T) {
	directory := t.TempDir()
	logPath := filepath.Join(directory, "calls.log")
	t.Setenv("PATH", directory)
	t.Setenv("OBAR_GH_TEST_LOG", logPath)
	script := `#!/bin/sh
printf 'argv=%s\n' "$*" >> "$OBAR_GH_TEST_LOG"
printf 'HTTP/2.0 205 Reset Content\r\n\r\n'
`
	if err := os.WriteFile(filepath.Join(directory, "gh"), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	if err := New().MarkAllRead(context.Background()); err != nil {
		t.Fatalf("MarkAllRead() = %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "argv=api -i --method PUT notifications\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestFollowersKeepAPIReturnedOrderAcrossPages(t *testing.T) {
	var calls []string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		endpoint := args[len(args)-1]
		calls = append(calls, endpoint)
		switch {
		case endpoint == "user":
			return response(200, nil, []byte(`{"followers":102}`)), nil
		case strings.Contains(endpoint, "&page=1"):
			users := make([]string, 100)
			for index := range users {
				users[index] = fmt.Sprintf(`{"login":"user%03d"}`, index)
			}
			return response(200, nil, []byte("["+strings.Join(users, ",")+"]")), nil
		case strings.Contains(endpoint, "&page=2"):
			return response(200, nil, []byte(`[{"login":"last1"},{"login":"last2"}]`)), nil
		default:
			t.Fatalf("unexpected endpoint %q", endpoint)
			return nil, nil
		}
	})
	followers, err := client.Followers(context.Background())
	if err != nil {
		t.Fatalf("Followers() = %v", err)
	}
	if len(followers.Logins) != 102 || followers.Logins[0] != "user000" ||
		followers.Logins[99] != "user099" || followers.Logins[100] != "last1" {
		t.Fatalf("logins = %d, first %q, 100th %q", len(followers.Logins),
			followers.Logins[0], followers.Logins[99])
	}
	if len(calls) != 3 {
		t.Fatalf("calls = %v, want user + two follower pages", calls)
	}
}

func TestStarsRequestStarMediaTypeAndSortByStarredAt(t *testing.T) {
	var stargazerArgs []string
	client := newWithRunner(func(_ context.Context, args ...string) ([]byte, error) {
		endpoint := args[len(args)-1]
		switch {
		case strings.HasPrefix(endpoint, "user/repos"):
			return response(200, nil, fixture(t, "repos.json")), nil
		case strings.Contains(endpoint, "/stargazers"):
			stargazerArgs = args
			return response(200, nil, fixture(t, "stargazers.json")), nil
		default:
			t.Fatalf("unexpected endpoint %q", endpoint)
			return nil, nil
		}
	})
	stars, err := client.Stars(context.Background())
	if err != nil {
		t.Fatalf("Stars() = %v", err)
	}
	if !containsArg(stargazerArgs, "Accept: application/vnd.github.star+json") {
		t.Fatalf("stargazer args = %v, want the star media type", stargazerArgs)
	}
	if !strings.Contains(stargazerArgs[len(stargazerArgs)-1], "per_page=20") {
		t.Fatalf("stargazer endpoint = %q", stargazerArgs[len(stargazerArgs)-1])
	}
	if len(stars) != 3 || len(stars[0].Recent) != 2 {
		t.Fatalf("stars = %+v", stars)
	}
	if stars[0].Recent[0].Login != "erin" || !stars[0].Recent[0].StarredAt.After(stars[0].Recent[1].StarredAt) {
		t.Fatalf("recent order = %+v", stars[0].Recent)
	}
}
