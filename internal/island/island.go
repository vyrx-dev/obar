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
	syncTier   bool
}

func tierSize(tier Tier) (int32, int32) {
	if tier == TierExpanded {
		return ExpandedWidth, ExpandedHeight
	}
	return CompactWidth, CompactHeight
}

// Island owns the opill layer surface, its deterministic state and geometry,
// and the single one-shot hold timer driven strictly from NextExpiry.
//
// Lock ordering: resizeMu (outermost) -> WlLock (inside surface methods) -> mu
// (leaf lock, never held across Wayland calls).
type Island struct {
	client  *wl.Client
	surface *wl.LayerSurface
	pointer *wl.PointerRouter
	faces   *render.FaceSet

	// Optional hooks for unit testing surface resize / invalidation races.
	setSizeFn    func(width, height int32) error
	invalidateFn func()

	callbacks Callbacks

	resizeMu sync.Mutex

	mu          sync.Mutex
	state       *State
	geom        *Geometry
	paintedGeom Geometry
	tier        Tier
	appliedTier Tier
	hover       HitTarget
	hits        HitRects
	closed      bool

	timer         *time.Timer
	timerDeadline time.Time
	expiries      chan struct{}

	externalPacing atomic.Bool
	measure        atomic.Bool
	drawFrames     atomic.Uint64
	frameCallbacks atomic.Uint64
	drawTotalNs    atomic.Uint64
	drawMaxNs      atomic.Uint64
}

// Options configures optional layer-surface behaviour for an Island.
type Options struct {
	// ExclusiveZone reserves CompactExclusiveZone logical pixels at the top
	// edge so tiled windows never extend underneath the floating pill.
	ExclusiveZone bool
}

// New creates the top-anchored opill layer surface with default exclusive-zone
// reservation enabled, registers Draw, InputRegion, BlurRegion and OnFrame,
// and realizes its initial frame.
func New(client *wl.Client, output *wl.Output, info wl.OutputInfo, faces *render.FaceSet, callbacks Callbacks, onFirstFrame func()) (*Island, error) {
	return NewWithOptions(client, output, info, faces, callbacks, onFirstFrame, Options{ExclusiveZone: true})
}

// NewWithOptions creates the top-anchored opill layer surface configured with
// opts, registers Draw, InputRegion, BlurRegion and OnFrame, and realizes its
// initial frame.
func NewWithOptions(client *wl.Client, output *wl.Output, info wl.OutputInfo, faces *render.FaceSet, callbacks Callbacks, onFirstFrame func(), opts Options) (*Island, error) {
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	now := time.Now()
	state := NewState()
	state.Tick(now)
	geom := NewGeometry()
	geom.SetTarget(ModeClock, 0, false, now)
	instance := &Island{
		client:      client,
		faces:       faces,
		callbacks:   callbacks,
		state:       state,
		geom:        geom,
		paintedGeom: *geom,
		tier:        TierCompact,
		appliedTier: TierCompact,
		expiries:    make(chan struct{}, 1),
	}
	exclusiveZone := int32(0)
	if opts.ExclusiveZone {
		exclusiveZone = CompactExclusiveZone
	}
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "opill",
		Anchor:        wl.AnchorTop,
		Width:         CompactWidth,
		Height:        CompactHeight,
		ExclusiveZone: exclusiveZone,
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
	i.resizeMu.Lock()
	defer i.resizeMu.Unlock()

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
	i.mu.Lock()
	closed := i.closed
	i.mu.Unlock()
	if closed {
		return
	}
	select {
	case i.expiries <- struct{}{}:
	default:
	}
}

