package island

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Tier is the bounded logical surface tier currently allocated.
type Tier uint8

const (
	TierCompact Tier = iota
	TierExpanded
	TierPanel
	TierWide
)

// Callbacks are the side-effecting actions the pointer routes out to the
// daemon. They run outside Island's locks; callers should keep them
// non-blocking (for example by posting to the main loop).
type Callbacks struct {
	OnStopRecording      func()
	OnMediaPrev          func()
	OnMediaPlayPause     func()
	OnMediaNext          func()
	OnWorkspaceStep      func(notches int)
	OnVolumeStep         func(notches int)
	OnBrightnessStep     func(notches int)
	OnWallpaperStep      func(notches int)
	OnNotificationScroll func(notches int)
	OnPanelChange        func(previous, current PanelKind)
}

type islandAction struct {
	invalidate bool
	syncTier   bool
}

// catcherSurface is the minimal click-catcher surface Island needs: enough to
// realize, show, hide, destroy and route pointer presses without touching
// Wayland in tests.
type catcherSurface interface {
	Realize() error
	Show()
	Hide()
	Destroy()
	Surface() *client.Surface
}

func tierSizeFor(tier Tier, outputLogicalWidth int32) (int32, int32) {
	switch tier {
	case TierExpanded:
		return ExpandedWidth, ExpandedHeight
	case TierPanel:
		return PanelWidth, PanelHeight
	case TierWide:
		width, height := WideWidth, WideHeight
		if outputLogicalWidth > 0 && outputLogicalWidth < width {
			width = outputLogicalWidth
		}
		return width, height
	default:
		return CompactWidth, CompactHeight
	}
}

func tierForPanel(panel PanelKind) Tier {
	switch panel {
	case PanelMedia:
		return TierExpanded
	case PanelQuick, PanelNotifications:
		return TierPanel
	case PanelWallpaper:
		return TierWide
	default:
		return TierCompact
	}
}

