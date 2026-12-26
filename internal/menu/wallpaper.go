package menu

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/carousel"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
	xdraw "golang.org/x/image/draw"
)

// The wallpaper picker is a custom card page like the calendar and the editor:
// a horizontal carousel with one large focal preview, side previews and outer
// peeks. Paging and recentring stay inside the card and only the focal card
// applies a wallpaper.
const (
	wallpaperSlotRange    = carousel.MaxSlot
	wallpaperDrawSlots    = carousel.SnapshotSlots
	wallpaperPageStep     = 3
	wallpaperSearchLimit  = 64
	wallpaperSearchGlyph  = "\uf002"
	wallpaperClearGlyph   = "\uf00d"
	wallpaperCheckGlyph   = "\uf00c"
	wallpaperMaxK         = 17
	wallpaperMinK         = 6
	wallpaperFullHeight   = 82
	wallpaperTooSmallText = "window too small"
)

var wallpaperSearchPlaceholder = "Search wallpapers…"

// WallpaperCard is one scanned wallpaper in the picker. The path is what the
// caller applies; the name is the file name under the preview. Size and
// ModTime are the scanned source metadata used to reject stale completions.
type WallpaperCard struct {
	Path    string
	Name    string
	Size    int64
	ModTime int64
}

// WallpaperNeed is one preview size the picker wants rendered for a file. The
// caller decodes these off the dispatch path with the shared cache; the picker
// only stores the finished rectangles. Source metadata and both target
// dimensions travel with the request so stale generations, geometry or source
// completions are rejected.
type WallpaperNeed struct {
	Path       string
	Size       int64
	ModTime    int64
	Width      int32
	Height     int32
	SideWidth  int32
	SideHeight int32
	// Seq is the menu's monotonic preview request sequence. The worker drops
	// any request older than the newest it has already accepted.
	Seq    uint64
	picker *Menu
}

type wallpaperKey struct {
	path    string
	size    int64
	modTime int64
}

type wallpaperThumb struct {
	path           string
	size, modTime  int64
	focalW, focalH int32
	sideW, sideH   int32
	large, small   *image.NRGBA
}

// The menu owns exactly one outstanding decode. Every completion rechecks the
// current selection, source metadata and target geometry, so scrolling or a
// configured-surface resize cannot build a backlog or insert stale previews.
type wallpaperState struct {
	cards              []WallpaperCard
	matches            []WallpaperCard
	query              string
	index              int
	random             func(int) int
	randomPending      bool
	errorText          string
	emptyText          string
	scanning           bool
	searching          bool
	appliedPath        string
	version            uint64
	pointerX, pointerY int32
	inside             bool
	thumbs             []wallpaperThumb
	inFlight           WallpaperNeed
	requestSeq         uint64
	failed             map[wallpaperKey]bool
	onApply            func(path string)
	onVisible          func(WallpaperNeed)
	captions           wallpaperCaptionCache
	searchCache        wallpaperSearchCache
	shortPrevValid     bool
	shortPrevCount     int
	shortPrevPos       [carousel.SnapshotSlots]float64
	lastResolved       [wallpaperDrawSlots]int
}

type wallpaperCaption struct {
	focalText  string
	sideText   string
	focalWidth int32
	sideWidth  int32
}

type wallpaperCaptionCache struct {
	valid         bool
	base, count   int
	version       uint64
	focalW, sideW int32
	scale         int32
	faces         *render.FaceSet
	entries       map[wallpaperKey]wallpaperCaption
}

type wallpaperSearchCache struct {
	valid            bool
	query            string
	placeholderText  string
	placeholderWidth int32
	queryText        string
	queryWidth       int32
	textX            int32
	textWidth        int32
	icon             bool
	fieldW           int32
	scale            int32
	faces            *render.FaceSet
}

type wallpaperSlotDraw struct {
	present    bool
	slot       int
	path       string
	large      *image.NRGBA
	small      *image.NRGBA
	focalText  string
	sideText   string
	focalWidth int32
	sideWidth  int32
	applied    bool
}

type wallpaperDraw struct {
	hover         int32
	slots         [wallpaperDrawSlots]wallpaperSlotDraw
	query         string
	queryText     string
	queryWidth    int32
	placeText     string
	placeWidth    int32
	errorText     string
	errorFitText  string
	errorFitWidth int32
	emptyText     string
	emptyFitText  string
	emptyFitWidth int32
	tooSmallText  string
	tooSmallWidth int32
	scanning      bool
	searching     bool
	appliedPath   string
	// Prebuilt face sets avoid allocating a temporary FaceSet on every paint.
	focalFace render.FaceSet
	sideFace  render.FaceSet
	textFace  render.FaceSet
	iconFace  render.FaceSet
	checkFace render.FaceSet
}

// wallpaperLayout is card-local, in physical pixels at the layout scale. It
// carries the floating metrics used by the fractional draw and hit-test paths.
type wallpaperLayout struct {
	width, height       int32
	scale               int32
	search, clear, clip rect
	showIcon            bool
	tooSmall            bool
	focalOnly           bool
	k                   int
	metrics             carousel.Metrics
	centerX, centerY    float64
	focalW, focalH      int32
	sideW, sideH        int32
}

func newWallpaperState(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func(WallpaperNeed)) *wallpaperState {
	if random == nil {
		random = func(int) int { return 0 }
	}
	state := &wallpaperState{
		emptyText: emptyText,
		scanning:  scanning,
		random:    random,
		failed:    make(map[wallpaperKey]bool),
		onApply:   onApply,
		onVisible: onVisible,
	}
	state.cards = append([]WallpaperCard(nil), cards...)
	state.rebuildMatches()
	if len(state.matches) > 0 {
		state.index = state.randomIndex()
	} else {
		state.randomPending = true
	}
	return state
}

// randomIndex is the uniformly random initial centre. The caller injects the
// source so tests are deterministic.
func (s *wallpaperState) randomIndex() int {
	if len(s.matches) == 0 || s.random == nil {
		return 0
	}
	index := s.random(len(s.matches))
	if index < 0 || index >= len(s.matches) {
		return 0
	}
	return index
}

// rebuildMatches applies the case-insensitive filename filter and keeps the
// target index inside the filtered list.
func (s *wallpaperState) rebuildMatches() {
	query := strings.ToLower(s.query)
	matches := make([]WallpaperCard, 0, len(s.cards))
	for _, card := range s.cards {
		if query == "" || strings.Contains(strings.ToLower(card.Name), query) {
			matches = append(matches, card)
		}
	}
	s.matches = matches
	s.version++
	s.shortPrevValid = false
	s.index = max(0, min(s.index, len(matches)-1))
}

// OpenWallpaperPicker opens the carousel on the shared card. The picker is not
// a bar module, so it always settles at the output centre. appliedPath is the
// optional remembered wallpaper path shown with an applied checkmark badge;
// it never changes the random initial browse selection.
func (m *Menu) OpenWallpaperPicker(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func(WallpaperNeed), appliedPath ...string) error {
	m.mu.Lock()
	if m.destroyed {
		m.mu.Unlock()
		return fmt.Errorf("menu: destroyed")
	}
	m.stopLayoutInteractionLocked()
	m.layout = nil
	m.calendar = nil
	state := newWallpaperState(cards, emptyText, scanning, random, onApply, onVisible)
	if len(appliedPath) > 0 {
		state.appliedPath = appliedPath[0]
	}
	m.wallpaper = state
	m.anchor = AnchorCenter
	m.cardWidth = m.wallpaperCardWidthLocked()
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.stopWallpaperAnimationLocked()
	err := m.openLocked(Header{}, nil)
	request := m.wallpaperRequestLocked()
	m.mu.Unlock()
	if err == nil && request != nil {
		request()
	}
	return err
}

