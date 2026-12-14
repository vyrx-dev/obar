package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/theme"
)

func githubTestView() githubCardView {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	return githubCardView{
		threads: []github.Thread{
			{
				ID:          "1",
				Repo:        "vyrx-dev/obar",
				Reason:      "review_requested",
				Title:       "Add the GitHub card",
				SubjectType: "PullRequest",
				UpdatedAt:   time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
				URL:         "https://github.com/vyrx-dev/obar/pull/88",
				Unread:      true,
			},
			{
				ID:          "2",
				Repo:        "vyrx-dev/tarang",
				Reason:      "ci_activity",
				Title:       "CI failed",
				SubjectType: "CheckSuite",
				UpdatedAt:   time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
				Unread:      true,
			},
			{
				ID:          "3",
				Repo:        "vyrx-dev/obar",
				Reason:      "mention",
				Title:       "Older read item",
				SubjectType: "Issue",
				UpdatedAt:   time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
				URL:         "https://github.com/vyrx-dev/obar/issues/3",
				Unread:      false,
			},
		},
		threadsOK:   true,
		followers:   github.Followers{Total: 42},
		followersOK: true,
		activity: []githubActivity{
			{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice",
				URL: "https://github.com/alice"},
			{ID: "star:vyrx-dev/tarang:dave", Kind: githubActivityStar, Login: "dave",
				Repo: "vyrx-dev/tarang", URL: "https://github.com/vyrx-dev/tarang", SeenAt: now},
		},
		activityOK:    true,
		now:           now,
		tab:           githubTabNotifications,
		enabled:       true,
		available:     true,
		authenticated: true,
	}
}

func githubItemByID(t *testing.T, items []menu.Item, id string) menu.Item {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("no item with id %q in %+v", id, items)
	return menu.Item{}
}

func githubHasLabel(items []menu.Item, label string) bool {
	for _, item := range items {
		if strings.Contains(item.Label, label) {
			return true
		}
	}
	return false
}

func TestGitHubTabsAndNotificationRows(t *testing.T) {
	header, items := githubMenuItems(githubTestView())
	if header.Title != "" {
		t.Fatalf("tabbed card kept a header title: %+v", header)
	}
	tabs := githubItemByID(t, items, "github:tabs")
	if len(tabs.Tabs) != 3 || tabs.ActiveTab != githubTabNotifications || !tabs.Pinned ||
		tabs.Height != theme.GitHubTabHeight {
		t.Fatalf("tabs = %+v", tabs)
	}
	if tabs.Tabs[0].Label != "Notifications 2" {
		t.Fatalf("notifications tab label = %q, want the unread count", tabs.Tabs[0].Label)
	}
	if tabs.Tabs[0].ID != githubTabNotificationsID || tabs.Tabs[1].ID != githubTabWorkID ||
		tabs.Tabs[2].ID != githubTabSocialID {
		t.Fatalf("tab ids = %+v", tabs.Tabs)
	}
	if tabs.Tabs[1].Label != "PRs & Issues" || tabs.Tabs[2].Label != "Social" {
		t.Fatalf("work/social labels = %+v", tabs.Tabs)
	}
	if tabs.ActionID != githubRefreshID || tabs.ActionID2 != githubMarkReadID || !tabs.Pinned {
		t.Fatalf("tab actions = %+v", tabs)
	}
	if tabs.ActionDisabled2 {
		t.Fatal("global clear-all is disabled while unread notifications exist")
	}

	thread := githubItemByID(t, items, githubThreadID+"1")
	if thread.Label != "Add the GitHub card" ||
		thread.FeedSource != "vyrx-dev/obar" ||
		thread.FeedReason != "review requested" ||
		thread.FeedTypeIcon != theme.GitHubPRGlyph ||
		!thread.FeedUnread || thread.FeedRead ||
		thread.Trailing != "2h" || !thread.KeepOpen || thread.Static || thread.NoHover ||
		thread.ActionID != githubMarkThreadID+"1" || thread.ActionIcon != githubMarkReadIcon ||
		thread.Height != theme.GitHubFeedRowHeight || !thread.Feed {
		t.Fatalf("notification row = %+v", thread)
	}
	static := githubItemByID(t, items, githubThreadID+"2")
	if static.Static || static.KeepOpen || static.ActionID != githubMarkThreadID+"2" {
		t.Fatalf("a thread without a URL must stay a card with a mark-read action: %+v", static)
	}
	read := githubItemByID(t, items, githubThreadID+"3")
	if read.FeedUnread || !read.FeedRead || read.ActionID != "" {
		t.Fatalf("read row = %+v", read)
	}

	if gap := githubItemByID(t, items, "github:top-gap"); !gap.Spacer || gap.Height != 6 || !gap.Pinned {
		t.Fatalf("top spacer = %+v, want a pinned 6 px spacer", gap)
	}

	for id, want := range map[string]int{
		githubTabNotificationsID: githubTabNotifications,
		githubTabWorkID:          githubTabWork,
		githubTabSocialID:        githubTabSocial,
	} {
		tab, ok := githubTabForID(id)
		if !ok || tab != want {
			t.Fatalf("tab %q = %d/%v, want %d", id, tab, ok, want)
		}
	}
}

func TestGitHubSocialTabShowsFollowersAndStars(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabSocial
	_, items := githubMenuItems(view)
	tabs := githubItemByID(t, items, "github:tabs")
	if tabs.ActiveTab != githubTabSocial || tabs.ActionID2 != githubClearSocialID ||
		tabs.ActionIcon2 != githubMarkReadIcon || tabs.ActionDisabled2 {
		t.Fatalf("active social tabs = %+v", tabs)
	}
	for _, id := range []string{"github:thread:1", "github:thread:3"} {
		for _, item := range items {
			if item.ID == id {
				t.Fatalf("social tab kept notification row %q", id)
			}
		}
	}
	alice := githubItemByID(t, items, "github:activity:follower:alice")
	if !alice.AvatarRow || alice.AvatarInitial != "A" || alice.Label != "@alice" ||
		alice.AvatarAction != "started following you" || alice.Trailing != "" ||
		alice.AvatarGlyph != theme.GitHubFollowGlyph || alice.NoHover ||
		alice.Height != theme.GitHubActivityRowHeight {
		t.Fatalf("follower row = %+v", alice)
	}
	dave := githubItemByID(t, items, "github:activity:star:vyrx-dev/tarang:dave")
	if !dave.AvatarRow || dave.AvatarAction != "starred vyrx-dev/tarang" ||
		dave.Label != "@dave" || dave.AvatarGlyph != theme.GitHubStarGlyph {
		t.Fatalf("star row = %+v", dave)
	}
	if githubHasLabel(items, "42 followers") {
		t.Fatalf("social tab still renders the follower total footer: %+v", items)
	}
	for _, item := range items {
		if item.Section && (item.Label == "pull requests & issues" || item.Label == "stars & followers") {
			t.Fatalf("a dedicated tab still drew an inner section heading: %+v", item)
		}
	}
}

func TestGitHubWorkTabShowsOnlyPullRequestsAndIssues(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabWork
	view.activity = []githubActivity{
		{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice",
			URL: "https://github.com/alice"},
		{ID: "star:new", Kind: githubActivityStar, Login: "new",
			Repo: "vyrx-dev/obar", URL: "https://github.com/new",
			SeenAt: view.now.Add(-time.Hour)},
		{ID: "pr:1", Kind: githubActivityPR, Login: "carol",
			Repo: "vyrx-dev/obar", Number: 81, Title: "Fix", State: "OPEN",
			URL:    "https://github.com/vyrx-dev/obar/pull/81",
			SeenAt: view.now.Add(-30 * time.Minute)},
		{ID: "issue:1", Kind: githubActivityIssue, Login: "bob",
			Repo: "vyrx-dev/obar", Number: 40, Title: "Crash", State: "OPEN",
			URL:    "https://github.com/vyrx-dev/obar/issues/40",
			SeenAt: view.now.Add(-2 * time.Hour)},
	}
	_, items := githubMenuItems(view)

	tabs := githubItemByID(t, items, "github:tabs")
	if tabs.ActiveTab != githubTabWork || tabs.ActionID2 != githubClearWorkID ||
		tabs.ActionIcon2 != githubMarkReadIcon || tabs.ActionDisabled2 {
		t.Fatalf("active work tabs = %+v", tabs)
	}

	pr := updateRow(t, items, "github:activity:pr:1")
	issue := updateRow(t, items, "github:activity:issue:1")
	if pr.AvatarAction != "open PR · Fix" || issue.AvatarAction != "open issue · Crash" {
		t.Fatalf("work rows = %+v / %+v", pr, issue)
	}
	if prIndex, issueIndex := updateItemIndex(t, items, pr.ID), updateItemIndex(t, items, issue.ID); prIndex >= issueIndex {
		t.Fatalf("work rows are not newest-first: %d >= %d", prIndex, issueIndex)
	}
	for _, item := range items {
		if item.ID == "github:activity:follower:alice" || item.ID == "github:activity:star:new" {
			t.Fatalf("work tab kept social row %q", item.ID)
		}
		if item.Section {
			t.Fatalf("work tab drew an inner section heading: %+v", item)
		}
	}
}

