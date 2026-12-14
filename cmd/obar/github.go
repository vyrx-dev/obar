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
	githubTabWorkID          = "github:tab:work"
	githubTabSocialID        = "github:tab:social"
	githubRefreshID          = "github:refresh"
	githubMarkReadID         = "github:markread"
	githubClearWorkID        = "github:activity:clear:work"
	githubClearSocialID      = "github:activity:clear:social"
	githubThreadID           = "github:thread:"
	githubMarkThreadID       = "github:markthread:"

	githubRefreshIcon  rune = '\U000F0450'
	githubMarkReadIcon rune = '\U0000F00C'

	githubNotificationLimit    = 100
	githubActivityEventLimit   = 12
	githubFollowerLimit        = 3
	githubActivityUpdateLimit  = 256
	githubActivityDismissLimit = 256
	githubToastBurst           = 3

	// githubMinPollInterval is the fastest notifications cadence the bar will
	// run, even when GitHub asks for a shorter X-Poll-Interval.
	githubMinPollInterval = 120 * time.Second
)

const (
	githubTabNotifications = iota
	githubTabWork
	githubTabSocial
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
	githubActivityPR
	githubActivityIssue
)

// githubActivityScope names one activity tab's slice of the shared feed. The
// clear action is scoped so wiping PRs & Issues can never touch Social.
type githubActivityScope uint8

const (
	githubScopeNone githubActivityScope = iota
	githubScopeWork
	githubScopeSocial
)

// githubActivityKindScope maps an event kind to the tab that shows it.
func githubActivityKindScope(kind githubActivityKind) githubActivityScope {
	switch kind {
	case githubActivityPR, githubActivityIssue:
		return githubScopeWork
	case githubActivityStar, githubActivityFollower:
		return githubScopeSocial
	default:
		return githubScopeNone
	}
}

// githubTabScope maps a tab to the activity scope it renders.
func githubTabScope(tab int) githubActivityScope {
	switch tab {
	case githubTabWork:
		return githubScopeWork
	case githubTabSocial:
		return githubScopeSocial
	default:
		return githubScopeNone
	}
}

