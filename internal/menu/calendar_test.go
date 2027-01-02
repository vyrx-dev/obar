package menu

import (
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestCalendarMonthGrid(t *testing.T) {
	cases := []struct {
		name   string
		year   int
		month  time.Month
		offset int
		days   int
	}{
		{"monday start", 2026, time.June, 0, 30},
		{"tuesday start", 2026, time.September, 1, 30},
		{"wednesday start", 2026, time.July, 2, 31},
		{"thursday leap february", 2024, time.February, 3, 29},
		{"friday start", 2026, time.May, 4, 31},
		{"saturday february", 2025, time.February, 5, 28},
		{"sunday start", 2026, time.November, 6, 30},
	}
	var starts [calendarGridColumns]bool
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			starts[test.offset] = true
			cells := calendarMonthDays(time.Date(test.year, test.month, 15, 12, 0, 0, 0, time.Local))
			for index := 0; index < test.offset; index++ {
				if cells[index] != 0 {
					t.Fatalf("leading cell %d = %d, want blank", index, cells[index])
				}
			}
			for day := 1; day <= test.days; day++ {
				if got := cells[test.offset+day-1]; got != day {
					t.Fatalf("day %d sits at %d, want %d", day, got, day)
				}
			}
			for index := test.offset + test.days; index < len(cells); index++ {
				if cells[index] != 0 {
					t.Fatalf("trailing cell %d = %d, want blank", index, cells[index])
				}
			}
		})
	}
	for offset, seen := range starts {
		if !seen {
			t.Fatalf("no test month starts on Monday-first offset %d", offset)
		}
	}
}

func TestCalendarMonthStartAndSteps(t *testing.T) {
	start := calendarMonthStart(time.Date(2026, time.January, 31, 23, 0, 0, 0, time.Local))
	if !start.Equal(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("month start = %v, want January 1", start)
	}
	if next := start.AddDate(0, 1, 0); next.Month() != time.February || next.Day() != 1 {
		t.Fatalf("January + 1 month = %v, want February 1", next)
	}
	leap := calendarMonthStart(time.Date(2024, time.February, 1, 0, 0, 0, 0, time.Local))
	if previous := leap.AddDate(0, -1, 0); previous.Month() != time.January {
		t.Fatalf("February - 1 month = %v, want January", previous)
	}
}

func TestCalendarIsToday(t *testing.T) {
	now := time.Date(2026, time.August, 17, 12, 0, 0, 0, time.Local)
	if !calendarIsToday(time.Date(2026, time.August, 1, 0, 0, 0, 0, time.Local), 17, now) {
		t.Fatal("today was not recognised")
	}
	if calendarIsToday(time.Date(2026, time.August, 1, 0, 0, 0, 0, time.Local), 16, now) {
		t.Fatal("yesterday was drawn as today")
	}
	if calendarIsToday(time.Date(2026, time.July, 1, 0, 0, 0, 0, time.Local), 17, now) {
		t.Fatal("another month was drawn as today")
	}
	if calendarIsToday(time.Date(2025, time.August, 1, 0, 0, 0, 0, time.Local), 17, now) {
		t.Fatal("another year was drawn as today")
	}
}

func TestCalendarLeapRules(t *testing.T) {
	if got := daysInMonth(2024, time.February); got != 29 {
		t.Fatalf("2024 February = %d days, want 29", got)
	}
	if got := daysInMonth(2025, time.February); got != 28 {
		t.Fatalf("2025 February = %d days, want 28", got)
	}
	if got := daysInMonth(2000, time.February); got != 29 {
		t.Fatalf("2000 February = %d days, want 29", got)
	}
	if got := daysInMonth(2100, time.February); got != 28 {
		t.Fatalf("2100 February = %d days, want 28", got)
	}
}

func calendarTestMenu(t *testing.T, position theme.BarPosition) *Menu {
	t.Helper()
	opaqueSurface(t)
	m := slideTestMenu(t, position, theme.CalendarMenuWidth, 320)
	m.SetBarInset(theme.MenuBarSideInset)
	m.calendar = &calendarState{month: time.Date(2026, time.August, 1, 0, 0, 0, 0, time.Local)}
	m.items = nil
	m.cardWidth = theme.CalendarMenuWidth
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.publishDrawStateLocked()
	return m
}

