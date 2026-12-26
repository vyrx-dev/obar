package menu

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func wallpaperTestCards(count int) []WallpaperCard {
	cards := make([]WallpaperCard, count)
	for i := range cards {
		cards[i] = WallpaperCard{
			Path: "/wallpapers/" + string(rune('a'+i)) + ".jpg",
			Name: string(rune('a'+i)) + ".jpg",
		}
	}
	return cards
}

type wallpaperTestState struct {
	menu      *Menu
	applied   string
	applyHits int
	needs     []WallpaperNeed
}

func newWallpaperTestMenu(t *testing.T, cards []WallpaperCard, emptyText string, scanning bool) *wallpaperTestState {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, theme.WallpaperMenuWidth, 100)
	state := &wallpaperTestState{menu: m}
	m.hover = -1
	m.items = nil
	m.header = Header{}
	m.cardWidth = theme.WallpaperMenuWidth
	m.wallpaper = newWallpaperState(cards, emptyText, scanning,
		func(int) int { return 0 },
		func(path string) {
			state.applied = path
			state.applyHits++
		},
		func(need WallpaperNeed) {
			if !m.mu.TryLock() {
				t.Fatal("preview callback under menu lock")
			}
			m.mu.Unlock()
			state.needs = append(state.needs, need)
		})
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	return state
}

func wallpaperPreviewPoint(m *Menu, slot int32) (x, y int32) {
	card := m.cardRectLocked()
	p := wallpaperLayoutFor(m.cardWidth, m.height, m.scale, m.wallpaperOffset.Load()).slots[slot+wallpaperSlotRange].preview
	return card.x + (p.x+p.w/2)/m.scale, card.y + (p.y+p.h/2)/m.scale
}

func TestWallpaperPickerGeometryIsFiveCards(t *testing.T) {
	layout := wallpaperLayoutFor(theme.WallpaperMenuWidth, 560, 1, 0)
	if theme.WallpaperMenuWidth != 960 || layout.height != 243 || layout.search != (rect{0, 12, 960, 34}) {
		t.Fatalf("unexpected card geometry %+v", layout)
	}
	want := []rect{{24, 90, 144, 81}, {184, 90, 144, 81}, {344, 54, 272, 153}, {632, 90, 144, 81}, {792, 90, 144, 81}}
	for i, box := range layout.slots {
		p := box.preview
		if p != want[i] || p.w*9 != p.h*16 || box.label.y != p.y+p.h+4 || box.label.h != 22 {
			t.Fatalf("slot %d = %+v, want 16:9 preview %+v and caption", i, box, want[i])
		}
		if i > 0 && p.x-want[i-1].x-want[i-1].w != 16 {
			t.Fatalf("uneven gap at slot %d", i)
		}
	}
	focal, side := layout.slots[2].preview, layout.slots[1].preview
	if focal.w*focal.h < 3*side.w*side.h {
		t.Fatal("focal area should exceed three side thumbnails")
	}
}

func TestWallpaperLayoutHitsFollowClippedAndMovingSlots(t *testing.T) {
	m := newWallpaperTestMenu(t, wallpaperTestCards(7), "", false).menu
	for _, screen := range []int32{1920, 960, 800, 451, 280, 24} {
		m.cardWidth = wallpaperCardWidthFor(screen)
		m.surfaceW = m.cardWidth
		m.publishDrawStateLocked()
		if m.cardWidth != min(int32(960), max(1, screen-24)) {
			t.Fatalf("screen %d gives width %d", screen, m.cardWidth)
		}
		for _, scale := range []int32{1, 2} {
			m.scale = scale
			for _, offset := range []int32{-16 * scale, 0, 13 * scale} {
				m.wallpaperOffset.Store(offset)
				layout := wallpaperLayoutFor(m.cardWidth, m.height, scale, offset)
				for i, box := range layout.slots {
					p := box.preview
					left, right := max(scale, p.x), min(layout.width-scale, p.x+p.w)
					if right-left < scale {
						continue
					}
					// Sample the first and last whole logical coordinates inside the clip.
					for _, px := range []int32{left + scale - 1, right - 1} {
						for _, py := range []int32{p.y + scale - 1, box.label.y + box.label.h - 1} {
							got, ok := m.wallpaperSlotAtLocked(px/scale, py/scale)
							if !ok || got != int32(i)-2 {
								t.Fatalf("screen %d scale %d offset %d: %d,%d hit %d,%v in %+v", screen, scale, offset, px, py, got, ok, box)
							}
						}
					}
					if _, ok := m.wallpaperSlotAtLocked((right+scale-1)/scale, p.y/scale); ok {
						t.Fatalf("gap or clipped edge after %d was clickable", i)
					}
				}
				if _, ok := m.wallpaperSlotAtLocked(m.cardWidth/2, layout.search.y/scale); ok {
					t.Fatal("search row was clickable")
				}
			}
		}
	}
}

func TestWallpaperCardWidthClampsToTheOutput(t *testing.T) {
	if got := wallpaperCardWidthFor(1600); got != theme.WallpaperMenuWidth {
		t.Fatalf("wide output width = %d, want 960", got)
	}
	if got := wallpaperCardWidthFor(800); got != 776 {
		t.Fatalf("narrow output width = %d, want 800-24 = 776", got)
	}
	if got := wallpaperCardWidthFor(0); got != theme.WallpaperMenuWidth {
		t.Fatalf("unknown output width = %d, want 960", got)
	}
}

func TestWallpaperCardIsCentredOnTheOutput(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.anchor = AnchorCenter
	m.cardWidth = wallpaperCardWidthFor(1920)
	if got := m.settledLeft(1920); got != (1920-m.cardWidth)/2 {
		t.Fatalf("1920 centred left = %d, want %d", got, (1920-m.cardWidth)/2)
	}
	m.cardWidth = wallpaperCardWidthFor(800)
	if got := m.settledLeft(800); got != (800-m.cardWidth)/2 || got != 12 {
		t.Fatalf("800 centred left = %d, want 12", got)
	}
}

func TestWallpaperCardKeepsTheBarSideAttachment(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := slideTestMenu(t, position, theme.WallpaperMenuWidth, 100)
		m.anchor = AnchorCenter
		m.cardWidth = theme.WallpaperMenuWidth
		m.wallpaper = newWallpaperState(wallpaperTestCards(5), "", false,
			func(int) int { return 0 }, nil, nil)
		m.height = m.wallpaperCardHeightLocked()
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		m.publishDrawStateLocked()
		canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
		card := m.cardRectLocked()
		barEdge := card.y + card.h - 1
		if position == theme.BarTop {
			barEdge = card.y
		}
		if got := redAt(canvas, card.x+card.w/2, barEdge); got != theme.MenuBackground.R {
			t.Fatalf("%v bar-side edge red = %#x, want the attached surface", position, got)
		}
		if card.x != (m.surfaceW-card.w)/2 {
			t.Fatalf("%v card x = %d, want centred %d", position, card.x, (m.surfaceW-card.w)/2)
		}
	}
}

