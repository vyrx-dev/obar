package island

import (
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// timerAction identifies one expanded Timer card control.
type timerAction uint8

const (
	timerActionNone timerAction = iota
	timerActionPreset5
	timerActionPreset15
	timerActionPreset25
	timerActionPause
	timerActionResume
	timerActionCancel
)

func (a timerAction) presetDuration() time.Duration {
	switch a {
	case timerActionPreset5:
		return 5 * time.Minute
	case timerActionPreset15:
		return 15 * time.Minute
	case timerActionPreset25:
		return 25 * time.Minute
	default:
		return 0
	}
}

func (a timerAction) hitTarget() HitTarget {
	switch a {
	case timerActionPreset5:
		return HitTimerPreset5
	case timerActionPreset15:
		return HitTimerPreset15
	case timerActionPreset25:
		return HitTimerPreset25
	case timerActionPause, timerActionResume:
		return HitTimerPauseResume
	case timerActionCancel:
		return HitTimerCancel
	default:
		return HitNone
	}
}

func (a timerAction) label() string {
	switch a {
	case timerActionPreset5:
		return "5m"
	case timerActionPreset15:
		return "15m"
	case timerActionPreset25:
		return "25m"
	case timerActionPause:
		return "Pause"
	case timerActionResume:
		return "Resume"
	case timerActionCancel:
		return "Cancel"
	default:
		return ""
	}
}

func timerActionAvailable(action timerAction, phase TimerPhase, done bool) bool {
	switch action {
	case timerActionPreset5, timerActionPreset15, timerActionPreset25:
		return phase == TimerIdle
	case timerActionPause:
		return phase == TimerRunning
	case timerActionResume:
		return phase == TimerPaused
	case timerActionCancel:
		return phase == TimerRunning || phase == TimerPaused
	default:
		return false
	}
}

func timerActionFromTarget(target HitTarget) timerAction {
	switch target {
	case HitTimerPreset5:
		return timerActionPreset5
	case HitTimerPreset15:
		return timerActionPreset15
	case HitTimerPreset25:
		return timerActionPreset25
	case HitTimerPauseResume:
		return timerActionPause
	case HitTimerCancel:
		return timerActionCancel
	default:
		return timerActionNone
	}
}

// timerCardLayout is the pure pill-local logical layout for the 252x108 timer
// control card. Buttons are laid out at y=56 with 34 px height, 16 px side
// margins and an 8 px gap.
type timerCardLayout struct {
	actions [3]timerAction
	buttons [3]floatRect
	count   int
}

func layoutTimerCard(info TimerInfo, done bool) timerCardLayout {
	var layout timerCardLayout
	margin := float64(theme.IslandTimerButtonMarginX)
	gap := float64(theme.IslandTimerButtonGap)
	y := float64(theme.IslandTimerButtonY)
	h := float64(theme.IslandTimerButtonHeight)
	actions := [3]timerAction{timerActionPreset5, timerActionPreset15, timerActionPreset25}
	width := float64(theme.IslandTimerButtonPresetWidth)
	count := 3
	switch info.Phase {
	case TimerRunning:
		actions = [3]timerAction{timerActionPause, timerActionCancel, timerActionNone}
		width = float64(theme.IslandTimerButtonActionWidth)
		count = 2
	case TimerPaused:
		actions = [3]timerAction{timerActionResume, timerActionCancel, timerActionNone}
		width = float64(theme.IslandTimerButtonActionWidth)
		count = 2
	}
	layout.count = count
	for index := 0; index < count; index++ {
		layout.actions[index] = actions[index]
		layout.buttons[index] = floatRect{
			x: margin + float64(index)*(width+gap),
			y: y,
			w: width,
			h: h,
		}
	}
	_ = done
	return layout
}

func timerPanelTargetOrigin(surfaceLogical float64) (originX, originY float64) {
	return (surfaceLogical - TimerCardWidth) / 2, float64(TopMargin)
}

func extractTimerHitRect(hits HitRects, action timerAction) (wl.InputRect, bool) {
	if !hits.TimerPanel {
		return wl.InputRect{}, false
	}
	switch action {
	case timerActionPreset5:
		return hits.TimerPreset5, hits.TimerPreset5.Width > 0 && hits.TimerPreset5.Height > 0
	case timerActionPreset15:
		return hits.TimerPreset15, hits.TimerPreset15.Width > 0 && hits.TimerPreset15.Height > 0
	case timerActionPreset25:
		return hits.TimerPreset25, hits.TimerPreset25.Width > 0 && hits.TimerPreset25.Height > 0
	case timerActionPause:
		if hits.TimerPrimaryResume {
			return wl.InputRect{}, false
		}
		return hits.TimerPrimary, hits.TimerPrimary.Width > 0 && hits.TimerPrimary.Height > 0
	case timerActionResume:
		if !hits.TimerPrimaryResume {
			return wl.InputRect{}, false
		}
		return hits.TimerPrimary, hits.TimerPrimary.Width > 0 && hits.TimerPrimary.Height > 0
	case timerActionCancel:
		return hits.TimerCancel, hits.TimerCancel.Width > 0 && hits.TimerCancel.Height > 0
	default:
		return wl.InputRect{}, false
	}
}

func computeTimerHits(hits *HitRects, frame Frame, m pillMetrics, width, height, scale int32) {
	if hits == nil || !expandedMediaGeometrySettled(frame) {
		return
	}
	surfaceLogical := float64(width) / float64(maxInt32(scale, 1))
	originX, originY := timerPanelTargetOrigin(surfaceLogical)
	layout := layoutTimerCard(frame.Timer, frame.TimerDone)
	interior, ok := wallpaperInteriorClip(frame, m, width, height, scale)
	if !ok {
		return
	}
	interiorLogical, ok := wl.InwardLogicalRect(interior.X, interior.Y, interior.Width, interior.Height, scale)
	if !ok {
		return
	}
	hits.TimerPanel = true
	hits.TimerGeneration = frame.Timer.Generation
	hits.TimerPhase = frame.Timer.Phase
	hits.TimerDone = frame.TimerDone
	for index := 0; index < layout.count; index++ {
		action := layout.actions[index]
		rect := wallpaperLogicalRect(layout.buttons[index], originX, originY)
		if clipped, ok := intersectInputRect(rect, interiorLogical); ok {
			rect = clipped
		} else {
			rect = wl.InputRect{}
		}
		switch action {
		case timerActionPreset5:
			hits.TimerPreset5 = rect
		case timerActionPreset15:
			hits.TimerPreset15 = rect
		case timerActionPreset25:
			hits.TimerPreset25 = rect
		case timerActionPause, timerActionResume:
			hits.TimerPrimary = rect
			hits.TimerPrimaryResume = action == timerActionResume
		case timerActionCancel:
			hits.TimerCancel = rect
		}
	}
}

// timerActionArm is one pending expanded Timer button press awaiting a matched
// left release inside the unchanged, settled control.
type timerActionArm struct {
	active     bool
	pressID    uint64
	action     timerAction
	phase      TimerPhase
	done       bool
	generation uint64
	hit        wl.InputRect
	geomEpoch  uint64
	surfaceW   int32
	surfaceH   int32
	scale      int32
	session    uint64
}

func (i *Island) timerPanelSettledLocked() bool {
	if i.state == nil || i.geom == nil || i.geom.Mode != ModeExpanded || i.geom.Panel != PanelTimer {
		return false
	}
	maxWidth := float64(i.outputLogicalWidth)
	target := targetPillForPanel(ModeExpanded, PanelTimer, len(i.state.Workspaces), i.state.Recording, maxWidth)
	const epsilon = 0.01
	return math.Abs(i.geom.W-target.w) < epsilon &&
		math.Abs(i.geom.H-target.h) < epsilon &&
		math.Abs(i.geom.Radius-target.r) < epsilon
}

func (i *Island) cancelTimerArmLocked() {
	i.timerArm = timerActionArm{}
}

func (i *Island) timerPanelExpiredAtLocked(now time.Time) bool {
	return i.state != nil && i.state.Panel() == PanelTimer &&
		!i.state.panelPaused && !now.Before(i.state.panelUntil)
}

func (i *Island) timerPanelHitsActiveLocked() bool {
	return i.state != nil && !i.closed && i.state.Mode == ModeExpanded &&
		i.state.Panel() == PanelTimer && i.hits.Mode == ModeExpanded &&
		i.hits.Panel == PanelTimer && i.hits.TimerPanel &&
		i.hits.TimerGeneration == i.state.Timer.Generation &&
		i.hits.TimerPhase == i.state.Timer.Phase &&
		i.hits.TimerDone == i.state.timerDone &&
		i.timerPanelSettledLocked()
}

func (i *Island) timerHitRectLocked(action timerAction) (wl.InputRect, bool) {
	if !i.timerPanelHitsActiveLocked() || i.state == nil {
		return wl.InputRect{}, false
	}
	if !timerActionAvailable(action, i.state.Timer.Phase, i.state.timerDone) {
		return wl.InputRect{}, false
	}
	return extractTimerHitRect(i.hits, action)
}

func (i *Island) timerActionForTargetLocked(target HitTarget) timerAction {
	action := timerActionFromTarget(target)
	if action == timerActionPause && i.state != nil && i.state.Timer.Phase == TimerPaused {
		return timerActionResume
	}
	return action
}

func (i *Island) beginTimerActionLocked(target HitTarget, x, y int32, pressID uint64, now time.Time) bool {
	if i.timerPanelExpiredAtLocked(now) {
		return false
	}
	action := i.timerActionForTargetLocked(target)
	if action == timerActionNone || i.state == nil {
		return false
	}
	rect, ok := i.timerHitRectLocked(action)
	if !ok || !containsPoint(rect, x, y) || i.geom.Animating() ||
		i.paintedWidth <= 0 || i.paintedHeight <= 0 {
		return false
	}
	i.timerArm = timerActionArm{
		active:     true,
		pressID:    pressID,
		action:     action,
		phase:      i.state.Timer.Phase,
		done:       i.state.timerDone,
		generation: i.state.Timer.Generation,
		hit:        rect,
		geomEpoch:  i.geomEpoch,
		surfaceW:   i.paintedWidth,
		surfaceH:   i.paintedHeight,
		scale:      i.paintScale,
		session:    i.timerSession,
	}
	i.state.TouchPanel(now)
	return true
}

func (i *Island) timerArmValidLocked(arm timerActionArm, x, y int32, now time.Time) bool {
	if arm.action == timerActionNone || i.state == nil || i.closed || i.timerPanelExpiredAtLocked(now) {
		return false
	}
	if i.state.Mode != ModeExpanded || i.state.Panel() != PanelTimer ||
		i.state.Timer.Phase != arm.phase || i.state.timerDone != arm.done ||
		i.state.Timer.Generation != arm.generation ||
		i.timerSession != arm.session || i.geomEpoch != arm.geomEpoch ||
		i.paintedWidth != arm.surfaceW || i.paintedHeight != arm.surfaceH ||
		i.paintScale != arm.scale || i.geom.Animating() || !i.timerPanelSettledLocked() {
		return false
	}
	rect, ok := i.timerHitRectLocked(arm.action)
	if !ok || rect != arm.hit || !containsPoint(rect, x, y) {
		return false
	}
	return true
}

// handleTimerPressLocked consumes every left press while the Timer card is the
// active panel. Button presses arm release-committed actions; stale/unsettled
// button presses are ignored without mutating state; background presses
// refresh the 8 s idle deadline (and acknowledge a painted Done cue) without
// collapsing the card.
func (i *Island) handleTimerPressLocked(target HitTarget, x, y int32, pressID uint64, now time.Time) islandAction {
	if i.state == nil || i.closed {
		return islandAction{}
	}
	if i.timerPanelExpiredAtLocked(now) {
		expired := i.syncExpiredTimerPanelLocked(now)
		return i.finishUpdateLocked(now, expired)
	}
	if i.state.Mode != ModeExpanded {
		// OSD coverage consumes the press without mutating timer state.
		return islandAction{}
	}
	switch target {
	case HitTimerPreset5, HitTimerPreset15, HitTimerPreset25, HitTimerPauseResume, HitTimerCancel:
		if i.beginTimerActionLocked(target, x, y, pressID, now) {
			return i.finishUpdateLocked(now, false)
		}
		return islandAction{}
	}
	force := false
	if i.state.TimerDone() && i.timerPanelHitsActiveLocked() && i.hits.TimerDone {
		if i.state.ClearTimerDone(now) {
			force = true
		}
	}
	i.state.TouchPanel(now)
	return i.finishUpdateLocked(now, force)
}
