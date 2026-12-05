package main

import (
	"strings"
	"testing"
	"time"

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

func TestGitHubMenuItemsBuildsTheThreeSections(t *testing.T) {
	header, items := githubMenuItems(githubTestView())
	if header.Title != "github" || header.Icon != githubIcon {
		t.Fatalf("header = %+v", header)
	}

	var labels []string
	for _, item := range items {
		if item.Section {
			labels = append(labels, item.Label)
		}
	}
	if strings.Join(labels, ",") != "notifications,followers,stars" {
		t.Fatalf("sections = %v", labels)
	}

	thread := githubItemByID(t, items, githubThreadID+"1")
	if thread.Label != "Add the GitHub card" ||
		thread.Detail != "vyrx-dev/obar · review requested" ||
		thread.Trailing != "2h" || !thread.KeepOpen || thread.Static ||
		thread.Height != theme.MenuDetailRowHeight {
		t.Fatalf("notification row = %+v", thread)
	}
	static := githubItemByID(t, items, githubThreadID+"2")
	if !static.Static || static.KeepOpen {
		t.Fatalf("a thread without a URL must be static: %+v", static)
	}

	followers := githubItemByID(t, items, "github:followers")
	if followers.Label != "@alice, @bob" || followers.Trailing != "42" ||
		followers.Detail != "recent followers" || !followers.Static {
		t.Fatalf("followers row = %+v", followers)
	}

	star := githubItemByID(t, items, "github:star:0")
	if star.Label != "vyrx-dev/tarang" || star.Trailing != "31" ||
		star.Detail != "recent: @dave" || !star.Static {
		t.Fatalf("star row = %+v", star)
	}
}

func TestGitHubMenuItemsEmptyAndLoadingStates(t *testing.T) {
	view := githubTestView()
	view.threads = nil
	view.followers = github.Followers{}
	view.stars = nil
	_, items := githubMenuItems(view)
	if got := githubItemByID(t, items, "github:notifications:empty").Label; got != "no unread notifications" {
		t.Fatalf("notifications empty = %q", got)
	}
	if got := githubItemByID(t, items, "github:followers").Label; got != "no followers yet" {
		t.Fatalf("followers empty = %q", got)
	}
	if got := githubItemByID(t, items, "github:stars:none").Label; got != "no starred repositories" {
		t.Fatalf("stars empty = %q", got)
	}

	loading := githubCardView{enabled: true, available: true, authenticated: true}
	_, loadingItems := githubMenuItems(loading)
	for _, id := range []string{"github:notifications:empty", "github:followers:empty", "github:stars:empty"} {
		if got := githubItemByID(t, loadingItems, id).Label; got != "loading…" {
			t.Fatalf("%s loading = %q", id, got)
		}
	}
}

func TestGitHubMenuItemsKeepsCachedRowsOnFailure(t *testing.T) {
	view := githubTestView()
	view.threadsErr = github.Failure{Kind: github.KindRateLimit}
	_, items := githubMenuItems(view)

	found := false
	for _, item := range items {
		if item.DetailCritical && item.Label == "rate limit reached" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no critical rate-limit row in %+v", items)
	}
	if got := githubItemByID(t, items, githubThreadID+"1").Label; got != "Add the GitHub card" {
		t.Fatalf("cached notification disappeared: %q", got)
	}
}

func TestGitHubMenuItemsReportsTheFailureClass(t *testing.T) {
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

func TestGitHubMenuItemsHiddenStates(t *testing.T) {
	view := githubTestView()
	view.available = false
	_, items := githubMenuItems(view)
	if len(items) != 1 || items[0].Label != "gh unavailable" {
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

func TestGitHubMenuItemsCapsTheNotificationList(t *testing.T) {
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
	if got := githubItemByID(t, items, "github:notifications:more").Label; got != "… 3 more" {
		t.Fatalf("overflow row = %q", got)
	}
	if count := strings.Count(strings.Join(githubItemIDs(items), ","), githubThreadID); count != githubNotificationLimit {
		t.Fatalf("notification rows = %d, want %d", count, githubNotificationLimit)
	}
}

func githubItemIDs(items []menu.Item) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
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

func TestGitHubOpenRefreshFloor(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if !githubOpenRefreshDue(time.Time{}, time.Time{}, now, time.Minute) {
		t.Fatal("the first open did not request a read")
	}
	if githubOpenRefreshDue(now.Add(-30*time.Second), time.Time{}, now, time.Minute) {
		t.Fatal("a 30 s old read bypassed the 60 s floor")
	}
	if githubOpenRefreshDue(now.Add(-time.Minute), now, now, time.Minute) {
		t.Fatal("a newer failed attempt bypassed the tick")
	}
	if !githubOpenRefreshDue(now.Add(-time.Minute), now.Add(-2*time.Minute), now, time.Minute) {
		t.Fatal("a minute-old success did not refresh")
	}
}

func TestGitHubBarLabel(t *testing.T) {
	card := githubCard{threadsOK: false}
	if count, ok := githubBarLabel(card); count != 0 || ok {
		t.Fatalf("unread label before a read = %d/%v", count, ok)
	}
	card = githubCard{threadsOK: true, threads: []github.Thread{{ID: "1"}, {ID: "2"}}}
	if count, ok := githubBarLabel(card); count != 2 || !ok {
		t.Fatalf("unread label = %d/%v", count, ok)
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
