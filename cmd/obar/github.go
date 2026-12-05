package main

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	githubIcon     rune   = '\U0000F09B'
	githubThreadID string = "github:thread:"
	// githubNotificationRows caps the card's notification list; the full
	// unread count stays in the bar and the overflow row says how many more.
	githubNotificationLimit = 8
)

// githubFailureLog keeps one log line per distinct failure class. The client
// drops response bodies, stderr and tokens, so the error text is safe to log.
var githubFailureLog sync.Map

func logGitHubOnce(err error) {
	if err == nil {
		return
	}
	if _, seen := githubFailureLog.LoadOrStore(err.Error(), struct{}{}); seen {
		return
	}
	log.Printf("obar: github: %v", err)
}

// githubLabelValue is the immutable snapshot a bar's draw callback reads.
type githubLabelValue struct {
	Count   int
	OK      bool
	Visible bool
}

// githubCard is the session's read-only GitHub state. The main goroutine owns
// it; bars only see the atomic label snapshot.
type githubCard struct {
	threads      []github.Thread
	threadsOK    bool
	threadsErr   error
	etag         string
	lastModified string

	followers    github.Followers
	followersOK  bool
	followersErr error

	stars    []github.Star
	starsOK  bool
	starsErr error
}

// githubCardView is the immutable input the row builder needs, so the card can
// be tested with synthetic data and without a live CLI.
type githubCardView struct {
	threads       []github.Thread
	threadsOK     bool
	threadsErr    error
	followers     github.Followers
	followersOK   bool
	followersErr  error
	stars         []github.Star
	starsOK       bool
	starsErr      error
	now           time.Time
	enabled       bool
	available     bool
	authenticated bool
}

func (c *githubCard) view(now time.Time, enabled, available, authenticated bool) githubCardView {
	return githubCardView{
		threads:       c.threads,
		threadsOK:     c.threadsOK,
		threadsErr:    c.threadsErr,
		followers:     c.followers,
		followersOK:   c.followersOK,
		followersErr:  c.followersErr,
		stars:         c.stars,
		starsOK:       c.starsOK,
		starsErr:      c.starsErr,
		now:           now,
		enabled:       enabled,
		available:     available,
		authenticated: authenticated,
	}
}

// githubBarLabel is the unread count and whether a successful read has ever
// landed. A zero count still has ok=true so the bar can dim instead of
// pretending it has no data.
func githubBarLabel(card githubCard) (count int, ok bool) {
	return len(card.threads), card.threadsOK
}

