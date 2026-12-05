package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// notificationTargets lists every output's strip target. Every output shows
// the same stack, so a toast is visible whichever screen the owner watches.
func notificationTargets(bars map[*wl.Output]*bar.Bar) []notify.Target {
	targets := make([]notify.Target, 0, len(bars))
	for output, b := range bars {
		if b == nil {
			continue
		}
		targets = append(targets, notify.Target{
			Output: output,
			Info:   output.Snapshot(),
			Faces:  b.Faces(),
		})
	}
	return targets
}

// notificationScale is the largest live output scale. Images and app icons are
// decoded at 40*scale so a 2x output gets a sharp 28 px image.
func notificationScale(bars map[*wl.Output]*bar.Bar) int32 {
	scale := int32(1)
	for _, b := range bars {
		if b != nil && b.Scale() > scale {
			scale = b.Scale()
		}
	}
	return scale
}

// syncNotifications runs the one deadline sweep, emits any queued D-Bus
// signals from the main loop and rebuilds the visible strips.
func syncNotifications(manager *notify.Manager, server *notify.Server, group *notify.Group, bars map[*wl.Output]*bar.Bar) {
	now := time.Now()
	manager.Sweep(now)
	server.EmitSignals(manager.TakeSignals())
	group.Sync(notificationTargets(bars), manager.Display(), now)
}

// applyNotificationEvent turns one hover or click into model work. The hover
// state pauses deadlines; a click invokes the action and closes the toast.
func applyNotificationEvent(manager *notify.Manager, group *notify.Group, event notify.Event,
	onDefault func(id uint32)) {
	switch event.Kind {
	case notify.EventHover:
		if group.SetHover(event.HoverID, event.HoverAction) {
			manager.SetHovered(event.HoverID)
		}
	case notify.EventPress:
		if !event.HasInteraction {
			return
		}
		interaction := event.Interaction
		switch interaction.Kind {
		case notify.InteractionDefault:
			if onDefault != nil {
				onDefault(interaction.ID)
			}
			manager.Activate(interaction.ID, "default")
		case notify.InteractionAction:
			manager.Activate(interaction.ID, interaction.Action)
		default:
			manager.Dismiss(interaction.ID, notify.ReasonDismissed)
		}
	}
}

// notifyHistoryAnchor centres the history card on its output like the layout
// editor and wallpaper picker.
func notifyHistoryAnchor() menu.Anchor { return menu.AnchorCenter }

// notifyHistoryItems builds the notification-history card page. The manager
// keeps history newest-first and already capped at 10; the card shows the five
// newest and one dim "… N more" row when older entries are hidden.
func notifyHistoryItems(entries []notify.HistoryEntry, now time.Time) (menu.Header, []menu.Item) {
	if len(entries) == 0 {
		return menu.Header{}, []menu.Item{{
			Notification: true,
			Static:       true,
			Label:        "no notifications",
		}}
	}
	visible := len(entries)
	if visible > theme.NotifyHistoryVisible {
		visible = theme.NotifyHistoryVisible
	}
	items := make([]menu.Item, 0, visible+1)
	for _, entry := range entries[:visible] {
		title := entry.Summary
		if title == "" {
			title = "notification"
		}
		items = append(items, menu.Item{
			ID:           "history:" + strconv.FormatUint(entry.ID, 10),
			Notification: true,
			Label:        title,
			Detail:       notifyHistoryBody(entry.Body),
			Trailing:     notifyHistoryTime(entry.Time, now),
			Critical:     entry.Urgency == notify.UrgencyCritical,
		})
	}
	if remaining := len(entries) - visible; remaining > 0 {
		items = append(items, menu.Item{
			Notification: true,
			Static:       true,
			Height:       theme.NotifyHistoryMoreHeight,
			Label:        fmt.Sprintf("… %d more", remaining),
		})
	}
	return menu.Header{}, items
}

// notifyHistoryEntryID parses a history row ID. A static row returns false.
func notifyHistoryEntryID(id string) (uint64, bool) {
	value, ok := strings.CutPrefix(id, "history:")
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// notifyHistoryBody is the first non-empty body line, kept to one row.
func notifyHistoryBody(body []string) string {
	for _, line := range body {
		if line != "" {
			return line
		}
	}
	return ""
}

// notifyHistoryTime is the compact relative time on a history row.
func notifyHistoryTime(at, now time.Time) string {
	age := now.Sub(at)
	if age < 0 {
		age = 0
	}
	switch {
	case age < time.Minute:
		return "now"
	case age < time.Hour:
		return fmt.Sprintf("%dm", int(age/time.Minute))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh", int(age/time.Hour))
	default:
		return fmt.Sprintf("%dd", int(age/(24*time.Hour)))
	}
}
