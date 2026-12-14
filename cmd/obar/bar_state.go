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
// in the existing layout.json.
type barStateValue struct {
	Position theme.BarPosition
	Drawer   bool
	Opacity  string
	Compact  bool
	// Style is the persisted workspace form name, "numbers" or "pills".
	Style string
}

// initialBarState applies the stored values over the shipped defaults. It
// returns the state that is persisted and the effective bar edge for this
// session: an explicit -position flag wins on screen but is not part of the
// persisted state, so it is never written back by an unrelated toggle.
func initialBarState(values settings.Values, positionFlagged bool, flagPosition theme.BarPosition) (barStateValue, theme.BarPosition) {
	state := barStateValue{
		Position: theme.BarBottom,
		Opacity:  settings.SurfaceOpacityOpaque,
		Compact:  values.MediaCompact,
		Style:    settings.WorkspaceStyleNumbers,
	}
	// ParseBarPosition maps an absent or unknown persisted edge to the bottom
	// default and accepts every one of the four edges.
	state.Position, _ = theme.ParseBarPosition(values.BarPosition)
	if values.TrayMode == settings.TrayModeDrawer {
		state.Drawer = true
	}
	if values.SurfaceOpacity == settings.SurfaceOpacityDimmed {
		state.Opacity = settings.SurfaceOpacityDimmed
	}
	if values.WorkspaceStyle == settings.WorkspaceStylePills {
		state.Style = settings.WorkspaceStylePills
	}
	effective := state.Position
	if positionFlagged {
		effective = flagPosition
	}
	return state, effective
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

// positionName is the persisted edge name. It serializes all four edges so a
// stored left or right is never downgraded by an unrelated settings save.
func (s barStateValue) positionName() string {
	return s.Position.String()
}

func (s barStateValue) trayModeName() string {
	if s.Drawer {
		return settings.TrayModeDrawer
	}
	return settings.TrayModeNormal
}

func (s barStateValue) surfaceOpacityName() string {
	if s.Opacity == settings.SurfaceOpacityDimmed {
		return settings.SurfaceOpacityDimmed
	}
	return settings.SurfaceOpacityOpaque
}

// workspaceStyleName normalizes the persisted style for the sequencer: an
// unset value means the numbered default.
func (s barStateValue) workspaceStyleName() string {
	if s.Style == settings.WorkspaceStylePills {
		return settings.WorkspaceStylePills
	}
	return settings.WorkspaceStyleNumbers
}

// settleBarEdge records a settled edge from a drag, the editor's selector or a
// `--bar` command and writes once only when it changed. Choosing the edge
// already persisted never reaches a write, so nothing is rewritten.
func settleBarEdge(state *barStateValue, edge theme.BarPosition, saves *barStateSaveSequencer) bool {
	if state.Position == edge {
		return false
	}
	state.Position = edge
	saves.persist(*state)
	return true
}

// sendLatestBarPosition queues a settled edge without blocking the Wayland
// dispatch. The channel holds one pending edge, so a newer choice replaces an
// older one and the main loop always applies the last.
func sendLatestBarPosition(changes chan theme.BarPosition, edge theme.BarPosition) {
	select {
	case changes <- edge:
	default:
		select {
		case <-changes:
		default:
		}
		select {
		case changes <- edge:
		default:
		}
	}
}

// settleTrayMode records a tray mode toggle and writes once. It is called only
// from the settled middle press, so motion and hover never write.
func settleTrayMode(state *barStateValue, drawer bool, saves *barStateSaveSequencer) bool {
	if state.Drawer == drawer {
		return false
	}
	state.Drawer = drawer
	saves.persist(*state)
	return true
}

// settleSurfaceOpacity records a double-click opacity toggle and writes once.
// It is called only from the settled second release.
func settleSurfaceOpacity(state *barStateValue, opacity string, saves *barStateSaveSequencer) bool {
	if state.Opacity == opacity {
		return false
	}
	state.Opacity = opacity
	saves.persist(*state)
	return true
}

// settleMediaCompact records a media label toggle and writes once. It is called
// only from the settled middle press.
func settleMediaCompact(state *barStateValue, compact bool, saves *barStateSaveSequencer) bool {
	if state.Compact == compact {
		return false
	}
	state.Compact = compact
	saves.persist(*state)
	return true
}

// settleWorkspaceStyle records a workspace style toggle and writes once. It is
// called only from the settled middle press.
func settleWorkspaceStyle(state *barStateValue, style string, saves *barStateSaveSequencer) bool {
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

// barStateSaveSequencer serializes view-state writes and drops a queued write
// that a newer settled change has already superseded, so a rapid drag, tray,
// opacity or media toggle cannot leave an older state on disk.
type barStateSaveSequencer struct {
	mu          sync.Mutex
	seq         atomic.Uint64
	failureOnce sync.Once
	save        func(barStateValue) error
	onError     func(error)
}

func newBarStateSaveSequencer(save func(barStateValue) error, onError func(error)) *barStateSaveSequencer {
	return &barStateSaveSequencer{save: save, onError: onError}
}

// persist schedules one write off the dispatch goroutine.
func (s *barStateSaveSequencer) persist(state barStateValue) {
	seq := s.seq.Add(1)
	go s.write(state, seq)
}

// write runs one queued state if seq is still the newest. The first failure
// logs once; every failed write leaves the in-memory state alone.
func (s *barStateSaveSequencer) write(state barStateValue, seq uint64) {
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