func TestCalendarCardGeometry(t *testing.T) {
	if got, want := theme.CalendarMenuWidth, calendarGridColumns*theme.CalendarCellWidth+2*theme.MenuTextIndent; got != want {
		t.Fatalf("calendar width = %d, want %d", got, want)
	}
	wantHeight := theme.MenuBorderWidth + theme.MenuBarSideInset + calendarBaseHeight()
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := calendarTestMenu(t, position)
		if m.cardWidth != theme.CalendarMenuWidth {
			t.Fatalf("card width = %d, want %d", m.cardWidth, theme.CalendarMenuWidth)
		}
		if m.height != wantHeight {
			t.Fatalf("%v card height = %d, want %d", position, m.height, wantHeight)
		}
		if m.height != m.calendarCardHeightLocked() {
			t.Fatalf("height path disagrees with the calendar height")
		}
	}
}

func TestCalendarShortOutputShrinksTheDayRows(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	normal := m.calendarCardHeightForLimit(m.calendarHeightLimitLocked(1080))
	if normal != theme.MenuBorderWidth+theme.MenuBarSideInset+calendarBaseHeight() {
		t.Fatalf("1080 output height = %d, want the unchanged normal card", normal)
	}
	if got := calendarCellHeightFor(normal, 0, theme.MenuBarSideInset); got != theme.CalendarCellHeight {
		t.Fatalf("normal cell height = %d, want %d", got, theme.CalendarCellHeight)
	}

	short := m.calendarCardHeightForLimit(m.calendarHeightLimitLocked(240))
	if short >= normal {
		t.Fatalf("short output kept the normal height %d", short)
	}
	cell := calendarCellHeightFor(short, 0, theme.MenuBarSideInset)
	if cell >= theme.CalendarCellHeight || cell < theme.CalendarMinCellHeight {
		t.Fatalf("short output cell height = %d, want between %d and %d",
			cell, theme.CalendarMinCellHeight, theme.CalendarCellHeight-1)
	}
	if short < theme.MenuBorderWidth+theme.MenuBarSideInset+theme.CalendarHeaderHeight+
		theme.CalendarWeekdayHeight+calendarGridRows*cell {
		t.Fatal("short card cannot show all six day rows")
	}

	minimum := m.calendarMinimumHeightLocked()
	if got := m.calendarCardHeightForLimit(1); got != minimum {
		t.Fatalf("tiny output height = %d, want the %d px minimum", got, minimum)
	}
	if got := calendarCellHeightFor(minimum, 0, theme.MenuBarSideInset); got != theme.CalendarMinCellHeight {
		t.Fatalf("minimum cell height = %d, want %d", got, theme.CalendarMinCellHeight)
	}
}

