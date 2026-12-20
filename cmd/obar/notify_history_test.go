package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func centerActiveEntry(toastID uint32, summary string, urgency notify.Urgency, at time.Time) notify.CenterEntry {
	return notify.CenterEntry{
		Active:  true,
		ToastID: toastID,
		Content: notify.Content{
			Summary: summary,
			Body:    []string{"first body line", "second line"},
			Urgency: urgency,
		},
		Time: at,
	}
}

func centerHistoryEntry(id uint64, summary string, urgency notify.Urgency, at time.Time) notify.CenterEntry {
	return notify.CenterEntry{
		HistoryID: id,
		Content: notify.Content{
			Summary: summary,
			Body:    []string{"first body line", "second line"},
			Urgency: urgency,
		},
		Time: at,
	}
}

func TestNotifyCenterItemsHeaderAndRows(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	entries := []notify.CenterEntry{
		centerActiveEntry(7, "Pairing request", notify.UrgencyCritical, now.Add(-30*time.Second)),
		centerHistoryEntry(3, "Build finished", notify.UrgencyNormal, now.Add(-2*time.Minute)),
		centerHistoryEntry(1, "", notify.UrgencyLow, now.Add(-49*time.Hour)),
	}
	header, items := notifyCenterItems(entries, false, now)
	if header.Title != "notifications" || header.Subtitle != "3" || header.Icon != 0 {
		t.Fatalf("header = %+v", header)
	}
	if header.ExtraActionID != notifyCenterDNDID || header.ExtraActionIcon != notifyIconBell || header.ExtraActionActive {
		t.Fatalf("DND button = %+v", header)
	}
	if header.ActionID != notifyCenterClearID || header.ActionIcon != notifyIconClearAll ||
		header.ActionDisabled || !header.ActionKeepOpen {
		t.Fatalf("clear-all button = %+v", header)
	}

	if len(items) != 4 {
		t.Fatalf("items = %d, want one spacer and three entries", len(items))
	}
	if !items[0].Spacer || items[0].Height != 6 || !items[0].Pinned {
		t.Fatalf("top spacer = %+v", items[0])
	}
	active := items[1]
	if active.ID != "active:7" || active.Label != "Pairing request" ||
		active.Detail != "first body line" || active.Trailing != "now" || !active.Critical {
		t.Fatalf("active row = %+v", active)
	}
	history := items[2]
	if history.ID != "history:3" || history.Label != "Build finished" ||
		history.Trailing != "2m" || history.Critical {
		t.Fatalf("history row = %+v", history)
	}
	fallback := items[3]
	if fallback.ID != "history:1" || fallback.Label != "notification" || fallback.Trailing != "2d" {
		t.Fatalf("fallback row = %+v", fallback)
	}
}

func TestNotifyCenterDNDHeader(t *testing.T) {
	header, _ := notifyCenterItems([]notify.CenterEntry{
		centerHistoryEntry(1, "old", notify.UrgencyNormal, time.Unix(0, 0)),
	}, true, time.Unix(0, 0))
	if header.Icon != 0 || header.ExtraActionIcon != notifyIconBellSlash || !header.ExtraActionActive {
		t.Fatalf("DND header = %+v", header)
	}
	if header.ActionDisabled {
		t.Fatalf("DND header disabled clear-all with an entry: %+v", header)
	}
}

func TestNotifyCenterShowsEveryEntry(t *testing.T) {
	now := time.Unix(0, 0)
	entries := make([]notify.CenterEntry, 0, 8)
	for index := 0; index < 8; index++ {
		entries = append(entries, centerHistoryEntry(uint64(8-index), fmt.Sprintf("toast %d", index+1), notify.UrgencyNormal, now))
	}
	_, items := notifyCenterItems(entries, false, now)
	if len(items) != len(entries)+1 {
		t.Fatalf("items = %d, want the spacer plus all %d entries", len(items), len(entries))
	}
	for index, item := range items[1:] {
		if !item.Notification || item.Static {
			t.Fatalf("row %d = %+v", index, item)
		}
		if strings.Contains(item.Label, "more") {
			t.Fatalf("row %d is an overflow row: %+v", index, item)
		}
	}
	if items[0].Label != "" || !items[0].Spacer {
		t.Fatalf("first row is not the spacer: %+v", items[0])
	}
}

func TestNotifyCenterEmptyStates(t *testing.T) {
	now := time.Unix(0, 0)
	header, items := notifyCenterItems(nil, false, now)
	if header.Subtitle != "" || !header.ActionDisabled || header.ActionID != notifyCenterClearID {
		t.Fatalf("empty header = %+v", header)
	}
	if len(items) != 2 || !items[0].Spacer {
		t.Fatalf("empty items = %+v", items)
	}
	empty := items[1]
	if !empty.Notification || !empty.Static || empty.Height != 96 || empty.Label != "no notifications" {
		t.Fatalf("empty row = %+v", empty)
	}

	header, items = notifyCenterItems(nil, true, now)
	if header.Icon != 0 || header.ExtraActionIcon != notifyIconBellSlash || !header.ExtraActionActive {
		t.Fatalf("empty DND header = %+v", header)
	}
	if len(items) != 2 || items[1].Label != "do not disturb is on" {
		t.Fatalf("empty DND row = %+v", items[1])
	}
}

func TestNotifyCenterIDParsing(t *testing.T) {
	if id, ok := notifyCenterActiveID("active:42"); !ok || id != 42 {
		t.Fatalf("active id = (%d, %v)", id, ok)
	}
	for _, id := range []string{"history:42", "active:", "active:abc", "notify:dnd", ""} {
		if value, ok := notifyCenterActiveID(id); ok {
			t.Fatalf("active id %q parsed as %d", id, value)
		}
	}
	if id, ok := notifyHistoryEntryID("history:7"); !ok || id != 7 {
		t.Fatalf("history id = (%d, %v)", id, ok)
	}
	for _, id := range []string{"active:7", "history:", "history:abc", ""} {
		if value, ok := notifyHistoryEntryID(id); ok {
			t.Fatalf("history id %q parsed as %d", id, value)
		}
	}
}

func TestApplyNotificationEventOverflowAndHover(t *testing.T) {
	manager := notify.NewManager()
	group := notify.NewGroup(nil, theme.OverlayPlacement{})

	var overflowOutput *wl.Output
	overflowed := false
	press := notify.Event{
		Kind:           notify.EventPress,
		HasInteraction: true,
		Interaction:    notify.Interaction{Kind: notify.InteractionOverflow},
	}
	applyNotificationEvent(manager, group, press, nil, func(output *wl.Output) {
		overflowed = true
		overflowOutput = output
	})
	if !overflowed || overflowOutput != nil {
		t.Fatalf("overflow callback = (%v, %v)", overflowed, overflowOutput)
	}

	hover := notify.Event{Kind: notify.EventHover, HoverOverflow: true}
	applyNotificationEvent(manager, group, hover, nil, nil)
	// Applying the same hover again must report no change, proving the first
	// call stored the overflow state.
	if group.SetHoverStateAt(nil, 0, "", true) {
		t.Fatal("the overflow hover state was not applied")
	}
}