func TestWallpaperPagingWrapsBothEnds(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu

	m.wallpaper.index = 4
	m.wallpaperStepLocked(1)()
	if m.wallpaper.index != 0 {
		t.Fatalf("last + 1 = %d, want wrap to 0", m.wallpaper.index)
	}
	if !m.wallpaperAnim.active || m.wallpaperAnim.from != float64(theme.WallpaperPreviewGap) {
		t.Fatalf("wrap snap = %+v, want +16 px from the right", m.wallpaperAnim)
	}
	if len(state.needs) == 0 {
		t.Fatal("the wrapped-in card did not request its previews")
	}

	m.wallpaper.index = 0
	m.wallpaperOffset.Store(0)
	m.wallpaperStepLocked(-1)
	if m.wallpaper.index != 4 {
		t.Fatalf("first - 1 = %d, want wrap to 4", m.wallpaper.index)
	}
	if m.wallpaperAnim.from != -float64(theme.WallpaperPreviewGap) {
		t.Fatalf("reverse wrap snap = %v, want -16 px", m.wallpaperAnim.from)
	}

	m.wallpaper.index = 4
	m.wallpaperStepLocked(wallpaperPageStep)
	if m.wallpaper.index != 2 {
		t.Fatalf("page down from 4 = %d, want 2", m.wallpaper.index)
	}
	m.wallpaper.index = 1
	m.wallpaperStepLocked(-wallpaperPageStep)
	if m.wallpaper.index != 3 {
		t.Fatalf("page up from 1 = %d, want 3", m.wallpaper.index)
	}
}

func TestWallpaperPagingNeedsTwoCards(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(1), "", false)
	m := state.menu
	m.wallpaperStepLocked(1)
	if m.wallpaper.index != 0 || m.wallpaperAnim.active {
		t.Fatalf("single card moved: index %d, anim %+v", m.wallpaper.index, m.wallpaperAnim)
	}
}

func TestWallpaperRecentreSnapsWithTheFrameLoop(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.wallpaperStepLocked(1)
	if !m.wallpaperAnim.active {
		t.Fatal("recentre did not start a snap")
	}
	if m.wallpaperAnim.duration != theme.WallpaperSnapDuration || theme.WallpaperSnapDuration != 200*time.Millisecond {
		t.Fatalf("snap duration = %v, want 200 ms", m.wallpaperAnim.duration)
	}
	if m.wallpaperOffset.Load() != theme.WallpaperPreviewGap {
		t.Fatalf("start offset = %d, want %d", m.wallpaperOffset.Load(), theme.WallpaperPreviewGap)
	}
	// Advancing the existing frame machinery lands the row at zero and clears
	// the animation; no timer exists to do it.
	m.wallpaperAnim.start = time.Now().Add(-3 * theme.WallpaperSnapDuration)
	m.frameStep()
	if m.wallpaperAnim.active {
		t.Fatal("the snap did not finish on the frame callback")
	}
	if m.wallpaperOffset.Load() != 0 {
		t.Fatalf("settled offset = %d, want 0", m.wallpaperOffset.Load())
	}
}

func TestWallpaperSideClickRecentresAndCentreClickApplies(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu

	sideX, sideY := wallpaperPreviewPoint(m, 1)
	m.handleClick(sideX, sideY, wl.BtnLeft, 0)
	if m.wallpaper.index != 1 {
		t.Fatalf("side click index = %d, want 1", m.wallpaper.index)
	}
	if state.applyHits != 0 {
		t.Fatal("a side click applied a wallpaper")
	}
	if !m.open {
		t.Fatal("a side click closed the picker")
	}

	centreX, centreY := wallpaperPreviewPoint(m, 0)
	m.handleClick(centreX, centreY, wl.BtnLeft, 0)
	if state.applyHits != 1 || state.applied != wallpaperTestCards(5)[1].Path {
		t.Fatalf("centre click = %q (%d hits), want b.jpg once", state.applied, state.applyHits)
	}
	if !m.open {
		t.Fatal("the picker closed before the apply result")
	}
}

func TestWallpaperEnterAppliesTheCentre(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.wallpaper.index = 1
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if state.applied != wallpaperTestCards(3)[1].Path || state.applyHits != 1 {
		t.Fatalf("Enter applied %q (%d hits), want the centre once", state.applied, state.applyHits)
	}
	if !m.open {
		t.Fatal("Enter closed the picker before the apply result")
	}
}

func TestWallpaperKeysAndWheelPageTheCarousel(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(6), "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
	if m.wallpaper.index != 1 {
		t.Fatalf("right arrow index = %d, want 1", m.wallpaper.index)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyLeft})
	if m.wallpaper.index != 0 {
		t.Fatalf("left arrow index = %d, want 0", m.wallpaper.index)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyPageDown})
	if m.wallpaper.index != 3 {
		t.Fatalf("page down index = %d, want 3", m.wallpaper.index)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyPageUp})
	if m.wallpaper.index != 0 {
		t.Fatalf("page up index = %d, want 0", m.wallpaper.index)
	}
	m.handleScroll(0, 0, 1)
	if m.wallpaper.index != 1 {
		t.Fatalf("vertical wheel index = %d, want 1", m.wallpaper.index)
	}
	m.handleHorizontalScroll(0, 0, 1, true)
	if m.wallpaper.index != 2 {
		t.Fatalf("horizontal swipe index = %d, want 2", m.wallpaper.index)
	}
	m.handleHorizontalScroll(0, 0, -2, false)
	if m.wallpaper.index != 0 {
		t.Fatalf("horizontal multi-notch reverse index = %d, want 0", m.wallpaper.index)
	}
}

func TestWallpaperDiagonalScroll(t *testing.T) {
	for _, tt := range []struct {
		x      float64
		xFirst bool
		want   int
	}{
		{15, false, 1}, {-15, false, 1},
		{15, true, 1}, {-15, true, 8},
	} {
		m := newWallpaperTestMenu(t, wallpaperTestCards(9), "", false).menu
		var gesture wl.ScrollGesture
		for _, horizontal := range []bool{tt.xFirst, !tt.xFirst} {
			delta := 15.0
			if horizontal {
				delta = tt.x
			}
			m.handleAxisScroll(0, 0, gesture.Add(horizontal, delta, 100))
		}
		if m.wallpaper.index != tt.want {
			t.Fatalf("x=%v xFirst=%t index = %d, want %d", tt.x, tt.xFirst, m.wallpaper.index, tt.want)
		}
	}
}

