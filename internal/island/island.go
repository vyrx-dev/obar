package island

import (
	"errors"
	"log"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	"golang.org/x/sys/unix"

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
	OnStopRecordingInstance func(pid int, startTicks uint64)
	OnMediaPrev             func(generation uint64)
	OnMediaPlayPause        func(generation uint64)
	OnMediaNext             func(generation uint64)
	OnMediaSeek             func(position time.Duration, generation, seekOpID uint64) bool
	OnWorkspaceStep         func(notches int)
	OnVolumeStep            func(notches int)
	OnBrightnessStep        func(notches int)
	OnWallpaperStep         func(notches int)
	OnWallpaperApply        func(session, revision, applyID uint64, path string)
	OnNotificationScroll    func(notches int)
	OnTimerPreset           func(duration time.Duration, session, generation uint64)
	OnTimerPause            func(session, generation uint64)
	OnTimerResume           func(session, generation uint64)
	OnTimerCancel           func(session, generation uint64)
	OnPanelChange           func(previous, current PanelKind)
}

var mediaSeekOpCounter atomic.Uint64

// NextMediaSeekOpID allocates a process-unique monotonic id used to correlate
// seek dispatches and completions with the scrub preview they originated from.
func NextMediaSeekOpID() uint64 {
	return mediaSeekOpCounter.Add(1)
}

type islandAction struct {
	invalidate bool
	syncTier   bool
}

