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
// can detect a real change before asking for a repaint. Artwork, position
// anchors and drag state deliberately stay outside this comparable snapshot.
type MediaInfo struct {
	Title           string
	Artist          string
	Album           string
	Playing         bool
	Paused          bool
	Visible         bool
	Length          time.Duration
	Rate            float64
	CanControl      bool
	CanPlay         bool
	CanPause        bool
	CanGoNext       bool
	CanGoPrevious   bool
	CanSeek         bool
	TrackGeneration uint64
}

// PanelKind identifies one expanded island panel. PanelNone is the resting
// compact state; every other value is a panel that can own the expanded hold.
type PanelKind uint8

const (
	PanelNone PanelKind = iota
	PanelMedia
	PanelQuick
	PanelWallpaper
	PanelNotifications
)

// String returns the stable lowercase panel name used by tests and diagnostics.
func (p PanelKind) String() string {
	switch p {
	case PanelNone:
		return "none"
	case PanelMedia:
		return "media"
	case PanelQuick:
		return "quick"
	case PanelWallpaper:
		return "wallpaper"
	case PanelNotifications:
		return "notifications"
	default:
		return "unknown"
	}
}

// PanelMask gates which panels may be opened. PanelNone is always allowed;
// Island treats a zero mask as PanelMaskMedia.
type PanelMask uint8

const (
	PanelMaskMedia PanelMask = 1 << iota
	PanelMaskQuick
	PanelMaskWallpaper
	PanelMaskNotifications
	PanelMaskAll = PanelMaskMedia | PanelMaskQuick | PanelMaskWallpaper | PanelMaskNotifications
)

// Allows reports whether mask permits opening kind. PanelNone is always allowed.
func (m PanelMask) Allows(kind PanelKind) bool {
	switch kind {
	case PanelNone:
		return true
	case PanelMedia:
		return m&PanelMaskMedia != 0
	case PanelQuick:
		return m&PanelMaskQuick != 0
	case PanelWallpaper:
		return m&PanelMaskWallpaper != 0
	case PanelNotifications:
		return m&PanelMaskNotifications != 0
	default:
		return false
	}
}

// RecordingState is the island's independent recording presentation value.
// It mirrors the system backend identity without importing it into the
// renderer state machine.
type RecordingState struct {
	Active     bool
	PID        int
	StartTicks uint64
	StartBoot  time.Duration
	StartKnown bool
}

// State is the deterministic priority state machine. Every mutator takes an
// explicit time.Time so tests and benchmarks never depend on wall time. The
// zero value is ready except for Now, which the first event or Tick sets.
type State struct {
	Now           time.Time
	Mode          Mode
	Recording     bool
	RecordingInfo RecordingState
	OSD           OSDLevel
	Workspaces    []Workspace
	Media         MediaInfo

	mediaSuppressed       bool
	mediaSuppressedAt     time.Time
	osdActive             bool
	osdUntil              time.Time
	osdSeen               [2]bool
	osdLast               [2]OSDLevel
	workspaceActive       bool
	workspaceUntil        time.Time
	workspaceSeen         bool
	focusedWorkspaceID    uint64
	focusedWorkspaceLabel string
	panel                 PanelKind
	panelUntil            time.Time
	panelPaused           bool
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
	if s.panel != PanelNone && !s.panelPaused && !now.Before(s.panelUntil) {
		s.panel = PanelNone
		s.panelUntil = time.Time{}
		s.panelPaused = false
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
	case s.panel != PanelNone:
		return ModeExpanded
	case s.workspaceActive:
		return ModeWorkspace
	case !s.mediaSuppressed && s.compactMediaEligible():
		return ModeMedia
	default:
		return ModeClock
	}
}

func (s *State) compactMediaEligible() bool {
	return s.Media.Visible &&
		s.Media.Playing &&
		!s.Media.Paused &&
		mediaPrimaryLabel(s.Media) != ""
}