func TestWallpaperTouchpadAndWheelScrolling(t *testing.T) {
	// 0 and 1 matches stay stationary without firing thumbnail fetches.
	for _, count := range []int{0, 1} {
		state := newWallpaperTestMenu(t, wallpaperTestCards(count), "", false)
		m := state.menu
		calls := 0
		m.wallpaper.onVisible = func(WallpaperNeed) { calls++ }
		m.handleScroll(0, 0, 1)
		m.handleHorizontalScroll(0, 0, 1, true)
		if m.wallpaper.index != 0 || calls != 0 {
			t.Fatalf("count=%d scrolled: index=%d calls=%d", count, m.wallpaper.index, calls)
		}
	}

	// Three entries must cycle cleanly through all three on single-notch steps
	// (previously notches*3 wrapped back to the same index).
	for _, axis := range []string{"vertical", "horizontal"} {
		t.Run("three_entries_"+axis, func(t *testing.T) {
			state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
			m := state.menu
			var visits []int
			step := func(notches int, first bool) {
				if axis == "vertical" {
					m.handleScroll(0, 0, notches)
				} else {
					m.handleHorizontalScroll(0, 0, notches, first)
				}
				visits = append(visits, m.wallpaper.index)
			}
			step(1, true)
			step(1, false)
			step(1, false)
			want := []int{1, 2, 0}
			for i := range want {
				if visits[i] != want[i] {
					t.Fatalf("%s 3-entry visits = %v, want %v", axis, visits, want)
				}
			}
			// Reverse wrap.
			step(-1, true)
			if m.wallpaper.index != 2 {
				t.Fatalf("%s reverse wrap index = %d, want 2", axis, m.wallpaper.index)
			}
		})
	}

	// 2, 6, and 9 matches: multi-notch stepping and wraparound during a decode.
	for _, count := range []int{2, 6, 9} {
		state := newWallpaperTestMenu(t, wallpaperTestCards(count), "", false)
		m := state.menu
		startWallpaperRequests(t, m) // One decode is still outstanding.
		m.handleHorizontalScroll(0, 0, 2, false)
		want := 2 % count
		if m.wallpaper.index != want {
			t.Fatalf("count=%d +2 horizontal = %d, want %d", count, m.wallpaper.index, want)
		}
		m.handleScroll(0, 0, -1)
		wantBack := (want - 1 + count) % count
		if m.wallpaper.index != wantBack {
			t.Fatalf("count=%d -1 vertical = %d, want %d", count, m.wallpaper.index, wantBack)
		}
		if len(state.needs) != 1 {
			t.Fatalf("count=%d requested already visible thumbnails on reversal", count)
		}
	}

	// Closed or destroyed wallpaper menus ignore scroll without panicking.
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.open = false
	m.handleHorizontalScroll(0, 0, 1, true)
	if m.wallpaper.index != 0 {
		t.Fatalf("closed menu scrolled to %d", m.wallpaper.index)
	}
	m.open = true
	m.destroyed = true
	m.handleScroll(0, 0, 1)
	if m.wallpaper.index != 0 {
		t.Fatalf("destroyed menu scrolled to %d", m.wallpaper.index)
	}
}

func TestWallpaperEscapeClosesWithoutApplying(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.open {
		t.Fatal("Escape did not close the picker")
	}
	if state.applyHits != 0 {
		t.Fatal("Escape applied a wallpaper")
	}
}

func TestWallpaperEmptyAndErrorStatesStayOneStaticRow(t *testing.T) {
	for _, test := range []struct {
		name     string
		text     string
		scanning bool
	}{
		{"no files", "no wallpapers found", false},
		{"missing directory", "wallpaper directory missing", false},
		{"still scanning", "no wallpapers found", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := newWallpaperTestMenu(t, nil, test.text, test.scanning)
			state.menu.SetWallpaperScanning(test.scanning)
			draw := state.menu.drawState.Load()
			if draw == nil || draw.wallpaper == nil {
				t.Fatal("the picker page was not published")
			}
			if draw.wallpaper.emptyText != test.text {
				t.Fatalf("empty text = %q, want %q", draw.wallpaper.emptyText, test.text)
			}
			if draw.wallpaper.scanning != test.scanning {
				t.Fatalf("scanning = %v, want %v", draw.wallpaper.scanning, test.scanning)
			}
			if len(draw.wallpaper.cards) != 0 {
				t.Fatalf("empty state drew %d cards", len(draw.wallpaper.cards))
			}
			// The page paints without a preview and without panicking; the
			// caller only appends cards once a page arrives.
			drawSlideTest(state.menu, state.menu.surfaceW, state.menu.surfaceH)
		})
	}
}

func startWallpaperRequests(t *testing.T, m *Menu) {
	t.Helper()
	m.mu.Lock()
	request := m.wallpaperRequestLocked()
	m.mu.Unlock()
	if request == nil {
		t.Fatal("missing initial preview request")
	}
	request()
}

func wallpaperTestThumbnail(need WallpaperNeed) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, int(need.Width), int(need.Height)))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	return img
}

func (s *wallpaperTestState) complete(t *testing.T, path string) {
	t.Helper()
	need := s.menu.wallpaper.inFlight
	if need.Path != path || len(s.needs) == 0 || s.needs[len(s.needs)-1] != need {
		t.Fatalf("in flight %+v, want %s, submitted %+v", need, path, s.needs)
	}
	thumb := wallpaperTestThumbnail(need)
	s.menu.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
}

func TestWallpaperOnlyTheVisibleFiveAskForPreviews(t *testing.T) {
	cards := wallpaperTestCards(7)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	for _, i := range []int{0, 6, 1, 5, 2} {
		state.complete(t, cards[i].Path)
	}
	if len(state.needs) != 5 || m.wallpaperRequestLocked() != nil {
		t.Fatalf("unexpected work %+v", state.needs)
	}
	m.handleScroll(0, 0, 1)
	state.complete(t, cards[3].Path)
	if len(state.needs) != 6 {
		t.Fatalf("expected only the entering card, got %+v", state.needs)
	}
}

func TestWallpaperBlockedDecodeRechecksLatestSelection(t *testing.T) {
	cards := wallpaperTestCards(128)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	// Cross more files than the former FIFO could hold, then reverse.
	for range 100 {
		m.handleScroll(0, 0, 1)
	}
	for range 20 {
		m.handleHorizontalScroll(0, 0, -1, false)
	}
	if len(state.needs) != 1 {
		t.Fatalf("queued stale work: %v", state.needs)
	}
	state.complete(t, cards[0].Path)
	if len(m.wallpaper.thumbs) != 0 {
		t.Fatal("stale completion displaced a visible thumbnail")
	}
	for _, i := range []int{80, 79, 81, 78, 82} {
		state.complete(t, cards[i].Path)
	}
	if len(state.needs) != 6 || m.wallpaper.inFlight.Path != "" {
		t.Fatalf("unexpected remaining work: %v", state.needs)
	}
	m.handleScroll(0, 0, -80)
	state.complete(t, cards[0].Path)
}

