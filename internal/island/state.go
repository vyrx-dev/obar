// Package island implements the minimal Dynamic Island feasibility prototype:
// a deterministic hold state machine, a single morphing pill geometry, a pure
// software renderer, and a thin Wayland layer-surface wrapper.
package island

import "time"

// Mode is one visual pill state. Priority runs from lowest to highest in the
// order Clock < Media < Workspace < Expanded < OSD, so the effective mode is
// always the highest-priority active hold.
type Mode uint8

const (
	ModeClock Mode = iota
	ModeMedia
	ModeWorkspace
	ModeExpanded
	ModeOSD
)

// String returns the stable lowercase mode name used by tests and diagnostics.
func (m Mode) String() string {
	switch m {
	case ModeClock:
		return "clock"
	case ModeMedia:
		return "media"
	case ModeWorkspace:
		return "workspace"
	case ModeExpanded:
		return "expanded"
	case ModeOSD:
		return "osd"
	default:
		return "unknown"
	}
}

const (
	// OSDHoldDuration is how long a brightness or volume change stays visible.
	OSDHoldDuration = 1600 * time.Millisecond
	// ExpandedIdleDuration is the expanded panel's inactivity auto-collapse.
	ExpandedIdleDuration = 8 * time.Second
	// WorkspacePulseDuration is the focused-workspace change pulse.
	WorkspacePulseDuration = 1400 * time.Millisecond
)

// OSDKind identifies which transient level the OSD pill reports.
type OSDKind uint8

const (
	OSDBrightness OSDKind = iota
	OSDVolume
)

// OSDLevel is the compact OSD pill's content. Percent is clamped to 0..200,
// matching the existing OSD's amplified-volume range.
type OSDLevel struct {
	Kind    OSDKind
	Percent int
	Muted   bool
}

func (l OSDLevel) clamped() OSDLevel {
	if l.Percent < 0 {
		l.Percent = 0
	} else if l.Percent > 200 {
		l.Percent = 200
	}
	return l
}

// Workspace is the island's copy of one niri workspace.
type Workspace struct {
	ID      uint64
	Idx     int
	Label   string
	Active  bool
	Focused bool
	Urgent  bool
}

// MediaInfo is the compact/expanded media content. It is comparable so callers
// can detect a real change before asking for a repaint.
type MediaInfo struct {
	Title   string
	Artist  string
	Playing bool
	Paused  bool
	Visible bool
}

// State is the deterministic priority state machine. Every mutator takes an
// explicit time.Time so tests and benchmarks never depend on wall time. The
// zero value is ready except for Now, which the first event or Tick sets.
type State struct {
	Now        time.Time
	Mode       Mode
	Recording  bool
	OSD        OSDLevel
	Workspaces []Workspace
	Media      MediaInfo

	osdActive             bool
	osdUntil              time.Time
	osdSeen               [2]bool
	osdLast               [2]OSDLevel
	workspaceActive       bool
	workspaceUntil        time.Time
	workspaceSeen         bool
	focusedWorkspaceID    uint64
	focusedWorkspaceLabel string
	expanded              bool
	expandedUntil         time.Time
}

// NewState returns an empty resting Clock state.
func NewState() *State {
	return &State{}
}

// Tick advances the state machine to now, expiring every hold whose deadline
// has arrived, and returns the effective mode.
func (s *State) Tick(now time.Time) Mode {
	s.Now = now
	if s.osdActive && !now.Before(s.osdUntil) {
		s.osdActive = false
	}
	if s.expanded && !now.Before(s.expandedUntil) {
		s.expanded = false
	}
	if s.workspaceActive && !now.Before(s.workspaceUntil) {
		s.workspaceActive = false
	}
	s.Mode = s.computeMode()
	return s.Mode
}

func (s *State) computeMode() Mode {
	switch {
	case s.osdActive:
		return ModeOSD
	case s.expanded:
		return ModeExpanded
	case s.workspaceActive:
		return ModeWorkspace
	case s.Media.Visible && s.Media.Playing && s.Media.Title != "":
		return ModeMedia
	default:
		return ModeClock
	}
}

// Expanded reports whether the expanded panel hold is currently active.
func (s *State) Expanded() bool { return s.expanded }

// ObserveOSD consumes a brightness or volume snapshot. ok=false leaves the
// baseline untouched. The first valid reading for each source seeds the silent
// baseline without clobbering an active OSD from the other source; only a later
// changed value opens the 1.6 s OSD hold. It reports whether a visible OSD hold
// changed.
func (s *State) ObserveOSD(level OSDLevel, ok bool, now time.Time) bool {
	if !ok {
		return false
	}
	s.Tick(now)
	if level.Kind != OSDVolume {
		level.Kind = OSDBrightness
	}
	level = level.clamped()
	index := 0
	if level.Kind == OSDVolume {
		index = 1
	}
	if !s.osdSeen[index] {
		s.osdSeen[index] = true
		s.osdLast[index] = level
		return false
	}
	if s.osdLast[index] == level {
		return false
	}
	return s.activateOSD(level, index, now)
}

