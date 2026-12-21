package island

import (
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Surface tiers. Every compact morph animates inside the 320x40 surface with
// zero buffer reallocations; explicit panels upgrade to the matching tier, and
// shrink back only after the shrink morph has settled.
const (
	CompactWidth   int32 = 320
	CompactHeight  int32 = 40
	ExpandedWidth  int32 = theme.IslandMediaWidth + theme.IslandTierPadX
	ExpandedHeight int32 = theme.IslandMediaHeight + theme.IslandTierPadY
	PanelWidth     int32 = theme.IslandPanelWidth + theme.IslandTierPadX
	PanelHeight    int32 = theme.IslandPanelHeight + theme.IslandTierPadY
	WideWidth      int32 = theme.IslandWideWidth + theme.IslandTierPadX
	WideHeight     int32 = theme.IslandWideHeight + theme.IslandTierPadY
	// TopMargin is the pill's logical top inset inside its tier surface. Both
	// compact (6 + 28 + 6) and expanded (6 + 112 + 6) tiers are symmetric.
	TopMargin int32 = 6
	// CompactExclusiveZone is the top logical screen height reserved via
	// zwlr_layer_surface_v1.set_exclusive_zone when exclusive_zone is enabled:
	// TopMargin (6) + CompactPillHeight (28) = 34 px flush with the pill's
	// bottom border. Compositors add their own outer window gap below the
	// exclusive zone, so 34 px avoids double-stacking gaps while still keeping
	// windows cleanly clear of the pill even at 0 px gaps and preventing window
	// reflow when the pill temporarily expands.
	CompactExclusiveZone int32 = TopMargin + int32(CompactPillHeight)
	// MorphDuration is the EaseOutQuint pill morph duration.
	MorphDuration = 220 * time.Millisecond
	// WorkspaceMorphDuration is the EaseOutQuint dot-to-capsule morph duration
	// when workspace focus moves.
	WorkspaceMorphDuration = 180 * time.Millisecond
)

// Target pill sizes per mode in logical pixels. Compact modes stay tight around
// their content (narrow clock and dynamic workspace pill) and only widen when
// media, OSD or expanded controls actually need the space.
const (
	ClockPillWidth     float64 = 76
	WorkspacePillWidth float64 = 68 // canonical 4-workspace width (38 + 10*(4-1))
	TimerPillWidth     float64 = float64(theme.IslandCompactTimerWidth)
	MediaPillWidth     float64 = 220
	OSDPillWidth       float64 = 232
	ExpandedPillWidth  float64 = float64(theme.IslandMediaWidth)
	TimerCardWidth     float64 = float64(theme.IslandTimerCardWidth)
	TimerCardHeight    float64 = float64(theme.IslandTimerCardHeight)

	CompactPillHeight  float64 = 28
	CompactPillRadius  float64 = 14
	ExpandedPillHeight float64 = float64(theme.IslandMediaHeight)
	ExpandedPillRadius float64 = float64(theme.IslandPanelRadius)
	PanelPillHeight    float64 = float64(theme.IslandPanelHeight)
	WidePillHeight     float64 = float64(theme.IslandWideHeight)

	maxCompactWorkspaces = 11
	wsActiveWidth        = theme.IslandWorkspaceActiveWidth
	wsActiveHeight       = theme.IslandWorkspaceActiveHeight
	wsInactiveDiameter   = theme.IslandWorkspaceDotDiameter
	wsDotGap             = theme.IslandWorkspaceGap
	wsOverflowActiveW    = theme.IslandWorkspaceOverflowActiveW
	wsOverflowActiveH    = theme.IslandWorkspaceOverflowActiveH
	wsOverflowGap        = theme.IslandWorkspaceOverflowGap
	wsOverflowDot        = theme.IslandWorkspaceOverflowDot
	wsPadX               = theme.IslandWorkspacePadX
	wsMaxWidth           = 148.0
)

// CompactStatus describes recording decoration that changes compact target
// sizes without any new configuration key.
type CompactStatus struct {
	Recording    bool
	ElapsedKnown bool
	ElapsedHour  bool
}

func (s CompactStatus) normalized() CompactStatus {
	if !s.Recording {
		s.ElapsedKnown = false
		s.ElapsedHour = false
		return s
	}
	if !s.ElapsedKnown {
		s.ElapsedHour = false
	}
	return s
}

// WorkspaceWindowInfo is the compact workspace row window computed once per
// snapshot. Selected and SelectedIdx are -1 when no workspace is selected;
// Start is the 0-based range anchor into the full workspace list.
type WorkspaceWindowInfo struct {
	Start       int
	Count       int
	Selected    int
	SelectedIdx int
	Total       int
}

var workspaceInactiveDotColor = color.RGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff}