// githubActivity is one event in the shared activity feed. Followers carry no
// GitHub timestamp; stars and PR/issue updates use their server timestamps, and
// the feed always sorts those newest-first.
type githubActivity struct {
	ID      string
	Kind    githubActivityKind
	Login   string
	Repo    string
	Number  int
	Title   string
	State   string
	IsDraft bool
	URL     string
	SeenAt  time.Time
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

	stars     []github.Star
	starsOK   bool
	starsErr  error
	workItems []github.WorkItem

	activity          []githubActivity
	activitySeen      map[string]bool
	activityUpdated   map[string]time.Time
	activityDismissed map[string]time.Time
	activityBaseline  bool
	activityErr       error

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
	workItems    []github.WorkItem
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
		workItems:     c.workItems,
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
// header; each tab owns one slice of the same snapshot, so switching never
// starts another read.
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
	if tab != githubTabWork && tab != githubTabSocial {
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
		Tabs:            []menu.Tab{{Label: notificationsLabel, ID: githubTabNotificationsID}, {Label: "PRs & Issues", ID: githubTabWorkID}, {Label: "Social", ID: githubTabSocialID}},
		ActiveTab:       tab,
		ActionID:        githubRefreshID,
		ActionIcon:      githubRefreshIcon,
		ActionSpin:      view.spinning,
		ActionDisabled:  view.spinning || githubRateLimited(view.rateLimitedUntil, view.now),
		ActionID2:       githubMarkReadID,
		ActionIcon2:     githubMarkReadIcon,
		ActionDisabled2: unread == 0 || view.markingRead || githubRateLimited(view.rateLimitedUntil, view.now),
	}
	// Work and Social clear only their own slice of the feed. Notifications
	// keeps the global mark-all-read action.
	work, social := githubActivityGroups(view.activity)
	switch githubTabScope(tab) {
	case githubScopeWork:
		tabs.ActionID2 = githubClearWorkID
		tabs.ActionIcon2 = githubMarkReadIcon
		tabs.ActionDisabled2 = len(work) == 0
	case githubScopeSocial:
		tabs.ActionID2 = githubClearSocialID
		tabs.ActionIcon2 = githubMarkReadIcon
		tabs.ActionDisabled2 = len(social) == 0
	}

	items := []menu.Item{tabs}
	if githubRateLimited(view.rateLimitedUntil, view.now) {
		items = append(items, menu.Item{
			Label:  githubRateLimitText(view.rateLimitedUntil, view.now),
			Height: theme.MenuRowHeight,
			Static: true,
			Pinned: true,
		})
	}
	items = append(items, menu.Item{ID: "github:top-gap", Spacer: true, Height: 6, Pinned: true})
	switch githubTabScope(tab) {
	case githubScopeWork:
		items = append(items, githubActivityRows(view, work)...)
	case githubScopeSocial:
		items = append(items, githubActivityRows(view, social)...)
	default:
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

// githubActivityRows renders one tab's events. Each tab is already a dedicated
// group, so the rows start directly under the pinned tab bar with no inner
// heading or spacer.
func githubActivityRows(view githubCardView, events []githubActivity) []menu.Item {
	rows := make([]menu.Item, 0, len(events)+1)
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
	if len(events) == 0 {
		return append(rows, menu.Item{
			AvatarRow: true,
			Static:    true,
			Label:     "all caught up",
			Height:    theme.GitHubActivityRowHeight,
		})
	}
	for _, event := range events {
		rows = append(rows, githubActivityRow(event, view.now))
	}
	return rows
}

// githubActivityGroups splits the shared feed into the PRs & Issues and Social
// tabs, newest first inside each group.
func githubActivityGroups(events []githubActivity) (work, social []githubActivity) {
	for _, event := range events {
		switch githubActivityKindScope(event.Kind) {
		case githubScopeWork:
			work = append(work, event)
		case githubScopeSocial:
			social = append(social, event)
		}
	}
	sort.SliceStable(work, func(i, j int) bool {
		return work[i].SeenAt.After(work[j].SeenAt)
	})
	sort.SliceStable(social, func(i, j int) bool {
		return social[i].SeenAt.After(social[j].SeenAt)
	})
	return work, social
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
		Label:         githubActivityLabel(event),
		AvatarAction:  githubActivityAction(event),
		Trailing:      trailing,
		Height:        theme.GitHubActivityRowHeight,
		KeepOpen:      event.URL != "",
	}
}

// githubActivityLabel is the row's title line: repo#number for a pull request
// or issue, and @login for a follower or stargazer.
func githubActivityLabel(event githubActivity) string {
	switch event.Kind {
	case githubActivityPR, githubActivityIssue:
		if event.Repo != "" {
			return fmt.Sprintf("%s#%d", event.Repo, event.Number)
		}
		if event.Number > 0 {
			return fmt.Sprintf("#%d", event.Number)
		}
		return "@" + event.Login
	default:
		return "@" + event.Login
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
	case githubActivityPR:
		return githubActionText(githubPRVerb(event), event.Title)
	case githubActivityIssue:
		return githubActionText(githubIssueVerb(event), event.Title)
	default:
		return ""
	}
}

func githubPRVerb(event githubActivity) string {
	if event.IsDraft {
		return "draft PR"
	}
	switch event.State {
	case "MERGED":
		return "merged PR"
	case "CLOSED":
		return "closed PR"
	default:
		return "open PR"
	}
}

func githubIssueVerb(event githubActivity) string {
	if event.State == "CLOSED" {
		return "closed issue"
	}
	return "open issue"
}

func githubActionText(verb, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return verb
	}
	return verb + " · " + title
}

func githubActivityGlyph(event githubActivity) rune {
	switch event.Kind {
	case githubActivityFollower:
		return theme.GitHubFollowGlyph
	case githubActivityStar:
		return theme.GitHubStarGlyph
	case githubActivityPR:
		return theme.GitHubPRGlyph
	case githubActivityIssue:
		return theme.GitHubIssueGlyph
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
	case githubTabWorkID:
		return githubTabWork, true
	case githubTabSocialID:
		return githubTabSocial, true
	default:
		return 0, false
	}
}