func TestWallpaperDecodeFailureAdvancesWithoutRetry(t *testing.T) {
	cards := wallpaperTestCards(3)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	m.SetWallpaperThumbnail(state.needs[0], nil, nil)
	state.complete(t, cards[2].Path)
	state.complete(t, cards[1].Path)
	for range 10 {
		m.handleScroll(0, 0, 1)
		m.frameStep()
		drawSlideTest(m, m.surfaceW, m.surfaceH)
	}
	if len(state.needs) != 3 || m.wallpaper.inFlight.Path != "" {
		t.Fatalf("failed preview retried: %v", state.needs)
	}
}

func TestWallpaperDrawsSelectionBorderAndDimsSides(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	layout := wallpaperLayoutFor(m.cardWidth, m.height, 1, 0)
	contentTop := card.y + layout.slots[2].preview.y
	centreLeft := card.x + layout.slots[2].preview.x

	if got := redAt(canvas, centreLeft+1, contentTop+8); got != theme.AccentForeground.R {
		t.Fatalf("selection border red = %#x, want %#x", got, theme.AccentForeground.R)
	}
	if got := redAt(canvas, centreLeft+2, contentTop+8); got != theme.MenuBackground.R {
		t.Fatalf("selection inner gap red = %#x, want %#x", got, theme.MenuBackground.R)
	}
	sideLeft := card.x + layout.slots[1].preview.x
	sideTop := card.y + layout.slots[1].preview.y
	sideRed := redAt(canvas, sideLeft+20, sideTop+20)
	if sideRed >= theme.MenuArtPlaceholder.R {
		t.Fatalf("side preview red = %#x, want a dimmed placeholder below %#x", sideRed, theme.MenuArtPlaceholder.R)
	}
	if got := redAt(canvas, centreLeft+20, contentTop+20); got != theme.MenuArtPlaceholder.R {
		t.Fatalf("centre placeholder red = %#x, want the opaque media placeholder %#x", got, theme.MenuArtPlaceholder.R)
	}
	// The bar-attached edge keeps the 10 px band with no border line.
	if got := redAt(canvas, card.x+card.w/2, card.y+card.h-1); got != theme.MenuBackground.R {
		t.Fatalf("bar-side band red = %#x, want %#x", got, theme.MenuBackground.R)
	}
}

