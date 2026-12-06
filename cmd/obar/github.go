package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	githubIcon rune = '\U0000F09B'

	githubTabNotificationsID = "github:tab:notifications"
	githubTabActivityID      = "github:tab:activity"
	githubRefreshID          = "github:refresh"
	githubMarkReadID         = "github:markread"
	githubThreadID           = "github:thread:"
	githubMarkThreadID       = "github:markthread:"

	githubRefreshIcon  rune = '\U000F0450'
	githubMarkReadIcon rune = '\U0000F00C'

	githubNotificationLimit = 100
	githubActivityLimit     = 40
	githubToastBurst        = 3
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

// githubActivityKind names one activity-feed event.
type githubActivityKind uint8

const (
	githubActivityFollower githubActivityKind = iota
	githubActivityStar
)

// githubActivity is one new follower or new stargazer observed by the profile
// read. The GitHub APIs carry no timestamps, so SeenAt is the first local
// observation time; the returned order stays newest-first.
type githubActivity struct {
	ID     string
	Kind   githubActivityKind
	Login  string
	Repo   string
	URL    string
	SeenAt time.Time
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

	activity         []githubActivity
	activitySeen     map[string]bool
	activityBaseline bool
	activityErr      error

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
	activity     []githubActivity
	activityOK   bool
	activityErr  error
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
		activity:      c.activity,
		activityOK:    c.activityBaseline,
		activityErr:   c.activityErr,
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
	unread := 0
	for _, thread := range card.threads {
		if thread.Unread {
			unread++
		}
	}
	return unread, card.threadsOK
}

// githubMenuItems builds the card's tab page. The pinned tab header is the only
// header; Notifications carries the event feed and mark-all-read, Activity the
// follower/star event feed.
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
	unread := 0
	for _, thread := range view.threads {
		if thread.Unread {
			unread++
		}
	}
	notificationsLabel := "Notifications"
	if unread > 0 {
		notificationsLabel = fmt.Sprintf("Notifications %d", unread)
	}
	tabs := menu.Item{
		ID:              "github:tabs",
		Pinned:          true,
		Height:          theme.GitHubTabHeight,
		Tabs:            []menu.Tab{{Label: notificationsLabel, ID: githubTabNotificationsID}, {Label: "Activity", ID: githubTabActivityID}},
		ActiveTab:       tab,
		ActionID:        githubRefreshID,
		ActionIcon:      githubRefreshIcon,
		ActionSpin:      view.spinning,
		ActionDisabled:  view.spinning || githubRateLimited(view.rateLimitedUntil, view.now),
		ActionID2:       githubMarkReadID,
		ActionIcon2:     githubMarkReadIcon,
		ActionDisabled2: unread == 0 || view.markingRead || githubRateLimited(view.rateLimitedUntil, view.now),
	}
	// Mark-all-read only applies to notifications, so hide it on the Activity
	// tab where there is nothing to clear.
	if tab != githubTabNotifications {
		tabs.ActionID2 = ""
		tabs.ActionIcon2 = 0
		tabs.ActionDisabled2 = false
	}

	items := []menu.Item{tabs}
	if githubRateLimited(view.rateLimitedUntil, view.now) {
		items = append(items, menu.Item{
			Label:  githubRateLimitText(view.rateLimitedUntil, view.now),
			Height: theme.MenuRowHeight,
			Static: true,
		})
	}
	items = append(items, menu.Item{ID: "github:top-gap", Spacer: true, Height: 6})
	if tab == githubTabActivity {
		items = append(items, githubActivityRows(view)...)
	} else {
		items = append(items, githubNotificationRows(view)...)
	}
	return menu.Header{}, items
}

func githubNotificationRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, len(view.threads)+2)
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
			label = "all caught up"
		}
		rows = append(rows, menu.Item{
			Feed:   true,
			Static: true,
			Label:  label,
			Height: theme.GitHubFeedRowHeight,
		})
		return rows
	}

	shown := view.threads
	if len(shown) > githubNotificationLimit {
		shown = shown[:githubNotificationLimit]
	}
	for _, thread := range shown {
		row := menu.Item{
			ID:           githubThreadID + thread.ID,
			Feed:         true,
			FeedTypeIcon: githubSubjectGlyph(thread.SubjectType),
			Label:        githubThreadLabel(thread),
			FeedSource:   thread.Repo,
			FeedReason:   githubReason(thread.Reason),
			FeedUnread:   thread.Unread,
			FeedRead:     !thread.Unread,
			Trailing:     github.RelativeTime(thread.UpdatedAt, view.now),
			Height:       theme.GitHubFeedRowHeight,
			KeepOpen:     thread.URL != "",
		}
		if thread.Unread && thread.ID != "" {
			row.ActionID = githubMarkThreadID + thread.ID
			row.ActionIcon = githubMarkReadIcon
		}
		rows = append(rows, row)
	}
	return rows
}

// githubSubjectGlyph maps a GitHub subject.type to its Octicon.
func githubSubjectGlyph(subjectType string) rune {
	switch subjectType {
	case "PullRequest":
		return theme.GitHubPRGlyph
	case "Issue":
		return theme.GitHubIssueGlyph
	case "Release":
		return theme.GitHubReleaseGlyph
	case "Discussion":
		return theme.GitHubDiscussionGlyph
	case "Commit":
		return theme.GitHubCommitGlyph
	case "CheckSuite", "CheckRun":
		return theme.GitHubWorkflowGlyph
	case "RepositoryVulnerabilityAlert", "RepositoryAdvisory":
		return theme.GitHubSecurityGlyph
	default:
		return githubIcon
	}
}

// githubActivityRows builds one list: GraphQL followers first (no time), then
// stars by starredAt desc (with time). There are no section headings.
func githubActivityRows(view githubCardView) []menu.Item {
	rows := make([]menu.Item, 0, len(view.activity)+3)
	if view.activityErr != nil {
		rows = append(rows, githubFailureRow(view.activityErr))
	}
	if !view.activityOK {
		if view.activityErr == nil {
			rows = append(rows, menu.Item{
				AvatarRow: true,
				Static:    true,
				Label:     "loading…",
				Height:    theme.GitHubActivityRowHeight,
			})
		}
		return rows
	}
	if len(view.activity) == 0 {
		return append(rows, menu.Item{
			AvatarRow: true,
			Static:    true,
			Label:     "no recent activity",
			Height:    theme.GitHubActivityRowHeight,
		})
	}
	for _, event := range view.activity {
		rows = append(rows, githubActivityRow(event, view.now))
	}
	if view.followers.Total > 0 {
		rows = append(rows,
			menu.Item{ID: "github:activity:footer-gap", Spacer: true, Height: theme.MenuPanelGap},
			menu.Item{
				Label:    fmt.Sprintf("%d followers", view.followers.Total),
				Height:   theme.MenuRowHeight,
				Static:   true,
				Disabled: true,
			})
	}
	return rows
}

func splitActivity(events []githubActivity) (followers, stars []githubActivity) {
	for _, event := range events {
		switch event.Kind {
		case githubActivityFollower:
			followers = append(followers, event)
		case githubActivityStar:
			stars = append(stars, event)
		}
	}
	return followers, stars
}

