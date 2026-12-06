package menu

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// The Phase 13 layout editor is a custom card page, like the calendar: a quiet
// band of column labels over three equal lanes of module rows. Dragging a label
// moves the row between lanes or reorders it, and only a settled drop or toggle
// reports a change to the caller.
const (
	layoutColumnCount    = 3
	layoutHoldDelay      = 200 * time.Millisecond
	layoutMoveSlop       = 4
	layoutCheckboxPad    = 2
	layoutGripRightInset = 6
)

var (
	layoutColumnTitles = [layoutColumnCount]string{"left", "center", "right"}
	layoutCheckGlyph   = '\uf00c'
	layoutGripGlyph    = '\uf0c9'
)

// LayoutSection names the bar's three columns. The zero value is left, so a
// missing section from a caller still lands somewhere sane.
type LayoutSection int

const (
	LayoutLeft LayoutSection = iota
	LayoutCenter
	LayoutRight
)

func normaliseLayoutSection(section LayoutSection) LayoutSection {
	if section < LayoutLeft || section > LayoutRight {
		return LayoutRight
	}
	return section
}

// LayoutEntry is one module row in the editor. Label is display text; ID is the
// stable module id the caller maps back to its own layout.
type LayoutEntry struct {
	ID      string
	Label   string
	Enabled bool
	Section LayoutSection
}

type layoutPressKind int

const (
	layoutPressNone layoutPressKind = iota
	layoutPressCheckbox
	layoutPressRow
)

type layoutPress struct {
	kind    layoutPressKind
	section int
	index   int
	id      string
	x, y    int32
}

type layoutDrag struct {
	id            string
	fromSection   int
	fromIndex     int
	x, y          int32
	active        bool
	valid         bool
	targetSection int
	targetIndex   int
}

// layoutState owns the editor's mutable page: the three lanes, the row scroll
// and the one press or drag in flight. The callback is reported on a settled
// toggle or drop only.
type layoutState struct {
	columns [layoutColumnCount][]LayoutEntry
	scroll  int32

	onChange func([]LayoutEntry)

	press   layoutPress
	pressID uint64
	drag    *layoutDrag
	hold    *time.Timer
	holdSeq uint64
}

type layoutEntryDraw struct {
	ID      string
	Label   string
	Enabled bool
}

type layoutDraw struct {
	columns       [layoutColumnCount][]layoutEntryDraw
	scroll        int32
	cardHeight    int32
	barBottomPad  int32
	dragging      bool
	targetSection int
	targetIndex   int
	targetValid   bool
}

// OpenLayoutPanel opens the editor on the shared card. The panel is always
// centred on the output; entries is the current layout in file order, and
// onChange runs with the settled full order after a checkbox toggle or a drop.
func (m *Menu) OpenLayoutPanel(entries []LayoutEntry, onChange func([]LayoutEntry)) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.destroyed {
		return fmt.Errorf("menu: destroyed")
	}
	state := &layoutState{onChange: onChange}
	state.setEntries(entries)
	m.stopLayoutInteractionLocked()
	m.layout = state
	m.calendar = nil
	m.wallpaper = nil
	m.anchor = AnchorCenter
	m.cardWidth = theme.LayoutMenuWidth
	return m.openLocked(Header{}, nil)
}

// SetLayoutEntries refreshes an open editor after the caller applied a change.
// A closed or non-editor card ignores it.
func (m *Menu) SetLayoutEntries(entries []LayoutEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.layout == nil {
		return
	}
	if !m.layout.setEntries(entries) {
		return
	}
	m.layout.scroll = m.clampLayoutScrollLocked(m.layout.scroll)
	m.height = m.clampedCardHeightLocked(m.header, nil)
	m.publishDrawStateLocked()
	if m.popup != nil {
		_ = m.popup.SetSize(m.cardWidth, m.height)
		m.popup.Invalidate()
	}
}