// githubActivityEvents flattens the GraphQL recent-follower order and the
// starred_at-sorted stargazers. Followers carry no time; stars do.
func githubActivityEvents(followers github.Followers, stars []github.Star) []githubActivity {
	events := make([]githubActivity, 0, len(followers.Logins))
	for _, login := range followers.Logins {
		page := github.ProfileURL(login)
		if page == "" {
			continue
		}
		events = append(events, githubActivity{
			ID:    "follower:" + login,
			Kind:  githubActivityFollower,
			Login: login,
			URL:   page,
		})
	}
	starStart := len(events)
	for _, star := range stars {
		for _, recent := range star.Recent {
			page := github.ProfileURL(recent.Login)
			if page == "" {
				continue
			}
			events = append(events, githubActivity{
				ID:     "star:" + star.Repo + ":" + recent.Login,
				Kind:   githubActivityStar,
				Login:  recent.Login,
				Repo:   star.Repo,
				URL:    page,
				SeenAt: recent.StarredAt,
			})
		}
	}
	sort.SliceStable(events[starStart:], func(i, j int) bool {
		return events[starStart+i].SeenAt.After(events[starStart+j].SeenAt)
	})
	return events
}

func githubSnapshotHasFollowers(snapshot github.ActivitySnapshot) bool {
	return snapshot.HasFollowers || snapshot.Followers.Logins != nil || snapshot.Followers.Total > 0
}

func githubSnapshotHasStars(snapshot github.ActivitySnapshot) bool {
	return snapshot.HasStars || snapshot.Stars != nil
}

func githubSnapshotHasWorkItems(snapshot github.ActivitySnapshot) bool {
	return snapshot.HasWorkItems || snapshot.WorkItems != nil
}

func githubSnapshotUsable(snapshot github.ActivitySnapshot) bool {
	return snapshot.Login != "" &&
		(githubSnapshotHasFollowers(snapshot) || githubSnapshotHasStars(snapshot) ||
			githubSnapshotHasWorkItems(snapshot))
}

func githubActivityEventsFromSnapshot(snapshot github.ActivitySnapshot) []githubActivity {
	var followers github.Followers
	if githubSnapshotHasFollowers(snapshot) {
		followers = snapshot.Followers
	}
	var stars []github.Star
	if githubSnapshotHasStars(snapshot) {
		stars = snapshot.Stars
	}
	events := githubActivityEvents(followers, stars)
	if githubSnapshotHasWorkItems(snapshot) {
		for _, item := range snapshot.WorkItems {
			event := githubWorkItemActivity(item)
			if event.ID != "" {
				events = append(events, event)
			}
		}
	}
	return events
}

func githubWorkItemActivity(item github.WorkItem) githubActivity {
	kind := githubActivityPR
	prefix := "pr:"
	switch item.Kind {
	case "PullRequest":
	case "Issue":
		kind = githubActivityIssue
		prefix = "issue:"
	default:
		return githubActivity{}
	}
	return githubActivity{
		ID:      prefix + item.Repo + "#" + fmt.Sprintf("%d", item.Number),
		Kind:    kind,
		Login:   item.Author,
		Repo:    item.Repo,
		Number:  item.Number,
		Title:   item.Title,
		State:   item.State,
		IsDraft: item.IsDraft,
		URL:     item.URL,
		SeenAt:  item.UpdatedAt,
	}
}

// applyGitHubActivity keeps the legacy followers+stars path compiling for
// cmd/obar/main.go until it is wired to Activity(). It uses the same baseline,
// deduplication and chronological merge as the snapshot path.
func applyGitHubActivity(card *githubCard, followers github.Followers, stars []github.Star, now time.Time) []githubActivity {
	return applyGitHubActivityEvents(card, githubActivityEvents(followers, stars), "", now)
}

// applyGitHubActivitySnapshot applies one combined Activity snapshot. A
// partial response only overwrites the sections it actually returned, so a
// missing section never wipes cached followers, stars or work items.
func applyGitHubActivitySnapshot(card *githubCard, snapshot github.ActivitySnapshot, now time.Time) []githubActivity {
	hasFollowers := githubSnapshotHasFollowers(snapshot)
	hasStars := githubSnapshotHasStars(snapshot)
	hasWorkItems := githubSnapshotHasWorkItems(snapshot)
	if hasFollowers {
		card.followers = snapshot.Followers
		card.followersOK = true
		card.followersErr = nil
	}
	if hasStars {
		card.stars = snapshot.Stars
		card.starsOK = true
		card.starsErr = nil
	}
	if hasWorkItems {
		card.workItems = snapshot.WorkItems
	}
	if !githubSnapshotUsable(snapshot) {
		return nil
	}
	card.activityErr = snapshot.PartialErr
	return applyGitHubActivityEvents(card, githubActivityEventsFromSnapshot(snapshot), snapshot.Login, now)
}

