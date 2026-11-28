package main

import (
	"sync"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/settings"
)

// layoutSaveSequencer serializes layout writes and drops a queued write that a
// newer settled change has already superseded, so a rapid toggle cannot leave
// an older layout on disk. It is the same contract as textSaveSequencer because
// the Phase 13 editor will write off the dispatch path like the text toggle.
type layoutSaveSequencer struct {
	mu          sync.Mutex
	seq         atomic.Uint64
	failureOnce sync.Once
	save        func([]settings.Module) error
	onError     func(error)
}

func newLayoutSaveSequencer(save func([]settings.Module) error, onError func(error)) *layoutSaveSequencer {
	return &layoutSaveSequencer{save: save, onError: onError}
}

// persist schedules one write off the caller's goroutine.
func (s *layoutSaveSequencer) persist(modules []settings.Module) {
	seq := s.seq.Add(1)
	go s.write(modules, seq)
}

// write runs one queued layout if seq is still the newest. The first failure
// logs once; every failed write leaves the caller's in-memory layout alone.
func (s *layoutSaveSequencer) write(modules []settings.Module, seq uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seq.Load() != seq {
		return
	}
	if err := s.save(modules); err != nil {
		s.failureOnce.Do(func() {
			s.onError(err)
		})
	}
}