// PreferClock suppresses compact playing Media in favour of the Clock view. It
// succeeds only from actively playing compact Media and reports whether the
// visible mode transitioned.
func (s *State) PreferClock(now time.Time) bool {
	s.Tick(now)
	old := s.Mode
	if s.Mode != ModeMedia || !s.compactMediaEligible() || s.mediaSuppressed {
		return false
	}
	s.mediaSuppressed = true
	s.mediaSuppressedAt = now
	s.Mode = s.computeMode()
	return s.Mode != old
}

// RestoreMedia clears a Clock preference while compact playing media exists
// and reports whether the visible mode transitioned.
func (s *State) RestoreMedia(now time.Time) bool {
	s.Tick(now)
	old := s.Mode
	if s.Mode != ModeClock || !s.compactMediaEligible() || !s.mediaSuppressed {
		return false
	}
	s.mediaSuppressed = false
	s.mediaSuppressedAt = time.Time{}
	s.Mode = s.computeMode()
	return s.Mode != old
}

// MediaInteracted clears the Clock preference even behind a higher-priority
// hold and recomputes the effective mode. It reports whether the visible mode
// changed.
func (s *State) MediaInteracted(now time.Time) bool {
	s.Tick(now)
	old := s.Mode
	wasSuppressed := s.mediaSuppressed
	s.mediaSuppressed = false
	s.mediaSuppressedAt = time.Time{}
	if !wasSuppressed {
		return false
	}
	s.Mode = s.computeMode()
	return s.Mode != old
}

// MediaInteractedAt clears the preference only when the authoritative action
// still targets the selected track generation and occurred after the latest
// manual Clock preference. Seeks use this to reject delayed completions.
func (s *State) MediaInteractedAt(generation uint64, at, now time.Time) bool {
	s.Tick(now)
	if !s.mediaSuppressed || s.Media.TrackGeneration != generation {
		return false
	}
	if at.Before(s.mediaSuppressedAt) {
		return false
	}
	old := s.Mode
	s.mediaSuppressed = false
	s.mediaSuppressedAt = time.Time{}
	s.Mode = s.computeMode()
	return s.Mode != old
}

// CurrentClockPreferenceAt returns when the active manual Clock preference was
// established, or the zero time when no preference is active.
func (s *State) CurrentClockPreferenceAt() time.Time {
	if !s.mediaSuppressed {
		return time.Time{}
	}
	return s.mediaSuppressedAt
}

// Panel returns the active panel kind, or PanelNone while resting.
func (s *State) Panel() PanelKind { return s.panel }