func TestWallpaperSearchFiltersPagingAndApply(t *testing.T) {
	cards := []WallpaperCard{
		{Path: "/w/sunset.jpg", Name: "sunset.jpg"},
		{Path: "/w/forest.jpg", Name: "forest.jpg"},
		{Path: "/w/sunrise.jpg", Name: "sunrise.jpg"},
		{Path: "/w/mountain.jpg", Name: "mountain.jpg"},
		{Path: "/w/sunbeam.jpg", Name: "sunbeam.jpg"},
	}
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	for _, r := range "SUN" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if m.wallpaper.query != "SUN" {
		t.Fatalf("query = %q, want SUN", m.wallpaper.query)
	}
	if len(m.wallpaper.matches) != 3 {
		t.Fatalf("matches = %d, want the three sun wallpapers", len(m.wallpaper.matches))
	}
	if m.wallpaper.index != 0 {
		t.Fatalf("filtered index = %d, want 0", m.wallpaper.index)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
	if m.wallpaper.index != 1 || m.wallpaper.matches[1].Name != "sunrise.jpg" {
		t.Fatalf("filtered paging = %d %q, want sunrise.jpg", m.wallpaper.index, m.wallpaper.matches[m.wallpaper.index].Name)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if state.applied != "/w/sunrise.jpg" || !strings.HasSuffix(state.applied, "sunrise.jpg") {
		t.Fatalf("filtered Enter applied %q, want sunrise.jpg", state.applied)
	}
}

func TestWallpaperSearchBackspaceEditsTheQuery(t *testing.T) {
	cards := []WallpaperCard{
		{Path: "/w/alpha.jpg", Name: "alpha.jpg"},
		{Path: "/w/beta.jpg", Name: "beta.jpg"},
	}
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	for _, r := range "al" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if len(m.wallpaper.matches) != 1 || m.wallpaper.matches[0].Name != "alpha.jpg" {
		t.Fatalf("query al matches = %+v", m.wallpaper.matches)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if m.wallpaper.query != "a" || len(m.wallpaper.matches) != 2 {
		t.Fatalf("backspace left query %q with %d matches, want a and both files", m.wallpaper.query, len(m.wallpaper.matches))
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if m.wallpaper.query != "" || len(m.wallpaper.matches) != 2 {
		t.Fatalf("second backspace left query %q with %d matches", m.wallpaper.query, len(m.wallpaper.matches))
	}
}

func TestWallpaperSearchEscapeClearsBeforeClosing(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(4), "", false)
	m := state.menu
	for _, r := range "no such" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !m.open {
		t.Fatal("the first Escape closed the picker instead of clearing the search")
	}
	if m.wallpaper.query != "" || len(m.wallpaper.matches) != 4 {
		t.Fatalf("clear left query %q with %d matches", m.wallpaper.query, len(m.wallpaper.matches))
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.open {
		t.Fatal("the second Escape did not close the picker")
	}
}

func TestWallpaperSearchEmptyResultShowsTheStaticRow(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "no wallpapers found", false)
	m := state.menu
	for _, r := range "zzz" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil {
		t.Fatal("the picker page was not published")
	}
	if len(draw.wallpaper.cards) != 0 {
		t.Fatalf("filtered empty state drew %d cards", len(draw.wallpaper.cards))
	}
	if draw.wallpaper.emptyText != "no wallpapers found" || draw.wallpaper.scanning {
		t.Fatalf("empty row = %q scanning %v, want the static no-results row", draw.wallpaper.emptyText, draw.wallpaper.scanning)
	}
	if draw.wallpaper.query != "zzz" {
		t.Fatalf("drawn query = %q, want zzz", draw.wallpaper.query)
	}
}

func TestWallpaperSearchRowIsBorderlessAndAboveTheCarousel(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	layout := wallpaperLayoutFor(m.cardWidth, m.height, 1, 0)
	left, top, width, height := layout.search.x, layout.search.y, layout.search.w, layout.search.h
	if left != 0 || top != 12 || width != theme.WallpaperMenuWidth || height != theme.WallpaperSearchHeight {
		t.Fatalf("search row = %d,%d %dx%d, want the full borderless row", left, top, width, height)
	}
	x := card.x + left
	y := card.y + top
	// The row has no #202020 box and no 1 px edge: the card surface shows
	// through, and only the magnifier and text are painted.
	if got := redAt(canvas, x+2, y+2); got != theme.MenuBackground.R {
		t.Fatalf("search row fill red = %#x, want the card surface %#x", got, theme.MenuBackground.R)
	}
	if got := redAt(canvas, x+width-2, y+height-2); got != theme.MenuBackground.R {
		t.Fatalf("search row corner red = %#x, want no box", got)
	}
	if theme.WallpaperSearchIconInset != 26 || theme.WallpaperSearchIconSize != 14 {
		t.Fatalf("search glyph geometry = inset %d size %d, want 26/14",
			theme.WallpaperSearchIconInset, theme.WallpaperSearchIconSize)
	}
	if card.y+layout.slots[2].preview.y <= y+height {
		t.Fatal("the carousel does not start below the search row")
	}
}

func TestWallpaperAutoTypesWithoutAClick(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Rune: 'b'})
	if m.wallpaper.query != "b" {
		t.Fatalf("typing outside the search row produced query %q", m.wallpaper.query)
	}
}

func TestWallpaperRandomStartUsesTheInjectedIndex(t *testing.T) {
	cards := wallpaperTestCards(8)
	state := newWallpaperState(cards, "", false, func(count int) int {
		if count != len(cards) {
			t.Fatalf("random count = %d, want %d", count, len(cards))
		}
		return 5
	}, nil, nil)
	if state.index != 5 {
		t.Fatalf("random start = %d, want 5", state.index)
	}
	// A picker opened before the scan picks randomly on its first page too.
	pending := newWallpaperState(nil, "", true, func(count int) int {
		if count != len(cards) {
			t.Fatalf("pending random count = %d, want %d", count, len(cards))
		}
		return 6
	}, nil, nil)
	if !pending.randomPending {
		t.Fatal("an empty open did not defer the random start")
	}
	pending.cards = append(pending.cards, cards...)
	pending.rebuildMatches()
	if pending.randomPending {
		pending.index = pending.randomIndex()
		pending.randomPending = false
	}
	if pending.index != 6 {
		t.Fatalf("deferred random start = %d, want 6", pending.index)
	}
}

func TestWallpaperBurstsKeepPreviewsOnScreen(t *testing.T) {
	cards := wallpaperTestCards(5)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	reds := []byte{75, 113, 151, 189, 227}
	for _, i := range []int{0, 4, 1, 3, 2} {
		need := m.wallpaper.inFlight
		if need.Path != cards[i].Path {
			t.Fatalf("expected request for %s, got %s", cards[i].Path, need.Path)
		}
		thumb := wallpaperTestThumbnail(need)
		for px := 0; px < len(thumb.Pix); px += 4 {
			thumb.Pix[px] = reds[i]
		}
		m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
	}
	want := 0
	for _, step := range []int{1, -1, 3, -7} {
		for range 12 {
			m.handleScroll(0, 0, step)
			want = wallpaperWrap(want+step, len(cards))
			offset := m.wallpaperOffset.Load()
			if m.wallpaper.index != want || offset < -16 || offset > 16 || (step*step > 1 && offset != 0) {
				t.Fatalf("step %d index %d want %d, offset %d", step, m.wallpaper.index, want, offset)
			}
			canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
			for _, slot := range wallpaperSlots {
				x, y := wallpaperPreviewPoint(m, slot)
				r := redAt(canvas, x, y)
				expected := reds[(want+int(slot)+len(cards))%len(cards)]
				if slot != 0 {
					expected = byte((20*148 + int(expected)*107) / 255)
				}
				if r != expected {
					t.Fatalf("step %d offset %d slot %d red %d, want %d", step, offset, slot, r, expected)
				}
			}
		}
	}
	if len(state.needs) != 5 {
		t.Fatal("burst re-requested cached previews")
	}
}

func TestWallpaperCacheRetainsVisiblePairsAndReversals(t *testing.T) {
	cards := wallpaperTestCards(20)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	for _, i := range []int{0, 19, 1, 18, 2} {
		state.complete(t, cards[i].Path)
	}
	for i := 3; i < 20; i++ {
		m.handleScroll(0, 0, 1)
		state.complete(t, cards[i].Path)
		if len(m.wallpaper.thumbs)*2 > theme.WallpaperThumbLimit {
			t.Fatal("cache exceeded image cap")
		}
		for _, entry := range m.drawState.Load().wallpaper.cards {
			if entry.large == nil || entry.small == nil {
				t.Fatalf("visible pair evicted: %+v", entry)
			}
		}
		before := len(state.needs)
		m.handleScroll(0, 0, -1)
		m.handleScroll(0, 0, 1)
		if len(state.needs) != before {
			t.Fatal("immediate reversal missed cache")
		}
	}
	m.Close()
	m.Destroy()
	if m.wallpaper != nil || m.drawState.Load() != nil {
		t.Fatal("closed menu kept previews")
	}
}

func TestWallpaperHoverStrokeOnlyOnDrawnSides(t *testing.T) {
	m := newWallpaperTestMenu(t, wallpaperTestCards(2), "", false).menu
	x, y := wallpaperPreviewPoint(m, 1)
	if _, ok := m.wallpaperSlotAtLocked(x, y); ok {
		t.Fatal("absent slot accepted a click")
	}
	x, y = wallpaperPreviewPoint(m, -1)
	edge := x - theme.WallpaperSidePreviewWidth/2
	sample := func() byte { return redAt(drawSlideTest(m, m.surfaceW, m.surfaceH), edge, y) }
	before := sample()
	m.handleHover(x, y, true)
	if sample() <= before {
		t.Fatal("side hover did not brighten edge")
	}
	m.handleHover(x, y, false)
	if sample() != before {
		t.Fatal("side hover remained after leave")
	}
}

func TestWallpaperApplyFailureShowsTheErrorRowAndKeepsTheCard(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.SetWallpaperError("could not apply wallpaper")
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil || draw.wallpaper.errorText != "could not apply wallpaper" {
		t.Fatalf("error row = %+v", draw.wallpaper)
	}
	if !m.open {
		t.Fatal("the failure closed the card")
	}
	// A paging step clears the row for the next try.
	m.wallpaperStepLocked(1)
	draw = m.drawState.Load()
	if draw == nil || draw.wallpaper == nil || draw.wallpaper.errorText != "" {
		t.Fatalf("the error row survived a step: %+v", draw.wallpaper)
	}
}

func TestWallpaperCloseDropsThePickerState(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	state.complete(t, wallpaperTestCards(3)[0].Path)
	m.Close()
	if m.wallpaper != nil {
		t.Fatal("the closed picker kept its card and thumbnail state")
	}
	m.Destroy()
	if m.wallpaper != nil || m.drawState.Load() != nil {
		t.Fatal("the destroyed picker kept its state or draw snapshot")
	}
}

func TestWallpaperShortListDrawsEachCardOnce(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(1), "", false)
	draw := state.menu.drawState.Load()
	if draw == nil || draw.wallpaper == nil {
		t.Fatal("the picker page was not published")
	}
	if len(draw.wallpaper.cards) != 1 || draw.wallpaper.cards[0].slot != 0 {
		t.Fatalf("single card slots = %+v, want only the centre", draw.wallpaper.cards)
	}
	state = newWallpaperTestMenu(t, wallpaperTestCards(2), "", false)
	draw = state.menu.drawState.Load()
	if draw == nil || draw.wallpaper == nil || len(draw.wallpaper.cards) != 2 {
		t.Fatalf("two-card slots = %+v, want each card once", draw.wallpaper)
	}
}

