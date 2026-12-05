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
	return githubCardView{
		threads: []github.Thread{
			{
				ID:        "1",
				Repo:      "vyrx-dev/obar",
				Reason:    "review_requested",
				Title:     "Add the GitHub card",
				UpdatedAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
				URL:       "https://github.com/vyrx-dev/obar/pull/88",
			},
			{
				ID:        "2",
				Repo:      "vyrx-dev/tarang",
				Reason:    "ci_activity",
				Title:     "CI failed",
				UpdatedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
			},
		},
		threadsOK:   true,
		followers:   github.Followers{Total: 42, Recent: []string{"alice", "bob"}},
		followersOK: true,
		stars: []github.Star{
			{Repo: "vyrx-dev/tarang", Total: 31, Recent: []string{"dave"}},
		},
		starsOK:       true,
		now:           time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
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
	if len(tabs.Tabs) != 2 || tabs.ActiveTab != githubTabNotifications || !tabs.Pinned {
		t.Fatalf("tabs = %+v", tabs)
	}
	if tabs.Tabs[0].ID != githubTabNotificationsID || tabs.Tabs[1].ID != githubTabActivityID {
		t.Fatalf("tab ids = %+v", tabs.Tabs)
	}
	if tabs.ActionID != githubRefreshID || tabs.ActionSpin || tabs.ActionID2 != githubMarkReadID {
		t.Fatalf("tab actions = %+v", tabs)
	}

	thread := githubItemByID(t, items, githubThreadID+"1")
	if thread.Label != "Add the GitHub card" ||
		thread.Detail != "vyrx-dev/obar · review requested" ||
		thread.Trailing != "2h" || !thread.KeepOpen || thread.Static ||
		thread.Height != theme.GitHubNotificationRowHeight {
		t.Fatalf("notification row = %+v", thread)
	}
	static := githubItemByID(t, items, githubThreadID+"2")
	if !static.Static || static.KeepOpen {
		t.Fatalf("a thread without a URL must be static: %+v", static)
	}

	tab, ok := githubTabForID(githubTabActivityID)
	if !ok || tab != githubTabActivity {
		t.Fatalf("activity tab id = %d/%v", tab, ok)
	}
}

func TestGitHubActivityTabShowsFollowersAndStars(t *testing.T) {
	view := githubTestView()
	view.tab = githubTabActivity
	_, items := githubMenuItems(view)
	tabs := githubItemByID(t, items, "github:tabs")
	if tabs.ActiveTab != githubTabActivity || tabs.ActionID2 != "" {
		t.Fatalf("active activity tabs = %+v", tabs)
	}
	for _, id := range []string{"github:thread:1", "github:thread:2"} {
		for _, item := range items {
			if item.ID == id {
				t.Fatalf("activity tab kept notification row %q", id)
			}
		}
	}
	followers := githubItemByID(t, items, "github:followers")
	if followers.Label != "@alice, @bob" || followers.Trailing != "42" || !followers.Static {
		t.Fatalf("followers row = %+v", followers)
	}
	star := githubItemByID(t, items, "github:star:0")
	if star.Label != "vyrx-dev/tarang" || star.Trailing != "31" ||
		star.Detail != "recent: @dave" {
		t.Fatalf("star row = %+v", star)
	}
	if !githubHasLabel(items, "activity") {
		t.Fatal("activity tab has no quiet section label")
	}
}

func TestGitHubEmptyAndLoadingStates(t *testing.T) {
	view := githubTestView()
	view.threads = nil
	view.followers = github.Followers{}
	view.stars = nil
	_, items := githubMenuItems(view)
	if !githubHasLabel(items, "no unread notifications") {
		t.Fatalf("notifications empty = %+v", items)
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
		if item.DetailCritical && item.Label == "notifications scope missing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no mark-read failure row in %+v", items)
	}

	view.tab = githubTabActivity
	_, items = githubMenuItems(view)
	for _, item := range items {
		if item.DetailCritical && item.Label == "notifications scope missing" {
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
		t.Fatal("mark read is enabled with no unread threads")
	}
}

func TestGitHubFailureClasses(t *testing.T) {
	tests := []struct {
		kind  github.FailureKind
		label string
	}{
		{github.KindAuth, "not signed in"},
		{github.KindScope, "notifications scope missing"},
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
	for index := 0; index < 11; index++ {
		view.threads = append(view.threads, github.Thread{
			ID:        string(rune('a' + index)),
			Repo:      "vyrx-dev/obar",
			Reason:    "mention",
			Title:     "thread",
			UpdatedAt: view.now,
		})
	}
	_, items := githubMenuItems(view)
	if !githubHasLabel(items, "… 3 more") {
		t.Fatalf("overflow row missing in %+v", items)
	}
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
	if len(card.followers.Recent) != 0 {
		t.Fatalf("partial followers invented recents: %+v", card.followers)
	}

	full := githubCard{}
	applyFollowers(&full, github.Followers{Total: 7, Recent: []string{"a"}}, nil)
	if full.followersErr != nil || len(full.followers.Recent) != 1 || full.followers.Total != 7 {
		t.Fatalf("full followers = %+v", full.followers)
	}
}

func TestGitHubMarkReadClearsTheCachedList(t *testing.T) {
	card := githubTestCard()
	applyGitHubMarkedRead(&card)
	if len(card.threads) != 0 || !card.threadsOK || card.etag != "" ||
		card.lastModified != "" || card.markReadErr != nil {
		t.Fatalf("card after mark read = %+v", card)
	}
	if count, ok := githubBarLabel(card); count != 0 || !ok {
		t.Fatalf("label after mark read = %d/%v", count, ok)
	}
}

func githubTestCard() githubCard {
	return githubCard{
		threads:      []github.Thread{{ID: "1"}},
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