func TestGitHubEmptyAndLoadingStates(t *testing.T) {
	view := githubTestView()
	view.threads = nil
	_, items := githubMenuItems(view)
	if !githubHasLabel(items, "all caught up") {
		t.Fatalf("notifications empty = %+v", items)
	}
	for _, item := range items {
		if item.Feed && item.Static && item.Label == "all caught up" {
			if item.Height != theme.GitHubFeedRowHeight {
				t.Fatalf("notification empty row height = %d", item.Height)
			}
		}
	}

	view = githubTestView()
	view.tab = githubTabWork
	view.activity = nil
	_, items = githubMenuItems(view)
	if !githubHasLabel(items, "all caught up") {
		t.Fatalf("work empty = %+v", items)
	}
	for _, item := range items {
		if item.AvatarRow && item.Static && item.Label == "all caught up" {
			if item.Height != theme.GitHubActivityRowHeight {
				t.Fatalf("work empty row height = %d", item.Height)
			}
		}
	}
	tabs := githubItemByID(t, items, "github:tabs")
	if tabs.ActionID2 != githubClearWorkID || tabs.ActionIcon2 != githubMarkReadIcon ||
		!tabs.ActionDisabled2 {
		t.Fatalf("empty work clear button = %+v", tabs)
	}

	view.tab = githubTabSocial
	_, items = githubMenuItems(view)
	tabs = githubItemByID(t, items, "github:tabs")
	if tabs.ActionID2 != githubClearSocialID || tabs.ActionIcon2 != githubMarkReadIcon ||
		!tabs.ActionDisabled2 {
		t.Fatalf("empty social clear button = %+v", tabs)
	}

	// A tab with nothing in its own group still reports an empty state, even
	// when the other group has rows.
	view = githubTestView()
	view.tab = githubTabWork
	view.activity = []githubActivity{{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice"}}
	_, items = githubMenuItems(view)
	if !githubHasLabel(items, "all caught up") {
		t.Fatalf("work tab with only social rows = %+v", items)
	}
	view.tab = githubTabSocial
	view.activity = []githubActivity{{ID: "pr:1", Kind: githubActivityPR, Repo: "vyrx-dev/obar", Number: 1}}
	_, items = githubMenuItems(view)
	if !githubHasLabel(items, "all caught up") {
		t.Fatalf("social tab with only work rows = %+v", items)
	}

	loading := githubCardView{enabled: true, available: true, authenticated: true}
	_, loadingItems := githubMenuItems(loading)
	if !githubHasLabel(loadingItems, "loading…") {
		t.Fatalf("notifications loading = %+v", loadingItems)
	}
	loading.tab = githubTabWork
	_, loadingItems = githubMenuItems(loading)
	if !githubHasLabel(loadingItems, "loading…") {
		t.Fatalf("work loading = %+v", loadingItems)
	}
	loading.tab = githubTabSocial
	_, loadingItems = githubMenuItems(loading)
	if !githubHasLabel(loadingItems, "loading…") {
		t.Fatalf("social loading = %+v", loadingItems)
	}
}

func TestGitHubMarkReadRowOnlyOnNotifications(t *testing.T) {
	view := githubTestView()
	view.markReadErr = github.Failure{Kind: github.KindScope}
	_, items := githubMenuItems(view)
	found := false
	for _, item := range items {
		if item.DetailCritical && item.Label == "github access denied" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no mark-read failure row in %+v", items)
	}

	for _, tab := range []int{githubTabWork, githubTabSocial} {
		view.tab = tab
		_, items = githubMenuItems(view)
		for _, item := range items {
			if item.DetailCritical && item.Label == "github access denied" {
				t.Fatalf("activity tab %d showed the notification write error", tab)
			}
		}
	}
}

func TestGitHubRateLimitRowKeepsCachedRows(t *testing.T) {
	view := githubTestView()
	view.rateLimitedUntil = view.now.Add(2 * time.Minute)
	_, items := githubMenuItems(view)
	found := false
	for _, item := range items {
		if item.Label == "rate limited, resets in 2m" {
			found = true
			if !item.Pinned {
				t.Fatalf("rate-limit row is not pinned: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("no rate-limit row in %+v", items)
	}
	if githubItemByID(t, items, githubThreadID+"1").Label != "Add the GitHub card" {
		t.Fatal("rate limit hid the cached notification")
	}
}

func TestGitHubRateLimitText(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		until time.Time
		want  string
	}{
		{now.Add(30 * time.Second), "rate limited, resets in <1m"},
		{now.Add(90 * time.Second), "rate limited, resets in 2m"},
		{now.Add(2 * time.Hour), "rate limited, resets at 14:00"},
	}
	for _, test := range tests {
		if got := githubRateLimitText(test.until, now); got != test.want {
			t.Fatalf("text = %q, want %q", got, test.want)
		}
	}
}

func TestGitHubRefreshSpinnerAndMarkReadGating(t *testing.T) {
	view := githubTestView()
	view.spinning = true
	view.markingRead = true
	_, items := githubMenuItems(view)
	tabs := githubItemByID(t, items, "github:tabs")
	if !tabs.ActionSpin || !tabs.ActionDisabled || !tabs.ActionDisabled2 {
		t.Fatalf("tabs while reading = %+v", tabs)
	}

	view = githubTestView()
	view.threads = nil
	_, items = githubMenuItems(view)
	tabs = githubItemByID(t, items, "github:tabs")
	if !tabs.ActionDisabled2 {
		t.Fatal("global clear-all is enabled with no unread threads")
	}

	view = githubTestView()
	view.tab = githubTabWork
	view.activity = []githubActivity{{ID: "pr:1", Kind: githubActivityPR,
		Login: "alice", Repo: "vyrx-dev/obar", Number: 1, State: "OPEN",
		SeenAt: view.now.Add(-time.Hour)}}
	_, items = githubMenuItems(view)
	tabs = githubItemByID(t, items, "github:tabs")
	if tabs.ActionID2 != githubClearWorkID || tabs.ActionIcon2 != githubMarkReadIcon ||
		tabs.ActionDisabled2 {
		t.Fatalf("work tab clear button = %+v", tabs)
	}
	if tab := githubTabScope(githubTabWork); tab != githubScopeWork {
		t.Fatalf("work tab scope = %v", tab)
	}
	if tab := githubTabScope(githubTabSocial); tab != githubScopeSocial {
		t.Fatalf("social tab scope = %v", tab)
	}
	if tab := githubTabScope(githubTabNotifications); tab != githubScopeNone {
		t.Fatalf("notifications tab scope = %v", tab)
	}
}

func TestGitHubFailureClasses(t *testing.T) {
	tests := []struct {
		kind  github.FailureKind
		label string
	}{
		{github.KindAuth, "not signed in"},
		{github.KindScope, "github access denied"},
		{github.KindRateLimit, "rate limit reached"},
		{github.KindTimeout, "request timed out"},
		{github.KindUnavailable, "gh unavailable"},
		{github.KindDecode, "unreadable response"},
		{github.KindOther, "github request failed"},
	}
	for _, test := range tests {
		label, _ := githubFailureText(github.Failure{Kind: test.kind})
		if label != test.label {
			t.Fatalf("kind %d label = %q, want %q", test.kind, label, test.label)
		}
	}
}

func TestGitHubHiddenStates(t *testing.T) {
	view := githubTestView()
	view.available = false
	header, items := githubMenuItems(view)
	if len(items) != 1 || items[0].Label != "gh unavailable" || header.Title != "github" {
		t.Fatalf("unavailable items = %+v", items)
	}
	view = githubTestView()
	view.authenticated = false
	_, items = githubMenuItems(view)
	if len(items) != 1 || items[0].Label != "not signed in" {
		t.Fatalf("unauthenticated items = %+v", items)
	}
	view = githubTestView()
	view.enabled = false
	_, items = githubMenuItems(view)
	if len(items) != 1 || items[0].Label != "github disabled" {
		t.Fatalf("disabled items = %+v", items)
	}
}

func TestGitHubNotificationCap(t *testing.T) {
	view := githubTestView()
	view.threads = nil
	for index := 0; index < githubNotificationLimit+1; index++ {
		view.threads = append(view.threads, github.Thread{
			ID:        string(rune('a' + index)),
			Repo:      "vyrx-dev/obar",
			Reason:    "mention",
			Title:     "thread",
			UpdatedAt: view.now,
			Unread:    true,
		})
	}
	_, items := githubMenuItems(view)
	count := 0
	for _, item := range items {
		if strings.HasPrefix(item.ID, githubThreadID) {
			count++
		}
	}
	if count != githubNotificationLimit {
		t.Fatalf("notification rows = %d, want %d", count, githubNotificationLimit)
	}
}

func TestGitHubThreadURLLookup(t *testing.T) {
	threads := githubTestView().threads
	if got, ok := githubThreadURL(threads, githubThreadID+"1"); !ok || got != "https://github.com/vyrx-dev/obar/pull/88" {
		t.Fatalf("known thread = %q/%v", got, ok)
	}
	if _, ok := githubThreadURL(threads, githubThreadID+"2"); ok {
		t.Fatal("a thread without a URL resolved")
	}
	if _, ok := githubThreadURL(threads, "other:1"); ok {
		t.Fatal("a foreign row id resolved")
	}
}

func TestGitHubRefreshSchedule(t *testing.T) {
	for _, tick := range []int{60, 120, 240} {
		if !githubRefreshTick(tick) {
			t.Fatalf("tick %d is not the 120 s poll", tick)
		}
	}
	for _, tick := range []int{0, 1, 59, 61, 150} {
		if githubRefreshTick(tick) {
			t.Fatalf("tick %d triggered the notifications poll", tick)
		}
	}
}

func TestGitHubPollIntervalFloor(t *testing.T) {
	tests := map[time.Duration]time.Duration{
		0:                 githubMinPollInterval,
		time.Second:       githubMinPollInterval,
		119 * time.Second: githubMinPollInterval,
		120 * time.Second: githubMinPollInterval,
		180 * time.Second: 180 * time.Second,
		300 * time.Second: 300 * time.Second,
		10 * time.Minute:  10 * time.Minute,
	}
	for interval, want := range tests {
		if got := githubPollIntervalFloor(interval); got != want {
			t.Fatalf("githubPollIntervalFloor(%v) = %v, want %v", interval, got, want)
		}
	}
}

func TestGitHubPollIntervalNext(t *testing.T) {
	tests := []struct {
		current, advertised, want time.Duration
	}{
		{githubMinPollInterval, 0, githubMinPollInterval},
		{180 * time.Second, 0, 180 * time.Second},
		{120 * time.Second, 300 * time.Second, 300 * time.Second},
		{300 * time.Second, 60 * time.Second, githubMinPollInterval},
		{120 * time.Second, 180 * time.Second, 180 * time.Second},
	}
	for _, test := range tests {
		if got := githubPollIntervalNext(test.current, test.advertised); got != test.want {
			t.Fatalf("githubPollIntervalNext(%v, %v) = %v, want %v",
				test.current, test.advertised, got, test.want)
		}
	}
}

func TestGitHubNotificationsDue(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	if !githubNotificationsDue(time.Time{}, time.Time{}, now, githubMinPollInterval) {
		t.Fatal("the first poll was blocked")
	}
	if githubNotificationsDue(now.Add(-119*time.Second), time.Time{}, now, 0) {
		t.Fatal("a 119 s old attempt bypassed the 120 s floor")
	}
	if !githubNotificationsDue(now.Add(-120*time.Second), time.Time{}, now, 0) {
		t.Fatal("a 120 s old attempt was blocked")
	}
	if githubNotificationsDue(time.Time{}, now.Add(-179*time.Second), now, 180*time.Second) {
		t.Fatal("a 179 s old success ignored the 180 s interval")
	}
	if !githubNotificationsDue(time.Time{}, now.Add(-180*time.Second), now, 180*time.Second) {
		t.Fatal("a 180 s old success was blocked")
	}
	if githubNotificationsDue(time.Time{}, now.Add(-299*time.Second), now, 300*time.Second) {
		t.Fatal("a 299 s old success ignored the 300 s interval")
	}
	if !githubNotificationsDue(time.Time{}, now.Add(-300*time.Second), now, 300*time.Second) {
		t.Fatal("a 300 s old success was blocked")
	}
	if githubNotificationsDue(now.Add(-10*time.Second), now.Add(-100*time.Second), now, 120*time.Second) {
		t.Fatal("a newer attempt did not govern the next poll")
	}
	if githubNotificationsDue(now.Add(-100*time.Second), now.Add(-10*time.Second), now, 120*time.Second) {
		t.Fatal("a newer success did not govern the next poll")
	}
}

func TestGitHubFloors(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if !githubManualDue(time.Time{}, now) {
		t.Fatal("the first manual refresh was blocked")
	}
	if githubManualDue(now.Add(-59*time.Second), now) {
		t.Fatal("a 59 s old manual read bypassed the 60 s floor")
	}
	if !githubManualDue(now.Add(-60*time.Second), now) {
		t.Fatal("a 60 s old manual read was blocked")
	}

	if !githubOpenRefreshDue(time.Time{}, time.Time{}, now, time.Minute) {
		t.Fatal("the first open did not request a read")
	}
	if githubOpenRefreshDue(now.Add(-30*time.Second), time.Time{}, now, time.Minute) {
		t.Fatal("a 30 s old read bypassed the 60 s open floor")
	}
	if githubOpenRefreshDue(now.Add(-time.Minute), now, now, time.Minute) {
		t.Fatal("a newer failed attempt bypassed the tick")
	}
	if !githubOpenRefreshDue(now.Add(-time.Minute), now.Add(-2*time.Minute), now, time.Minute) {
		t.Fatal("a minute-old success did not refresh")
	}

	if !githubProfileDue(time.Time{}, time.Time{}, now) {
		t.Fatal("the first profile read was blocked")
	}
	if githubProfileDue(time.Time{}, now.Add(-29*time.Minute), now) {
		t.Fatal("a 29 min old profile bypassed the 30 min floor")
	}
	if !githubProfileDue(time.Time{}, now.Add(-30*time.Minute), now) {
		t.Fatal("a 30 min old profile was blocked")
	}
	if githubProfileDue(now, time.Time{}, now) {
		t.Fatal("a failed profile pass retried immediately")
	}
}

func TestGitHubOpenFloorHonorsAdvertisedPollInterval(t *testing.T) {
	if got := githubOpenFloor(0); got != time.Minute {
		t.Fatalf("githubOpenFloor(0) = %v, want 60s", got)
	}
	if got := githubOpenFloor(30 * time.Second); got != time.Minute {
		t.Fatalf("githubOpenFloor(30s) = %v, want 60s", got)
	}
	if got := githubOpenFloor(120 * time.Second); got != 120*time.Second {
		t.Fatalf("githubOpenFloor(120s) = %v, want 120s", got)
	}

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	floor := githubOpenFloor(10 * time.Minute)
	for _, name := range []string{"200", "304"} {
		t.Run(name, func(t *testing.T) {
			// Both a 200 and a 304 advance lastSuccess, so reopening 61 s
			// after either must not bypass the advertised 600 s interval.
			if githubOpenRefreshDue(now.Add(-61*time.Second), now.Add(-2*time.Minute), now, floor) {
				t.Fatal("a 61 s old open bypassed the 600 s advertised interval")
			}
			if !githubOpenRefreshDue(now.Add(-10*time.Minute), now.Add(-11*time.Minute), now, floor) {
				t.Fatal("an open past the advertised interval was blocked")
			}
		})
	}
}

func TestGitHubMergeRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	active := now.Add(5 * time.Minute)
	shorter := now.Add(2 * time.Minute)
	later := now.Add(10 * time.Minute)
	expired := now.Add(-time.Minute)
	tests := []struct {
		name          string
		current, next time.Time
		want          time.Time
	}{
		{"zero to active", time.Time{}, active, active},
		{"active to zero", active, time.Time{}, active},
		{"active to shorter", active, shorter, active},
		{"shorter to later", shorter, later, later},
		{"expired to active", expired, active, active},
		{"both expired", expired, expired.Add(-time.Minute), time.Time{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := githubMergeRateLimit(test.current, test.next, now); !got.Equal(test.want) {
				t.Fatalf("githubMergeRateLimit() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGitHubClearRateLimitIfExpired(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if got := githubClearRateLimitIfExpired(time.Time{}, now); !got.IsZero() {
		t.Fatalf("zero deadline = %v, want zero", got)
	}
	if got := githubClearRateLimitIfExpired(now.Add(-time.Second), now); !got.IsZero() {
		t.Fatalf("expired deadline = %v, want zero", got)
	}
	if got := githubClearRateLimitIfExpired(now, now); !got.IsZero() {
		t.Fatalf("deadline at now = %v, want zero", got)
	}
	active := now.Add(5 * time.Minute)
	if got := githubClearRateLimitIfExpired(active, now); !got.Equal(active) {
		t.Fatalf("active deadline = %v, want %v", got, active)
	}
}

func TestGitHubActivitySnapshotPreservesMissingSections(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	oldStar := githubActivity{ID: "star:vyrx-dev/obar:old", Kind: githubActivityStar,
		Login: "old", Repo: "vyrx-dev/obar", SeenAt: now.Add(-time.Hour),
		URL: "https://github.com/old"}
	oldPR := githubActivity{ID: "pr:vyrx-dev/obar#1", Kind: githubActivityPR,
		Login: "alice", Repo: "vyrx-dev/obar", Number: 1,
		SeenAt: now.Add(-2 * time.Hour), URL: "https://github.com/vyrx-dev/obar/pull/1"}
	card := githubCard{
		followers:        github.Followers{Total: 40, Logins: []string{"old"}},
		followersOK:      true,
		stars:            []github.Star{{Repo: "vyrx-dev/obar", Total: 5}},
		starsOK:          true,
		workItems:        []github.WorkItem{{Kind: "PullRequest", Repo: "vyrx-dev/obar", Number: 1}},
		activity:         []githubActivity{oldStar, oldPR},
		activityBaseline: true,
	}
	partial := github.Failure{Kind: github.KindOther}
	snapshot := github.ActivitySnapshot{
		Login:        "vyrx-dev",
		Followers:    github.Followers{Total: 43, Logins: []string{"new"}},
		HasFollowers: true,
		PartialErr:   partial,
	}
	applyGitHubActivitySnapshot(&card, snapshot, now)

	if card.followers.Total != 43 || len(card.followers.Logins) != 1 ||
		card.followers.Logins[0] != "new" {
		t.Fatalf("followers = %+v, want the returned section", card.followers)
	}
	if card.starsOK != true || len(card.stars) != 1 || card.stars[0].Total != 5 {
		t.Fatalf("missing stars wiped the cache: %+v", card.stars)
	}
	if len(card.workItems) != 1 || card.workItems[0].Number != 1 {
		t.Fatalf("missing work items wiped the cache: %+v", card.workItems)
	}
	if card.activityErr != partial {
		t.Fatalf("activityErr = %v, want the partial error", card.activityErr)
	}
	foundStar, foundPR := false, false
	for _, event := range card.activity {
		if event.ID == oldStar.ID {
			foundStar = true
		}
		if event.ID == oldPR.ID {
			foundPR = true
		}
	}
	if !foundStar || !foundPR {
		t.Fatalf("partial snapshot wiped feed history: %+v", card.activity)
	}

	empty := githubCard{}
	if events := applyGitHubActivitySnapshot(&empty, github.ActivitySnapshot{}, now); len(events) != 0 {
		t.Fatalf("invalid snapshot returned events: %+v", events)
	}
	if empty.activityBaseline {
		t.Fatal("invalid snapshot seeded the activity baseline")
	}
}

func githubTestWorkItem(number int, updated time.Time) github.WorkItem {
	return github.WorkItem{
		Kind: "PullRequest", Repo: "vyrx-dev/obar", Number: number,
		Title: fmt.Sprintf("PR %d", number), State: "OPEN", Author: "alice",
		UpdatedAt: updated,
		URL:       fmt.Sprintf("https://github.com/vyrx-dev/obar/pull/%d", number),
	}
}

func TestGitHubActivityUpdateCacheOutlivesVisibleRows(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	card := githubCard{}
	applyGitHubActivitySnapshot(&card, github.ActivitySnapshot{
		Login: "vyrx-dev", HasWorkItems: true,
		WorkItems: []github.WorkItem{githubTestWorkItem(1, now.Add(-100*time.Hour))},
	}, now)

	items := []github.WorkItem{githubTestWorkItem(1, now.Add(-100*time.Hour))}
	for number := 2; number <= 14; number++ {
		items = append(items, githubTestWorkItem(number, now.Add(-time.Duration(number)*time.Hour)))
	}
	applyGitHubActivitySnapshot(&card, github.ActivitySnapshot{
		Login: "vyrx-dev", HasWorkItems: true, WorkItems: items,
	}, now)

	pr1ID := "pr:vyrx-dev/obar#1"
	for _, event := range card.activity {
		if event.ID == pr1ID {
			t.Fatalf("PR 1 stayed in the 12-row feed: %+v", card.activity)
		}
	}

	updated := []github.WorkItem{githubTestWorkItem(1, now.Add(-time.Minute))}
	for number := 2; number <= 14; number++ {
		updated = append(updated, githubTestWorkItem(number, now.Add(-time.Duration(number)*time.Hour)))
	}
	newEvents := applyGitHubActivitySnapshot(&card, github.ActivitySnapshot{
		Login: "vyrx-dev", HasWorkItems: true, WorkItems: updated,
	}, now)
	found := false
	for _, event := range newEvents {
		if event.ID == pr1ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("scrolled-off PR update was not toasted: %+v", newEvents)
	}
	if len(card.activity) == 0 || card.activity[0].ID != pr1ID {
		t.Fatalf("updated PR not first in the feed: %+v", card.activity)
	}
}

func TestGitHubActivityUpdateCacheIsBounded(t *testing.T) {
	card := githubCard{}
	base := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	total := githubActivityUpdateLimit + 10
	for index := 0; index < total; index++ {
		githubRememberActivityUpdate(&card, fmt.Sprintf("pr:%d", index),
			base.Add(time.Duration(index)*time.Second))
	}
	if len(card.activityUpdated) != githubActivityUpdateLimit {
		t.Fatalf("cache = %d entries, want %d", len(card.activityUpdated), githubActivityUpdateLimit)
	}
	if _, found := card.activityUpdated["pr:0"]; found {
		t.Fatal("oldest entry was not pruned")
	}
	if _, found := card.activityUpdated[fmt.Sprintf("pr:%d", total-1)]; !found {
		t.Fatal("newest entry was pruned")
	}
}

func TestGitHubApplyActivityClearedHidesAndRestores(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	pr := githubActivity{ID: "pr:vyrx-dev/obar#1", Kind: githubActivityPR,
		Login: "alice", Repo: "vyrx-dev/obar", Number: 1, Title: "Fix",
		State: "OPEN", SeenAt: now.Add(-2 * time.Hour),
		URL: "https://github.com/vyrx-dev/obar/pull/1"}
	star := githubActivity{ID: "star:vyrx-dev/obar:dave", Kind: githubActivityStar,
		Login: "dave", Repo: "vyrx-dev/obar", SeenAt: now.Add(-3 * time.Hour),
		URL: "https://github.com/dave"}
	follower := githubActivity{ID: "follower:alice", Kind: githubActivityFollower,
		Login: "alice", URL: "https://github.com/alice"}
	card := githubCard{
		activity:         []githubActivity{pr, star, follower},
		activityBaseline: true,
	}
	if !applyGitHubActivityCleared(&card, githubScopeWork, now) {
		t.Fatal("clear returned false with visible work activity")
	}
	if len(card.activity) != 2 || card.activity[0].ID != star.ID || card.activity[1].ID != follower.ID {
		t.Fatalf("work clear touched the social feed: %+v", card.activity)
	}
	if len(card.activityDismissed) != 1 || !card.activityDismissed[pr.ID].Equal(pr.SeenAt) {
		t.Fatalf("work dismissals = %+v, want only the PR", card.activityDismissed)
	}
	if !card.activitySeen[pr.ID] || card.activitySeen[star.ID] || card.activitySeen[follower.ID] {
		t.Fatalf("work clear marked the wrong events seen: %+v", card.activitySeen)
	}
	if applyGitHubActivityCleared(&card, githubScopeWork, now) {
		t.Fatal("a second work clear reported a change")
	}
	if !applyGitHubActivityCleared(&card, githubScopeSocial, now) {
		t.Fatal("social clear returned false with visible social activity")
	}
	if card.activity != nil {
		t.Fatalf("social clear kept visible rows: %+v", card.activity)
	}
	if len(card.activityDismissed) != 3 ||
		!card.activityDismissed[pr.ID].Equal(pr.SeenAt) ||
		!card.activityDismissed[star.ID].Equal(star.SeenAt) ||
		!card.activityDismissed[follower.ID].Equal(now) {
		t.Fatalf("dismissed = %+v", card.activityDismissed)
	}
	for _, event := range []githubActivity{pr, star, follower} {
		if !card.activitySeen[event.ID] {
			t.Fatalf("%s missing from activitySeen", event.ID)
		}
		if _, found := card.activityUpdated[event.ID]; !found {
			t.Fatalf("%s missing from activityUpdated", event.ID)
		}
	}
	if applyGitHubActivityCleared(&card, githubScopeSocial, now) {
		t.Fatal("clear returned true with no visible social activity")
	}

	identical := github.ActivitySnapshot{
		Login:        "vyrx-dev",
		HasFollowers: true,
		Followers:    github.Followers{Total: 1, Logins: []string{"alice"}},
		HasStars:     true,
		Stars: []github.Star{{Repo: "vyrx-dev/obar", Total: 1,
			Recent: []github.StarEvent{{Login: "dave", StarredAt: star.SeenAt}}}},
		HasWorkItems: true,
		WorkItems:    []github.WorkItem{githubTestWorkItem(1, pr.SeenAt)},
	}
	if newEvents := applyGitHubActivitySnapshot(&card, identical, now); len(newEvents) != 0 {
		t.Fatalf("cleared items toasted again: %+v", newEvents)
	}
	if len(card.activity) != 0 {
		t.Fatalf("cleared items reappeared: %+v", card.activity)
	}

	fresh := github.ActivitySnapshot{
		Login:        "vyrx-dev",
		HasFollowers: true,
		Followers:    github.Followers{Total: 2, Logins: []string{"bob", "alice"}},
		HasStars:     true,
		Stars: []github.Star{{Repo: "vyrx-dev/obar", Total: 2,
			Recent: []github.StarEvent{
				{Login: "erin", StarredAt: now.Add(-10 * time.Minute)},
				{Login: "dave", StarredAt: star.SeenAt},
			}}},
		HasWorkItems: true,
		WorkItems: []github.WorkItem{
			githubTestWorkItem(1, pr.SeenAt),
			githubTestWorkItem(2, now.Add(-5*time.Minute)),
		},
	}
	newEvents := applyGitHubActivitySnapshot(&card, fresh, now)
	gotNew := make(map[string]bool, len(newEvents))
	for _, event := range newEvents {
		gotNew[event.ID] = true
	}
	if len(gotNew) != 3 || !gotNew["follower:bob"] ||
		!gotNew["star:vyrx-dev/obar:erin"] || !gotNew["pr:vyrx-dev/obar#2"] {
		t.Fatalf("new after clear = %+v, want follower/star/PR only", newEvents)
	}
	for _, event := range card.activity {
		switch event.ID {
		case pr.ID, star.ID, follower.ID:
			t.Fatalf("cleared item %s reappeared: %+v", event.ID, card.activity)
		}
	}

	updated := github.ActivitySnapshot{
		Login:        "vyrx-dev",
		HasFollowers: true,
		Followers:    fresh.Followers,
		HasStars:     true,
		Stars: []github.Star{{Repo: "vyrx-dev/obar", Total: 2,
			Recent: []github.StarEvent{
				{Login: "dave", StarredAt: now},
				{Login: "erin", StarredAt: now.Add(-10 * time.Minute)},
			}}},
		HasWorkItems: true,
		WorkItems: []github.WorkItem{
			githubTestWorkItem(1, now.Add(-time.Minute)),
			githubTestWorkItem(2, now.Add(-5*time.Minute)),
		},
	}
	newEvents = applyGitHubActivitySnapshot(&card, updated, now)
	foundPR := false
	for _, event := range newEvents {
		if event.ID == pr.ID {
			foundPR = true
			if !event.SeenAt.Equal(now.Add(-time.Minute)) {
				t.Fatalf("updated PR kept the old time: %+v", event)
			}
		}
	}
	if !foundPR {
		t.Fatalf("updated cleared PR did not return: %+v", newEvents)
	}
	if _, dismissed := card.activityDismissed[pr.ID]; dismissed {
		t.Fatal("updated PR kept its stale dismissal")
	}
	for _, event := range card.activity {
		if event.ID == star.ID {
			t.Fatalf("dismissed star returned without being a PR/issue update: %+v", card.activity)
		}
	}
}

func TestGitHubActivityDismissalsAreBounded(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	card := githubCard{activityDismissed: make(map[string]time.Time)}
	for index := 0; index < githubActivityDismissLimit; index++ {
		card.activityDismissed[fmt.Sprintf("star:old:%d", index)] =
			now.Add(-time.Duration(index+1) * time.Minute)
	}
	card.activityDismissed["pr:owner/repo#1"] = now.Add(-1000 * time.Minute)
	card.activity = []githubActivity{{ID: "follower:new", Kind: githubActivityFollower,
		Login: "new", URL: "https://github.com/new"}}
	if !applyGitHubActivityCleared(&card, githubScopeSocial, now) {
		t.Fatal("clear returned false")
	}
	if len(card.activityDismissed) != githubActivityDismissLimit+1 {
		t.Fatalf("dismissed cache = %d, want %d (256 social + 1 preserved work)",
			len(card.activityDismissed), githubActivityDismissLimit+1)
	}
	if _, found := card.activityDismissed[fmt.Sprintf("star:old:%d", githubActivityDismissLimit-1)]; found {
		t.Fatal("oldest social dismissal was not pruned")
	}
	if _, found := card.activityDismissed["follower:new"]; !found {
		t.Fatal("new dismissal was pruned")
	}
	if _, found := card.activityDismissed["pr:owner/repo#1"]; !found {
		t.Fatal("social clear evicted an older work dismissal")
	}
}

func TestGitHubRateLimitBackoff(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	reset := now.Add(2 * time.Minute)
	err := github.Failure{Kind: github.KindRateLimit, Reset: reset}
	if got := githubRateLimitUntil(err, now); !got.Equal(reset) {
		t.Fatalf("reset = %v, want %v", got, reset)
	}
	if !githubRateLimited(reset, reset.Add(-time.Second)) {
		t.Fatal("the backoff ended before the reset")
	}
	if githubRateLimited(reset, reset) {
		t.Fatal("the backoff stayed after the reset")
	}
	if !githubRateLimited(githubRateLimitUntil(github.Failure{Kind: github.KindRateLimit}, now), now) {
		t.Fatal("a reset-less rate limit did not fall back")
	}
	if githubRateLimited(time.Time{}, now) {
		t.Fatal("a zero reset is not rate limited")
	}
}

func TestGitHubFollowerTotalSurvivesPartialFailure(t *testing.T) {
	card := githubCard{}
	applyFollowers(&card, github.Followers{Total: 42}, github.Failure{Kind: github.KindTimeout})
	if card.followers.Total != 42 || !card.followersOK || card.followersErr == nil {
		t.Fatalf("partial followers = %+v", card.followers)
	}
	if len(card.followers.Logins) != 0 {
		t.Fatalf("partial followers invented recents: %+v", card.followers)
	}

	full := githubCard{}
	applyFollowers(&full, github.Followers{Total: 7, Logins: []string{"a"}}, nil)
	if full.followersErr != nil || len(full.followers.Logins) != 1 || full.followers.Total != 7 {
		t.Fatalf("full followers = %+v", full.followers)
	}
}

func TestGitHubMarkReadClearsOnlyTheRows(t *testing.T) {
	card := githubTestCard()
	card.activity = []githubActivity{{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice"}}
	applyGitHubMarkedRead(&card)
	if len(card.threads) != 0 || !card.threadsOK || card.markReadErr != nil ||
		card.etag != "" || card.lastModified != "" {
		t.Fatalf("card after mark read = %+v", card)
	}
	if len(card.activity) != 1 || card.activity[0].ID != "follower:alice" {
		t.Fatalf("mark read wiped the activity feed: %+v", card.activity)
	}
	if count, ok := githubBarLabel(card); count != 0 || !ok {
		t.Fatalf("label after mark read = %d/%v", count, ok)
	}
}

func githubTestCard() githubCard {
	return githubCard{
		threads:      []github.Thread{{ID: "1", Unread: true}},
		threadsOK:    true,
		etag:         `W/"x"`,
		lastModified: "now",
		markReadErr:  github.Failure{Kind: github.KindTimeout},
	}
}

func TestGitHubCardCountsAsADismissedCard(t *testing.T) {
	if !onlyDismissedCard(false, false, false, false, false, false, false, false, false, false, true) {
		t.Fatal("an open GitHub card did not consume the dismissing press")
	}
	if onlyDismissedCard(false, false, false, false, false, false, false, false, false, false, false) {
		t.Fatal("no open card reported a dismissal")
	}
}

func TestOpacityMenuListIncludesGitHub(t *testing.T) {
	githubMenu := &menu.Menu{}
	menus := opacityMenuList(map[*bar.Bar]*menu.Menu{}, map[*bar.Bar]*menu.Menu{nil: githubMenu})
	if len(menus) != 1 || menus[0] != githubMenu {
		t.Fatalf("opacity menus = %+v, want the GitHub card", menus)
	}
}

func TestGitHubManualStampIgnores304(t *testing.T) {
	previous := time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)
	now := previous.Add(10 * time.Minute)
	if got := githubManualStamp(previous, github.NotificationResult{NotModified: true}, true, now); !got.Equal(previous) {
		t.Fatalf("304 stamp = %v, want %v", got, previous)
	}
	if got := githubManualStamp(previous, github.NotificationResult{}, true, now); !got.Equal(now) {
		t.Fatalf("200 stamp = %v, want %v", got, now)
	}
	if got := githubManualStamp(previous, github.NotificationResult{}, false, now); !got.Equal(previous) {
		t.Fatalf("automatic stamp = %v, want %v", got, previous)
	}
}

func TestGitHubCardOverflowsThe372Cap(t *testing.T) {
	view := githubTestView()
	view.threads = nil
	for index := 0; index < githubNotificationLimit; index++ {
		view.threads = append(view.threads, github.Thread{
			ID:        string(rune('a' + index)),
			Repo:      "vyrx-dev/obar",
			Reason:    "mention",
			Title:     "thread",
			UpdatedAt: view.now,
			Unread:    true,
		})
	}
	_, items := githubMenuItems(view)
	if !items[0].Pinned {
		t.Fatal("the tab bar is not the pinned first row")
	}
	total := int32(0)
	for _, item := range items {
		height := item.Height
		if height == 0 {
			height = theme.MenuRowHeight
		}
		total += height
	}
	if total <= theme.GitHubMenuMaxHeight {
		t.Fatalf("card content %d does not overflow the %d cap", total, theme.GitHubMenuMaxHeight)
	}
}

func TestGitHubReadGate(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if !githubReadGate(false, time.Time{}, time.Time{}, now, false) {
		t.Fatal("an idle first read was blocked")
	}
	if githubReadGate(true, time.Time{}, time.Time{}, now, true) {
		t.Fatal("a read started while one was in flight")
	}
	if githubReadGate(false, now.Add(time.Minute), time.Time{}, now, true) {
		t.Fatal("a manual read ignored the rate-limit reset")
	}
	if githubReadGate(false, time.Time{}, now.Add(-30*time.Second), now, true) {
		t.Fatal("a manual read bypassed its 60 s floor")
	}
	if !githubReadGate(false, time.Time{}, now.Add(-time.Minute), now, true) {
		t.Fatal("a manual read past the floor was blocked")
	}
}

func TestGitHubActivitySnapshotChronologicalDedupeAndCaps(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	snapshot := github.ActivitySnapshot{
		Login: "vyrx-dev",
		Followers: github.Followers{
			Total: 42, Logins: []string{"f1", "f2", "f3", "f4"},
		},
		Stars: []github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
			{Login: "star-old", StarredAt: now.Add(-5 * time.Hour)},
			{Login: "star-mid", StarredAt: now.Add(-time.Hour)},
		}}},
		WorkItems: []github.WorkItem{
			{Kind: "PullRequest", Repo: "vyrx-dev/obar", Number: 81, Title: "Fix pagination",
				State: "OPEN", Author: "alice", UpdatedAt: now.Add(-10 * time.Minute),
				URL: "https://github.com/vyrx-dev/obar/pull/81"},
			{Kind: "Issue", Repo: "vyrx-dev/obar", Number: 40, Title: "Crash on startup",
				State: "OPEN", Author: "bob", UpdatedAt: now.Add(-2 * time.Hour),
				URL: "https://github.com/vyrx-dev/obar/issues/40"},
		},
	}

	card := githubCard{}
	if newEvents := applyGitHubActivitySnapshot(&card, snapshot, now); len(newEvents) != 0 {
		t.Fatalf("silent baseline returned events: %+v", newEvents)
	}
	wantIDs := []string{
		"pr:vyrx-dev/obar#81",
		"star:vyrx-dev/obar:star-mid",
		"issue:vyrx-dev/obar#40",
		"star:vyrx-dev/obar:star-old",
		"follower:f1", "follower:f2", "follower:f3",
	}
	if len(card.activity) != len(wantIDs) {
		t.Fatalf("feed = %+v, want %d rows", card.activity, len(wantIDs))
	}
	for index, want := range wantIDs {
		if card.activity[index].ID != want {
			t.Fatalf("feed[%d] = %q, want %q in %+v", index, card.activity[index].ID, want, card.activity)
		}
	}
	if len(card.workItems) != 2 || card.followers.Total != 42 || !card.followersOK {
		t.Fatalf("snapshot state = %+v", card)
	}

	later := now.Add(30 * time.Minute)
	updated := github.ActivitySnapshot{
		Login: "vyrx-dev",
		Followers: github.Followers{
			Total: 43, Logins: []string{"f0", "f1", "f2", "f3"},
		},
		Stars: []github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
			{Login: "star-new", StarredAt: later.Add(-2 * time.Minute)},
			{Login: "star-mid", StarredAt: now.Add(-time.Hour)},
			{Login: "star-old", StarredAt: now.Add(-5 * time.Hour)},
		}}},
		WorkItems: []github.WorkItem{
			{Kind: "PullRequest", Repo: "vyrx-dev/obar", Number: 81, Title: "Fix pagination",
				State: "OPEN", Author: "alice", UpdatedAt: later.Add(-5 * time.Minute),
				URL: "https://github.com/vyrx-dev/obar/pull/81"},
			{Kind: "Issue", Repo: "vyrx-dev/obar", Number: 40, Title: "Crash on startup",
				State: "OPEN", Author: "bob", UpdatedAt: now.Add(-2 * time.Hour),
				URL: "https://github.com/vyrx-dev/obar/issues/40"},
			{Kind: "PullRequest", Repo: "vyrx-dev/obar", Number: 82, Title: "Self WIP",
				State: "OPEN", Author: "vyrx-dev", UpdatedAt: later.Add(-time.Minute),
				URL: "https://github.com/vyrx-dev/obar/pull/82"},
		},
	}
	newEvents := applyGitHubActivitySnapshot(&card, updated, later)
	gotNew := make(map[string]bool, len(newEvents))
	for _, event := range newEvents {
		gotNew[event.ID] = true
	}
	if len(gotNew) != 3 || !gotNew["follower:f0"] ||
		!gotNew["star:vyrx-dev/obar:star-new"] ||
		!gotNew["pr:vyrx-dev/obar#81"] {
		t.Fatalf("new events = %+v, want carol/star/PR update only", newEvents)
	}
	if gotNew["pr:vyrx-dev/obar#82"] {
		t.Fatal("a self-authored PR produced a toast")
	}
	if gotNew["issue:vyrx-dev/obar#40"] {
		t.Fatal("an unchanged issue produced a toast")
	}

	if len(card.activity) < 3 || card.activity[0].ID != "pr:vyrx-dev/obar#82" ||
		card.activity[1].ID != "star:vyrx-dev/obar:star-new" ||
		card.activity[2].ID != "pr:vyrx-dev/obar#81" {
		t.Fatalf("feed order = %+v", card.activity)
	}
	pr81 := 0
	lastTimestamped := -1
	for index, event := range card.activity {
		if event.ID == "pr:vyrx-dev/obar#81" {
			pr81++
			if !event.SeenAt.Equal(later.Add(-5 * time.Minute)) {
				t.Fatalf("deduped PR kept the old time: %+v", event)
			}
		}
		if event.Kind != githubActivityFollower {
			lastTimestamped = index
		}
	}
	if pr81 != 1 {
		t.Fatalf("PR 81 appeared %d times in %+v", pr81, card.activity)
	}
	for index, event := range card.activity {
		if event.Kind == githubActivityFollower && index < lastTimestamped {
			t.Fatalf("follower row %q buried above timestamped activity", event.ID)
		}
	}
	if card.followers.Total != 43 || len(card.workItems) != 3 {
		t.Fatalf("updated state = %+v", card)
	}
}

func TestGitHubActivityFeedCapsTimestampedAndFollowerRows(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	events := make([]githubActivity, 0, 20)
	for index := 0; index < 15; index++ {
		events = append(events, githubActivity{
			ID:     fmt.Sprintf("pr:%d", index),
			Kind:   githubActivityPR,
			SeenAt: now.Add(-time.Duration(index) * time.Minute),
		})
	}
	for index := 0; index < 5; index++ {
		events = append(events, githubActivity{
			ID:   fmt.Sprintf("follower:%d", index),
			Kind: githubActivityFollower,
		})
	}
	feed := buildActivityFeed(events)
	if len(feed) != githubActivityEventLimit+githubFollowerLimit {
		t.Fatalf("feed = %d rows, want %d + %d",
			len(feed), githubActivityEventLimit, githubFollowerLimit)
	}
	for index := 0; index < githubActivityEventLimit; index++ {
		if feed[index].Kind != githubActivityPR ||
			!feed[index].SeenAt.After(feed[index+1].SeenAt) {
			t.Fatalf("timestamped rows not newest-first at %d: %+v", index, feed[index:index+2])
		}
	}
	for index := githubActivityEventLimit; index < len(feed); index++ {
		if feed[index].Kind != githubActivityFollower {
			t.Fatalf("follower rows not last: %+v", feed)
		}
	}
}

func TestGitHubActivityPRAndIssueRows(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabWork
	view.activity = []githubActivity{
		{ID: "pr:vyrx-dev/obar#81", Kind: githubActivityPR, Login: "alice",
			Repo: "vyrx-dev/obar", Number: 81, Title: "Fix pagination", State: "OPEN",
			SeenAt: view.now.Add(-5 * time.Minute),
			URL:    "https://github.com/vyrx-dev/obar/pull/81"},
		{ID: "issue:vyrx-dev/obar#40", Kind: githubActivityIssue, Login: "bob",
			Repo: "vyrx-dev/obar", Number: 40, Title: "Crash on startup", State: "OPEN",
			SeenAt: view.now.Add(-2 * time.Hour),
			URL:    "https://github.com/vyrx-dev/obar/issues/40"},
		{ID: "pr:vyrx-dev/obar#82", Kind: githubActivityPR, Login: "carol",
			Repo: "vyrx-dev/obar", Number: 82, Title: "WIP", State: "OPEN", IsDraft: true,
			SeenAt: view.now.Add(-time.Hour),
			URL:    "https://github.com/vyrx-dev/obar/pull/82"},
		{ID: "pr:vyrx-dev/obar#77", Kind: githubActivityPR, Login: "dave",
			Repo: "vyrx-dev/obar", Number: 77, Title: "Ship it", State: "MERGED",
			SeenAt: view.now.Add(-25 * time.Hour),
			URL:    "https://github.com/vyrx-dev/obar/pull/77"},
	}
	_, items := githubMenuItems(view)

	pr := githubItemByID(t, items, "github:activity:pr:vyrx-dev/obar#81")
	if !pr.AvatarRow || pr.AvatarGlyph != theme.GitHubPRGlyph ||
		pr.AvatarInitial != "A" || pr.Label != "vyrx-dev/obar#81" ||
		pr.AvatarAction != "open PR · Fix pagination" || pr.Trailing != "5m" ||
		!pr.KeepOpen || pr.Height != theme.GitHubActivityRowHeight {
		t.Fatalf("PR row = %+v", pr)
	}
	issue := githubItemByID(t, items, "github:activity:issue:vyrx-dev/obar#40")
	if issue.AvatarGlyph != theme.GitHubIssueGlyph ||
		issue.AvatarAction != "open issue · Crash on startup" || issue.Trailing != "2h" {
		t.Fatalf("issue row = %+v", issue)
	}
	draft := githubItemByID(t, items, "github:activity:pr:vyrx-dev/obar#82")
	if draft.AvatarAction != "draft PR · WIP" {
		t.Fatalf("draft row = %+v", draft)
	}
	merged := githubItemByID(t, items, "github:activity:pr:vyrx-dev/obar#77")
	if merged.AvatarAction != "merged PR · Ship it" || merged.Trailing != "1d" {
		t.Fatalf("merged row = %+v", merged)
	}
	if got, ok := githubActivityURL(view.activity, pr.ID); !ok ||
		got != "https://github.com/vyrx-dev/obar/pull/81" {
		t.Fatalf("PR URL = %q/%v", got, ok)
	}
}

func TestGitHubActivityBaselineAndNewEvents(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	card := githubCard{}
	baseline := applyGitHubActivity(&card,
		github.Followers{Total: 2, Logins: []string{"alice", "bob"}},
		[]github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
			{Login: "dave", StarredAt: now.Add(-time.Hour)},
		}}}, now)
	if len(baseline) != 0 || !card.activityBaseline || len(card.activity) != 3 {
		t.Fatalf("baseline = %v, card = %+v", baseline, card)
	}
	// Timestamped stars come first; followers carry no GitHub time.
	if card.activity[0].Login != "dave" || card.activity[0].Repo != "vyrx-dev/obar" ||
		card.activity[0].URL != "https://github.com/dave" {
		t.Fatalf("star order = %+v", card.activity)
	}
	if card.activity[1].Login != "alice" || card.activity[2].Login != "bob" {
		t.Fatalf("follower order = %+v", card.activity)
	}
	for _, login := range []string{"alice", "bob"} {
		if !card.activitySeen["follower:"+login] {
			t.Fatalf("follower %s missing from the silent baseline", login)
		}
	}

	later := now.Add(30 * time.Minute)
	newEvents := applyGitHubActivity(&card,
		github.Followers{Total: 3, Logins: []string{"carol", "alice", "bob"}},
		[]github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
			{Login: "erin", StarredAt: later.Add(-30 * time.Minute)},
			{Login: "dave", StarredAt: now.Add(-time.Hour)},
		}}}, later)
	if len(newEvents) != 2 || newEvents[1].Login != "carol" || newEvents[0].Login != "erin" {
		t.Fatalf("new events = %+v", newEvents)
	}
	if !newEvents[1].SeenAt.IsZero() {
		t.Fatalf("a follower row invented a follow time: %v", newEvents[1].SeenAt)
	}
	if !newEvents[0].SeenAt.Equal(later.Add(-30 * time.Minute)) {
		t.Fatalf("star time = %v, want the starred_at value", newEvents[0].SeenAt)
	}
	again := applyGitHubActivity(&card,
		github.Followers{Total: 3, Logins: []string{"carol", "alice", "bob"}},
		[]github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
			{Login: "erin", StarredAt: later.Add(-30 * time.Minute)},
			{Login: "dave", StarredAt: now.Add(-time.Hour)},
		}}}, later.Add(time.Minute))
	if len(again) != 0 {
		t.Fatalf("duplicate events = %+v", again)
	}
}