// Island owns the opill layer surface, its deterministic state and geometry,
// and the single one-shot hold timer driven strictly from NextExpiry.
//
// Lock ordering: resizeMu (outermost) -> WlLock (inside surface methods) -> mu
// (leaf lock, never held across Wayland calls).
type Island struct {
	client  *wl.Client
	output  *wl.Output
	surface *wl.LayerSurface
	pointer *wl.PointerRouter
	faces   *render.FaceSet

	// Optional hooks for unit testing surface resize / invalidation races and
	// panel lifecycle without a Wayland compositor.
	setSizeFn    func(width, height int32) error
	invalidateFn func()
	newCatcherFn func() (catcherSurface, error)
	setLayerFn   func(layer uint32) error

	callbacks Callbacks

	resizeMu sync.Mutex

	mu                 sync.Mutex
	state              *State
	geom               *Geometry
	paintedGeom        Geometry
	tier               Tier
	appliedTier        Tier
	appliedPanel       PanelKind
	overlayActive      bool
	catcher            catcherSurface
	catcherShown       bool
	catcherFailureOnce sync.Once
	layerFailureOnce   sync.Once
	hover              HitTarget
	hits               HitRects
	closed             bool
	outputLogicalWidth int32
	enabledPanels      PanelMask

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

// panelEnabled gates panel openings, treating a zero mask as PanelMaskMedia.
func (i *Island) panelEnabled(kind PanelKind) bool {
	mask := i.enabledPanels
	if mask == 0 {
		mask = PanelMaskMedia
	}
	return mask.Allows(kind)
}

// Options configures optional layer-surface behaviour for an Island.
type Options struct {
	// ExclusiveZone reserves CompactExclusiveZone logical pixels at the top
	// edge so tiled windows never extend underneath the floating pill.
	ExclusiveZone bool
	// EnabledPanels gates which panels may open. Zero defaults to PanelMaskMedia.
	EnabledPanels PanelMask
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
	enabledPanels := opts.EnabledPanels
	if enabledPanels == 0 {
		enabledPanels = PanelMaskMedia
	}
	outputLogicalWidth := int32(0)
	if info.Width > 0 {
		outputLogicalWidth = info.Width / scale
	}
	now := time.Now()
	state := NewState()
	state.Tick(now)
	geom := NewGeometry()
	geom.SetMaxWidth(float64(outputLogicalWidth))
	geom.SetTarget(ModeClock, 0, false, now)
	layer := uint32(wl.LayerTop)
	if !client.SupportsSetLayer() {
		layer = wl.LayerOverlay
	}
	instance := &Island{
		client:             client,
		output:             output,
		faces:              faces,
		callbacks:          callbacks,
		state:              state,
		geom:               geom,
		paintedGeom:        *geom,
		tier:               TierCompact,
		appliedTier:        TierCompact,
		appliedPanel:       PanelNone,
		outputLogicalWidth: outputLogicalWidth,
		enabledPanels:      enabledPanels,
		expiries:           make(chan struct{}, 1),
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
		Layer:         layer,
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
// context catcher before destroying the island surface.
func (i *Island) Close() {
	if i == nil {
		return
	}
	i.resizeMu.Lock()

	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		i.resizeMu.Unlock()
		return
	}
	i.closed = true
	if i.timer != nil {
		i.timer.Stop()
		i.timer = nil
	}
	i.timerDeadline = time.Time{}
	surface := i.surface
	pointer := i.pointer
	catcher := i.catcher
	prevPanel := i.appliedPanel
	if prevPanel == PanelNone {
		prevPanel = i.state.Panel()
	}
	if i.state != nil && i.state.Panel() != PanelNone {
		i.state.SetPanel(PanelNone, i.state.Now)
	}
	i.catcher = nil
	i.catcherShown = false
	i.appliedPanel = PanelNone
	i.overlayActive = false
	i.mu.Unlock()
	if catcher != nil {
		if pointer != nil {
			pointer.Forget(catcher.Surface())
		}
		catcher.Destroy()
	}
	if pointer != nil && surface != nil {
		pointer.Forget(surface.Surface())
	}
	if surface != nil {
		surface.Destroy()
	}
	i.resizeMu.Unlock()
	if prevPanel != PanelNone {
		if cb := i.callbacks.OnPanelChange; cb != nil {
			cb(prevPanel, PanelNone)
		}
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
	neededTier := tierForPanel(i.state.Panel())
	changed := false
	if neededTier > i.tier {
		// Grow immediately before the panel morph starts so the larger surface
		// already exists for the first frame.
		i.tier = neededTier
		changed = true
	} else if neededTier < i.tier {
		// Keep the larger tier until the shrink morph has fully settled so no
		// frame is ever clipped to a smaller surface mid-morph.
		targetSettled := !animating && !i.geom.Animating() &&
			i.geom.Mode == i.state.Mode &&
			(i.state.Mode != ModeExpanded || i.geom.Panel == i.state.Panel())
		if targetSettled {
			i.tier = neededTier
			changed = true
		}
	}
	if changed || i.appliedTier != i.tier {
		return true
	}
	return false
}

func (i *Island) finishUpdateLocked(now time.Time, force bool) islandAction {
	pillMoved := i.geom.SetTargetPanel(i.state.Mode, i.state.Panel(), len(i.state.Workspaces), i.state.Recording, now)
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

func (i *Island) supportsSetLayer() bool {
	if i.setLayerFn != nil {
		return true
	}
	return i.client != nil && i.client.SupportsSetLayer()
}

func (i *Island) applyLayer(layer uint32) error {
	if i.setLayerFn != nil {
		return i.setLayerFn(layer)
	}
	if i.surface != nil {
		return i.surface.SetLayer(layer)
	}
	return nil
}

func (i *Island) createCatcher() (catcherSurface, error) {
	if i.newCatcherFn != nil {
		return i.newCatcherFn()
	}
	if i.client == nil {
		return nil, nil
	}
	catcher, err := wl.NewLayerSurface(i.client, wl.SurfaceOptions{
		Output:        i.output,
		Namespace:     "opill-catcher",
		Anchor:        wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft | wl.AnchorRight,
		Width:         0,
		Height:        0,
		ExclusiveZone: -1,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         1,
		SingleBuffer:  true,
	})
	if err != nil {
		return nil, err
	}
	catcher.Draw = func([]byte, int32, int32, int32, int32) {}
	return catcher, nil
}

func (i *Island) setOverlayActive(active bool) {
	i.mu.Lock()
	i.overlayActive = active
	i.mu.Unlock()
}

// setPillLayer reconciles the pill's stacking layer, leaving overlayActive
// unchanged on failure so a later sync or panel transition retries.
func (i *Island) setPillLayer(layer uint32, active bool) bool {
	if !i.supportsSetLayer() {
		i.setOverlayActive(active)
		return true
	}
	i.mu.Lock()
	current := i.overlayActive
	i.mu.Unlock()
	if current == active {
		return true
	}
	if err := i.applyLayer(layer); err != nil {
		i.layerFailureOnce.Do(func() {
			log.Printf("opill: set layer %d: %v", layer, err)
		})
		return false
	}
	i.setOverlayActive(active)
	return true
}

// showCatcher lazily creates the click catcher on first use, then reuses it by
// showing the hidden surface on later opens.
func (i *Island) showCatcher() {
	i.mu.Lock()
	catcher := i.catcher
	shown := i.catcherShown
	i.mu.Unlock()
	if catcher == nil {
		created, err := i.createCatcher()
		switch {
		case err != nil:
			i.catcherFailureOnce.Do(func() {
				log.Printf("opill: create click catcher: %v", err)
			})
			return
		case created == nil:
			return
		}
		if i.pointer != nil && created.Surface() != nil {
			i.pointer.On(created.Surface(), func(_, _ int32, button uint32, _ uint64) {
				i.onCatcherPress(button)
			})
		}
		if err := created.Realize(); err != nil {
			if i.pointer != nil {
				i.pointer.Forget(created.Surface())
			}
			created.Destroy()
			i.catcherFailureOnce.Do(func() {
				log.Printf("opill: realize click catcher: %v", err)
			})
			return
		}
		i.mu.Lock()
		i.catcher = created
		i.catcherShown = true
		i.mu.Unlock()
		return
	}
	if shown {
		return
	}
	catcher.Show()
	i.mu.Lock()
	i.catcherShown = true
	i.mu.Unlock()
}

func (i *Island) hideCatcher() {
	i.mu.Lock()
	catcher := i.catcher
	shown := i.catcherShown
	i.mu.Unlock()
	if catcher == nil || !shown {
		return
	}
	catcher.Hide()
	i.mu.Lock()
	i.catcherShown = false
	i.mu.Unlock()
}

// syncPanelLocked reconciles the lazy click catcher and overlay layer with the
// state's current panel. It runs under resizeMu and never holds i.mu while
// calling into Wayland-adjacent objects.
func (i *Island) syncPanelLocked() (prev, next PanelKind, changed bool) {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return PanelNone, PanelNone, false
	}
	desired := i.state.Panel()
	prev = i.appliedPanel
	overlayActive := i.overlayActive
	catcher := i.catcher
	catcherShown := i.catcherShown
	i.mu.Unlock()

	if desired == prev {
		if desired == PanelNone {
			if catcher != nil && catcherShown {
				i.hideCatcher()
			}
			if overlayActive {
				i.setPillLayer(wl.LayerTop, false)
			}
			return prev, desired, false
		}
		if !overlayActive {
			if !i.setPillLayer(wl.LayerOverlay, true) {
				return prev, desired, false
			}
			i.showCatcher()
		} else if catcher != nil && !catcherShown {
			i.showCatcher()
		}
		return prev, desired, false
	}
	next = desired

	switch {
	case prev == PanelNone && desired != PanelNone:
		if !i.setPillLayer(wl.LayerOverlay, true) {
			i.mu.Lock()
			i.appliedPanel = desired
			i.mu.Unlock()
			return prev, next, true
		}
		i.showCatcher()
		i.mu.Lock()
		i.appliedPanel = desired
		i.mu.Unlock()
		return prev, next, true

	case prev != PanelNone && desired != PanelNone:
		// Switching between open panels reuses the shown catcher and layer,
		// retrying elevation only if an earlier SetLayer failed.
		retriedElevation := false
		if !overlayActive {
			if !i.setPillLayer(wl.LayerOverlay, true) {
				i.mu.Lock()
				i.appliedPanel = desired
				i.mu.Unlock()
				return prev, next, true
			}
			retriedElevation = true
		}
		if retriedElevation || (catcher != nil && !catcherShown) {
			i.showCatcher()
		}
		i.mu.Lock()
		i.appliedPanel = desired
		i.mu.Unlock()
		return prev, next, true

	case prev != PanelNone && desired == PanelNone:
		if catcher != nil && catcherShown {
			i.hideCatcher()
		}
		i.setPillLayer(wl.LayerTop, false)
		i.mu.Lock()
		i.appliedPanel = PanelNone
		i.mu.Unlock()
		return prev, next, true
	}
	return prev, next, false
}

func (i *Island) resizeTierLocked(action islandAction) {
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
		outputLogicalWidth := i.outputLogicalWidth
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

		width, height := tierSizeFor(desired, outputLogicalWidth)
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

func (i *Island) applyAction(action islandAction) {
	if !action.invalidate && !action.syncTier {
		return
	}
	i.resizeMu.Lock()
	prevPanel, nextPanel, panelChanged := i.syncPanelLocked()
	if panelChanged {
		action.invalidate = true
	}
	i.resizeTierLocked(action)
	i.resizeMu.Unlock()
	if panelChanged && prevPanel != nextPanel {
		if cb := i.callbacks.OnPanelChange; cb != nil {
			cb(prevPanel, nextPanel)
		}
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

// Panel returns the active panel kind, or PanelNone while resting.
func (i *Island) Panel() PanelKind {
	if i == nil {
		return PanelNone
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state.Panel()
}

// SetPanel opens or switches to kind at now, refreshing the inactivity
// deadline, or closes the panel when kind is PanelNone. Disabled panels cannot
// be opened; the call then leaves the current panel unchanged.
func (i *Island) SetPanel(kind PanelKind, now time.Time) PanelKind {
	if i == nil {
		return PanelNone
	}
	i.mu.Lock()
	if i.closed {
		p := i.state.Panel()
		i.mu.Unlock()
		return p
	}
	if kind != PanelNone && !i.panelEnabled(kind) {
		p := i.state.Panel()
		i.mu.Unlock()
		return p
	}
	i.state.Tick(now)
	previous := i.state.Panel()
	next := i.state.SetPanel(kind, now)
	action := i.finishUpdateLocked(now, previous != next)
	i.mu.Unlock()
	i.applyAction(action)
	return next
}

// TogglePanel closes the panel when kind matches the open panel (or is
// PanelNone), otherwise opens or switches to kind when it is enabled.
func (i *Island) TogglePanel(kind PanelKind, now time.Time) PanelKind {
	if i == nil {
		return PanelNone
	}
	i.mu.Lock()
	if i.closed {
		p := i.state.Panel()
		i.mu.Unlock()
		return p
	}
	i.state.Tick(now)
	current := i.state.Panel()
	opening := kind != PanelNone && current != kind
	if opening && !i.panelEnabled(kind) {
		i.mu.Unlock()
		return current
	}
	next := i.state.TogglePanel(kind, now)
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
	return next
}

// TouchPanel refreshes the open panel's inactivity deadline.
func (i *Island) TouchPanel(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	changed := i.state.TouchPanel(now)
	action := i.finishUpdateLocked(now, false)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// SetPanelIdlePaused pauses or resumes inactivity auto-collapse while a panel
// is open.
func (i *Island) SetPanelIdlePaused(paused bool, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	changed := i.state.SetPanelIdlePaused(paused, now)
	action := i.finishUpdateLocked(now, false)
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
	if i.state.Panel() == PanelNone && !i.panelEnabled(PanelMedia) {
		i.mu.Unlock()
		return false
	}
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
	if expanded && i.state.Panel() == PanelNone && !i.panelEnabled(PanelMedia) {
		i.mu.Unlock()
		return false
	}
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
	return i.TouchPanel(now)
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
		Panel:             i.state.Panel(),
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
		if (target == HitPrev || target == HitPlayPause || target == HitNext) &&
			(i.state.Panel() != PanelMedia || i.hits.Panel != PanelMedia) {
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
	_ = pressID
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
	panel := i.state.Panel()
	action := islandAction{}
	if panel == PanelNone {
		switch button {
		case wl.BtnLeft:
			switch target {
			case HitRecording:
				callback = i.callbacks.OnStopRecording
			case HitPill:
				if i.panelEnabled(PanelMedia) {
					i.state.SetPanel(PanelMedia, now)
					action = i.finishUpdateLocked(now, true)
				}
			}
		case wl.BtnRight:
			if i.panelEnabled(PanelQuick) {
				i.state.SetPanel(PanelQuick, now)
				action = i.finishUpdateLocked(now, true)
			}
		case wl.BtnMiddle:
			if i.panelEnabled(PanelWallpaper) {
				i.state.SetPanel(PanelWallpaper, now)
				action = i.finishUpdateLocked(now, true)
			}
		}
	} else {
		switch button {
		case wl.BtnLeft:
			switch target {
			case HitRecording:
				i.state.TouchPanel(now)
				action = i.finishUpdateLocked(now, false)
				callback = i.callbacks.OnStopRecording
			case HitPrev:
				if panel == PanelMedia && i.hits.Panel == PanelMedia {
					i.state.TouchPanel(now)
					action = i.finishUpdateLocked(now, false)
					callback = i.callbacks.OnMediaPrev
				}
			case HitPlayPause:
				if panel == PanelMedia && i.hits.Panel == PanelMedia {
					i.state.TouchPanel(now)
					action = i.finishUpdateLocked(now, false)
					callback = i.callbacks.OnMediaPlayPause
				}
			case HitNext:
				if panel == PanelMedia && i.hits.Panel == PanelMedia {
					i.state.TouchPanel(now)
					action = i.finishUpdateLocked(now, false)
					callback = i.callbacks.OnMediaNext
				}
			case HitPill:
				i.state.SetPanel(PanelNone, now)
				action = i.finishUpdateLocked(now, true)
			}
		case wl.BtnRight:
			if panel == PanelQuick {
				i.state.SetPanel(PanelNone, now)
				action = i.finishUpdateLocked(now, true)
			} else if i.panelEnabled(PanelQuick) {
				i.state.SetPanel(PanelQuick, now)
				action = i.finishUpdateLocked(now, true)
			}
		case wl.BtnMiddle:
			if panel == PanelWallpaper {
				i.state.SetPanel(PanelNone, now)
				action = i.finishUpdateLocked(now, true)
			} else if i.panelEnabled(PanelWallpaper) {
				i.state.SetPanel(PanelWallpaper, now)
				action = i.finishUpdateLocked(now, true)
			}
		}
	}
	i.mu.Unlock()
	i.applyAction(action)
	if callback != nil {
		callback()
	}
}

func (i *Island) onCatcherPress(button uint32) {
	_ = button
	now := time.Now()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	if i.state.Panel() == PanelNone {
		i.mu.Unlock()
		return
	}
	i.state.SetPanel(PanelNone, now)
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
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
	panel := i.state.Panel()
	action := islandAction{}
	if i.state.Mode == ModeOSD {
		switch i.state.OSD.Kind {
		case OSDVolume:
			callback = i.callbacks.OnVolumeStep
		case OSDBrightness:
			callback = i.callbacks.OnBrightnessStep
		}
	} else if panel == PanelNone {
		callback = i.callbacks.OnWorkspaceStep
	} else {
		switch panel {
		case PanelMedia:
			i.state.TouchPanel(now)
			action = i.finishUpdateLocked(now, false)
			callback = i.callbacks.OnVolumeStep
		case PanelQuick:
			// Quick panel sliders are wired in a later phase; consume scroll.
		case PanelWallpaper:
			i.state.TouchPanel(now)
			action = i.finishUpdateLocked(now, false)
			callback = i.callbacks.OnWallpaperStep
		case PanelNotifications:
			i.state.TouchPanel(now)
			action = i.finishUpdateLocked(now, false)
			callback = i.callbacks.OnNotificationScroll
		}
	}
	i.mu.Unlock()
	i.applyAction(action)
	if callback != nil {
		callback(notches)
	}
}
