package main

import (
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/notify"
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
func applyNotificationEvent(manager *notify.Manager, group *notify.Group, event notify.Event) {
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
			manager.Activate(interaction.ID, "default")
		case notify.InteractionAction:
			manager.Activate(interaction.ID, interaction.Action)
		default:
			manager.Dismiss(interaction.ID, notify.ReasonDismissed)
		}
	}
}