// LayoutEntries returns the current lanes flattened section by section. It is
// used by a caller that wants the editor's own view before a change lands.
func (m *Menu) LayoutEntries() []LayoutEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.layout == nil {
		return nil
	}
	return m.layout.snapshot()
}

func (s *layoutState) setEntries(entries []LayoutEntry) bool {
	var columns [layoutColumnCount][]LayoutEntry
	for _, entry := range entries {
		section := normaliseLayoutSection(entry.Section)
		entry.Section = section
		columns[section] = append(columns[section], entry)
	}
	if layoutColumnsEqual(s.columns, columns) {
		return false
	}
	s.columns = columns
	return true
}

func layoutColumnsEqual(a, b [layoutColumnCount][]LayoutEntry) bool {
	for column := 0; column < layoutColumnCount; column++ {
		if len(a[column]) != len(b[column]) {
			return false
		}
		for index := range a[column] {
			if a[column][index] != b[column][index] {
				return false
			}
		}
	}
	return true
}

func (s *layoutState) snapshot() []LayoutEntry {
	entries := make([]LayoutEntry, 0, layoutEntryCount(s.columns))
	for column := 0; column < layoutColumnCount; column++ {
		for _, entry := range s.columns[column] {
			entry.Section = LayoutSection(column)
			entries = append(entries, entry)
		}
	}
	return entries
}

func layoutEntryCount(columns [layoutColumnCount][]LayoutEntry) int {
	count := 0
	for _, entries := range columns {
		count += len(entries)
	}
	return count
}

func layoutRowCount(columns [layoutColumnCount][]LayoutEntry) int32 {
	count := 0
	for _, entries := range columns {
		if len(entries) > count {
			count = len(entries)
		}
	}
	if count < 1 {
		count = 1
	}
	return int32(count)
}

// layoutColumnWidth is one lane's content width: the card less its 12 px inset
// on both sides and the two 8 px gaps, split three ways.
func layoutColumnWidth(cardWidth int32) int32 {
	width := (cardWidth - 2*theme.LayoutCardInset - 2*theme.LayoutColumnGap) / layoutColumnCount
	if width < 1 {
		width = 1
	}
	return width
}

// layoutColumnLeft is a lane's left edge relative to the card's left edge.
func layoutColumnLeft(cardWidth int32, column int) int32 {
	if column < 0 {
		column = 0
	}
	if column >= layoutColumnCount {
		column = layoutColumnCount - 1
	}
	return theme.LayoutCardInset + int32(column)*(layoutColumnWidth(cardWidth)+theme.LayoutColumnGap)
}

// layoutRowsOffset is the first row's content offset inside the card: the
// column labels, the breath under them and their divider come first.
func layoutRowsOffset() int32 {
	return theme.LayoutHeaderHeight + theme.LayoutLabelGap + theme.LayoutDividerHeight
}

// layoutBandsLocked splits the editor's vertical padding the way every card
// does: a 12 px band above the column labels and the shared 10 px band at the
// bottom of the card in both placements, so a top bar does not mirror it. The
// top value sits inside the card's 1 px border, the bottom one ends on the
// card's edge.
func (m *Menu) layoutBandsLocked() (top, bottom int32) {
	_, barBottom := m.barInsetPads()
	return theme.LayoutScreenEdgeInset - theme.MenuBorderWidth, barBottom
}

// layoutPadsLocked is how much of the card's height the two bands take.
func (m *Menu) layoutPadsLocked() int32 {
	top, bottom := m.layoutBandsLocked()
	return top + bottom
}

// layoutContentTopLocked is the editor's first content pixel inside the card:
// the screen-facing border plus the band above the label row.
func (m *Menu) layoutContentTopLocked() int32 {
	top, _ := m.layoutBandsLocked()
	return theme.MenuBorderWidth + top
}

