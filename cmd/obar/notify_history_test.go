package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
)

func historyEntry(id uint64, app, summary string, urgency notify.Urgency, at time.Time) notify.HistoryEntry {
	return notify.HistoryEntry{
		ID: id,
		Content: notify.Content{
			AppName: app,
			Summary: summary,
			Body:    []string{"first body line", "second line"},
			Urgency: urgency,
		},
		Time: at,
	}
}

func TestNotificationHistoryItems(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	entries := []notify.HistoryEntry{
		historyEntry(3, "KDE Connect", "Pairing request", notify.UrgencyCritical, now.Add(-30*time.Second)),
		historyEntry(2, "System", "Build finished", notify.UrgencyNormal, now.Add(-2*time.Minute)),
		historyEntry(1, "", "", notify.UrgencyLow, now.Add(-49*time.Hour)),
	}
	header, items := notifyHistoryItems(entries, now)
	if header.Title != "" {
		t.Fatalf("history header = %+v", header)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	if items[0].ID != "history:3" || items[0].Label != "Pairing request" ||
		items[0].Detail != "first body line" || items[0].Trailing != "now" ||
		!items[0].Critical {
		t.Fatalf("critical row = %+v", items[0])
	}
	if items[1].Trailing != "2m" || items[1].Critical {
		t.Fatalf("normal row = %+v", items[1])
	}
	if items[2].Label != "notification" || items[2].Trailing != "2d" {
		t.Fatalf("fallback row = %+v", items[2])
	}
	if id, ok := notifyHistoryEntryID(items[0].ID); !ok || id != 3 {
		t.Fatalf("row id = %d/%v", id, ok)
	}
}

func TestNotificationHistoryFiveRowsAndMore(t *testing.T) {
	now := time.Unix(0, 0)
	entries := make([]notify.HistoryEntry, 0, 8)
	for index := 0; index < 8; index++ {
		entries = append(entries, historyEntry(uint64(8-index), "app", fmt.Sprintf("toast %d", index+1), notify.UrgencyNormal, now))
	}
	_, items := notifyHistoryItems(entries, now)
	if len(items) != 6 {
		t.Fatalf("items = %d, want 5 rows plus more", len(items))
	}
	for index := 0; index < 5; index++ {
		if items[index].Static || items[index].Notification != true {
			t.Fatalf("row %d = %+v", index, items[index])
		}
	}
	more := items[5]
	if !more.Static || more.Label != "… 3 more" || more.Height != theme.NotifyHistoryMoreHeight || more.Notification != true {
		t.Fatalf("more row = %+v", more)
	}
}

func TestNotificationHistoryAnchorIsCentred(t *testing.T) {
	if got := notifyHistoryAnchor(); got != menu.AnchorCenter {
		t.Fatalf("history anchor = %d, want centred", got)
	}
}

func TestNotificationHistoryEmptyState(t *testing.T) {
	_, items := notifyHistoryItems(nil, time.Unix(0, 0))
	if len(items) != 1 || !items[0].Static || items[0].Label != "no notifications" {
		t.Fatalf("empty items = %+v", items)
	}
}

func TestNotificationHistoryRestoreKeepsStableIDs(t *testing.T) {
	manager := notify.NewManager()
	now := time.Now()
	first := notify.Content{Summary: "first", Urgency: notify.UrgencyNormal, ExpireTimeout: 0}
	second := notify.Content{Summary: "second", Urgency: notify.UrgencyNormal, ExpireTimeout: 0}
	manager.Add(0, first, now)
	manager.Add(0, second, now)
	manager.DismissAll()
	entries := manager.HistoryEntries()
	if len(entries) != 2 || entries[0].Summary != "second" {
		t.Fatalf("history = %+v", entries)
	}
	id := entries[1].ID
	if restored, ok := manager.RestoreID(id); !ok || restored == 0 {
		t.Fatal("restore row failed")
	}
	if got := manager.Display()[0].Summary; got != "first" {
		t.Fatalf("restored = %q", got)
	}
	if _, ok := manager.RestoreID(id); ok {
		t.Fatal("stale row restored twice")
	}
}
