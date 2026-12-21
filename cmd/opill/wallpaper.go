package main

import (
	"context"
	"errors"
	"image"
	"log"
	"sync"

	xdraw "golang.org/x/image/draw"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

const (
	maxPendingWallpaperUpdates = 16
	wallpaperScanPageSize      = 24
	wallpaperFocalPreviewW     = int(theme.IslandWallpaperFocalWidth)
	wallpaperFocalPreviewH     = int(theme.IslandWallpaperFocalHeight)
	wallpaperSidePreviewW      = int(theme.IslandWallpaperSideWidth)
	wallpaperSidePreviewH      = int(theme.IslandWallpaperSideHeight)
	wallpaperFocalPreviewRad   = int(theme.IslandWallpaperFocalRadius)
	wallpaperSidePreviewRad    = int(theme.IslandWallpaperSideRadius)
)

type wallpaperUpdateKind uint8

const (
	wallpaperUpdateScan wallpaperUpdateKind = iota
	wallpaperUpdatePreview
)

// wallpaperUpdate is one worker completion routed through the main loop, so
// workers never call Island or Wayland directly.
type wallpaperUpdate struct {
	kind           wallpaperUpdateKind
	session        uint64
	revision       uint64
	files          []island.WallpaperItem
	rememberedPath string
	skipped        int
	err            error
	key            island.WallpaperKey
	preview        *island.WallpaperPreview
	failed         bool
}

type wallpaperDecodeResult struct {
	preview *island.WallpaperPreview
	err     error
}

type wallpaperSession struct {
	id       uint64
	ctx      context.Context
	cancel   context.CancelFunc
	cache    *wallpaper.Cache
	initDone chan struct{}
	wg       sync.WaitGroup

	// All fields below are guarded by wallpaperCoordinator.mu.
	tool          *wallpaper.PreviewTool
	demand        island.WallpaperDemand
	demandSet     bool
	prepared      map[island.WallpaperKey]*island.WallpaperPreview
	failed        map[island.WallpaperKey]struct{}
	known         map[string]struct{}
	scanRunning   bool
	rescanPending bool
	activeKey     island.WallpaperKey
	hasActiveKey  bool
	activeCancel  context.CancelFunc
	previewWake   chan struct{}
}

type wallpaperCoordinatorOptions struct {
	rootsFn     func() []string
	statePath   string
	scale       int32
	newCache    func() *wallpaper.Cache
	newTool     func() *wallpaper.PreviewTool
	scanFn      func(context.Context, []string, int, func([]wallpaper.File) bool) (wallpaper.ScanStats, error)
	stateLoadFn func(string) wallpaper.State
	prepareFn   func(*image.RGBA, int32) *island.WallpaperPreview
	decodeFn    func(context.Context, *wallpaper.Cache, *wallpaper.PreviewTool, island.WallpaperKey) (*island.WallpaperPreview, error)
	logf        func(string, ...any)
}

// wallpaperCoordinator owns the lazy picker session, cancellable scan and
// bounded single-decode preview worker. Everything is created only when the
// first interactive open produces a session demand; a cold idle opill allocates
// no cache, tool, scan or worker goroutine.
type wallpaperCoordinator struct {
	mu      sync.Mutex
	closed  bool
	wake    chan struct{}
	retired chan struct{}

	rootsFn     func() []string
	statePath   string
	scale       int32
	newCache    func() *wallpaper.Cache
	newTool     func() *wallpaper.PreviewTool
	scanFn      func(context.Context, []string, int, func([]wallpaper.File) bool) (wallpaper.ScanStats, error)
	stateLoadFn func(string) wallpaper.State
	prepareFn   func(*image.RGBA, int32) *island.WallpaperPreview
	decodeHook  func(context.Context, *wallpaper.Cache, *wallpaper.PreviewTool, island.WallpaperKey) (*island.WallpaperPreview, error)
	logf        func(string, ...any)

	session       *wallpaperSession
	retiring      int
	hasPending    bool
	pendingDemand island.WallpaperDemand
	retireWG      sync.WaitGroup

	pendingUpdates []wallpaperUpdate

	activePath    string
	activePathSet bool

	// Test/inspection counters.
	cacheCreations int
	scanStarts     int
}

func newWallpaperCoordinator(opts wallpaperCoordinatorOptions) *wallpaperCoordinator {
	if opts.scale < 1 {
		opts.scale = 1
	}
	if opts.newCache == nil {
		opts.newCache = wallpaper.NewCache
	}
	if opts.newTool == nil {
		opts.newTool = wallpaper.NewPreviewTool
	}
	if opts.scanFn == nil {
		opts.scanFn = wallpaper.Scan
	}
	if opts.stateLoadFn == nil {
		opts.stateLoadFn = wallpaper.LoadState
	}
	if opts.prepareFn == nil {
		opts.prepareFn = prepareWallpaperPreview
	}
	if opts.logf == nil {
		opts.logf = log.Printf
	}
	return &wallpaperCoordinator{
		wake:        make(chan struct{}, 1),
		retired:     make(chan struct{}, 1),
		rootsFn:     opts.rootsFn,
		statePath:   opts.statePath,
		scale:       opts.scale,
		newCache:    opts.newCache,
		newTool:     opts.newTool,
		scanFn:      opts.scanFn,
		stateLoadFn: opts.stateLoadFn,
		prepareFn:   opts.prepareFn,
		decodeHook:  opts.decodeFn,
		logf:        opts.logf,
	}
}

// Wake is the coalesced main-loop wake channel for pending updates in TakeUpdate.
func (c *wallpaperCoordinator) Wake() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.wake
}