// SetWallpaperApplied updates the remembered applied wallpaper independently
// of the browse selection. A successful interactive or IPC apply calls it so
// the checkmark badge follows the applied card while the picker stays open.
func (m *Menu) SetWallpaperApplied(path string) {
	m.mu.Lock()
	if m.destroyed || !m.open || m.wallpaper == nil || m.wallpaper.appliedPath == path {
		m.mu.Unlock()
		return
	}
	m.wallpaper.appliedPath = path
	m.publishDrawStateLocked()
	m.mu.Unlock()
	m.Invalidate()
}

// wallpaperCardWidthLocked is the 720 px card, clamped to leave a 12 px margin
// on each side of a narrower output.
func (m *Menu) wallpaperCardWidthLocked() int32 {
	screenWidth := int32(0)
	if m.output != nil && m.scale > 0 {
		if info := m.output.Snapshot(); info.Width > 0 {
			screenWidth = info.Width / m.scale
		}
	}
	return wallpaperCardWidthFor(screenWidth)
}

func wallpaperCardWidthFor(screenWidth int32) int32 {
	if screenWidth <= 0 {
		return theme.WallpaperMenuWidth
	}
	return wallpaperLayoutFor(screenWidth-2*theme.WallpaperScreenMargin, theme.MenuMaxCardHeight, 1).width
}

// AddWallpaperCards appends one scan page without resetting the centred card.
// A closed or non-picker card ignores it.
func (m *Menu) AddWallpaperCards(cards []WallpaperCard) {
	if len(cards) == 0 {
		return
	}
	m.mu.Lock()
	if m.destroyed || !m.open || m.wallpaper == nil {
		m.mu.Unlock()
		return
	}
	m.wallpaper.cards = append(m.wallpaper.cards, cards...)
	current := ""
	if len(m.wallpaper.matches) > 0 && m.wallpaper.index >= 0 && m.wallpaper.index < len(m.wallpaper.matches) {
		current = m.wallpaper.matches[m.wallpaper.index].Path
	}
	m.wallpaper.rebuildMatches()
	if m.wallpaper.randomPending && len(m.wallpaper.matches) > 0 {
		m.wallpaper.index = m.wallpaper.randomIndex()
		m.wallpaper.randomPending = false
	}
	if current != "" {
		for index, card := range m.wallpaper.matches {
			if card.Path == current {
				m.wallpaper.index = index
				break
			}
		}
	}
	update := m.wallpaperChangedLocked()
	m.mu.Unlock()
	update()
}

// SetWallpaperScanning clears the empty row only once the scan has finished,
// so an in-flight scan never flashes "no wallpapers found".
func (m *Menu) SetWallpaperScanning(scanning bool) {
	m.mu.Lock()
	if m.destroyed || !m.open || m.wallpaper == nil {
		m.mu.Unlock()
		return
	}
	if m.wallpaper.scanning == scanning {
		m.mu.Unlock()
		return
	}
	m.wallpaper.scanning = scanning
	m.publishDrawStateLocked()
	m.mu.Unlock()
	m.Invalidate()
}

// SetWallpaperEmpty replaces the empty/error row's text.
func (m *Menu) SetWallpaperEmpty(text string) {
	m.mu.Lock()
	if m.destroyed || !m.open || m.wallpaper == nil || m.wallpaper.emptyText == text {
		m.mu.Unlock()
		return
	}
	m.wallpaper.emptyText = text
	m.publishDrawStateLocked()
	m.mu.Unlock()
	m.Invalidate()
}

// wallpaperSetQueryLocked replaces the filename filter, returns the carousel
// to its first match, resets any in-flight motion and asks for the previews
// the filtered row lacks.
func (m *Menu) wallpaperSetQueryLocked(query string) func() {
	state := m.wallpaper
	if state == nil || state.query == query {
		return nil
	}
	state.query = query
	state.index = 0
	state.errorText = ""
	state.rebuildMatches()
	m.resetWallpaperMotionLocked()
	return m.wallpaperChangedLocked()
}

func (m *Menu) resetWallpaperMotionLocked() {
	m.animMu.Lock()
	m.wallpaperMotion.Reset()
	m.animMu.Unlock()
	m.wallpaperOffset.Store(math.Float64bits(0))
}

// wallpaperChangedLocked publishes the new row before requesting its first
// missing image. The caller runs the returned work after releasing m.mu.
func (m *Menu) wallpaperChangedLocked() func() {
	m.refreshWallpaperHoverLocked()
	m.publishDrawStateLocked()
	request := m.wallpaperRequestLocked()
	return func() {
		if request != nil {
			request()
		}
		m.Invalidate()
	}
}

func wallpaperNeedKey(card WallpaperCard) wallpaperKey {
	return wallpaperKey{path: card.Path, size: card.Size, modTime: card.ModTime}
}

// SideThumbnail runs on the decode worker. It checks the current geometry,
// source metadata and demand window before spending time scaling, then
// releases the menu lock for the entire resize.
func (need WallpaperNeed) SideThumbnail(thumb *image.NRGBA) *image.NRGBA {
	m := need.picker
	if m == nil || thumb == nil || need.SideWidth <= 0 || need.SideHeight <= 0 {
		return nil
	}
	m.mu.Lock()
	wanted := m.wallpaperNeedCurrentLocked(need)
	m.mu.Unlock()
	if !wanted {
		return nil
	}
	side := image.NewNRGBA(image.Rect(0, 0, int(need.SideWidth), int(need.SideHeight)))
	xdraw.ApproxBiLinear.Scale(side, side.Bounds(), thumb, thumb.Bounds(), xdraw.Src, nil)
	return side
}

// wallpaperDemandLocked resolves the live preview window into ordered match
// indices so need validation and preview requests share one demand model.
func (m *Menu) wallpaperDemandLocked() (layout wallpaperLayout, indices [carousel.DemandCapacity]int, count int, ok bool) {
	layout = m.wallpaperLayoutLocked()
	if layout.tooSmall || m.wallpaper == nil {
		return layout, indices, 0, false
	}
	motion := m.wallpaperMotionCopyLocked()
	slots, slotCount := carousel.PreviewSlots(motion, m.wallpaperNow())
	resolved := m.wallpaperResolveSlotsLocked(m.wallpaperBaseIndexLocked(), m.wallpaperOffsetFloat())
	matches := m.wallpaper.matches
	for i := 0; i < slotCount; i++ {
		slot := slots[i]
		if slot < -wallpaperSlotRange || slot > wallpaperSlotRange {
			continue
		}
		index := resolved[slot+wallpaperSlotRange]
		if index < 0 || index >= len(matches) {
			continue
		}
		indices[count] = index
		count++
	}
	return layout, indices, count, true
}