// WorkspaceDot is one interpolated compact workspace indicator (pill or dot).
type WorkspaceDot struct {
	W, H  float64
	Color color.RGBA
}

type workspaceDotAnim struct {
	id   uint64
	from WorkspaceDot
	to   WorkspaceDot
	cur  WorkspaceDot
}

func workspaceDotTarget(workspace Workspace) WorkspaceDot {
	if workspaceIsActive(workspace) {
		return WorkspaceDot{W: wsActiveWidth, H: wsActiveHeight, Color: theme.AccentForeground}
	}
	col := workspaceInactiveDotColor
	if workspace.Urgent {
		col = theme.WorkspaceUrgentForeground
	}
	return WorkspaceDot{W: wsInactiveDiameter, H: wsInactiveDiameter, Color: col}
}

func workspaceDotTargetForLayout(workspace Workspace, selected, overflow, activeForced bool) WorkspaceDot {
	if selected && (activeForced || workspaceIsActive(workspace)) {
		if overflow {
			return WorkspaceDot{W: wsOverflowActiveW, H: wsOverflowActiveH, Color: theme.AccentForeground}
		}
		return WorkspaceDot{W: wsActiveWidth, H: wsActiveHeight, Color: theme.AccentForeground}
	}
	inactive := workspace
	inactive.Active = false
	inactive.Focused = false
	return workspaceDotTarget(inactive)
}

// workspaceDotTargetFor renders only the selected slot as the active capsule
// even when a multi-output snapshot carries several Active flags.
func workspaceDotTargetFor(workspace Workspace, selected bool) WorkspaceDot {
	return workspaceDotTargetForLayout(workspace, selected, false, false)
}

// selectedWorkspaceIndex finds the first Focused workspace, else the first
// Active one, else -1 without inventing a focus.
func selectedWorkspaceIndex(workspaces []Workspace) int {
	for index := range workspaces {
		if workspaces[index].Focused {
			return index
		}
	}
	for index := range workspaces {
		if workspaces[index].Active {
			return index
		}
	}
	return -1
}

func workspaceWindowInfoFor(workspaces []Workspace) WorkspaceWindowInfo {
	total := len(workspaces)
	info := WorkspaceWindowInfo{Start: 0, Count: 0, Selected: -1, SelectedIdx: -1, Total: total}
	if total == 0 {
		return info
	}
	index := selectedWorkspaceIndex(workspaces)
	selected := -1
	if index >= 0 {
		selected = index
		info.SelectedIdx = workspaces[index].Idx
	}
	anchor := index
	if anchor < 0 {
		anchor = 0
	}
	if total <= maxCompactWorkspaces {
		info.Count = total
		info.Selected = selected
		return info
	}
	start := anchor - maxCompactWorkspaces/2
	if start < 0 {
		start = 0
	}
	if maxStart := total - maxCompactWorkspaces; start > maxStart {
		start = maxStart
	}
	info.Start = start
	info.Count = maxCompactWorkspaces
	if selected >= 0 {
		info.Selected = selected - start
	}
	return info
}