func TestGitHubToastContent(t *testing.T) {
	follower := githubActivity{Kind: githubActivityFollower, Login: "alice", URL: "https://github.com/alice"}
	title, body, page := githubToastContent(follower)
	if title != "New follower" || body != "@alice" || page != "https://github.com/alice" {
		t.Fatalf("follower toast = %q/%q/%q", title, body, page)
	}
	star := githubActivity{Kind: githubActivityStar, Login: "dave", Repo: "vyrx-dev/obar", URL: "https://github.com/dave"}
	title, body, page = githubToastContent(star)
	if title != "New star" || body != "@dave starred vyrx-dev/obar" || page != "https://github.com/dave" {
		t.Fatalf("star toast = %q/%q/%q", title, body, page)
	}
	pr := githubActivity{Kind: githubActivityPR, Repo: "vyrx-dev/obar", Number: 81,
		Title: "Fix pagination", State: "MERGED",
		URL: "https://github.com/vyrx-dev/obar/pull/81"}
	title, body, page = githubToastContent(pr)
	if title != "Pull request merged" || body != "vyrx-dev/obar#81 · Fix pagination" ||
		page != "https://github.com/vyrx-dev/obar/pull/81" {
		t.Fatalf("PR toast = %q/%q/%q", title, body, page)
	}
	issue := githubActivity{Kind: githubActivityIssue, Repo: "vyrx-dev/obar", Number: 40,
		Title: "Crash on startup", State: "OPEN",
		URL: "https://github.com/vyrx-dev/obar/issues/40"}
	title, body, page = githubToastContent(issue)
	if title != "Issue update" || body != "vyrx-dev/obar#40 · Crash on startup" ||
		page != "https://github.com/vyrx-dev/obar/issues/40" {
		t.Fatalf("issue toast = %q/%q/%q", title, body, page)
	}
	if initial := githubInitial("dave"); initial != "D" {
		t.Fatalf("initial = %q", initial)
	}
}

