package main

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/audio"
	"github.com/vyrx-dev/obar/internal/notify"
)

func TestAudioDeviceToastFormatting(t *testing.T) {
	tests := []struct {
		name    string
		change  audio.DeviceChange
		summary string
		body    string
	}{
		{
			name:    "output with a detail",
			change:  audio.DeviceChange{Kind: audio.SinkDevice, Device: audio.Device{Label: "Audiocular Spark", Detail: "USB"}},
			summary: "Audio output",
			body:    "Audiocular Spark · USB",
		},
		{
			name:    "output without a detail",
			change:  audio.DeviceChange{Kind: audio.SinkDevice, Device: audio.Device{Label: "ALC294 Analog"}},
			summary: "Audio output",
			body:    "ALC294 Analog",
		},
		{
			name:    "detail already in the label",
			change:  audio.DeviceChange{Kind: audio.SinkDevice, Device: audio.Device{Label: "USB DAC", Detail: "USB"}},
			summary: "Audio output",
			body:    "USB DAC",
		},
		{
			name:    "input with a detail",
			change:  audio.DeviceChange{Kind: audio.SourceDevice, Device: audio.Device{Label: "Audiocular Spark Mono", Detail: "USB"}},
			summary: "Audio input",
			body:    "Audiocular Spark Mono · USB",
		},
		{
			name:    "input without a detail",
			change:  audio.DeviceChange{Kind: audio.SourceDevice, Device: audio.Device{Label: "ALC294 Analog"}},
			summary: "Audio input",
			body:    "ALC294 Analog",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := audioDeviceNotification(test.change)
			if content.AppName != "OBAR" || content.Summary != test.summary {
				t.Fatalf("content = %+v, want summary %q", content, test.summary)
			}
			if len(content.Body) != 1 || content.Body[0] != test.body {
				t.Fatalf("body = %v, want %q", content.Body, test.body)
			}
			if content.Urgency != notify.UrgencyNormal || content.ExpireTimeout != 3000 {
				t.Fatalf("urgency/timeout = %v/%d, want normal and 3000", content.Urgency, content.ExpireTimeout)
			}
		})
	}
}

func TestAudioDeviceToastReplacesPerKind(t *testing.T) {
	type posted struct {
		replaces uint32
		content  notify.Content
	}
	var calls []posted
	nextID := uint32(0)
	notifier := localNotifier{
		add: func(replaces uint32, content notify.Content, _ time.Time) uint32 {
			calls = append(calls, posted{replaces: replaces, content: content})
			nextID++
			return nextID
		},
		sync: func() {},
	}

	sink := audio.DeviceChange{Kind: audio.SinkDevice, Device: audio.Device{Label: "Audiocular Spark"}}
	source := audio.DeviceChange{Kind: audio.SourceDevice, Device: audio.Device{Label: "Audiocular Spark Mono"}}

	outputID, ok := notifyAudioDeviceChanged(notifier, 0, sink)
	if !ok || outputID != 1 || len(calls) != 1 {
		t.Fatalf("first output toast = %d/%v calls=%d", outputID, ok, len(calls))
	}
	inputID, ok := notifyAudioDeviceChanged(notifier, 0, source)
	if !ok || inputID != 2 || len(calls) != 2 {
		t.Fatalf("first input toast = %d/%v calls=%d", inputID, ok, len(calls))
	}

	outputID, ok = notifyAudioDeviceChanged(notifier, outputID, sink)
	if !ok || outputID != 3 || calls[2].replaces != 1 {
		t.Fatalf("output replacement = %d/%v calls=%+v", outputID, ok, calls)
	}
	inputID, ok = notifyAudioDeviceChanged(notifier, inputID, source)
	if !ok || inputID != 4 || calls[3].replaces != 2 {
		t.Fatalf("input replacement = %d/%v calls=%+v", inputID, ok, calls)
	}

	if id, ok := notifyAudioDeviceChanged(notifier, 9, audio.DeviceChange{Kind: audio.SinkDevice, Device: audio.Device{}}); ok || id != 9 {
		t.Fatalf("an empty change posted a toast: %d/%v", id, ok)
	}
	if len(calls) != 4 {
		t.Fatalf("an empty change posted an extra call: %+v", calls)
	}
}
