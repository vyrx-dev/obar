package main

import (
	"strings"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/notify"
)

// audioDeviceToastSummary names the default the switch moved. The output and
// input toasts are separate so a rapid pair of switches replaces each in place
// instead of stacking or overwriting the other.
func audioDeviceToastSummary(kind audio.DeviceKind) string {
	if kind == audio.SourceDevice {
		return "Audio input"
	}
	return "Audio output"
}

// audioDeviceToastBody joins the card's label and its bus/port detail. The
// detail is dropped when the label already carries it, so a USB DAC never reads
// "USB DAC · USB" twice.
func audioDeviceToastBody(device audio.Device) string {
	label := strings.TrimSpace(device.Label)
	detail := strings.TrimSpace(device.Detail)
	if detail == "" || strings.Contains(label, detail) {
		return label
	}
	if label == "" {
		return detail
	}
	return label + " · " + detail
}

// audioDeviceNotification is the native replacement toast for one default
// sink or source switch.
func audioDeviceNotification(change audio.DeviceChange) notify.Content {
	return notify.Content{
		AppName:       "OBAR",
		Summary:       audioDeviceToastSummary(change.Kind),
		Body:          []string{audioDeviceToastBody(change.Device)},
		Urgency:       notify.UrgencyNormal,
		ExpireTimeout: 3000,
	}
}

// notifyAudioDeviceChanged posts one replacement toast. A change with nothing
// readable to show is dropped rather than posted as an empty card.
func notifyAudioDeviceChanged(n localNotifier, replacesID uint32, change audio.DeviceChange) (uint32, bool) {
	if strings.TrimSpace(change.Device.Label) == "" && strings.TrimSpace(change.Device.Detail) == "" {
		return replacesID, false
	}
	return n.post(replacesID, audioDeviceNotification(change)), true
}