func (m *Menu) wallpaperNeedCurrentLocked(need WallpaperNeed) bool {
	if m.destroyed || !m.open || m.wallpaper == nil {
		return false
	}
	layout, indices, count, ok := m.wallpaperDemandLocked()
	if !ok {
		return false
	}
	fw, fh := layout.focalTarget()
	sw, sh := layout.sideTarget()
	if need.Width != fw || need.Height != fh || need.SideWidth != sw || need.SideHeight != sh {
		return false
	}
	for i := 0; i < count; i++ {
		card := m.wallpaper.matches[indices[i]]
		if card.Path == need.Path && card.Size == need.Size && card.ModTime == need.ModTime {
			return true
		}
	}
	return false
}

// SetWallpaperThumbnail rechecks visibility, geometry and source metadata after
// scaling and delivery. Only a missing focal image indicates a decode failure.
func (m *Menu) SetWallpaperThumbnail(need WallpaperNeed, thumb, side *image.NRGBA) {
	m.mu.Lock()
	state := m.wallpaper
	if m.destroyed || !m.open || state == nil || state.inFlight != need {
		m.mu.Unlock()
		return
	}
	state.inFlight = WallpaperNeed{}
	repaint := false
	current := m.wallpaperNeedCurrentLocked(need)
	if thumb == nil {
		if current {
			state.failed[wallpaperKey{path: need.Path, size: need.Size, modTime: need.ModTime}] = true
		}
	} else if (need.SideWidth == 0 || side != nil) && current {
		state.thumbs = slices.Insert(state.thumbs, 0, wallpaperThumb{
			path: need.Path, size: need.Size, modTime: need.ModTime,
			focalW: need.Width, focalH: need.Height,
			sideW: need.SideWidth, sideH: need.SideHeight,
			large: thumb, small: side,
		})
		const capacity = theme.WallpaperThumbLimit / 2
		if len(state.thumbs) > capacity {
			clear(state.thumbs[capacity:])
			state.thumbs = state.thumbs[:capacity]
		}
		repaint = true
	}
	if repaint {
		m.publishDrawStateLocked()
	}
	request := m.wallpaperRequestLocked()
	m.mu.Unlock()
	if request != nil {
		request()
	}
	if repaint {
		m.Invalidate()
	}
}

// SetWallpaperError replaces the carousel with one error row while keeping the
// card, search and centred file available for a retry.
func (m *Menu) SetWallpaperError(text string) {
	m.mu.Lock()
	if m.destroyed || !m.open || m.wallpaper == nil || m.wallpaper.errorText == text {
		m.mu.Unlock()
		return
	}
	m.wallpaper.errorText = text
	m.publishDrawStateLocked()
	m.mu.Unlock()
	m.Invalidate()
}

// wallpaperLayoutFor resolves the responsive picker geometry for an available
// card width/height (logical px before scale) at an output scale. Limit H is
// the card's available height; the returned height is 82 + 9*k so the bottom
// inset lands exactly at the card edge.
func wallpaperLayoutFor(availableW, availableH, scale int32) wallpaperLayout {
	if scale < 1 {
		scale = 1
	}
	widthLogical := min(theme.WallpaperMenuWidth, max(1, availableW))
	limitH := min(theme.WallpaperMenuHeight, max(1, availableH))
	clipWLogical := max(0, widthLogical-2*theme.WallpaperCarouselInset)
	maxWidthK := max(0, (clipWLogical-6)/16)
	maxHeightK := max(0, (limitH-wallpaperFullHeight)/9)
	k := min(wallpaperMaxK, maxWidthK, maxHeightK)
	fieldW := min(theme.WallpaperSearchWidth, max(0, widthLogical-32))
	fieldX := (widthLogical - fieldW) / 2
	search := rect{fieldX * scale, theme.WallpaperSearchTop * scale, fieldW * scale, theme.WallpaperSearchHeight * scale}
	clear := rect{
		search.x + search.w - theme.WallpaperSearchClearSize*scale,
		search.y + theme.WallpaperSearchClearInset*scale,
		theme.WallpaperSearchClearSize * scale,
		theme.WallpaperSearchClearSize * scale,
	}
	if k < wallpaperMinK {
		heightLogical := min(limitH, max(1, wallpaperFullHeight+9*k))
		return wallpaperLayout{
			width:     widthLogical * scale,
			height:    heightLogical * scale,
			scale:     scale,
			search:    search,
			clear:     clear,
			clip:      rect{theme.WallpaperCarouselInset * scale, 0, clipWLogical * scale, heightLogical * scale},
			tooSmall:  true,
			focalOnly: true,
			k:         int(k),
		}
	}
	focalWLogical, focalHLogical := 16*k, 9*k
	heightLogical := wallpaperFullHeight + focalHLogical
	s := float64(scale)
	width, height := widthLogical*scale, heightLogical*scale
	metrics := carousel.Metrics{
		FocalW: float64(focalWLogical) * s,
		FocalH: float64(focalHLogical) * s,
		SideW:  float64(theme.WallpaperSidePreviewWidth) * s,
		SideH:  float64(theme.WallpaperSidePreviewHeight) * s,
		FocalR: float64(theme.WallpaperFocalRadiusValue()) * float64(k) / float64(wallpaperMaxK) * s,
		SideR:  float64(theme.WallpaperSideRadiusValue()) * float64(k) / float64(wallpaperMaxK) * s,
		Gap:    float64(theme.WallpaperPreviewGap) * s,
	}
	return wallpaperLayout{
		width: width, height: height, scale: scale,
		search: search, clear: clear,
		clip:      rect{theme.WallpaperCarouselInset * scale, 0, clipWLogical * scale, height},
		showIcon:  fieldW >= 2*theme.WallpaperSearchPadX+theme.WallpaperSearchIconSize+theme.WallpaperSearchTextGap+theme.WallpaperSearchClearSize+48,
		focalOnly: k < wallpaperMaxK,
		k:         int(k),
		metrics:   metrics,
		centerX:   float64(width) / 2,
		centerY:   (float64(theme.WallpaperFocalTop) + float64(focalHLogical)/2) * s,
		focalW:    int32(focalWLogical) * scale,
		focalH:    int32(focalHLogical) * scale,
		sideW:     theme.WallpaperSidePreviewWidth * scale,
		sideH:     theme.WallpaperSidePreviewHeight * scale,
	}
}

func (l wallpaperLayout) focalTarget() (int32, int32) {
	if l.tooSmall {
		return 0, 0
	}
	return l.focalW, l.focalH
}

func (l wallpaperLayout) sideTarget() (int32, int32) {
	if l.tooSmall || l.focalOnly {
		return 0, 0
	}
	return l.sideW, l.sideH
}

func (l wallpaperLayout) visibleSlot(slot int, offset float64) (card carousel.Slot, left, right float64, full, ok bool) {
	card = carousel.CardAt(l.metrics, l.centerX, l.centerY, float64(slot)+offset)
	clipLeft := float64(l.clip.x)
	clipRight := float64(l.clip.x + l.clip.w)
	left = math.Max(card.Rect.X, clipLeft)
	right = math.Min(card.Rect.X+card.Rect.W, clipRight)
	ok = right > left && (slot == 0 || right-left >= float64(theme.WallpaperSideMinVisible*l.scale))
	full = ok && card.Rect.X >= clipLeft-1e-9 && card.Rect.X+card.Rect.W <= clipRight+1e-9
	return
}

func pointInRect(r rect, x, y int32) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func (m *Menu) wallpaperCardHeightLocked() int32 {
	return wallpaperLayoutFor(m.cardWidth, m.cardHeightLimitLocked(), 1).height
}

