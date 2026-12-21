package island

import (
	"math"
	"time"
	"unicode"

	"github.com/vyrx-dev/obar/internal/wl"
)

func (i *Island) wallpaperEffectivelyVisibleLocked() bool {
	return i.state != nil && i.state.Mode == ModeExpanded && i.state.Panel() == PanelWallpaper && i.wallpaper != nil
}

func (i *Island) wallpaperPanelSettledLocked() bool {
	if i.state == nil || i.geom == nil || i.geom.Mode != ModeExpanded || i.geom.Panel != PanelWallpaper {
		return false
	}
	maxWidth := float64(i.outputLogicalWidth)
	target := targetPillForPanel(ModeExpanded, PanelWallpaper, len(i.state.Workspaces), i.state.Recording, maxWidth)
	const epsilon = 0.01
	return math.Abs(i.geom.W-target.w) < epsilon &&
		math.Abs(i.geom.H-target.h) < epsilon &&
		math.Abs(i.geom.Radius-target.r) < epsilon
}

// wallpaperInteractiveLocked allows keyboard and wheel navigation during a
// carousel snap once the shell itself has settled.
func (i *Island) wallpaperInteractiveLocked() bool {
	return i.wallpaperEffectivelyVisibleLocked() && i.wallpaperPanelSettledLocked()
}

func (i *Island) syncWallpaperPanelLocked() {
	panel := PanelNone
	if i.state != nil {
		panel = i.state.Panel()
	}
	if panel != PanelWallpaper {
		if i.wallpaper != nil {
			i.discardWallpaperLocked()
		}
		return
	}
	if i.wallpaper == nil {
		i.openWallpaperLocked()
	}
	if i.wallpaper != nil && i.state.Mode != ModeExpanded {
		// Drawn under an OSD: stop motion at the selected index and keep the
		// underlying state ready to reveal immediately when the OSD expires.
		i.wallpaper.stopAnimation()
	}
}

func (i *Island) openWallpaperLocked() {
	i.wallpaperSession++
	i.wallpaper = newWallpaperState(i.wallpaperSession)
	i.wallpaper.scanning = true
	i.hover = HitNone
}

func (i *Island) discardWallpaperLocked() {
	i.wallpaper = nil
	i.wallpaperSession++
	i.hits.WallpaperMode = false
	i.hits.HasWallpaperSearch = false
	i.hits.WallpaperSession = 0
	i.hits.WallpaperRevision = 0
	i.hits.WallpaperToggle = wl.InputRect{}
	i.hits.WallpaperField = wl.InputRect{}
	i.hits.WallpaperClear = wl.InputRect{}
	i.hits.WallpaperCards = [5]wl.InputRect{}
	i.hits.WallpaperPaths = [5]string{}
}

func (i *Island) reconcileWallpaperPauseLocked(now time.Time) {
	if i.state == nil || i.state.Panel() != PanelWallpaper || i.wallpaper == nil {
		return
	}
	paused := (i.wallpaper.searching && i.keyboardAvailableLocked()) || i.wallpaper.applying
	i.state.SetPanelIdlePaused(paused, now)
}

func (i *Island) wallpaperScaleLocked() int32 {
	scale := i.paintScale
	if scale < 1 {
		scale = 1
	}
	return scale
}

func (i *Island) wallpaperDemandLocked() WallpaperDemand {
	scale := i.wallpaperScaleLocked()
	demand := WallpaperDemand{
		Session: i.wallpaperSession,
		Scale:   scale,
	}
	if i.wallpaper == nil || i.state == nil || i.state.Panel() != PanelWallpaper {
		return demand
	}
	demand.Session = i.wallpaper.session
	demand.Revision = i.wallpaper.revision
	demand.Open = true
	demand.Visible = i.wallpaperEffectivelyVisibleLocked()
	keys, count := i.wallpaper.demandKeys(scale)
	demand.Keys = keys
	demand.Count = count
	for index := 0; index < count && index < len(demand.Present); index++ {
		key := keys[index]
		if key.Path == "" {
			continue
		}
		if i.wallpaper.previews[key] != nil {
			demand.Present[index] = true
			continue
		}
		if _, failed := i.wallpaper.failed[key]; failed {
			demand.Present[index] = true
		}
	}
	return demand
}

