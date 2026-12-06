package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Thread is one unread GitHub notification reduced to the fields the card
// draws. URL is always a strict https://github.com/... page or empty when no
// safe page can be derived, so the card never hands xdg-open an API URL.
type Thread struct {
	ID          string
	Repo        string
	Reason      string
	Title       string
	SubjectType string
	UpdatedAt   time.Time
	URL         string
	Unread      bool
}

// Condition carries the validators from the last successful notifications
// response. An empty condition makes an unconditional request.
type Condition struct {
	ETag         string
	LastModified string
}

// NotificationResult is one poll. NotModified means the cached threads are
// still current and Threads is nil. PollInterval is GitHub's
// X-Poll-Interval minimum, zero when the server did not send one.
type NotificationResult struct {
	Threads      []Thread
	ETag         string
	LastModified string
	PollInterval time.Duration
	NotModified  bool
}

// Notifications reads the unread notification inbox, follows Link pagination
// and honours ETag/Last-Modified. Read threads stay out of the card so the
// global clear-all can leave an honest empty state until new notifications.
func (c *Client) Notifications(ctx context.Context, condition Condition) (NotificationResult, error) {
	ctx, cancel := context.WithTimeout(ctx, notificationsTimeout)
	defer cancel()

	args := getArgs("notifications?per_page=100")
	switch {
	case condition.ETag != "":
		args = append(args, "-H", "If-None-Match: "+condition.ETag)
	case condition.LastModified != "":
		args = append(args, "-H", "If-Modified-Since: "+condition.LastModified)
	}

	response, err := c.call(ctx, notificationsTimeout, args...)
	if err != nil {
		return NotificationResult{}, err
	}
	if response.Status == 304 {
		return NotificationResult{
			NotModified:  true,
			PollInterval: parsePollInterval(response.Header),
		}, nil
	}

	result := NotificationResult{
		ETag:         response.Header.Get("ETag"),
		LastModified: response.Header.Get("Last-Modified"),
		PollInterval: parsePollInterval(response.Header),
	}
	threads, err := decodeThreads(response.Body)
	if err != nil {
		return NotificationResult{}, err
	}

	next := nextLink(response.Header)
	for page := 1; next != "" && page < maxPages; page++ {
		if !safeAPIURL(next) {
			break
		}
		response, err = c.call(ctx, notificationsTimeout, getArgs(next)...)
		if err != nil {
			return NotificationResult{}, err
		}
		if response.Status == 304 {
			break
		}
		more, err := decodeThreads(response.Body)
		if err != nil {
			return NotificationResult{}, err
		}
		threads = append(threads, more...)
		next = nextLink(response.Header)
	}

	result.Threads = mergeThreads(threads)
	return result, nil
}

// mergeThreads deduplicates the pages by thread ID, keeping the newest
// UpdatedAt for a thread that moved between pages, then sorts the whole inbox
// newest first. Per-page order alone is not enough: pagination can shift a
// thread onto two pages while the read is in flight.
func mergeThreads(threads []Thread) []Thread {
	indexByID := make(map[string]int, len(threads))
	merged := make([]Thread, 0, len(threads))
	for _, thread := range threads {
		if index, found := indexByID[thread.ID]; found {
			if thread.UpdatedAt.After(merged[index].UpdatedAt) {
				merged[index] = thread
			}
			continue
		}
		indexByID[thread.ID] = len(merged)
		merged = append(merged, thread)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].UpdatedAt.After(merged[j].UpdatedAt)
	})
	return merged
}

