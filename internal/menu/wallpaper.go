package menu

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
	xdraw "golang.org/x/image/draw"
)

// The Phase 12 picker is a custom card page like the calendar and the editor:
// a Tide-style horizontal carousel with one large centre preview and four dim
// side previews. Paging and recentring never leave the card, and only the
// centre preview applies a wallpaper.
const (
	wallpaperVisibleCards = 5
	wallpaperSlotRange    = 3
	wallpaperPageStep     = 3
	wallpaperSearchLimit  = 64
	wallpaperSearchGlyph  = '\uf002'
)

var wallpaperSearchPlaceholder = "search wallpapers..."

// WallpaperCard is one scanned wallpaper in the picker. The path is what the
// caller applies; the name is the file name under the preview.
type WallpaperCard struct {
	Path string
	Name string
}

// WallpaperNeed is one preview size the picker wants rendered for a file. The
// caller decodes these off the dispatch path with the shared cache; the picker
// only stores the finished rectangles.
type WallpaperNeed struct {
	Path   string
	Width  int32
	Height int32
}

type wallpaperThumbKey struct {
	path          string
	width, height int32
}

// wallpaperState owns the scanned cards, the centred index and the thumbnails
// that arrived for them. onApply runs while the card stays open; onVisible asks
// the caller for the previews the five visible slots still lack.
type wallpaperState struct {
	cards         []WallpaperCard
	matches       []WallpaperCard
	query         string
	index         int
	random        func(int) int
	randomPending bool
	errorText     string
	emptyText     string
	scanning      bool
	thumbs        map[wallpaperThumbKey]*image.NRGBA
	thumbOrder    []wallpaperThumbKey
	requested     map[wallpaperThumbKey]bool
	onApply       func(path string)
	onVisible     func([]WallpaperNeed)
}

type wallpaperCardDraw struct {
	slot  int32
	path  string
	name  string
	large *image.NRGBA
	small *image.NRGBA
}

type wallpaperDraw struct {
	cards     []wallpaperCardDraw
	query     string
	errorText string
	emptyText string
	scanning  bool
}

