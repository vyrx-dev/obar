package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/wl"
)

const (
	notifyCenterDNDID   = "notify:dnd"
	notifyCenterClearID = "notify:clear"
	notifyIconBell      = '\uf0f3'
	notifyIconBellSlash = '\uf1f6'
	notifyIconClearAll  = '\uf00c'
)

// notificationTargets lists every output's strip target. Every output shows
// the same stack, so a toast is visible whichever screen the owner watches.
// notifyFaces is nil when nothing is visible, so an idle session keeps the bar
// FaceSet and never loads the notification-only title face.
func notificationTargets(bars map[*wl.Output]*bar.Bar, notifyFaces func(int32) *render.FaceSet) []notify.Target {
	targets := make([]notify.Target, 0, len(bars))
	for output, b := range bars {
		if b == nil {
			continue
		}
		faces := b.Faces()
		if notifyFaces != nil {
			if extended := notifyFaces(b.Scale()); extended != nil {
				faces = extended
			}
		}
		targets = append(targets, notify.Target{
			Output: output,
			Info:   output.Snapshot(),
			Faces:  faces,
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
func syncNotifications(manager *notify.Manager, server *notify.Server, group *notify.Group, bars map[*wl.Output]*bar.Bar, notifyFaces func(int32) *render.FaceSet) {
	now := time.Now()
	manager.Sweep(now)
	server.EmitSignals(manager.TakeSignals())
	visible := manager.Display()
	var facesFor func(int32) *render.FaceSet
	if len(visible) > 0 {
		facesFor = notifyFaces
	}
	group.SyncWithOverflow(notificationTargets(bars, facesFor), visible, manager.HiddenCount(), now)
}

// applyNotificationEvent turns one hover or click into model work. The hover
// state pauses deadlines; a click invokes the action and closes the toast.
func applyNotificationEvent(manager *notify.Manager, group *notify.Group, event notify.Event,
	onDefault func(id uint32), onOverflow func(output *wl.Output)) {
	switch event.Kind {
	case notify.EventHover:
		if group.SetHoverStateAt(event.Output, event.HoverID, event.HoverAction, event.HoverOverflow) {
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
		case notify.InteractionOverflow:
			if onOverflow != nil {
				onOverflow(interaction.Output)
			}
		default:
			manager.Dismiss(interaction.ID, notify.ReasonDismissed)
		}
	}
}

// notifyCenterItems builds the Notification Center card. Every active toast and
// retained history entry is listed newest-first with no truncation, so the card
// is the complete inbox; the header carries the DND toggle and clear-all button.
func notifyCenterItems(entries []notify.CenterEntry, dnd bool, now time.Time) (menu.Header, []menu.Item) {
	icon := notifyIconBell
	if dnd {
		icon = notifyIconBellSlash
	}
	subtitle := ""
	if len(entries) > 0 {
		subtitle = strconv.Itoa(len(entries))
	}
	header := menu.Header{
		Title:             "notifications",
		Subtitle:          subtitle,
		ExtraActionID:     notifyCenterDNDID,
		ExtraActionIcon:   icon,
		ExtraActionActive: dnd,
		ActionID:          notifyCenterClearID,
		ActionIcon:        notifyIconClearAll,
		ActionDisabled:    len(entries) == 0,
		ActionKeepOpen:    true,
	}

	items := []menu.Item{{Spacer: true, Height: 6, Pinned: true}}
	if len(entries) == 0 {
		label := "no notifications"
		if dnd {
			label = "do not disturb is on"
		}
		items = append(items, menu.Item{Notification: true, Static: true, Height: 96, Label: label})
		return header, items
	}
	for _, entry := range entries {
		id := "history:" + strconv.FormatUint(entry.HistoryID, 10)
		if entry.Active {
			id = "active:" + strconv.FormatUint(uint64(entry.ToastID), 10)
		}
		title := entry.Summary
		if title == "" {
			title = "notification"
		}
		items = append(items, menu.Item{
			ID:           id,
			Notification: true,
			Label:        title,
			Detail:       notifyHistoryBody(entry.Body),
			Trailing:     notifyHistoryTime(entry.Time, now),
			Critical:     entry.Urgency == notify.UrgencyCritical,
		})
	}
	return header, items
}

// notifyCenterActiveID parses an active toast row ID. History and static rows
// return false.
func notifyCenterActiveID(id string) (uint32, bool) {
	value, ok := strings.CutPrefix(id, "active:")
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(parsed), true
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