// workspaceWindow returns the at most 11 workspace subslice centered around
// the selected workspace plus the selected slot inside that window. It never
// allocates and anchors at the start when no workspace is selected.
func workspaceWindow(workspaces []Workspace) ([]Workspace, int) {
	info := workspaceWindowInfoFor(workspaces)
	if info.Count == 0 {
		return workspaces[:0], -1
	}
	return workspaces[info.Start : info.Start+info.Count], info.Selected
}

func lerpByte(a, b uint8, t float64) uint8 {
	v := math.Round(float64(a) + (float64(b)-float64(a))*t)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func lerpWorkspaceDot(from, to WorkspaceDot, t float64) WorkspaceDot {
	return WorkspaceDot{
		W: from.W + (to.W-from.W)*t,
		H: from.H + (to.H-from.H)*t,
		Color: color.RGBA{
			R: lerpByte(from.Color.R, to.Color.R, t),
			G: lerpByte(from.Color.G, to.Color.G, t),
			B: lerpByte(from.Color.B, to.Color.B, t),
			A: lerpByte(from.Color.A, to.Color.A, t),
		},
	}
}

type pillSize struct {
	w, h, r float64
}

// WorkspacePillWidthFor computes a tight logical pill width for count
// workspaces (clamped to 1..11): 12 px padding each side, one active capsule,
// 4 px inactive dots, and 6 px edge-to-edge gaps (4 px in overflow rows),
// floored at 58 px. Recording keeps the unified W-22 primary clearance by
// adding 10 px to the normal row width (the row layout subtracts it again).
func WorkspacePillWidthFor(count int, recording bool) float64 {
	if count < 1 {
		count = 1
	} else if count > maxCompactWorkspaces {
		count = maxCompactWorkspaces
	}
	base := 38.0 + 10.0*float64(count-1)
	if recording {
		base += 10.0
	}
	w := base
	if w < 58 {
		w = 58
	}
	if recording && w > wsMaxWidth {
		w = wsMaxWidth
	}
	return w
}

func targetPill(mode Mode) pillSize {
	return targetPillFor(mode, 4, false)
}

func targetPillFor(mode Mode, workspaceCount int, recording bool) pillSize {
	panel := PanelNone
	if mode == ModeExpanded {
		panel = PanelMedia
	}
	return targetPillForPanel(mode, panel, workspaceCount, recording, 0)
}

// compactLayout is the single source for compact target size, recording dot
// placement, elapsed/decor visibility, and primary content clearance. Target
// sizing, painting, text fitting and hit testing all consult it.
type compactLayout struct {
	mode         Mode
	recording    bool
	elapsedKnown bool
	elapsedHour  bool
	showDot      bool
	showElapsed  bool
	width        float64
	height       float64
	radius       float64
	primaryWidth float64
	clearance    float64
	dotLocalX    float64
	dotLocalY    float64
}

func compactPillWidth(mode Mode, workspaceCount int, status CompactStatus) float64 {
	switch mode {
	case ModeWorkspace:
		return WorkspacePillWidthFor(workspaceCount, status.Recording)
	case ModeMedia:
		if status.Recording {
			return float64(theme.IslandCompactMediaRecWidth)
		}
		return MediaPillWidth
	case ModeOSD:
		if status.Recording {
			return float64(theme.IslandCompactOSDRecWidth)
		}
		return OSDPillWidth
	case ModeTimer:
		if status.Recording {
			return float64(theme.IslandCompactTimerRecWidth)
		}
		return TimerPillWidth
	default:
		if status.Recording && status.ElapsedKnown {
			if status.ElapsedHour {
				return float64(theme.IslandCompactElapsedHourWidth)
			}
			return float64(theme.IslandCompactElapsedWidth)
		}
		return ClockPillWidth
	}
}

func compactLayoutFor(mode Mode, workspaceCount int, status CompactStatus) compactLayout {
	status = status.normalized()
	w := compactPillWidth(mode, workspaceCount, status)
	layout := compactLayout{
		mode:         mode,
		recording:    status.Recording,
		elapsedKnown: status.ElapsedKnown,
		elapsedHour:  status.ElapsedHour,
		showDot:      status.Recording,
		showElapsed:  mode == ModeClock && status.Recording && status.ElapsedKnown,
		width:        w,
		height:       CompactPillHeight,
		radius:       CompactPillRadius,
		primaryWidth: compactPrimaryWidth(w, status.Recording),
		dotLocalX:    w - float64(theme.IslandCompactRecordingInset),
		dotLocalY:    CompactPillHeight / 2,
	}
	if status.Recording {
		layout.clearance = float64(theme.IslandCompactPrimaryClearance)
	}
	return layout
}

func compactLayoutForMetrics(mode Mode, m pillMetrics, status CompactStatus) compactLayout {
	status = status.normalized()
	layout := compactLayout{
		mode:         mode,
		recording:    status.Recording,
		elapsedKnown: status.ElapsedKnown,
		elapsedHour:  status.ElapsedHour,
		showDot:      status.Recording,
		showElapsed:  mode == ModeClock && status.Recording && status.ElapsedKnown,
		width:        m.pillW,
		height:       m.pillH,
		radius:       m.pillR,
		primaryWidth: compactPrimaryWidth(m.pillW, status.Recording),
		dotLocalX:    m.pillW - float64(theme.IslandCompactRecordingInset),
		dotLocalY:    m.pillH / 2,
	}
	if status.Recording {
		layout.clearance = float64(theme.IslandCompactPrimaryClearance)
	}
	return layout
}

func targetPillForPanel(mode Mode, panel PanelKind, workspaceCount int, recording bool, maxLogicalWidth float64) pillSize {
	status := CompactStatus{Recording: recording}
	return targetPillForPanelStatus(mode, panel, workspaceCount, status, maxLogicalWidth)
}

func targetPillForPanelStatus(mode Mode, panel PanelKind, workspaceCount int, status CompactStatus, maxLogicalWidth float64) pillSize {
	status = status.normalized()
	if mode == ModeExpanded {
		switch panel {
		case PanelTimer:
			return pillSize{
				w: TimerCardWidth,
				h: TimerCardHeight,
				r: float64(theme.IslandPanelRadius),
			}
		case PanelQuick, PanelNotifications:
			return pillSize{
				w: float64(theme.IslandPanelWidth),
				h: PanelPillHeight,
				r: float64(theme.IslandPanelRadius),
			}
		case PanelWallpaper:
			w := float64(theme.IslandWideWidth)
			if maxLogicalWidth > 0 && maxLogicalWidth < float64(WideWidth) {
				clamped := maxLogicalWidth - 2*float64(theme.IslandWideGutter)
				if clamped < 0 {
					clamped = 0
				}
				if clamped < w {
					w = clamped
				}
			}
			return pillSize{w: w, h: WidePillHeight, r: float64(theme.IslandPanelRadius)}
		default:
			return pillSize{w: ExpandedPillWidth, h: ExpandedPillHeight, r: ExpandedPillRadius}
		}
	}
	layout := compactLayoutFor(mode, workspaceCount, status)
	return pillSize{w: layout.width, h: layout.height, r: layout.radius}
}

// compactPrimaryWidth returns the logical width available to primary compact
// content before the recording dot clearance. Non-recording views retain the
// full shell width.
func compactPrimaryWidth(pillW float64, recording bool) float64 {
	if recording {
		pillW -= float64(theme.IslandCompactPrimaryClearance)
		if pillW < 0 {
			pillW = 0
		}
	}
	return pillW
}

func frameCompactStatus(frame Frame) CompactStatus {
	status := CompactStatus{
		Recording:    frame.Recording,
		ElapsedKnown: frame.Recording && frame.RecordingElapsedKnown,
		ElapsedHour:  frame.RecordingElapsed >= time.Hour,
	}
	return status.normalized()
}

func frameWorkspaceTotal(frame Frame) int {
	if frame.WorkspaceWindow.Total > 0 {
		return frame.WorkspaceWindow.Total
	}
	if len(frame.Workspaces) > 0 {
		return len(frame.Workspaces)
	}
	return frame.WorkspaceDotCount
}

func frameTargetPill(frame Frame, maxLogicalWidth float64) pillSize {
	return targetPillForPanelStatus(frame.Mode, effectivePanel(frame), frameWorkspaceTotal(frame), frameCompactStatus(frame), maxLogicalWidth)
}

// Geometry owns the pill's current animated logical size, radius, and
// workspace indicator morphs. It is a pure value stepper: callers pass the
// time explicitly, which lets the live OnFrame callback and deterministic tests
// share the exact same interpolation.
type Geometry struct {
	Mode              Mode
	Panel             PanelKind
	W, H              float64
	Radius            float64
	WorkspaceDots     [maxCompactWorkspaces]WorkspaceDot
	WorkspaceDotCount int
	WorkspaceSelected int
	WorkspaceWindow   WorkspaceWindowInfo
	compact           CompactStatus

	wsSnapNext bool

	from            pillSize
	to              pillSize
	started         time.Time
	duration        time.Duration
	animating       bool
	ready           bool
	maxLogicalWidth float64

	wsAnims     [maxCompactWorkspaces]workspaceDotAnim
	wsStarted   time.Time
	wsDuration  time.Duration
	wsAnimating bool
	wsReady     bool
}

// NewGeometry returns a compact Clock pill ready to step.
func NewGeometry() *Geometry {
	return &Geometry{duration: MorphDuration, wsDuration: WorkspaceMorphDuration}
}

func (g *Geometry) ensureDuration() {
	if g.duration <= 0 {
		g.duration = MorphDuration
	}
	if g.wsDuration <= 0 {
		g.wsDuration = WorkspaceMorphDuration
	}
}

// SetMode retargets the pill to mode at now using default compact widths.
func (g *Geometry) SetMode(mode Mode, now time.Time) bool {
	return g.SetTarget(mode, 4, false, now)
}

// SetMaxWidth records the output logical width for clamping wide panels. A
// non-positive value clears the clamp.
func (g *Geometry) SetMaxWidth(logicalWidth float64) {
	if logicalWidth < 0 {
		logicalWidth = 0
	}
	g.maxLogicalWidth = logicalWidth
}

// SetTarget retargets the pill to mode with content-aware width (workspace
// count and optional recording dot). The first call snaps without animating; a
// retarget mid-morph starts from the interpolated current shape so the pill
// never jumps. It reports whether a new morph was started.
func (g *Geometry) SetTarget(mode Mode, workspaceCount int, recording bool, now time.Time) bool {
	panel := PanelNone
	if mode == ModeExpanded {
		panel = PanelMedia
	}
	return g.SetTargetPanel(mode, panel, workspaceCount, recording, now)
}

// SetTargetPanel retargets the pill to mode and panel kind. Switching between
// panels with identical geometry still reports true so callers invalidate the
// frame. The first call snaps without animating; later calls start a morph
// from the interpolated current shape.
func (g *Geometry) SetTargetPanel(mode Mode, panel PanelKind, workspaceCount int, recording bool, now time.Time) bool {
	return g.SetTargetPanelStatus(mode, panel, workspaceCount, CompactStatus{Recording: recording}, now)
}

// SetTargetPanelStatus retargets the pill using compact recording decoration
// status. Width-affecting changes animate as a shell morph; a recording-only
// change that keeps the Clock width still reports true so the caller
// invalidates exactly once.
func (g *Geometry) SetTargetPanelStatus(mode Mode, panel PanelKind, workspaceCount int, status CompactStatus, now time.Time) bool {
	g.ensureDuration()
	status = status.normalized()
	target := targetPillForPanelStatus(mode, panel, workspaceCount, status, g.maxLogicalWidth)
	if !g.ready {
		g.Mode = mode
		g.Panel = panel
		g.compact = status
		g.from, g.to = target, target
		g.W, g.H, g.Radius = target.w, target.h, target.r
		g.started = now
		g.animating = false
		g.ready = true
		if mode == ModeWorkspace {
			g.wsSnapNext = true
		}
		return false
	}
	if g.Mode == mode && g.Panel == panel && g.to == target {
		if g.compact == status {
			return false
		}
		g.compact = status
		if mode == ModeWorkspace {
			g.wsSnapNext = true
		}
		return mode == ModeClock
	}
	oldMode := g.Mode
	current := g.sample(now)
	g.Mode = mode
	g.Panel = panel
	g.compact = status
	g.from = current
	g.to = target
	g.started = now
	g.W, g.H, g.Radius = current.w, current.h, current.r
	g.animating = current != target
	if mode == ModeWorkspace && oldMode != ModeWorkspace {
		g.wsSnapNext = true
	}
	return true
}

// SetWorkspaces updates the animated workspace dot targets at now. The first
// non-empty snapshot snaps immediately; subsequent focus or urgency changes
// smoothly morph each dot between its previous interpolated shape and its new
// target using EaseOutQuint. It reports whether a workspace morph started.
func (g *Geometry) SetWorkspaces(workspaces []Workspace, now time.Time) bool {
	return g.SetWorkspacesAnimated(workspaces, true, now)
}

// SetWorkspacesAnimated updates the workspace dot targets at now. A 180 ms
// paired morph runs only for an adjacent focus move in a settled, fully
// visible small row (total <= 11) with unchanged IDs. Mode entry, window
// membership/order changes, overflow rows, insufficient space, hidden updates
// and interrupted moves snap immediately. It reports whether a morph started.
func (g *Geometry) SetWorkspacesAnimated(workspaces []Workspace, animate bool, now time.Time) bool {
	g.ensureDuration()
	meta := workspaceWindowInfoFor(workspaces)
	count := meta.Count
	if count == 0 {
		for i := 0; i < maxCompactWorkspaces; i++ {
			g.WorkspaceDots[i] = WorkspaceDot{}
			g.wsAnims[i] = workspaceDotAnim{}
		}
		g.WorkspaceDotCount = 0
		g.WorkspaceSelected = -1
		g.WorkspaceWindow = meta
		g.wsAnimating = false
		g.wsReady = false
		g.wsSnapNext = false
		return false
	}
	window := workspaces[meta.Start : meta.Start+count]
	overflow := meta.Total > maxCompactWorkspaces
	targetFor := func(index int) WorkspaceDot {
		return workspaceDotTargetForLayout(window[index], index == meta.Selected, overflow, true)
	}

	if g.wsReady {
		g.stepWorkspacesAt(now)
	}
	prevCount := g.WorkspaceDotCount
	prevAnims := g.wsAnims
	prevMeta := g.WorkspaceWindow

	// Repeated identical snapshots never restart or rebase an in-flight morph
	// while visible, but hidden updates (!animate) and entry snaps (wsSnapNext)
	// must still settle any interrupted animation and clear wsSnapNext.
	same := false
	if g.wsReady && prevMeta == meta && prevCount == count {
		same = true
		for i := 0; i < count; i++ {
			target := targetFor(i)
			if prevAnims[i].id != window[i].ID || prevAnims[i].to != target {
				same = false
				break
			}
		}
	}
	if !animate {
		if !g.wsReady || !same || g.wsAnimating {
			g.snapWorkspacesAt(window, meta, targetFor, now)
		}
		g.wsSnapNext = false
		return false
	}
	if same {
		if g.wsSnapNext {
			g.snapWorkspacesAt(window, meta, targetFor, now)
			g.wsSnapNext = false
		}
		return false
	}

	idsSame := prevCount == count
	if idsSame {
		for i := 0; i < count; i++ {
			if prevAnims[i].id != window[i].ID {
				idsSame = false
				break
			}
		}
	}
	selectedPrev := g.WorkspaceSelected
	selectedNext := meta.Selected
	adjacent := selectedPrev >= 0 && selectedNext >= 0 && selectedPrev != selectedNext &&
		(selectedNext == selectedPrev+1 || selectedNext == selectedPrev-1)
	canAnimate := animate && g.wsReady && !g.wsAnimating && !g.wsSnapNext &&
		idsSame && !overflow && prevMeta.Total <= maxCompactWorkspaces &&
		prevMeta.Start == meta.Start && adjacent && g.workspaceFullRowFits()

	if !canAnimate {
		g.snapWorkspacesAt(window, meta, targetFor, now)
		g.wsSnapNext = false
		return false
	}

	var next [maxCompactWorkspaces]workspaceDotAnim
	anyMorph := false
	for i := 0; i < count; i++ {
		ws := window[i]
		target := targetFor(i)
		start := prevAnims[i].cur
		// Apply incoming accent / target colour immediately; only sizes morph.
		start.Color = target.Color
		if start.W != target.W || start.H != target.H {
			anyMorph = true
		}
		next[i] = workspaceDotAnim{id: ws.ID, from: start, to: target, cur: start}
	}
	if !anyMorph {
		g.snapWorkspacesAt(window, meta, targetFor, now)
		g.wsSnapNext = false
		return false
	}
	for i := 0; i < count; i++ {
		g.wsAnims[i] = next[i]
		g.WorkspaceDots[i] = next[i].cur
	}
	g.WorkspaceDotCount = count
	g.WorkspaceSelected = meta.Selected
	g.WorkspaceWindow = meta
	g.wsStarted = now
	g.wsAnimating = true
	g.wsSnapNext = false
	return true
}

func (g *Geometry) snapWorkspacesAt(window []Workspace, meta WorkspaceWindowInfo, targetFor func(int) WorkspaceDot, now time.Time) {
	for i := 0; i < meta.Count; i++ {
		target := targetFor(i)
		g.wsAnims[i] = workspaceDotAnim{id: window[i].ID, from: target, to: target, cur: target}
		g.WorkspaceDots[i] = target
	}
	g.WorkspaceDotCount = meta.Count
	g.WorkspaceSelected = meta.Selected
	g.WorkspaceWindow = meta
	g.wsStarted = now
	g.wsAnimating = false
	g.wsReady = true
}

func (g *Geometry) workspaceFullRowFits() bool {
	if !g.ready || g.Mode != ModeWorkspace {
		return true
	}
	total := g.WorkspaceWindow.Total
	if total <= 0 || total > maxCompactWorkspaces {
		return true
	}
	return g.W+0.01 >= WorkspacePillWidthFor(total, g.compact.Recording)
}

func (g *Geometry) sample(now time.Time) pillSize {
	if g.from == g.to || g.duration <= 0 {
		return g.to
	}
	elapsed := now.Sub(g.started)
	if elapsed <= 0 {
		return g.from
	}
	if elapsed >= g.duration {
		return g.to
	}
	progress := render.EaseOutQuint(float64(elapsed) / float64(g.duration))
	return pillSize{
		w: g.from.w + (g.to.w-g.from.w)*progress,
		h: g.from.h + (g.to.h-g.from.h)*progress,
		r: g.from.r + (g.to.r-g.from.r)*progress,
	}
}

func (g *Geometry) stepWorkspacesAt(now time.Time) bool {
	if !g.wsReady || g.WorkspaceDotCount == 0 {
		g.wsAnimating = false
		return false
	}
	if !g.wsAnimating {
		return false
	}
	elapsed := now.Sub(g.wsStarted)
	if elapsed <= 0 {
		for i := 0; i < g.WorkspaceDotCount; i++ {
			g.wsAnims[i].cur = g.wsAnims[i].from
			g.WorkspaceDots[i] = g.wsAnims[i].from
		}
		return true
	}
	if g.wsDuration <= 0 || elapsed >= g.wsDuration {
		for i := 0; i < g.WorkspaceDotCount; i++ {
			g.wsAnims[i].cur = g.wsAnims[i].to
			g.WorkspaceDots[i] = g.wsAnims[i].to
		}
		g.wsAnimating = false
		return false
	}
	progress := render.EaseOutQuint(float64(elapsed) / float64(g.wsDuration))
	for i := 0; i < g.WorkspaceDotCount; i++ {
		cur := lerpWorkspaceDot(g.wsAnims[i].from, g.wsAnims[i].to, progress)
		g.wsAnims[i].cur = cur
		g.WorkspaceDots[i] = cur
	}
	return true
}

// StepAt advances the pill and workspace morphs to now and reports whether any
// morph is still in flight. Once a duration elapses its values snap exactly to
// the target.
func (g *Geometry) StepAt(now time.Time) bool {
	if !g.ready {
		g.SetMode(g.Mode, now)
		return g.stepWorkspacesAt(now)
	}
	current := g.sample(now)
	g.W, g.H, g.Radius = current.w, current.h, current.r
	g.animating = current != g.to
	wsActive := g.stepWorkspacesAt(now)
	if g.wsAnimating && !g.workspaceFullRowFits() {
		for i := 0; i < g.WorkspaceDotCount; i++ {
			g.wsAnims[i].cur = g.wsAnims[i].to
			g.WorkspaceDots[i] = g.wsAnims[i].to
		}
		g.wsAnimating = false
		wsActive = false
	}
	return g.animating || wsActive
}

// Animating reports whether the last StepAt/SetMode/SetWorkspaces left any
// morph in flight.
func (g *Geometry) Animating() bool {
	return g.animating || g.wsAnimating
}

// PillRect returns the current pill rectangle in physical pixels, centered
// horizontally inside the tier surface at TopMargin. It is the single source
// for Draw, InputRegion and the blur region.
func (g *Geometry) PillRect(width, height, scale int32) wl.InputRect {
	return pillPhysicalRect(g.W, g.H, width, height, scale)
}

func pillPhysicalRect(pillW, pillH float64, width, height, scale int32) wl.InputRect {
	if scale < 1 {
		scale = 1
	}
	if pillW < 0 {
		pillW = 0
	}
	if pillH < 0 {
		pillH = 0
	}
	w := int32(math.Round(pillW * float64(scale)))
	h := int32(math.Round(pillH * float64(scale)))
	y := TopMargin * scale
	if height < 0 {
		height = 0
	}
	if width < 0 {
		width = 0
	}
	if maxH := height - y; maxH < 0 {
		h = 0
	} else if h > maxH {
		h = maxH
	}
	if w > width {
		w = width
	}
	x := (width - w) / 2
	return wl.InputRect{X: x, Y: y, Width: w, Height: h}
}

// BlurRects returns the pill's rounded blur rectangles in physical pixels,
// clipped to the tier surface. The caller turns it into an empty region when
// the surface is opaque; this method always returns the rounded shape so tests
// and translucent modes share the exact geometry.
func (g *Geometry) BlurRects(width, height, scale int32) []wl.InputRect {
	physical := g.PillRect(width, height, scale)
	if physical.Width <= 0 || physical.Height <= 0 {
		return []wl.InputRect{}
	}
	if scale < 1 {
		scale = 1
	}
	logical, ok := wl.InwardLogicalRect(physical.X, physical.Y, physical.Width, physical.Height, scale)
	if !ok {
		return []wl.InputRect{}
	}
	radius := int32(math.Round(g.Radius))
	rects := wl.RoundedBlurRects(logical.X, logical.Y, logical.Width, logical.Height,
		radius, radius, radius, radius)
	wl.ScaleInputRectsInPlace(rects, scale)
	return wl.ClipInputRects(rects, 0, 0, width, height)
}