func (m *Menu) wallpaperLayoutLocked() wallpaperLayout {
	return wallpaperLayoutFor(min(m.cardWidth, m.surfaceW), min(m.height, m.surfaceH), m.scale)
}

// A compositor may grant less space than requested. The first paint already
// clips to the buffer. Reconcile input and any pre-configure decodes here.
func (m *Menu) wallpaperConfigured(width, height int32) {
	m.mu.Lock()
	if !m.open || m.wallpaper == nil || width <= 0 || height <= 0 || (width == m.surfaceW && height == m.surfaceH) {
		m.mu.Unlock()
		return
	}
	before := m.wallpaperLayoutLocked()
	m.surfaceW, m.surfaceH = width, height
	after := m.wallpaperLayoutLocked()
	if after.focalOnly {
		m.stopWallpaperAnimationLocked()
	}
	if before.focalW != after.focalW || before.focalH != after.focalH ||
		before.sideW != after.sideW || before.sideH != after.sideH ||
		before.tooSmall != after.tooSmall || before.focalOnly != after.focalOnly {
		m.wallpaper.thumbs = nil
		m.wallpaper.inFlight = WallpaperNeed{}
		m.wallpaper.captions.valid = false
		m.wallpaper.searchCache.valid = false
	}
	update := m.wallpaperChangedLocked()
	m.mu.Unlock()
	update()
}

// wallpaperCardPlateLocked resolves the configured surface size and the shared
// card/plate rectangles in physical pixels for both pointer entry points.
func (m *Menu) wallpaperCardPlateLocked() (card, plate rect, surfaceW, surfaceH, scale int32, ok bool) {
	frame := m.drawState.Load()
	surfaceW, surfaceH = m.surfaceW, m.surfaceH
	if surfaceW <= 0 {
		surfaceW = m.cardWidth
	}
	if surfaceH <= 0 {
		surfaceH = m.height
	}
	scale = max(m.scale, 1)
	if frame == nil || surfaceW <= 0 || surfaceH <= 0 {
		return rect{}, rect{}, 0, 0, 0, false
	}
	card, plate, ok = m.cardRects(frame, surfaceW*scale, surfaceH*scale, scale, m.progressValue())
	return card, plate, surfaceW, surfaceH, scale, ok
}

// wallpaperCatcherLocalLocked translates a screen-space catcher click into
// popup-local logical coordinates using the same physical-pixel plate geometry
// as cardRects so outside clicks after compositor resizing dismiss the picker
// instead of mapping into the focal preview.
func (m *Menu) wallpaperCatcherLocalLocked(x, y, screenHeight int32) (int32, int32, bool) {
	_, plate, surfaceW, surfaceH, scale, ok := m.wallpaperCardPlateLocked()
	if !ok {
		return 0, 0, false
	}
	localX := x - m.popupX
	localY := y - m.cardTopLocked(screenHeight, surfaceH)
	if localX < 0 || localX >= surfaceW || localY < 0 || localY >= surfaceH ||
		!pointInRect(plate, localX*scale, localY*scale) {
		return 0, 0, false
	}
	return localX, localY, true
}

func (m *Menu) wallpaperNow() time.Time {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now()
}

func (m *Menu) wallpaperOffsetFloat() float64 {
	return math.Float64frombits(m.wallpaperOffset.Load())
}

func (m *Menu) wallpaperMotionCopyLocked() carousel.Motion {
	m.animMu.Lock()
	motion := m.wallpaperMotion
	if motion.Duration <= 0 {
		motion.Duration = theme.WallpaperSnapDuration
	}
	m.animMu.Unlock()
	return motion
}

func (m *Menu) wallpaperMovingLocked() bool {
	motion := m.wallpaperMotionCopyLocked()
	if motion.Pending != 0 {
		return true
	}
	if !motion.Active {
		return false
	}
	_, active := motion.OffsetAt(m.wallpaperNow())
	return active
}

func (m *Menu) wallpaperBaseIndexLocked() int {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 {
		return 0
	}
	motion := m.wallpaperMotionCopyLocked()
	return carousel.WrapIndex(state.index, -motion.Pending, len(state.matches))
}

// wallpaperResolveSlotsLocked resolves every draw slot around base at the live
// offset. Short lists remember each item's previous visual position across a
// settled frame so a rest tie never flips a card across the centre.
func (m *Menu) wallpaperResolveSlotsLocked(base int, offset float64) [wallpaperDrawSlots]int {
	state := m.wallpaper
	if state == nil {
		return carousel.ResolvedSlots(0, 0, offset, nil)
	}
	count := len(state.matches)
	var preferred []float64
	if state.shortPrevValid && state.shortPrevCount == count &&
		count > 0 && count < carousel.SnapshotSlots && math.Abs(offset) <= 1e-9 {
		preferred = state.shortPrevPos[:count]
	}
	return carousel.ResolvedSlots(base, count, offset, preferred)
}

func (m *Menu) wallpaperRecordShortPositionsLocked(resolved [wallpaperDrawSlots]int, offset float64) {
	state := m.wallpaper
	count := len(state.matches)
	state.shortPrevPos = [carousel.SnapshotSlots]float64{}
	if count <= 0 || count >= carousel.SnapshotSlots {
		state.shortPrevValid = false
		state.shortPrevCount = 0
		return
	}
	for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
		if item := resolved[slot+wallpaperSlotRange]; item >= 0 && item < count {
			state.shortPrevPos[item] = float64(slot) + offset
		}
	}
	state.shortPrevCount = count
	state.shortPrevValid = true
}

// wallpaperSyncShortListLocked re-resolves a short list on every live frame and
// refreshes its previous visual positions right up to settlement. It reports
// whether the published slot assignment changed and must repaint.
func (m *Menu) wallpaperSyncShortListLocked() bool {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 || len(state.matches) >= carousel.SnapshotSlots {
		return false
	}
	offset := m.wallpaperOffsetFloat()
	base := m.wallpaperBaseIndexLocked()
	resolved := m.wallpaperResolveSlotsLocked(base, offset)
	m.wallpaperRecordShortPositionsLocked(resolved, offset)
	return resolved != state.lastResolved
}

func (s *wallpaperState) thumbnailFor(card WallpaperCard, layout wallpaperLayout) wallpaperThumb {
	key := wallpaperNeedKey(card)
	fw, fh := layout.focalTarget()
	sw, sh := layout.sideTarget()
	for i, thumb := range s.thumbs {
		if thumb.path != key.path || thumb.size != key.size || thumb.modTime != key.modTime ||
			thumb.focalW != fw || thumb.focalH != fh || thumb.sideW != sw || thumb.sideH != sh {
			continue
		}
		copy(s.thumbs[1:i+1], s.thumbs[:i])
		s.thumbs[0] = thumb
		return thumb
	}
	return wallpaperThumb{}
}

func (m *Menu) wallpaperRequestLocked() func() {
	state := m.wallpaper
	if state == nil || state.onVisible == nil || state.inFlight.Path != "" {
		return nil
	}
	layout, indices, count, ok := m.wallpaperDemandLocked()
	if !ok {
		return nil
	}
	focalW, focalH := layout.focalTarget()
	sideW, sideH := layout.sideTarget()
	for i := 0; i < count; i++ {
		card := state.matches[indices[i]]
		key := wallpaperNeedKey(card)
		if state.failed[key] {
			continue
		}
		thumb := state.thumbnailFor(card, layout)
		if thumb.large != nil && (sideW == 0 || thumb.small != nil) {
			continue
		}
		state.requestSeq++
		need := WallpaperNeed{
			Path: card.Path, Size: card.Size, ModTime: card.ModTime,
			Width: focalW, Height: focalH,
			SideWidth: sideW, SideHeight: sideH,
			Seq:    state.requestSeq,
			picker: m,
		}
		state.inFlight = need
		request := state.onVisible
		return func() { request(need) }
	}
	return nil
}

