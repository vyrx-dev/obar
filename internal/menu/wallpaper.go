package menu

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
	xdraw "golang.org/x/image/draw"
)

// The wallpaper picker is a custom card page like the calendar and the editor:
// a horizontal carousel with one large centre preview and four dim side
// previews. Paging and recentring never leave the card, and only the centre
// preview applies a wallpaper.
const (
	wallpaperVisibleCards = 5
	wallpaperSlotRange    = wallpaperVisibleCards / 2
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
	picker *Menu
}

type wallpaperThumb struct {
	path         string
	large, small *image.NRGBA
}

// The menu owns exactly one outstanding decode. Every completion rechecks
// the current selection, so scrolling cannot build a backlog of old jobs.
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
	pointerX, pointerY int32
	inside             bool
	thumbs             []wallpaperThumb // most recently visible first, both sizes together
	inFlight           WallpaperNeed
	failed             map[string]bool
	onApply            func(path string)
	onVisible          func(WallpaperNeed)
}

type wallpaperCardDraw struct {
	slot  int32
	path  string
	name  string
	large *image.NRGBA
	small *image.NRGBA
}

type wallpaperDraw struct {
	hover     int32
	cards     []wallpaperCardDraw
	query     string
	errorText string
	emptyText string
	scanning  bool
}

