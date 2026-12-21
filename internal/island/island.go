package island

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Tier is the bounded logical surface tier currently allocated.
type Tier uint8

const (
	TierCompact Tier = iota
	TierExpanded
)

// Callbacks are the side-effecting actions the pointer routes out to the
// daemon. They run outside Island's locks; callers should keep them
// non-blocking (for example by posting to the main loop).
type Callbacks struct {
	OnStopRecording  func()
	OnMediaPrev      func()
	OnMediaPlayPause func()
	OnMediaNext      func()
	OnWorkspaceStep  func(notches int)
	OnVolumeStep     func(notches int)
}

type islandAction struct {
	invalidate bool
	resize     bool
	width      int32
	height     int32
}

// Island owns the opill layer surface, its deterministic state and geometry,
// and the single one-shot hold timer driven strictly from NextExpiry.
type Island struct {
	client  *wl.Client
	surface *wl.LayerSurface
	pointer *wl.PointerRouter
	faces   *render.FaceSet

	callbacks Callbacks

	mu     sync.Mutex
	state  *State
	geom   *Geometry
	tier   Tier
	hover  HitTarget
	hits   HitRects
	closed bool

	timer         *time.Timer
	timerDeadline time.Time
	expiries      chan struct{}

	measure     atomic.Bool
	drawFrames  atomic.Uint64
	drawTotalNs atomic.Uint64
	drawMaxNs   atomic.Uint64
}

// New creates the top-anchored opill layer surface, registers Draw, InputRegion,
// BlurRegion and OnFrame, and realizes its initial frame. The surface starts in
// the compact tier (320x44) with a resting Clock pill.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, faces *render.FaceSet, callbacks Callbacks, onFirstFrame func()) (*Island, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	now := time.Now()
	state := NewState()
	state.Tick(now)
	geom := NewGeometry()
	geom.SetMode(ModeClock, now)
	instance := &Island{
		client:    client,
		faces:     faces,
		callbacks: callbacks,
		state:     state,
		geom:      geom,
		tier:      TierCompact,
		expiries:  make(chan struct{}, 1),
	}
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "opill",
		Anchor:        wl.AnchorTop,
		Width:         CompactWidth,
		Height:        CompactHeight,
		ExclusiveZone: 0,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         scale,
		SingleBuffer:  false,
	})
	if err != nil {
		return nil, err
	}
	instance.surface = surface
	surface.Draw = instance.draw
	surface.BlurRegion = instance.blurRegion
	surface.InputRegion = instance.inputRegion
	surface.OnFrame = instance.onFrame
	surface.OnFirstFrame = onFirstFrame
	if err := surface.Realize(); err != nil {
		surface.Destroy()
		return nil, err
	}
	return instance, nil
}

// AttachPointer registers press, scroll and hover handlers on the surface.
func (i *Island) AttachPointer(router *wl.PointerRouter) {
	if i == nil || router == nil || i.surface == nil {
		return
	}
	i.pointer = router
	surface := i.surface.Surface()
	router.OnPointer(surface, wl.PointerHandlers{Press: i.onPress})
	router.OnScroll(surface, i.onScroll)
	router.OnHover(surface, i.onHover)
}

// Expiries fires when the single hold timer reaches its NextExpiry deadline.
// The main loop calls Tick(time.Now()) in response.
func (i *Island) Expiries() <-chan struct{} { return i.expiries }

// Close stops the hold timer, removes pointer handlers and destroys the
// surface.
func (i *Island) Close() {
	if i == nil {
		return
	}
	i.mu.Lock()
	i.closed = true
	if i.timer != nil {
		i.timer.Stop()
		i.timer = nil
	}
	i.timerDeadline = time.Time{}
	surface := i.surface
	pointer := i.pointer
	i.mu.Unlock()
	if pointer != nil && surface != nil {
		pointer.Forget(surface.Surface())
	}
	if surface != nil {
		surface.Destroy()
	}
}

func (i *Island) onHoldTimer() {
	select {
	case i.expiries <- struct{}{}:
	default:
	}
}

func (i *Island) scheduleTimerLocked(now time.Time) {
	next, ok := i.state.NextExpiry()
	if !ok {
		if i.timer != nil {
			i.timer.Stop()
			i.timer = nil
		}
		i.timerDeadline = time.Time{}
		return
	}
	if i.timer != nil && i.timerDeadline.Equal(next) {
		return
	}
	delay := next.Sub(now)
	if delay < 0 {
		delay = 0
	}
	if i.timer == nil {
		i.timer = time.AfterFunc(delay, i.onHoldTimer)
	} else {
		i.timer.Stop()
		i.timer.Reset(delay)
	}
	i.timerDeadline = next
}

