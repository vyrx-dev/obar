package main

import (
	"sync"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

// barStateValue is the persisted bar view shared by every output. The bar edge
// lives in settings.barPosition, the tray mode in settings.trayMode, the base
// surface opacity in settings.surfaceOpacity, the media label form in
// settings.mediaCompact and the workspace form in settings.workspaceStyle, all
// in the existing config.toml.
type barStateValue struct {
	Position theme.BarPosition
	Drawer   bool
	Opacity  string
	Compact  bool
	// Style is the persisted workspace form name, "numbers" or "pills".
	Style string
}

// initialBarState applies the stored values over the shipped defaults. It
// returns the state that is persisted, the effective bar edge for this session
// and the effective surface opacity for this session. Explicit -position and
// -opacity flags win on screen but are not part of the persisted state, so
// they are never written back by an unrelated toggle.
func initialBarState(values settings.Values, positionFlagged bool, flagPosition theme.BarPosition, opacityFlagged bool, flagOpacity string) (barStateValue, theme.BarPosition, string) {
	state := barStateValue{
		Position: theme.BarBottom,
		Opacity:  settings.SurfaceOpacityDimmed,
		Compact:  values.MediaCompact,
		Style:    settings.WorkspaceStyleNumbers,
	}
	if values.BarPosition == settings.BarPositionTop {
		state.Position = theme.BarTop
	}
	if values.TrayMode != settings.TrayModeNormal {
		state.Drawer = true
	}
	if values.SurfaceOpacity == settings.SurfaceOpacityOpaque {
		state.Opacity = settings.SurfaceOpacityOpaque
	}
	if values.WorkspaceStyle == settings.WorkspaceStylePills {
		state.Style = settings.WorkspaceStylePills
	}
	effective := state.Position
	if positionFlagged {
		effective = flagPosition
	}
	effectiveOpacity := state.Opacity
	if opacityFlagged && (flagOpacity == settings.SurfaceOpacityOpaque || flagOpacity == settings.SurfaceOpacityDimmed) {
		effectiveOpacity = flagOpacity
	}
	return state, effective, effectiveOpacity
}

// overlayPosition maps the persisted notifyPosition/osdPosition string to the
// theme overlay choice. Absent, automatic and unknown values all resolve to
// OverlayAuto, which sits opposite the bar.
func overlayPosition(raw string) theme.OverlayPosition {
	switch raw {
	case settings.OverlayPositionTop:
		return theme.OverlayTop
	case settings.OverlayPositionBottom:
		return theme.OverlayBottom
	default:
		return theme.OverlayAuto
	}
}

func (s barStateValue) positionName() string {
	if s.Position == theme.BarTop {
		return settings.BarPositionTop
	}
	return settings.BarPositionBottom
}

func (s barStateValue) trayModeName() string {
	if s.Drawer {
		return settings.TrayModeDrawer
	}
	return settings.TrayModeNormal
}

func (s barStateValue) surfaceOpacityName() string {
	if s.Opacity == settings.SurfaceOpacityOpaque {
		return settings.SurfaceOpacityOpaque
	}
	return settings.SurfaceOpacityDimmed
}

// workspaceStyleName normalizes the persisted style for the sequencer: an
// unset value means the numbered default.
func (s barStateValue) workspaceStyleName() string {
	if s.Style == settings.WorkspaceStylePills {
		return settings.WorkspaceStylePills
	}
	return settings.WorkspaceStyleNumbers
}

// settleBarEdge records a committed drag edge and writes once only when it
// changed. A cancelled or same-edge drag never reaches this, so it writes
// nothing.
func settleBarEdge(state *barStateValue, edge theme.BarPosition, saves *saveSequencer[barStateValue]) bool {
	if state.Position == edge {
		return false
	}
	state.Position = edge
	saves.persist(*state)
	return true
}

// settleTrayMode records a tray mode toggle and writes once. It is called only
// from the settled middle press, so motion and hover never write.
func settleTrayMode(state *barStateValue, drawer bool, saves *saveSequencer[barStateValue]) bool {
	if state.Drawer == drawer {
		return false
	}
	state.Drawer = drawer
	saves.persist(*state)
	return true
}

// settleSurfaceOpacity records a double-click opacity toggle and writes once.
// It is called only from the settled second release.
func settleSurfaceOpacity(state *barStateValue, opacity string, saves *saveSequencer[barStateValue]) bool {
	if state.Opacity == opacity {
		return false
	}
	state.Opacity = opacity
	saves.persist(*state)
	return true
}

// settleMediaCompact records a media label toggle and writes once. It is called
// only from the settled middle press.
func settleMediaCompact(state *barStateValue, compact bool, saves *saveSequencer[barStateValue]) bool {
	if state.Compact == compact {
		return false
	}
	state.Compact = compact
	saves.persist(*state)
	return true
}

// settleWorkspaceStyle records a workspace style toggle and writes once. It is
// called only from the settled middle press.
func settleWorkspaceStyle(state *barStateValue, style string, saves *saveSequencer[barStateValue]) bool {
	if style != settings.WorkspaceStylePills {
		style = settings.WorkspaceStyleNumbers
	}
	if state.Style == style {
		return false
	}
	state.Style = style
	saves.persist(*state)
	return true
}

// saveSequencer serializes writes and skips queued snapshots superseded
// by a newer change. Each settings group has its own sequence.
type saveSequencer[T any] struct {
	mu          sync.Mutex
	seq         atomic.Uint64
	failureOnce sync.Once
	save        func(T) error
	onError     func(error)
}

func newSaveSequencer[T any](save func(T) error, onError func(error)) *saveSequencer[T] {
	return &saveSequencer[T]{save: save, onError: onError}
}

// persist schedules one write off the dispatch goroutine.
func (s *saveSequencer[T]) persist(state T) {
	seq := s.seq.Add(1)
	go s.write(state, seq)
}

// write runs one queued state if seq is still the newest. The first failure
// logs once; every failed write leaves the in-memory state alone.
func (s *saveSequencer[T]) write(state T, seq uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seq.Load() != seq {
		return
	}
	if err := s.save(state); err != nil {
		s.failureOnce.Do(func() {
			s.onError(err)
		})
	}
}