func TestGitHubActivityURLLookup(t *testing.T) {
	events := githubTestView().activity
	if got, ok := githubActivityURL(events, "github:activity:follower:alice"); !ok || got != "https://github.com/alice" {
		t.Fatalf("follower url = %q/%v", got, ok)
	}
	if got, ok := githubActivityURL(events, "github:activity:star:vyrx-dev/tarang:dave"); !ok || got != "https://github.com/vyrx-dev/tarang" {
		t.Fatalf("star url = %q/%v", got, ok)
	}
	if _, ok := githubActivityURL(events, "other"); ok {
		t.Fatal("a foreign activity id resolved")
	}
}

func TestGitHubProfileTick(t *testing.T) {
	for _, tick := range []int{900, 1800} {
		if !githubProfileTick(tick) {
			t.Fatalf("tick %d is not the 30 min profile poll", tick)
		}
	}
	for _, tick := range []int{0, 1, 60, 899, 901} {
		if githubProfileTick(tick) {
			t.Fatalf("tick %d triggered the profile poll", tick)
		}
	}
}

func TestGitHubMarkReadShowsTheEmptyState(t *testing.T) {
	card := githubTestCard()
	applyGitHubMarkedRead(&card)
	view := card.view(time.Now(), true, true, true)
	_, items := githubMenuItems(view)
	if !githubHasLabel(items, "all caught up") {
		t.Fatalf("post-tick card = %+v", items)
	}
	if count, _ := githubBarLabel(card); count != 0 {
		t.Fatalf("post-tick bar count = %d", count)
	}
}

