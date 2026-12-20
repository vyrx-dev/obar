package main

import (
	"errors"
	"sync"
	"testing"
)

func TestSaveSequencerDropsAStaleWrite(t *testing.T) {
	var saved string
	sequencer := newSaveSequencer(func(value string) error {
		saved = value
		return nil
	}, func(error) { t.Fatal("unexpected save failure") })

	sequencer.seq.Store(2)
	sequencer.write("old", 1)
	if saved != "" {
		t.Fatal("a superseded write reached the file")
	}
	sequencer.write("new", 2)
	if saved != "new" {
		t.Fatalf("saved %q, want new", saved)
	}
}

func TestSaveSequencerLogsOneFailure(t *testing.T) {
	var failures int
	sequencer := newSaveSequencer(func(int) error {
		return errors.New("disk full")
	}, func(error) { failures++ })

	sequencer.seq.Store(1)
	sequencer.write(0, 1)
	sequencer.seq.Store(2)
	sequencer.write(0, 2)
	if failures != 1 {
		t.Fatalf("failures = %d, want one log line", failures)
	}
}

func TestSaveSequencerSerializesWrites(t *testing.T) {
	// Concurrent calls must serialize access to this unguarded counter.
	var writes int
	sequencer := newSaveSequencer(func(int) error {
		writes++
		return nil
	}, func(error) { t.Error("unexpected save failure") })
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() { sequencer.write(0, 0) })
	}
	wait.Wait()
	if writes != 8 {
		t.Fatalf("got %d writes, want 8", writes)
	}
}