func (i *Island) resolveTierLocked(animating bool) (bool, int32, int32) {
	expandedNeeded := i.state.Expanded() || i.state.Mode == ModeExpanded
	if expandedNeeded {
		if i.tier != TierExpanded {
			i.tier = TierExpanded
			return true, ExpandedWidth, ExpandedHeight
		}
		return false, 0, 0
	}
	if i.tier == TierExpanded && !animating && !i.geom.Animating() && i.geom.Mode != ModeExpanded {
		i.tier = TierCompact
		return true, CompactWidth, CompactHeight
	}
	return false, 0, 0
}

func (i *Island) finishUpdateLocked(now time.Time, force bool) islandAction {
	moved := i.geom.SetMode(i.state.Mode, now)
	animating := i.geom.StepAt(now)
	resize, width, height := i.resolveTierLocked(animating)
	i.scheduleTimerLocked(now)
	action := islandAction{invalidate: force || moved || resize}
	if resize {
		action.resize = true
		action.width = width
		action.height = height
	}
	return action
}

func (i *Island) applyAction(action islandAction) {
	if !action.invalidate && !action.resize {
		return
	}
	i.mu.Lock()
	closed := i.closed
	surface := i.surface
	i.mu.Unlock()
	if closed || surface == nil {
		return
	}
	if action.resize {
		_ = surface.SetSize(action.width, action.height)
	}
	if action.invalidate {
		surface.Invalidate()
	}
}

// Tick advances the state holds to now, retargets geometry if the effective
// mode changed, reschedules the one-shot timer and repaints only on a change.
func (i *Island) Tick(now time.Time) {
	if i == nil {
		return
	}
	i.mu.Lock()
	i.state.Tick(now)
	action := i.finishUpdateLocked(now, false)
	i.mu.Unlock()
	i.applyAction(action)
}

// Refresh forces a repaint at now, used by minute-boundary clock updates.
func (i *Island) Refresh(now time.Time) {
	if i == nil {
		return
	}
	i.mu.Lock()
	i.state.Tick(now)
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
}