func TestWallpaperAddCardsPublishesTheScanAndRandomises(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.WallpaperMenuWidth, 100)
	m.hover = -1
	m.items = nil
	m.header = Header{}
	m.cardWidth = theme.WallpaperMenuWidth
	m.wallpaper = newWallpaperState(nil, "no wallpapers found", true,
		func(count int) int {
			if count != 6 {
				t.Fatalf("random count = %d, want all six published cards", count)
			}
			return 3
		}, nil, nil)
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()

	m.AddWallpaperCards(wallpaperTestCards(6))

	if len(m.wallpaper.cards) != 6 {
		t.Fatalf("published cards = %d, want 6", len(m.wallpaper.cards))
	}
	if m.wallpaper.index != 3 || m.wallpaper.randomPending {
		t.Fatalf("published start = %d (pending %v), want the injected random 3",
			m.wallpaper.index, m.wallpaper.randomPending)
	}
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil || len(draw.wallpaper.cards) == 0 {
		t.Fatal("the published scan did not reach the draw state")
	}
}

func TestWallpaperThumbnailArrivesForTheAskedSize(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	thumb := image.NewNRGBA(image.Rect(0, 0, int(theme.WallpaperPreviewWidth), int(theme.WallpaperPreviewHeight)))
	for i := range thumb.Pix {
		thumb.Pix[i] = 0xff
	}
	startWallpaperRequests(t, m)
	m.SetWallpaperThumbnail(state.needs[0], thumb, state.needs[0].SideThumbnail(thumb))
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil {
		t.Fatal("the picker page was not published")
	}
	found := false
	for _, entry := range draw.wallpaper.cards {
		if entry.path == wallpaperTestCards(3)[0].Path && entry.large == thumb {
			found = true
		}
	}
	if !found {
		t.Fatal("the centre preview did not receive its decoded thumbnail")
	}
	small := m.wallpaper.thumbnail(wallpaperTestCards(3)[0].Path).small
	if small == nil {
		t.Fatal("the side preview was not scaled from the one decoded image")
	}
	if bounds := small.Bounds(); bounds.Dx() != int(theme.WallpaperSidePreviewWidth) || bounds.Dy() != int(theme.WallpaperSidePreviewHeight) {
		t.Fatalf("side preview = %dx%d", bounds.Dx(), bounds.Dy())
	}
}

func TestWallpaperNarrowOutputRequestsOnlyVisibleSlots(t *testing.T) {
	cards := wallpaperTestCards(8)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	m.cardWidth = wallpaperCardWidthFor(480)
	m.surfaceW = m.cardWidth
	m.publishDrawStateLocked()
	startWallpaperRequests(t, m)
	for _, i := range []int{0, 7, 1} {
		state.complete(t, cards[i].Path)
	}
	if len(state.needs) != 3 {
		t.Fatalf("requested clipped cards: %+v", state.needs)
	}
}

func TestWallpaperScaledSlideClipsAndHitsTheSamePixels(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })
	for _, opacity := range []uint32{uint32(theme.SurfaceOpacityOpaque), uint32(theme.SurfaceOpacityDimmed)} {
		theme.SurfaceOpacity.Store(opacity)
		for _, position := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
			state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
			m := state.menu
			m.placement.Position = position
			m.cardWidth = wallpaperCardWidthFor(800)
			m.surfaceW = m.cardWidth
			m.scale = 2
			m.progress.Store(750)
			m.publishDrawStateLocked()
			startWallpaperRequests(t, m)
			state.complete(t, m.wallpaper.cards[0].Path)
			width, height := m.surfaceW*m.scale, m.surfaceH*m.scale
			pix := make([]byte, width*height*4)
			m.draw(pix, width, height, width*4, m.scale)
			x := m.surfaceW / 2
			var visible, clipped int
			for y := range m.surfaceH {
				offset := (y*m.scale*width + x*m.scale) * 4
				if pix[offset+2] == 255 {
					visible++
					if slot, ok := m.wallpaperSlotAtLocked(x, y); !ok || slot != 0 {
						t.Fatalf("missed revealed focal pixel at %d,%d", x, y)
					}
				} else if pix[offset+3] == 0 {
					clipped++
					if _, ok := m.wallpaperSlotAtLocked(x, y); ok {
						t.Fatalf("hit outside slide clip at %d,%d", x, y)
					}
				}
			}
			if visible == 0 || clipped == 0 {
				t.Fatalf("expected a partial reveal, got %d focal and %d clipped rows", visible, clipped)
			}
		}
	}
}

