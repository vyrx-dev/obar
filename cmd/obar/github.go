package main

import (
	"context"
	"errors"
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
	githubIcon rune = '\U0000F09B'

	githubTabNotificationsID = "github:tab:notifications"
	githubTabActivityID      = "github:tab:activity"
	githubRefreshID          = "github:refresh"
	githubMarkReadID         = "github:markread"
	githubThreadID           = "github:thread:"

	githubRefreshIcon  rune = '\U000F0450'
	githubMarkReadIcon rune = '\U0000F00C'

	// githubNotificationLimit caps the card's notification list; the full
	// unread count stays in the bar and the overflow row says how many more.
	githubNotificationLimit = 8
)

const (
	githubTabNotifications = iota
	githubTabActivity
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

// githubCard is the session's GitHub state. The main goroutine owns it; bars
// only see the atomic label snapshot.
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

	markReadErr error
}

// githubCardView is the immutable input the row builder needs, so the card can
// be tested with synthetic data and without a live CLI.
type githubCardView struct {
	threads      []github.Thread
	threadsOK    bool
	threadsErr   error
	followers    github.Followers
	followersOK  bool
	followersErr error
	stars        []github.Star
	starsOK      bool
	starsErr     error
	markReadErr  error

	now              time.Time
	tab              int
	spinning         bool
	markingRead      bool
	rateLimitedUntil time.Time
	enabled          bool
	available        bool
	authenticated    bool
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
		markReadErr:   c.markReadErr,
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

// githubMenuItems builds the card's tab page. The pinned tab bar is the only
// header; Notifications carries the unread list and the mark-all-read tick,
// Activity carries followers and stars on one calm page.
func githubMenuItems(view githubCardView) (menu.Header, []menu.Item) {
	if !view.enabled {
		return menu.Header{Title: "github", Icon: githubIcon}, []menu.Item{{
			Label:  "github disabled",
			Detail: "start obar without -github=false.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}
	if !view.available {
		return menu.Header{Title: "github", Icon: githubIcon}, []menu.Item{{
			Label:  "gh unavailable",
			Detail: "install the GitHub CLI.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}
	if !view.authenticated {
		return menu.Header{Title: "github", Icon: githubIcon}, []menu.Item{{
			Label:  "not signed in",
			Detail: "run gh auth login.",
			Height: theme.MenuDetailRowHeight,
			Static: true,
		}}
	}

	tab := view.tab
	if tab != githubTabActivity {
		tab = githubTabNotifications
	}
	tabs := menu.Item{
		ID:         "github:tabs",
		Pinned:     true,
		Height:     theme.GitHubTabHeight,
		Tabs:       []menu.Tab{{Label: "Notifications", ID: githubTabNotificationsID}, {Label: "Activity", ID: githubTabActivityID}},
		ActiveTab:  tab,
		ActionID:   githubRefreshID,
		ActionIcon: githubRefreshIcon,
		ActionSpin: view.spinning,
	}
	if view.spinning || githubRateLimited(view.rateLimitedUntil, view.now) {
		tabs.ActionDisabled = true
	}
	if tab == githubTabNotifications {
		tabs.ActionID2 = githubMarkReadID
		tabs.ActionIcon2 = githubMarkReadIcon
		tabs.ActionDisabled2 = view.markingRead || len(view.threads) == 0 ||
			githubRateLimited(view.rateLimitedUntil, view.now)
	}

	items := []menu.Item{tabs}
	if githubRateLimited(view.rateLimitedUntil, view.now) {
		items = append(items, menu.Item{
			Label:  githubRateLimitText(view.rateLimitedUntil, view.now),
			Height: theme.MenuDetailRowHeight,
			Static: true,
		})
	}
	if tab == githubTabActivity {
		items = append(items, githubActivityRows(view)...)
	} else {
		items = append(items, githubNotificationRows(view)...)
	}
	return menu.Header{}, items
}

func githubNotificationRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, githubNotificationLimit+3)
	if view.markReadErr != nil {
		rows = append(rows, githubFailureRow(view.markReadErr))
	}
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
			Height:   theme.GitHubNotificationRowHeight,
			Static:   thread.URL == "",
			KeepOpen: thread.URL != "",
		}
		rows = append(rows, row)
	}
	if overflow > 0 {
		rows = append(rows, menu.Item{
			Label:  fmt.Sprintf("… %d more", overflow),
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	return rows
}

// githubActivityRows keeps followers and stars on one page: one quiet section
// label, the follower row, a small breath and the starred repositories.
func githubActivityRows(view githubCardView) []menu.Item {
	rows := []menu.Item{{
		Label:   "activity",
		Section: true,
		Height:  theme.MenuSplitLabelHeight,
	}}
	if view.followersErr != nil {
		rows = append(rows, githubFailureRow(view.followersErr))
	}
	if !view.followersOK {
		if view.followersErr == nil {
			rows = append(rows, menu.Item{Label: "loading…", Height: theme.MenuRowHeight, Static: true})
		}
	} else {
		label := "no followers yet"
		if len(view.followers.Recent) > 0 {
			label = "@" + strings.Join(view.followers.Recent, ", @")
		} else if view.followers.Total > 0 {
			label = "no recent followers"
		}
		rows = append(rows, menu.Item{
			ID:       "github:followers",
			Label:    label,
			Detail:   "recent followers",
			Trailing: fmt.Sprintf("%d", view.followers.Total),
			Height:   theme.MenuDetailRowHeight,
			Static:   true,
		})
	}

	rows = append(rows, menu.Item{ID: "github:activity:gap", Spacer: true, Height: theme.MenuPanelGap})
	if view.starsErr != nil {
		rows = append(rows, githubFailureRow(view.starsErr))
	}
	if !view.starsOK {
		if view.starsErr == nil {
			rows = append(rows, menu.Item{Label: "loading…", Height: theme.MenuRowHeight, Static: true})
		}
		return rows
	}
	if len(view.stars) == 0 {
		return append(rows, menu.Item{Label: "no starred repositories", Height: theme.MenuRowHeight, Static: true})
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
// static: a retry happens on the tick, the manual button or the next card open.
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

func githubTabForID(id string) (int, bool) {
	switch id {
	case githubTabNotificationsID:
		return githubTabNotifications, true
	case githubTabActivityID:
		return githubTabActivity, true
	default:
		return 0, false
	}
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

// githubManualDue is the 60 s manual-refresh floor. A 304 does not count as a
// new read, so the caller only advances the stamp on a 200.
func githubManualDue(lastSuccess, now time.Time) bool {
	return lastSuccess.IsZero() || now.Sub(lastSuccess) >= 60*time.Second
}

// githubManualStamp advances the manual floor only for a 200 read. A 304
// leaves the previous stamp untouched.
func githubManualStamp(previous time.Time, result github.NotificationResult, manual bool, now time.Time) time.Time {
	if manual && !result.NotModified {
		return now
	}
	return previous
}

// githubProfileDue is the 30-minute lazy Activity floor. A failed pass waits
// for the next 30-minute window instead of retrying on every click.
func githubProfileDue(lastAttempt, lastSuccess, now time.Time) bool {
	if lastAttempt.After(lastSuccess) && now.Sub(lastAttempt) < 30*time.Minute {
		return false
	}
	if !lastSuccess.IsZero() && now.Sub(lastSuccess) < 30*time.Minute {
		return false
	}
	return true
}

// githubReadGate is the shared one-in-flight, rate-limit and manual-floor
// gate for a notification or profile read.
func githubReadGate(inFlight bool, rateLimitedUntil, lastManual, now time.Time, manual bool) bool {
	if inFlight || githubRateLimited(rateLimitedUntil, now) {
		return false
	}
	return !manual || githubManualDue(lastManual, now)
}

// githubRateLimited reports whether a stored reset is still in the future.
func githubRateLimited(until, now time.Time) bool {
	return !until.IsZero() && now.Before(until)
}

// githubRateLimitText is the single clear row shown while the reset is
// pending. It includes only the reset time, never a header dump.
func githubRateLimitText(until, now time.Time) string {
	remaining := until.Sub(now)
	if remaining <= 0 {
		return "rate limited"
	}
	if remaining < time.Minute {
		return "rate limited, resets in <1m"
	}
	if remaining < time.Hour {
		minutes := int((remaining + time.Minute - 1) / time.Minute)
		return fmt.Sprintf("rate limited, resets in %dm", minutes)
	}
	return "rate limited, resets at " + until.In(now.Location()).Format("15:04")
}

// githubRateLimitUntil reads the reset from a rate-limit failure and falls back
// to a short local floor when GitHub supplied none.
func githubRateLimitUntil(err error, now time.Time) time.Time {
	var failure github.Failure
	if !errors.As(err, &failure) || failure.Kind != github.KindRateLimit {
		return time.Time{}
	}
	if failure.Reset.After(now) {
		return failure.Reset
	}
	return now.Add(60 * time.Second)
}

// applyFollowers keeps the follower total when the recent-list call failed.
func applyFollowers(card *githubCard, result github.Followers, err error) {
	if err == nil {
		card.followers = result
		card.followersOK = true
		card.followersErr = nil
		return
	}
	card.followersErr = err
	if result.Total > 0 {
		card.followers.Total = result.Total
		card.followersOK = true
	}
}

// applyGitHubMarkedRead drops the unread cache after a successful mark-all-read
// so the bar and card show zero before the confirming GET returns.
func applyGitHubMarkedRead(card *githubCard) {
	card.threads = nil
	card.threadsOK = true
	card.threadsErr = nil
	card.markReadErr = nil
	card.etag = ""
	card.lastModified = ""
}
