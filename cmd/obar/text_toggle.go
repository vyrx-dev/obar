package main

import (
	"sync"
	"sync/atomic"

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

// textSaveSequencer serializes textModules writes and drops any queued write
// that a newer toggle has already superseded, so a rapid double click cannot
// leave an older state on disk.
type textSaveSequencer struct {
	mu          sync.Mutex
	seq         atomic.Uint64
	failureOnce sync.Once
	save        func([]string) error
	onError     func(error)
}

func newTextSaveSequencer(save func([]string) error, onError func(error)) *textSaveSequencer {
	return &textSaveSequencer{save: save, onError: onError}
}

// persist schedules one write off the caller's goroutine.
func (s *textSaveSequencer) persist(ids []string) {
	seq := s.seq.Add(1)
	go s.write(ids, seq)
}

// write runs one queued state if seq is still the newest. The first failure
// logs once; every failed write leaves the caller's in-memory state alone.
func (s *textSaveSequencer) write(ids []string, seq uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seq.Load() != seq {
		return
	}
	if err := s.save(ids); err != nil {
		s.failureOnce.Do(func() {
			s.onError(err)
		})
	}
}