// parsePollInterval reads X-Poll-Interval as the positive whole seconds
// GitHub asks clients to wait between polls. Any other value is ignored.
func parsePollInterval(header http.Header) time.Duration {
	raw := strings.TrimSpace(header.Get("X-Poll-Interval"))
	if raw == "" {
		return 0
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

type wireThread struct {
	ID        string `json:"id"`
	Unread    bool   `json:"unread"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"`
	Subject   struct {
		Title string `json:"title"`
		URL   string `json:"url"`
		Type  string `json:"type"`
	} `json:"subject"`
	Repository struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
	} `json:"repository"`
}

func decodeThreads(data []byte) ([]Thread, error) {
	var wire []wireThread
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, Failure{Kind: KindDecode}
	}

	threads := make([]Thread, 0, len(wire))
	for _, source := range wire {
		if !source.Unread {
			continue
		}
		updatedAt, err := time.Parse(time.RFC3339, source.UpdatedAt)
		if err != nil {
			return nil, Failure{Kind: KindDecode}
		}
		threads = append(threads, Thread{
			ID:          source.ID,
			Repo:        source.Repository.FullName,
			Reason:      source.Reason,
			Title:       source.Subject.Title,
			SubjectType: source.Subject.Type,
			UpdatedAt:   updatedAt,
			URL:         threadWebURL(source.Subject.URL, source.Repository.FullName, source.Repository.HTMLURL),
			Unread:      source.Unread,
		})
	}
	sort.SliceStable(threads, func(i, j int) bool {
		return threads[i].UpdatedAt.After(threads[j].UpdatedAt)
	})
	return threads, nil
}

// threadWebURL turns an API subject URL into the matching github.com page. A
// release id has no stable web route, so it opens the repository's releases
// list; an activity with no subject URL opens the repository. Anything that
// does not resolve to github.com is rejected rather than guessed.
func threadWebURL(subjectURL, fullName, htmlURL string) string {
	base := ""
	if validRepoName(fullName) {
		base = "https://github.com/" + fullName
	}

	if parsed, err := url.Parse(subjectURL); err == nil &&
		parsed.Scheme == "https" && parsed.Host == "api.github.com" &&
		strings.HasPrefix(parsed.Path, "/repos/") {
		parts := strings.Split(strings.TrimPrefix(parsed.Path, "/repos/"), "/")
		if len(parts) >= 3 && validRepoName(parts[0]+"/"+parts[1]) {
			base = "https://github.com/" + parts[0] + "/" + parts[1]
			tail := parts[2:]
			switch tail[0] {
			case "issues", "discussions":
				if len(tail) > 1 && numericSegment(tail[1]) {
					return base + "/" + tail[0] + "/" + tail[1]
				}
			case "pulls":
				if len(tail) > 1 && numericSegment(tail[1]) {
					return base + "/pull/" + tail[1]
				}
			case "commits":
				if len(tail) > 1 && safeSegment(tail[1]) {
					return base + "/commit/" + tail[1]
				}
			case "releases":
				return base + "/releases"
			case "check-suites", "check-runs":
				return base
			}
			return base
		}
	}

	if base != "" {
		return base
	}
	if page, ok := strictGitHubURL(htmlURL); ok {
		return page
	}
	return ""
}

// ProfileURL returns the strict github.com profile page for a login, or an
// empty string when the login is not safe to put in a URL.
func ProfileURL(login string) string {
	if !safeSegment(login) {
		return ""
	}
	return "https://github.com/" + login
}

func validRepoName(name string) bool {
	owner, repo, found := strings.Cut(name, "/")
	return found && safeSegment(owner) && safeSegment(repo)
}

func safeSegment(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

func numericSegment(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// safeAPIURL accepts only the api.github.com notifications HTTPS links gh
// itself emits in a Link header.
func safeAPIURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Host == "api.github.com" &&
		parsed.User == nil && strings.HasPrefix(parsed.Path, "/notifications")
}

// strictGitHubURL accepts only a plain https://github.com page, the one shape
// the card is allowed to hand to xdg-open.
func strictGitHubURL(raw string) (string, bool) {
	if raw == "" || strings.ContainsAny(raw, "\r\n\t ") {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" || parsed.User != nil {
		return "", false
	}
	if parsed.Port() != "" || !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(parsed.Path, "//") {
		return "", false
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), true
}

// RelativeTime formats a notification age the way the card's trailing column
// shows it: now, 5m, 3h, 2d, 3w and then a short date.
func RelativeTime(updated, now time.Time) string {
	if updated.IsZero() {
		return ""
	}
	age := now.Sub(updated)
	if age < 0 {
		age = 0
	}
	switch {
	case age < time.Minute:
		return "now"
	case age < time.Hour:
		return fmt.Sprintf("%dm", int(age/time.Minute))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh", int(age/time.Hour))
	case age < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(age/(24*time.Hour)))
	case age < 8*7*24*time.Hour:
		return fmt.Sprintf("%dw", int(age/(7*24*time.Hour)))
	default:
		return updated.In(now.Location()).Format("Jan 2")
	}
}