func TestWallpaperShortAndNarrowPixels(t *testing.T) {
	// Independent logical coordinates, including the remainder above each
	// preview after shrinking it to whole 16:9 units.
	for _, tc := range []struct {
		screenW, screenH, margin, requested, configured int32
		top, width, height, snap                        int32
	}{
		{320, 480, 0, 243, 243, 54, 272, 153, 8},
		{330, 480, 0, 243, 243, 54, 272, 153, 13},
		{300, 480, 0, 243, 243, 54, 272, 153, 0},
		{320, 240, 0, 204, 204, 57, 192, 108, 16},
		{330, 200, 0, 164, 164, 55, 128, 72, 16},
		{330, 240, 4, 200, 164, 55, 128, 72, 16},
		{320, 200, 0, 164, 150, 57, 96, 54, 16},
	} {
		for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
			for _, scale := range []int32{1, 2, 3} {
				t.Run(fmt.Sprintf("%dx%d/h%d/edge%d/%dx", tc.screenW, tc.screenH, tc.configured, position, scale), func(t *testing.T) {
					state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
					m := state.menu
					m.placement.Position, m.placement.Margin = position, tc.margin
					m.scale = scale
					m.cardWidth = wallpaperCardWidthFor(tc.screenW)
					m.maxHeight = cardHeightLimit(560, tc.screenH*scale, scale, m.placement)
					m.height = m.clampedCardHeightLocked(Header{}, nil)
					if m.height != tc.requested || m.cardWidth != tc.screenW-24 {
						t.Fatalf("requested %dx%d", m.cardWidth, m.height)
					}
					m.surfaceW, m.surfaceH = m.cardWidth, m.height
					m.publishDrawStateLocked()
					startWallpaperRequests(t, m)
					m.wallpaperConfigured(m.cardWidth, tc.configured)
					if tc.configured != tc.requested {
						state.complete(t, m.wallpaper.cards[0].Path)
						if len(m.wallpaper.thumbs) != 0 {
							t.Fatal("cached pre-configure size")
						}
					}
					for m.wallpaper.inFlight.Path != "" {
						need := m.wallpaper.inFlight
						if need.Width != tc.width*scale || need.Height != tc.height*scale {
							t.Fatalf("wrong decode size %dx%d", need.Width, need.Height)
						}
						state.complete(t, need.Path)
					}
					w, h := m.cardWidth*scale, tc.configured*scale
					canvas := &render.Canvas{Pix: make([]byte, w*h*4), W: w, H: h, Stride: w * 4}
					for _, direction := range []int32{0, -1, 1} {
						m.handleScroll(0, 0, int(direction))
						for m.wallpaper.inFlight.Path != "" {
							state.complete(t, m.wallpaper.inFlight.Path)
						}
						if got := m.wallpaperOffset.Load(); got != direction*tc.snap*scale {
							t.Fatalf("snap %d, direction %d", got, direction)
						}
						m.draw(canvas.Pix, w, h, w*4, scale)
						left := (m.cardWidth-tc.width)/2 + direction*tc.snap
						right, bottom := left+tc.width, tc.top+tc.height
						// Check all four edges, including every physical stroke and gap pixel.
						for y := tc.top * scale; y < bottom*scale; y++ {
							for x := left * scale; x < right*scale; x++ {
								d := min(x-left*scale, right*scale-1-x, y-tc.top*scale, bottom*scale-1-y)
								want := byte(255)
								if d < 2*scale {
									want = theme.AccentForeground.R
								} else if d < 3*scale {
									want = theme.MenuBackground.R
								}
								if got := redAt(canvas, x, y); got != want {
									t.Fatalf("dir %d at %d,%d red %d want %d", direction, x, y, got, want)
								}
							}
						}
						for _, y := range []int32{tc.top - 1, tc.top, bottom - 1, bottom + 4, bottom + 25, bottom + 26} {
							for _, x := range []int32{left - 1, left, right - 1, right} {
								slot, ok := m.wallpaperSlotAtLocked(x, y)
								want := x >= left && x < right && y >= tc.top && y < bottom+26
								if ok != want || ok && slot != 0 {
									t.Fatalf("dir %d at %d,%d hit %d,%v, want focal %v", direction, x, y, slot, ok, want)
								}
							}
						}
						for _, band := range [][2]int32{{12, 46}, {bottom + 4, bottom + 26}} {
							ink := false
							for y := band[0] * scale; y < band[1]*scale; y++ {
								for x := left * scale; x < right*scale; x++ {
									if redAt(canvas, x, y) > theme.MenuDivider.R {
										ink = true
									}
								}
							}
							if !ink {
								t.Fatalf("missing text in rows %v", band)
							}
						}
						if direction == 0 && tc.screenW == 330 && tc.height == 153 {
							if len(state.needs) != 1 {
								t.Fatal("border-only slots requested images")
							}
							for _, x := range []int32{0, 1, 304, 305} {
								if _, ok := m.wallpaperSlotAtLocked(x, 120); ok {
									t.Fatalf("invisible side hit at %d", x)
								}
							}
						}
					}
				})
			}
		}
	}
}

func TestWallpaperStationaryPointerTracksSnap(t *testing.T) {
	for _, tc := range []struct{ x, before, moving, settled int32 }{
		{700, 3, 3, 3}, {640, 3, -1, 3}, {784, -1, 3, -1},
	} {
		m := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false).menu
		check := func(want int32) {
			t.Helper()
			if m.hover != want || m.drawState.Load().wallpaper.hover != want {
				t.Fatalf("x=%d hover %d drawn %d, want %d", tc.x, m.hover, m.drawState.Load().wallpaper.hover, want)
			}
		}
		m.handleHover(tc.x, 120, true)
		check(tc.before)
		m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
		check(tc.moving)
		m.wallpaperAnim.start = time.Now().Add(-theme.WallpaperSnapDuration)
		m.frameStep()
		check(tc.settled)
		m.handleHover(tc.x, 120, false)
		m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
		check(-1)
	}
}

func TestWallpaperExactPageWrapSettlesSnap(t *testing.T) {
	m := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false).menu
	m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
	if !m.wallpaperAnim.active || m.wallpaperOffset.Load() == 0 {
		t.Fatal("no initial snap")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyPageDown})
	if m.wallpaper.index != 1 || m.wallpaperAnim.active || m.wallpaperOffset.Load() != 0 {
		t.Fatal("exact wrap left a displaced row")
	}
}