func (i *Island) scheduleTimerLocked(now time.Time) {
	if i.closed {
		return
	}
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

func (i *Island) resolveTierLocked(animating bool) bool {
	expandedNeeded := i.state.Expanded() || i.state.Mode == ModeExpanded
	if expandedNeeded {
		if i.tier != TierExpanded {
			i.tier = TierExpanded
			return true
		}
		return i.appliedTier != i.tier
	}
	if i.tier == TierExpanded && !animating && !i.geom.Animating() && i.geom.Mode != ModeExpanded {
		i.tier = TierCompact
		return true
	}
	return i.appliedTier != i.tier
}

func (i *Island) finishUpdateLocked(now time.Time, force bool) islandAction {
	pillMoved := i.geom.SetTarget(i.state.Mode, len(i.state.Workspaces), i.state.Recording, now)
	wsMoved := false
	if i.state.Mode == ModeWorkspace {
		wsMoved = i.geom.SetWorkspaces(i.state.Workspaces, now)
	} else {
		i.geom.SetWorkspacesAnimated(i.state.Workspaces, false, now)
	}
	animating := i.geom.StepAt(now)
	syncTier := i.resolveTierLocked(animating)
	i.scheduleTimerLocked(now)
	return islandAction{
		invalidate: force || pillMoved || wsMoved || syncTier,
		syncTier:   syncTier,
	}
}

func (i *Island) applyAction(action islandAction) {
	if !action.invalidate && !action.syncTier {
		return
	}
	i.resizeMu.Lock()
	defer i.resizeMu.Unlock()

	invalidate := action.invalidate
	for {
		i.mu.Lock()
		if i.closed {
			i.mu.Unlock()
			return
		}
		surface := i.surface
		setSizeFn := i.setSizeFn
		invalidateFn := i.invalidateFn
		desired := i.tier
		applied := i.appliedTier
		if setSizeFn == nil && surface == nil {
			// Headless test instance without a Wayland surface.
			i.appliedTier = desired
			i.mu.Unlock()
			return
		}
		i.mu.Unlock()

		if desired == applied {
			if invalidate {
				if invalidateFn != nil {
					invalidateFn()
				} else if surface != nil {
					surface.Invalidate()
				}
			}
			return
		}

		width, height := tierSize(desired)
		var err error
		if setSizeFn != nil {
			err = setSizeFn(width, height)
		} else {
			err = surface.SetSize(width, height)
		}
		if err != nil {
			// Leave appliedTier unchanged so the next update retries SetSize,
			// and still invalidate if requested so the current buffer stays fresh.
			if invalidate {
				if invalidateFn != nil {
					invalidateFn()
				} else if surface != nil {
					surface.Invalidate()
				}
			}
			return
		}
		i.mu.Lock()
		i.appliedTier = desired
		i.mu.Unlock()
		invalidate = true
	}
}

// Tick advances the state holds to now, retargets geometry if the effective
// mode changed, reschedules the one-shot timer and repaints only on a change.
func (i *Island) Tick(now time.Time) {
	if i == nil {
		return
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	i.state.Tick(now)
	action := i.finishUpdateLocked(now, false)
	i.mu.Unlock()
	i.applyAction(action)
}

// Refresh forces a repaint at now while the clock is visible, used by
// minute-boundary clock updates. A covering hold keeps Refresh silent; an
// expired hold still repaints through the geometry change detected below.
func (i *Island) Refresh(now time.Time) {
	if i == nil {
		return
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	i.state.Tick(now)
	force := i.state.Mode == ModeClock || i.state.Mode == ModeExpanded
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
}

// ObserveOSD feeds a brightness or volume snapshot into the OSD hold. The
// first valid sample per source seeds the baseline silently.
func (i *Island) ObserveOSD(level OSDLevel, ok bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	changed := i.state.ObserveOSD(level, ok, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// ShowOSD opens or refreshes the OSD hold immediately for backends that emit
// only post-baseline change events (such as internal/brightness).
func (i *Island) ShowOSD(level OSDLevel, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	changed := i.state.ShowOSD(level, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetWorkspaces replaces the workspace snapshot, pulsing on a focus change.
// Updates hidden under a higher-priority hold snap the dots without animating
// or repainting until that hold expires.
func (i *Island) SetWorkspaces(workspaces []Workspace, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	oldMode := i.state.Mode
	i.state.Tick(now)
	changed := i.state.SetWorkspaces(workspaces, now)
	force := i.state.Mode != oldMode || (i.state.Mode == ModeWorkspace && changed)
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetMedia replaces the media snapshot, switching between Media and Clock
// resting modes when no higher-priority hold is active. Hidden updates wait
// for the covering hold to expire instead of forcing a repaint.
func (i *Island) SetMedia(media MediaInfo, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	oldMode := i.state.Mode
	i.state.Tick(now)
	changed := i.state.SetMedia(media, now)
	force := i.state.Mode != oldMode ||
		(changed && (i.state.Mode == ModeMedia || i.state.Mode == ModeExpanded))
	action := i.finishUpdateLocked(now, force)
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
	if i.closed {
		i.mu.Unlock()
		return false
	}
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
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	expanded := i.state.ToggleExpanded(now)
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
	return expanded
}

// SetExpanded idempotently expands or collapses the panel at now, refreshing
// the inactivity deadline on expand while preserving any higher-priority OSD.
func (i *Island) SetExpanded(expanded bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	wasExpanded := i.state.Expanded()
	nowExpanded := i.state.SetExpanded(expanded, now)
	action := i.finishUpdateLocked(now, wasExpanded != nowExpanded)
	i.mu.Unlock()
	i.applyAction(action)
	return nowExpanded
}

// Expanded reports whether the expanded hold is currently active.
func (i *Island) Expanded() bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state.Expanded()
}

// TouchExpanded refreshes the expanded panel's inactivity timer.
func (i *Island) TouchExpanded(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	changed := i.state.TouchExpanded(now)
	action := i.finishUpdateLocked(now, false)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// Advance steps the morph geometry to now, shrinks the tier only once a
// collapsed morph has settled, and requests the next compositor frame while
// animating or when transitioning to the final settled frame.
func (i *Island) Advance(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	wasAnimating := i.geom.Animating()
	animating := i.geom.StepAt(now)
	syncTier := i.resolveTierLocked(animating)
	action := islandAction{
		invalidate: animating || wasAnimating || syncTier,
		syncTier:   syncTier,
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

// Tier returns the desired surface tier.
func (i *Island) Tier() Tier {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.tier
}

// AppliedTier returns the surface tier last confirmed by SetSize.
func (i *Island) AppliedTier() Tier {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.appliedTier
}

// Animating reports whether a morph is currently in flight.
func (i *Island) Animating() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.geom.Animating()
}

// SetExternalPacing disables compositor OnFrame auto-stepping so -bench-morph
// drives animation pacing from a single synthetic clock.
func (i *Island) SetExternalPacing(enabled bool) { i.externalPacing.Store(enabled) }

// SetDrawMetrics enables or disables Draw timing for -bench-morph.
func (i *Island) SetDrawMetrics(enabled bool) { i.measure.Store(enabled) }

// ResetDrawMetrics clears the drawn frame and wl_surface.frame callback counters and timings.
func (i *Island) ResetDrawMetrics() {
	i.drawFrames.Store(0)
	i.frameCallbacks.Store(0)
	i.drawTotalNs.Store(0)
	i.drawMaxNs.Store(0)
}

// DrawMetrics returns measured Draw() invocations, compositor wl_surface.frame
// callbacks, and average/maximum Draw durations.
func (i *Island) DrawMetrics() (drawn, frameCallbacks uint64, average, maximum time.Duration) {
	drawn = i.drawFrames.Load()
	frameCallbacks = i.frameCallbacks.Load()
	if drawn == 0 {
		return 0, frameCallbacks, 0, 0
	}
	total := i.drawTotalNs.Load()
	return drawn, frameCallbacks, time.Duration(total / drawn), time.Duration(i.drawMaxNs.Load())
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
	if !i.externalPacing.Load() {
		i.geom.StepAt(now)
	}
	// Snapshot the exact geometry painted into this buffer so blurRegion and
	// inputRegion (which run immediately afterward under the same WlLock in
	// LayerSurface.paint) commit regions for this exact frame.
	i.paintedGeom = *i.geom
	frame := Frame{
		Mode:              i.state.Mode,
		Now:               now,
		Recording:         i.state.Recording,
		OSD:               i.state.OSD,
		Workspaces:        i.state.Workspaces,
		WorkspaceDots:     i.paintedGeom.WorkspaceDots,
		WorkspaceDotCount: i.paintedGeom.WorkspaceDotCount,
		Media:             i.state.Media,
		Hover:             i.hover,
		PillW:             i.paintedGeom.W,
		PillH:             i.paintedGeom.H,
		PillRadius:        i.paintedGeom.Radius,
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
	geom := i.paintedGeom
	i.mu.Unlock()
	return geom.BlurRects(width, height, scale)
}

func (i *Island) inputRegion(width, height, scale int32) []wl.InputRect {
	i.mu.Lock()
	geom := i.paintedGeom
	i.mu.Unlock()
	rect := geom.PillRect(width, height, scale)
	if rect.Width <= 0 || rect.Height <= 0 {
		return nil
	}
	return []wl.InputRect{rect}
}

func (i *Island) onFrame() {
	if i.measure.Load() {
		i.frameCallbacks.Add(1)
	}
	if i.externalPacing.Load() {
		return
	}
	i.Advance(time.Now())
}

func (i *Island) onHover(x, y int32, inside bool) {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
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
	if i.state.Mode == ModeOSD && i.state.OSD.Kind == OSDVolume {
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