// Retired signals that a retiring session's workers drained so Reconcile can
// start a pending reopened session.
func (c *wallpaperCoordinator) Retired() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.retired
}

// TakeUpdate pops one completed worker update for the main loop, clearing the
// vacated backing slot so the garbage collector can release its image and file
// references immediately.
func (c *wallpaperCoordinator) TakeUpdate() (wallpaperUpdate, bool) {
	if c == nil {
		return wallpaperUpdate{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(c.pendingUpdates)
	if n == 0 {
		return wallpaperUpdate{}, false
	}
	update := c.pendingUpdates[0]
	copy(c.pendingUpdates, c.pendingUpdates[1:])
	c.pendingUpdates[n-1] = wallpaperUpdate{}
	if n == 1 {
		c.pendingUpdates = nil
	} else {
		c.pendingUpdates = c.pendingUpdates[:n-1]
	}
	return update, true
}

func (c *wallpaperCoordinator) signalWakeLocked() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *wallpaperCoordinator) signalRetired() {
	select {
	case c.retired <- struct{}{}:
	default:
	}
}

// NoteApplied records the newest successful in-process mutation path so an
// older scan's remembered state cannot overwrite it.
func (c *wallpaperCoordinator) NoteApplied(path string) {
	if c == nil || path == "" {
		return
	}
	c.mu.Lock()
	c.activePath = path
	c.activePathSet = true
	c.mu.Unlock()
}

// ActivePath resolves the active path, preferring a newer mutation over the
// remembered state carried by a scan.
func (c *wallpaperCoordinator) ActivePath(remembered string) string {
	if c == nil {
		return remembered
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.activePathSet {
		return c.activePath
	}
	return remembered
}

// EnsureSource schedules one coalesced rescan when a newly applied path is not
// in the open session's scanned directory listing.
func (c *wallpaperCoordinator) EnsureSource(session uint64, path string) bool {
	if c == nil || session == 0 || path == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.session == nil || c.session.id != session {
		return false
	}
	s := c.session
	if _, ok := s.known[path]; ok {
		return false
	}
	if s.scanRunning {
		s.rescanPending = true
		return true
	}
	c.startScanLocked(s)
	return true
}

// Reconcile accepts the latest island demand snapshot on the main loop.
func (c *wallpaperCoordinator) Reconcile(demand island.WallpaperDemand) {
	if c == nil {
		return
	}
	var retire *wallpaperSession
	var wakeSession *wallpaperSession
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if demand.Scale < 1 {
		demand.Scale = c.scale
	}
	if !demand.Open || demand.Session == 0 {
		c.hasPending = false
		c.pendingDemand = island.WallpaperDemand{}
		if c.session != nil {
			retire = c.session
			c.session = nil
			retire.cancel()
			c.retiring++
			c.retireWG.Add(1)
		}
		c.mu.Unlock()
		if retire != nil {
			go c.retireSession(retire)
		}
		return
	}
	if c.session != nil && c.session.id != demand.Session {
		retire = c.session
		c.session = nil
		retire.cancel()
		c.retiring++
		c.retireWG.Add(1)
	}
	if c.session == nil {
		if c.retiring > 0 {
			c.hasPending = true
			c.pendingDemand = demand
			c.mu.Unlock()
			if retire != nil {
				go c.retireSession(retire)
			}
			return
		}
		c.createSessionLocked(demand.Session)
	}
	if c.session != nil {
		c.hasPending = false
		c.pendingDemand = island.WallpaperDemand{}
		wakeSession = c.session
		wakeSession.demand = demand
		wakeSession.demandSet = true
		c.prunePreparedLocked(wakeSession, demand)
		c.republishMissingLocked(wakeSession, demand)
		select {
		case wakeSession.previewWake <- struct{}{}:
		default:
		}
	}
	c.mu.Unlock()
	if retire != nil {
		go c.retireSession(retire)
	}
}

func (c *wallpaperCoordinator) createSessionLocked(sessionID uint64) *wallpaperSession {
	cache := c.newCache()
	c.cacheCreations++
	ctx, cancel := context.WithCancel(context.Background())
	s := &wallpaperSession{
		id:          sessionID,
		ctx:         ctx,
		cancel:      cancel,
		cache:       cache,
		initDone:    make(chan struct{}),
		prepared:    make(map[island.WallpaperKey]*island.WallpaperPreview),
		failed:      make(map[island.WallpaperKey]struct{}),
		known:       make(map[string]struct{}),
		previewWake: make(chan struct{}, 1),
	}
	c.session = s
	s.wg.Add(2)
	go c.runInit(s)
	go c.runPreviewWorker(s)
	c.startScanLocked(s)
	return s
}

// runInit discovers the preview tool off the main loop and without the
// coordinator mutex held. Cancellation discards the result without publishing.
func (c *wallpaperCoordinator) runInit(s *wallpaperSession) {
	defer s.wg.Done()
	defer close(s.initDone)
	var tool *wallpaper.PreviewTool
	if s.ctx.Err() == nil && c.newTool != nil {
		tool = c.newTool()
	}
	c.mu.Lock()
	if c.closed || c.session != s || s.ctx.Err() != nil {
		c.mu.Unlock()
		return
	}
	s.tool = tool
	c.mu.Unlock()
}

func (c *wallpaperCoordinator) startScanLocked(s *wallpaperSession) {
	if s == nil || s.ctx.Err() != nil {
		return
	}
	s.scanRunning = true
	c.scanStarts++
	s.wg.Add(1)
	go c.runScan(s)
}

func (c *wallpaperCoordinator) prunePreparedLocked(s *wallpaperSession, demand island.WallpaperDemand) {
	if s == nil || !demand.Visible {
		return
	}
	if demand.Count == 0 {
		// An effectively visible zero-match search has no cards; drop retained
		// views so clearing the query genuinely re-requests them.
		clear(s.prepared)
		return
	}
	keep := make(map[island.WallpaperKey]struct{}, demand.Count)
	for i := 0; i < demand.Count && i < len(demand.Keys); i++ {
		if demand.Keys[i].Path != "" {
			keep[demand.Keys[i]] = struct{}{}
		}
	}
	for key := range s.prepared {
		if _, ok := keep[key]; !ok {
			delete(s.prepared, key)
		}
	}
}

func (c *wallpaperCoordinator) previewQueuedLocked(session, revision uint64, key island.WallpaperKey) bool {
	for index := range c.pendingUpdates {
		update := c.pendingUpdates[index]
		if update.kind == wallpaperUpdatePreview && update.session == session &&
			update.revision == revision && update.key == key {
			return true
		}
	}
	return false
}

// republishMissingLocked requeues already prepared previews (or recorded
// genuine failures) that the island has not accepted under the current
// revision. Queued delivery is never treated as acceptance; only the island's
// Present flags confirm retention.
func (c *wallpaperCoordinator) republishMissingLocked(s *wallpaperSession, demand island.WallpaperDemand) {
	if s == nil || !demand.Visible {
		return
	}
	for i := 0; i < demand.Count && i < len(demand.Keys) && i < len(demand.Present); i++ {
		if demand.Present[i] {
			continue
		}
		key := demand.Keys[i]
		if key.Path == "" || c.previewQueuedLocked(s.id, demand.Revision, key) {
			continue
		}
		if preview := s.prepared[key]; preview != nil {
			c.queueUpdateLocked(wallpaperUpdate{
				kind:     wallpaperUpdatePreview,
				session:  s.id,
				revision: demand.Revision,
				key:      key,
				preview:  preview,
			})
			continue
		}
		if _, failed := s.failed[key]; failed {
			c.queueUpdateLocked(wallpaperUpdate{
				kind:     wallpaperUpdatePreview,
				session:  s.id,
				revision: demand.Revision,
				key:      key,
				failed:   true,
			})
		}
	}
}

func (c *wallpaperCoordinator) runScan(s *wallpaperSession) {
	defer s.wg.Done()
	select {
	case <-s.ctx.Done():
		return
	case <-s.initDone:
	}
	select {
	case <-s.ctx.Done():
		return
	default:
	}
	roots := []string(nil)
	if c.rootsFn != nil {
		roots = c.rootsFn()
	}
	if s.ctx.Err() != nil {
		return
	}
	remembered := ""
	if c.statePath != "" && c.stateLoadFn != nil {
		remembered = c.stateLoadFn(c.statePath).Path
	}
	var items []island.WallpaperItem
	skipped := 0
	var scanErr error
	if len(roots) == 0 {
		scanErr = errors.New("wallpaper directory missing")
	} else {
		var stats wallpaper.ScanStats
		stats, scanErr = c.scanFn(s.ctx, roots, wallpaperScanPageSize, func(page []wallpaper.File) bool {
			select {
			case <-s.ctx.Done():
				return false
			default:
			}
			for _, file := range page {
				items = append(items, island.WallpaperItem{
					Path:    file.Path,
					Name:    file.Name,
					Size:    file.Size,
					ModTime: file.ModTime,
				})
			}
			return true
		})
		skipped = stats.Skipped
		if s.ctx.Err() != nil {
			return
		}
		if scanErr != nil && errors.Is(scanErr, context.Canceled) {
			return
		}
	}
	if s.ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.session != s {
		c.mu.Unlock()
		return
	}
	known := make(map[string]struct{}, len(items))
	for _, item := range items {
		known[item.Path] = struct{}{}
	}
	s.known = known
	c.mu.Unlock()
	c.publishUpdate(s, wallpaperUpdate{
		kind:           wallpaperUpdateScan,
		session:        s.id,
		files:          items,
		rememberedPath: remembered,
		skipped:        skipped,
		err:            scanErr,
	})

	c.mu.Lock()
	if !c.closed && c.session == s && s.ctx.Err() == nil && s.rescanPending {
		s.rescanPending = false
		s.wg.Add(1)
		go c.runScan(s)
	} else if c.session == s {
		s.scanRunning = false
	}
	c.mu.Unlock()
}

func (c *wallpaperCoordinator) queueUpdateLocked(update wallpaperUpdate) {
	if len(c.pendingUpdates) >= maxPendingWallpaperUpdates {
		copy(c.pendingUpdates, c.pendingUpdates[1:])
		c.pendingUpdates[len(c.pendingUpdates)-1] = wallpaperUpdate{}
		c.pendingUpdates = c.pendingUpdates[:len(c.pendingUpdates)-1]
	}
	c.pendingUpdates = append(c.pendingUpdates, update)
	c.signalWakeLocked()
}

func (c *wallpaperCoordinator) publishUpdate(s *wallpaperSession, update wallpaperUpdate) bool {
	if s == nil {
		return false
	}
	select {
	case <-s.ctx.Done():
		return false
	default:
	}
	c.mu.Lock()
	if c.closed || c.session != s || s.ctx.Err() != nil {
		c.mu.Unlock()
		return false
	}
	c.queueUpdateLocked(update)
	c.mu.Unlock()
	return true
}

func containsWallpaperKey(demand island.WallpaperDemand, key island.WallpaperKey) bool {
	if key.Path == "" {
		return false
	}
	for i := 0; i < demand.Count && i < len(demand.Keys); i++ {
		if demand.Keys[i] == key {
			return true
		}
	}
	return false
}

func (c *wallpaperCoordinator) nextPreviewKeyLocked(s *wallpaperSession) (island.WallpaperKey, bool) {
	if s == nil || !s.demandSet || !s.demand.Visible {
		return island.WallpaperKey{}, false
	}
	demand := s.demand
	for i := 0; i < demand.Count && i < len(demand.Keys); i++ {
		key := demand.Keys[i]
		if key.Path == "" {
			continue
		}
		if _, ok := s.failed[key]; ok {
			continue
		}
		if s.prepared[key] != nil {
			continue
		}
		if s.hasActiveKey && s.activeKey == key {
			continue
		}
		return key, true
	}
	return island.WallpaperKey{}, false
}

func (c *wallpaperCoordinator) decodePreview(ctx context.Context, s *wallpaperSession, key island.WallpaperKey) (*island.WallpaperPreview, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.cache == nil {
		return nil, errors.New("wallpaper: cache unavailable")
	}
	c.mu.Lock()
	tool := s.tool
	c.mu.Unlock()
	if c.decodeHook != nil {
		return c.decodeHook(ctx, s.cache, tool, key)
	}
	canonical, err := s.cache.PreviewCanonicalChecked(ctx, key.Path, key.Size, key.ModTime, tool)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	preview := c.prepareFn(canonical, key.Scale)
	if preview == nil {
		return nil, errors.New("wallpaper: prepare preview failed")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return preview, nil
}

func (c *wallpaperCoordinator) runPreviewWorker(s *wallpaperSession) {
	defer s.wg.Done()
	select {
	case <-s.ctx.Done():
		return
	case <-s.initDone:
	}
	for {
		if s.ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		if c.closed || c.session != s {
			c.mu.Unlock()
			return
		}
		key, ok := c.nextPreviewKeyLocked(s)
		c.mu.Unlock()
		if !ok {
			select {
			case <-s.ctx.Done():
				return
			case <-s.previewWake:
				continue
			}
		}
		childCtx, cancel := context.WithCancel(s.ctx)
		c.mu.Lock()
		s.activeKey = key
		s.hasActiveKey = true
		s.activeCancel = cancel
		if c.session != s || c.closed {
			c.mu.Unlock()
			cancel()
			return
		}
		c.mu.Unlock()
		resultCh := make(chan wallpaperDecodeResult, 1)
		go func() {
			preview, err := c.decodePreview(childCtx, s, key)
			resultCh <- wallpaperDecodeResult{preview: preview, err: err}
		}()
		canceled := false
		for {
			select {
			case result := <-resultCh:
				previouslyCanceled := canceled || childCtx.Err() != nil
				cancel()
				c.mu.Lock()
				s.hasActiveKey = false
				s.activeCancel = nil
				if c.session == s && !c.closed && !previouslyCanceled {
					if result.err != nil {
						if containsWallpaperKey(s.demand, key) {
							s.failed[key] = struct{}{}
							c.mu.Unlock()
							c.publishPreview(s, key, nil, true)
						} else {
							c.mu.Unlock()
						}
					} else if result.preview != nil {
						if containsWallpaperKey(s.demand, key) {
							s.prepared[key] = result.preview
							c.mu.Unlock()
							c.publishPreview(s, key, result.preview, false)
						} else {
							c.mu.Unlock()
						}
					} else {
						c.mu.Unlock()
					}
				} else {
					c.mu.Unlock()
				}
				goto next
			case <-s.previewWake:
				c.mu.Lock()
				if c.closed || c.session != s {
					c.mu.Unlock()
					cancel()
					canceled = true
					continue
				}
				still := s.demand.Visible && containsWallpaperKey(s.demand, key)
				c.mu.Unlock()
				if !still && !canceled {
					cancel()
					canceled = true
				}
			case <-s.ctx.Done():
				if !canceled {
					cancel()
				}
				<-resultCh
				c.mu.Lock()
				s.hasActiveKey = false
				s.activeCancel = nil
				c.mu.Unlock()
				return
			}
		}
	next:
	}
}

func (c *wallpaperCoordinator) publishPreview(s *wallpaperSession, key island.WallpaperKey, preview *island.WallpaperPreview, failed bool) {
	select {
	case <-s.ctx.Done():
		return
	default:
	}
	c.mu.Lock()
	if c.closed || c.session != s || s.ctx.Err() != nil {
		c.mu.Unlock()
		return
	}
	if !containsWallpaperKey(s.demand, key) {
		c.mu.Unlock()
		return
	}
	revision := s.demand.Revision
	c.queueUpdateLocked(wallpaperUpdate{
		kind:     wallpaperUpdatePreview,
		session:  s.id,
		revision: revision,
		key:      key,
		preview:  preview,
		failed:   failed,
	})
	c.mu.Unlock()
}

func (c *wallpaperCoordinator) retireSession(s *wallpaperSession) {
	defer c.retireWG.Done()
	c.mu.Lock()
	pending := c.pendingUpdates
	filtered := pending[:0]
	for index := range pending {
		update := pending[index]
		if update.session != s.id {
			filtered = append(filtered, update)
		}
	}
	for index := len(filtered); index < len(pending); index++ {
		pending[index] = wallpaperUpdate{}
	}
	if len(filtered) == 0 {
		c.pendingUpdates = nil
	} else {
		c.pendingUpdates = filtered
	}
	if !c.hasPending {
		c.pendingDemand = island.WallpaperDemand{}
	}
	s.prepared = nil
	s.failed = nil
	s.known = nil
	s.demandSet = false
	s.demand = island.WallpaperDemand{}
	cache := s.cache
	c.mu.Unlock()

	if cache != nil {
		cache.ClearMemory()
	}
	s.wg.Wait()
	if cache != nil {
		cache.ClearMemory()
	}

	c.mu.Lock()
	s.cache = nil
	s.tool = nil
	if c.retiring > 0 {
		c.retiring--
	}
	c.mu.Unlock()
	c.signalRetired()
}

// Close stops all coordinator workers and releases session resources on
// daemon shutdown. It never stops detached swaybg processes.
func (c *wallpaperCoordinator) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.hasPending = false
	c.pendingDemand = island.WallpaperDemand{}
	var active *wallpaperSession
	if c.session != nil {
		active = c.session
		c.session = nil
		active.cancel()
		c.retiring++
		c.retireWG.Add(1)
	}
	c.mu.Unlock()
	if active != nil {
		go c.retireSession(active)
	}
	c.retireWG.Wait()
	c.mu.Lock()
	for index := range c.pendingUpdates {
		c.pendingUpdates[index] = wallpaperUpdate{}
	}
	c.pendingUpdates = nil
	c.pendingDemand = island.WallpaperDemand{}
	c.mu.Unlock()
}

// prepareWallpaperPreview builds one immutable backing allocation containing
// tightly packed 192x108 and 128x72 physical-size NRGBA views derived from the
// canonical 204x115 cache thumbnail, each with its own 4x4 supersampled
// rounded alpha mask. It never decodes or allocates in the draw loop.
func prepareWallpaperPreview(source *image.RGBA, scale int32) *island.WallpaperPreview {
	if source == nil {
		return nil
	}
	if scale < 1 {
		scale = 1
	}
	largeW := wallpaperFocalPreviewW * int(scale)
	largeH := wallpaperFocalPreviewH * int(scale)
	smallW := wallpaperSidePreviewW * int(scale)
	smallH := wallpaperSidePreviewH * int(scale)
	if largeW <= 0 || largeH <= 0 || smallW <= 0 || smallH <= 0 {
		return nil
	}
	largeBytes := largeW * largeH * 4
	smallBytes := smallW * smallH * 4
	backing := make([]byte, largeBytes+smallBytes)
	large := &image.NRGBA{
		Pix:    backing[:largeBytes],
		Stride: largeW * 4,
		Rect:   image.Rect(0, 0, largeW, largeH),
	}
	small := &image.NRGBA{
		Pix:    backing[largeBytes:],
		Stride: smallW * 4,
		Rect:   image.Rect(0, 0, smallW, smallH),
	}
	bounds := source.Bounds()
	xdraw.CatmullRom.Scale(large, large.Bounds(), source, bounds, xdraw.Src, nil)
	xdraw.CatmullRom.Scale(small, small.Bounds(), source, bounds, xdraw.Src, nil)
	applyRoundedRectMask(large.Pix, largeW, largeH, wallpaperFocalPreviewRad*int(scale))
	applyRoundedRectMask(small.Pix, smallW, smallH, wallpaperSidePreviewRad*int(scale))
	return &island.WallpaperPreview{Large: large, Small: small}
}
