package menu

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// closeTestMenu builds a settled, open card with no popup surface. The close
// transition is driven by hand because creating a real surface needs a
// compositor.
func closeTestMenu(t *testing.T) *Menu {
	t.Helper()
	return slideTestMenu(t, theme.BarBottom, 460, 200)
}

// finishTransition jumps the running animation to its end and advances it once,
// as the compositor's frame callback would.
func finishTransition(m *Menu) {
	m.animMu.Lock()
	m.anim.start = time.Now().Add(-time.Second)
	m.animMu.Unlock()
	m.frameStep()
}

func TestCloseSettledRunsOnceAfterTheTransition(t *testing.T) {
	m := closeTestMenu(t)
	calls := 0
	m.SetCloseSettled(func() { calls++ })

	m.mu.Lock()
	m.open = false
	started := m.startCloseAnimationLocked(false)
	m.mu.Unlock()
	if !started {
		t.Fatal("the close found no transition to run")
	}
	if calls != 0 {
		t.Fatal("the settled hook ran before the card finished closing")
	}
	finishTransition(m)
	if calls != 1 {
		t.Fatalf("settled calls = %d, want 1 after the transition", calls)
	}
	finishTransition(m)
	if calls != 1 {
		t.Fatalf("settled calls = %d, want the hook to run only once", calls)
	}
}

func TestCloseSettledRunsImmediatelyWithoutAPopup(t *testing.T) {
	m := closeTestMenu(t)
	calls := 0
	m.SetCloseSettled(func() { calls++ })
	m.Close()
	if calls != 1 {
		t.Fatalf("settled calls = %d, want the hook to run before Close returned", calls)
	}
	if m.onCloseSettled != nil {
		t.Fatal("the consumed hook stayed registered")
	}
	m.Close()
	if calls != 1 {
		t.Fatalf("settled calls = %d, want a second Close to be a no-op", calls)
	}
}

func TestCloseSettledSurvivesASupersededClose(t *testing.T) {
	m := closeTestMenu(t)
	calls := 0
	m.SetCloseSettled(func() { calls++ })

	m.mu.Lock()
	m.open = false
	if !m.startCloseAnimationLocked(false) {
		m.mu.Unlock()
		t.Fatal("the close found no transition to run")
	}
	// Reopening starts a new animation, so the superseded close never reaches
	// its end and the hook must stay for the next real close.
	m.open = true
	m.progress.Store(1000)
	m.startAnimationLocked(m.popup, 0.001, 1, theme.MenuOpenDuration, render.EaseOutQuint, 1, 1, 0, 0, nil)
	m.mu.Unlock()
	finishTransition(m)
	if calls != 0 {
		t.Fatalf("settled calls = %d, want a superseded close to stay silent", calls)
	}
	if m.onCloseSettled == nil {
		t.Fatal("the reopened card dropped the settled hook")
	}
	m.Close()
	if calls != 1 {
		t.Fatalf("settled calls = %d, want the hook to run on the next close", calls)
	}
}

func TestReopenDoesNotClearTheSettledHook(t *testing.T) {
	m := closeTestMenu(t)
	calls := 0
	m.SetCloseSettled(func() { calls++ })
	// An unsized output fails the surface creation, which is far enough into
	// openLocked to prove the open path does not touch the hook.
	m.output = &wl.Output{}
	m.mu.Lock()
	err := m.openLocked(Header{}, []Item{{ID: "one", Label: "one"}})
	registered := m.onCloseSettled != nil
	m.mu.Unlock()
	if err == nil {
		t.Fatal("an unsized output should not open a card")
	}
	if !registered {
		t.Fatal("openLocked cleared the settled hook")
	}
	if calls != 0 {
		t.Fatalf("settled calls = %d, want none on open", calls)
	}
}

func TestCloseSettledDestroyIsIdempotentAndLeavesNoFrame(t *testing.T) {
	m := closeTestMenu(t)
	destroyedInHook := false
	m.SetCloseSettled(func() {
		m.Destroy()
		destroyedInHook = m.destroyed
	})

	m.mu.Lock()
	m.open = false
	started := m.startCloseAnimationLocked(false)
	destroyedEarly := m.destroyed
	m.mu.Unlock()
	if !started || destroyedEarly {
		t.Fatal("the menu was destroyed before the transition ended")
	}
	finishTransition(m)
	if !destroyedInHook || !m.destroyed {
		t.Fatal("the settled hook did not destroy the menu")
	}
	m.Destroy()
	// A late frame after the teardown must not repaint or panic.
	finishTransition(m)
	m.Close()
}

func TestWallpaperCloseKeepsItsPreviewUntilTheCardSettles(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.SetCloseSettled(func() { m.Destroy() })

	m.mu.Lock()
	m.open = false
	if !m.startCloseAnimationLocked(true) {
		m.mu.Unlock()
		t.Fatal("the close found no transition to run")
	}
	m.mu.Unlock()
	if m.drawState.Load() == nil {
		t.Fatal("the closing picker dropped its preview at once")
	}
	finishTransition(m)
	if m.drawState.Load() != nil {
		t.Fatal("the settled picker kept its draw state")
	}
	if !m.destroyed {
		t.Fatal("the settled picker kept its surfaces")
	}
}
