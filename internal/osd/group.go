package osd

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Surface is one output's capsule. Show draws and maps it, Hide unmaps it and
// releases its buffer, and Destroy tears the layer surface down on removal.
type Surface interface {
	Show(level int, muted bool)
	Hide()
	Destroy()
	// Repaint redraws a visible capsule in place, used when the global surface
	// opacity changes. It must not reset the auto-hide window.
	Repaint()
}

// Factory creates one output's capsule with the level it must draw even if the
// compositor configures the surface before Show returns. The production factory
// is NewLayer; tests inject fakes so the group's lifecycle runs without Wayland.
type Factory func(output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, level int, muted bool) (Surface, error)

// Target is the output and its snapshot at show time.
type Target struct {
	Output *wl.Output
	Info   wl.OutputInfo
}

// Group owns every capsule and the one shared auto-hide timer. All methods run
// on the main loop; the timer callback only loads the atomic OnHide callback and
// posts through it, so no surface state is touched off the main goroutine.
type Group struct {
	factory   Factory
	placement theme.BarPlacement
	surfaces  map[*wl.Output]Surface
	targets   []Target
	visible   bool
	level     int
	muted     bool
	closed    bool

	hideDelay time.Duration
	afterFunc func(time.Duration, func()) stoppableTimer
	timer     stoppableTimer
	sequence  atomic.Uint64
	onHide    atomic.Pointer[func(uint64)]

	lastFailure string
}

// NewGroup returns an empty group; nothing is created until the first Show.
func NewGroup(factory Factory, placement theme.BarPlacement) *Group {
	return &Group{
		factory:   factory,
		placement: placement,
		surfaces:  make(map[*wl.Output]Surface),
		hideDelay: theme.OSDHideDelay,
		afterFunc: func(d time.Duration, f func()) stoppableTimer { return time.AfterFunc(d, f) },
	}
}

// SetOnHide sets the callback that posts one auto-hide generation to the main
// select. It may be called before or after a Show: the pointer is atomic, so a
// timer that fires concurrently always loads either the old or the new callback.
func (g *Group) SetOnHide(callback func(uint64)) { g.onHide.Store(&callback) }

// Show draws the capsule on every target, hides surfaces that are no longer
// targets, and restarts the shared 1300 ms window. No surface is created at
// startup; the first call is the first OSD.
func (g *Group) Show(targets []Target, level int, muted bool) {
	if g.closed {
		return
	}
	if level < 0 {
		level = 0
	} else if level > 100 {
		level = 100
	}
	g.targets = append(g.targets[:0], targets...)
	g.level, g.muted = level, muted

	wanted := make(map[*wl.Output]bool, len(targets))
	for _, target := range targets {
		if target.Output != nil {
			wanted[target.Output] = true
		}
	}
	for output, surface := range g.surfaces {
		if !wanted[output] {
			surface.Hide()
		}
	}

	drawn := false
	for _, target := range targets {
		if target.Output == nil {
			continue
		}
		surface := g.surfaces[target.Output]
		if surface == nil {
			created, err := g.factory(target.Output, target.Info, g.placement, level, muted)
			if err != nil {
				g.logFailure(err)
				continue
			}
			g.surfaces[target.Output] = created
			surface = created
		}
		surface.Show(level, muted)
		drawn = true
	}
	if !drawn {
		g.visible = false
		g.stopTimer()
		return
	}
	g.lastFailure = ""
	g.visible = true
	g.resetTimer()
}

// Hide unmaps every capsule, which frees its buffer, and stops the timer.
func (g *Group) Hide() {
	g.stopTimer()
	for _, surface := range g.surfaces {
		surface.Hide()
	}
	g.visible = false
}

// HideIfCurrent hides only when sequence is still the live auto-hide window. A
// timer callback that raced a newer Show is ignored, so it cannot hide an OSD
// that just replaced it.
func (g *Group) HideIfCurrent(sequence uint64) {
	if g.closed || g.sequence.Load() != sequence {
		return
	}
	g.Hide()
}

// SetPlacement recreates the capsules for the new bar edge. The capsule stays at
// the bottom of the output in both cases, but a bottom bar and a top bar place
// it at different heights. A hidden OSD stays hidden; a visible one is redrawn
// with its current value.
func (g *Group) SetPlacement(placement theme.BarPlacement) {
	if g.closed || placement == g.placement {
		return
	}
	wasVisible := g.visible
	g.placement = placement
	g.destroySurfaces()
	g.visible = false
	if wasVisible {
		g.Show(g.targets, g.level, g.muted)
	}
}

// Remove destroys one output's capsule and forgets it. It is safe to call for
// an output that never showed an OSD.
func (g *Group) Remove(output *wl.Output) {
	if g.closed {
		return
	}
	if surface := g.surfaces[output]; surface != nil {
		surface.Destroy()
		delete(g.surfaces, output)
	}
	kept := g.targets[:0]
	for _, target := range g.targets {
		if target.Output != output {
			kept = append(kept, target)
		}
	}
	g.targets = kept
	if len(g.targets) == 0 {
		g.visible = false
		g.stopTimer()
	}
}

// Close stops the timer and destroys every surface.
func (g *Group) Close() {
	if g.closed {
		return
	}
	g.closed = true
	g.stopTimer()
	g.destroySurfaces()
	g.visible = false
}

// Visible reports whether a capsule is currently mapped.
func (g *Group) Visible() bool { return g.visible }

// Repaint redraws every visible capsule in place without touching the shared
// auto-hide timer. A hidden group owns no surface and does nothing.
func (g *Group) Repaint() {
	if g.closed || !g.visible {
		return
	}
	for _, surface := range g.surfaces {
		surface.Repaint()
	}
}

func (g *Group) destroySurfaces() {
	for output, surface := range g.surfaces {
		surface.Destroy()
		delete(g.surfaces, output)
	}
}

func (g *Group) resetTimer() {
	g.stopTimer()
	sequence := g.sequence.Add(1)
	g.timer = g.afterFunc(g.hideDelay, func() {
		if g.sequence.Load() != sequence {
			return
		}
		if callback := g.onHide.Load(); callback != nil {
			(*callback)(sequence)
		}
	})
}

func (g *Group) stopTimer() {
	g.sequence.Add(1)
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
}

// logFailure logs a factory error once while it keeps failing; a successful
// show clears it, so an error that returns later is logged again.
func (g *Group) logFailure(err error) {
	if g.lastFailure == err.Error() {
		return
	}
	g.lastFailure = err.Error()
	log.Printf("obar: osd: %v", err)
}
