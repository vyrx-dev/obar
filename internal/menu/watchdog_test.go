package menu

import (
	"testing"
	"time"
)

// TestStalledFrameCallbackCannotStallTheClose pins the watchdog fallback: a
// compositor frame callback that never arrives must not stop the close tween
// halfway, which used to leave the mapped surface (and its blur rectangle)
// behind. The fallback re-arms itself until the transition completes.
func TestStalledFrameCallbackCannotStallTheClose(t *testing.T) {
	m := closeTestMenu(t)
	calls := 0
	m.SetCloseSettled(func() { calls++ })

	m.mu.Lock()
	m.open = false
	if !m.startCloseAnimationLocked(false) {
		m.mu.Unlock()
		t.Fatal("the close found no transition to run")
	}
	m.mu.Unlock()

	// No frame callback ever arrives. Make the tween look running but stale,
	// drop the timer the start armed so this test drives the step itself, and
	// advance once as a stalled fallback would.
	m.animMu.Lock()
	if m.watchdog != nil {
		m.watchdog.Stop()
		m.watchdog = nil
	}
	m.anim.start = time.Now().Add(-40 * time.Millisecond)
	m.lastFrame = time.Time{}
	m.animMu.Unlock()
	m.watchdogStep()

	m.animMu.Lock()
	armed := m.watchdog != nil
	active := m.anim.active
	m.animMu.Unlock()
	if !active {
		t.Fatal("the tween finished after one advance; the test needs a longer window")
	}
	if !armed {
		t.Fatal("the stalled fallback did not re-arm, so the close would stop here")
	}

	// Jump the tween to its end and let the re-armed fallback finish it.
	m.animMu.Lock()
	if m.watchdog != nil {
		m.watchdog.Stop()
	}
	m.anim.start = time.Now().Add(-time.Second)
	m.lastFrame = time.Time{}
	m.animMu.Unlock()
	m.watchdogStep()

	m.animMu.Lock()
	armed = m.watchdog != nil
	active = m.anim.active
	m.animMu.Unlock()
	if active {
		t.Fatal("the close tween is still active after the fallback finished it")
	}
	if calls != 1 {
		t.Fatalf("settled calls = %d, want 1 after the stalled close completed", calls)
	}
	if armed {
		t.Fatal("the watchdog stayed armed after the transition ended")
	}
}