func applyGitHubActivityEvents(card *githubCard, events []githubActivity, viewerLogin string, now time.Time) []githubActivity {
	wasBaseline := card.activityBaseline
	if !wasBaseline {
		card.activityBaseline = true
		card.activitySeen = make(map[string]bool, len(events))
	} else if card.activitySeen == nil {
		card.activitySeen = make(map[string]bool)
	}

	previous := make(map[string]githubActivity, len(card.activity))
	for _, event := range card.activity {
		previous[event.ID] = event
	}

	visible := make([]githubActivity, 0, len(events))
	for _, event := range events {
		if event.ID == "" {
			continue
		}
		if dismissedAt, dismissed := card.activityDismissed[event.ID]; dismissed {
			updatedWork := (event.Kind == githubActivityPR || event.Kind == githubActivityIssue) &&
				event.SeenAt.After(dismissedAt)
			if !updatedWork {
				continue
			}
			delete(card.activityDismissed, event.ID)
		}
		visible = append(visible, event)
	}

	newEvents := make([]githubActivity, 0)
	for _, event := range visible {
		if card.activitySeen[event.ID] {
			// A seen PR or issue that moved to a newer UpdatedAt is worth
			// another toast, but the user's own edits are not. The bounded
			// activityUpdated cache outlives the 12 visible rows, so an item
			// that scrolled away still reports a later update.
			if githubTimestamped(event.Kind) {
				prior, found := card.activityUpdated[event.ID]
				if !found {
					if visible, ok := previous[event.ID]; ok {
						prior, found = visible.SeenAt, true
					}
				}
				ownEdit := githubOwnedByViewer(event, viewerLogin)
				if wasBaseline && !ownEdit && found && event.SeenAt.After(prior) {
					newEvents = append(newEvents, event)
				}
				githubRememberActivityUpdate(card, event.ID, event.SeenAt)
			}
			continue
		}
		card.activitySeen[event.ID] = true
		if githubTimestamped(event.Kind) {
			githubRememberActivityUpdate(card, event.ID, event.SeenAt)
		}
		if !wasBaseline {
			continue
		}
		if githubTimestamped(event.Kind) && githubOwnedByViewer(event, viewerLogin) {
			continue
		}
		newEvents = append(newEvents, event)
	}

	if !wasBaseline {
		card.activity = buildActivityFeed(visible)
	} else {
		combined := make([]githubActivity, 0, len(visible)+len(card.activity))
		combined = append(combined, visible...)
		combined = append(combined, card.activity...)
		card.activity = buildActivityFeed(combined)
	}
	return buildActivityFeed(newEvents)
}

func githubTimestamped(kind githubActivityKind) bool {
	switch kind {
	case githubActivityStar, githubActivityPR, githubActivityIssue:
		return true
	default:
		return false
	}
}

func githubOwnedByViewer(event githubActivity, viewerLogin string) bool {
	return viewerLogin != "" && event.Login != "" &&
		strings.EqualFold(event.Login, viewerLogin)
}

// githubRememberActivityUpdate keeps the newest timestamp per timestamped
// event independently of the capped visible feed, pruning the oldest entries
// once the cache grows past its bound.
func githubRememberActivityUpdate(card *githubCard, id string, seenAt time.Time) {
	if card == nil || id == "" || seenAt.IsZero() {
		return
	}
	if card.activityUpdated == nil {
		card.activityUpdated = make(map[string]time.Time)
	}
	if prior, found := card.activityUpdated[id]; found && !seenAt.After(prior) {
		return
	}
	card.activityUpdated[id] = seenAt
	githubPruneActivityStamps(card.activityUpdated, githubActivityUpdateLimit)
}

func githubPruneActivityStamps(stamps map[string]time.Time, limit int) {
	if len(stamps) <= limit {
		return
	}
	type stamp struct {
		id   string
		seen time.Time
	}
	entries := make([]stamp, 0, len(stamps))
	for eventID, seen := range stamps {
		entries = append(entries, stamp{id: eventID, seen: seen})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].seen.Equal(entries[j].seen) {
			return entries[i].id < entries[j].id
		}
		return entries[i].seen.Before(entries[j].seen)
	})
	for len(entries) > limit {
		delete(stamps, entries[0].id)
		entries = entries[1:]
	}
}