func (m *Menu) layoutCardHeightLocked() int32 {
	base := theme.MenuBorderWidth + m.layoutPadsLocked() + layoutRowsOffset()
	rows := layoutRowCount(m.layout.columns)
	height := base + rows*theme.LayoutRowHeight
	limit := m.layoutHeightLimitLocked()
	if height > limit {
		rows = (limit - base) / theme.LayoutRowHeight
		if rows < 1 {
			rows = 1
		}
		height = base + rows*theme.LayoutRowHeight
	}
	return height
}

func (m *Menu) layoutHeightLimitLocked() int32 {
	limit := m.maxHeight
	if limit <= 0 {
		limit = theme.MenuMaxCardHeight
	}
	if m.output != nil {
		if info := m.output.Snapshot(); info.Height > 0 && m.scale > 0 {
			if available := info.Height/m.scale - m.placement.Offset() - 8; available > 0 && available < limit {
				limit = available
			}
		}
	}
	minimum := theme.MenuBorderWidth + m.layoutPadsLocked() + layoutRowsOffset() +
		theme.LayoutRowHeight
	if limit < minimum {
		limit = minimum
	}
	return limit
}

// layoutVisibleRows is how many whole rows fit between the column labels and the
// card's bar-side edge.
func (m *Menu) layoutVisibleRows(cardHeight int32) int32 {
	available := cardHeight - theme.MenuBorderWidth - m.layoutPadsLocked() - layoutRowsOffset()
	rows := available / theme.LayoutRowHeight
	if rows < 1 {
		rows = 1
	}
	return rows
}

func (m *Menu) layoutMaxScrollLocked() int32 {
	rows := layoutRowCount(m.layout.columns)
	visible := m.layoutVisibleRows(m.currentHeightLocked())
	if rows > visible {
		return rows - visible
	}
	return 0
}

func (m *Menu) clampLayoutScrollLocked(scroll int32) int32 {
	max := m.layoutMaxScrollLocked()
	if scroll < 0 {
		return 0
	}
	if scroll > max {
		return max
	}
	return scroll
}

const (
	layoutZoneNone = iota
	layoutZoneHeader
	layoutZoneCheckbox
	layoutZoneRow
	layoutZoneGrip
	layoutZoneLane
)

type layoutHit struct {
	section int
	index   int
	zone    int
}

// layoutColumnAt maps a card-local x to a lane, or -1 in an inset or gap.
func layoutColumnAt(cardWidth, x int32) int {
	width := layoutColumnWidth(cardWidth)
	for column := 0; column < layoutColumnCount; column++ {
		left := layoutColumnLeft(cardWidth, column)
		if x >= left && x < left+width {
			return column
		}
	}
	return -1
}

func (m *Menu) layoutHitAtLocked(x, y int32) (layoutHit, bool) {
	if m.layout == nil {
		return layoutHit{}, false
	}
	card := m.cardRectLocked()
	if x < card.x || x >= card.x+card.w || y < card.y || y >= card.y+card.h {
		return layoutHit{}, false
	}
	localX := x - card.x
	localY := y - card.y - m.layoutContentTopLocked()
	if localY < 0 {
		return layoutHit{}, false
	}
	rows := m.layoutVisibleRows(m.currentHeightLocked())
	rowsTop := layoutRowsOffset()
	rowsBottom := rowsTop + rows*theme.LayoutRowHeight
	if localY < theme.LayoutHeaderHeight {
		column := layoutColumnAt(m.cardWidth, localX)
		if column < 0 {
			return layoutHit{}, false
		}
		return layoutHit{section: column, zone: layoutZoneHeader}, true
	}
	if localY < rowsTop || localY >= rowsBottom {
		return layoutHit{}, false
	}
	column := layoutColumnAt(m.cardWidth, localX)
	if column < 0 {
		return layoutHit{}, false
	}
	row := (localY - rowsTop) / theme.LayoutRowHeight
	index := int(m.layout.scroll + row)
	entries := m.layout.columns[column]
	if index < 0 || index >= len(entries) {
		return layoutHit{section: column, index: index, zone: layoutZoneLane}, true
	}
	offset := localX - layoutColumnLeft(m.cardWidth, column)
	switch {
	case offset < theme.LayoutCheckboxHit+layoutCheckboxPad:
		return layoutHit{section: column, index: index, zone: layoutZoneCheckbox}, true
	case offset >= layoutColumnWidth(m.cardWidth)-theme.LayoutGripSize-layoutGripRightInset:
		return layoutHit{section: column, index: index, zone: layoutZoneGrip}, true
	default:
		return layoutHit{section: column, index: index, zone: layoutZoneRow}, true
	}
}