func TestGitHubActivityFeedKeepsThreeFollowersAndNewestStars(t *testing.T) {
	card := githubCard{}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	stars := []github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
		{Login: "s1", StarredAt: now.Add(-time.Hour)},
		{Login: "s2", StarredAt: now.Add(-2 * time.Hour)},
		{Login: "s3", StarredAt: now.Add(-3 * time.Hour)},
		{Login: "s4", StarredAt: now.Add(-4 * time.Hour)},
	}}}
	applyGitHubActivity(&card, github.Followers{Total: 5, Logins: []string{"f1", "f2", "f3", "f4", "f5"}}, stars, now)
	if len(card.activity) != 7 {
		t.Fatalf("feed = %d rows, want 4 stars + 3 followers", len(card.activity))
	}
	if card.activity[0].Login != "s1" || card.activity[3].Login != "s4" ||
		card.activity[4].Login != "f1" || card.activity[6].Login != "f3" {
		t.Fatalf("feed order = %+v", card.activity)
	}
}

func TestGitHubClearAllPreservesTheActivityFeed(t *testing.T) {
	card := githubCard{}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	followers := github.Followers{Total: 2, Logins: []string{"alice", "bob"}}
	stars := []github.Star{{Repo: "vyrx-dev/obar", Recent: []github.StarEvent{
		{Login: "dave", StarredAt: now.Add(-time.Hour)},
	}}}
	card.followers, card.stars = followers, stars
	applyGitHubActivity(&card, followers, stars, now)
	if len(card.activity) != 3 {
		t.Fatalf("baseline = %+v", card.activity)
	}
	applyGitHubMarkedRead(&card)
	if len(card.activity) != 3 || !card.activityBaseline {
		t.Fatalf("mark read wiped the activity feed: %+v", card)
	}

	newEvents := applyGitHubActivity(&card,
		github.Followers{Total: 3, Logins: []string{"carol", "alice", "bob"}},
		stars, now.Add(time.Minute))
	if len(newEvents) != 1 || newEvents[0].Login != "carol" {
		t.Fatalf("new after clear = %+v", newEvents)
	}
	if len(card.activity) != 4 || card.activity[0].Login != "dave" ||
		card.activity[1].Login != "carol" || card.activity[3].Login != "bob" {
		t.Fatalf("feed after clear = %+v", card.activity)
	}
}

