package main

import (
	"context"
	"errors"
	"image"
	"log"
	"math/rand/v2"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/wallpaper"
	"github.com/vyrx-dev/obar/internal/wl"
)

// wallpaperDirs collects repeatable -wallpaper-dir overrides for settings.wallpaperDir.
type wallpaperDirs []string

func (d *wallpaperDirs) String() string {
	return strings.Join(*d, ",")
}

func (d *wallpaperDirs) Set(value string) error {
	*d = append(*d, value)
	return nil
}

// wallpaperPickerPress reports whether a press opens the picker. Only a middle
// press on empty bar background qualifies, so module text toggles, the tray
// mode, the right-click editor and the left-hold bar drag keep their gestures.
func wallpaperPickerPress(button uint32, emptyBackground bool) bool {
	return button == wl.BtnMiddle && emptyBackground
}

// Closing pickers keep their surfaces until the slide ends or the output
// goes away. Settlement runs off the main loop and owns only the old picker.
// The main loop alone consumes scan results, including stale generations.
type closingWallpaperPickers struct {
	mu    sync.Mutex
	menus map[*bar.Bar]map[*menu.Menu]struct{}
}

func (c *closingWallpaperPickers) add(b *bar.Bar, m *menu.Menu) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.menus == nil {
		c.menus = make(map[*bar.Bar]map[*menu.Menu]struct{})
	}
	if c.menus[b] == nil {
		c.menus[b] = make(map[*menu.Menu]struct{})
	}
	c.menus[b][m] = struct{}{}
}

func (c *closingWallpaperPickers) onSettled(b *bar.Bar, m *menu.Menu) func() {
	return func() {
		c.mu.Lock()
		delete(c.menus[b], m)
		if len(c.menus[b]) == 0 {
			delete(c.menus, b)
		}
		c.mu.Unlock()
		m.Destroy()
		debug.FreeOSMemory()
	}
}

func (c *closingWallpaperPickers) take(b *bar.Bar) map[*menu.Menu]struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	closing := c.menus[b]
	delete(c.menus, b)
	return closing
}

// wallpaperMenuCards maps a scan page onto the card rows the picker draws,
// carrying the scanned source metadata so stale preview completions can be
// rejected by the menu.
func wallpaperMenuCards(files []wallpaper.File) []menu.WallpaperCard {
	cards := make([]menu.WallpaperCard, len(files))
	for i, file := range files {
		cards[i] = menu.WallpaperCard{
			Path: file.Path, Name: file.Name,
			Size: file.Size, ModTime: file.ModTime,
		}
	}
	return cards
}

// wallpaperApplyGate keeps one apply operation in flight. A second Enter/click
// while any output is starting is ignored, so the manager can never be asked to
// replace a child it has not registered yet.
type wallpaperApplyGate struct {
	inFlight bool
}

func newWallpaperApplyGate() *wallpaperApplyGate {
	return &wallpaperApplyGate{}
}

func (g *wallpaperApplyGate) begin() bool {
	if g.inFlight {
		return false
	}
	g.inFlight = true
	return true
}

func (g *wallpaperApplyGate) finish() {
	g.inFlight = false
}

// wallpaperApplyResult reports one multi-output swaybg start so the main loop
// can close on success or show the failure row while keeping the card open.
type wallpaperApplyResult struct {
	generation uint64
	seq        uint64
	outputs    []string
	path       string
	changed    bool
	err        error
	stateErr   error
}

// wallpaperApplyIntent crosses from the interactive picker's dispatch
// callback to the main loop, which owns the bars map and apply gate.
type wallpaperApplyIntent struct {
	generation uint64
	picker     *menu.Menu
	path       string
}

// acceptWallpaperApplyIntent rejects intents from a retired picker generation,
// a replaced picker, or a picker that is no longer open.
func acceptWallpaperApplyIntent(intent wallpaperApplyIntent, generation uint64, current *menu.Menu) bool {
	return intent.generation == generation && current != nil &&
		current == intent.picker && current.IsOpen()
}

// drainWallpaperApplyIntents drops queued intents after an apply completes or
// the picker closes so a stale duplicate can never execute later.
func drainWallpaperApplyIntents(ch <-chan wallpaperApplyIntent) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

// wallpaperApplyTracker owns the main loop's latest applied path and the
// monotonic apply sequence that orders interactive and IPC completions.
type wallpaperApplyTracker struct {
	next       uint64
	appliedSeq uint64
	path       string
	dirty      bool
}

func newWallpaperApplyTracker(path string) *wallpaperApplyTracker {
	return &wallpaperApplyTracker{path: path}
}

func (t *wallpaperApplyTracker) nextSeq() uint64 {
	t.next++
	return t.next
}

// complete records a successful apply only when it is not older than the last
// one already committed. stateErr marks the on-disk state stale so reopening
// the picker trusts this newer in-memory path.
func (t *wallpaperApplyTracker) complete(seq uint64, path string, stateErr error) bool {
	if seq < t.appliedSeq {
		return false
	}
	t.appliedSeq = seq
	t.path = path
	t.dirty = stateErr != nil
	return true
}