func newWallpaperState(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func([]WallpaperNeed)) *wallpaperState {
	if random == nil {
		random = func(int) int { return 0 }
	}
	state := &wallpaperState{
		emptyText: emptyText,
		scanning:  scanning,
		random:    random,
		thumbs:    make(map[wallpaperThumbKey]*image.NRGBA),
		requested: make(map[wallpaperThumbKey]bool),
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
	if len(s.matches) == 0 {
		return 0
	}
	if s.random == nil {
		return 0
	}
	index := s.random(len(s.matches))
	if index < 0 || index >= len(s.matches) {
		index = 0
	}
	return index
}

// rebuildMatches applies the case-insensitive filename filter and keeps the
// centred index inside the filtered list. Query edits reset the index via
// wallpaperSetQueryLocked; a scan page keeps the current card when it survives.
func (s *wallpaperState) rebuildMatches() {
	query := strings.ToLower(s.query)
	matches := make([]WallpaperCard, 0, len(s.cards))
	for _, card := range s.cards {
		if query == "" || strings.Contains(strings.ToLower(card.Name), query) {
			matches = append(matches, card)
		}
	}
	s.matches = matches
	if len(matches) == 0 {
		s.index = 0
		return
	}
	if s.index >= len(matches) {
		s.index = len(matches) - 1
	}
	if s.index < 0 {
		s.index = 0
	}
}

// OpenWallpaperPicker opens the carousel on the shared card. The picker is not
// a bar module, so it always settles at the output centre. It may open with no
// cards while the scan runs; the caller publishes the completed list once.
// random picks the initial centre and is injected so tests are deterministic.
func (m *Menu) OpenWallpaperPicker(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func([]WallpaperNeed)) error {
	m.mu.Lock()
	if m.destroyed {
		m.mu.Unlock()
		return fmt.Errorf("menu: destroyed")
	}
	m.stopLayoutInteractionLocked()
	m.layout = nil
	m.calendar = nil
	m.wallpaper = newWallpaperState(cards, emptyText, scanning, random, onApply, onVisible)
	m.anchor = AnchorCenter
	m.cardWidth = m.wallpaperCardWidthLocked()
	m.stopWallpaperAnimationLocked()
	err := m.openLocked(Header{}, nil)
	needs := m.wallpaperRequestLocked()
	m.mu.Unlock()
	if err == nil && onVisible != nil && len(needs) > 0 {
		onVisible(needs)
	}
	return err
}

// wallpaperCardWidthLocked is the 960 px card, clamped to leave a 12 px margin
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

// wallpaperCardWidthFor is the pure width clamp, kept separate so narrow outputs
// are testable without a compositor.
func wallpaperCardWidthFor(screenWidth int32) int32 {
	width := theme.WallpaperMenuWidth
	if screenWidth > 0 {
		if available := screenWidth - 2*theme.WallpaperScreenMargin; available > 0 && available < width {
			width = available
		}
	}
	if width < 1 {
		width = 1
	}
	return width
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
	if len(m.wallpaper.matches) > 0 {
		current = m.wallpaper.matches[m.wallpaper.index].Path
	}
	m.wallpaper.rebuildMatches()
	if m.wallpaper.randomPending && len(m.wallpaper.matches) > 0 {
		// The open had no cards while the scan ran; the first page picks the
		// random initial centre instead of showing its first file.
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
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	needs := m.wallpaperRequestLocked()
	visible := m.wallpaper.onVisible
	m.mu.Unlock()
	if visible != nil && len(needs) > 0 {
		visible(needs)
	}
}

// SetWallpaperScanning clears the empty row only once the scan has finished,
// so an in-flight scan never flashes "no wallpapers found".
func (m *Menu) SetWallpaperScanning(scanning bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.wallpaper == nil {
		return
	}
	if m.wallpaper.scanning == scanning {
		return
	}
	m.wallpaper.scanning = scanning
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// SetWallpaperEmpty replaces the empty/error row's text.
func (m *Menu) SetWallpaperEmpty(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.wallpaper == nil || m.wallpaper.emptyText == text {
		return
	}
	m.wallpaper.emptyText = text
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// wallpaperSetQueryLocked replaces the filename filter, returns the carousel
// to its first match and asks for the previews the filtered row lacks. It
// stops any in-flight snap so the row cannot land on a hidden card.
func (m *Menu) wallpaperSetQueryLocked(query string) ([]WallpaperNeed, func([]WallpaperNeed)) {
	state := m.wallpaper
	if state == nil || state.query == query {
		return nil, nil
	}
	state.query = query
	state.index = 0
	state.errorText = ""
	state.rebuildMatches()
	m.stopWallpaperAnimationLocked()
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	return m.wallpaperRequestLocked(), state.onVisible
}

// SetWallpaperThumbnail stores one decoded preview and repaints. A closed card
// ignores a late decode, and an unknown size is simply kept for a later frame.
func (m *Menu) SetWallpaperThumbnail(path string, width, height int32, thumb *image.NRGBA) {
	if thumb == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.wallpaper == nil {
		return
	}
	key := wallpaperThumbKey{path: path, width: width, height: height}
	m.storeWallpaperThumbLocked(key, thumb)

	largeW, largeH, smallW, smallH := m.wallpaperNeedSizes()
	if width == largeW && height == largeH && (width != smallW || height != smallH) {
		smallKey := wallpaperThumbKey{path: path, width: smallW, height: smallH}
		if m.wallpaper.thumbs[smallKey] == nil {
			side := image.NewNRGBA(image.Rect(0, 0, int(smallW), int(smallH)))
			xdraw.ApproxBiLinear.Scale(side, side.Bounds(), thumb, thumb.Bounds(), xdraw.Src, nil)
			m.storeWallpaperThumbLocked(smallKey, side)
		}
	}

	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// storeWallpaperThumbLocked inserts one decoded preview and keeps the FIFO cap.
func (m *Menu) storeWallpaperThumbLocked(key wallpaperThumbKey, thumb *image.NRGBA) {
	if m.wallpaper == nil {
		return
	}
	if _, exists := m.wallpaper.thumbs[key]; !exists {
		m.wallpaper.thumbOrder = append(m.wallpaper.thumbOrder, key)
	}
	m.wallpaper.thumbs[key] = thumb
	delete(m.wallpaper.requested, key)
	for len(m.wallpaper.thumbOrder) > int(theme.WallpaperThumbLimit) {
		oldest := m.wallpaper.thumbOrder[0]
		m.wallpaper.thumbOrder = m.wallpaper.thumbOrder[1:]
		if oldest != key {
			delete(m.wallpaper.thumbs, oldest)
		}
	}
}

// SetWallpaperError replaces the carousel with one error row while keeping the
// card, search and centred file available for a retry.
func (m *Menu) SetWallpaperError(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.wallpaper == nil || m.wallpaper.errorText == text {
		return
	}
	m.wallpaper.errorText = text
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// wallpaperWrap maps any index into the card list, including a negative one.
func wallpaperWrap(index, count int) int {
	if count <= 0 {
		return 0
	}
	index %= count
	if index < 0 {
		index += count
	}
	return index
}

// wallpaperSlotWidth is a slot's preview width: 204 px at the centre and 159 px
// (204 x 0.78, floored) for both sides.
func wallpaperSlotWidth(slot int32) int32 {
	if slot == 0 {
		return theme.WallpaperPreviewWidth
	}
	return theme.WallpaperSidePreviewWidth
}

func wallpaperSlotHeight(slot int32) int32 {
	if slot == 0 {
		return theme.WallpaperPreviewHeight
	}
	return theme.WallpaperSidePreviewHeight
}

// wallpaperSlotLeft is a preview's left edge relative to the card, with the
// five centres on a 187 px pitch.
func wallpaperSlotLeft(cardWidth, slot int32) int32 {
	return cardWidth/2 + slot*theme.WallpaperSpacing - wallpaperSlotWidth(slot)/2
}

// wallpaperSlotTop centres the shorter side preview against the centre one.
func wallpaperSlotTop(slot int32) int32 {
	return (theme.WallpaperPreviewHeight - wallpaperSlotHeight(slot)) / 2
}

// wallpaperContentHeight is the carousel row: preview, the 4 px filename gap
// and the 22 px filename line.
func wallpaperContentHeight() int32 {
	return theme.WallpaperPreviewHeight + theme.WallpaperLabelGap + theme.WallpaperLabelHeight
}

// wallpaperBandsLocked mirrors the editor's band split: 12 px on the
// screen-facing edge and 10 px on the bar-attached edge. The picker carries
// both bands itself, so it does not depend on the caller's bar inset.
func (m *Menu) wallpaperBandsLocked() (top, bottom int32) {
	if m.placement.Position == theme.BarTop {
		return theme.MenuBarSideInset, theme.LayoutScreenEdgeInset
	}
	return theme.LayoutScreenEdgeInset - theme.MenuBorderWidth, theme.MenuBarSideInset
}

func (m *Menu) wallpaperPadsLocked() int32 {
	top, bottom := m.wallpaperBandsLocked()
	return top + bottom
}

// wallpaperSearchTopLocked is the search row's first pixel inside the card.
func (m *Menu) wallpaperSearchTopLocked() int32 {
	top, _ := m.wallpaperBandsLocked()
	return theme.MenuBorderWidth + top
}

// wallpaperCarouselTopLocked is the preview row's first pixel: the search
// field, its breath, then the carousel.
func (m *Menu) wallpaperCarouselTopLocked() int32 {
	return m.wallpaperSearchTopLocked() + theme.WallpaperSearchHeight + theme.WallpaperSearchGap
}

func (m *Menu) wallpaperCardHeightLocked() int32 {
	return theme.MenuBorderWidth + m.wallpaperPadsLocked() +
		theme.WallpaperSearchHeight + theme.WallpaperSearchGap + wallpaperContentHeight()
}

// wallpaperSearchRectLocked is the borderless search row in card-local logical
// pixels. The magnifier sits at WallpaperSearchIconInset and the text follows
// it; the row itself has no fill or border.
func (m *Menu) wallpaperSearchRectLocked() (left, top, width, height int32) {
	return 0, m.wallpaperSearchTopLocked(), m.cardWidth, theme.WallpaperSearchHeight
}

// wallpaperNeedSizes is the centre and side preview size in physical pixels.
func (m *Menu) wallpaperNeedSizes() (largeW, largeH, smallW, smallH int32) {
	return theme.WallpaperPreviewWidth * m.scale,
		theme.WallpaperPreviewHeight * m.scale,
		theme.WallpaperSidePreviewWidth * m.scale,
		theme.WallpaperSidePreviewHeight * m.scale
}

// wallpaperRequestLocked asks only for the centre-size preview of the five
// visible cards; the side size is scaled from it in memory. It marks each need
// so a repaint cannot queue the same decode twice.
func (m *Menu) wallpaperRequestLocked() []WallpaperNeed {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 {
		return nil
	}
	largeW, largeH, _, _ := m.wallpaperNeedSizes()
	var needs []WallpaperNeed
	for slot := int32(-(wallpaperVisibleCards / 2)); slot <= wallpaperVisibleCards/2; slot++ {
		index := wallpaperWrap(state.index+int(slot), len(state.matches))
		card := state.matches[index]
		key := wallpaperThumbKey{path: card.Path, width: largeW, height: largeH}
		if state.thumbs[key] != nil || state.requested[key] {
			continue
		}
		state.requested[key] = true
		needs = append(needs, WallpaperNeed{Path: card.Path, Width: largeW, Height: largeH})
	}
	return needs
}

// wallpaperDrawLocked snapshots enough slots to fill the row during a page
// snap; at rest only the centre and its two neighbours are inside the card.
func (m *Menu) wallpaperDrawLocked() *wallpaperDraw {
	state := m.wallpaper
	if state == nil {
		return nil
	}
	draw := &wallpaperDraw{query: state.query, errorText: state.errorText, emptyText: state.emptyText, scanning: state.scanning}
	if len(state.matches) == 0 {
		// A filter with no hit says so at once, even while more scan pages
		// are still arriving; only the no-cards case waits for the scan.
		if len(state.cards) > 0 {
			draw.emptyText = "no wallpapers found"
			draw.scanning = false
		}
		return draw
	}
	largeW, largeH, smallW, smallH := m.wallpaperNeedSizes()
	// Pick one slot per distinct card, nearest the centre first, so a short
	// filtered list never draws the same preview three times. The draw order
	// is then left to right, with the centre painted last and on top.
	entries := make(map[int32]wallpaperCardDraw, 7)
	used := make(map[int]bool, len(state.matches))
	for _, slot := range []int32{0, -1, 1, -2, 2, -3, 3} {
		index := wallpaperWrap(state.index+int(slot), len(state.matches))
		if used[index] {
			continue
		}
		used[index] = true
		card := state.matches[index]
		entries[slot] = wallpaperCardDraw{
			slot:  slot,
			path:  card.Path,
			name:  card.Name,
			large: state.thumbs[wallpaperThumbKey{path: card.Path, width: largeW, height: largeH}],
			small: state.thumbs[wallpaperThumbKey{path: card.Path, width: smallW, height: smallH}],
		}
	}
	for slot := int32(-wallpaperSlotRange); slot <= wallpaperSlotRange; slot++ {
		if entry, ok := entries[slot]; ok {
			draw.cards = append(draw.cards, entry)
		}
	}
	return draw
}

// wallpaperStepLocked moves the centred card by steps with wrap-around and
// starts the 200 ms snap. It reports the signed visual delta so a wrap or a
// page step still moves the row in the direction the owner sees.
func (m *Menu) wallpaperStepLocked(steps int) ([]WallpaperNeed, func([]WallpaperNeed)) {
	state := m.wallpaper
	if state == nil || steps == 0 || len(state.matches) < 2 {
		return nil, nil
	}
	count := len(state.matches)
	old := state.index
	next := wallpaperWrap(old+steps, count)
	if next == old {
		return nil, nil
	}
	actual := steps % count
	half := count / 2
	if actual > half {
		actual -= count
	}
	if actual < -half {
		actual += count
	}
	state.index = next
	if state.errorText != "" {
		state.errorText = ""
	}
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	if actual != 0 {
		// Start from the live offset so a held key continues the same motion
		// instead of jumping back to a fixed slot pitch.
		live := float64(m.wallpaperOffset.Load())
		m.startWallpaperSnapLocked(live + float64(actual)*float64(theme.WallpaperSpacing*m.scale))
	}
	return m.wallpaperRequestLocked(), state.onVisible
}

// wallpaperPressLocked maps a click in one preview slot: the centre applies,
// the sides recentre. A click in the card outside every slot is swallowed. The
// card stays open until the caller reports a successful apply.
func (m *Menu) wallpaperPressLocked(x, y int32, button uint32) (apply func(string), path string, needs []WallpaperNeed, visible func([]WallpaperNeed)) {
	if button != wl.BtnLeft || m.wallpaper == nil {
		return nil, "", nil, nil
	}
	slot, ok := m.wallpaperSlotAtLocked(x, y)
	if !ok {
		return nil, "", nil, nil
	}
	if slot != 0 {
		needs, visible = m.wallpaperStepLocked(int(slot))
		return nil, "", needs, visible
	}
	path, apply = m.wallpaperApplyLocked()
	return apply, path, nil, nil
}

// wallpaperApplyLocked reports the centred card's path and callback, or an
// empty path when there is nothing to apply.
func (m *Menu) wallpaperApplyLocked() (path string, apply func(string)) {
	state := m.wallpaper
	if state == nil || len(state.matches) == 0 {
		return "", nil
	}
	card := state.matches[wallpaperWrap(state.index, len(state.matches))]
	return card.Path, state.onApply
}

// wallpaperSlotAtLocked maps a card-local point to -2..2. The hit area includes
// the filename line under each preview.
func (m *Menu) wallpaperSlotAtLocked(x, y int32) (int32, bool) {
	if m.wallpaper == nil {
		return 0, false
	}
	card := m.cardRectLocked()
	if x < card.x || x >= card.x+card.w || y < card.y || y >= card.y+card.h {
		return 0, false
	}
	localX := x - card.x
	localY := y - card.y - m.wallpaperCarouselTopLocked()
	for slot := int32(-2); slot <= 2; slot++ {
		left := wallpaperSlotLeft(m.cardWidth, slot)
		top := wallpaperSlotTop(slot)
		width := wallpaperSlotWidth(slot)
		height := wallpaperSlotHeight(slot) + theme.WallpaperLabelGap + theme.WallpaperLabelHeight
		if localX >= left && localX < left+width && localY >= top && localY < top+height {
			return slot, true
		}
	}
	return 0, false
}

// startWallpaperSnapLocked starts one recentre motion from a live physical
// offset. The frame callback eases it to zero, so a still carousel owns no
// timer and a held key can extend the same motion.
func (m *Menu) startWallpaperSnapLocked(from float64) {
	m.animMu.Lock()
	m.animGeneration++
	m.wallpaperAnim = wallpaperAnimation{
		active:     true,
		start:      time.Now(),
		from:       from,
		to:         0,
		duration:   theme.WallpaperSnapDuration,
		generation: m.animGeneration,
	}
	m.animMu.Unlock()
	m.wallpaperOffset.Store(int32(math.Round(from)))
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// stopWallpaperAnimationLocked drops an in-flight snap, so a close or a fresh
// open never leaves a moved row behind.
func (m *Menu) stopWallpaperAnimationLocked() {
	m.animMu.Lock()
	m.animGeneration++
	m.wallpaperAnim = wallpaperAnimation{}
	m.animMu.Unlock()
	m.wallpaperOffset.Store(0)
}

// drawWallpaperSearch paints the borderless search row: a 14 px magnifier at
// x=26, then either a centred placeholder or the left-aligned query. The card
// already owns exclusive keyboard focus, so typing needs no click or focus step.
func (m *Menu) drawWallpaperSearch(canvas *render.Canvas, query string, card rect, top, scale int32, withContent func(color.RGBA) color.RGBA) {
	height := theme.WallpaperSearchHeight * scale
	face := m.faces
	ascent, descent, _ := face.Metrics()
	baseline := top + (height+int32(ascent)-int32(descent))/2

	iconFace := m.cardFace(m.faces.Action)
	glyph := string(wallpaperSearchGlyph)
	glyphWidth := int32(iconFace.MeasureString(glyph))
	glyphX := card.x + theme.WallpaperSearchIconInset*scale
	canvas.DrawString(iconFace, glyphX, baseline, glyph, withContent(theme.MenuSecondaryForeground))

	if query == "" {
		placeholderFace := m.cardFace(m.faces.Small)
		width := int32(placeholderFace.MeasureString(wallpaperSearchPlaceholder))
		canvas.DrawString(placeholderFace, card.x+(card.w-width)/2, baseline,
			wallpaperSearchPlaceholder, withContent(theme.MenuSecondaryForeground))
		return
	}
	textX := glyphX + glyphWidth + theme.WallpaperSearchTextGap*scale
	textWidth := card.x + card.w - theme.WallpaperSearchIconInset*scale - textX
	if textWidth < 0 {
		textWidth = 0
	}
	text := fitTextMiddleBy(face.MeasureString, query, textWidth)
	canvas.DrawString(face, textX, baseline, text, withContent(theme.MenuForeground))
}

// drawWallpaper paints the placeholders and decoded previews, the dim side
// overlay, the selected centre border and the filenames. Nothing scales at
// draw time: the cache already rendered both preview sizes.
func (m *Menu) drawWallpaper(canvas *render.Canvas, state *wallpaperDraw, card rect, top, scale int32, withContent func(color.RGBA) color.RGBA) {
	contentHeight := wallpaperContentHeight() * scale
	centreX := card.x + card.w/2
	m.drawWallpaperSearch(canvas, state.query, card, top, scale, withContent)
	carouselTop := top + (theme.WallpaperSearchHeight+theme.WallpaperSearchGap)*scale

	if state.errorText != "" {
		face := m.cardFace(m.faces.Small)
		ascent, descent, _ := face.Metrics()
		width := int32(face.MeasureString(state.errorText))
		baseline := carouselTop + (contentHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, centreX-width/2, baseline, state.errorText,
			withContent(theme.DangerForeground))
		return
	}

	if len(state.cards) == 0 {
		if state.scanning || state.emptyText == "" {
			return
		}
		face := m.cardFace(m.faces.Small)
		ascent, descent, _ := face.Metrics()
		width := int32(face.MeasureString(state.emptyText))
		baseline := carouselTop + (contentHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, centreX-width/2, baseline, state.emptyText,
			withContent(theme.MenuSecondaryForeground))
		return
	}

	offset := m.wallpaperOffset.Load()
	border := theme.MenuBorderWidth * scale
	sideDim := color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0x59}
	for _, entry := range state.cards {
		slot := entry.slot
		width := wallpaperSlotWidth(slot) * scale
		height := wallpaperSlotHeight(slot) * scale
		left := centreX + slot*theme.WallpaperSpacing*scale - width/2 + offset
		previewTop := carouselTop + wallpaperSlotTop(slot)*scale
		if left >= card.x+card.w || left+width <= card.x {
			continue
		}

		canvas.FillRect(left, previewTop, width, height, theme.MenuPanelBackground)
		canvas.FillRect(left, previewTop, width, border, theme.MenuDivider)
		canvas.FillRect(left, previewTop+height-border, width, border, theme.MenuDivider)
		canvas.FillRect(left, previewTop, border, height, theme.MenuDivider)
		canvas.FillRect(left+width-border, previewTop, border, height, theme.MenuDivider)

		thumb := entry.large
		if slot != 0 {
			thumb = entry.small
		}
		if thumb != nil {
			canvas.DrawImage(thumb, left, previewTop)
		}
		if slot != 0 {
			// Fading the preview towards the card surface is the 0.65 opacity
			// Tide gives its off-centre cards, without a second image copy.
			canvas.FillRect(left, previewTop, width, height, sideDim)
		} else {
			// A 2 px #d0d0d0 selection edge with a 1 px card-coloured gap
			// keeps the centre readable on a bright wallpaper.
			selected := withContent(theme.MenuForeground)
			thickness := 2 * scale
			canvas.FillRect(left, previewTop, width, thickness, selected)
			canvas.FillRect(left, previewTop+height-thickness, width, thickness, selected)
			canvas.FillRect(left, previewTop, thickness, height, selected)
			canvas.FillRect(left+width-thickness, previewTop, thickness, height, selected)
			gap := border
			canvas.FillRect(left+thickness, previewTop+thickness, width-2*thickness, gap, theme.MenuBackground)
			canvas.FillRect(left+thickness, previewTop+height-thickness-gap, width-2*thickness, gap, theme.MenuBackground)
			canvas.FillRect(left+thickness, previewTop+thickness, gap, height-2*thickness, theme.MenuBackground)
			canvas.FillRect(left+width-thickness-gap, previewTop+thickness, gap, height-2*thickness, theme.MenuBackground)
		}

		face := m.cardFace(m.faces.SmallBold)
		colour := theme.MenuForeground
		if slot != 0 {
			face = m.cardFace(m.faces.Tiny)
			colour = theme.MenuSecondaryForeground
		}
		labelWidth := width - 4*scale
		label := fitTextMiddleBy(face.MeasureString, entry.name, labelWidth)
		textWidth := int32(face.MeasureString(label))
		ascent, descent, _ := face.Metrics()
		labelTop := previewTop + height + theme.WallpaperLabelGap*scale
		baseline := labelTop + (theme.WallpaperLabelHeight*scale+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, left+(width-textWidth)/2, baseline, label, withContent(colour))
	}
}