// wallpaperDrawFaces prebuilds the five picker face sets with the shared
// fallback chain so paint and caption fitting never allocate a temporary set.
func firstFace(a, b *render.Face) *render.Face {
	if a != nil {
		return a
	}
	return b
}

func wallpaperDrawFaces(faces *render.FaceSet) (focal, side, text, icon, check render.FaceSet) {
	if faces == nil {
		return
	}
	fallback := faces.Fallback
	iconPrimary := firstFace(firstFace(faces.Action, faces.Icon), firstFace(faces.Fallback, faces.Primary))
	focal = render.FaceSet{Primary: firstFace(faces.Bold, faces.Primary), Fallback: fallback}
	side = render.FaceSet{Primary: firstFace(faces.Small, faces.Primary), Fallback: fallback}
	text = render.FaceSet{Primary: faces.Primary, Fallback: fallback}
	icon = render.FaceSet{Primary: iconPrimary, Fallback: fallback}
	check = render.FaceSet{Primary: firstFace(faces.EventIcon, iconPrimary), Fallback: fallback}
	return
}

// wallpaperDrawLocked snapshots existing images only, never requesting or
// scaling. The snapshot has nine fixed slots and pre-fitted captions, search
// and fallback text, so every paint frame performs zero fitting allocations.
func (m *Menu) wallpaperDrawLocked() *wallpaperDraw {
	state := m.wallpaper
	if state == nil {
		return nil
	}
	layout := m.wallpaperLayoutLocked()
	offset := m.wallpaperOffsetFloat()
	base := m.wallpaperBaseIndexLocked()
	resolved := m.wallpaperResolveSlotsLocked(base, offset)
	m.ensureWallpaperCaptionsLocked(layout, resolved)
	m.ensureWallpaperSearchLocked(layout)
	draw := &wallpaperDraw{
		hover:       m.hover,
		query:       state.query,
		queryText:   state.searchCache.queryText,
		queryWidth:  state.searchCache.queryWidth,
		placeText:   state.searchCache.placeholderText,
		placeWidth:  state.searchCache.placeholderWidth,
		errorText:   state.errorText,
		emptyText:   state.emptyText,
		scanning:    state.scanning,
		searching:   state.searching,
		appliedPath: state.appliedPath,
	}
	draw.focalFace, draw.sideFace, draw.textFace, draw.iconFace, draw.checkFace = wallpaperDrawFaces(m.faces)
	state.lastResolved = resolved
	m.wallpaperRecordShortPositionsLocked(resolved, offset)
	if len(state.matches) == 0 {
		if len(state.cards) > 0 {
			draw.emptyText = "no wallpapers found"
			draw.scanning = false
		}
		m.fitWallpaperFallbackTextLocked(draw, layout)
		return draw
	}
	for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
		index := resolved[slot+wallpaperSlotRange]
		if index < 0 || index >= len(state.matches) {
			continue
		}
		card := state.matches[index]
		thumb := state.thumbnailFor(card, layout)
		caption := state.captions.entries[wallpaperNeedKey(card)]
		draw.slots[slot+wallpaperSlotRange] = wallpaperSlotDraw{
			present: true, slot: slot, path: card.Path,
			large: thumb.large, small: thumb.small,
			focalText: caption.focalText, sideText: caption.sideText,
			focalWidth: caption.focalWidth, sideWidth: caption.sideWidth,
			applied: state.appliedPath != "" && state.appliedPath == card.Path,
		}
	}
	m.fitWallpaperFallbackTextLocked(draw, layout)
	return draw
}

func fitWallpaperText(face *render.FaceSet, text string, limit int32) (string, int32) {
	if text == "" || face.Primary == nil {
		return "", 0
	}
	fit := fitTextMiddleBy(face.MeasureString, text, limit)
	if fit == "" {
		return "", 0
	}
	return fit, int32(face.MeasureString(fit))
}

// fitWallpaperFallbackTextLocked pre-fits the bounded-message, error and empty
// strings so paint never calls a text-fit helper or allocates a string.
func (m *Menu) fitWallpaperFallbackTextLocked(draw *wallpaperDraw, layout wallpaperLayout) {
	if layout.tooSmall {
		draw.tooSmallText, draw.tooSmallWidth = fitWallpaperText(
			&draw.textFace, wallpaperTooSmallText, max(0, layout.width-24*layout.scale))
		return
	}
	limit := max(0, layout.clip.w-24*layout.scale)
	draw.errorFitText, draw.errorFitWidth = fitWallpaperText(&draw.sideFace, draw.errorText, limit)
	draw.emptyFitText, draw.emptyFitWidth = fitWallpaperText(&draw.sideFace, draw.emptyText, limit)
}

func (m *Menu) ensureWallpaperCaptionsLocked(layout wallpaperLayout, resolved [wallpaperDrawSlots]int) {
	state := m.wallpaper
	if state == nil {
		return
	}
	cache := &state.captions
	if len(state.matches) == 0 {
		cache.valid = false
		return
	}
	base := m.wallpaperBaseIndexLocked()
	focalW, _ := layout.focalTarget()
	sideW, _ := layout.sideTarget()
	if sideW == 0 {
		sideW = theme.WallpaperSidePreviewWidth * layout.scale
	}
	if cache.valid && cache.base == base && cache.count == len(state.matches) &&
		cache.version == state.version && cache.focalW == focalW && cache.sideW == sideW &&
		cache.scale == layout.scale && cache.faces == m.faces {
		return
	}
	if cache.entries == nil {
		cache.entries = make(map[wallpaperKey]wallpaperCaption, wallpaperDrawSlots)
	} else {
		clear(cache.entries)
	}
	cache.valid, cache.base, cache.count = true, base, len(state.matches)
	cache.version, cache.focalW, cache.sideW = state.version, focalW, sideW
	cache.scale, cache.faces = layout.scale, m.faces
	if m.faces == nil {
		return
	}
	focalSet, sideSet, _, _, _ := wallpaperDrawFaces(m.faces)
	focalMeasure := func(r rune) int32 { return int32(focalSet.MeasureString(string(r))) }
	sideMeasure := func(r rune) int32 { return int32(sideSet.MeasureString(string(r))) }
	for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
		index := resolved[slot+wallpaperSlotRange]
		if index < 0 || index >= len(state.matches) {
			continue
		}
		card := state.matches[index]
		key := wallpaperNeedKey(card)
		if _, exists := cache.entries[key]; exists {
			continue
		}
		focalText := render.EllipsizeMiddle(focalMeasure, card.Name, focalW)
		sideText := render.EllipsizeMiddle(sideMeasure, card.Name, sideW)
		cache.entries[key] = wallpaperCaption{
			focalText: focalText, sideText: sideText,
			focalWidth: int32(focalSet.MeasureString(focalText)),
			sideWidth:  int32(sideSet.MeasureString(sideText)),
		}
	}
}