// Expanded reports whether an expanded panel hold is currently active.
func (s *State) Expanded() bool { return s.panel != PanelNone }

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
	if s.Mode == ModeExpanded && s.panel == PanelQuick {
		s.osdSeen[index] = true
		s.osdLast[index] = level
		s.OSD = level
		return false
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
// changed. Playback state, track identity or player changes clear a manual
// Clock preference; ordinary metadata, position, artwork and capability
// updates leave it intact.
func (s *State) SetMedia(media MediaInfo, now time.Time) bool {
	oldMode := s.Mode
	s.Tick(now)
	// Drop a Clock preference before installing the new snapshot when
	// playback or track identity changed. Pause/resume therefore never flashes
	// Clock -> Media -> Clock while waiting for the authoritative snapshot.
	if !media.Visible ||
		media.TrackGeneration != s.Media.TrackGeneration ||
		media.Playing != s.Media.Playing ||
		media.Paused != s.Media.Paused {
		s.mediaSuppressed = false
		s.mediaSuppressedAt = time.Time{}
	}
	if s.Media == media {
		s.Mode = s.computeMode()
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
	if !recording {
		s.RecordingInfo = RecordingState{}
	} else if !s.RecordingInfo.Active {
		s.RecordingInfo = RecordingState{Active: true}
	}
	return true
}

// SetRecordingState installs one detailed recording observation while keeping
// the boolean Recording field compatible. An established known start time is
// retained across a single auxiliary read failure for the same PID and
// identity changes replace it immediately.
func (s *State) SetRecordingState(info RecordingState, _ time.Time) bool {
	if !info.Active {
		info = RecordingState{}
	} else {
		info.Active = true
		old := s.RecordingInfo
		if old.Active && old.StartKnown && old.PID > 0 && old.StartTicks > 0 &&
			!info.StartKnown && info.PID > 0 && info.StartTicks > 0 &&
			info.PID == old.PID && info.StartTicks == old.StartTicks {
			info.StartTicks = old.StartTicks
			info.StartBoot = old.StartBoot
			info.StartKnown = true
		}
	}
	if s.RecordingInfo == info && s.Recording == info.Active {
		return false
	}
	s.RecordingInfo = info
	s.Recording = info.Active
	return true
}

// SetPanel opens, switches or closes the panel at now. Closing clears the
// deadline and paused flag; opening starts the 8 s inactivity deadline.
func (s *State) SetPanel(kind PanelKind, now time.Time) PanelKind {
	s.Tick(now)
	return s.setPanelLocked(kind, now)
}

func (s *State) setPanelLocked(kind PanelKind, now time.Time) PanelKind {
	if kind == PanelNone {
		s.panel = PanelNone
		s.panelUntil = time.Time{}
		s.panelPaused = false
	} else {
		s.panel = kind
		s.panelPaused = false
		s.panelUntil = now.Add(ExpandedIdleDuration)
	}
	s.Mode = s.computeMode()
	return s.panel
}

// TogglePanel closes the panel when kind is PanelNone or already active,
// otherwise opens or switches to kind.
func (s *State) TogglePanel(kind PanelKind, now time.Time) PanelKind {
	s.Tick(now)
	if kind == PanelNone || s.panel == kind {
		return s.setPanelLocked(PanelNone, now)
	}
	return s.setPanelLocked(kind, now)
}

// TouchPanel refreshes the 8 s inactivity deadline while a panel is open and
// not paused. It reports whether the deadline changed.
func (s *State) TouchPanel(now time.Time) bool {
	s.Tick(now)
	if s.panel == PanelNone || s.panelPaused {
		return false
	}
	previous := s.panelUntil
	s.panelUntil = now.Add(ExpandedIdleDuration)
	return !previous.Equal(s.panelUntil)
}

// SetPanelIdlePaused pauses or resumes inactivity auto-collapse while a panel
// is open. Resuming refreshes the 8 s deadline; it reports whether the pause
// state changed.
func (s *State) SetPanelIdlePaused(paused bool, now time.Time) bool {
	s.Tick(now)
	if s.panel == PanelNone || s.panelPaused == paused {
		return false
	}
	s.panelPaused = paused
	if !paused {
		s.panelUntil = now.Add(ExpandedIdleDuration)
	}
	return true
}

// ToggleExpanded toggles the expanded hold. Opening uses the Media panel and
// closing collapses any open panel immediately.
func (s *State) ToggleExpanded(now time.Time) bool {
	s.Tick(now)
	if s.panel != PanelNone {
		s.setPanelLocked(PanelNone, now)
		return false
	}
	s.setPanelLocked(PanelMedia, now)
	return true
}

// SetExpanded idempotently opens or closes the expanded panel hold at now and
// returns the resulting expanded state. Expanding preserves the active panel
// (defaulting to Media) and refreshes the 8 s deadline; collapsing closes it.
func (s *State) SetExpanded(expanded bool, now time.Time) bool {
	s.Tick(now)
	if expanded {
		kind := s.panel
		if kind == PanelNone {
			kind = PanelMedia
		}
		s.setPanelLocked(kind, now)
	} else {
		s.setPanelLocked(PanelNone, now)
	}
	return s.panel != PanelNone
}

// TouchExpanded refreshes the 8 s inactivity deadline while the panel is open.
func (s *State) TouchExpanded(now time.Time) bool {
	return s.TouchPanel(now)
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
	consider(s.panel != PanelNone && !s.panelPaused, s.panelUntil)
	consider(s.workspaceActive, s.workspaceUntil)
	return earliest, found
}
