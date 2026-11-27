package bar

import (
	"math"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// workspaceTickFade is the accent tick's travel state. It is advanced by the
// draw that uses the niri snapshot, so an unrelated repaint can never restart
// the travel.
type workspaceTickFade struct {
	initialized bool
	activeID    uint64
	tickX       int32
	fromX       int32
	toX         int32
	startedAt   time.Time
	running     bool
}

// update advances the tick to now. started reports a fresh switch (the caller
// must stop the old frame chain); wantFrames reports that the tick is still
// travelling and the bar owes the next frame.
func (f *workspaceTickFade) update(workspaces []niri.Workspace, scale int32, now time.Time) (tickX int32, started, wantFrames bool) {
	index := activeWorkspaceIndex(workspaces)
	if index < 0 {
		f.activeID = 0
		f.running = false
		f.tickX = -1
		return -1, false, false
	}
	id := workspaces[index].ID
	target := modules.WorkspaceTickX(index, scale)

	switch {
	case !f.initialized:
		f.initialized = true
		f.activeID = id
		f.tickX, f.fromX, f.toX = target, target, target
	case f.activeID == 0:
		// The first active workspace after startup or a niri reconnect is the
		// state the bar starts in, not a switch.
		f.activeID = id
		f.tickX, f.fromX, f.toX = target, target, target
		f.running = false
	case id != f.activeID:
		// A newer switch takes over the running travel from where the tick
		// currently is, so it never snaps back to the old slot.
		from := f.currentX(now)
		f.activeID = id
		f.fromX, f.toX = from, target
		f.startedAt = now
		f.running = true
		started = true
	}

	if f.running {
		progress := float64(now.Sub(f.startedAt)) / float64(theme.WorkspaceTickDuration)
		if progress >= 1 {
			f.tickX = f.toX
			f.running = false
		} else {
			f.tickX = tickAt(f.fromX, f.toX, progress)
		}
	}
	return f.tickX, started, f.running
}

// currentX is the tick's position at now, used when a new switch retargets a
// travel that has not settled yet.
func (f *workspaceTickFade) currentX(now time.Time) int32 {
	if !f.running {
		return f.tickX
	}
	progress := float64(now.Sub(f.startedAt)) / float64(theme.WorkspaceTickDuration)
	if progress >= 1 {
		return f.toX
	}
	return tickAt(f.fromX, f.toX, progress)
}

func tickAt(from, to int32, progress float64) int32 {
	eased := render.EaseOutCubic(progress)
	return int32(math.Round(float64(from) + float64(to-from)*eased))
}

// activeWorkspaceIndex is the slot the output shows as active. The per-output
// IsActive flag wins; IsFocused is the fallback for a snapshot without it.
func activeWorkspaceIndex(workspaces []niri.Workspace) int {
	for index, workspace := range workspaces {
		if workspace.IsActive {
			return index
		}
	}
	for index, workspace := range workspaces {
		if workspace.IsFocused {
			return index
		}
	}
	return -1
}

func activeWorkspaceID(workspaces []niri.Workspace) uint64 {
	if index := activeWorkspaceIndex(workspaces); index >= 0 {
		return workspaces[index].ID
	}
	return 0
}

// workspaceMotion owns the one-shot frame chain that paints the tick travel.
// The mutex covers the travel and its timer: draw runs on the dispatch
// goroutine while the main loop can stop the chain on a drag or a destroy.
//
// generation identifies the live run. A timer callback that already fired can
// be blocked on the mutex while a later draw stops it and arms a new one; the
// captured generation makes that stale callback a no-op, so it cannot clear the
// new timer or ask for an extra frame.
type workspaceMotion struct {
	mu            sync.Mutex
	fade          workspaceTickFade
	timer         *time.Timer
	generation    uint64
	frameInterval time.Duration
}

// interval is the production 16 ms cadence; tests widen it so only the code
// under test schedules a frame.
func (m *workspaceMotion) interval() time.Duration {
	if m.frameInterval > 0 {
		return m.frameInterval
	}
	return theme.WorkspaceTickFrame
}

// armLocked starts one timer for the current run. The callback carries the
// generation it was armed with.
func (m *workspaceMotion) armLocked(b *Bar) {
	m.generation++
	generation := m.generation
	m.timer = time.AfterFunc(m.interval(), func() { b.workspaceFrame(generation) })
}

// stopTimerLocked drops the live timer and invalidates any callback already
// running for it.
func (m *workspaceMotion) stopTimerLocked() {
	m.generation++
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
}

// workspaceTickFor returns the tick position for this output's draw. An output
// with no connector name draws every output's workspaces, so a travel there
// would follow a slot the bar does not own; that fallback stays static under
// the active slot. Named outputs animate.
func (b *Bar) workspaceTickFor(workspaces []niri.Workspace, scale int32) int32 {
	if b.outputName == "" {
		if index := activeWorkspaceIndex(workspaces); index >= 0 {
			return modules.WorkspaceTickX(index, scale)
		}
		return -1
	}
	return b.workspaceTick(workspaces, scale)
}

// workspaceTick returns the tick position for this draw and keeps the frame
// chain matched to the travel. It never paints and never arms a second timer.
func (b *Bar) workspaceTick(workspaces []niri.Workspace, scale int32) int32 {
	motion := &b.workspaceMotion
	motion.mu.Lock()
	defer motion.mu.Unlock()

	tickX, started, wantFrames := motion.fade.update(workspaces, scale, time.Now())
	if started {
		motion.stopTimerLocked()
	}
	switch {
	case wantFrames && motion.timer == nil:
		motion.armLocked(b)
	case !wantFrames && motion.timer != nil:
		motion.stopTimerLocked()
	}
	return tickX
}

// workspaceFrame asks for the next tick frame. It never touches the travel
// state: the draw it triggers advances the tick and either arms the next timer
// or settles. A stale generation returns without a repaint.
func (b *Bar) workspaceFrame(generation uint64) {
	motion := &b.workspaceMotion
	motion.mu.Lock()
	if generation != motion.generation || motion.timer == nil {
		motion.mu.Unlock()
		return
	}
	motion.timer = nil
	motion.mu.Unlock()
	b.requestWorkspaceFrame()
}

// requestWorkspaceFrame repaints the bar for the next tick frame. Production
// has no hook and invalidates the bar's own surface; tests count instead.
func (b *Bar) requestWorkspaceFrame() {
	if b.workspaceRepaint != nil {
		b.workspaceRepaint()
		return
	}
	if b.surface != nil {
		b.surface.Invalidate()
	}
}

// stopWorkspaceMotion ends any running travel without replaying it, used when
// the bar pauses for a drag or is torn down. The tick settles under the target
// slot so a resumed bar never shows it frozen between workspaces.
func (b *Bar) stopWorkspaceMotion() {
	motion := &b.workspaceMotion
	motion.mu.Lock()
	defer motion.mu.Unlock()
	if motion.fade.running {
		motion.fade.tickX = motion.fade.toX
		motion.fade.running = false
	}
	motion.stopTimerLocked()
}
