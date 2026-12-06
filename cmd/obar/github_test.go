package main

import (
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
	if len(tabs.Tabs) != 2 || tabs.ActiveTab != githubTabNotifications || !tabs.Pinned ||
		tabs.Height != theme.GitHubTabHeight {
		t.Fatalf("tabs = %+v", tabs)
	}
	if tabs.Tabs[0].Label != "Notifications 2" {
		t.Fatalf("notifications tab label = %q, want the unread count", tabs.Tabs[0].Label)
	}
	if tabs.Tabs[0].ID != githubTabNotificationsID || tabs.Tabs[1].ID != githubTabActivityID {
		t.Fatalf("tab ids = %+v", tabs.Tabs)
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

	if gap := githubItemByID(t, items, "github:top-gap"); !gap.Spacer || gap.Height != 6 {
		t.Fatalf("top spacer = %+v", gap)
	}

	tab, ok := githubTabForID(githubTabActivityID)
	if !ok || tab != githubTabActivity {
		t.Fatalf("activity tab id = %d/%v", tab, ok)
	}
}

func TestGitHubActivityTabShowsOneEventPerRow(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabActivity
	_, items := githubMenuItems(view)
	tabs := githubItemByID(t, items, "github:tabs")
	if tabs.ActiveTab != githubTabActivity || tabs.ActionID2 != "" || tabs.ActionIcon2 != 0 {
		t.Fatalf("active activity tabs = %+v", tabs)
	}
	for _, id := range []string{"github:thread:1", "github:thread:3"} {
		for _, item := range items {
			if item.ID == id {
				t.Fatalf("activity tab kept notification row %q", id)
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
	if !githubHasLabel(items, "42 followers") {
		t.Fatalf("follower footer missing in %+v", items)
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
	view.tab = githubTabActivity
	view.activity = nil
	_, items = githubMenuItems(view)
	if !githubHasLabel(items, "no recent activity") {
		t.Fatalf("activity empty = %+v", items)
	}
	for _, item := range items {
		if item.AvatarRow && item.Static && item.Label == "no recent activity" {
			if item.Height != theme.GitHubActivityRowHeight {
				t.Fatalf("activity empty row height = %d", item.Height)
			}
		}
	}

	loading := githubCardView{enabled: true, available: true, authenticated: true}
	_, loadingItems := githubMenuItems(loading)
	if !githubHasLabel(loadingItems, "loading…") {
		t.Fatalf("notifications loading = %+v", loadingItems)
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

	view.tab = githubTabActivity
	_, items = githubMenuItems(view)
	for _, item := range items {
		if item.DetailCritical && item.Label == "github access denied" {
			t.Fatal("Activity tab showed the notification write error")
		}
	}
}

func TestGitHubRateLimitRowKeepsCachedRows(t *testing.T) {
	view := githubTestView()
	view.rateLimitedUntil = view.now.Add(2 * time.Minute)
	_, items := githubMenuItems(view)
	if !githubHasLabel(items, "rate limited, resets in 2m") {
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
	view.tab = githubTabActivity
	_, items = githubMenuItems(view)
	tabs = githubItemByID(t, items, "github:tabs")
	if tabs.ActionID2 != "" || tabs.ActionIcon2 != 0 || tabs.ActionDisabled2 {
		t.Fatalf("Activity tab kept the global clear-all: %+v", tabs)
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

func TestGitHubMarkReadClearsTheRows(t *testing.T) {
	card := githubTestCard()
	applyGitHubMarkedRead(&card)
	if len(card.threads) != 0 || !card.threadsOK || card.markReadErr != nil ||
		len(card.activity) != 0 || !card.activityBaseline {
		t.Fatalf("card after mark read = %+v", card)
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
	if card.activity[0].Login != "alice" || card.activity[1].Login != "bob" {
		t.Fatalf("follower order = %+v", card.activity)
	}
	if card.activity[2].Login != "dave" || card.activity[2].Repo != "vyrx-dev/obar" ||
		card.activity[2].URL != "https://github.com/dave" {
		t.Fatalf("activity = %+v", card.activity)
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
	if len(newEvents) != 2 || newEvents[0].Login != "carol" || newEvents[1].Login != "erin" {
		t.Fatalf("new events = %+v", newEvents)
	}
	if !newEvents[0].SeenAt.IsZero() {
		t.Fatalf("a follower row invented a follow time: %v", newEvents[0].SeenAt)
	}
	if !newEvents[1].SeenAt.Equal(later.Add(-30 * time.Minute)) {
		t.Fatalf("star time = %v, want the starred_at value", newEvents[1].SeenAt)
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
		t.Fatalf("feed = %d rows, want 3 followers + 4 stars", len(card.activity))
	}
	if card.activity[0].Login != "f1" || card.activity[2].Login != "f3" ||
		card.activity[3].Login != "s1" || card.activity[6].Login != "s4" {
		t.Fatalf("feed order = %+v", card.activity)
	}
}

func TestGitHubClearAllResetsTheActivityBaseline(t *testing.T) {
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
	if len(card.activity) != 0 || !card.activityBaseline {
		t.Fatalf("cleared card = %+v", card)
	}

	newEvents := applyGitHubActivity(&card,
		github.Followers{Total: 3, Logins: []string{"carol", "alice", "bob"}},
		stars, now.Add(time.Minute))
	if len(newEvents) != 1 || newEvents[0].Login != "carol" {
		t.Fatalf("new after clear = %+v", newEvents)
	}
	if len(card.activity) != 1 || card.activity[0].Login != "carol" {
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
	if len(card.activity) != 9 {
		t.Fatalf("feed = %d rows, want 3 followers + six stars", len(card.activity))
	}
	for _, event := range card.activity {
		if event.Login == "Wilnux" {
			t.Fatalf("old REST page-1 star leaked into the feed: %+v", card.activity)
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

func TestGitHubActivityRowsHaveNoSectionHeadings(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabActivity
	_, items := githubMenuItems(view)
	for _, item := range items {
		if item.Section {
			t.Fatalf("activity tab has a section heading: %+v", item)
		}
	}
	if githubItemByID(t, items, "github:activity:star:vyrx-dev/tarang:dave").AvatarGlyph != theme.GitHubStarGlyph {
		t.Fatal("star row lost its glyph")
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
	if len(card.threads) != 0 || len(card.activity) != 0 ||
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
