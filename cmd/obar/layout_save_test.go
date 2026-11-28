package main

import (
	"errors"
	"sync"
	"testing"

	"github.com/vyrx-dev/obar/internal/settings"
)

func TestLayoutSaveSequencerDropsAStaleWrite(t *testing.T) {
	var saved []settings.Module
	sequencer := newLayoutSaveSequencer(func(modules []settings.Module) error {
		saved = modules
		return nil
	}, func(error) { t.Fatal("unexpected save failure") })

	first := []settings.Module{{ID: "cpu", Enabled: true, Section: settings.SectionRight, Order: 0}}
	second := []settings.Module{{ID: "cpu", Enabled: false, Section: settings.SectionRight, Order: 0}}
	sequencer.seq.Store(2)
	sequencer.write(first, 1)
	if saved != nil {
		t.Fatal("a superseded layout reached the file")
	}
	sequencer.write(second, 2)
	if len(saved) != 1 || saved[0].Enabled {
		t.Fatalf("newest layout = %+v, want the disabled cpu row", saved)
	}
}

func TestLayoutSaveSequencerLogsOneFailure(t *testing.T) {
	var failures int
	sequencer := newLayoutSaveSequencer(func([]settings.Module) error {
		return errors.New("disk full")
	}, func(error) { failures++ })

	sequencer.seq.Store(1)
	sequencer.write(nil, 1)
	sequencer.seq.Store(2)
	sequencer.write(nil, 2)
	if failures != 1 {
		t.Fatalf("failures = %d, want one log line", failures)
	}
}

func TestLayoutSaveSequencerSerializesWrites(t *testing.T) {
	var mu sync.Mutex
	active, peak := 0, 0
	sequencer := newLayoutSaveSequencer(func([]settings.Module) error {
		mu.Lock()
		active++
		if active > peak {
			peak = active
		}
		mu.Unlock()
		mu.Lock()
		active--
		mu.Unlock()
		return nil
	}, func(error) {})

	var wait sync.WaitGroup
	for i := 0; i < 8; i++ {
		wait.Add(1)
		go func(seq uint64) {
			defer wait.Done()
			sequencer.seq.Store(seq)
			sequencer.write(nil, seq)
		}(uint64(i + 1))
	}
	wait.Wait()
	if peak > 1 {
		t.Fatalf("peak concurrent writes = %d, want one", peak)
	}
}