func newWallpaperState(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func(WallpaperNeed)) *wallpaperState {
	if random == nil {
		random = func(int) int { return 0 }
	}
	state := &wallpaperState{
		emptyText: emptyText,
		scanning:  scanning,
		random:    random,
		failed:    make(map[string]bool),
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
func (m *Menu) OpenWallpaperPicker(cards []WallpaperCard, emptyText string, scanning bool, random func(int) int, onApply func(string), onVisible func(WallpaperNeed)) error {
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
	request := m.wallpaperRequestLocked()
	m.mu.Unlock()
	if err == nil && request != nil {
		request()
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

func wallpaperCardWidthFor(screenWidth int32) int32 {
	if screenWidth <= 0 {
		return theme.WallpaperMenuWidth
	}
	return wallpaperLayoutFor(screenWidth-2*theme.WallpaperScreenMargin, theme.MenuMaxCardHeight, 1, 0).width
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
// to its first match and asks for the previews the filtered row lacks. It
// stops any in-flight snap so the row cannot land on a hidden card.
func (m *Menu) wallpaperSetQueryLocked(query string) func() {
	state := m.wallpaper
	if state == nil || state.query == query {
		return nil
	}
	state.query = query
	state.index = 0
	state.errorText = ""
	state.rebuildMatches()
	m.stopWallpaperAnimationLocked()
	return m.wallpaperChangedLocked()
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

// SideThumbnail runs on the decode worker. Check the settled row before
// spending time scaling, then release the menu lock for the entire resize.
func (need WallpaperNeed) SideThumbnail(thumb *image.NRGBA) *image.NRGBA {
	m := need.picker
	if m == nil || thumb == nil {
		return nil
	}
	m.mu.Lock()
	layout := m.wallpaperLayoutLocked(0)
	wanted := m.wallpaperWantedLocked(need, layout)
	m.mu.Unlock()
	if !wanted {
		return nil
	}
	p := layout.slots[wallpaperSlotRange+1].preview
	side := image.NewNRGBA(image.Rect(0, 0, int(p.w), int(p.h)))
	xdraw.ApproxBiLinear.Scale(side, side.Bounds(), thumb, thumb.Bounds(), xdraw.Src, nil)
	return side
}

func (m *Menu) wallpaperWantedLocked(need WallpaperNeed, layout wallpaperLayout) bool {
	state := m.wallpaper
	if m.destroyed || !m.open || state == nil || state.inFlight != need {
		return false
	}
	focal := layout.slots[wallpaperSlotRange].preview
	return focal.w == need.Width && focal.h == need.Height && state.visible(need.Path, layout)
}

// SetWallpaperThumbnail rechecks visibility after scaling and delivery.
// Only a missing focal image indicates a decode failure.
func (m *Menu) SetWallpaperThumbnail(need WallpaperNeed, thumb, side *image.NRGBA) {
	m.mu.Lock()
	state := m.wallpaper
	if m.destroyed || !m.open || state == nil || state.inFlight != need {
		m.mu.Unlock()
		return
	}
	repaint := side != nil && thumb != nil && m.wallpaperWantedLocked(need, m.wallpaperLayoutLocked(0))
	state.inFlight = WallpaperNeed{}
	if thumb == nil {
		state.failed[need.Path] = true
	} else if repaint {
		state.thumbs = slices.Insert(state.thumbs, 0, wallpaperThumb{need.Path, thumb, side})
		const capacity = theme.WallpaperThumbLimit / 2
		if len(state.thumbs) > capacity {
			clear(state.thumbs[capacity:])
			state.thumbs = state.thumbs[:capacity]
		}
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

// wallpaperLayout is card-local, in physical pixels at the given scale.
// A preview retains its full image bounds. Only the part inside the card
// border contributes to hit testing, captions and thumbnail demand.
type wallpaperLayout struct {
	width, height int32
	search        rect
	snap          int32
	slots         [wallpaperVisibleCards]struct{ preview, label, hit rect }
}

// Limits are logical pixels after output margins or compositor configuration.
// Offset and all returned rectangles are physical pixels.
func wallpaperLayoutFor(availableW, availableH, scale, offset int32) wallpaperLayout {
	width := min(theme.WallpaperMenuWidth, max(1, availableW))
	top := theme.WallpaperSearchTop + theme.WallpaperSearchHeight + theme.WallpaperSearchGap
	bottom := theme.WallpaperLabelGap + theme.WallpaperLabelHeight + theme.MenuBarSideInset
	height := min(top+theme.WallpaperPreviewHeight+bottom, max(1, availableH))

	// Keep text at its normal size. Use whole 16:9 units so every scale
	// has identical logical edges, centring any remaining vertical space.
	units := max(0, min((height-top-bottom)/9, (width-2*theme.MenuBorderWidth)/16))
	sideUnits := (units*theme.WallpaperSidePreviewWidth + theme.WallpaperPreviewWidth/2) / theme.WallpaperPreviewWidth
	focalW, focalH := units*16*scale, units*9*scale
	sideW, sideH := sideUnits*16*scale, sideUnits*9*scale
	top = (top + max(0, height-top-bottom-units*9)/2) * scale
	width *= scale
	border := theme.MenuBorderWidth * scale
	gap := theme.WallpaperPreviewGap * scale
	margin := border + (theme.WallpaperSelectionWidth+theme.WallpaperSelectionGap)*scale
	snap := min(gap, max(0, (width-focalW)/2-margin))
	centre := width/2 + max(-snap, min(offset, snap))
	layout := wallpaperLayout{
		width: width, height: height * scale, snap: snap,
		search: rect{0, theme.WallpaperSearchTop * scale, width, theme.WallpaperSearchHeight * scale},
	}
	for i := range layout.slots {
		slot := int32(i) - wallpaperSlotRange
		p := rect{centre - focalW/2, top, focalW, focalH}
		if slot != 0 {
			x := centre + focalW/2 + gap + (max(slot, -slot)-1)*(sideW+gap)
			if slot < 0 {
				x = 2*centre - x - sideW
			}
			p = rect{x, top + (focalH-sideH)/2, sideW, sideH}
		}
		left, right := max(p.x, border), min(p.x+p.w, width-border)
		inset := theme.WallpaperLabelInset * scale
		label := rect{left + inset, p.y + p.h + theme.WallpaperLabelGap*scale, max(0, right-left-2*inset), theme.WallpaperLabelHeight * scale}
		box := &layout.slots[i]
		box.preview, box.label = p, label
		if right-left >= scale && p.h > 0 {
			box.hit = rect{left, p.y, right - left, label.y + label.h - p.y}
		}
	}
	return layout
}

func (m *Menu) wallpaperCardHeightLocked() int32 {
	return wallpaperLayoutFor(m.cardWidth, m.cardHeightLimitLocked(), 1, 0).height
}

func (m *Menu) wallpaperLayoutLocked(offset int32) wallpaperLayout {
	return wallpaperLayoutFor(min(m.cardWidth, m.surfaceW), min(m.height, m.surfaceH), m.scale, offset)
}

// A compositor may grant less space than requested. The first paint already
// clips to the buffer. Reconcile input and any pre-configure decodes here.
func (m *Menu) wallpaperConfigured(width, height int32) {
	m.mu.Lock()
	if !m.open || m.wallpaper == nil || width <= 0 || height <= 0 || (width == m.surfaceW && height == m.surfaceH) {
		m.mu.Unlock()
		return
	}
	before := m.wallpaperLayoutLocked(0).slots[wallpaperSlotRange].preview
	m.surfaceW, m.surfaceH = width, height
	after := m.wallpaperLayoutLocked(0).slots[wallpaperSlotRange].preview
	if before.w != after.w || before.h != after.h {
		m.wallpaper.thumbs = nil
	}
	update := m.wallpaperChangedLocked()
	m.mu.Unlock()
	update()
}

// wallpaperCatcherLocalLocked translates a screen-space catcher click into
// popup-local logical coordinates using the same physical-pixel plate geometry
// as cardRects so outside clicks after compositor resizing dismiss the picker
// instead of mapping into the focal preview.
func (m *Menu) wallpaperCatcherLocalLocked(x, y, screenHeight int32) (int32, int32, bool) {
	frame := m.drawState.Load()
	surfaceW, surfaceH := m.surfaceW, m.surfaceH
	if surfaceW <= 0 {
		surfaceW = m.cardWidth
	}
	if surfaceH <= 0 {
		surfaceH = m.height
	}
	scale := max(m.scale, 1)
	if frame == nil || surfaceW <= 0 || surfaceH <= 0 {
		return 0, 0, false
	}
	surfaceTop := m.cardTopLocked(screenHeight, surfaceH)
	localX := x - m.popupX
	localY := y - surfaceTop
	if localX < 0 || localX >= surfaceW || localY < 0 || localY >= surfaceH {
		return 0, 0, false
	}
	_, plate, ok := m.cardRects(frame, surfaceW*scale, surfaceH*scale, scale, m.progressValue())
	px, py := localX*scale, localY*scale
	if !ok || px < plate.x || px >= plate.x+plate.w || py < plate.y || py >= plate.y+plate.h {
		return 0, 0, false
	}
	return localX, localY, true
}

// Each successive offset adds a distinct index until the list is exhausted.
var wallpaperSlots = [wallpaperVisibleCards]int32{0, -1, 1, -2, 2}

func (s *wallpaperState) slots() []int32 {
	return wallpaperSlots[:min(len(s.matches), wallpaperVisibleCards)]
}

func (s *wallpaperState) card(slot int32) WallpaperCard {
	return s.matches[wallpaperWrap(s.index+int(slot), len(s.matches))]
}

func (s *wallpaperState) visible(path string, layout wallpaperLayout) bool {
	for _, slot := range s.slots() {
		if layout.slots[slot+wallpaperSlotRange].hit.w > 0 && s.card(slot).Path == path {
			return true
		}
	}
	return false
}

// Promote each visible pair together. A newly decoded pair can then only
// displace a path outside the five visible slots.
func (s *wallpaperState) thumbnail(path string) wallpaperThumb {
	for i, thumb := range s.thumbs {
		if thumb.path == path {
			copy(s.thumbs[1:i+1], s.thumbs[:i])
			s.thumbs[0] = thumb
			return thumb
		}
	}
	return wallpaperThumb{}
}

func (m *Menu) wallpaperRequestLocked() func() {
	state := m.wallpaper
	if state == nil || state.onVisible == nil || state.inFlight.Path != "" {
		return nil
	}
	// Request for the settled row. A partial snap must never leave a
	// missing card waiting for a frame callback to schedule its decode.
	layout := m.wallpaperLayoutLocked(0)
	focal := layout.slots[wallpaperSlotRange].preview
	for _, slot := range state.slots() {
		if layout.slots[slot+wallpaperSlotRange].hit.w == 0 {
			continue
		}
		path := state.card(slot).Path
		if state.failed[path] || state.thumbnail(path).large != nil {
			continue
		}
		need := WallpaperNeed{Path: path, Width: focal.w, Height: focal.h, picker: m}
		state.inFlight = need
		request := state.onVisible
		return func() { request(need) }
	}
	return nil
}

// wallpaperDrawLocked snapshots existing images only, never requesting or scaling.
func (m *Menu) wallpaperDrawLocked() *wallpaperDraw {
	state := m.wallpaper
	if state == nil {
		return nil
	}
	draw := &wallpaperDraw{hover: m.hover, query: state.query, errorText: state.errorText, emptyText: state.emptyText, scanning: state.scanning}
	if len(state.matches) == 0 {
		// A filter with no hit says so at once, even while more scan pages
		// are still arriving; only the no-cards case waits for the scan.
		if len(state.cards) > 0 {
			draw.emptyText = "no wallpapers found"
			draw.scanning = false
		}
		return draw
	}
	for _, slot := range state.slots() {
		card := state.card(slot)
		thumb := state.thumbnail(card.Path)
		draw.cards = append(draw.cards, wallpaperCardDraw{
			slot: slot, path: card.Path, name: card.Name, large: thumb.large, small: thumb.small,
		})
	}
	return draw
}

// Keep one gutter of directional motion for a single step. A page jump
// settles immediately. Neither can accrue displacement across input events.
func (m *Menu) wallpaperStepLocked(steps int) func() {
	state := m.wallpaper
	if state == nil || steps == 0 || len(state.matches) < 2 {
		return nil
	}
	next := wallpaperWrap(state.index+steps, len(state.matches))
	if next == state.index {
		m.animMu.Lock()
		active := m.wallpaperAnim.active
		m.animMu.Unlock()
		if !active {
			return nil
		}
	}
	state.index = next
	state.errorText = ""
	if snap := m.wallpaperLayoutLocked(0).snap; snap > 0 && (steps == 1 || steps == -1) {
		m.startWallpaperSnapLocked(int32(steps) * snap)
	} else {
		m.stopWallpaperAnimationLocked()
	}
	return m.wallpaperChangedLocked()
}

// wallpaperPressLocked maps a click in one preview slot: the centre applies,
// the sides recentre. A click in the card outside every slot is swallowed. The
// card stays open until the caller reports a successful apply.
func (m *Menu) wallpaperPressLocked(x, y int32, button uint32) (apply func(string), path string, update func()) {
	if button != wl.BtnLeft || m.wallpaper == nil {
		return nil, "", nil
	}
	slot, ok := m.wallpaperSlotAtLocked(x, y)
	if !ok {
		return nil, "", nil
	}
	if slot != 0 {
		return nil, "", m.wallpaperStepLocked(int(slot))
	}
	path, apply = m.wallpaperApplyLocked()
	return apply, path, nil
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

// Include the caption and use the same moving rectangles as the renderer.
func (m *Menu) wallpaperSlotAtLocked(x, y int32) (int32, bool) {
	if m.wallpaper == nil || m.wallpaper.errorText != "" {
		return 0, false
	}
	frame := m.drawState.Load()
	if frame == nil || x < 0 || x >= m.surfaceW || y < 0 || y >= m.surfaceH {
		return 0, false
	}
	card, plate, ok := m.cardRects(frame, m.surfaceW*m.scale, m.surfaceH*m.scale, m.scale, m.progressValue())
	x, y = x*m.scale, y*m.scale
	if !ok || x < plate.x || x >= plate.x+plate.w || y < plate.y || y >= plate.y+plate.h {
		return 0, false
	}
	x, y = x-card.x, y-card.y
	layout := m.wallpaperLayoutLocked(m.wallpaperOffset.Load())
	for _, slot := range m.wallpaper.slots() {
		box := layout.slots[slot+wallpaperSlotRange]
		p := box.hit
		if x >= p.x && x < p.x+p.w && y >= p.y && y < p.y+p.h {
			return slot, true
		}
	}
	return 0, false
}

func (m *Menu) refreshWallpaperHoverLocked() bool {
	state := m.wallpaper
	hover := int32(-1)
	if state.inside {
		if slot, ok := m.wallpaperSlotAtLocked(state.pointerX, state.pointerY); ok && slot != 0 {
			hover = slot + wallpaperSlotRange
		}
	}
	changed := hover != m.hover
	m.hover = hover
	return changed
}

func (m *Menu) startWallpaperSnapLocked(from int32) {
	m.animMu.Lock()
	m.wallpaperAnim = wallpaperAnimation{
		active: true, start: time.Now(), from: float64(from), duration: theme.WallpaperSnapDuration,
	}
	m.wallpaperOffset.Store(from)
	m.animMu.Unlock()
}

func (m *Menu) stopWallpaperAnimationLocked() {
	m.animMu.Lock()
	m.wallpaperAnim = wallpaperAnimation{}
	m.wallpaperOffset.Store(0)
	m.animMu.Unlock()
}

// drawWallpaperSearch paints the borderless search row: a 14 px magnifier at
// x=26, then either a centred placeholder or the left-aligned query. The card
// already owns exclusive keyboard focus, so typing needs no click or focus step.
func (m *Menu) drawWallpaperSearch(canvas *render.Canvas, query string, card rect, scale int32, withContent func(color.RGBA) color.RGBA) {
	height := card.h
	face := m.faces
	ascent, descent, _ := face.Metrics()
	baseline := card.y + (height+int32(ascent)-int32(descent))/2

	iconFace := m.cardFace(m.faces.Action)
	glyph := string(wallpaperSearchGlyph)
	glyphWidth := int32(iconFace.MeasureString(glyph))
	glyphX := card.x + theme.WallpaperSearchIconInset*scale
	canvas.DrawString(iconFace, glyphX, baseline, glyph, withContent(theme.MenuSecondaryForeground))

	if query == "" {
		placeholderFace := m.cardFace(m.faces.Small)
		available := card.w - 2*(glyphX-card.x+glyphWidth+theme.WallpaperSearchTextGap*scale)
		placeholder := fitTextMiddleBy(placeholderFace.MeasureString, wallpaperSearchPlaceholder, max(0, available))
		width := int32(placeholderFace.MeasureString(placeholder))
		canvas.DrawString(placeholderFace, card.x+(card.w-width)/2, baseline,
			placeholder, withContent(theme.MenuSecondaryForeground))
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
func (m *Menu) drawWallpaper(canvas *render.Canvas, state *wallpaperDraw, card rect, scale int32, withContent func(color.RGBA) color.RGBA) {
	layout := wallpaperLayoutFor(card.w/scale, card.h/scale, scale, m.wallpaperOffset.Load())
	search := layout.search
	search.x += card.x
	search.y += card.y
	m.drawWallpaperSearch(canvas, state.query, search, scale, withContent)
	centreX := card.x + card.w/2
	focal := layout.slots[wallpaperSlotRange]
	carouselTop := card.y + focal.preview.y
	contentHeight := focal.label.y + focal.label.h - focal.preview.y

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

	for _, entry := range state.cards {
		box := layout.slots[entry.slot+wallpaperSlotRange]
		p := box.preview
		if box.hit.w == 0 {
			continue
		}
		x, y := card.x+p.x, card.y+p.y
		thumb := entry.large
		face := m.cardFace(m.faces.Bold)
		colour := theme.MenuForeground
		if entry.slot != 0 {
			thumb = entry.small
			face = m.cardFace(m.faces.Tiny)
			colour = theme.MenuSecondaryForeground
		}
		if thumb == nil || thumb.Rect.Dx() != int(p.w) || thumb.Rect.Dy() != int(p.h) {
			canvas.FillRect(x, y, p.w, p.h, theme.MenuArtPlaceholder)
		} else {
			canvas.DrawImage(thumb, x, y)
		}
		if entry.slot == 0 {
			edge := theme.WallpaperSelectionWidth * scale
			canvas.StrokeRoundRectCorners(x, y, p.w, p.h, 0, 0, 0, 0, edge, withContent(theme.AccentForeground))
			canvas.StrokeRoundRectCorners(x+edge, y+edge, p.w-2*edge, p.h-2*edge, 0, 0, 0, 0, theme.WallpaperSelectionGap*scale, theme.MenuBackground)
		} else {
			canvas.FillRect(x, y, p.w, p.h, theme.WallpaperDimOverlay)
			if state.hover == entry.slot+wallpaperSlotRange {
				canvas.StrokeRoundRectCorners(x, y, p.w, p.h, 0, 0, 0, 0, theme.MenuBorderWidth*scale, withContent(theme.WallpaperHoverStroke))
			}
		}
		label := fitTextMiddleBy(face.MeasureString, entry.name, box.label.w)
		textWidth := int32(face.MeasureString(label))
		ascent, descent, _ := face.Metrics()
		baseline := card.y + box.label.y + (box.label.h+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, card.x+box.label.x+(box.label.w-textWidth)/2, baseline, label, withContent(colour))
	}
}
