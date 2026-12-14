package menu

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	calendarGridColumns = 7
	calendarGridRows    = 6
)

var calendarWeekdayLabels = [...]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// calendarNow is the clock the calendar reads to find today. Tests replace it
// with a fixed instant so pixel assertions never straddle local midnight.
var calendarNow = time.Now

// calendarState is the clock calendar page: one month and the callback the two
// chevrons report a month step to. The menu owns the month so a press and its
// repaint always see the same value.
type calendarState struct {
	month   time.Time
	onMonth func(delta int)
}

// calendarDraw is the immutable snapshot painting a calendar frame. It is
// replaced with the rest of the draw state under the menu lock.
type calendarDraw struct {
	month time.Time
	// hover is the chevron under the pointer (-1 none, 0 prev, 1 next).
	hover int
}

// OpenCalendar opens the clock calendar on the shared card. month is normalised
// to its first day so a later step can never skip a short month. onMonth runs
// with -1 or 1 when a chevron is pressed; the caller updates the card with
// SetCalendarMonth. The caller sets the clock's section anchor first.
func (m *Menu) OpenCalendar(month time.Time, onMonth func(delta int)) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.destroyed {
		return fmt.Errorf("menu: destroyed")
	}
	m.stopLayoutInteractionLocked()
	m.layout = nil
	m.calendar = &calendarState{month: calendarMonthStart(month), onMonth: onMonth}
	m.wallpaper = nil
	m.cardWidth = theme.CalendarMenuWidth
	return m.openLocked(Header{}, nil)
}

// SetCalendarMonth replaces the shown month without closing or re-sliding the
// card. A closed or non-calendar menu ignores it, so the callback can never
// repaint a hidden surface.
func (m *Menu) SetCalendarMonth(month time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || m.calendar == nil {
		return
	}
	m.calendar.month = calendarMonthStart(month)
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// calendarMonthStart normalises a time to the first day of its month. Month
// arithmetic on a first-of-month never skips February or a 30-day month.
func calendarMonthStart(month time.Time) time.Time {
	return time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())
}

// calendarMonthDays lays one month on a Monday-first 6x7 grid. Day 1 sits after
// the leading blanks and every other cell is zero, so adjacent-month numbers
// never appear.
func calendarMonthDays(month time.Time) [calendarGridColumns * calendarGridRows]int {
	var cells [calendarGridColumns * calendarGridRows]int
	start := calendarMonthStart(month)
	offset := (int(start.Weekday()) + 6) % 7
	total := daysInMonth(start.Year(), start.Month())
	for day := 1; day <= total; day++ {
		cells[offset+day-1] = day
	}
	return cells
}

// daysInMonth returns the real length of a month, including leap Februaries.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// calendarIsToday reports whether day in month is the current local date. A
// month other than the current one never has a today block.
func calendarIsToday(month time.Time, day int, now time.Time) bool {
	start := calendarMonthStart(month)
	return start.Year() == now.Year() && start.Month() == now.Month() && day == now.Day()
}

// calendarHeightForCellLocked is the exact card height for one day-cell height:
// the border, bar-side band, title and weekday rows plus six rows of cells.
func (m *Menu) calendarHeightForCellLocked(cellHeight int32) int32 {
	return theme.MenuBorderWidth + m.contentPadsLocked() + theme.CalendarHeaderHeight +
		theme.CalendarWeekdayHeight + calendarGridRows*cellHeight
}

// calendarHeightLimitLocked is the tallest card this menu may draw on an output
// of screenHeight logical pixels, using the same cap as every list card.
func (m *Menu) calendarHeightLimitLocked(screenHeight int32) int32 {
	limit := m.maxHeight
	if limit <= 0 {
		limit = theme.MenuMaxCardHeight
	}
	if screenHeight > 0 {
		if available := screenHeight - m.placement.Offset() - 8; available > 0 && available < limit {
			limit = available
		}
	}
	return limit
}

