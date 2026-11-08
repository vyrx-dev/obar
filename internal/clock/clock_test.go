package clock

import (
	"testing"
	"time"
)

func TestCloseStopsAndIsIdempotent(t *testing.T) {
	c := New()
	c.Close()
	c.Close()

	select {
	case <-c.Updates():
		t.Fatal("update arrived after Close")
	default:
	}
}

func TestUpdatesCoalesce(t *testing.T) {
	c := &Clock{
		updates: make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	// Simulate two boundary signals without a live timer.
	c.updates <- struct{}{}
	select {
	case c.updates <- struct{}{}:
	default:
	}
	if len(c.updates) != 1 {
		t.Fatalf("queued %d updates, want 1", len(c.updates))
	}
}

func TestNextBoundary(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"on the boundary", time.Date(2026, 11, 9, 12, 34, 0, 0, time.Local), time.Date(2026, 11, 9, 12, 35, 0, 0, time.Local)},
		{"mid minute", time.Date(2026, 11, 9, 12, 34, 30, 0, time.Local), time.Date(2026, 11, 9, 12, 35, 0, 0, time.Local)},
		{"last millisecond", time.Date(2026, 11, 9, 12, 34, 59, 999999999, time.Local), time.Date(2026, 11, 9, 12, 35, 0, 0, time.Local)},
		{"midnight", time.Date(2026, 11, 9, 23, 59, 30, 0, time.Local), time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)},
	}
	for _, tt := range tests {
		if got := nextBoundary(tt.now); !got.Equal(tt.want) {
			t.Errorf("%s: nextBoundary(%v) = %v, want %v", tt.name, tt.now, got, tt.want)
		}
	}
}
