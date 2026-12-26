package main

import (
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/wl"
)

// clickTarget names the bar region a press landed in. The text toggle adds an
// entry for cpu, memory and disk, which previously had no hit box.
type clickTarget int

const (
	targetElsewhere clickTarget = iota
	targetBattery
	targetVolume
	targetBluetooth
	targetAI
	targetGitHub
	targetWiFi
	targetRecording
	targetTray
	targetWorkspaces
	targetMedia
	targetCPU
	targetMemory
	targetDisk
	targetUpdates
	targetClock
)

// displayTargetModule maps a click target to its module id, or "" when the
// target is not a toggleable module.
func displayTargetModule(target clickTarget) string {
	switch target {
	case targetCPU:
		return "cpu"
	case targetMemory:
		return "memory"
	case targetDisk:
		return "disk"
	case targetWiFi:
		return "wifi"
	case targetVolume:
		return "volume"
	case targetBattery:
		return "battery"
	case targetBluetooth:
		return "bluetooth"
	case targetAI:
		return "ai"
	case targetGitHub:
		return "github"
	case targetUpdates:
		return "updates"
	}
	return ""
}

// moduleDisplayTarget resolves one press to its module display action. A
// middle press toggles text-only mode for the ten text modules; a right press
// toggles value-beside-icon mode for the nine label modules (all but volume).
// Clock and volume right-click keep their existing handlers.
func moduleDisplayTarget(target clickTarget, button uint32) (id string, isLabel bool, ok bool) {
	id = displayTargetModule(target)
	if id == "" {
		return "", false, false
	}
	switch button {
	case wl.BtnMiddle:
		if settings.ValidTextModule(id) {
			return id, false, true
		}
	case wl.BtnRight:
		if settings.ValidLabelModule(id) {
			return id, true, true
		}
	}
	return "", false, false
}

// moduleDisplaySave is the persisted pair of canonical module lists.
type moduleDisplaySave struct {
	text   []string
	labels []string
}

// moduleDisplayState is the in-memory icon/text/label state shared by every
// output. main owns it on the main goroutine and hands each bar immutable
// resolved modes.
type moduleDisplayState struct {
	labels map[string]bool
	text   map[string]bool
}

func newModuleDisplayState(text, labels []string) *moduleDisplayState {
	state := &moduleDisplayState{
		labels: make(map[string]bool),
		text:   make(map[string]bool),
	}
	for _, id := range labels {
		if settings.ValidLabelModule(id) {
			state.labels[id] = true
		}
	}
	for _, id := range text {
		if settings.ValidTextModule(id) {
			state.text[id] = true
		}
	}
	return state
}

// toggleLabel flips value-beside-icon mode. Turning it on while text-only
// replaces text with the label state, restoring the icon and value together.
func (s *moduleDisplayState) toggleLabel(id string) (text, labels []string) {
	if settings.ValidLabelModule(id) {
		if s.text[id] {
			delete(s.text, id)
			s.labels[id] = true
		} else {
			s.labels[id] = !s.labels[id]
		}
	}
	return s.lists()
}

// toggleText flips text-only mode while preserving the label state beside it.
func (s *moduleDisplayState) toggleText(id string) (text, labels []string) {
	if settings.ValidTextModule(id) {
		s.text[id] = !s.text[id]
	}
	return s.lists()
}

// lists returns the enabled ids in canonical bar order so the file, the bars
// and tests all see the same order.
func (s *moduleDisplayState) lists() (text, labels []string) {
	text = make([]string, 0, len(s.text))
	labels = make([]string, 0, len(s.labels))
	for _, id := range settings.TextModuleIDs {
		if s.text[id] {
			text = append(text, id)
		}
		if settings.ValidLabelModule(id) && s.labels[id] {
			labels = append(labels, id)
		}
	}
	return text, labels
}

// mergeReloadedModuleDisplayState applies only the display lists a config
// reload actually changed, preserving an unsaved live preference for the
// other list.
func mergeReloadedModuleDisplayState(live *moduleDisplayState, next layoutReloadState, changes layoutReloadChanges) *moduleDisplayState {
	var liveText, liveLabels []string
	if live != nil {
		liveText, liveLabels = live.lists()
	}
	if changes.TextModules {
		liveText = next.TextModules
	}
	if changes.LabelModules {
		liveLabels = next.LabelModules
	}
	return newModuleDisplayState(liveText, liveLabels)
}

// mode reports one module's effective mode: text wins over label.
func (s *moduleDisplayState) mode(id string) modules.Mode {
	if s.text[id] {
		return modules.ModeText
	}
	if s.labels[id] {
		return modules.ModeIconText
	}
	return modules.ModeIcon
}
