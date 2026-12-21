package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/theme"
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

// wallpaperMenuCards maps a scan page onto the card rows the picker draws.
func wallpaperMenuCards(files []wallpaper.File) []menu.WallpaperCard {
	cards := make([]menu.WallpaperCard, len(files))
	for i, file := range files {
		cards[i] = menu.WallpaperCard{Path: file.Path, Name: file.Name}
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
	outputs    []string
	path       string
	changed    bool
	err        error
}

// wallpaperCommandResult carries a successful CLI/IPC wallpaper change back to
// the main loop so its local notification is posted off the command goroutine.
type wallpaperCommandResult struct {
	path    string
	changed bool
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
	generation uint64
	need       menu.WallpaperNeed
	image      *image.NRGBA
	err        error
}

// randomWallpaperIndex is the uniformly random initial centre. menu takes the
// function as a parameter so tests inject a deterministic one.
func randomWallpaperIndex(count int) int {
	if count <= 0 {
		return 0
	}
	return rand.IntN(count)
}

const wallpaperScanPageSize = 24

// wallpaperWarmDelay keeps the cache backfill off the startup path. It starts
// once the first frame is on screen, so a cold start stays a single frame.
const wallpaperWarmDelay = 5 * time.Second

// wallpaperPreviewSizes maps the live bars' scales onto the exact physical
// preview sizes the picker requests, de-duplicated so two outputs at the same
// scale share one cache entry. The keys match because both sides call
// cacheKey with the same scaled width and height.
func wallpaperPreviewSizes(scales []int32) []wallpaper.PreviewSize {
	sizes := make([]wallpaper.PreviewSize, 0, len(scales))
	seen := make(map[wallpaper.PreviewSize]bool, len(scales))
	for _, scale := range scales {
		if scale < 1 {
			scale = 1
		}
		size := wallpaper.PreviewSize{
			Width:  int(theme.WallpaperPreviewWidth * scale),
			Height: int(theme.WallpaperPreviewHeight * scale),
		}
		if seen[size] {
			continue
		}
		seen[size] = true
		sizes = append(sizes, size)
	}
	return sizes
}

// startWallpaperWarm fills the preview cache once, one child at a time, after
// the first frame. It pauses while a picker is open and returns when the ctx is
// cancelled, so a shut-down bar leaves no child behind and a warm bar owns no
// timer. Without a preview tool it stays silent; the picker already logged it.
func startWallpaperWarm(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, dirs []string, pickerOpen *atomic.Bool, scales []int32) {
	if tool == nil {
		return
	}
	paused := func() bool { return pickerOpen != nil && pickerOpen.Load() }
	wallpaper.Warm(ctx, wallpaper.WarmOptions{
		Dirs:   dirs,
		Sizes:  wallpaperPreviewSizes(scales),
		Cache:  cache,
		Tool:   tool,
		Paused: paused,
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

// wallpaperPreviewRequest is one visible preview handed to the single decode
// worker. The worker drops a request whose generation a newer open replaced.
type wallpaperPreviewRequest struct {
	generation uint64
	need       menu.WallpaperNeed
}

// wallpaperPreviewWorker decodes visible previews one at a time. A persistent
// goroutine is cheaper and calmer than one goroutine per request, and stale
// generations are dropped before and after the decode.
type wallpaperPreviewWorker struct {
	latest   atomic.Uint64
	requests chan wallpaperPreviewRequest
	results  chan<- wallpaperThumbResult
	decode   func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error)

	cancelMu sync.Mutex
	cancel   context.CancelFunc
}

func newWallpaperPreviewWorker(decode func(context.Context, menu.WallpaperNeed) (*image.NRGBA, error), results chan<- wallpaperThumbResult) *wallpaperPreviewWorker {
	worker := &wallpaperPreviewWorker{
		requests: make(chan wallpaperPreviewRequest, 32),
		results:  results,
		decode:   decode,
	}
	go worker.run()
	return worker
}

// setGeneration makes gen the only generation worth decoding, cancels an
// in-flight child and drops queued requests from the previous one.
func (w *wallpaperPreviewWorker) setGeneration(generation uint64) {
	w.latest.Store(generation)
	w.cancelMu.Lock()
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	w.cancelMu.Unlock()
	for {
		select {
		case <-w.requests:
		default:
			return
		}
	}
}

func (w *wallpaperPreviewWorker) request(generation uint64, need menu.WallpaperNeed) {
	if generation != w.latest.Load() {
		return
	}
	select {
	case w.requests <- wallpaperPreviewRequest{generation: generation, need: need}:
	default:
	}
}

func (w *wallpaperPreviewWorker) run() {
	for request := range w.requests {
		if request.generation != w.latest.Load() {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		w.cancelMu.Lock()
		w.cancel = cancel
		w.cancelMu.Unlock()

		thumb, err := w.decode(ctx, request.need)
		cancel()

		w.cancelMu.Lock()
		w.cancel = nil
		w.cancelMu.Unlock()

		if request.generation != w.latest.Load() {
			continue
		}
		w.results <- wallpaperThumbResult{generation: request.generation, need: request.need, image: thumb, err: err}
	}
}

// decodeWallpaperThumbnail renders one preview through the shared cache. With
// the external tool the bar only decodes the small JPEG; without it only small
// sources are decoded in-process. The source stays out of the bar either way.
func decodeWallpaperThumbnail(ctx context.Context, cache *wallpaper.Cache, tool *wallpaper.PreviewTool, need menu.WallpaperNeed) (*image.NRGBA, error) {
	thumb, err := cache.Preview(ctx, need.Path, int(need.Width), int(need.Height), tool)
	if err != nil {
		return nil, err
	}
	return wallpaperNRGBA(thumb), nil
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

// applyWallpaperEverywhere starts one swaybg child per connector and joins the
// failures. A partial failure is still reported so the caller can keep the card
// or the CLI honest.
func applyWallpaperEverywhere(manager wallpaperApplier, outputs []string, path string) error {
	var failures []error
	for _, output := range outputs {
		if err := manager.Apply(output, path); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// applyWallpaper starts one swaybg child per known output off the dispatch
// path. A failure on any output is reported after the others finish.
func applyWallpaper(manager wallpaperApplier, generation uint64, outputs []string, path, previous string, out chan<- wallpaperApplyResult) {
	out <- wallpaperApplyResult{
		generation: generation,
		outputs:    outputs,
		path:       path,
		changed:    path != previous,
		err:        applyWallpaperEverywhere(manager, outputs, path),
	}
}

// saveWallpaperState records the last successfully applied path. A write
// failure is logged once and never blocks the change itself.
func saveWallpaperState(statePath, applied string, logf func(string, ...any)) {
	if statePath == "" {
		return
	}
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: applied}); err != nil {
		wallpaperStateFailureOnce.Do(func() {
			logf("obar: wallpaper state: %v", err)
		})
	}
}

var wallpaperStateFailureOnce sync.Once

// restoreWallpaper re-applies the remembered path after the bar's first frame
// for any output that does not already have a live detached swaybg showing the
// same file. A missing file, a path outside the scan roots or a missing swaybg
// logs once and leaves the bar untouched.
func restoreWallpaper(manager wallpaperApplier, roots []string, statePath string, outputs []string, logf func(string, ...any)) {
	if statePath == "" || len(outputs) == 0 {
		return
	}
	state := wallpaper.LoadState(statePath)
	if state.Path == "" {
		return
	}
	if !wallpaper.InRoots(state.Path, roots) {
		logf("obar: wallpaper restore: %s is gone or outside the wallpaper directories", state.Path)
		return
	}
	pending := outputs
	if activeChecker, ok := manager.(interface {
		IsActive(output, path string) bool
	}); ok {
		filtered := make([]string, 0, len(outputs))
		for _, output := range outputs {
			if !activeChecker.IsActive(output, state.Path) {
				filtered = append(filtered, output)
			}
		}
		pending = filtered
	}
	if len(pending) == 0 {
		return
	}
	if err := applyWallpaperEverywhere(manager, pending, state.Path); err != nil {
		logf("obar: wallpaper restore: %v", err)
	}
}

// runWallpaperChange resolves one next/prev/random/set command against the
// current list and applies the chosen file to every output. It runs off the
// dispatch path; the returned string is the path the bar reports.
func runWallpaperChange(manager wallpaperApplier, roots []string, statePath string, outputs []string, verb, arg string) (string, error) {
	if len(outputs) == 0 {
		return "", errors.New("no outputs")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	files, err := wallpaper.List(ctx, roots)
	if err != nil {
		return "", fmt.Errorf("scan: %w", err)
	}
	if len(files) == 0 {
		return "", errors.New("no wallpapers")
	}
	paths := make([]string, len(files))
	for index, file := range files {
		paths[index] = file.Path
	}
	var index int
	if verb == "set" {
		parsed, err := strconv.Atoi(arg)
		if err != nil || parsed < 0 || parsed >= len(paths) {
			return "", fmt.Errorf("index %s is outside 0-%d", arg, len(paths)-1)
		}
		index = parsed
	} else {
		found, ok := wallpaper.ChooseIndex(paths, wallpaper.LoadState(statePath).Path, verb, rand.IntN)
		if !ok {
			return "", fmt.Errorf("unknown wallpaper command %q", verb)
		}
		index = found
	}
	chosen := paths[index]
	if err := applyWallpaperEverywhere(manager, outputs, chosen); err != nil {
		return "", err
	}
	saveWallpaperState(statePath, chosen, log.Printf)
	return chosen, nil
}

// logWallpaperRestoreOnce keeps a missing swaybg or a deleted wallpaper to one
// startup line.
var wallpaperRestoreLogOnce sync.Once

func logWallpaperRestoreOnce(format string, args ...any) {
	wallpaperRestoreLogOnce.Do(func() {
		log.Printf(format, args...)
	})
}