func TestGitHubActivityDropsOldPageOneStar(t *testing.T) {
	now := time.Date(2026, 12, 6, 7, 0, 0, 0, time.UTC)
	card := githubCard{}
	stars := []github.Star{
		{Repo: "vyrx-dev/tarang", Total: 53, Recent: []github.StarEvent{
			{Login: "MJPCLAVE-DEV", StarredAt: now.Add(-4 * time.Hour)},
			{Login: "THATMOZZIE", StarredAt: now.Add(-8 * time.Hour)},
			{Login: "Priveetee", StarredAt: now.Add(-10 * time.Hour)},
			{Login: "jeremylowery", StarredAt: now.Add(-12 * time.Hour)},
			{Login: "Atnatewoss", StarredAt: now.Add(-13 * time.Hour)},
			{Login: "Xeloera", StarredAt: now.Add(-14 * time.Hour)},
			{Login: "Wilnux", StarredAt: time.Date(2025, 4, 14, 10, 0, 0, 0, time.UTC)},
		}},
		{Repo: "vyrx-dev/Wallpapers", Total: 12, Recent: []github.StarEvent{
			{Login: "VrajVyas47", StarredAt: now.Add(-11 * time.Hour)},
		}},
	}
	applyGitHubActivity(&card, github.Followers{Total: 160, Logins: []string{"Atnatewoss", "devilcheng", "k3rn3lbr3ach3r"}}, stars, now)
	if len(card.activity) != 11 {
		t.Fatalf("feed = %d rows, want 3 followers + eight timestamped stars", len(card.activity))
	}
	for index, event := range card.activity {
		if event.Login == "Wilnux" && index != 7 {
			t.Fatalf("old star was not sorted last among the timestamped rows: %+v", card.activity)
		}
		if event.Kind == githubActivityStar && event.URL != "https://github.com/"+event.Login {
			t.Fatalf("star URL = %q, want the actor profile", event.URL)
		}
	}
}