// calendarCardHeightForLimit shrinks the six day rows on a short output while
// keeping the title, chevrons and weekday header at their normal size. The card
// ends on a whole day row, so the shrink leaves no dead band.
func (m *Menu) calendarCardHeightForLimit(limit int32) int32 {
	normal := m.calendarHeightForCellLocked(theme.CalendarCellHeight)
	if limit <= 0 || normal <= limit {
		return normal
	}
	top, bottom := m.barInsetPads()
	return m.calendarHeightForCellLocked(calendarCellHeightFor(limit, top, bottom))
}

func (m *Menu) calendarCardHeightLocked() int32 {
	screenHeight := int32(0)
	if m.output != nil {
		if info := m.output.Snapshot(); info.Height > 0 && m.scale > 0 {
			screenHeight = info.Height / m.scale
		}
	}
	return m.calendarCardHeightForLimit(m.calendarHeightLimitLocked(screenHeight))
}

// calendarCellHeightFor derives the day cell height from the settled card. The
// fixed title and weekday rows and the border/bar-side band come out first,
// then the remaining height is split across the six rows.
func calendarCellHeightFor(cardHeight, topPad, bottomPad int32) int32 {
	height := (cardHeight - theme.MenuBorderWidth - topPad - bottomPad -
		theme.CalendarHeaderHeight - theme.CalendarWeekdayHeight) / calendarGridRows
	if height < theme.CalendarMinCellHeight {
		height = theme.CalendarMinCellHeight
	}
	return height
}

// calendarChevronBoxes are the two 28 px header buttons, right-aligned on the
// card's text edge with a 6 px gap. The values are card-local logical pixels.
func calendarChevronBoxes(cardWidth int32) (prevLeft, nextLeft, size, top int32) {
	size = theme.CalendarChevronSize
	nextLeft = cardWidth - theme.MenuTextIndent - size
	prevLeft = nextLeft - theme.CalendarChevronGap - size
	top = (theme.CalendarHeaderHeight - size) / 2
	return prevLeft, nextLeft, size, top
}

// calendarActionAtLocked maps a click in the header to a month step. A click
// anywhere else in the card is deliberately swallowed.
func (m *Menu) calendarActionAtLocked(x, y int32) (delta int, ok bool) {
	if m.calendar == nil {
		return 0, false
	}
	card := m.cardRectLocked()
	if x < card.x || x >= card.x+card.w || y < card.y || y >= card.y+card.h {
		return 0, false
	}
	prevLeft, nextLeft, size, buttonTop := calendarChevronBoxes(m.cardWidth)
	localX := x - card.x
	localY := y - (card.y + m.contentTopLocked())
	if localY < 0 || localY >= theme.CalendarHeaderHeight {
		return 0, false
	}
	if localY >= buttonTop && localY < buttonTop+size {
		switch {
		case localX >= prevLeft && localX < prevLeft+size:
			return -1, true
		case localX >= nextLeft && localX < nextLeft+size:
			return 1, true
		}
	}
	if localX >= theme.MenuTextIndent && localX < prevLeft-theme.CalendarChevronGap {
		// Clicking the month title jumps back to today.
		return 0, true
	}
	return 0, false
}

// calendarFaceSet is the primary face with the card's fallback, so a weekday or
// day glyph that is missing still falls back cleanly.
func (m *Menu) calendarFaceSet(face *render.Face) *render.FaceSet {
	if face == nil {
		return m.faces
	}
	return &render.FaceSet{Primary: face, Fallback: m.faces.Fallback}
}