// ShowOSD opens or refreshes the 1.6 s OSD hold immediately for a source whose
// backend already establishes its own baseline and only emits real changes
// (such as internal/brightness) or for synthetic benchmark steps.
func (s *State) ShowOSD(level OSDLevel, now time.Time) bool {
	s.Tick(now)
	if level.Kind != OSDVolume {
		level.Kind = OSDBrightness
	}
	level = level.clamped()
	index := 0
	if level.Kind == OSDVolume {
		index = 1
	}
	return s.activateOSD(level, index, now)
}

func (s *State) activateOSD(level OSDLevel, index int, now time.Time) bool {
	s.osdSeen[index] = true
	s.osdLast[index] = level
	s.OSD = level
	s.osdActive = true
	s.osdUntil = now.Add(OSDHoldDuration)
	s.Mode = s.computeMode()
	return true
}

// SetWorkspaces replaces the workspace snapshot. The first snapshot with a
// focused workspace seeds the baseline without pulsing; a later focused
// workspace change starts the 1.4 s workspace pulse. It reports whether the
// snapshot or effective mode changed.
func (s *State) SetWorkspaces(workspaces []Workspace, now time.Time) bool {
	oldMode := s.Mode
	s.Tick(now)
	changed := !workspacesEqual(s.Workspaces, workspaces)
	s.Workspaces = append(s.Workspaces[:0], workspaces...)

	focusedIndex := -1
	for index, workspace := range workspaces {
		if workspace.Focused {
			focusedIndex = index
			break
		}
	}
	if focusedIndex >= 0 {
		focused := workspaces[focusedIndex]
		if !s.workspaceSeen {
			s.workspaceSeen = true
			s.focusedWorkspaceID = focused.ID
			s.focusedWorkspaceLabel = focused.Label
		} else if focused.ID != s.focusedWorkspaceID || focused.Label != s.focusedWorkspaceLabel {
			s.focusedWorkspaceID = focused.ID
			s.focusedWorkspaceLabel = focused.Label
			s.workspaceActive = true
			s.workspaceUntil = now.Add(WorkspacePulseDuration)
		}
	}
	s.Mode = s.computeMode()
	return changed || s.Mode != oldMode
}

// TriggerWorkspace starts the workspace pulse directly. It is useful for
// synthetic benchmark cycles and explicit tests; normal callers use
// SetWorkspaces so niri focus events drive it.
func (s *State) TriggerWorkspace(now time.Time) {
	s.Tick(now)
	s.workspaceActive = true
	s.workspaceUntil = now.Add(WorkspacePulseDuration)
	s.Mode = s.computeMode()
}

func workspacesEqual(a, b []Workspace) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// SetMedia replaces the transient media snapshot and reports whether it
// changed.
func (s *State) SetMedia(media MediaInfo, now time.Time) bool {
	oldMode := s.Mode
	s.Tick(now)
	if s.Media == media {
		return s.Mode != oldMode
	}
	s.Media = media
	s.Mode = s.computeMode()
	return true
}

// SetRecording updates the persistent recording badge and reports whether it
// changed.
func (s *State) SetRecording(recording bool) bool {
	if s.Recording == recording {
		return false
	}
	s.Recording = recording
	return true
}

// ToggleExpanded toggles the expanded panel hold. Opening starts the 8 s
// inactivity deadline; closing clears it immediately.
func (s *State) ToggleExpanded(now time.Time) bool {
	return s.SetExpanded(!s.expanded, now)
}

// SetExpanded idempotently opens or closes the expanded panel hold at now and
// returns the resulting expanded state. Expanding refreshes the 8 s inactivity
// deadline; collapsing clears it while preserving any active OSD hold.
func (s *State) SetExpanded(expanded bool, now time.Time) bool {
	s.Tick(now)
	if expanded {
		s.expanded = true
		s.expandedUntil = now.Add(ExpandedIdleDuration)
	} else {
		s.expanded = false
		s.expandedUntil = time.Time{}
	}
	s.Mode = s.computeMode()
	return s.expanded
}

// TouchExpanded refreshes the 8 s inactivity deadline while the panel is open.
func (s *State) TouchExpanded(now time.Time) bool {
	s.Tick(now)
	if !s.expanded {
		return false
	}
	previous := s.expandedUntil
	s.expandedUntil = now.Add(ExpandedIdleDuration)
	s.Mode = s.computeMode()
	return !previous.Equal(s.expandedUntil)
}

// NextExpiry returns the exact earliest active hold deadline. It reports false
// while resting in Clock or Media with no active OSD, workspace or expanded
// hold, so the caller arms a hold timer only when one is actually needed.
func (s *State) NextExpiry() (time.Time, bool) {
	var earliest time.Time
	found := false
	consider := func(active bool, until time.Time) {
		if !active || !s.Now.Before(until) {
			return
		}
		if !found || until.Before(earliest) {
			earliest = until
			found = true
		}
	}
	consider(s.osdActive, s.osdUntil)
	consider(s.expanded, s.expandedUntil)
	consider(s.workspaceActive, s.workspaceUntil)
	return earliest, found
}