func (m *Menu) ensureWallpaperSearchLocked(layout wallpaperLayout) {
	state := m.wallpaper
	if state == nil {
		return
	}
	cache := &state.searchCache
	textX, textW := layout.searchTextArea()
	if cache.valid && cache.query == state.query && cache.fieldW == layout.search.w &&
		cache.scale == layout.scale && cache.faces == m.faces && cache.icon == layout.showIcon &&
		cache.textX == textX && cache.textWidth == textW {
		return
	}
	*cache = wallpaperSearchCache{
		valid: true, query: state.query, fieldW: layout.search.w, scale: layout.scale,
		faces: m.faces, icon: layout.showIcon, textX: textX, textWidth: textW,
	}
	if m.faces == nil || m.faces.Primary == nil {
		return
	}
	face := render.FaceSet{Primary: m.faces.Primary, Fallback: m.faces.Fallback}
	measure := func(r rune) int32 { return int32(face.MeasureString(string(r))) }
	cache.placeholderText = render.EllipsizeMiddle(measure, wallpaperSearchPlaceholder, textW)
	cache.placeholderWidth = int32(face.MeasureString(cache.placeholderText))
	if state.query != "" {
		cache.queryText = fitTextTail(measure, state.query, textW)
		cache.queryWidth = int32(face.MeasureString(cache.queryText))
	}
}

func (l wallpaperLayout) searchTextArea() (int32, int32) {
	pad := theme.WallpaperSearchPadX * l.scale
	x := l.search.x + pad
	if l.showIcon {
		x += (theme.WallpaperSearchIconSize + theme.WallpaperSearchTextGap) * l.scale
	}
	// The field width is fixed for a layout, so the clear affordance is always
	// reserved; placeholder and query keep the same origin.
	right := l.clear.x - 4*l.scale
	return x, max(0, right-x)
}

// fitTextTail trims an overflowing query to its trailing suffix with a
// leading ellipsis, keeping the most recently typed characters visible.
func fitTextTail(measure func(rune) int32, text string, maxWidth int32) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	total := int32(0)
	for _, r := range text {
		total += measure(r)
	}
	if total <= maxWidth {
		return text
	}
	const ellipsis = '…'
	ellipsisWidth := measure(ellipsis)
	if ellipsisWidth > maxWidth {
		return ""
	}
	budget := maxWidth - ellipsisWidth
	tailWidth := int32(0)
	start := len(text)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		width := measure(r)
		if tailWidth+width > budget {
			break
		}
		tailWidth += width
		start -= size
	}
	if start == 0 {
		return text
	}
	return string(ellipsis) + text[start:]
}

// wallpaperStepLocked advances the target selection by steps and starts or
// retargets the bounded fractional carousel motion. Page jumps and focal-only
// geometry bypass this through wallpaperJumpLocked. The selection target
// updates immediately; Pending queues any excess visual steps for Advance.
func (m *Menu) wallpaperStepLocked(steps int) func() {
	state := m.wallpaper
	if state == nil || steps == 0 || len(state.matches) < 2 {
		return nil
	}
	layout := m.wallpaperLayoutLocked()
	if layout.tooSmall {
		return nil
	}
	if layout.focalOnly {
		return m.wallpaperJumpLocked(steps)
	}
	now := m.wallpaperNow()
	m.animMu.Lock()
	if m.wallpaperMotion.Duration <= 0 {
		m.wallpaperMotion.Duration = theme.WallpaperSnapDuration
	}
	m.wallpaperMotion.Step(steps, now)
	offset, _ := m.wallpaperMotion.OffsetAt(now)
	m.animMu.Unlock()
	m.wallpaperOffset.Store(math.Float64bits(offset))
	state.index = carousel.WrapIndex(state.index+steps, 0, len(state.matches))
	state.errorText = ""
	return m.wallpaperChangedLocked()
}

// wallpaperJumpLocked moves the selection by a multi-step page jump (or in
// focal-only mode) immediately and Resets the motion model.
func (m *Menu) wallpaperJumpLocked(steps int) func() {
	state := m.wallpaper
	if state == nil || steps == 0 || len(state.matches) < 2 {
		return nil
	}
	state.index = carousel.WrapIndex(state.index+steps, 0, len(state.matches))
	state.errorText = ""
	state.shortPrevValid = false
	m.resetWallpaperMotionLocked()
	return m.wallpaperChangedLocked()
}

// wallpaperPressLocked maps a click in one preview slot, the search field or
// the clear affordance. A click in the card outside every control is
// swallowed. The card stays open until the caller reports a successful apply;
// tooSmall cards close immediately with the bounded message.
func (m *Menu) wallpaperPressLocked(x, y int32, button uint32) (apply func(string), path string, update func(), closeCard bool) {
	if button != wl.BtnLeft || m.wallpaper == nil {
		return nil, "", nil, false
	}
	px, py, inside := m.wallpaperClickLocalLocked(x, y)
	if !inside {
		return nil, "", nil, false
	}
	state := m.wallpaper
	layout := m.wallpaperLayoutLocked()
	if layout.tooSmall {
		return nil, "", nil, true
	}
	if state.query != "" && pointInRect(layout.clear, px, py) {
		state.searching = true
		return nil, "", m.wallpaperSetQueryLocked(""), false
	}
	if pointInRect(layout.search, px, py) {
		if state.searching {
			return nil, "", nil, false
		}
		state.searching = true
		return nil, "", m.wallpaperChangedLocked(), false
	}
	blurred := false
	if state.searching {
		state.searching = false
		blurred = true
	}
	slot, ok := int32(0), false
	if !m.wallpaperMovingLocked() {
		slot, ok = m.wallpaperSlotAtLocalLocked(px, py)
	}
	if !ok {
		if blurred {
			return nil, "", m.wallpaperChangedLocked(), false
		}
		return nil, "", nil, false
	}
	if slot != 0 {
		return nil, "", m.wallpaperStepLocked(int(slot)), false
	}
	path, apply = m.wallpaperApplyLocked()
	if blurred && update == nil {
		update = m.wallpaperChangedLocked()
	}
	return apply, path, update, false
}

// wallpaperApplyLocked reports the centred card's path and callback, or an
// empty path when there is nothing to apply.
func (m *Menu) wallpaperApplyLocked() (path string, apply func(string)) {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 || m.wallpaperLayoutLocked().tooSmall {
		return "", nil
	}
	card := state.matches[carousel.WrapIndex(state.index, 0, len(state.matches))]
	return card.Path, state.onApply
}

func (m *Menu) wallpaperClickLocalLocked(x, y int32) (int32, int32, bool) {
	card, plate, surfaceW, surfaceH, scale, ok := m.wallpaperCardPlateLocked()
	if !ok || x < 0 || x >= surfaceW || y < 0 || y >= surfaceH {
		return 0, 0, false
	}
	px, py := x*scale, y*scale
	if !pointInRect(plate, px, py) || !pointInRect(card, px, py) {
		return 0, 0, false
	}
	return px - card.x, py - card.y, true
}

// Include the caption and use the same moving rectangles as the renderer.
func (m *Menu) wallpaperSlotAtLocked(x, y int32) (int32, bool) {
	px, py, ok := m.wallpaperClickLocalLocked(x, y)
	if !ok {
		return 0, false
	}
	return m.wallpaperSlotAtLocalLocked(px, py)
}