func TestOpenCalendarPreparesTheMonthCard(t *testing.T) {
	m := &Menu{
		output:    &wl.Output{},
		scale:     1,
		maxHeight: theme.MenuMaxCardHeight,
	}
	m.SetBarInset(theme.MenuBarSideInset)

	calls := 0
	onMonth := func(delta int) { calls++ }
	month := time.Date(2026, time.August, 20, 0, 0, 0, 0, time.Local)
	err := m.OpenCalendar(month, onMonth)
	if err == nil || err.Error() != "menu: output has no size" {
		t.Fatalf("OpenCalendar error = %v, want the output-size failure after accepting an empty list", err)
	}
	if m.cardWidth != theme.CalendarMenuWidth {
		t.Fatalf("card width = %d, want %d", m.cardWidth, theme.CalendarMenuWidth)
	}
	wantHeight := theme.MenuBorderWidth + theme.MenuBarSideInset + calendarBaseHeight()
	if m.height != wantHeight {
		t.Fatalf("card height = %d, want %d", m.height, wantHeight)
	}
	if m.calendar == nil || m.calendar.onMonth == nil {
		t.Fatal("OpenCalendar did not install the calendar state or callback")
	}
	if !m.calendar.month.Equal(time.Date(2026, time.August, 1, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("calendar month = %v, want August 1", m.calendar.month)
	}
	m.calendar.onMonth(1)
	if calls != 1 {
		t.Fatalf("callback calls = %d, want 1", calls)
	}
	state := m.drawState.Load()
	if state == nil || state.calendar == nil {
		t.Fatal("the prepared card has no calendar draw state")
	}
}

func TestCalendarSetPageIsIgnored(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	width, height := m.cardWidth, m.height
	month := m.drawState.Load().calendar.month

	m.SetPage(Header{Title: "profile"}, []Item{{ID: "row", Label: "row"}}, 200)
	state := m.drawState.Load()
	if m.cardWidth != width || m.height != height {
		t.Fatal("SetPage resized the calendar")
	}
	if state.header.Title != "" || len(state.items) != 0 || state.calendar == nil {
		t.Fatalf("SetPage replaced the calendar: %+v", state)
	}
	if !state.calendar.month.Equal(month) {
		t.Fatal("SetPage changed the shown month")
	}
}

func TestCalendarChevronsStepTheMonthAndSwallowDays(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	var steps []int
	m.calendar.onMonth = func(delta int) { steps = append(steps, delta) }
	var selected int
	m.onSelect = func(Item) { selected++ }

	prevLeft, nextLeft, size, buttonTop := calendarChevronBoxes(m.cardWidth)
	card := m.cardRectLocked()
	contentTop := card.y + m.contentTopLocked()
	y := contentTop + buttonTop + size/2

	m.handleClick(card.x+prevLeft+size/2, y, wl.BtnLeft, 0)
	m.handleClick(card.x+nextLeft+size/2, y, wl.BtnLeft, 0)
	if len(steps) != 2 || steps[0] != -1 || steps[1] != 1 {
		t.Fatalf("month steps = %v, want [-1 1]", steps)
	}
	if !m.IsOpen() {
		t.Fatal("a chevron closed the calendar")
	}

	m.handleScroll(card.x+theme.MenuTextIndent, contentTop+theme.CalendarHeaderHeight+10, 3)
	if m.scroll != 0 || m.drawState.Load().scroll != 0 {
		t.Fatalf("open calendar scrolled to %d", m.scroll)
	}

	// A day cell is not interactive and must not run a selection or a month
	// step, while the card stays open.
	dayY := contentTop + theme.CalendarHeaderHeight + theme.CalendarWeekdayHeight + theme.CalendarCellHeight/2
	m.handleClick(card.x+theme.MenuTextIndent+theme.CalendarCellWidth/2, dayY, wl.BtnLeft, 0)
	if len(steps) != 2 || selected != 0 {
		t.Fatalf("a day click acted: steps=%v selected=%d", steps, selected)
	}
	if !m.IsOpen() {
		t.Fatal("a day click closed the calendar")
	}
}

func TestCalendarTitleClicksBackToToday(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	var steps []int
	m.calendar.onMonth = func(delta int) { steps = append(steps, delta) }
	card := m.cardRectLocked()
	contentTop := card.y + m.contentTopLocked()
	titleX := card.x + theme.MenuTextIndent + 10
	titleY := contentTop + theme.CalendarHeaderHeight/2

	delta, ok := m.calendarActionAtLocked(titleX, titleY)
	if !ok || delta != 0 {
		t.Fatalf("title action = %d, %v, want today (0, true)", delta, ok)
	}
	if got := m.calendarHoverAtLocked(titleX, titleY); got != 2 {
		t.Fatalf("title hover = %d, want 2", got)
	}
	m.handleClick(titleX, titleY, wl.BtnLeft, 0)
	if len(steps) != 1 || steps[0] != 0 {
		t.Fatalf("title click steps = %v, want [0]", steps)
	}
	if !m.IsOpen() {
		t.Fatal("a title click closed the calendar")
	}
}

func TestCalendarTitleBrightensOnHover(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	m.calendarHover = 2
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

	card := m.cardRectLocked()
	contentTop := card.y + m.contentTopLocked()
	found := false
	for y := contentTop; y < contentTop+theme.CalendarHeaderHeight; y++ {
		for x := card.x + theme.MenuTextIndent; x < card.x+card.w/2; x++ {
			if redAt(canvas, x, y) == theme.MenuHoverForeground.R {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("the hovered month title did not brighten")
	}
}

func TestOpenWithoutItemsStillRejects(t *testing.T) {
	m := &Menu{}
	if err := m.Open(Header{}, nil); err == nil {
		t.Fatal("a normal card opened with no items")
	}
}

func TestCalendarIgnoresAListRefresh(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	m.SetItems(Header{Title: "wifi"}, []Item{{ID: "row", Label: "row"}})
	state := m.drawState.Load()
	if state == nil || state.calendar == nil || state.header.Title != "" || len(state.items) != 0 {
		t.Fatalf("a list refresh replaced the calendar: %+v", state)
	}
}

func TestCalendarMonthUpdatesInPlace(t *testing.T) {
	m := calendarTestMenu(t, theme.BarTop)
	beforeHeight := m.height
	beforeProgress := m.progress.Load()
	next := time.Date(2026, time.September, 20, 0, 0, 0, 0, time.Local)

	m.SetCalendarMonth(next)
	state := m.drawState.Load()
	if state == nil || state.calendar == nil {
		t.Fatal("draw state lost the calendar")
	}
	if !state.calendar.month.Equal(time.Date(2026, time.September, 1, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("draw state month = %v, want September 1", state.calendar.month)
	}
	if m.height != beforeHeight || m.progress.Load() != beforeProgress || !m.IsOpen() {
		t.Fatal("a month change resized, re-slid or closed the card")
	}
	m.animMu.Lock()
	active := m.anim.active || m.pageAnim.active || m.promptAnim.active
	watchdog := m.watchdog
	m.animMu.Unlock()
	if active || watchdog != nil {
		t.Fatal("a month change started an animation or a timer")
	}
}

func TestCalendarClosedIgnoresUpdatesAndScroll(t *testing.T) {
	m := calendarTestMenu(t, theme.BarBottom)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.IsOpen() {
		t.Fatal("Escape did not close the calendar")
	}
	if m.calendar != nil || m.drawState.Load() != nil {
		t.Fatal("closed card retained the calendar")
	}
	m.SetCalendarMonth(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.Local))
	if m.calendar != nil || m.drawState.Load() != nil {
		t.Fatal("month update recreated the closed calendar")
	}
	m.handleScroll(20, 20, 1)
	if m.scroll != 0 {
		t.Fatalf("closed calendar scrolled to %d", m.scroll)
	}
	if m.watchdog != nil {
		t.Fatal("closed calendar owns a timer")
	}
}

// calendarTestNow pins the calendar clock for one test and restores the real
// clock when it finishes.
func calendarTestNow(t *testing.T, at time.Time) time.Time {
	t.Helper()
	previous := calendarNow
	calendarNow = func() time.Time { return at }
	t.Cleanup(func() { calendarNow = previous })
	return at
}

// calendarTestToday is the fixed instant every pixel test treats as now: a
// mid-month afternoon that can never straddle a local midnight or month edge.
func calendarTestToday() time.Time {
	return time.Date(2026, time.August, 17, 12, 0, 0, 0, time.Local)
}

// pixelAt reads one pixel from the canvas's BGRA memory as an RGBA colour.
func pixelAt(canvas *render.Canvas, x, y int32) color.RGBA {
	off := y*canvas.Stride + x*4
	return color.RGBA{R: canvas.Pix[off+2], G: canvas.Pix[off+1], B: canvas.Pix[off], A: canvas.Pix[off+3]}
}

// calendarTestInkPeak is the brightest red channel inside one cell, so a glyph
// core can be matched without depending on its antialiased edge pixels.
func calendarTestInkPeak(pixels calendarTestPixels, x, y int32) byte {
	peak := byte(0)
	for row := y; row < y+pixels.cellH; row++ {
		for column := x; column < x+pixels.cellW; column++ {
			if red := redAt(pixels.canvas, column, row); red > peak {
				peak = red
			}
		}
	}
	return peak
}

// calendarTestPixels is one rendered menu at a scale plus the physical geometry
// of its day grid, so assertions read real device pixels at 1x and 2x.
type calendarTestPixels struct {
	canvas       *render.Canvas
	gridX, gridY int32
	cellW, cellH int32
}

func calendarTestRender(m *Menu, scale int32) calendarTestPixels {
	width, height := m.surfaceW*scale, m.surfaceH*scale
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, scale)
	card := m.cardRectLocked()
	return calendarTestPixels{
		canvas: canvas,
		gridX:  card.x*scale + theme.MenuTextIndent*scale,
		gridY: card.y*scale + m.contentTopLocked()*scale +
			(theme.CalendarHeaderHeight+theme.CalendarWeekdayHeight)*scale,
		cellW: theme.CalendarCellWidth * scale,
		cellH: theme.CalendarCellHeight * scale,
	}
}

// cell is the physical top-left pixel of one Monday-first grid index.
func (p calendarTestPixels) cell(index int) (int32, int32) {
	return p.gridX + int32(index%calendarGridColumns)*p.cellW,
		p.gridY + int32(index/calendarGridColumns)*p.cellH
}

// calendarTestDayIndex finds the grid index of today or of the first day cell
// that is not today.
func calendarTestDayIndex(t *testing.T, now time.Time, today bool) int {
	t.Helper()
	for index, day := range calendarMonthDays(now) {
		if day == 0 {
			continue
		}
		if (day == now.Day()) == today {
			return index
		}
	}
	if today {
		t.Fatal("today is not on the current month grid")
	}
	t.Fatal("the current month has no other day cell")
	return -1
}

func TestCalendarDrawsTheTodayBlockAndLeavesBlanksEmpty(t *testing.T) {
	now := calendarTestNow(t, calendarTestToday())
	m := calendarTestMenu(t, theme.BarBottom)
	m.SetCalendarMonth(now)
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

	todayIndex := calendarTestDayIndex(t, now, true)
	card := m.cardRectLocked()
	contentTop := card.y + m.contentTopLocked()
	gridTop := contentTop + theme.CalendarHeaderHeight + theme.CalendarWeekdayHeight
	todayX := card.x + theme.MenuTextIndent + int32(todayIndex%calendarGridColumns)*theme.CalendarCellWidth
	todayY := gridTop + int32(todayIndex/calendarGridColumns)*theme.CalendarCellHeight

	// Today carries the quiet monochrome AccentSurface fill, not an opaque
	// selected slab and not a bottom rail.
	fill := glassOver(theme.CalendarTodayFill, theme.MenuBackground)
	if fill.R != fill.G || fill.G != fill.B || fill.R <= theme.MenuBackground.R {
		t.Fatalf("today fill = %+v, want a neutral silver-tinted wash above MenuBackground %+v", fill, theme.MenuBackground)
	}
	if got := pixelAt(canvas, todayX+3, todayY+3); got != fill {
		t.Fatalf("today block = %+v, want the AccentSurface wash %+v", got, fill)
	}
	if got := alphaAt(canvas, todayX+3, todayY+3); got != 0xff {
		t.Fatalf("today block alpha = %d, want opaque over the card", got)
	}
	for _, row := range []int32{todayY + theme.CalendarCellHeight - 1, todayY + theme.CalendarCellHeight - 2} {
		if got := pixelAt(canvas, todayX+theme.CalendarCellWidth/2, row); got != fill {
			t.Fatalf("today bottom row %d = %+v, want the same fill with no rail %+v", row, got, fill)
		}
		if got := redAt(canvas, todayX+theme.CalendarCellWidth/2, row); got == theme.MenuForeground.R {
			t.Fatalf("today bottom row %d drew a neutral rail", row)
		}
	}

	// The final cell is always a trailing blank because the longest month uses
	// at most 37 of the 42 cells.
	blankX := card.x + theme.MenuTextIndent + (calendarGridColumns-1)*theme.CalendarCellWidth
	blankY := gridTop + (calendarGridRows-1)*theme.CalendarCellHeight
	if got := redAt(canvas, blankX+3, blankY+3); got == fill.R {
		t.Fatal("a trailing blank cell was painted as today")
	}
	if got := pixelAt(canvas, blankX+theme.CalendarCellWidth/2, blankY+theme.CalendarCellHeight-1); got == fill {
		t.Fatal("a trailing blank cell drew the today fill")
	}
}

func TestCalendarTodayFillIsCleanAt1xAnd2x(t *testing.T) {
	now := calendarTestNow(t, calendarTestToday())
	for _, test := range []struct {
		name  string
		scale int32
	}{
		{"1x", 1},
		{"2x", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := calendarTestMenu(t, theme.BarTop)
			m.SetCalendarMonth(now)
			m.scale = test.scale
			pixels := calendarTestRender(m, test.scale)

			todayIndex := calendarTestDayIndex(t, now, true)
			todayX, todayY := pixels.cell(todayIndex)
			centreX := todayX + pixels.cellW/2
			fill := glassOver(theme.CalendarTodayFill, theme.MenuBackground)

			// The sage fill covers the whole sharp cell, including the bottom
			// rows, with no separate rail colour.
			for _, row := range []int32{todayY, todayY + pixels.cellH/2, todayY + pixels.cellH - 1} {
				for _, x := range []int32{todayX + 2*test.scale, centreX, todayX + pixels.cellW - 1 - 2*test.scale} {
					if got := pixelAt(pixels.canvas, x, row); got != fill {
						t.Fatalf("today fill pixel (%d,%d) = %+v, want %+v", x, row, got, fill)
					}
				}
			}
			for row := todayY + pixels.cellH - 2*test.scale; row < todayY+pixels.cellH; row++ {
				if got := redAt(pixels.canvas, centreX, row); got == theme.MenuForeground.R {
					t.Fatalf("today bottom row %d drew a neutral rail", row)
				}
			}

			// Today's numeral is the bright hover ink; every other day keeps the
			// regular foreground. The glyph core reaches the exact palette value.
			if got := calendarTestInkPeak(pixels, todayX, todayY); got != theme.MenuHoverForeground.R {
				t.Fatalf("today numeral ink = %#x, want MenuHoverForeground %#x", got, theme.MenuHoverForeground.R)
			}

			// Every other day keeps the plain card surface with no fill or rail.
			otherX, otherY := pixels.cell(calendarTestDayIndex(t, now, false))
			if got := redAt(pixels.canvas, otherX+pixels.cellW/2, otherY+pixels.cellH-1); got == theme.MenuForeground.R {
				t.Fatalf("non-today cell at %d,%d drew a rail", otherX, otherY)
			}
			if got := pixelAt(pixels.canvas, otherX+2*test.scale, otherY+2*test.scale); got == fill {
				t.Fatalf("non-today cell at %d,%d drew the today fill", otherX, otherY)
			}
			if got := calendarTestInkPeak(pixels, otherX, otherY); got != theme.MenuForeground.R {
				t.Fatalf("non-today numeral ink = %#x, want MenuForeground %#x", got, theme.MenuForeground.R)
			}
		})
	}
}

func TestCalendarTodayFillClipsRoundedCorners(t *testing.T) {
	opaqueSurface(t)
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	now := calendarTestNow(t, calendarTestToday())
	background := theme.WithSurfaceOpacity(theme.MenuBackground)
	fill := glassOver(theme.CalendarTodayFill, theme.MenuBackground)
	for _, scale := range []int32{1, 2} {
		m := calendarTestMenu(t, theme.BarBottom)
		m.SetCalendarMonth(now)
		m.scale = scale
		pixels := calendarTestRender(m, scale)

		todayX, todayY := pixels.cell(calendarTestDayIndex(t, now, true))
		bottom := todayY + pixels.cellH - 1
		// The fill is clipped to the rounded silhouette, so both cutout pixels
		// are exactly the card surface in every channel.
		for _, x := range []int32{todayX, todayX + pixels.cellW - 1} {
			if got := pixelAt(pixels.canvas, x, bottom); got != background {
				t.Fatalf("scale %d corner (%d,%d) = %+v, want the card background %+v",
					scale, x, bottom, got, background)
			}
		}
		if got := pixelAt(pixels.canvas, todayX+pixels.cellW/2, bottom); got != fill {
			t.Fatalf("scale %d straight fill = %+v, want the sage wash %+v", scale, got, fill)
		}
		if got := redAt(pixels.canvas, todayX+pixels.cellW/2, bottom); got == theme.MenuForeground.R {
			t.Fatalf("scale %d bottom edge drew a neutral rail", scale)
		}
	}
}

func TestCalendarTodayFillHonoursContentFade(t *testing.T) {
	now := calendarTestNow(t, calendarTestToday())
	m := calendarTestMenu(t, theme.BarBottom)
	m.SetCalendarMonth(now)
	m.content.Store(500)
	pixels := calendarTestRender(m, 1)

	todayX, todayY := pixels.cell(calendarTestDayIndex(t, now, true))

	wash := theme.CalendarTodayFill
	wash.A = uint8(float64(wash.A)*0.5 + 0.5)
	want := glassOver(wash, theme.MenuBackground)
	for _, y := range []int32{todayY + 2, todayY + pixels.cellH - 1} {
		if got := pixelAt(pixels.canvas, todayX+pixels.cellW/2, y); got != want {
			t.Fatalf("half-faded fill row %d = %+v, want %+v", y, got, want)
		}
		if got := redAt(pixels.canvas, todayX+pixels.cellW/2, y); got == theme.MenuForeground.R {
			t.Fatalf("half-faded fill row %d drew a rail", y)
		}
	}
}

func TestCalendarBarSideBandAndHeaderDivider(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom"
		if position == theme.BarTop {
			name = "top"
		}
		t.Run(name, func(t *testing.T) {
			m := calendarTestMenu(t, position)
			canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
			card := m.cardRectLocked()
			contentTop := card.y + m.contentTopLocked()

			dividerY := contentTop + theme.CalendarHeaderHeight
			if got := redAt(canvas, card.x+card.w-8, dividerY); got != theme.MenuDivider.R {
				t.Fatalf("header divider red = %#x, want %#x", got, theme.MenuDivider.R)
			}

			bandY := card.y + card.h - 6
			if got := redAt(canvas, card.x+card.w/2, bandY); got != theme.MenuBackground.R {
				t.Fatalf("bar-side band red = %#x, want %#x", got, theme.MenuBackground.R)
			}
			if got := alphaAt(canvas, card.x+card.w/2, bandY); got != 0xff {
				t.Fatalf("bar-side band alpha = %d, want opaque", got)
			}

			edgeY := card.y
			if position == theme.BarTop {
				edgeY = card.y + card.h - 1
			}
			if got := redAt(canvas, card.x+card.w/2, edgeY); got != theme.MenuDivider.R {
				t.Fatalf("screen-facing border red = %#x, want %#x", got, theme.MenuDivider.R)
			}
		})
	}
}