func (m *Menu) drawCalendar(canvas *render.Canvas, state *calendarDraw, card rect, top, contentX, cellHeight, scale int32, withContent func(color.RGBA) color.RGBA) {
	month := calendarMonthStart(state.month)
	face := m.faces
	ascent, descent, _ := face.Metrics()

	titleBaseline := top + (theme.CalendarHeaderHeight*scale+int32(ascent)-int32(descent))/2
	titleColour := theme.MenuForeground
	if state.hover == 2 {
		titleColour = theme.MenuHoverForeground
	}
	canvas.DrawStringBold(face, contentX, titleBaseline,
		strings.ToLower(month.Format("January 2006")), withContent(titleColour))

	prevLeft, nextLeft, size, buttonTop := calendarChevronBoxes(m.cardWidth)
	chevronFace := m.calendarFaceSet(face.Large)
	chevronAscent, chevronDescent, _ := chevronFace.Metrics()
	chevronSize := size * scale
	chevronTop := top + buttonTop*scale
	drawChevron := func(index int, left int32, glyph rune) {
		buttonX := card.x + left*scale
		hovered := state.hover == index
		if hovered {
			canvas.FillRoundRect(buttonX, chevronTop, chevronSize, chevronSize, 4*scale,
				withContent(theme.MenuHoverBackground))
		}
		colour := theme.MenuSecondaryForeground
		if hovered {
			colour = theme.MenuHoverForeground
		}
		glyphWidth := int32(chevronFace.MeasureString(string(glyph)))
		baseline := chevronTop + (chevronSize+int32(chevronAscent)-int32(chevronDescent))/2
		canvas.DrawString(chevronFace, buttonX+(chevronSize-glyphWidth)/2, baseline,
			string(glyph), withContent(colour))
	}
	drawChevron(0, prevLeft, '\uf053')
	drawChevron(1, nextLeft, '\uf054')

	// Every titled card closes its 40 px header with this divider. It sits on
	// the title boundary rather than taking an extra row, so the six day cells
	// keep their full 32 px height and the normal card stays 263 px.
	dividerY := top + theme.CalendarHeaderHeight*scale
	canvas.FillRect(card.x+theme.MenuBorderWidth*scale, dividerY,
		card.w-2*theme.MenuBorderWidth*scale, theme.MenuBorderWidth*scale,
		withContent(theme.MenuDivider))

	weekdayTop := top + theme.CalendarHeaderHeight*scale
	weekdayFace := m.calendarFaceSet(face.Small)
	weekdayAscent, weekdayDescent, _ := weekdayFace.Metrics()
	weekdayBaseline := weekdayTop + (theme.CalendarWeekdayHeight*scale+int32(weekdayAscent)-int32(weekdayDescent))/2
	cellWidth := theme.CalendarCellWidth * scale
	cellRadius := theme.MenuPanelRadiusValue() * scale
	for index, label := range calendarWeekdayLabels {
		labelWidth := int32(weekdayFace.MeasureString(label))
		labelX := contentX + int32(index)*cellWidth + (cellWidth-labelWidth)/2
		canvas.DrawString(weekdayFace, labelX, weekdayBaseline, label,
			withContent(theme.MenuSecondaryForeground))
	}

	gridTop := weekdayTop + theme.CalendarWeekdayHeight*scale
	cellHeight = cellHeight * scale
	now := calendarNow()
	for index, day := range calendarMonthDays(month) {
		if day == 0 {
			continue
		}
		column, row := index%calendarGridColumns, index/calendarGridColumns
		cellX := contentX + int32(column)*cellWidth
		cellY := gridTop + int32(row)*cellHeight
		colour := theme.MenuForeground
		if calendarIsToday(month, day, now) {
			// Today is the same quiet active treatment as a connected Wi-Fi,
			// Bluetooth or Battery row: a neutral frosted wash with one crisp
			// neutral rail and no opaque slab. Green stays reserved for live
			// operational status.
			canvas.FillRoundRect(cellX, cellY, cellWidth, cellHeight,
				cellRadius, withContent(theme.MenuBoxHoverFill))
			accentHeight := 2 * scale
			if accentHeight > cellHeight {
				accentHeight = cellHeight
			}
			// Clip the rail to the cell's rounded silhouette so it never bleeds
			// past the bottom corner cutouts.
			canvas.FillRoundRectSegment(cellX, cellY, cellWidth, cellHeight,
				cellRadius, cellRadius, cellRadius, cellRadius,
				cellX, cellY+cellHeight-accentHeight, cellWidth, accentHeight,
				withContent(theme.MenuForeground))
			colour = theme.MenuHoverForeground
		}
		text := strconv.Itoa(day)
		textWidth := int32(face.MeasureString(text))
		baseline := cellY + (cellHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, cellX+(cellWidth-textWidth)/2, baseline, text,
			withContent(colour))
	}
}