func (m *Menu) wallpaperSlotAtLocalLocked(px, py int32) (int32, bool) {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 || state.errorText != "" {
		return 0, false
	}
	layout := m.wallpaperLayoutLocked()
	if layout.tooSmall {
		return 0, false
	}
	offset := m.wallpaperOffsetFloat()
	resolved := m.wallpaperResolveSlotsLocked(m.wallpaperBaseIndexLocked(), offset)
	fx, fy := float64(px), float64(py)
	for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
		if (layout.focalOnly && slot != 0) || resolved[slot+wallpaperSlotRange] < 0 {
			continue
		}
		card, left, right, full, ok := layout.visibleSlot(slot, offset)
		if !ok {
			continue
		}
		top := card.Rect.Y
		bottom := card.Rect.Y + card.Rect.H
		if full {
			capHeight := theme.WallpaperSideCaptionHeight
			if card.Focus >= 0.5 {
				capHeight = theme.WallpaperFocalCaptionHeight
			}
			bottom += float64(theme.WallpaperCaptionGap+capHeight) * float64(layout.scale)
		}
		if fx >= left && fx < right && fy >= top && fy < bottom {
			return int32(slot), true
		}
	}
	return 0, false
}

func (m *Menu) refreshWallpaperHoverLocked() bool {
	state := m.wallpaper
	hover := int32(-1)
	if state != nil && state.inside && !m.wallpaperMovingLocked() {
		if slot, ok := m.wallpaperSlotAtLocked(state.pointerX, state.pointerY); ok && slot != 0 {
			hover = slot + wallpaperSlotRange
		}
	}
	changed := hover != m.hover
	m.hover = hover
	return changed
}

// stopWallpaperAnimationLocked resets the motion model and offset bits while
// keeping the 180 ms snap duration installed.
func (m *Menu) stopWallpaperAnimationLocked() {
	m.animMu.Lock()
	duration := m.wallpaperMotion.Duration
	if duration <= 0 {
		duration = theme.WallpaperSnapDuration
	}
	m.wallpaperMotion = carousel.Motion{Duration: duration}
	m.animMu.Unlock()
	m.wallpaperOffset.Store(math.Float64bits(0))
}

// drawWallpaper paints the search field, cards, applied badge, selection
// outline and captions. All text and image pointers come from the published
// snapshot; no fitting, scaling, requesting or allocation happens on a paint.
func (m *Menu) drawWallpaper(canvas *render.Canvas, state *wallpaperDraw, card rect, scale int32, withContent func(color.RGBA) color.RGBA) {
	layout := wallpaperLayoutFor(card.w/scale, card.h/scale, scale)
	if layout.tooSmall {
		m.drawWallpaperMessage(canvas, card, state, withContent)
		return
	}
	m.drawWallpaperSearch(canvas, state, layout, card, scale, withContent)
	if state.errorText != "" {
		m.drawWallpaperCentredText(canvas, card, state, layout, state.errorFitText, state.errorFitWidth,
			theme.DangerForeground, scale, withContent)
		return
	}
	if noWallpaperSlots(state) {
		if state.scanning || state.emptyText == "" {
			return
		}
		m.drawWallpaperCentredText(canvas, card, state, layout, state.emptyFitText, state.emptyFitWidth,
			theme.MenuSecondaryForeground, scale, withContent)
		return
	}
	// Keep the caller's plate clip intact so drawCardBorder can paint the
	// vertical hairlines after the carousel inset clip is restored.
	carouselCanvas := *canvas
	carouselCanvas.SetClip(layout.clip.x+card.x, layout.clip.y+card.y, layout.clip.w, layout.clip.h)
	canvas = &carouselCanvas
	offset := m.wallpaperOffsetFloat()
	order := carousel.OrderedSlots(offset)
	for _, slot := range order {
		entry := state.slots[slot+wallpaperSlotRange]
		if !entry.present || layout.focalOnly && slot != 0 {
			continue
		}
		geometry, _, _, fullVisible, ok := layout.visibleSlot(slot, offset)
		if !ok {
			continue
		}
		cr := carousel.Rect{
			X: float64(card.x) + geometry.Rect.X, Y: float64(card.y) + geometry.Rect.Y,
			W: geometry.Rect.W, H: geometry.Rect.H,
		}
		pixel := carousel.RoundPhysical(0, 0, cr, 1)
		radius := int32(math.Round(geometry.Radius))
		if entry.large != nil || entry.small != nil {
			m.drawWallpaperImage(canvas, &entry, geometry, cr)
		} else {
			canvas.FillRoundRect(pixel.X, pixel.Y, pixel.W, pixel.H, radius, theme.MenuArtPlaceholder)
		}
		if geometry.Focus < 0.999 {
			if alpha := uint8(math.Round(float64(theme.WallpaperDimOverlay.A) * (1 - geometry.Focus))); alpha > 0 {
				dim := theme.WallpaperDimOverlay
				dim.A = alpha
				canvas.FillRoundRect(pixel.X, pixel.Y, pixel.W, pixel.H, radius, dim)
			}
		}
		if state.hover == int32(slot+wallpaperSlotRange) && slot != 0 && geometry.Focus < 0.5 {
			hoverWidth := max(int32(1), int32(math.Round(float64(theme.WallpaperHoverWidth)*float64(scale))))
			canvas.StrokeRoundRectCorners(pixel.X-hoverWidth, pixel.Y-hoverWidth, pixel.W+2*hoverWidth, pixel.H+2*hoverWidth,
				radius+hoverWidth, radius+hoverWidth, radius+hoverWidth, radius+hoverWidth, hoverWidth,
				withContent(theme.WallpaperHoverStroke))
		}
		if geometry.Focus > 0.001 {
			m.drawWallpaperSelectionOutline(canvas, pixel, radius, geometry.Focus, scale, withContent)
		}
		if entry.applied {
			m.drawWallpaperAppliedBadge(canvas, state, cr, scale, withContent)
		}
		if !fullVisible {
			continue
		}
		captionY := cr.Y + cr.H + float64(theme.WallpaperCaptionGap)*float64(scale)
		if captionY >= float64(card.y)+float64(layout.height) {
			continue
		}
		face, text, textWidth := &state.sideFace, entry.sideText, entry.sideWidth
		captionHeight, colour := theme.WallpaperSideCaptionHeight*scale, theme.MenuSecondaryForeground
		if geometry.Focus >= 0.5 {
			face, text, textWidth = &state.focalFace, entry.focalText, entry.focalWidth
			captionHeight, colour = theme.WallpaperFocalCaptionHeight*scale, theme.MenuForeground
		}
		if text == "" || face.Primary == nil {
			continue
		}
		ascent, descent, _ := face.Metrics()
		baseline := int32(math.Round(captionY)) + (captionHeight+int32(ascent)-int32(descent))/2
		textX := int32(math.Round(cr.X+cr.W/2)) - textWidth/2
		canvas.DrawString(face, textX, baseline, text, withContent(colour))
	}
}

func noWallpaperSlots(state *wallpaperDraw) bool {
	for i := range state.slots {
		if state.slots[i].present {
			return false
		}
	}
	return true
}