// resolvedOpenPath prefers the latest in-memory applied path while the state
// file failed to save, otherwise it refreshes from disk.
func (t *wallpaperApplyTracker) resolvedOpenPath(diskPath string) string {
	if !t.dirty {
		t.path = diskPath
	}
	return t.path
}

// wallpaperCommandResult carries a successful CLI/IPC wallpaper change back to
// the main loop so its local notification is posted off the command goroutine.
type wallpaperCommandResult struct {
	seq      uint64
	path     string
	changed  bool
	stateErr error
	err      error
}
type wallpaperScanResult struct {
	generation uint64
	files      []wallpaper.File
	skipped    int
	done       bool
	err        error
}

// wallpaperThumbResult is one decoded preview crossing to the main loop.
type wallpaperThumbResult struct {
	generation  uint64
	need        menu.WallpaperNeed
	image, side *image.NRGBA
	err         error
}

// randomWallpaperIndex is the uniformly random initial centre. menu takes the
// function as a parameter so tests inject a deterministic one.
func randomWallpaperIndex(count int) int {
	if count <= 0 {
		return 0
	}
	return rand.IntN(count)
}

func deliverWallpaperScan(ctx context.Context, roots []string, generation uint64, out chan<- wallpaperScanResult) {
	scanWallpapers(ctx, roots, generation, func(result wallpaperScanResult) bool {
		select {
		case out <- result:
			return true
		case <-ctx.Done():
			return false
		}
	})
}

const wallpaperScanPageSize = 24

// wallpaperWarmDelay keeps the cache backfill off the startup path. It starts
// once the first frame is on screen, so a cold start stays a single frame.
const wallpaperWarmDelay = 5 * time.Second

// startWallpaperWarm fills the canonical 272x153 preview cache once, one
// child at a time, after the first frame. It pauses while a picker is open and
// returns when the ctx is cancelled, so a shut-down bar leaves no child behind
// and a warm bar owns no timer. Without a preview tool it stays silent; the
// picker already logged it.
func startWallpaperWarm(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, dirs []string, pickerOpen *wallpaper.PauseGate) {
	if tool == nil {
		return
	}
	wallpaper.Warm(ctx, wallpaper.WarmOptions{
		Dirs:  dirs,
		Sizes: []wallpaper.PreviewSize{{Width: wallpaper.WarmWidth, Height: wallpaper.WarmHeight}},
		Cache: cache,
		Tool:  tool,
		Pause: pickerOpen,
	})
}

// scanWallpapers walks dirs incrementally and reports stable pages. It stops as
// soon as emit returns false, which is how a closed or replaced picker cancels
// the work.
func scanWallpapers(ctx context.Context, dirs []string, generation uint64, emit func(wallpaperScanResult) bool) {
	stopped := false
	stats, err := wallpaper.Scan(ctx, dirs, wallpaperScanPageSize, func(page []wallpaper.File) bool {
		if emit(wallpaperScanResult{generation: generation, files: page}) {
			return true
		}
		stopped = true
		return false
	})
	if stopped || ctx.Err() != nil {
		return
	}
	emit(wallpaperScanResult{generation: generation, skipped: stats.Skipped, done: true, err: err})
}

// The menu submits one need at a time, choosing the next only after the
// main loop delivers the result. A single replaceable slot lets a new open
// take over even while a cancelled generation is finishing its decode.
type wallpaperPreviewWorker struct {
	mu         sync.Mutex
	generation uint64
	latestSeq  uint64
	ctx        context.Context
	cancel     context.CancelFunc
	pending    *menu.WallpaperNeed
	running    bool
	results    chan<- wallpaperThumbResult
	decode     func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error)
}

func newWallpaperPreviewWorker(decode func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error), results chan<- wallpaperThumbResult) *wallpaperPreviewWorker {
	return &wallpaperPreviewWorker{results: results, decode: decode}
}

func (w *wallpaperPreviewWorker) setGeneration(generation uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		w.cancel()
	}
	w.generation = generation
	w.latestSeq = 0
	w.pending = nil
	w.ctx, w.cancel = context.WithCancel(context.Background())
}

func (w *wallpaperPreviewWorker) request(generation uint64, need menu.WallpaperNeed) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if generation != w.generation {
		return
	}
	if need.Seq < w.latestSeq {
		return
	}
	w.latestSeq = need.Seq
	w.pending = &need
	if !w.running {
		w.running = true
		go w.run()
	}
}

func (w *wallpaperPreviewWorker) run() {
	for {
		w.mu.Lock()
		if w.pending == nil {
			w.running = false
			w.mu.Unlock()
			return
		}
		ctx, generation, need := w.ctx, w.generation, *w.pending
		w.pending = nil
		w.mu.Unlock()

		thumb, err := w.decode(ctx, need)
		if ctx.Err() != nil {
			continue
		}
		side := need.SideThumbnail(thumb)
		select {
		case w.results <- wallpaperThumbResult{generation: generation, need: need, image: thumb, side: side, err: err}:
		case <-ctx.Done():
		}
	}
}