func githubActivityRow(event githubActivity, now time.Time) menu.Item {
	trailing := ""
	if !event.SeenAt.IsZero() {
		trailing = github.RelativeTime(event.SeenAt, now)
	}
	return menu.Item{
		ID:            "github:activity:" + event.ID,
		AvatarRow:     true,
		AvatarInitial: githubInitial(event.Login),
		AvatarGlyph:   githubActivityGlyph(event),
		Label:         "@" + event.Login,
		AvatarAction:  githubActivityAction(event),
		Trailing:      trailing,
		Height:        theme.GitHubActivityRowHeight,
		KeepOpen:      event.URL != "",
	}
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

func githubReason(reason string) string {
	switch reason {
	case "review_requested":
		return "review requested"
	case "mention":
		return "mentioned"
	case "team_mention":
		return "team mentioned"
	case "assign":
		return "assigned"
	case "author":
		return "author"
	case "comment":
		return "commented"
	case "ci_activity":
		return "CI"
	case "state_change":
		return "state changed"
	case "subscribed":
		return "subscribed"
	case "security_alert":
		return "security alert"
	case "approval_requested":
		return "approval requested"
	default:
		return strings.ReplaceAll(strings.TrimSpace(reason), "_", " ")
	}
}

func githubActivityAction(event githubActivity) string {
	switch event.Kind {
	case githubActivityFollower:
		return "started following you"
	case githubActivityStar:
		if event.Repo != "" {
			return "starred " + event.Repo
		}
		return "starred a repository"
	default:
		return ""
	}
}

func githubActivityGlyph(event githubActivity) rune {
	switch event.Kind {
	case githubActivityFollower:
		return theme.GitHubFollowGlyph
	case githubActivityStar:
		return theme.GitHubStarGlyph
	default:
		return 0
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
		return "github access denied", "check the gh token scopes"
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

// githubMarkThreadTarget extracts the thread id encoded in a per-card
// mark-read action id.
func githubMarkThreadTarget(id string) (string, bool) {
	if !strings.HasPrefix(id, githubMarkThreadID) {
		return "", false
	}
	threadID := strings.TrimPrefix(id, githubMarkThreadID)
	if threadID == "" {
		return "", false
	}
	return threadID, true
}

// githubThreadTarget finds the thread id and strict page URL for a notification
// row id in the current snapshot, so a click opens the page and clears the row.
func githubThreadTarget(threads []github.Thread, id string) (threadID, page string, ok bool) {
	if !strings.HasPrefix(id, githubThreadID) {
		return "", "", false
	}
	threadID = strings.TrimPrefix(id, githubThreadID)
	for _, thread := range threads {
		if thread.ID == threadID && thread.URL != "" {
			return threadID, thread.URL, true
		}
	}
	return "", "", false
}

// applyGitHubThreadRead drops one optimistically marked thread and invalidates
// the notification validators so the next poll cannot return a stale 304 with
// the read row still cached.
func applyGitHubThreadRead(card *githubCard, threadID string) bool {
	kept := make([]github.Thread, 0, len(card.threads))
	removed := false
	for _, thread := range card.threads {
		if thread.ID == threadID {
			removed = true
			continue
		}
		kept = append(kept, thread)
	}
	if !removed {
		return false
	}
	card.threads = kept
	card.etag = ""
	card.lastModified = ""
	card.markReadErr = nil
	return true
}

// githubActivityURL finds the strict profile or repository page for an
// activity row id in the current feed.
func githubActivityURL(activity []githubActivity, id string) (string, bool) {
	const prefix = "github:activity:"
	if !strings.HasPrefix(id, prefix) {
		return "", false
	}
	eventID := strings.TrimPrefix(id, prefix)
	for _, event := range activity {
		if event.ID == eventID && event.URL != "" {
			return event.URL, true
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

// githubActivityEvents flattens the GraphQL recent-follower order and the
// starred_at-sorted stargazers. Followers carry no time; stars do.
func githubActivityEvents(followers github.Followers, stars []github.Star) []githubActivity {
	events := make([]githubActivity, 0, len(followers.Logins))
	for _, login := range followers.Logins {
		events = append(events, githubActivity{
			ID:    "follower:" + login,
			Kind:  githubActivityFollower,
			Login: login,
			URL:   github.ProfileURL(login),
		})
	}
	starEvents := make([]githubActivity, 0)
	for _, star := range stars {
		for _, recent := range star.Recent {
			starEvents = append(starEvents, githubActivity{
				ID:     "star:" + star.Repo + ":" + recent.Login,
				Kind:   githubActivityStar,
				Login:  recent.Login,
				Repo:   star.Repo,
				URL:    github.ProfileURL(recent.Login),
				SeenAt: recent.StarredAt,
			})
		}
	}
	sort.SliceStable(starEvents, func(i, j int) bool {
		return starEvents[i].SeenAt.After(starEvents[j].SeenAt)
	})
	return append(events, starEvents...)
}

// applyGitHubActivity establishes a silent first baseline and afterwards
// returns only unseen events. The visible feed keeps the GraphQL follower order
// and the starred_at star order; it is not a cross-type timestamp claim.
func applyGitHubActivity(card *githubCard, followers github.Followers, stars []github.Star, now time.Time) []githubActivity {
	events := githubActivityEvents(followers, stars)
	wasBaseline := card.activityBaseline
	if !wasBaseline {
		card.activityBaseline = true
		card.activitySeen = make(map[string]bool, len(events))
	} else if card.activitySeen == nil {
		card.activitySeen = make(map[string]bool)
	}
	newEvents := make([]githubActivity, 0)
	for _, event := range events {
		if card.activitySeen[event.ID] {
			continue
		}
		card.activitySeen[event.ID] = true
		if wasBaseline {
			newEvents = append(newEvents, event)
		}
	}
	if !wasBaseline {
		card.activity = buildActivityFeed(events)
	} else {
		card.activity = buildActivityFeed(append(newEvents, card.activity...))
	}
	return newEvents
}

// buildActivityFeed shows up to eight recent followers and twenty recent
// stars. The groups keep their own order; the card labels them when both exist.
func buildActivityFeed(events []githubActivity) []githubActivity {
	followers, stars := splitActivity(events)
	if len(followers) > 3 {
		followers = followers[:3]
	}
	if len(stars) > 6 {
		stars = stars[:6]
	}
	return append(followers, stars...)
}

// githubToastContent turns one activity event into the in-shell toast text and
// the page its default action opens.
func githubToastContent(event githubActivity) (title, body, page string) {
	switch event.Kind {
	case githubActivityFollower:
		return "New follower", "@" + event.Login, event.URL
	case githubActivityStar:
		return "New star", fmt.Sprintf("@%s starred %s", event.Login, event.Repo), event.URL
	default:
		return "", "", ""
	}
}

// githubToastExpireTimeout uses the notification daemon's normal 5 s default
// rather than 0, which would keep the toast until it is clicked.
const githubToastExpireTimeout int32 = -1

// githubToastNotification is the in-shell notification for one new activity
// event. The default action opens the profile page returned by
// githubToastContent.
func githubToastNotification(event githubActivity) (notify.Content, bool) {
	title, body, page := githubToastContent(event)
	if title == "" || page == "" {
		return notify.Content{}, false
	}
	return notify.Content{
		AppName:       "GitHub",
		Summary:       title,
		Body:          []string{body},
		Actions:       []notify.Action{{Key: "default"}},
		Urgency:       notify.UrgencyNormal,
		ExpireTimeout: githubToastExpireTimeout,
	}, true
}

func githubInitial(login string) string {
	for _, r := range login {
		if r == ' ' || r == '\t' || r == '\n' {
			continue
		}
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		return string(r)
	}
	return "?"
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

// githubProfileTick reports whether a shared 2 s tick is the 30-minute profile
// poll that seeds the new-activity toasts.
func githubProfileTick(tick int) bool {
	const profileTicks = 900
	return tick > 0 && tick%profileTicks == 0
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

// applyGitHubMarkReadResult applies the server PUT result: a failure keeps the
// rows and records one error, a success clears the rows and invalidates the
// notification validators so old read rows cannot reappear from a 304.
func applyGitHubMarkReadResult(card *githubCard, err error) bool {
	if err != nil {
		card.markReadErr = err
		return false
	}
	applyGitHubMarkedRead(card)
	return true
}

// applyGitHubMarkedRead drops the unread state after a successful
// mark-all-read so the bar and card update before the confirming GET returns.
func applyGitHubMarkedRead(card *githubCard) {
	card.threads = nil
	card.threadsOK = true
	card.threadsErr = nil
	card.markReadErr = nil
	card.etag = ""
	card.lastModified = ""
	card.activity = nil
	card.activityBaseline = true
	card.activitySeen = make(map[string]bool)
	for _, event := range githubActivityEvents(card.followers, card.stars) {
		card.activitySeen[event.ID] = true
	}
}