// applyGitHubActivityCleared dismisses the visible events of one scope. The
// IDs stay hidden across identical snapshots; a PR or issue with a newer
// UpdatedAt removes its dismissal and reappears. The other scope's rows are
// left untouched, so clearing PRs & Issues can never wipe Social.
func applyGitHubActivityCleared(card *githubCard, scope githubActivityScope, now time.Time) bool {
	if card == nil || len(card.activity) == 0 {
		return false
	}
	if card.activitySeen == nil {
		card.activitySeen = make(map[string]bool)
	}
	if card.activityUpdated == nil {
		card.activityUpdated = make(map[string]time.Time)
	}
	if card.activityDismissed == nil {
		card.activityDismissed = make(map[string]time.Time)
	}
	kept := make([]githubActivity, 0, len(card.activity))
	for _, event := range card.activity {
		if githubActivityKindScope(event.Kind) != scope {
			kept = append(kept, event)
			continue
		}
		if event.ID == "" {
			continue
		}
		stamp := event.SeenAt
		if stamp.IsZero() {
			stamp = now
		}
		card.activitySeen[event.ID] = true
		card.activityUpdated[event.ID] = stamp
		card.activityDismissed[event.ID] = stamp
	}
	if len(kept) == len(card.activity) {
		return false
	}
	githubPruneActivityStampsInScope(card.activityDismissed, scope, githubActivityDismissLimit)
	githubPruneActivityStamps(card.activityUpdated, githubActivityUpdateLimit)
	if len(kept) == 0 {
		card.activity = nil
	} else {
		card.activity = kept
	}
	return true
}

func githubActivityIDScope(id string) githubActivityScope {
	if strings.HasPrefix(id, "star:") || strings.HasPrefix(id, "follower:") {
		return githubScopeSocial
	}
	return githubScopeWork
}

func githubPruneActivityStampsInScope(stamps map[string]time.Time, scope githubActivityScope, limit int) {
	type stamp struct {
		id   string
		seen time.Time
	}
	entries := make([]stamp, 0, len(stamps))
	for eventID, seen := range stamps {
		if githubActivityIDScope(eventID) == scope {
			entries = append(entries, stamp{id: eventID, seen: seen})
		}
	}
	if len(entries) <= limit {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].seen.Equal(entries[j].seen) {
			return entries[i].id < entries[j].id
		}
		return entries[i].seen.Before(entries[j].seen)
	})
	for _, entry := range entries[:len(entries)-limit] {
		delete(stamps, entry.id)
	}
}

// buildActivityFeed deduplicates by ID and keeps the newest timestamped events
// of each group: up to githubActivityEventLimit PR/issue updates and up to
// githubActivityEventLimit star events, so a burst of stars can never push out
// a merge. Followers carry no GitHub time, so they follow the timely rows and
// stay capped at three.
func buildActivityFeed(events []githubActivity) []githubActivity {
	indexByID := make(map[string]int, len(events))
	merged := make([]githubActivity, 0, len(events))
	for _, event := range events {
		if event.ID == "" {
			continue
		}
		if index, found := indexByID[event.ID]; found {
			if event.SeenAt.After(merged[index].SeenAt) {
				merged[index] = event
			}
			continue
		}
		indexByID[event.ID] = len(merged)
		merged = append(merged, event)
	}

	work := make([]githubActivity, 0, len(merged))
	social := make([]githubActivity, 0, len(merged))
	followers := make([]githubActivity, 0, githubFollowerLimit)
	for _, event := range merged {
		switch githubActivityKindScope(event.Kind) {
		case githubScopeWork:
			work = append(work, event)
		case githubScopeSocial:
			if event.Kind == githubActivityFollower {
				followers = append(followers, event)
				continue
			}
			social = append(social, event)
		}
	}
	sortActivityNewestFirst(work)
	sortActivityNewestFirst(social)
	if len(work) > githubActivityEventLimit {
		work = work[:githubActivityEventLimit]
	}
	if len(social) > githubActivityEventLimit {
		social = social[:githubActivityEventLimit]
	}
	if len(followers) > githubFollowerLimit {
		followers = followers[:githubFollowerLimit]
	}

	timestamped := make([]githubActivity, 0, len(work)+len(social))
	timestamped = append(timestamped, work...)
	timestamped = append(timestamped, social...)
	sortActivityNewestFirst(timestamped)
	return append(timestamped, followers...)
}

func sortActivityNewestFirst(events []githubActivity) {
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].SeenAt.After(events[j].SeenAt)
	})
}