// decodeWallpaperThumbnail renders one preview through the shared canonical
// 272x153 cache entry and resizes it in memory to the physical request size.
// The external tool keeps the source out of the bar. The in-process
// fallback is limited to small sources.
var errWallpaperSourceChanged = errors.New("wallpaper: source changed since scan")

func decodeWallpaperThumbnail(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, need menu.WallpaperNeed) (*image.NRGBA, error) {
	if err := checkWallpaperSource(need); err != nil {
		return nil, err
	}
	canonical, err := cache.PreviewCanonical(ctx, need.Path, tool)
	if err != nil {
		return nil, err
	}
	if err := checkWallpaperSource(need); err != nil {
		return nil, err
	}
	thumb := wallpaper.ResizePreview(canonical, int(need.Width), int(need.Height))
	if thumb == nil {
		return nil, nil
	}
	return wallpaperNRGBA(thumb), nil
}

func checkWallpaperSource(need menu.WallpaperNeed) error {
	if need.Path == "" {
		return nil
	}
	info, err := os.Stat(need.Path)
	if err != nil {
		return err
	}
	if info.Size() != need.Size || info.ModTime().UnixNano() != need.ModTime {
		return errWallpaperSourceChanged
	}
	return nil
}

// wallpaperNRGBA converts an opaque RGBA preview to the straight-alpha pixel
// form the canvas composites. The cache's JPEG previews never carry alpha.
func wallpaperNRGBA(source *image.RGBA) *image.NRGBA {
	if source == nil {
		return nil
	}
	bounds := source.Bounds()
	target := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			offset := source.PixOffset(x, y)
			targetOffset := target.PixOffset(x-bounds.Min.X, y-bounds.Min.Y)
			copy(target.Pix[targetOffset:targetOffset+4], source.Pix[offset:offset+4])
			target.Pix[targetOffset+3] = 0xff
		}
	}
	return target
}

// wallpaperApplier starts one child per output. A fake implements it in tests.
type wallpaperApplier interface {
	Apply(output, path string) error
}

// applyWallpaper starts one swaybg child per known output off the dispatch
// path. A failure on any output is reported after the others finish. The
// shared mutation lock serializes this picker apply with Change and Restore.
func applyWallpaper(manager wallpaperApplier, statePath string, generation, seq uint64, outputs []string, path, previous string, out chan<- wallpaperApplyResult) {
	applyErr, stateErr := wallpaper.ApplyAndSave(manager, statePath, outputs, path)
	out <- wallpaperApplyResult{
		generation: generation,
		seq:        seq,
		outputs:    outputs,
		path:       path,
		changed:    path != previous,
		err:        applyErr,
		stateErr:   stateErr,
	}
}

// logWallpaperStateFailure logs a state write failure once and never blocks
// the wallpaper change itself.
func logWallpaperStateFailure(err error, logf func(string, ...any)) {
	if err == nil {
		return
	}
	wallpaperStateFailureOnce.Do(func() {
		logf("obar: wallpaper state: %v", err)
	})
}

// saveWallpaperState records the last successfully applied path. A write
// failure is logged once and never blocks the change itself.
func saveWallpaperState(statePath, applied string, logf func(string, ...any)) {
	if statePath == "" {
		return
	}
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: applied}); err != nil {
		logWallpaperStateFailure(err, logf)
	}
}

var wallpaperStateFailureOnce sync.Once

// restoreWallpaper re-applies the remembered path after the bar's first frame
// for any output that does not already have a live detached swaybg showing the
// same file. A missing file, a path outside the scan roots or a missing swaybg
// logs once and leaves the bar untouched.
func restoreWallpaper(manager wallpaperApplier, roots []string, statePath string, outputs []string, logf func(string, ...any)) {
	restoredPath, skippedOutsideRoots, err := wallpaper.Restore(manager, roots, statePath, outputs)
	if skippedOutsideRoots {
		logf("obar: wallpaper restore: %s is gone or outside the wallpaper directories", restoredPath)
	}
	if err != nil {
		logf("obar: wallpaper restore: %v", err)
	}
}

// runWallpaperChange resolves one next/prev/random/set command against the
// current list and applies the chosen file to every output. It runs off the
// dispatch path; the returned string is the path the bar reports.
func runWallpaperChange(manager wallpaperApplier, roots []string, statePath string, outputs []string, verb, arg string) (string, error) {
	result, err := runWallpaperChangeResult(manager, roots, statePath, outputs, verb, arg)
	if err != nil {
		return "", err
	}
	logWallpaperStateFailure(result.StateErr, log.Printf)
	return result.Path, nil
}

func runWallpaperChangeResult(manager wallpaperApplier, roots []string, statePath string, outputs []string, verb, arg string) (wallpaper.ChangeResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return wallpaper.Change(ctx, manager, roots, statePath, outputs, verb, arg)
}

// logWallpaperRestoreOnce keeps a missing swaybg or a deleted wallpaper to one
// startup line.
var wallpaperRestoreLogOnce sync.Once

func logWallpaperRestoreOnce(format string, args ...any) {
	wallpaperRestoreLogOnce.Do(func() {
		log.Printf(format, args...)
	})
}