// ObserveOSD feeds a brightness or volume reading into the OSD hold.
func (i *Island) ObserveOSD(level OSDLevel, ok bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	changed := i.state.ObserveOSD(level, ok, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetWorkspaces replaces the workspace snapshot, pulsing on a focus change.
func (i *Island) SetWorkspaces(workspaces []Workspace, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	changed := i.state.SetWorkspaces(workspaces, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetMedia replaces the media snapshot, switching between Media and Clock
// resting modes when no higher-priority hold is active.
func (i *Island) SetMedia(media MediaInfo, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	changed := i.state.SetMedia(media, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetRecording updates the persistent recording badge.
func (i *Island) SetRecording(recording bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	changed := i.state.SetRecording(recording)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// ToggleExpanded toggles the expanded panel at now and reports the new state.
func (i *Island) ToggleExpanded(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	expanded := i.state.ToggleExpanded(now)
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
	return expanded
}

// TouchExpanded refreshes the expanded panel's inactivity timer.
func (i *Island) TouchExpanded(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	i.state.Tick(now)
	changed := i.state.TouchExpanded(now)
	action := i.finishUpdateLocked(now, false)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// Advance steps the morph geometry to now, shrinks the tier only once a
// collapsed morph has settled, and requests the next compositor frame while
// animating.
func (i *Island) Advance(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	animating := i.geom.StepAt(now)
	resize, width, height := i.resolveTierLocked(animating)
	action := islandAction{invalidate: animating || resize}
	if resize {
		action.resize = true
		action.width = width
		action.height = height
	}
	i.mu.Unlock()
	i.applyAction(action)
	return animating
}

// Mode returns the current effective mode.
func (i *Island) Mode() Mode {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state.Mode
}

// Tier returns the currently allocated surface tier.
func (i *Island) Tier() Tier {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.tier
}

// Animating reports whether a morph is currently in flight.
func (i *Island) Animating() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.geom.Animating()
}

// SetDrawMetrics enables or disables Draw timing for -bench-morph.
func (i *Island) SetDrawMetrics(enabled bool) { i.measure.Store(enabled) }

// ResetDrawMetrics clears the draw frame counter and timings.
func (i *Island) ResetDrawMetrics() {
	i.drawFrames.Store(0)
	i.drawTotalNs.Store(0)
	i.drawMaxNs.Store(0)
}

// DrawMetrics returns the measured presented draw count, average and maximum.
func (i *Island) DrawMetrics() (frames uint64, average, maximum time.Duration) {
	frames = i.drawFrames.Load()
	if frames == 0 {
		return 0, 0, 0
	}
	total := i.drawTotalNs.Load()
	return frames, time.Duration(total / frames), time.Duration(i.drawMaxNs.Load())
}

func (i *Island) recordDraw(duration time.Duration) {
	nanoseconds := uint64(duration.Nanoseconds())
	i.drawFrames.Add(1)
	i.drawTotalNs.Add(nanoseconds)
	for {
		old := i.drawMaxNs.Load()
		if nanoseconds <= old || i.drawMaxNs.CompareAndSwap(old, nanoseconds) {
			return
		}
	}
}

func (i *Island) draw(pixels []byte, width, height, stride, scale int32) {
	measuring := i.measure.Load()
	var started time.Time
	if measuring {
		started = time.Now()
	}
	i.mu.Lock()
	now := time.Now()
	i.geom.StepAt(now)
	frame := Frame{
		Mode:       i.state.Mode,
		Now:        now,
		Recording:  i.state.Recording,
		OSD:        i.state.OSD,
		Workspaces: i.state.Workspaces,
		Media:      i.state.Media,
		Hover:      i.hover,
		PillW:      i.geom.W,
		PillH:      i.geom.H,
		PillRadius: i.geom.Radius,
	}
	hits := Draw(pixels, width, height, stride, scale, frame, i.faces)
	i.hits = hits
	closed := i.closed
	i.mu.Unlock()
	if closed {
		return
	}
	if measuring {
		i.recordDraw(time.Since(started))
	}
}

func (i *Island) blurRegion(width, height, scale int32) []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return []wl.InputRect{}
	}
	i.mu.Lock()
	rects := i.geom.BlurRects(width, height, scale)
	i.mu.Unlock()
	return rects
}

func (i *Island) inputRegion(width, height, scale int32) []wl.InputRect {
	i.mu.Lock()
	rect := i.geom.PillRect(width, height, scale)
	i.mu.Unlock()
	if rect.Width <= 0 || rect.Height <= 0 {
		return nil
	}
	return []wl.InputRect{rect}
}

func (i *Island) onFrame() {
	i.Advance(time.Now())
}

func (i *Island) onHover(x, y int32, inside bool) {
	i.mu.Lock()
	target := HitNone
	if inside {
		target = i.hits.TargetAt(x, y)
		if target == HitPill {
			target = HitNone
		}
	}
	changed := target != i.hover
	if changed {
		i.hover = target
	}
	i.mu.Unlock()
	if changed {
		i.applyAction(islandAction{invalidate: true})
	}
}

func (i *Island) onPress(x, y int32, button uint32, pressID uint64) {
	now := time.Now()
	var callback func()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	target := i.hits.TargetAt(x, y)
	if target == HitNone {
		i.mu.Unlock()
		return
	}
	action := islandAction{}
	switch button {
	case wl.BtnLeft:
		switch target {
		case HitRecording:
			if i.state.TouchExpanded(now) {
				action = i.finishUpdateLocked(now, false)
			}
			callback = i.callbacks.OnStopRecording
		case HitPrev:
			if i.state.TouchExpanded(now) {
				action = i.finishUpdateLocked(now, false)
			}
			callback = i.callbacks.OnMediaPrev
		case HitPlayPause:
			if i.state.TouchExpanded(now) {
				action = i.finishUpdateLocked(now, false)
			}
			callback = i.callbacks.OnMediaPlayPause
		case HitNext:
			if i.state.TouchExpanded(now) {
				action = i.finishUpdateLocked(now, false)
			}
			callback = i.callbacks.OnMediaNext
		case HitPill:
			i.state.Tick(now)
			i.state.ToggleExpanded(now)
			action = i.finishUpdateLocked(now, true)
		}
	case wl.BtnRight:
		if i.state.TouchExpanded(now) {
			action = i.finishUpdateLocked(now, false)
		}
		callback = i.callbacks.OnMediaPlayPause
	}
	i.mu.Unlock()
	i.applyAction(action)
	if callback != nil {
		callback()
	}
}

func (i *Island) onScroll(x, y int32, notches int) {
	now := time.Now()
	var callback func(int)
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	target := i.hits.TargetAt(x, y)
	if target == HitNone || notches == 0 {
		i.mu.Unlock()
		return
	}
	action := islandAction{}
	if i.state.TouchExpanded(now) {
		action = i.finishUpdateLocked(now, false)
	}
	if i.state.Mode == ModeOSD {
		callback = i.callbacks.OnVolumeStep
	} else {
		callback = i.callbacks.OnWorkspaceStep
	}
	i.mu.Unlock()
	i.applyAction(action)
	if callback != nil {
		callback(notches)
	}
}