// githubToastContent turns one activity event into the in-shell toast text and
// the page its default action opens.
func githubToastContent(event githubActivity) (title, body, page string) {
	switch event.Kind {
	case githubActivityFollower:
		return "New follower", "@" + event.Login, event.URL
	case githubActivityStar:
		return "New star", fmt.Sprintf("@%s starred %s", event.Login, event.Repo), event.URL
	case githubActivityPR:
		return githubPRToastTitle(event), githubWorkItemToastBody(event), event.URL
	case githubActivityIssue:
		title := "Issue update"
		if event.State == "CLOSED" {
			title = "Issue closed"
		}
		return title, githubWorkItemToastBody(event), event.URL
	default:
		return "", "", ""
	}
}

func githubPRToastTitle(event githubActivity) string {
	if event.IsDraft {
		return "Draft pull request"
	}
	switch event.State {
	case "MERGED":
		return "Pull request merged"
	case "CLOSED":
		return "Pull request closed"
	default:
		return "Pull request update"
	}
}

func githubWorkItemToastBody(event githubActivity) string {
	label := fmt.Sprintf("%s#%d", event.Repo, event.Number)
	if title := strings.TrimSpace(event.Title); title != "" {
		return label + " · " + title
	}
	return label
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

// githubRefreshTick reports whether a shared 2 s tick is the fixed 120 s
// notifications poll. The event loop uses githubNotificationsDue instead so a
// larger X-Poll-Interval can stretch the cadence.
func githubRefreshTick(tick int) bool {
	const notificationsTicks = 60
	return tick > 0 && tick%notificationsTicks == 0
}

// githubPollIntervalFloor keeps notifications at least two minutes apart even
// when GitHub asks for a faster poll.
func githubPollIntervalFloor(interval time.Duration) time.Duration {
	if interval < githubMinPollInterval {
		return githubMinPollInterval
	}
	return interval
}

// githubPollIntervalNext keeps the current cadence when GitHub sent no
// interval and otherwise adopts the advertised value with the 120 s floor.
func githubPollIntervalNext(current, advertised time.Duration) time.Duration {
	if advertised <= 0 {
		return current
	}
	return githubPollIntervalFloor(advertised)
}

// githubNotificationsDue reports whether the shared tick may start another
// notifications read. It measures from the newest attempt or success, so a
// failed read waits for the whole interval instead of retrying every tick.
func githubNotificationsDue(lastAttempt, lastSuccess, now time.Time, interval time.Duration) bool {
	interval = githubPollIntervalFloor(interval)
	last := lastAttempt
	if lastSuccess.After(last) {
		last = lastSuccess
	}
	if last.IsZero() {
		return true
	}
	return now.Sub(last) >= interval
}

// githubProfileTick reports whether a shared 2 s tick is the 30-minute profile
// poll that seeds the new-activity toasts.
func githubProfileTick(tick int) bool {
	const profileTicks = 900
	return tick > 0 && tick%profileTicks == 0
}

// githubOpenFloor is the card-open floor: never less than 60 s, and at least
// GitHub's advertised poll interval so reopening the card cannot bypass a
// longer X-Poll-Interval.
func githubOpenFloor(pollInterval time.Duration) time.Duration {
	const minOpenFloor = 60 * time.Second
	if pollInterval < minOpenFloor {
		return minOpenFloor
	}
	return pollInterval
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

// githubMergeRateLimit keeps an already-active deadline when a later response
// reports a shorter one. Expired deadlines are dropped.
func githubMergeRateLimit(current, next, now time.Time) time.Time {
	if !current.After(now) {
		current = time.Time{}
	}
	if !next.After(now) {
		next = time.Time{}
	}
	if current.After(next) {
		return current
	}
	return next
}

// githubClearRateLimitIfExpired clears only a zero or already-expired
// deadline, so an unrelated endpoint's success cannot shorten an active one.
func githubClearRateLimitIfExpired(current, now time.Time) time.Time {
	if current.IsZero() || !now.Before(current) {
		return time.Time{}
	}
	return current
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

// applyGitHubMarkedRead drops the unread notification state after a successful
// mark-all-read. Activity is a separate feed and must survive the clear.
func applyGitHubMarkedRead(card *githubCard) {
	card.threads = nil
	card.threadsOK = true
	card.threadsErr = nil
	card.markReadErr = nil
	card.etag = ""
	card.lastModified = ""
}