// githubMenuItems builds the read-only card: one section each for
// notifications, followers and stars. A failure keeps any cached rows and adds
// one critical line to that section; no action mutates GitHub state.
func githubMenuItems(view githubCardView) (menu.Header, []menu.Item) {
	header := menu.Header{Title: "github", Icon: githubIcon}
	if !view.enabled {
		return header, []menu.Item{{
			Label:  "github disabled",
			Detail: "start obar without -github=false.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}
	if !view.available {
		return header, []menu.Item{{
			Label:  "gh unavailable",
			Detail: "install the GitHub CLI.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}
	if !view.authenticated {
		return header, []menu.Item{{
			Label:  "not signed in",
			Detail: "run gh auth login.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}

	items := []menu.Item{githubSection("notifications")}
	items = append(items, githubNotificationRows(view)...)
	items = append(items, githubSection("followers"))
	items = append(items, githubFollowerRows(view)...)
	items = append(items, githubSection("stars"))
	items = append(items, githubStarRows(view)...)
	return header, items
}

func githubSection(label string) menu.Item {
	return menu.Item{
		ID:      "github:section:" + label,
		Label:   label,
		Section: true,
		Height:  theme.MenuSplitLabelHeight,
	}
}

func githubNotificationRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, githubNotificationLimit+2)
	if view.threadsErr != nil {
		rows = append(rows, githubFailureRow(view.threadsErr))
	}
	if len(view.threads) == 0 {
		label := "loading…"
		switch {
		case view.threadsErr != nil:
			label = "no cached notifications"
		case view.threadsOK:
			label = "no unread notifications"
		}
		rows = append(rows, menu.Item{
			ID:     "github:notifications:empty",
			Label:  label,
			Height: theme.MenuRowHeight,
			Static: true,
		})
		return rows
	}

	shown := view.threads
	overflow := 0
	if len(shown) > githubNotificationLimit {
		overflow = len(shown) - githubNotificationLimit
		shown = shown[:githubNotificationLimit]
	}
	for _, thread := range shown {
		row := menu.Item{
			ID:       githubThreadID + thread.ID,
			Label:    githubThreadLabel(thread),
			Detail:   githubThreadDetail(thread),
			Trailing: github.RelativeTime(thread.UpdatedAt, view.now),
			Height:   theme.MenuDetailRowHeight,
			Static:   thread.URL == "",
			KeepOpen: thread.URL != "",
		}
		rows = append(rows, row)
	}
	if overflow > 0 {
		rows = append(rows, menu.Item{
			ID:     "github:notifications:more",
			Label:  fmt.Sprintf("… %d more", overflow),
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	return rows
}

func githubFollowerRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, 2)
	if view.followersErr != nil {
		rows = append(rows, githubFailureRow(view.followersErr))
	}
	if !view.followersOK {
		if view.followersErr != nil {
			return rows
		}
		return append(rows, menu.Item{
			ID:     "github:followers:empty",
			Label:  "loading…",
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	label := "no followers yet"
	detail := "recent followers"
	if len(view.followers.Recent) > 0 {
		label = "@" + strings.Join(view.followers.Recent, ", @")
	} else if view.followers.Total > 0 {
		label = "no recent followers"
	}
	rows = append(rows, menu.Item{
		ID:       "github:followers",
		Label:    label,
		Detail:   detail,
		Trailing: fmt.Sprintf("%d", view.followers.Total),
		Height:   theme.MenuDetailRowHeight,
		Static:   true,
	})
	return rows
}

func githubStarRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, len(view.stars)+2)
	if view.starsErr != nil {
		rows = append(rows, githubFailureRow(view.starsErr))
	}
	if !view.starsOK {
		if view.starsErr != nil {
			return rows
		}
		return append(rows, menu.Item{
			ID:     "github:stars:empty",
			Label:  "loading…",
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	if len(view.stars) == 0 {
		return append(rows, menu.Item{
			ID:     "github:stars:none",
			Label:  "no starred repositories",
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	for index, star := range view.stars {
		detail := "no recent stargazers"
		if len(star.Recent) > 0 {
			detail = "recent: @" + strings.Join(star.Recent, ", @")
		}
		rows = append(rows, menu.Item{
			ID:       fmt.Sprintf("github:star:%d", index),
			Label:    star.Repo,
			Detail:   detail,
			Trailing: fmt.Sprintf("%d", star.Total),
			Height:   theme.MenuDetailRowHeight,
			Static:   true,
		})
	}
	return rows
}

func githubThreadLabel(thread github.Thread) string {
	if title := strings.TrimSpace(thread.Title); title != "" {
		return title
	}
	if thread.Repo != "" {
		return thread.Repo
	}
	return "notification"
}

func githubThreadDetail(thread github.Thread) string {
	reason := strings.ReplaceAll(strings.TrimSpace(thread.Reason), "_", " ")
	switch {
	case thread.Repo != "" && reason != "":
		return thread.Repo + " · " + reason
	case thread.Repo != "":
		return thread.Repo
	case reason != "":
		return reason
	default:
		return "github"
	}
}

// githubFailureRow is the one critical line a failing section adds. It is
// static: a retry happens on the tick or the next card open, never from a row
// click.
func githubFailureRow(err error) menu.Item {
	label, detail := githubFailureText(err)
	return menu.Item{
		Label:          label,
		Detail:         detail,
		DetailCritical: true,
		Height:         theme.MenuDetailRowHeight,
		Static:         true,
	}
}

func githubFailureText(err error) (label, detail string) {
	switch github.KindOf(err) {
	case github.KindRateLimit:
		return "rate limit reached", "github will reset later"
	case github.KindAuth:
		return "not signed in", "run gh auth login"
	case github.KindScope:
		return "notifications scope missing", "run gh auth refresh -s notifications"
	case github.KindTimeout:
		return "request timed out", "github did not answer"
	case github.KindUnavailable:
		return "gh unavailable", "install the GitHub CLI"
	case github.KindDecode:
		return "unreadable response", "github returned unexpected data"
	default:
		return "github request failed", "try again later"
	}
}

// githubThreadURL finds the strict page URL for a row id in the current
// snapshot, so a click never opens a stale or unvalidated link.
func githubThreadURL(threads []github.Thread, id string) (string, bool) {
	if !strings.HasPrefix(id, githubThreadID) {
		return "", false
	}
	threadID := strings.TrimPrefix(id, githubThreadID)
	for _, thread := range threads {
		if thread.ID == threadID && thread.URL != "" {
			return thread.URL, true
		}
	}
	return "", false
}

// openGitHubPage opens one already-validated github.com page with xdg-open.
// The child is one-shot and bounded; failures log once per class.
func openGitHubPage(page string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "xdg-open", page).Run(); err != nil {
			logGitHubOnce(fmt.Errorf("open page: %w", err))
		}
	}()
}

// githubRefreshTick reports whether a shared 2 s tick is the 120 s
// notifications poll.
func githubRefreshTick(tick int) bool {
	const notificationsTicks = 60
	return tick > 0 && tick%notificationsTicks == 0
}

// githubOpenRefreshDue applies the card-open floor. A failed attempt is left to
// the 120 s tick so opening a card cannot spawn gh on every click.
func githubOpenRefreshDue(lastSuccess, lastAttempt, now time.Time, floor time.Duration) bool {
	if lastSuccess.IsZero() && lastAttempt.IsZero() {
		return true
	}
	if lastAttempt.After(lastSuccess) {
		return false
	}
	return now.Sub(lastSuccess) >= floor
}