func TestWallpaperFilterChangesDuringDecode(t *testing.T) {
	cards := wallpaperTestCards(5)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	startWallpaperRequests(t, m)
	m.handleKey(wl.KeyEvent{Rune: 'z'})
	if len(m.wallpaper.matches) != 0 {
		t.Fatal("expected no matches")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	m.handleKey(wl.KeyEvent{Rune: 'c'})
	if len(state.needs) != 1 {
		t.Fatal("query edits queued extra work")
	}
	state.complete(t, cards[0].Path)
	if len(m.wallpaper.thumbs) != 0 {
		t.Fatal("old filter displaced a preview")
	}
	state.complete(t, cards[2].Path)
	if len(state.needs) != 2 || len(m.wallpaper.thumbs) != 1 || m.wallpaper.thumbs[0].path != cards[2].Path {
		t.Fatal("latest match did not load")
	}
}

func TestWallpaperOffscreenCompletionSkipsScaleCacheAndRepaint(t *testing.T) {
	for _, step := range []int{-2, 2} {
		state := newWallpaperTestMenu(t, wallpaperTestCards(7), "", false)
		m := state.menu
		m.cardWidth, m.surfaceW = 376, 376 // 400 px output
		m.scale = 3
		m.publishDrawStateLocked()
		startWallpaperRequests(t, m)
		need := m.wallpaper.inFlight
		thumb := wallpaperTestThumbnail(need)
		prepared := need.SideThumbnail(thumb)
		if prepared == nil || prepared.Bounds() != image.Rect(0, 0, 432, 243) {
			t.Fatal("missing 3x side preview")
		}
		m.handleScroll(0, 0, step)
		before := m.drawState.Load()
		if need.SideThumbnail(thumb) != nil {
			t.Fatal("scaled an invisible slot")
		}
		// Even if the worker scaled before the scroll, delivery must recheck.
		m.SetWallpaperThumbnail(need, thumb, prepared)
		if m.drawState.Load() != before || len(m.wallpaper.thumbs) != 0 || m.wallpaper.inFlight.Path != m.wallpaper.card(0).Path {
			t.Fatal("offscreen completion published or stalled the row")
		}
	}
}

func TestWallpaperCatcherRespectsConfiguredBounds(t *testing.T) {
	cards := wallpaperTestCards(5)
	cases := []struct {
		name               string
		position           theme.BarPosition
		screenW, screenH   int32
		scale              int32
		configuredW, confH int32
		outsideClicks      [][2]int32
		insideClicks       [][2]int32
		focalClick         [2]int32
	}{
		{
			name:        "bottom_reduced_height",
			position:    theme.BarBottom,
			screenW:     320,
			screenH:     240,
			scale:       1,
			configuredW: 296,
			confH:       128,
			outsideClicks: [][2]int32{
				{160, 68}, // 16 px above visible picker; old bounds mapped into focal preview
				{160, 83}, // 1 px above configured top
				{11, 156}, // 1 px left of popupX
			},
			focalClick: [2]int32{160, 156},
		},
		{
			name:        "top_reduced_height",
			position:    theme.BarTop,
			screenW:     320,
			screenH:     240,
			scale:       1,
			configuredW: 296,
			confH:       128,
			outsideClicks: [][2]int32{
				{160, 170}, // below configured bottom, inside requested [28, 232)
				{160, 156}, // exact exclusive bottom edge
			},
			focalClick: [2]int32{160, 100},
		},
		{
			name:        "bottom_reduced_width",
			position:    theme.BarBottom,
			screenW:     320,
			screenH:     480,
			scale:       1,
			configuredW: 240,
			confH:       243,
			outsideClicks: [][2]int32{
				{260, 330}, // right of configured [12, 252), inside requested [12, 308)
				{252, 330}, // exact exclusive right edge
			},
			focalClick: [2]int32{132, 329},
		},
		{
			name:        "top_reduced_width_and_height_2x",
			position:    theme.BarTop,
			screenW:     320,
			screenH:     480,
			scale:       2,
			configuredW: 240,
			confH:       150,
			outsideClicks: [][2]int32{
				{260, 112}, // right of configured width
				{132, 190}, // below configured height
			},
			focalClick: [2]int32{132, 112},
		},
		{
			name:        "top_odd_width_expansion_1x",
			position:    theme.BarTop,
			screenW:     320,
			screenH:     480,
			scale:       1,
			configuredW: 297, // cardWidth=296 -> physical plate [0, 296)
			confH:       243,
			outsideClicks: [][2]int32{
				{308, 40}, // localX=296 is right of 1x plate [0, 296)
				{309, 40}, // outside configured surface
			},
			insideClicks: [][2]int32{
				{12, 40},  // localX=0 is inside 1x plate [0, 296)
				{307, 40}, // localX=295 is inside 1x plate [0, 296)
			},
			focalClick: [2]int32{160, 140},
		},
		{
			name:        "top_odd_width_expansion_2x",
			position:    theme.BarTop,
			screenW:     320,
			screenH:     480,
			scale:       2,
			configuredW: 297, // cardWidth=296 -> physical plate [1, 593)
			confH:       243,
			outsideClicks: [][2]int32{
				{12, 40},  // localX=0 -> px=0 < plate.x(1)
				{309, 40}, // localX=297 -> outside surface
			},
			insideClicks: [][2]int32{
				{13, 40},  // localX=1 -> px=2 in [1, 593)
				{308, 40}, // localX=296 -> px=592 in [1, 593)
			},
			focalClick: [2]int32{160, 140},
		},
		{
			name:        "bottom_odd_width_and_height_expansion_3x",
			position:    theme.BarBottom,
			screenW:     320,
			screenH:     480,
			scale:       3,
			configuredW: 297, // cardWidth=296 -> physical plate x in [1, 889)
			confH:       280, // cardHeight=243 -> BarBottom surfaceTop=172, card top at 209 (localY=37)
			outsideClicks: [][2]int32{
				{160, 180}, // inside taller surface [172, 452), above card [209, 452)
				{160, 208}, // 1 px above card top inside taller surface
				{12, 221},  // localX=0 -> px=0 < plate.x(1)
				{309, 221}, // localX=297 -> outside surface
			},
			insideClicks: [][2]int32{
				{13, 221},  // localX=1 -> px=3 in [1, 889), top search strip
				{308, 221}, // localX=296 -> px=888 in [1, 889), top search strip
			},
			focalClick: [2]int32{160, 329},
		},
		{
			name:        "top_height_expansion_3x",
			position:    theme.BarTop,
			screenW:     320,
			screenH:     480,
			scale:       3,
			configuredW: 296,
			confH:       280, // cardHeight=243 -> card covers [28, 271), surface covers [28, 308)
			outsideClicks: [][2]int32{
				{160, 271}, // exact exclusive bottom of card inside taller surface
				{160, 295}, // inside extra surface height below card
			},
			insideClicks: [][2]int32{
				{160, 40}, // inside top search strip
			},
			focalClick: [2]int32{160, 140},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := newWallpaperTestMenu(t, cards, "", false)
			m := state.menu
			m.anchor = AnchorCenter
			m.placement.Position = tc.position
			m.scale = tc.scale
			m.cardWidth = wallpaperCardWidthFor(tc.screenW)
			m.popupX = m.settledLeft(tc.screenW)
			if m.popupX != theme.WallpaperScreenMargin {
				t.Fatalf("popupX = %d, want %d", m.popupX, theme.WallpaperScreenMargin)
			}
			m.maxHeight = cardHeightLimit(theme.MenuMaxCardHeight, tc.screenH*tc.scale, tc.scale, m.placement)
			m.height = m.clampedCardHeightLocked(Header{}, nil)
			m.surfaceW, m.surfaceH = m.cardWidth, m.height
			m.publishDrawStateLocked()

			m.wallpaperConfigured(tc.configuredW, tc.confH)

			for _, pt := range tc.outsideClicks {
				if m.catcherPressOn(pt[0], pt[1], tc.screenH*tc.scale, wl.BtnLeft) {
					t.Fatalf("outside click %v was consumed instead of dismissing", pt)
				}
				if state.applied != "" {
					t.Fatalf("outside click %v applied wallpaper %q", pt, state.applied)
				}
			}

			for _, pt := range tc.insideClicks {
				if !m.catcherPressOn(pt[0], pt[1], tc.screenH*tc.scale, wl.BtnLeft) {
					t.Fatalf("inside plate click %v dismissed instead of being consumed", pt)
				}
				if state.applied != "" || m.wallpaper.index != 0 {
					t.Fatalf("inside non-slot click %v changed state: applied=%q index=%d", pt, state.applied, m.wallpaper.index)
				}
			}

			if !m.catcherPressOn(tc.focalClick[0], tc.focalClick[1], tc.screenH*tc.scale, wl.BtnLeft) {
				t.Fatalf("focal click %v was rejected", tc.focalClick)
			}
			if state.applied != cards[0].Path {
				t.Fatalf("focal click applied %q, want %q", state.applied, cards[0].Path)
			}
		})
	}
}

func TestWallpaperClearHoverAndInteractionDropPointer(t *testing.T) {
	for _, name := range []string{"ClearHover", "ClearInteraction"} {
		t.Run(name, func(t *testing.T) {
			m := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false).menu
			m.handleHover(700, 120, true)
			if m.hover != 3 || !m.wallpaper.inside {
				t.Fatalf("initial hover = %d inside=%v, want 3/true", m.hover, m.wallpaper.inside)
			}
			if name == "ClearHover" {
				m.ClearHover()
			} else {
				m.ClearInteraction()
			}
			if m.hover != -1 || m.wallpaper.inside {
				t.Fatalf("after %s: hover = %d inside=%v, want -1/false", name, m.hover, m.wallpaper.inside)
			}
			m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
			if m.hover != -1 {
				t.Fatalf("hover restored to %d after step", m.hover)
			}
		})
	}
}