func (i *Island) notifyWallpaperDemandLocked() {
	demand := i.wallpaperDemandLocked()
	if i.wallpaperDemandSet && i.wallpaperDemand == demand {
		return
	}
	i.wallpaperDemand = demand
	i.wallpaperDemandSet = true
	if i.wallpaperViewChanges != nil {
		select {
		case i.wallpaperViewChanges <- struct{}{}:
		default:
		}
	}
}

// WallpaperViewChanges is a coalesced wake channel signaled when the desired
// preview window, session or effective visibility changes.
func (i *Island) WallpaperViewChanges() <-chan struct{} {
	if i == nil {
		return nil
	}
	return i.wallpaperViewChanges
}

// WallpaperDemand returns the latest preview request snapshot.
func (i *Island) WallpaperDemand() WallpaperDemand {
	if i == nil {
		return WallpaperDemand{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.wallpaperDemandLocked()
}

// SetWallpaperFiles accepts one completed scan result for session.
func (i *Island) SetWallpaperFiles(session uint64, files []WallpaperItem, activePath string, err error) bool {
	if i == nil {
		return false
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed || i.state == nil || i.wallpaper == nil || i.wallpaper.session != session ||
		i.state.Panel() != PanelWallpaper {
		i.mu.Unlock()
		return false
	}
	wp := i.wallpaper
	force := i.wallpaperEffectivelyVisibleLocked()
	wp.scanning = false
	if err != nil {
		wp.errorText = sanitizeErrorMessage(err)
		if len(files) > 0 {
			wp.setItems(files, activePath)
		}
	} else {
		wp.errorText = ""
		wp.setItems(files, activePath)
	}
	i.notifyWallpaperDemandLocked()
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// SetWallpaperActive synchronizes the remembered or newly applied active path.
// When it exists in the current filtered list it becomes the centred item;
// when filtered out the current selection is preserved.
func (i *Island) SetWallpaperActive(session uint64, path string) bool {
	if i == nil {
		return false
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed || i.state == nil || i.wallpaper == nil || i.wallpaper.session != session ||
		i.state.Panel() != PanelWallpaper {
		i.mu.Unlock()
		return false
	}
	wp := i.wallpaper
	changed := wp.activePath != path
	wp.activePath = path
	if found := wp.matchIndexForPath(path); found >= 0 && found != wp.index {
		wp.selectIndex(found, 0, now, false)
		changed = true
	}
	if changed {
		force := i.wallpaperEffectivelyVisibleLocked()
		i.notifyWallpaperDemandLocked()
		action := i.finishUpdateLocked(now, force)
		i.mu.Unlock()
		i.applyAction(action)
		return true
	}
	i.mu.Unlock()
	return false
}

// SetWallpaperApplyResult reconciles one matching interactive apply result
// without changing panel ownership.
func (i *Island) SetWallpaperApplyResult(session, applyID uint64, path, errText string, now time.Time) bool {
	return i.finishWallpaperApply(session, applyID, path, errText, false, now)
}

// CompleteWallpaperApply atomically validates the matching session and apply
// ID, clears applying state and, on success, closes the matching wallpaper
// panel under one lock acquisition before performing the Wayland action.
func (i *Island) CompleteWallpaperApply(session, applyID uint64, path, errText string, now time.Time) bool {
	return i.finishWallpaperApply(session, applyID, path, errText, true, now)
}

func (i *Island) finishWallpaperApply(session, applyID uint64, path, errText string, closeOnSuccess bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil || i.wallpaper == nil || i.wallpaper.session != session ||
		i.wallpaper.applyID != applyID {
		i.mu.Unlock()
		return false
	}
	wp := i.wallpaper
	wp.applying = false
	if errText != "" {
		wp.errorText = errText
	} else {
		wp.errorText = ""
		if path != "" {
			wp.activePath = path
		}
	}
	force := i.wallpaperEffectivelyVisibleLocked()
	if closeOnSuccess && errText == "" && i.state.Panel() == PanelWallpaper {
		i.state.SetPanel(PanelNone, now)
		force = true
	}
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// SetWallpaperPreview accepts one decoded preview or genuine failure for the
// current session and preview revision.
func (i *Island) SetWallpaperPreview(session, revision uint64, key WallpaperKey, preview *WallpaperPreview, failed bool) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil || i.wallpaper == nil || i.wallpaper.session != session ||
		i.wallpaper.revision != revision || i.state.Panel() != PanelWallpaper {
		i.mu.Unlock()
		return false
	}
	wp := i.wallpaper
	if !wp.keyRequestedForScale(key, i.wallpaperScaleLocked()) {
		i.mu.Unlock()
		return false
	}
	changed := false
	if failed {
		if _, existed := wp.failed[key]; !existed {
			wp.failed[key] = struct{}{}
			delete(wp.previews, key)
			changed = true
		}
	} else if preview != nil && (preview.Large != nil || preview.Small != nil) {
		if wp.previews[key] != preview {
			wp.previews[key] = preview
			delete(wp.failed, key)
			changed = true
		}
	}
	if !changed {
		i.mu.Unlock()
		return true
	}
	force := i.wallpaperEffectivelyVisibleLocked()
	i.notifyWallpaperDemandLocked()
	action := i.finishUpdateLocked(i.currentTime(), force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// keyRequestedForScale validates that key matches one item currently inside the
// requested steady window and the current physical scale.
func (s *wallpaperState) keyRequestedForScale(key WallpaperKey, scale int32) bool {
	if s == nil || scale < 1 || key.Scale != scale {
		return false
	}
	matchesSlot := func(slot int) bool {
		item, _, ok := s.slotItem(slot)
		return ok && wallPaperKeyFor(item, scale) == key
	}
	for _, slot := range wallpaperRequestOffsets {
		if matchesSlot(slot) {
			return true
		}
	}
	if s.animation.active {
		for _, slot := range wallpaperTransitionOffsets {
			if s.transitionSlotNeeded(slot) && matchesSlot(slot) {
				return true
			}
		}
	}
	return false
}

func (i *Island) enterWallpaperSearchLocked(now time.Time) bool {
	if i.wallpaper == nil || i.wallpaper.searching || !i.keyboardAvailableLocked() {
		return false
	}
	i.wallpaper.searching = true
	i.reconcileWallpaperPauseLocked(now)
	return true
}

func (i *Island) setWallpaperQueryLocked(query string, now time.Time) bool {
	if i.wallpaper == nil {
		return false
	}
	if !i.wallpaper.setQuery(query) {
		return false
	}
	i.reconcileWallpaperPauseLocked(now)
	i.notifyWallpaperDemandLocked()
	return true
}

func (i *Island) beginWallpaperApplyLocked(now time.Time, session, revision, applyID uint64, path string) bool {
	if i.wallpaper == nil || i.wallpaper.applying || path == "" {
		return false
	}
	i.wallpaper.applying = true
	i.wallpaper.applyID++
	i.wallpaper.errorText = ""
	i.reconcileWallpaperPauseLocked(now)
	return true
}

// onKey routes keyboard navigation and search editing while the wallpaper
// picker is effectively visible.
func (i *Island) onKey(event wl.KeyEvent) {
	if i == nil {
		return
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed || i.state == nil || !i.wallpaperEffectivelyVisibleLocked() ||
		i.state.Mode != ModeExpanded || i.wallpaper == nil ||
		!i.keyboardAvailableLocked() {
		i.mu.Unlock()
		return
	}
	wp := i.wallpaper
	action := islandAction{}
	var applyCallback func()
	var applySession, applyRevision, applyID uint64
	var applyPath string

	if event.Ctrl || event.Alt || event.Logo {
		if event.Ctrl && !event.Alt && !event.Logo &&
			(event.Rune == 'u' || event.Rune == 'U' || event.Key == 22) {
			if wp.query != "" || !wp.searching {
				if wp.searching || wp.query != "" {
					i.setWallpaperQueryLocked("", now)
					wp.searching = true
					i.reconcileWallpaperPauseLocked(now)
					action = i.finishUpdateLocked(now, true)
				}
			}
		}
		i.mu.Unlock()
		i.applyAction(action)
		return
	}

	switch event.Key {
	case wl.KeyLeft:
		if wp.moveBy(-1, now, true) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyRight:
		if wp.moveBy(1, now, true) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyPageUp:
		if wp.moveBy(-3, now, false) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyPageDown:
		if wp.moveBy(3, now, false) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyHome:
		if wp.jumpTo(0, now) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyEnd:
		if len(wp.matches) > 0 && wp.jumpTo(len(wp.matches)-1, now) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyEscape:
		if wp.query != "" || wp.searching {
			wp.searching = false
			wp.setQuery("")
			i.reconcileWallpaperPauseLocked(now)
			i.notifyWallpaperDemandLocked()
			action = i.finishUpdateLocked(now, true)
		} else {
			i.state.SetPanel(PanelNone, now)
			action = i.finishUpdateLocked(now, true)
		}
	case wl.KeyBackspace:
		if wp.searching || wp.query != "" {
			if query, changed := backspaceWallpaperQuery(wp.query); changed {
				wp.searching = true
				i.setWallpaperQueryLocked(query, now)
				action = i.finishUpdateLocked(now, true)
			}
		}
	case wl.KeyEnter, wl.KeyKpEnter:
		if path := wp.selectedPath(); path != "" {
			session := wp.session
			revision := wp.revision
			nextApplyID := wp.applyID + 1
			if cb := i.callbacks.OnWallpaperApply; cb != nil {
				if i.beginWallpaperApplyLocked(now, session, revision, nextApplyID, path) {
					applySession, applyRevision, applyID, applyPath = session, revision, nextApplyID, path
					applyCallback = func() { cb(applySession, applyRevision, applyID, applyPath) }
					action = i.finishUpdateLocked(now, false)
				}
			}
		}
	default:
		if event.Rune == 0 {
			break
		}
		if event.Rune == '/' && !wp.searching {
			if i.enterWallpaperSearchLocked(now) {
				action = i.finishUpdateLocked(now, true)
			}
			break
		}
		if !unicode.IsPrint(event.Rune) || unicode.IsControl(event.Rune) {
			break
		}
		if query, ok := appendWallpaperQueryRune(wp.query, event.Rune); ok {
			if !wp.searching {
				wp.searching = true
			}
			i.setWallpaperQueryLocked(query, now)
			action = i.finishUpdateLocked(now, true)
		} else if !wp.searching {
			if i.enterWallpaperSearchLocked(now) {
				action = i.finishUpdateLocked(now, true)
			}
		}
	}
	i.mu.Unlock()
	i.applyAction(action)
	if applyCallback != nil {
		applyCallback()
	}
}

// wallpaperPressLocked handles one pointer press on a current wallpaper hit.
// It reports handled so the caller can skip generic panel click logic.
func (i *Island) wallpaperPressLocked(target HitTarget, x, y int32, now time.Time) (handled bool, action islandAction, apply func()) {
	if i.state == nil || i.state.Panel() != PanelWallpaper || i.wallpaper == nil {
		return false, islandAction{}, nil
	}
	if i.state.Mode != ModeExpanded {
		// OSD coverage consumes presses without mutating the carousel.
		return true, islandAction{}, nil
	}
	if !i.hits.WallpaperMode || !i.hits.HasWallpaperSearch ||
		i.hits.WallpaperSession != i.wallpaper.session ||
		i.hits.WallpaperRevision != i.wallpaper.revision {
		if target == HitPill {
			i.state.TouchPanel(now)
			return true, i.finishUpdateLocked(now, false), nil
		}
		return target != HitPill && target != HitNone, islandAction{}, nil
	}
	wp := i.wallpaper
	switch target {
	case HitWallpaperToggle:
		if !i.keyboardAvailableLocked() {
			return true, islandAction{}, nil
		}
		wp.searching = !wp.searching
		i.reconcileWallpaperPauseLocked(now)
		return true, i.finishUpdateLocked(now, true), nil
	case HitWallpaperField:
		if !i.keyboardAvailableLocked() {
			return true, islandAction{}, nil
		}
		if !wp.searching {
			wp.searching = true
			i.reconcileWallpaperPauseLocked(now)
			return true, i.finishUpdateLocked(now, true), nil
		}
		return true, islandAction{}, nil
	case HitWallpaperClear:
		if !i.keyboardAvailableLocked() {
			return true, islandAction{}, nil
		}
		if wp.query != "" || !wp.searching {
			i.setWallpaperQueryLocked("", now)
			wp.searching = true
			i.reconcileWallpaperPauseLocked(now)
			return true, i.finishUpdateLocked(now, true), nil
		}
		return true, islandAction{}, nil
	case HitWallpaperCard:
		// Card presses are suppressed during a carousel snap.
		if wp.animation.active {
			return true, islandAction{}, nil
		}
		index := i.hits.WallpaperCardAt(x, y)
		if index < 0 || index >= len(i.hits.WallpaperCards) {
			return true, islandAction{}, nil
		}
		path := i.hits.WallpaperPaths[index]
		targetIndex := wp.slotMatchForPath(path)
		if targetIndex < 0 {
			return true, islandAction{}, nil
		}
		if index == 2 {
			if targetIndex != wp.index || path != wp.selectedPath() {
				return true, islandAction{}, nil
			}
			if cb := i.callbacks.OnWallpaperApply; cb != nil && path != "" {
				applyID := wp.applyID + 1
				if i.beginWallpaperApplyLocked(now, wp.session, wp.revision, applyID, path) {
					session, revision := wp.session, wp.revision
					apply = func() { cb(session, revision, applyID, path) }
					return true, i.finishUpdateLocked(now, false), apply
				}
			}
			return true, islandAction{}, nil
		}
		step := float64(index - 2)
		if wp.selectIndex(targetIndex, step, now, math.Abs(step) <= 2) {
			i.state.TouchPanel(now)
			i.notifyWallpaperDemandLocked()
			return true, i.finishUpdateLocked(now, true), nil
		}
		return true, islandAction{}, nil
	case HitPill:
		i.state.TouchPanel(now)
		return true, i.finishUpdateLocked(now, false), nil
	}
	return false, islandAction{}, nil
}

func (i *Island) wallpaperHoverLocked(x, y int32, inside bool) (changed bool) {
	if i.state == nil || i.state.Panel() != PanelWallpaper || i.wallpaper == nil {
		return false
	}
	wp := i.wallpaper
	newSlot := 0
	newHas := false
	if inside && i.state.Mode == ModeExpanded && i.hits.WallpaperMode && i.hits.HasWallpaperSearch &&
		i.hits.WallpaperSession == wp.session && i.hits.WallpaperRevision == wp.revision {
		if index := i.hits.WallpaperCardAt(x, y); index >= 0 && index < len(i.hits.WallpaperPaths) {
			path := i.hits.WallpaperPaths[index]
			if path != "" && wp.slotMatchForPath(path) >= 0 {
				newSlot = index - 2
				newHas = true
			}
		}
	}
	if wp.hasHover == newHas && (!newHas || wp.hoverSlot == newSlot) {
		return false
	}
	wp.hasHover = newHas
	wp.hoverSlot = newSlot
	return true
}

// onHorizontalScroll is the island's opt-in horizontal wheel handler. Only an
// effectively visible, settled wallpaper panel consumes it.
func (i *Island) onHorizontalScroll(x, y int32, notches int) {
	if i == nil || notches == 0 {
		return
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed || i.state == nil || !i.wallpaperInteractiveLocked() || i.state.Mode != ModeExpanded || i.wallpaper == nil {
		i.mu.Unlock()
		return
	}
	wp := i.wallpaper
	if !wp.moveBy(notches, now, true) {
		i.mu.Unlock()
		return
	}
	i.state.TouchPanel(now)
	i.notifyWallpaperDemandLocked()
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
}

// scrollWallpaperLocked routes vertical wheel notches inside the pill to the
// carousel while it is effectively visible and the shell is settled.
func (i *Island) scrollWallpaperLocked(notches int, now time.Time) islandAction {
	if i.wallpaper == nil || notches == 0 || !i.wallpaperInteractiveLocked() {
		return islandAction{}
	}
	wp := i.wallpaper
	if !wp.moveBy(notches, now, true) {
		return islandAction{}
	}
	i.state.TouchPanel(now)
	i.notifyWallpaperDemandLocked()
	return i.finishUpdateLocked(now, true)
}