// layoutSlotAtLocked is the insertion slot in a lane nearest to y. The slot is
// a boundary from 0 to len(entries), measured with the source row still in the
// list; moveDragged adjusts for removing it.
func (m *Menu) layoutSlotAtLocked(section int, y int32) int {
	card := m.cardRectLocked()
	top := card.y + m.layoutContentTopLocked() + layoutRowsOffset()
	slot := int(math.Round(float64(y-top) / float64(theme.LayoutRowHeight)))
	slot += int(m.layout.scroll)
	if slot < 0 {
		slot = 0
	}
	if length := len(m.layout.columns[section]); slot > length {
		slot = length
	}
	return slot
}

// moveDragged removes the dragged entry and inserts it at the target slot of
// the target lane. It reports whether the visible order actually changed.
func (s *layoutState) moveDragged(section, slot int) bool {
	if s.drag == nil {
		return false
	}
	id := s.drag.id
	fromSection, fromIndex := s.drag.fromSection, s.drag.fromIndex
	if fromSection < 0 || fromSection >= layoutColumnCount ||
		fromIndex < 0 || fromIndex >= len(s.columns[fromSection]) ||
		s.columns[fromSection][fromIndex].ID != id {
		return false
	}
	section = int(normaliseLayoutSection(LayoutSection(section)))
	if slot < 0 {
		slot = 0
	}
	if section == fromSection {
		if slot > len(s.columns[section]) {
			slot = len(s.columns[section])
		}
		if slot == fromIndex || slot == fromIndex+1 {
			return false
		}
		if slot > fromIndex {
			slot--
		}
	} else if slot > len(s.columns[section]) {
		slot = len(s.columns[section])
	}
	entry := s.columns[fromSection][fromIndex]
	s.columns[fromSection] = append(s.columns[fromSection][:fromIndex], s.columns[fromSection][fromIndex+1:]...)
	entries := s.columns[section]
	entries = append(entries, LayoutEntry{})
	copy(entries[slot+1:], entries[slot:])
	entry.Section = LayoutSection(section)
	entries[slot] = entry
	s.columns[section] = entries
	return true
}

// layoutNearEdgeLocked reports whether the drag pointer is in the top or bottom
// row band and a scroll is still possible in that direction.
func (m *Menu) layoutNearEdgeLocked() bool {
	if m.layout == nil || m.layout.drag == nil || !m.layout.drag.active {
		return false
	}
	card := m.cardRectLocked()
	rows := m.layoutVisibleRows(m.currentHeightLocked())
	rowsTop := card.y + m.layoutContentTopLocked() + layoutRowsOffset()
	rowsBottom := rowsTop + rows*theme.LayoutRowHeight
	y := m.layout.drag.y
	max := m.layoutMaxScrollLocked()
	if y < rowsTop+theme.LayoutRowHeight && m.layout.scroll > 0 {
		return true
	}
	return y >= rowsBottom-theme.LayoutRowHeight && m.layout.scroll < max
}

// updateLayoutTargetLocked tracks the lane and insertion slot under the pointer
// and starts or stops the per-frame edge scroll.
func (m *Menu) updateLayoutTargetLocked(x, y int32) {
	drag := m.layout.drag
	if drag == nil || !drag.active {
		return
	}
	drag.x, drag.y = x, y
	hit, ok := m.layoutHitAtLocked(x, y)
	valid := ok
	if valid {
		drag.valid = true
		drag.targetSection = hit.section
		drag.targetIndex = m.layoutSlotAtLocked(hit.section, y)
	} else {
		drag.valid = false
	}
	m.layoutScrollOn.Store(m.layoutNearEdgeLocked())
}