func TestGitHubToastUsesActorProfileAndExpires(t *testing.T) {
	event := githubActivity{Kind: githubActivityStar, Login: "jeremylowery",
		Repo: "vyrx-dev/tarang", URL: "https://github.com/jeremylowery"}
	content, ok := githubToastNotification(event)
	if !ok || content.ExpireTimeout != -1 || content.Summary != "New star" ||
		content.Body[0] != "@jeremylowery starred vyrx-dev/tarang" {
		t.Fatalf("toast = %+v/%v", content, ok)
	}
	if content.Actions[0].Key != "default" || event.URL != "https://github.com/jeremylowery" {
		t.Fatalf("toast action/page = %+v/%q", content.Actions, event.URL)
	}
}

func githubItemIndex(t *testing.T, items []menu.Item, id string) int {
	t.Helper()
	for index, item := range items {
		if item.ID == id {
			return index
		}
	}
	t.Fatalf("no item with id %q in %+v", id, items)
	return -1
}

func TestGitHubTabScopedClearPreservesTheOtherGroup(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	newCard := func() githubCard {
		return githubCard{
			activity: []githubActivity{
				{ID: "pr:vyrx-dev/obar#1", Kind: githubActivityPR, Login: "alice",
					Repo: "vyrx-dev/obar", Number: 1, SeenAt: now.Add(-2 * time.Hour),
					URL: "https://github.com/vyrx-dev/obar/pull/1"},
				{ID: "star:vyrx-dev/obar:dave", Kind: githubActivityStar, Login: "dave",
					Repo: "vyrx-dev/obar", SeenAt: now.Add(-3 * time.Hour),
					URL: "https://github.com/dave"},
				{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice",
					URL: "https://github.com/alice"},
			},
			activityBaseline: true,
		}
	}

	workCleared := newCard()
	if !applyGitHubActivityCleared(&workCleared, githubScopeWork, now) {
		t.Fatal("work clear reported no change")
	}
	work, social := githubActivityGroups(workCleared.activity)
	if len(work) != 0 || len(social) != 2 {
		t.Fatalf("work clear left work=%+v social=%+v", work, social)
	}

	socialCleared := newCard()
	if !applyGitHubActivityCleared(&socialCleared, githubScopeSocial, now) {
		t.Fatal("social clear reported no change")
	}
	work, social = githubActivityGroups(socialCleared.activity)
	if len(work) != 1 || len(social) != 0 {
		t.Fatalf("social clear left work=%+v social=%+v", work, social)
	}
}

