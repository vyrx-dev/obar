package main

import (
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

// textToggleTarget returns the module a press toggles. Only a middle press
// inside one of the ten toggle module boxes does anything; every other target
// and button keeps its existing behaviour.
func textToggleTarget(target clickTarget, button uint32) (string, bool) {
	if button != wl.BtnMiddle {
		return "", false
	}
	switch target {
	case targetCPU:
		return "cpu", true
	case targetMemory:
		return "memory", true
	case targetDisk:
		return "disk", true
	case targetWiFi:
		// On ethernet the label stays `eth <ifname>`, so this toggle is
		// invisible until a wireless connection replaces it.
		return "wifi", true
	case targetVolume:
		return "volume", true
	case targetBattery:
		return "battery", true
	case targetBluetooth:
		return "bluetooth", true
	case targetAI:
		return "ai", true
	case targetGitHub:
		return "github", true
	case targetUpdates:
		return "updates", true
	}
	return "", false
}

// textModuleState is the in-memory icon/text state shared by every output.
// main owns it on the main goroutine and hands each bar an immutable list.
type textModuleState struct {
	enabled map[string]bool
}

func newTextModuleState(ids []string) *textModuleState {
	state := &textModuleState{enabled: make(map[string]bool)}
	for _, id := range ids {
		if settings.ValidTextModule(id) {
			state.enabled[id] = true
		}
	}
	return state
}

// toggle flips one module and returns the full list in bar order. An unknown
// id leaves the state unchanged.
func (s *textModuleState) toggle(id string) []string {
	if settings.ValidTextModule(id) {
		s.enabled[id] = !s.enabled[id]
	}
	return s.list()
}

// list returns the enabled ids in bar order, so the file, the bars and the
// tests all see the same order.
func (s *textModuleState) list() []string {
	ids := make([]string, 0, len(s.enabled))
	for _, id := range settings.TextModuleIDs {
		if s.enabled[id] {
			ids = append(ids, id)
		}
	}
	return ids
}