func (m *Menu) startLayoutDragLocked(x, y int32) {
	state := m.layout
	if state == nil || state.press.kind != layoutPressRow {
		return
	}
	if state.press.section < 0 || state.press.section >= layoutColumnCount ||
		state.press.index < 0 || state.press.index >= len(state.columns[state.press.section]) ||
		state.columns[state.press.section][state.press.index].ID != state.press.id {
		state.press = layoutPress{}
		return
	}
	state.drag = &layoutDrag{
		id:          state.press.id,
		fromSection: state.press.section,
		fromIndex:   state.press.index,
		x:           x,
		y:           y,
		active:      true,
	}
	state.press = layoutPress{}
	m.updateLayoutTargetLocked(x, y)
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

func (s *layoutState) stopHold() {
	if s.hold != nil {
		s.hold.Stop()
		s.hold = nil
	}
	s.holdSeq++
}

func (s *layoutState) startHold(callback func(token uint64)) {
	s.stopHold()
	token := s.holdSeq
	s.hold = time.AfterFunc(layoutHoldDelay, func() { callback(token) })
}

func (m *Menu) layoutHoldElapsed(token uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.layout
	if state == nil || !m.open || state.holdSeq != token ||
		state.press.kind != layoutPressRow || state.drag != nil {
		return
	}
	state.hold = nil
	m.startLayoutDragLocked(state.press.x, state.press.y)
}

// stopLayoutInteractionLocked drops the in-flight press, drag and edge scroll.
// It is called on close, cancel and a fresh open so no pointer or timer state
// survives a closed card.
func (m *Menu) stopLayoutInteractionLocked() {
	if m.layout == nil {
		m.layoutScrollOn.Store(false)
		return
	}
	m.layout.stopHold()
	m.layout.press = layoutPress{}
	m.layout.drag = nil
	m.layoutScrollOn.Store(false)
}

// layoutScrollStep advances a held drag by one row when the pointer sits in the
// top or bottom row band. It runs from the compositor frame callback while the
// card is open, never from a timer, and stops as soon as the edge is left or
// the list end is reached.
func (m *Menu) layoutScrollStep() {
	m.mu.Lock()
	if !m.open || m.layout == nil || m.layout.drag == nil || !m.layout.drag.active {
		if m.layout != nil {
			m.layout.stopHold()
		}
		m.layoutScrollOn.Store(false)
		m.mu.Unlock()
		return
	}
	card := m.cardRectLocked()
	rows := m.layoutVisibleRows(m.currentHeightLocked())
	rowsTop := card.y + m.layoutContentTopLocked() + layoutRowsOffset()
	rowsBottom := rowsTop + rows*theme.LayoutRowHeight
	y := m.layout.drag.y
	old := m.layout.scroll
	if y < rowsTop+theme.LayoutRowHeight && m.layout.scroll > 0 {
		m.layout.scroll--
	} else if y >= rowsBottom-theme.LayoutRowHeight && m.layout.scroll < m.layoutMaxScrollLocked() {
		m.layout.scroll++
	}
	if m.layout.scroll != old {
		m.updateLayoutTargetLocked(m.layout.drag.x, m.layout.drag.y)
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
	}
	m.layoutScrollOn.Store(m.layoutNearEdgeLocked())
	m.mu.Unlock()
}

// layoutPressLocked starts a checkbox or drag press and reports whether the
// editor consumed the event. The caller holds m.mu.
func (m *Menu) layoutPressLocked(x, y int32, button uint32, pressID uint64) bool {
	if m.layout == nil {
		return false
	}
	if button != wl.BtnLeft {
		m.mu.Unlock()
		return true
	}
	m.stopLayoutInteractionLocked()
	hit, ok := m.layoutHitAtLocked(x, y)
	if !ok {
		m.mu.Unlock()
		return true
	}
	switch hit.zone {
	case layoutZoneCheckbox, layoutZoneRow, layoutZoneGrip:
		m.layout.press = layoutPress{
			kind:    layoutPressRow,
			section: hit.section,
			index:   hit.index,
			id:      m.layout.columns[hit.section][hit.index].ID,
			x:       x,
			y:       y,
		}
		m.layout.pressID = pressID
		if hit.zone == layoutZoneCheckbox {
			m.layout.press.kind = layoutPressCheckbox
		} else {
			m.layout.startHold(m.layoutHoldElapsed)
		}
	}
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.mu.Unlock()
	return true
}

// layoutMotionLocked starts a drag once the pointer has moved past the slop or
// updates the lane and marker while the drag is active.
func (m *Menu) layoutMotionLocked(x, y int32, pressID uint64) bool {
	if m.layout == nil {
		return false
	}
	state := m.layout
	if state.drag != nil && state.drag.active {
		before := *state.drag
		m.updateLayoutTargetLocked(x, y)
		if *state.drag != before {
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
		return true
	}
	if state.press.kind != layoutPressRow || state.pressID != pressID {
		return true
	}
	dx, dy := x-state.press.x, y-state.press.y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy < layoutMoveSlop {
		return true
	}
	state.stopHold()
	m.startLayoutDragLocked(x, y)
	return true
}

// layoutReleaseResult is a settled editor release outside the lock.
type layoutReleaseResult struct {
	entries  []LayoutEntry
	changed  bool
	onChange func([]LayoutEntry)
}

// layoutReleaseLocked settles a drag or checkbox press.
func (m *Menu) layoutReleaseLocked(x, y int32, pressID uint64) layoutReleaseResult {
	state := m.layout
	if state == nil {
		return layoutReleaseResult{}
	}
	if state.pressID != 0 && state.pressID != pressID && state.drag == nil {
		return layoutReleaseResult{}
	}
	state.stopHold()
	result := layoutReleaseResult{onChange: state.onChange}
	changed := false
	if state.drag != nil && state.drag.active {
		m.updateLayoutTargetLocked(x, y)
		drag := state.drag
		if drag.valid {
			if state.moveDragged(drag.targetSection, drag.targetIndex) {
				changed = true
			}
		}
		state.drag = nil
		state.press = layoutPress{}
		m.layoutScrollOn.Store(false)
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
	} else if state.press.kind == layoutPressCheckbox {
		hit, ok := m.layoutHitAtLocked(x, y)
		if ok && hit.zone == layoutZoneCheckbox && hit.section == state.press.section &&
			hit.index == state.press.index && hit.index >= 0 && hit.index < len(state.columns[hit.section]) {
			state.columns[hit.section][hit.index].Enabled = !state.columns[hit.section][hit.index].Enabled
			changed = true
		}
		state.press = layoutPress{}
		state.pressID = 0
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
	} else {
		state.press = layoutPress{}
	}
	if !changed {
		return result
	}
	result.entries = state.snapshot()
	result.changed = true
	return result
}

// cancelLayoutLocked abandons a drag or press with no write. It reports whether
// there was an interaction to cancel.
func (m *Menu) cancelLayoutLocked() bool {
	if m.layout == nil {
		return false
	}
	if m.layout.drag == nil && m.layout.press.kind == layoutPressNone {
		return false
	}
	m.stopLayoutInteractionLocked()
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	return true
}

func (m *Menu) layoutDrawLocked() *layoutDraw {
	if m.layout == nil {
		return nil
	}
	_, listBottomPad := m.layoutBandsLocked()
	draw := &layoutDraw{
		scroll:       m.layout.scroll,
		cardHeight:   m.currentHeightLocked(),
		barBottomPad: listBottomPad,
	}
	for column := 0; column < layoutColumnCount; column++ {
		draw.columns[column] = make([]layoutEntryDraw, len(m.layout.columns[column]))
		for index, entry := range m.layout.columns[column] {
			draw.columns[column][index] = layoutEntryDraw{ID: entry.ID, Label: entry.Label, Enabled: entry.Enabled}
		}
	}
	if drag := m.layout.drag; drag != nil && drag.active {
		draw.dragging = true
		draw.targetSection = drag.targetSection
		draw.targetIndex = drag.targetIndex
		draw.targetValid = drag.valid
	}
	return draw
}

// layoutLaneRect is one lane's rounded panel inside the card, in physical
// pixels. It runs from the label band down to the bar-side content edge.
func layoutLaneRect(card rect, scale, panelTop, panelBottom int32, section int) rect {
	if section < 0 || section >= layoutColumnCount {
		section = 0
	}
	cardWidth := card.w / scale
	width := layoutColumnWidth(cardWidth)
	left := card.x + layoutColumnLeft(cardWidth, section)*scale
	return rect{x: left, y: panelTop, w: width * scale, h: panelBottom - panelTop}
}

// drawLayout paints three rounded inset lane panels with their labels, then
// the module rows with rounded checkboxes, grips, the drag target fill and the
// insertion marker.
func (m *Menu) drawLayout(canvas *render.Canvas, state *layoutDraw, card rect, top, scale int32, withContent func(color.RGBA) color.RGBA) {
	labelFace := m.faces
	labelAscent, labelDescent, _ := labelFace.Metrics()
	columnWidth := layoutColumnWidth(m.cardWidth)
	panelTop := top
	panelBottom := card.y + card.h - state.barBottomPad*scale
	radius := theme.MenuPanelRadiusValue() * scale
	border := theme.MenuBorderWidth * scale
	dividerY := panelTop + (theme.LayoutHeaderHeight+theme.LayoutLabelGap)*scale
	rows := m.layoutVisibleRows(state.cardHeight)
	rowsTop := panelTop + layoutRowsOffset()*scale
	rowsBottom := rowsTop + rows*theme.LayoutRowHeight*scale

	headerFace := m.cardFace(m.faces.Small)
	headerAscent, headerDescent, _ := headerFace.Metrics()
	headerBaseline := panelTop + (theme.LayoutHeaderHeight*scale+int32(headerAscent)-int32(headerDescent))/2
	for column := 0; column < layoutColumnCount; column++ {
		lane := layoutLaneRect(card, scale, panelTop, panelBottom, column)
		target := state.dragging && state.targetValid && state.targetSection == column
		// One pass paints the translucent glass lane and its hairline so the
		// two never double-blend along a curved edge.
		canvas.FillAndStrokeRoundRect(lane.x, lane.y, lane.w, lane.h,
			radius, radius, radius, radius, border,
			withContent(theme.MenuPanelBackground), withContent(theme.MenuDivider))
		if target {
			canvas.FillRoundRectSegment(lane.x, lane.y, lane.w, lane.h,
				radius, radius, radius, radius,
				lane.x+border, rowsTop, lane.w-2*border, panelBottom-rowsTop-border,
				withContent(theme.MenuSelectedBackground))
		}
		canvas.FillRect(lane.x+8*scale, dividerY, lane.w-16*scale,
			theme.LayoutDividerHeight*scale, withContent(theme.MenuDivider))
		title := layoutColumnTitles[column]
		titleWidth := int32(headerFace.MeasureString(title))
		titleColour := theme.MenuSecondaryForeground
		if target {
			titleColour = theme.MenuForeground
		}
		canvas.DrawString(headerFace, lane.x+(lane.w-titleWidth)/2, headerBaseline,
			title, withContent(titleColour))
	}

	gripFace := m.cardFace(m.faces.Large)
	gripAscent, gripDescent, _ := gripFace.Metrics()
	rowHeight := theme.LayoutRowHeight * scale
	checkboxSize := theme.LayoutCheckboxSize * scale
	checkboxLeft := (theme.LayoutCheckboxHit-theme.LayoutCheckboxSize)/2 + layoutCheckboxPad
	checkboxRadius := 3 * scale
	gripSize := theme.LayoutGripSize * scale

	for column := 0; column < layoutColumnCount; column++ {
		columnX := card.x + layoutColumnLeft(m.cardWidth, column)*scale
		entries := state.columns[column]
		for row := int32(0); row < rows; row++ {
			index := int(state.scroll + row)
			rowTop := rowsTop + row*rowHeight
			if index >= len(entries) {
				if len(entries) == 0 && row == 0 {
					baseline := rowTop + (rowHeight+int32(labelAscent)-int32(labelDescent))/2
					labelX := columnX + (theme.LayoutCheckboxHit+layoutCheckboxPad+4)*scale
					canvas.DrawString(labelFace, labelX, baseline, "drop here",
						withContent(theme.MenuDimForeground))
				}
				continue
			}
			entry := entries[index]

			boxX := columnX + checkboxLeft*scale
			boxY := rowTop + (rowHeight-checkboxSize)/2
			if entry.Enabled {
				canvas.FillAndStrokeRoundRect(boxX, boxY, checkboxSize, checkboxSize,
					checkboxRadius, checkboxRadius, checkboxRadius, checkboxRadius, scale,
					withContent(theme.MenuSelectedBackground),
					withContent(theme.MenuSecondaryForeground))
				glyph := string(layoutCheckGlyph)
				glyphWidth := int32(labelFace.MeasureStringBold(glyph))
				canvas.DrawStringBold(labelFace, boxX+(checkboxSize-glyphWidth)/2,
					boxY+(checkboxSize+int32(labelAscent)-int32(labelDescent))/2,
					glyph, withContent(theme.MenuForeground))
			} else {
				canvas.StrokeRoundRectCorners(boxX, boxY, checkboxSize, checkboxSize,
					checkboxRadius, checkboxRadius, checkboxRadius, checkboxRadius, scale,
					withContent(theme.LayoutCheckboxBorder))
			}

			colour := theme.MenuForeground
			gripColour := theme.MenuSecondaryForeground
			if !entry.Enabled {
				colour = theme.MenuDimForeground
				gripColour = theme.MenuDimForeground
			}
			labelX := columnX + (theme.LayoutCheckboxHit+layoutCheckboxPad+4)*scale
			gripX := columnX + (columnWidth-theme.LayoutGripSize-layoutGripRightInset)*scale
			labelWidth := gripX - 4*scale - labelX
			if labelWidth < 0 {
				labelWidth = 0
			}
			baseline := rowTop + (rowHeight+int32(labelAscent)-int32(labelDescent))/2
			canvas.DrawStringBold(labelFace, labelX, baseline, fitText(labelFace, entry.Label, labelWidth),
				withContent(colour))
			grip := string(layoutGripGlyph)
			gripWidth := int32(gripFace.MeasureString(grip))
			canvas.DrawString(gripFace, gripX+(gripSize-gripWidth)/2,
				rowTop+(rowHeight+int32(gripAscent)-int32(gripDescent))/2,
				grip, withContent(gripColour))
		}
	}

	if state.dragging && state.targetValid {
		slot := int32(state.targetIndex) - state.scroll
		if slot < 0 {
			slot = 0
		}
		if slot > rows {
			slot = rows
		}
		markerY := rowsTop + slot*rowHeight
		if markerY > rowsBottom-2*scale {
			markerY = rowsBottom - 2*scale
		}
		columnX := card.x + layoutColumnLeft(m.cardWidth, state.targetSection)*scale
		canvas.FillRect(columnX+6*scale, markerY, (columnWidth-12)*scale, 2*scale,
			withContent(theme.MenuForeground))
	}
}