func TestGitHubTabsNeverDrawInnerSectionHeadings(t *testing.T) {
	view := githubTestView()
	view.activity = []githubActivity{
		{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice",
			URL: "https://github.com/alice"},
		{ID: "star:new", Kind: githubActivityStar, Login: "new",
			Repo: "vyrx-dev/obar", URL: "https://github.com/new",
			SeenAt: view.now.Add(-time.Hour)},
		{ID: "issue:1", Kind: githubActivityIssue, Login: "bob",
			Repo: "vyrx-dev/obar", Number: 40, Title: "Crash", State: "OPEN",
			URL:    "https://github.com/vyrx-dev/obar/issues/40",
			SeenAt: view.now.Add(-2 * time.Hour)},
		{ID: "pr:1", Kind: githubActivityPR, Login: "carol",
			Repo: "vyrx-dev/obar", Number: 81, Title: "Fix", State: "OPEN",
			URL:    "https://github.com/vyrx-dev/obar/pull/81",
			SeenAt: view.now.Add(-30 * time.Minute)},
	}
	for _, tab := range []int{githubTabNotifications, githubTabWork, githubTabSocial} {
		view.tab = tab
		_, items := githubMenuItems(view)
		for _, item := range items {
			if item.Section {
				t.Fatalf("tab %d drew an inner section heading: %+v", tab, item)
			}
			if item.ID == "github:activity:group-gap" {
				t.Fatalf("tab %d drew the old group spacer: %+v", tab, item)
			}
		}
	}
}

func TestGitHubActivityFeedCapsEachGroupIndependently(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	events := make([]githubActivity, 0, 2*githubActivityEventLimit)
	for index := 0; index < githubActivityEventLimit; index++ {
		events = append(events, githubActivity{
			ID:     fmt.Sprintf("pr:%d", index),
			Kind:   githubActivityPR,
			SeenAt: now.Add(-time.Duration(index+20) * time.Minute),
		})
	}
	// A burst of stars, all newer than every work item, must not evict one.
	for index := 0; index < githubActivityEventLimit+5; index++ {
		events = append(events, githubActivity{
			ID:     fmt.Sprintf("star:%d", index),
			Kind:   githubActivityStar,
			SeenAt: now.Add(-time.Duration(index) * time.Minute),
		})
	}

	feed := buildActivityFeed(events)
	work, social := githubActivityGroups(feed)
	if len(work) != githubActivityEventLimit {
		t.Fatalf("work rows = %d, want %d: %+v", len(work), githubActivityEventLimit, work)
	}
	if len(social) != githubActivityEventLimit {
		t.Fatalf("social rows = %d, want %d: %+v", len(social), githubActivityEventLimit, social)
	}
	if len(feed) != 2*githubActivityEventLimit {
		t.Fatalf("feed = %d rows, want %d", len(feed), 2*githubActivityEventLimit)
	}
	for index := 0; index < githubActivityEventLimit; index++ {
		want := fmt.Sprintf("pr:%d", index)
		if work[index].ID != want {
			t.Fatalf("work[%d] = %q, want %q", index, work[index].ID, want)
		}
	}
	for index := 0; index < githubActivityEventLimit; index++ {
		if social[index].ID != fmt.Sprintf("star:%d", index) {
			t.Fatalf("social rows are not the newest stars: %+v", social)
		}
	}
}

func TestGitHubClearResultKeepsRowsOnFailureAndInvalidatesOnSuccess(t *testing.T) {
	card := githubTestCard()
	card.etag = `W/"old"`
	card.lastModified = "old"
	card.threads = []github.Thread{{ID: "1", Unread: true}}
	card.activity = []githubActivity{{ID: "follower:alice", Kind: githubActivityFollower, Login: "alice"}}
	if applyGitHubMarkReadResult(&card, github.Failure{Kind: github.KindTimeout}) {
		t.Fatal("a failed clear reported success")
	}
	if len(card.threads) != 1 || len(card.activity) != 1 || card.etag != `W/"old"` ||
		card.markReadErr == nil {
		t.Fatalf("failed clear changed the card: %+v", card)
	}
	if !applyGitHubMarkReadResult(&card, nil) {
		t.Fatal("a successful clear reported failure")
	}
	if len(card.threads) != 0 || len(card.activity) != 1 ||
		card.etag != "" || card.lastModified != "" || card.markReadErr != nil {
		t.Fatalf("successful clear kept stale state: %+v", card)
	}
	if count, ok := githubBarLabel(card); count != 0 || !ok {
		t.Fatalf("clear did not zero the bar: %d/%v", count, ok)
	}
}

func TestGitHubRowsAllowHover(t *testing.T) {
	_, items := githubMenuItems(githubTestView())
	for _, item := range items {
		if (item.Feed || item.AvatarRow) && item.NoHover {
			t.Fatalf("row keeps NoHover: %+v", item)
		}
	}
}

func TestGitHubSubjectGlyphs(t *testing.T) {
	tests := map[string]rune{
		"PullRequest":                  theme.GitHubPRGlyph,
		"Issue":                        theme.GitHubIssueGlyph,
		"Release":                      theme.GitHubReleaseGlyph,
		"Discussion":                   theme.GitHubDiscussionGlyph,
		"Commit":                       theme.GitHubCommitGlyph,
		"CheckSuite":                   theme.GitHubWorkflowGlyph,
		"CheckRun":                     theme.GitHubWorkflowGlyph,
		"RepositoryVulnerabilityAlert": theme.GitHubSecurityGlyph,
		"RepositoryAdvisory":           theme.GitHubSecurityGlyph,
		"Unknown":                      githubIcon,
		"":                             githubIcon,
	}
	for subjectType, want := range tests {
		if got := githubSubjectGlyph(subjectType); got != want {
			t.Fatalf("githubSubjectGlyph(%q) = %U, want %U", subjectType, got, want)
		}
	}
}

func TestGitHubReasonLabels(t *testing.T) {
	tests := map[string]string{
		"review_requested":   "review requested",
		"mention":            "mentioned",
		"team_mention":       "team mentioned",
		"assign":             "assigned",
		"author":             "author",
		"comment":            "commented",
		"ci_activity":        "CI",
		"state_change":       "state changed",
		"subscribed":         "subscribed",
		"security_alert":     "security alert",
		"approval_requested": "approval requested",
		"custom_reason":      "custom reason",
	}
	for reason, want := range tests {
		if got := githubReason(reason); got != want {
			t.Fatalf("githubReason(%q) = %q, want %q", reason, got, want)
		}
	}
}

func TestGitHubMarkThreadTarget(t *testing.T) {
	if id, ok := githubMarkThreadTarget(githubMarkThreadID + "12345"); !ok || id != "12345" {
		t.Fatalf("mark target = %q/%v", id, ok)
	}
	if _, ok := githubMarkThreadTarget(githubThreadID + "12345"); ok {
		t.Fatal("a plain thread id resolved as a mark-read action")
	}
	if _, ok := githubMarkThreadTarget(githubMarkThreadID); ok {
		t.Fatal("an empty mark-read id resolved")
	}
}

func TestGitHubThreadTarget(t *testing.T) {
	threads := githubTestView().threads
	threadID, page, ok := githubThreadTarget(threads, githubThreadID+"1")
	if !ok || threadID != "1" || page != "https://github.com/vyrx-dev/obar/pull/88" {
		t.Fatalf("thread target = %q/%q/%v", threadID, page, ok)
	}
	if _, _, ok := githubThreadTarget(threads, githubThreadID+"2"); ok {
		t.Fatal("a thread without a URL resolved")
	}
	if _, _, ok := githubThreadTarget(threads, "other:1"); ok {
		t.Fatal("a foreign row id resolved")
	}
}

func TestApplyGitHubThreadReadClearsOneThread(t *testing.T) {
	card := githubTestCard()
	card.threads = []github.Thread{{ID: "1", Unread: true}, {ID: "2", Unread: true}}
	card.etag = `W/"x"`
	card.lastModified = "now"
	if !applyGitHubThreadRead(&card, "1") {
		t.Fatal("applyGitHubThreadRead did not remove a present thread")
	}
	if len(card.threads) != 1 || card.threads[0].ID != "2" {
		t.Fatalf("threads after read = %+v", card.threads)
	}
	if card.etag != "" || card.lastModified != "" || card.markReadErr != nil {
		t.Fatalf("card validators were not invalidated: %+v", card)
	}
	if count, _ := githubBarLabel(card); count != 1 {
		t.Fatalf("unread count after one read = %d, want 1", count)
	}
	if applyGitHubThreadRead(&card, "9") {
		t.Fatal("applyGitHubThreadRead reported a missing thread as removed")
	}
}