func (m *Menu) drawWallpaperImage(canvas *render.Canvas, entry *wallpaperSlotDraw, geometry carousel.Slot, cr carousel.Rect) {
	useSmall := geometry.Focus <= 0.001 && entry.small != nil
	source := entry.large
	if useSmall || source == nil {
		source = entry.small
	}
	if source == nil {
		return
	}
	bounds := source.Bounds()
	if exactFloatRect(cr) && int32(bounds.Dx()) == int32(math.Round(cr.W)) &&
		int32(bounds.Dy()) == int32(math.Round(cr.H)) && (useSmall || geometry.Focus >= 0.999) {
		canvas.DrawImageRoundRect(source, int32(math.Round(cr.X)), int32(math.Round(cr.Y)), int32(math.Round(geometry.Radius)))
		return
	}
	canvas.DrawImageRoundRectFractional(source, cr.X, cr.Y, cr.W, cr.H, geometry.Radius)
}

func exactFloatRect(r carousel.Rect) bool {
	return r.X == math.Round(r.X) && r.Y == math.Round(r.Y) &&
		r.W == math.Round(r.W) && r.H == math.Round(r.H)
}

func (m *Menu) drawWallpaperSelectionOutline(canvas *render.Canvas, pixel carousel.PixelRect, radius int32, focus float64, scale int32, withContent func(color.RGBA) color.RGBA) {
	sep := max(int32(1), int32(math.Round(float64(theme.WallpaperSelectionGap)*float64(scale))))
	outline := max(int32(1), int32(math.Round(float64(theme.WallpaperSelectionWidth)*float64(scale))))
	dark := withContent(theme.MenuBackground)
	dark.A = uint8(math.Round(float64(dark.A) * focus))
	silver := withContent(theme.AccentForeground)
	silver.A = uint8(math.Round(float64(silver.A) * focus))
	if dark.A > 0 {
		canvas.StrokeRoundRectCorners(pixel.X-sep, pixel.Y-sep, pixel.W+2*sep, pixel.H+2*sep,
			radius+sep, radius+sep, radius+sep, radius+sep, sep, dark)
	}
	if silver.A > 0 {
		outer := sep + outline
		canvas.StrokeRoundRectCorners(pixel.X-outer, pixel.Y-outer, pixel.W+2*outer, pixel.H+2*outer,
			radius+outer, radius+outer, radius+outer, radius+outer, outline, silver)
	}
}

func (m *Menu) drawWallpaperAppliedBadge(canvas *render.Canvas, state *wallpaperDraw, cr carousel.Rect, scale int32, withContent func(color.RGBA) color.RGBA) {
	size := float64(theme.WallpaperAppliedBadgeSize) * float64(scale)
	inset := float64(theme.WallpaperAppliedBadgeInset) * float64(scale)
	radius := int32(math.Round(size / 2))
	cx := int32(math.Round(cr.X + cr.W - inset - size/2))
	cy := int32(math.Round(cr.Y + inset + size/2))
	canvas.FillCircle(cx, cy, radius, withContent(theme.MenuBackground))
	m.drawGlyphCentred(canvas, &state.checkFace, cx, cy, wallpaperCheckGlyph, withContent(theme.AccentForeground))
}

func (m *Menu) drawGlyphCentred(canvas *render.Canvas, face *render.FaceSet, cx, cy int32, text string, col color.RGBA) {
	if face == nil || face.Primary == nil {
		return
	}
	glyph, _ := utf8.DecodeRuneInString(text)
	bounds, ok := face.InkBounds(glyph)
	if !ok {
		return
	}
	penX := cx - int32(bounds.Dx())/2 - int32(bounds.Min.X)
	penY := cy - int32(bounds.Dy())/2 - int32(bounds.Min.Y)
	canvas.DrawString(face, penX, penY, text, col)
}

func (m *Menu) drawWallpaperSearch(canvas *render.Canvas, state *wallpaperDraw, layout wallpaperLayout, card rect, scale int32, withContent func(color.RGBA) color.RGBA) {
	field, clear := layout.search, layout.clear
	field.x += card.x
	field.y += card.y
	clear.x += card.x
	clear.y += card.y
	radius := min(int32(math.Round(float64(theme.WallpaperSearchRadiusValue())*float64(scale))), field.h/2)
	border := theme.MenuDivider
	if state.searching {
		border = theme.AccentForeground
	}
	borderWidth := max(int32(1), int32(math.Round(float64(theme.MenuBorderWidth)*float64(scale))))
	canvas.FillAndStrokeRoundRect(field.x, field.y, field.w, field.h,
		radius, radius, radius, radius, borderWidth,
		withContent(theme.MenuBoxFill), withContent(border))
	pad := theme.WallpaperSearchPadX * scale
	textX := field.x + pad
	if layout.showIcon {
		iconCX := field.x + pad + theme.WallpaperSearchIconSize*scale/2
		iconCY := field.y + field.h/2
		m.drawGlyphCentred(canvas, &state.iconFace, iconCX, iconCY, wallpaperSearchGlyph, withContent(theme.MenuSecondaryForeground))
		textX += (theme.WallpaperSearchIconSize + theme.WallpaperSearchTextGap) * scale
	}
	face := &state.textFace
	if face.Primary == nil {
		return
	}
	ascent, descent, _ := face.Metrics()
	baseline := field.y + (field.h+int32(ascent)-int32(descent))/2
	text, width, colour := state.placeText, state.placeWidth, theme.MenuSecondaryForeground
	if state.query != "" {
		text, width, colour = state.queryText, state.queryWidth, theme.MenuForeground
	}
	if text != "" {
		canvas.DrawString(face, textX, baseline, text, withContent(colour))
	}
	if state.searching {
		caretX := textX
		if state.query != "" {
			caretX = min(textX+width, field.x+field.w-pad)
		}
		caretH := 16 * scale
		canvas.FillRect(caretX, field.y+(field.h-caretH)/2, max(int32(1), scale), caretH, withContent(theme.MenuForeground))
	}
	if state.query != "" {
		cx, cy := clear.x+clear.w/2, clear.y+clear.h/2
		m.drawGlyphCentred(canvas, &state.iconFace, cx, cy, wallpaperClearGlyph, withContent(theme.MenuSecondaryForeground))
	}
}

func (m *Menu) drawWallpaperMessage(canvas *render.Canvas, card rect, state *wallpaperDraw, withContent func(color.RGBA) color.RGBA) {
	// The too-small fallback is a bounded pre-fitted message inside the card;
	// no search field or thumbnails are drawn or hit-testable.
	face := &state.textFace
	text := state.tooSmallText
	if face.Primary == nil || text == "" {
		return
	}
	ascent, descent, _ := face.Metrics()
	baseline := card.y + (card.h+int32(ascent)-int32(descent))/2
	canvas.DrawString(face, card.x+(card.w-state.tooSmallWidth)/2, baseline, text, withContent(theme.MenuSecondaryForeground))
}

func (m *Menu) drawWallpaperCentredText(canvas *render.Canvas, card rect, state *wallpaperDraw, layout wallpaperLayout, text string, width int32, colour color.RGBA, scale int32, withContent func(color.RGBA) color.RGBA) {
	face := &state.sideFace
	if text == "" || face.Primary == nil {
		return
	}
	ascent, descent, _ := face.Metrics()
	top := card.y + 48*scale
	height := max(1, layout.height-48*scale-theme.WallpaperBottomInset*scale)
	baseline := top + (height+int32(ascent)-int32(descent))/2
	canvas.DrawString(face, card.x+card.w/2-width/2, baseline, text, withContent(colour))
}