func calendarChevronFaces(t *testing.T, large bool) *render.FaceSet {
	t.Helper()
	primary, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	small, err := render.LoadFace(theme.WorkspaceFontPattern, 11)
	if err != nil {
		t.Skipf("weekday font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Bold: bold, Fallback: fallback, Small: small}
	if large {
		faces.Large, err = render.LoadFace(theme.NerdFontPattern, 16)
		if err != nil {
			t.Skipf("large icon font unavailable: %v", err)
		}
	}
	if !faces.HasRune('\uf054') {
		t.Skip("the fallback font has no chevron glyph")
	}
	return faces
}

func TestCalendarChevronsDrawWithLargeAndFallbackFaces(t *testing.T) {
	for _, large := range []bool{true, false} {
		name := "large"
		if !large {
			name = "fallback"
		}
		t.Run(name, func(t *testing.T) {
			m := calendarTestMenu(t, theme.BarBottom)
			m.faces = calendarChevronFaces(t, large)
			m.publishDrawStateLocked()
			canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

			card := m.cardRectLocked()
			contentTop := card.y + m.contentTopLocked()
			prevLeft, nextLeft, size, buttonTop := calendarChevronBoxes(m.cardWidth)
			for _, left := range []int32{prevLeft, nextLeft} {
				ink := 0
				for y := contentTop + buttonTop; y < contentTop+buttonTop+size; y++ {
					for x := card.x + left; x < card.x+left+size; x++ {
						if redAt(canvas, x, y) != theme.MenuBackground.R {
							ink++
						}
					}
				}
				if ink == 0 {
					t.Fatalf("chevron at %d drew no ink", left)
				}
			}
		})
	}
}

// TestCalendarSettlesOnTheBarEdge pins the calendar's attachment: the card is
// drawn at the surface's bar-side edge with the shared 10 px band inside it at
// the bottom in both placements. The band never moves the first content pixel,
// so a top bar and a bottom bar share the same 263 px card and content top.
func TestCalendarSettlesOnTheBarEdge(t *testing.T) {
	wantHeight := theme.MenuBorderWidth + theme.MenuBarSideInset + calendarBaseHeight()
	for _, position := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		name := "bottom bar"
		if position == theme.BarTop {
			name = "top bar"
		}
		m := calendarTestMenu(t, position)
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		card := m.cardRectLocked()
		if position == theme.BarTop && card.y != 0 {
			t.Fatalf("%s card top = %d, want the bar-side surface edge 0", name, card.y)
		}
		if position == theme.BarBottom && card.y+card.h != m.surfaceH {
			t.Fatalf("%s card bottom = %d, want the bar-side surface edge %d", name, card.y+card.h, m.surfaceH)
		}
		if got := m.contentTopLocked(); got != theme.MenuBorderWidth {
			t.Fatalf("%s content top = %d, want %d", name, got, theme.MenuBorderWidth)
		}
		if got := m.contentPadsLocked(); got != theme.MenuBarSideInset {
			t.Fatalf("%s content pads = %d, want the shared %d px bottom band", name, got, theme.MenuBarSideInset)
		}
		if got := card.h; got != wantHeight {
			t.Fatalf("%s card height = %d, want %d", name, got, wantHeight)
		}
		if got := card.h; got != m.calendarCardHeightLocked() {
			t.Fatalf("%s card height = %d, want %d", name, got, m.calendarCardHeightLocked())
		}
	}
}

func calendarBaseHeight() int32 {
	return theme.CalendarHeaderHeight + theme.CalendarWeekdayHeight + calendarGridRows*theme.CalendarCellHeight
}

func (m *Menu) calendarMinimumHeightLocked() int32 {
	return m.calendarHeightForCellLocked(theme.CalendarMinCellHeight)
}

func TestHoverHitboxesStayLogicalAtHiDPI(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		m := calendarTestMenu(t, theme.BarTop)
		m.scale = scale
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		card := m.cardRectLocked()
		prevLeft, nextLeft, size, buttonTop := calendarChevronBoxes(m.cardWidth)
		midY := card.y + m.contentTopLocked() + buttonTop + size/2
		if got := m.calendarHoverAtLocked(card.x+prevLeft+size/2, midY); got != 0 {
			t.Fatalf("scale %d prev chevron hover = %d, want 0", scale, got)
		}
		if got := m.calendarHoverAtLocked(card.x+nextLeft+size/2, midY); got != 1 {
			t.Fatalf("scale %d next chevron hover = %d, want 1", scale, got)
		}

		// Header extra button hover matches logical click coordinates at 2x/3x.
		m.calendar = nil
		m.header = Header{Title: "Wi-Fi", ExtraActionID: "refresh", ExtraActionIcon: '\uf021'}
		left, top := m.headerExtraButton()
		if got := m.headerHoverAtLocked(card.x+left+14, card.y+m.contentTopLocked()+top+14); got != 1 {
			t.Fatalf("scale %d header extra hover = %d at button centre, want 1", scale, got)
		}
	}
}