type recordingStopArm struct {
	active     bool
	pressID    uint64
	pid        int
	startTicks uint64
	mode       Mode
	panel      PanelKind
	geomEpoch  uint64
	hit        wl.InputRect
	surfaceW   int32
	surfaceH   int32
	scale      int32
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
	case PanelMedia, PanelTimer:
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
	client       *wl.Client
	output       *wl.Output
	surface      *wl.LayerSurface
	pointer      *wl.PointerRouter
	keyboard     *wl.KeyboardRouter
	ownsKeyboard bool
	// keyboardAttached tracks a real wl.KeyboardRouter attached to the pill.
	keyboardAttached bool
	faces            *render.FaceSet

	// Optional hooks for unit testing surface resize / invalidation races and
	// panel lifecycle without a Wayland compositor.
	setSizeFn     func(width, height int32) error
	invalidateFn  func()
	newCatcherFn  func() (catcherSurface, error)
	setLayerFn    func(layer uint32) error
	setKeyboardFn func(mode uint32)
	nowFn         func() time.Time

	callbacks Callbacks

	resizeMu sync.Mutex

	mu                  sync.Mutex
	state               *State
	geom                *Geometry
	paintedGeom         Geometry
	tier                Tier
	appliedTier         Tier
	appliedPanel        PanelKind
	overlayActive       bool
	catcher             catcherSurface
	catcherShown        bool
	catcherFailureOnce  sync.Once
	layerFailureOnce    sync.Once
	keyboardFailureOnce sync.Once
	keyboardMode        uint32
	hover               HitTarget
	hits                HitRects
	closed              bool
	geomEpoch           uint64
	stopArm             recordingStopArm
	timerArm            timerActionArm
	timerSession        uint64
	lastTimerPanel      PanelKind
	timerViewCompact    bool
	timerViewPanel      bool
	outputLogicalWidth  int32
	enabledPanels       PanelMask

	timer         *time.Timer
	timerDeadline time.Time
	expiries      chan struct{}

	// Effective media presentation state and geometry for the timeline/artwork.
	mediaViewCompact      bool
	mediaViewCard         bool
	mediaCardSession      uint64
	mediaViewChanges      chan struct{}
	artwork               *Artwork
	position              mediaPosition
	positionStamp         time.Time
	mediaAuthoritativeGen uint64
	mediaAuthoritativeAt  time.Time
	mediaSettledPosGen    uint64
	mediaSettledPosEpoch  uint64
	mediaSettledPosAt     time.Time
	scrub                 mediaScrub
	paintScale            int32
	paintedWidth          int32
	paintedHeight         int32

	// Wallpaper picker state and demand wake channel.
	wallpaper            *wallpaperState
	wallpaperSession     uint64
	wallpaperViewChanges chan struct{}
	wallpaperDemand      WallpaperDemand
	wallpaperDemandSet   bool
	// Effective timer visibility changes are coalesced for the timer wake
	// coordinator so it can rearm between per-second and completion-only wakes.
	timerViewChanges chan struct{}

	// Five-bar equalizer frame scheduling. Every media paint clears any armed
	// deadline and marks mediaFramePending so the next compositor frame
	// callback schedules a single 50 ms deadline from lastMediaPaint. Because
	// LayerSurface can either repaint dirty content before invoking OnFrame or
	// destroy an older callback on buffer release, tracking the latest paint
	// timestamp and pending flag avoids both premature invalidations and
	// wedged acknowledgement counters.
	mediaDeadline     time.Time
	lastMediaPaint    time.Time
	mediaFramePending bool
	mediaEpoch        time.Time
	mediaText         mediaTextCache

	recordingElapsed      time.Duration
	recordingElapsedKey   int64
	recordingElapsedKnown bool

	mediaTimelineRev atomic.Uint64
	externalPacing   atomic.Bool
	measure          atomic.Bool
	drawFrames       atomic.Uint64
	frameCallbacks   atomic.Uint64
	drawTotalNs      atomic.Uint64
	drawMaxNs        atomic.Uint64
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
		client:               client,
		output:               output,
		faces:                faces,
		callbacks:            callbacks,
		state:                state,
		geom:                 geom,
		paintedGeom:          *geom,
		tier:                 TierCompact,
		appliedTier:          TierCompact,
		appliedPanel:         PanelNone,
		outputLogicalWidth:   outputLogicalWidth,
		enabledPanels:        enabledPanels,
		expiries:             make(chan struct{}, 1),
		mediaViewChanges:     make(chan struct{}, 1),
		wallpaperViewChanges: make(chan struct{}, 1),
		timerViewChanges:     make(chan struct{}, 1),
		paintScale:           scale,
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

// NewHeadless constructs an offscreen Island with deterministic resting state
// for integration tests and tooling that exercise state transitions without a
// Wayland compositor.
func NewHeadless(now time.Time) *Island {
	state := NewState()
	state.Tick(now)
	geometry := NewGeometry()
	geometry.SetMode(ModeClock, now)
	return &Island{
		state:                state,
		geom:                 geometry,
		tier:                 TierCompact,
		appliedTier:          TierCompact,
		enabledPanels:        PanelMaskAll,
		expiries:             make(chan struct{}, 1),
		mediaViewChanges:     make(chan struct{}, 1),
		wallpaperViewChanges: make(chan struct{}, 1),
		timerViewChanges:     make(chan struct{}, 1),
		paintScale:           1,
	}
}

// AttachPointer registers press, scroll and hover handlers on the surface.
func (i *Island) AttachPointer(router *wl.PointerRouter) {
	if i == nil || router == nil || i.surface == nil {
		return
	}
	i.pointer = router
	surface := i.surface.Surface()
	router.OnPointer(surface, wl.PointerHandlers{
		Press:   i.onPress,
		Motion:  i.onMotion,
		Release: i.onRelease,
		Cancel:  i.onCancel,
	})
	router.OnScroll(surface, i.onScroll)
	router.OnHorizontalScroll(surface, i.onHorizontalScroll)
	router.OnHover(surface, i.onHover)
}

// AttachKeyboard registers the island pill surface's keyboard handler. The
// optional router is created and owned by main; when omitted, an internal
// router is created lazily for convenience and closed with the island.
func (i *Island) AttachKeyboard(routers ...*wl.KeyboardRouter) {
	if i == nil || i.surface == nil || i.surface.Surface() == nil {
		return
	}
	var router *wl.KeyboardRouter
	owned := false
	if len(routers) > 0 {
		router = routers[0]
	} else if i.client != nil {
		created, err := wl.NewKeyboard(i.client)
		if err != nil {
			log.Printf("opill: keyboard input: %v", err)
			return
		}
		router = created
		owned = created != nil
	}
	if router == nil {
		i.mu.Lock()
		i.keyboardAttached = false
		i.mu.Unlock()
		i.keyboardFailureOnce.Do(func() {
			log.Printf("opill: keyboard unavailable; wallpaper search will ignore text input")
		})
		return
	}
	i.mu.Lock()
	i.keyboard = router
	i.ownsKeyboard = owned
	i.keyboardAttached = true
	i.mu.Unlock()
	router.On(i.surface.Surface(), i.onKey)
}

// keyboardAvailableLocked reports whether keyboard navigation and search entry
// can work, which requires an attached wl.KeyboardRouter.
func (i *Island) keyboardAvailableLocked() bool {
	return i.keyboardAttached
}

// KeyboardMode returns the last requested layer-surface keyboard mode.
func (i *Island) KeyboardMode() uint32 {
	if i == nil {
		return wl.KeyboardNone
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.keyboardMode
}

func (i *Island) reconcileKeyboardLocked(panel PanelKind) {
	i.mu.Lock()
	desired := uint32(wl.KeyboardNone)
	if panel == PanelWallpaper {
		if i.keyboardAvailableLocked() {
			desired = wl.KeyboardExclusive
		} else {
			i.keyboardFailureOnce.Do(func() {
				log.Printf("opill: keyboard unavailable; pointer-only wallpaper picker")
			})
		}
	}
	current := i.keyboardMode
	i.keyboardMode = desired
	i.mu.Unlock()
	if current == desired {
		return
	}
	if i.setKeyboardFn != nil {
		i.setKeyboardFn(desired)
		return
	}
	if i.surface != nil {
		i.surface.SetKeyboardInteractivity(desired)
	}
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
	i.mediaDeadline = time.Time{}
	i.lastMediaPaint = time.Time{}
	i.mediaFramePending = false
	i.mediaEpoch = time.Time{}
	i.scrub = mediaScrub{}
	i.position = mediaPosition{}
	i.mediaAuthoritativeGen = 0
	i.mediaAuthoritativeAt = time.Time{}
	i.mediaSettledPosGen = 0
	i.mediaSettledPosEpoch = 0
	i.mediaSettledPosAt = time.Time{}
	i.mediaTimelineRev.Add(1)
	i.artwork = nil
	i.mediaViewCompact = false
	i.mediaViewCard = false
	i.mediaText = mediaTextCache{}
	i.recordingElapsed = 0
	i.recordingElapsedKey = 0
	i.recordingElapsedKnown = false
	i.stopArm = recordingStopArm{}
	i.timerArm = timerActionArm{}
	i.lastTimerPanel = PanelNone
	i.timerViewCompact = false
	i.timerViewPanel = false
	i.timerSession++
	i.mediaCardSession++
	i.discardWallpaperLocked()
	i.notifyWallpaperDemandLocked()
	i.keyboardMode = wl.KeyboardNone
	i.keyboardAttached = false
	surface := i.surface
	pointer := i.pointer
	keyboard := i.keyboard
	ownsKeyboard := i.ownsKeyboard
	i.ownsKeyboard = false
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
	if keyboard != nil && surface != nil {
		keyboard.Forget(surface.Surface())
	}
	if ownsKeyboard && keyboard != nil {
		keyboard.Close()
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

func (i *Island) mediaDeadlineEligibleLocked() bool {
	if i.closed || i.state == nil || i.mediaDeadline.IsZero() {
		return false
	}
	if !mediaAnimationAllowed(i.state, i.closed, i.externalPacing.Load()) {
		return false
	}
	return !i.geom.Animating()
}

var bootClockNow = realBootClockNow

func realBootClockNow() (time.Duration, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return 0, err
	}
	if ts.Sec < 0 || ts.Nsec < 0 || ts.Nsec >= 1_000_000_000 {
		return 0, errors.New("opill: invalid boot clock")
	}
	if ts.Sec > math.MaxInt64/int64(time.Second) {
		return 0, errors.New("opill: boot clock overflow")
	}
	seconds := time.Duration(ts.Sec) * time.Second
	nanos := time.Duration(ts.Nsec)
	if seconds > time.Duration(math.MaxInt64)-nanos {
		return 0, errors.New("opill: boot clock overflow")
	}
	return seconds + nanos, nil
}

func recordingElapsedFor(info RecordingState) (time.Duration, bool) {
	if !info.Active || !info.StartKnown || info.StartBoot <= 0 {
		return 0, false
	}
	nowBoot, err := bootClockNow()
	if err != nil || nowBoot < 0 {
		return 0, false
	}
	if info.StartBoot > nowBoot {
		return 0, false
	}
	return nowBoot - info.StartBoot, true
}

func (i *Island) updateRecordingElapsedLocked() bool {
	prevKnown := i.recordingElapsedKnown
	prevKey := i.recordingElapsedKey
	elapsed, known := time.Duration(0), false
	if i.state != nil && i.state.Recording {
		elapsed, known = recordingElapsedFor(i.state.RecordingInfo)
	}
	key := int64(0)
	if known {
		key = recordingElapsedDisplayKey(elapsed)
	}
	i.recordingElapsed = elapsed
	i.recordingElapsedKey = key
	i.recordingElapsedKnown = known
	return prevKnown != known || (known && key != prevKey)
}

func (i *Island) recordingElapsedVisibleLocked() bool {
	return !i.closed && i.state != nil &&
		i.state.Mode == ModeClock && i.state.Panel() == PanelNone &&
		i.state.Recording && i.state.RecordingInfo.StartKnown && i.recordingElapsedKnown
}

func (i *Island) cancelStopArmLocked() {
	i.stopArm = recordingStopArm{}
}

func (i *Island) scheduleTimerLocked(now time.Time) {
	if i.closed {
		return
	}
	next, hasNext := i.state.NextExpiry()
	if i.mediaDeadlineEligibleLocked() {
		if !hasNext || i.mediaDeadline.Before(next) {
			next = i.mediaDeadline
			hasNext = true
		}
	}
	if i.recordingElapsedVisibleLocked() {
		if elapsed, ok := recordingElapsedFor(i.state.RecordingInfo); ok {
			var delay time.Duration
			if recordingElapsedDisplayKey(elapsed) != i.recordingElapsedKey {
				delay = 0
			} else {
				unit := time.Second
				if elapsed >= 100*time.Hour {
					unit = time.Hour
				}
				remainder := elapsed % unit
				if remainder < 0 {
					remainder += unit
				}
				delay = unit - remainder
				if delay <= 0 {
					delay = unit
				}
			}
			recordingNext := now.Add(delay)
			if !hasNext || recordingNext.Before(next) {
				next = recordingNext
				hasNext = true
			}
		}
	}
	if !hasNext {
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

// notifyMediaViewLocked records effective media visibility changes and wakes
// cmd/opill through a coalesced channel. It detects panel, OSD and workspace
// coverage centrally because OnPanelChange alone misses those transitions.
func (i *Island) notifyMediaViewLocked() bool {
	compact := i.state != nil && i.state.Mode == ModeMedia && i.state.Media.Visible
	card := mediaCardVisible(i.state)
	changed := compact != i.mediaViewCompact || card != i.mediaViewCard
	if !changed {
		return false
	}
	if card != i.mediaViewCard {
		i.mediaCardSession++
	}
	i.mediaViewCompact = compact
	i.mediaViewCard = card
	if i.mediaViewChanges != nil {
		select {
		case i.mediaViewChanges <- struct{}{}:
		default:
		}
	}
	return true
}

func (i *Island) notifyTimerViewLocked() bool {
	compact := i.state != nil && i.state.Mode == ModeTimer
	panel := i.state != nil && i.state.Mode == ModeExpanded && i.state.Panel() == PanelTimer
	changed := compact != i.timerViewCompact || panel != i.timerViewPanel
	if !changed {
		return false
	}
	i.timerViewCompact = compact
	i.timerViewPanel = panel
	if i.timerViewChanges != nil {
		select {
		case i.timerViewChanges <- struct{}{}:
		default:
		}
	}
	return true
}

func (i *Island) syncTimerPanelLocked(now time.Time) bool {
	panel := PanelNone
	if i.state != nil {
		panel = i.state.Panel()
	}
	if panel == i.lastTimerPanel {
		return false
	}
	prev := i.lastTimerPanel
	i.lastTimerPanel = panel
	if prev != PanelTimer && panel != PanelTimer {
		return false
	}
	i.timerSession++
	i.cancelTimerArmLocked()
	force := false
	if i.state != nil && i.state.timerDone {
		i.state.ClearTimerDone(now)
		force = true
	}
	return force
}

func (i *Island) cancelScrubCaptureLocked(now time.Time) bool {
	if !i.scrub.active && !i.scrub.pending {
		return false
	}
	wasVisible := i.state != nil && mediaCardVisible(i.state)
	i.scrub = mediaScrub{}
	if i.state != nil {
		if i.state.Panel() == PanelWallpaper {
			i.reconcileWallpaperPauseLocked(now)
		} else if i.state.Panel() != PanelNone {
			i.state.SetPanelIdlePaused(false, now)
		}
	}
	return wasVisible
}

func (i *Island) cleanupScrubLocked(now time.Time) bool {
	if i.state == nil {
		return false
	}
	generationChanged := (i.scrub.active || i.scrub.pending) && i.scrub.generation != i.state.Media.TrackGeneration
	if i.scrub.active {
		if !mediaCardVisible(i.state) || !i.state.Media.Visible || !mediaSeekEnabled(i.state.Media) ||
			generationChanged || i.scrub.length != i.state.Media.Length {
			return i.cancelScrubCaptureLocked(now)
		}
	}
	if i.scrub.pending {
		if generationChanged || !i.state.Media.Visible || !mediaSeekEnabled(i.state.Media) ||
			i.scrub.length != i.state.Media.Length {
			return i.cancelScrubCaptureLocked(now)
		}
	}
	return false
}

func (i *Island) finishUpdateLocked(now time.Time, force bool) islandAction {
	if i.state != nil {
		prevMode, prevPanel := i.state.Mode, i.state.Panel()
		i.state.Tick(now)
		if i.state.Mode != prevMode || i.state.Panel() != prevPanel {
			force = true
		}
		if i.syncTimerPanelLocked(now) {
			force = true
		}
		if i.timerArm.active && (i.state.Mode != ModeExpanded || i.state.Panel() != PanelTimer) {
			i.cancelTimerArmLocked()
		}
		elapsedChanged := i.updateRecordingElapsedLocked()
		if elapsedChanged && i.recordingElapsedVisibleLocked() {
			force = true
		}
	}
	i.syncWallpaperPanelLocked()
	i.reconcileWallpaperPauseLocked(now)
	wallWas, wallActive := false, false
	if i.wallpaper != nil {
		wallWas, wallActive = i.wallpaper.stepAnimation(now)
	}
	status := CompactStatus{}
	if i.state != nil {
		status = CompactStatus{
			Recording:    i.state.Recording,
			ElapsedKnown: i.state.Recording && i.recordingElapsedKnown,
			ElapsedHour:  i.recordingElapsed >= time.Hour,
		}
	}
	pillMoved := i.geom.SetTargetPanelStatus(i.state.Mode, i.state.Panel(), len(i.state.Workspaces), status, now)
	wsMoved := false
	if i.state.Mode == ModeWorkspace {
		wsMoved = i.geom.SetWorkspaces(i.state.Workspaces, now)
	} else {
		i.geom.SetWorkspacesAnimated(i.state.Workspaces, false, now)
	}
	if pillMoved || (i.stopArm.active && i.state != nil &&
		(i.state.Mode != i.stopArm.mode || i.state.Panel() != i.stopArm.panel)) {
		i.geomEpoch++
		i.cancelStopArmLocked()
		i.cancelTimerArmLocked()
	}
	if i.stopArm.active && i.state != nil {
		info := i.state.RecordingInfo
		if !i.state.Recording || info.PID != i.stopArm.pid || info.StartTicks != i.stopArm.startTicks {
			i.cancelStopArmLocked()
		}
	}
	animating := i.geom.StepAt(now)
	syncTier := i.resolveTierLocked(animating)
	i.notifyMediaViewLocked()
	i.notifyTimerViewLocked()
	i.notifyWallpaperDemandLocked()
	scrubChanged := i.cleanupScrubLocked(now)

	allowed := mediaAnimationAllowed(i.state, i.closed, i.externalPacing.Load())
	if !allowed {
		i.mediaDeadline = time.Time{}
		i.mediaFramePending = false
		i.mediaEpoch = time.Time{}
		i.lastMediaPaint = time.Time{}
	} else {
		if i.mediaEpoch.IsZero() {
			i.mediaEpoch = now
		}
		if animating || i.geom.Animating() {
			i.mediaDeadline = time.Time{}
		}
	}
	i.scheduleTimerLocked(now)
	return islandAction{
		invalidate: force || pillMoved || wsMoved || syncTier || scrubChanged || wallWas || wallActive,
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
			i.reconcileKeyboardLocked(PanelNone)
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
				i.reconcileKeyboardLocked(desired)
				return prev, desired, false
			}
			i.showCatcher()
		} else if catcher != nil && !catcherShown {
			i.showCatcher()
		}
		i.reconcileKeyboardLocked(desired)
		return prev, desired, false
	}
	next = desired

	switch {
	case prev == PanelNone && desired != PanelNone:
		if !i.setPillLayer(wl.LayerOverlay, true) {
			i.reconcileKeyboardLocked(desired)
			i.mu.Lock()
			i.appliedPanel = desired
			i.mu.Unlock()
			return prev, next, true
		}
		i.showCatcher()
		i.reconcileKeyboardLocked(desired)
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
				i.reconcileKeyboardLocked(desired)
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
		i.reconcileKeyboardLocked(desired)
		i.mu.Lock()
		i.appliedPanel = desired
		i.mu.Unlock()
		return prev, next, true

	case prev != PanelNone && desired == PanelNone:
		i.reconcileKeyboardLocked(PanelNone)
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
	mediaExpired := !i.mediaDeadline.IsZero() && !now.Before(i.mediaDeadline)
	eligible := false
	if mediaExpired {
		i.mediaDeadline = time.Time{}
		eligible = mediaAnimationAllowed(i.state, i.closed, i.externalPacing.Load()) && !i.geom.Animating()
	}
	action := i.finishUpdateLocked(now, mediaExpired && eligible)
	i.mu.Unlock()
	i.applyAction(action)
}

// Refresh forces a repaint at now while the resting clock or Date/Info media
// fallback is visible, used by minute-boundary clock updates. A covering hold
// keeps Refresh silent; an expired hold still repaints through the geometry
// change detected below.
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
	dateInfoFallback := i.state.Mode == ModeExpanded && i.state.Panel() == PanelMedia && !i.state.Media.Visible
	force := i.state.Mode == ModeClock || dateInfoFallback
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
	oldMedia := i.state.Media
	changed := i.state.SetMedia(media, now)
	if changed {
		switch {
		case oldMedia.TrackGeneration != media.TrackGeneration || !media.Visible:
			// New track, replaced owner or player disappearance: cancel any
			// active capture (restoring panel idle expiry) and clear prior
			// timeline/scrub state and stale artwork immediately.
			i.cancelScrubCaptureLocked(now)
			i.position = mediaPosition{}
			i.positionStamp = now
			i.mediaAuthoritativeGen = 0
			i.mediaAuthoritativeAt = time.Time{}
			i.mediaSettledPosGen = 0
			i.mediaSettledPosEpoch = 0
			i.mediaSettledPosAt = time.Time{}
			i.mediaTimelineRev.Add(1)
			i.artwork = nil
		case oldMedia.Playing != media.Playing || oldMedia.Paused != media.Paused ||
			mediaRate(oldMedia.Rate) != mediaRate(media.Rate) || oldMedia.Length != media.Length:
			// Playback, rate or length change: rebase the anchor using the
			// previous status/rate at now before the new snapshot takes effect.
			if i.position.known && i.position.generation == media.TrackGeneration {
				resolved := i.position.elapsed(now, oldMedia.Playing && !oldMedia.Paused, oldMedia.Rate, oldMedia.Length)
				if media.Length > 0 && resolved > media.Length {
					resolved = media.Length
				}
				i.position.position = resolved
				i.position.sampledAt = now
				i.position.generation = media.TrackGeneration
				i.positionStamp = now
			}
			i.mediaTimelineRev.Add(1)
		}
	}
	force := oldMode != i.state.Mode ||
		(changed && mediaInvalidationNeeded(oldMedia, media, i.state.Mode, i.state.Panel()))
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// selectCompactPreferenceLocked applies one directional preference choice and
// returns whether it was accepted plus whether the visible mode changed. State
// selection and geometry reconciliation stay inside the caller's lock.
func (i *Island) selectCompactPreferenceLocked(mode Mode, now time.Time) (accepted, changed bool) {
	if i == nil || i.closed || i.state == nil {
		return false, false
	}
	oldMode := i.state.Mode
	accepted, _ = i.state.SelectCompact(mode, now)
	return accepted, i.state.Mode != oldMode
}

// SelectCompactMode is the public IPC entry point for choosing the compact
// resting Clock or Media view. Hidden preference updates run the normal update
// path while preserving any covering panel, OSD or workspace hold.
func (i *Island) SelectCompactMode(mode Mode, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	accepted, changed := i.selectCompactPreferenceLocked(mode, now)
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
	return accepted
}

// SetRecording installs one recording observation. Compact recording shows a
// status dot; the expanded panel ignores recording changes without repainting.
func (i *Island) SetRecording(info RecordingState, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false
	}
	i.state.Tick(now)
	changed := i.state.SetRecording(info, now)
	force := changed && i.state.Mode != ModeExpanded
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

func (i *Island) syncExpiredTimerPanelLocked(now time.Time) bool {
	if i.state == nil {
		return false
	}
	prevMode, prevPanel := i.state.Mode, i.state.Panel()
	i.state.Tick(now)
	changed := i.state.Mode != prevMode || i.state.Panel() != prevPanel
	if i.syncTimerPanelLocked(now) {
		changed = true
	}
	return changed
}

// SetTimer installs one countdown snapshot from the timer coordinator. Repaints
// only when the timer is effectively visible (including the compact completion
// cue); hidden updates stay stored without forcing a frame.
func (i *Island) SetTimer(info TimerInfo, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	expired := i.syncExpiredTimerPanelLocked(now)
	oldMode := i.state.Mode
	changed := i.state.SetTimer(info, now)
	force := expired || (changed && (i.timerUiVisibleLocked() || oldMode == ModeTimer))
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// CompleteTimer latches one finished countdown and clears the active readout.
func (i *Island) CompleteTimer(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	changed, action := i.completeTimerLocked(i.state.Timer.Generation, now)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// CompleteTimerGeneration latches one finished countdown with an explicit
// coordinator lifecycle generation.
func (i *Island) CompleteTimerGeneration(generation uint64, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	changed, action := i.completeTimerLocked(generation, now)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

func (i *Island) completeTimerLocked(generation uint64, now time.Time) (bool, islandAction) {
	expired := i.syncExpiredTimerPanelLocked(now)
	changed := i.state.CompleteTimerGeneration(generation, now)
	force := expired || (changed && i.timerUiVisibleLocked())
	return changed, i.finishUpdateLocked(now, force)
}

// ClearTimerDone acknowledges and clears the latched completion cue.
func (i *Island) ClearTimerDone(now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	expired := i.syncExpiredTimerPanelLocked(now)
	changed := i.state.ClearTimerDone(now)
	force := expired || (changed && i.timerUiVisibleLocked())
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// TimerSnapshot returns the latest countdown snapshot and completion latch.
func (i *Island) TimerSnapshot() (TimerInfo, bool) {
	if i == nil {
		return TimerInfo{}, false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state == nil {
		return TimerInfo{}, false
	}
	return i.state.Timer, i.state.TimerDone()
}

// TimerDone reports whether the completion cue is currently latched.
func (i *Island) TimerDone() bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state != nil && i.state.TimerDone()
}

func (i *Island) timerUiVisibleLocked() bool {
	if i.state == nil || i.closed {
		return false
	}
	switch i.state.Mode {
	case ModeTimer:
		return true
	case ModeExpanded:
		return i.state.Panel() == PanelTimer
	case ModeClock, ModeMedia:
		return i.state.Panel() == PanelNone
	default:
		return false
	}
}

// TimerVisible reports whether the running timer is effectively visible either
// as the compact Timer pill or as an uncovered Timer control card.
func (i *Island) TimerVisible() bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed || i.state == nil {
		return false
	}
	return i.timerVisibleLocked()
}

func (i *Island) timerVisibleLocked() bool {
	if i.state == nil {
		return false
	}
	return i.state.Mode == ModeTimer ||
		(i.state.Mode == ModeExpanded && i.state.Panel() == PanelTimer)
}

// TimerVisibleOnSelect reports whether selecting compact Timer right now would
// leave the running countdown visible after that selection.
func (i *Island) TimerVisibleOnSelect() bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed || i.state == nil {
		return false
	}
	if i.state.osdActive {
		return false
	}
	if i.state.panel != PanelNone {
		return i.state.panel == PanelTimer
	}
	return !i.state.workspaceActive
}

// TimerViewChanges is a coalesced wake channel signaled when effective compact
// or Timer-card visibility changes, so the timer coordinator re-arms between
// per-second and completion-only wakes.
func (i *Island) TimerViewChanges() <-chan struct{} {
	if i == nil {
		return nil
	}
	return i.timerViewChanges
}

// TimerPanelSession returns the current Timer panel session token and whether
// the Timer panel is open at the island's current time. Pointer intents carry
// this token to reject stale queued actions after close, expiry, switch or
// reopen.
func (i *Island) TimerPanelSession() (uint64, bool) {
	if i == nil {
		return 0, false
	}
	return i.TimerPanelSessionAt(i.currentTime())
}

// TimerPanelSessionAt returns the current Timer panel session token and whether
// the Timer panel is open and unexpired at now. If PanelTimer has reached its
// inactivity deadline at now, it expires and reconciles the panel first so
// queued intents cannot act on an expired session.
func (i *Island) TimerPanelSessionAt(now time.Time) (uint64, bool) {
	if i == nil {
		return 0, false
	}
	i.mu.Lock()
	if i.closed || i.state == nil || i.state.Panel() != PanelTimer {
		i.mu.Unlock()
		return 0, false
	}
	if i.timerPanelExpiredAtLocked(now) {
		expired := i.syncExpiredTimerPanelLocked(now)
		action := i.finishUpdateLocked(now, expired)
		i.mu.Unlock()
		i.applyAction(action)
		return 0, false
	}
	session := i.timerSession
	i.mu.Unlock()
	return session, true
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
	expired := i.syncExpiredTimerPanelLocked(now)
	previous := i.state.Panel()
	next := i.state.SetPanel(kind, now)
	action := i.finishUpdateLocked(now, expired || previous != next)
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
	expired := i.syncExpiredTimerPanelLocked(now)
	current := i.state.Panel()
	opening := kind != PanelNone && current != kind
	if opening && !i.panelEnabled(kind) {
		if expired {
			action := i.finishUpdateLocked(now, true)
			i.mu.Unlock()
			i.applyAction(action)
			return current
		}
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
	expired := i.syncExpiredTimerPanelLocked(now)
	changed := i.state.TouchPanel(now)
	action := i.finishUpdateLocked(now, expired)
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
	expired := i.syncExpiredTimerPanelLocked(now)
	changed := i.state.SetPanelIdlePaused(paused, now)
	action := i.finishUpdateLocked(now, expired)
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
	expired := i.syncExpiredTimerPanelLocked(now)
	defaultPanel := PanelMedia
	if i.state.TimerSelected() || i.state.Mode == ModeTimer {
		defaultPanel = PanelTimer
	}
	if i.state.Panel() == PanelNone && !i.panelEnabled(defaultPanel) {
		if expired {
			action := i.finishUpdateLocked(now, true)
			i.mu.Unlock()
			i.applyAction(action)
			return false
		}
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
	expired := i.syncExpiredTimerPanelLocked(now)
	defaultPanel := PanelMedia
	if i.state.TimerSelected() || i.state.Mode == ModeTimer {
		defaultPanel = PanelTimer
	}
	if expanded && i.state.Panel() == PanelNone && !i.panelEnabled(defaultPanel) {
		if expired {
			action := i.finishUpdateLocked(now, true)
			i.mu.Unlock()
			i.applyAction(action)
			return false
		}
		i.mu.Unlock()
		return false
	}
	wasExpanded := i.state.Expanded()
	nowExpanded := i.state.SetExpanded(expanded, now)
	action := i.finishUpdateLocked(now, expired || wasExpanded != nowExpanded)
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

// MediaView reports which media presentations are effectively visible.
type MediaView struct {
	Compact bool
	Card    bool
}

// MediaView returns the effective compact/card media visibility.
func (i *Island) MediaView() MediaView {
	if i == nil {
		return MediaView{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return MediaView{Compact: i.mediaViewCompact, Card: i.mediaViewCard}
}

// MediaViewChanges is a coalesced wake channel signaled when effective compact
// or media-card visibility changes, including OSD/workspace coverage and
// restoration. Receivers re-query MediaView().
func (i *Island) MediaViewChanges() <-chan struct{} {
	if i == nil {
		return nil
	}
	return i.mediaViewChanges
}

// MediaCardSession returns the coalesced timeline visibility session. It
// increments whenever the media card becomes effectively visible or hidden.
func (i *Island) MediaCardSession() uint64 {
	if i == nil {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.mediaCardSession
}

// MediaGeneration returns the currently displayed selected-track generation.
func (i *Island) MediaGeneration() uint64 {
	if i == nil {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state == nil {
		return 0
	}
	return i.state.Media.TrackGeneration
}

// PositionSyncState returns the validation token for a timeline read started
// at requestStart. A read is still useful only when cardVisible is true, the
// generation and visibility session still match, and requestStart is not
// before the persisted position stamp.
func (i *Island) PositionSyncState() (generation, session uint64, cardVisible bool, stamp time.Time) {
	if i == nil {
		return 0, 0, false, time.Time{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state == nil || i.closed {
		return 0, 0, false, time.Time{}
	}
	return i.state.Media.TrackGeneration, i.mediaCardSession, mediaCardVisible(i.state), i.positionStamp
}

// MediaTimelineRev returns the monotonic counter incremented on every
// timeline-affecting mutation (track/playback/rate/length change, Position()
// refresh, Seeked signal, or seek completion) so queued seeks can detect
// same-epoch anchor staleness.
func (i *Island) MediaTimelineRev() uint64 {
	if i == nil {
		return 0
	}
	return i.mediaTimelineRev.Load()
}

// MediaPositionAnchor returns a lock-safe snapshot of the current timeline
// anchor and its playback metadata for seek dispatch.
func (i *Island) MediaPositionAnchor() MediaAnchor {
	if i == nil {
		return MediaAnchor{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.state == nil {
		return MediaAnchor{}
	}
	media := i.state.Media
	anchor := MediaAnchor{
		Generation:  media.TrackGeneration,
		TimelineRev: i.mediaTimelineRev.Load(),
		Playing:     media.Playing && !media.Paused,
		Rate:        mediaRate(media.Rate),
		Length:      media.Length,
	}
	if i.position.known && i.position.generation == media.TrackGeneration {
		anchor.Position = i.position.position
		anchor.SampledAt = i.position.sampledAt
		anchor.Known = true
		anchor.SeekEpoch = i.position.seekEpoch
	}
	return anchor
}

func mediaSecondChanged(oldKnown bool, oldElapsed time.Duration, newKnown bool, newElapsed time.Duration) bool {
	if oldKnown != newKnown {
		return true
	}
	if !newKnown {
		return false
	}
	return oldElapsed/time.Second != newElapsed/time.Second
}

func (i *Island) mediaTimelineRepaintNeededLocked(length time.Duration, oldKnown bool, oldElapsed time.Duration, newKnown bool, newElapsed time.Duration) bool {
	scale := i.paintScale
	if scale < 1 {
		scale = 1
	}
	return mediaTimelineRepaintNeeded(i.faces, scale, length, oldKnown, oldElapsed, newKnown, newElapsed)
}

// ApplyMediaPosition accepts an asynchronous Position() result only when its
// track generation and visibility session still match, it was started after
// the latest seek/anchor mutation, and its seekEpoch is not behind the
// currently installed anchor. It records settled (even) position samples so
// delayed provisional seek completions cannot overwrite fresher player reads,
// and repaints only when the displayed second or rendered fill width changes.
func (i *Island) ApplyMediaPosition(position time.Duration, generation, session, seekEpoch uint64, startedAt, sampledAt, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	if !mediaCardVisible(i.state) || i.state.Media.TrackGeneration != generation ||
		i.mediaCardSession != session || startedAt.Before(i.positionStamp) ||
		(i.position.known && i.position.generation == generation && seekEpoch < i.position.seekEpoch) ||
		i.scrub.active || i.scrub.pending {
		i.mu.Unlock()
		return false
	}
	media := i.state.Media
	if position < 0 {
		position = 0
	}
	if media.Length > 0 && position > media.Length {
		position = media.Length
	}
	playing := media.Playing && !media.Paused
	oldKnown := i.position.known && i.position.generation == generation
	var oldElapsed time.Duration
	if oldKnown {
		oldElapsed = i.position.elapsed(now, playing, media.Rate, media.Length)
	}
	if sampledAt.IsZero() {
		sampledAt = now
	}
	if seekEpoch%2 == 0 && (i.mediaSettledPosGen != generation || seekEpoch > i.mediaSettledPosEpoch ||
		(seekEpoch == i.mediaSettledPosEpoch && !startedAt.Before(i.mediaSettledPosAt))) {
		i.mediaSettledPosGen = generation
		i.mediaSettledPosEpoch = seekEpoch
		i.mediaSettledPosAt = startedAt
	}
	i.position = mediaPosition{
		generation: generation,
		position:   position,
		sampledAt:  sampledAt,
		known:      true,
		seekEpoch:  seekEpoch,
	}
	i.positionStamp = now
	i.mediaTimelineRev.Add(1)
	newElapsed := i.position.elapsed(now, playing, media.Rate, media.Length)
	force := i.mediaTimelineRepaintNeededLocked(media.Length, oldKnown, oldElapsed, true, newElapsed)
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// ApplyMediaInteraction clears a manual Clock preference after one successful
// manual media action (previous/next or seek) when it still targets the selected
// generation and was issued at or after the latest preference. It reports
// whether the visible mode changed.
func (i *Island) ApplyMediaInteraction(generation uint64, issuedAt, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	oldMode := i.state.Mode
	oldPanel := i.state.Panel()
	i.state.Tick(now)
	expired := i.state.Mode != oldMode || i.state.Panel() != oldPanel
	changed := i.state.MediaInteractedAt(generation, issuedAt, now)
	if !changed && !expired {
		i.mu.Unlock()
		return false
	}
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
	return changed
}

// ApplyMediaSeeked consumes an MPRIS Seeked position and signal timestamp
// directly, installing it as the timeline anchor, recording the latest
// authoritative signal timestamp for this track generation, and ending any
// scrub preview on the same track.
func (i *Island) ApplyMediaSeeked(generation uint64, position time.Duration, at, now time.Time) bool {
	return i.ApplyMediaSeekedWithIntent(generation, position, at, at, now)
}

// ApplyMediaSeekedWithIntent consumes an MPRIS Seeked position using at for
// timeline ordering and intentAt for Clock-preference correlation so an older
// local seek's Seeked echo cannot undo a newer Clock choice while external
// seeks still switch to Media.
func (i *Island) ApplyMediaSeekedWithIntent(generation uint64, position time.Duration, at, intentAt, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil || i.state.Media.TrackGeneration != generation {
		i.mu.Unlock()
		return false
	}
	media := i.state.Media
	if position < 0 {
		position = 0
	}
	if media.Length > 0 && position > media.Length {
		position = media.Length
	}
	playing := media.Playing && !media.Paused
	oldKnown := i.position.known && i.position.generation == generation
	var oldElapsed time.Duration
	if oldKnown {
		oldElapsed = i.position.elapsed(now, playing, media.Rate, media.Length)
	}
	if at.IsZero() {
		at = now
	}
	if intentAt.IsZero() {
		intentAt = at
	}
	hadPreview := (i.scrub.active || i.scrub.pending) && i.scrub.generation == generation
	if hadPreview {
		i.cancelScrubCaptureLocked(now)
	}
	freshAuthoritative := i.mediaAuthoritativeGen != generation || at.After(i.mediaAuthoritativeAt)
	preferenceChanged := false
	if freshAuthoritative {
		i.mediaAuthoritativeGen = generation
		i.mediaAuthoritativeAt = at
		preferenceChanged = i.state.MediaInteractedAt(generation, intentAt, now)
	}
	i.position = mediaPosition{
		generation: generation,
		position:   position,
		sampledAt:  at,
		known:      true,
		seekEpoch:  0,
	}
	i.positionStamp = now
	i.mediaTimelineRev.Add(1)
	newElapsed := i.position.elapsed(now, playing, media.Rate, media.Length)
	force := preferenceChanged || (mediaCardVisible(i.state) &&
		(hadPreview || i.mediaTimelineRepaintNeededLocked(media.Length, oldKnown, oldElapsed, true, newElapsed)))
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// CompleteMediaSeek clears a scrub preview only when its seekOpID matches and
// establishes a provisional target anchor tagged with seekEpoch unless a newer
// authoritative Seeked or fresher settled Position() sample already reflects
// this or a later seek epoch.
func (i *Island) CompleteMediaSeek(generation, seekOpID, seekEpoch uint64, target time.Duration, hasTarget bool, dispatchedAt, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	media := i.state.Media
	if generation != media.TrackGeneration {
		if (i.scrub.pending || i.scrub.active) && i.scrub.generation == generation && i.scrub.seekOpID == seekOpID {
			i.cancelScrubCaptureLocked(now)
			action := i.finishUpdateLocked(now, false)
			i.mu.Unlock()
			i.applyAction(action)
			return false
		}
		i.mu.Unlock()
		return false
	}
	previewMatch := (i.scrub.pending || i.scrub.active) &&
		i.scrub.generation == generation && i.scrub.seekOpID == seekOpID
	if !previewMatch && !hasTarget {
		i.mu.Unlock()
		return false
	}
	applyTarget := hasTarget
	if applyTarget && !dispatchedAt.IsZero() &&
		i.mediaAuthoritativeGen == generation && !i.mediaAuthoritativeAt.IsZero() &&
		!i.mediaAuthoritativeAt.Before(dispatchedAt) {
		// An authoritative MPRIS Seeked arrived at or after this seek was
		// dispatched (even if playback rebased or Position() refreshed since);
		// keep the current anchor rather than overwriting with a stale target.
		applyTarget = false
	}
	if applyTarget && i.mediaSettledPosGen == generation &&
		(i.mediaSettledPosEpoch > seekEpoch ||
			(seekEpoch > 0 && i.mediaSettledPosEpoch == seekEpoch) ||
			(seekEpoch == 0 && !dispatchedAt.IsZero() && !i.mediaSettledPosAt.IsZero() && !i.mediaSettledPosAt.Before(dispatchedAt))) {
		// A settled Position() sample started after this seek (or a later seek)
		// finished; keep the real player read instead of overwriting with a
		// delayed provisional target.
		applyTarget = false
	}
	if applyTarget && i.position.known && i.position.generation == generation && i.position.seekEpoch > seekEpoch {
		applyTarget = false
	}
	playing := media.Playing && !media.Paused
	oldKnown := i.position.known && i.position.generation == generation
	var oldElapsed time.Duration
	if oldKnown {
		oldElapsed = i.position.elapsed(now, playing, media.Rate, media.Length)
	}
	if previewMatch {
		i.cancelScrubCaptureLocked(now)
	}
	if applyTarget {
		if target < 0 {
			target = 0
		}
		if media.Length > 0 && target > media.Length {
			target = media.Length
		}
		i.position = mediaPosition{
			generation: generation,
			position:   target,
			sampledAt:  now,
			known:      true,
			seekEpoch:  seekEpoch,
		}
		if seekEpoch == 0 {
			stamp := dispatchedAt
			if stamp.IsZero() {
				stamp = now
			}
			if stamp.After(i.positionStamp) {
				i.positionStamp = stamp
			}
		}
		i.mediaTimelineRev.Add(1)
	}
	newElapsed := oldElapsed
	newKnown := oldKnown
	if applyTarget {
		newKnown = true
		newElapsed = i.position.elapsed(now, playing, media.Rate, media.Length)
	}
	force := mediaCardVisible(i.state) &&
		(previewMatch || i.mediaTimelineRepaintNeededLocked(media.Length, oldKnown, oldElapsed, newKnown, newElapsed))
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
}

// FailMediaSeek discards a matching scrub preview without changing the prior
// anchor. It reports whether a fresh position read should be queued because
// the card is still visible.
func (i *Island) FailMediaSeek(generation, seekOpID uint64, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	matched := (i.scrub.pending || i.scrub.active) &&
		i.scrub.generation == generation && i.scrub.seekOpID == seekOpID
	visible := mediaCardVisible(i.state)
	if matched {
		i.cancelScrubCaptureLocked(now)
	}
	force := matched && visible
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return matched && visible
}

// SetArtwork installs an immutable prepared cover. It repaints only while
// media artwork is currently visible; hidden covers are retained silently.
func (i *Island) SetArtwork(art *Artwork, now time.Time) bool {
	if i == nil {
		return false
	}
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return false
	}
	if i.artwork == art {
		i.mu.Unlock()
		return false
	}
	i.artwork = art
	force := mediaArtworkVisible(i.state)
	action := i.finishUpdateLocked(now, force)
	i.mu.Unlock()
	i.applyAction(action)
	return true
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
	wallWas, wallActive := false, false
	if i.wallpaper != nil {
		wallWas, wallActive = i.wallpaper.stepAnimation(now)
	}
	syncTier := i.resolveTierLocked(animating)
	i.notifyWallpaperDemandLocked()
	action := islandAction{
		invalidate: animating || wasAnimating || wallWas || wallActive || syncTier,
		syncTier:   syncTier,
	}
	i.mu.Unlock()
	i.applyAction(action)
	return animating || wallActive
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
	if i.geom.Animating() {
		return true
	}
	return i.wallpaper != nil && i.wallpaper.animation.active
}

// SetExternalPacing disables compositor OnFrame auto-stepping so -bench-morph
// drives animation pacing from a single synthetic clock. It also clears any
// media animation deadline so synthetic benchmarks arm no EQ timer.
func (i *Island) SetExternalPacing(enabled bool) {
	if i == nil {
		return
	}
	i.externalPacing.Store(enabled)
	i.mu.Lock()
	if enabled {
		i.mediaDeadline = time.Time{}
		i.mediaFramePending = false
		i.mediaEpoch = time.Time{}
		i.lastMediaPaint = time.Time{}
		if !i.closed && i.state != nil {
			i.scheduleTimerLocked(i.currentTime())
		}
	} else if !i.closed && i.state != nil {
		i.scheduleTimerLocked(i.currentTime())
	}
	i.mu.Unlock()
}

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

func (i *Island) resolvedMediaPositionLocked(now time.Time) (time.Duration, bool) {
	if i.state == nil || !i.state.Media.Visible {
		return 0, false
	}
	if i.scrub.active || i.scrub.pending {
		return i.scrub.elapsed, true
	}
	if i.position.known && i.position.generation == i.state.Media.TrackGeneration {
		media := i.state.Media
		return i.position.elapsed(now, media.Playing && !media.Paused, media.Rate, media.Length), true
	}
	return 0, false
}

func (i *Island) currentTime() time.Time {
	if i.nowFn != nil {
		return i.nowFn()
	}
	return time.Now()
}

func pillShellEqual(a, b Geometry) bool {
	return a.W == b.W && a.H == b.H && a.Radius == b.Radius &&
		a.Mode == b.Mode && a.Panel == b.Panel &&
		a.from == b.from && a.to == b.to
}

func (i *Island) draw(pixels []byte, width, height, stride, scale int32) {
	measuring := i.measure.Load()
	var started time.Time
	if measuring {
		started = time.Now()
	}
	i.mu.Lock()
	now := i.currentTime()
	if !i.externalPacing.Load() {
		i.geom.StepAt(now)
	}
	if i.state != nil {
		if i.updateRecordingElapsedLocked() {
			if i.state.Mode == ModeClock && i.state.Panel() == PanelNone {
				status := CompactStatus{
					Recording:    i.state.Recording,
					ElapsedKnown: i.state.Recording && i.recordingElapsedKnown,
					ElapsedHour:  i.recordingElapsed >= time.Hour,
				}
				if i.geom.SetTargetPanelStatus(i.state.Mode, i.state.Panel(), len(i.state.Workspaces), status, now) && !i.externalPacing.Load() {
					i.geom.StepAt(now)
				}
			}
			i.scheduleTimerLocked(now)
		}
	}
	if !i.externalPacing.Load() && i.wallpaper != nil {
		i.wallpaper.stepAnimation(now)
	}
	// Snapshot the exact geometry painted into this buffer so blurRegion and
	// inputRegion (which run immediately afterward under the same WlLock in
	// LayerSurface.paint) commit regions for this exact frame. Only pill-shell
	// or surface-buffer changes advance geomEpoch and disarm a pending dot
	// press; hidden workspace snapshots must not cancel a valid Clock-dot stop.
	shellChanged := !pillShellEqual(*i.geom, i.paintedGeom) ||
		i.paintedWidth != width || i.paintedHeight != height || i.paintScale != scale
	if shellChanged {
		i.geomEpoch++
		i.cancelStopArmLocked()
	}
	i.paintedGeom = *i.geom
	i.paintedWidth = width
	i.paintedHeight = height
	i.paintScale = scale
	var wallpaperFrameValue wallpaperFrame
	if i.wallpaper != nil && i.state != nil && i.state.Panel() == PanelWallpaper {
		operationScale := scale
		if operationScale < 1 {
			operationScale = 1
		}
		surfaceLogical := float64(width) / float64(operationScale)
		layout := layoutWallpaperPill(wallpaperTargetWidth(surfaceLogical))
		i.wallpaper.updateCaptions(i.faces, operationScale,
			int32(math.Round(layout.focalW)), int32(math.Round(float64(theme.IslandWallpaperSideWidth))))
		wallpaperFrameValue = i.wallpaper.snapshot(now, operationScale, i.wallpaper.searching, "")
		wallpaperFrameValue.Visible = i.wallpaperEffectivelyVisibleLocked()
		wallpaperFrameValue.Keyboard = i.keyboardAvailableLocked()
	}
	i.notifyWallpaperDemandLocked()
	mediaPosition, mediaPositionKnown := i.resolvedMediaPositionLocked(now)
	var eqTime time.Duration
	if !i.mediaEpoch.IsZero() {
		eqTime = eqElapsed(i.mediaEpoch, now)
	}
	recordingPID, recordingStartTicks := 0, uint64(0)
	if i.state.Recording {
		recordingPID = i.state.RecordingInfo.PID
		recordingStartTicks = i.state.RecordingInfo.StartTicks
	}
	recordingElapsed, recordingElapsedKnown := time.Duration(0), false
	if i.state.Recording && i.recordingElapsedKnown {
		recordingElapsed = i.recordingElapsed
		recordingElapsedKnown = true
	}
	frame := Frame{
		Mode:                  i.state.Mode,
		Panel:                 i.state.Panel(),
		Now:                   now,
		Recording:             i.state.Recording,
		RecordingPID:          recordingPID,
		RecordingStartTicks:   recordingStartTicks,
		RecordingElapsed:      recordingElapsed,
		RecordingElapsedKnown: recordingElapsedKnown,
		OSD:                   i.state.OSD,
		Workspaces:            i.state.Workspaces,
		WorkspaceDots:         i.paintedGeom.WorkspaceDots,
		WorkspaceDotCount:     i.paintedGeom.WorkspaceDotCount,
		WorkspaceSelected:     i.paintedGeom.WorkspaceSelected,
		WorkspaceWindow:       i.paintedGeom.WorkspaceWindow,
		Media:                 i.state.Media,
		Timer:                 i.state.Timer,
		TimerDone:             i.state.TimerDone(),
		Artwork:               i.artwork,
		EQElapsed:             eqTime,
		MediaPosition:         mediaPosition,
		MediaPosKnown:         mediaPositionKnown,
		MediaScrubbing:        i.scrub.active || i.scrub.pending,
		Hover:                 i.hover,
		PillW:                 i.paintedGeom.W,
		PillH:                 i.paintedGeom.H,
		PillRadius:            i.paintedGeom.Radius,
		Wallpaper:             wallpaperFrameValue,
	}
	i.prepareFrameTextLocked(&frame, width, scale)
	hits := Draw(pixels, width, height, stride, scale, frame, i.faces)
	prevHits := i.hits
	i.hits = hits
	if prevHits.HasRecording != hits.HasRecording ||
		prevHits.Recording != hits.Recording ||
		prevHits.RecordingPID != hits.RecordingPID ||
		prevHits.RecordingStartTicks != hits.RecordingStartTicks ||
		prevHits.Mode != hits.Mode ||
		prevHits.Panel != hits.Panel {
		if !shellChanged {
			i.geomEpoch++
		}
		i.cancelStopArmLocked()
		i.cancelTimerArmLocked()
	}
	timerHitsChanged := prevHits.TimerPanel != hits.TimerPanel ||
		prevHits.TimerPreset5 != hits.TimerPreset5 ||
		prevHits.TimerPreset15 != hits.TimerPreset15 ||
		prevHits.TimerPreset25 != hits.TimerPreset25 ||
		prevHits.TimerPrimary != hits.TimerPrimary ||
		prevHits.TimerPrimaryResume != hits.TimerPrimaryResume ||
		prevHits.TimerCancel != hits.TimerCancel
	if timerHitsChanged {
		if !shellChanged {
			i.geomEpoch++
		}
		i.cancelTimerArmLocked()
	}
	if mediaAnimationAllowed(i.state, i.closed, i.externalPacing.Load()) {
		i.lastMediaPaint = now
		i.mediaFramePending = true
		if !i.mediaDeadline.IsZero() {
			i.mediaDeadline = time.Time{}
			i.scheduleTimerLocked(now)
		}
	}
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
	now := i.currentTime()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	wasAnimating := i.geom.Animating()
	animating := i.geom.StepAt(now)
	wallWas, wallActive := false, false
	if i.wallpaper != nil {
		wallWas, wallActive = i.wallpaper.stepAnimation(now)
	}
	syncTier := i.resolveTierLocked(animating)
	i.notifyWallpaperDemandLocked()
	action := islandAction{
		invalidate: animating || wasAnimating || wallWas || wallActive || syncTier,
		syncTier:   syncTier,
	}
	allowed := mediaAnimationAllowed(i.state, i.closed, i.externalPacing.Load())
	switch {
	case !allowed:
		i.mediaDeadline = time.Time{}
		i.mediaFramePending = false
		i.lastMediaPaint = time.Time{}
	case animating || wasAnimating || syncTier:
		i.mediaDeadline = time.Time{}
	case i.mediaFramePending:
		// Arm a single equalizer interval from the latest media paint. Even if
		// LayerSurface painted dirty content right before invoking the prior
		// callback (so lastMediaPaint is now), target is one interval ahead and
		// no immediate repaint fires; if LayerSurface destroyed a prior callback
		// on buffer release, the surviving callback still arms the next step.
		i.mediaFramePending = false
		target := i.lastMediaPaint.Add(theme.IslandEQInterval)
		if i.lastMediaPaint.IsZero() || !now.Before(target) {
			i.mediaDeadline = time.Time{}
			action.invalidate = true
		} else {
			i.mediaDeadline = target
		}
	}
	i.scheduleTimerLocked(now)
	i.mu.Unlock()
	i.applyAction(action)
}

func (i *Island) mediaCardHitsActiveLocked() bool {
	return i.state != nil && i.state.Mode == ModeExpanded && i.state.Panel() == PanelMedia &&
		i.hits.Mode == ModeExpanded && i.hits.Panel == PanelMedia
}

func (i *Island) onHover(x, y int32, inside bool) {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	if i.stopArm.active {
		target := HitNone
		if inside {
			target = i.hits.TargetAt(x, y)
		}
		if !inside || target != HitRecording {
			i.cancelStopArmLocked()
		}
	}
	if i.timerArm.active {
		arm := i.timerArm
		if !inside || !i.timerArmValidLocked(arm, x, y, i.currentTime()) {
			i.cancelTimerArmLocked()
		}
	}
	if i.state != nil && i.state.Panel() == PanelWallpaper {
		changed := i.wallpaperHoverLocked(x, y, inside)
		i.mu.Unlock()
		if changed {
			i.applyAction(islandAction{invalidate: true})
		}
		return
	}
	target := HitNone
	if inside {
		target = i.hits.TargetAt(x, y)
		if target == HitPill {
			target = HitNone
		}
		if (target == HitPrev || target == HitPlayPause || target == HitNext || target == HitSeek) &&
			(!i.mediaCardHitsActiveLocked() || i.hits.MediaGeneration != i.state.Media.TrackGeneration) {
			target = HitNone
		}
		if (target == HitTimerPreset5 || target == HitTimerPreset15 || target == HitTimerPreset25 ||
			target == HitTimerPauseResume || target == HitTimerCancel) &&
			(!i.timerPanelHitsActiveLocked() || func() bool {
				action := i.timerActionForTargetLocked(target)
				_, ok := i.timerHitRectLocked(action)
				return !ok
			}()) {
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

func (i *Island) scrubTrackPixelsLocked() int32 {
	scale := i.paintScale
	if scale < 1 {
		scale = 1
	}
	return i.scrub.track.Width * scale
}

func (i *Island) beginScrubLocked(x int32, pressID uint64, now time.Time) bool {
	if !i.mediaCardHitsActiveLocked() || i.hits.MediaGeneration != i.state.Media.TrackGeneration ||
		!i.hits.SeekEnabled || !mediaSeekEnabled(i.state.Media) {
		return false
	}
	if i.scrub.active || i.scrub.pending {
		return false
	}
	track := i.hits.Track
	length := i.state.Media.Length
	if length <= 0 || track.Width <= 1 {
		return false
	}
	fraction := mediaSeekFraction(x, track)
	elapsed := mediaSeekTarget(fraction, length)
	scale := i.paintScale
	if scale < 1 {
		scale = 1
	}
	i.scrub = mediaScrub{
		active:      true,
		pressID:     pressID,
		seekOpID:    NextMediaSeekOpID(),
		generation:  i.state.Media.TrackGeneration,
		length:      length,
		track:       track,
		fraction:    fraction,
		elapsed:     elapsed,
		previewKey:  mediaScrubPreviewKey(fraction, elapsed, length, track.Width*scale),
		previous:    i.position,
		hasPrevious: i.position.known,
	}
	i.positionStamp = now
	i.state.SetPanelIdlePaused(true, now)
	return true
}

func (i *Island) updateScrubLocked(x int32) bool {
	track := i.scrub.track
	length := i.scrub.length
	fraction := mediaSeekFraction(x, track)
	elapsed := mediaSeekTarget(fraction, length)
	key := mediaScrubPreviewKey(fraction, elapsed, length, i.scrubTrackPixelsLocked())
	if key == i.scrub.previewKey {
		return false
	}
	i.scrub.fraction = fraction
	i.scrub.elapsed = elapsed
	i.scrub.previewKey = key
	return true
}

func (i *Island) onPress(x, y int32, button uint32, pressID uint64) {
	now := i.currentTime()
	var mediaCallback func(uint64)
	var mediaGeneration uint64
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
				info := i.state.RecordingInfo
				i.cancelStopArmLocked()
				if !i.geom.Animating() && i.paintedGeom.W == i.geom.W &&
					i.paintedGeom.H == i.geom.H && i.paintedGeom.Radius == i.geom.Radius &&
					i.state.Recording && i.state.Panel() == PanelNone &&
					i.state.Mode != ModeExpanded && i.hits.Mode == i.state.Mode &&
					i.hits.Panel == PanelNone && i.hits.HasRecording &&
					info.Active && info.PID > 0 && info.StartTicks > 0 &&
					i.hits.RecordingPID == info.PID &&
					i.hits.RecordingStartTicks == info.StartTicks &&
					containsPoint(i.hits.Recording, x, y) {
					i.stopArm = recordingStopArm{
						active:     true,
						pressID:    pressID,
						pid:        info.PID,
						startTicks: info.StartTicks,
						mode:       i.hits.Mode,
						panel:      i.hits.Panel,
						geomEpoch:  i.geomEpoch,
						hit:        i.hits.Recording,
						surfaceW:   i.paintedWidth,
						surfaceH:   i.paintedHeight,
						scale:      i.paintScale,
					}
				}
			case HitPill:
				if i.hits.Panel != PanelNone || i.hits.Mode != i.state.Mode {
					break
				}
				if i.state.Mode == ModeTimer {
					if i.panelEnabled(PanelTimer) {
						i.state.SetPanel(PanelTimer, now)
						action = i.finishUpdateLocked(now, true)
					}
				} else if i.panelEnabled(PanelMedia) {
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
			if panel == PanelTimer {
				action = i.handleTimerPressLocked(target, x, y, pressID, now)
				i.mu.Unlock()
				i.applyAction(action)
				return
			}
			if panel == PanelWallpaper {
				handled, wallAction, wallApply := i.wallpaperPressLocked(target, x, y, now)
				if handled {
					i.mu.Unlock()
					i.applyAction(wallAction)
					if wallApply != nil {
						wallApply()
					}
					return
				}
			}
			switch target {
			case HitSeek:
				if i.mediaCardHitsActiveLocked() {
					if i.beginScrubLocked(x, pressID, now) {
						action = i.finishUpdateLocked(now, true)
					} else if i.hits.MediaGeneration == i.state.Media.TrackGeneration {
						// Disabled seek target consumes the press without
						// dispatching a seek or collapsing the panel.
						i.state.TouchPanel(now)
						action = i.finishUpdateLocked(now, false)
					}
				}
			case HitPrev, HitPlayPause, HitNext:
				if i.mediaCardHitsActiveLocked() &&
					i.hits.MediaGeneration == i.state.Media.TrackGeneration {
					if mediaTransportEnabled(i.state.Media, target) {
						switch target {
						case HitPrev:
							mediaCallback = i.callbacks.OnMediaPrev
						case HitPlayPause:
							mediaCallback = i.callbacks.OnMediaPlayPause
						case HitNext:
							mediaCallback = i.callbacks.OnMediaNext
						}
						mediaGeneration = i.hits.MediaGeneration
					}
					// Enabled or disabled, a transport press refreshes the
					// panel timeout and consumes the hit without collapsing.
					i.state.TouchPanel(now)
					action = i.finishUpdateLocked(now, false)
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
	if mediaCallback != nil {
		mediaCallback(mediaGeneration)
	}
}

func (i *Island) onMotion(x, y int32, pressID uint64) {
	now := i.currentTime()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	if i.stopArm.active {
		if pressID != i.stopArm.pressID || !i.hits.HasRecording ||
			i.hits.Recording != i.stopArm.hit ||
			i.paintedWidth != i.stopArm.surfaceW ||
			i.paintedHeight != i.stopArm.surfaceH ||
			i.paintScale != i.stopArm.scale ||
			!containsPoint(i.hits.Recording, x, y) {
			i.cancelStopArmLocked()
		}
	}
	if i.timerArm.active {
		arm := i.timerArm
		if pressID != arm.pressID || !i.timerArmValidLocked(arm, x, y, now) {
			i.cancelTimerArmLocked()
		}
	}
	if !i.scrub.active || i.scrub.pressID != pressID {
		i.mu.Unlock()
		return
	}
	if !mediaCardVisible(i.state) || !i.state.Media.Visible || !mediaSeekEnabled(i.state.Media) ||
		i.scrub.generation != i.state.Media.TrackGeneration || i.scrub.length != i.state.Media.Length {
		i.cancelScrubCaptureLocked(now)
		i.positionStamp = now
		action := i.finishUpdateLocked(now, false)
		i.mu.Unlock()
		i.applyAction(action)
		return
	}
	if !i.updateScrubLocked(x) {
		i.mu.Unlock()
		return
	}
	i.positionStamp = now
	action := i.finishUpdateLocked(now, true)
	i.mu.Unlock()
	i.applyAction(action)
}

func (i *Island) onRelease(x, y int32, button uint32, pressID uint64) {
	if button != wl.BtnLeft {
		return
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	if i.timerArm.active {
		arm := i.timerArm
		i.cancelTimerArmLocked()
		if pressID != arm.pressID {
			i.mu.Unlock()
			return
		}
		if i.timerPanelExpiredAtLocked(now) {
			expired := i.syncExpiredTimerPanelLocked(now)
			action := i.finishUpdateLocked(now, expired)
			i.mu.Unlock()
			i.applyAction(action)
			return
		}
		commit := i.timerArmValidLocked(arm, x, y, now)
		i.mu.Unlock()
		if commit {
			switch arm.action {
			case timerActionPreset5, timerActionPreset15, timerActionPreset25:
				if cb := i.callbacks.OnTimerPreset; cb != nil {
					cb(arm.action.presetDuration(), arm.session, arm.generation)
				}
			case timerActionPause:
				if cb := i.callbacks.OnTimerPause; cb != nil {
					cb(arm.session, arm.generation)
				}
			case timerActionResume:
				if cb := i.callbacks.OnTimerResume; cb != nil {
					cb(arm.session, arm.generation)
				}
			case timerActionCancel:
				if cb := i.callbacks.OnTimerCancel; cb != nil {
					cb(arm.session, arm.generation)
				}
			}
		}
		return
	}
	if i.stopArm.active {
		arm := i.stopArm
		i.cancelStopArmLocked()
		if pressID != arm.pressID {
			i.mu.Unlock()
			return
		}
		info := i.state.RecordingInfo
		commit := i.state.Panel() == PanelNone && i.state.Recording &&
			info.Active && info.PID > 0 && info.StartTicks > 0 &&
			info.PID == arm.pid && info.StartTicks == arm.startTicks &&
			i.state.Mode == arm.mode && i.hits.Mode == arm.mode &&
			i.hits.Panel == arm.panel && i.geomEpoch == arm.geomEpoch &&
			i.paintedWidth == arm.surfaceW && i.paintedHeight == arm.surfaceH &&
			i.paintScale == arm.scale &&
			i.hits.HasRecording && i.hits.Recording == arm.hit &&
			i.hits.RecordingPID == info.PID &&
			i.hits.RecordingStartTicks == info.StartTicks &&
			containsPoint(i.hits.Recording, x, y)
		callback := i.callbacks.OnStopRecordingInstance
		i.mu.Unlock()
		if commit && callback != nil {
			callback(info.PID, info.StartTicks)
		}
		return
	}
	if !i.scrub.active || i.scrub.pressID != pressID {
		i.mu.Unlock()
		return
	}
	if !mediaCardVisible(i.state) || !i.state.Media.Visible || !mediaSeekEnabled(i.state.Media) ||
		i.scrub.generation != i.state.Media.TrackGeneration || i.scrub.length != i.state.Media.Length {
		i.cancelScrubCaptureLocked(now)
		i.positionStamp = now
		action := i.finishUpdateLocked(now, false)
		i.mu.Unlock()
		i.applyAction(action)
		return
	}
	previewChanged := i.updateScrubLocked(x)
	generation := i.scrub.generation
	target := i.scrub.elapsed
	seekOpID := i.scrub.seekOpID
	if seekOpID == 0 {
		seekOpID = NextMediaSeekOpID()
		i.scrub.seekOpID = seekOpID
	}
	i.scrub.active = false
	i.scrub.pending = true
	i.scrub.pressID = 0
	i.positionStamp = now
	if i.state.Panel() != PanelNone {
		i.state.SetPanelIdlePaused(false, now)
	}
	action := i.finishUpdateLocked(now, previewChanged)
	callback := i.callbacks.OnMediaSeek
	i.mu.Unlock()
	i.applyAction(action)
	if callback != nil && !callback(target, generation, seekOpID) {
		// A saturated pointer queue cannot enqueue the seek; discard the
		// preview and restore the prior anchor without resubmitting.
		i.FailMediaSeek(generation, seekOpID, time.Now())
	}
}

func (i *Island) onCancel(pressID uint64) {
	now := i.currentTime()
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return
	}
	if i.stopArm.active && (pressID == i.stopArm.pressID || pressID == 0) {
		i.cancelStopArmLocked()
	}
	if i.timerArm.active && (pressID == i.timerArm.pressID || pressID == 0) {
		i.cancelTimerArmLocked()
	}
	if !i.scrub.active || i.scrub.pressID != pressID {
		i.mu.Unlock()
		return
	}
	visible := mediaCardVisible(i.state)
	i.cancelScrubCaptureLocked(now)
	i.positionStamp = now
	action := i.finishUpdateLocked(now, visible)
	i.mu.Unlock()
	i.applyAction(action)
}

func (i *Island) onCatcherPress(button uint32) {
	_ = button
	now := i.currentTime()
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

func (i *Island) onHorizontalScroll(x, y int32, notches int, first bool) {
	if i == nil || notches == 0 {
		return
	}
	now := i.currentTime()
	i.mu.Lock()
	if i.closed || i.state == nil {
		i.mu.Unlock()
		return
	}
	panel := i.state.Panel()
	if panel == PanelWallpaper {
		action := i.scrollWallpaperLocked(notches, now)
		i.mu.Unlock()
		i.applyAction(action)
		return
	}
	if !first || panel != PanelNone {
		i.mu.Unlock()
		return
	}
	mode := i.state.Mode
	if mode != ModeClock && mode != ModeMedia && mode != ModeTimer {
		i.mu.Unlock()
		return
	}
	if i.hits.Mode != mode || i.hits.Panel != PanelNone ||
		!containsPoint(i.hits.Pill, x, y) {
		i.mu.Unlock()
		return
	}
	var destination Mode
	switch mode {
	case ModeMedia:
		if notches < 0 {
			i.mu.Unlock()
			return
		}
		destination = ModeClock
	case ModeClock:
		if notches >= 0 {
			destination = ModeTimer
		} else {
			destination = ModeMedia
		}
	case ModeTimer:
		if notches >= 0 {
			i.mu.Unlock()
			return
		}
		destination = ModeClock
	}
	accepted, changed := i.selectCompactPreferenceLocked(destination, now)
	if !accepted {
		i.mu.Unlock()
		return
	}
	action := i.finishUpdateLocked(now, changed)
	i.mu.Unlock()
	i.applyAction(action)
}

func (i *Island) onScroll(x, y int32, notches int) {
	now := i.currentTime()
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
		case PanelTimer:
			// Timer card consumes scroll and refreshes its idle deadline.
			i.state.TouchPanel(now)
			action = i.finishUpdateLocked(now, false)
		case PanelWallpaper:
			action = i.scrollWallpaperLocked(notches, now)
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
