package menu

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/carousel"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func wallpaperTestCards(count int) []WallpaperCard {
	cards := make([]WallpaperCard, count)
	for i := range cards {
		cards[i] = WallpaperCard{
			Path:    fmt.Sprintf("/wallpapers/%c.jpg", 'a'+i),
			Name:    fmt.Sprintf("%c.jpg", 'a'+i),
			Size:    int64(100 + i),
			ModTime: int64(1000 + i),
		}
	}
	return cards
}

type wallpaperTestState struct {
	menu      *Menu
	now       time.Time
	applied   string
	applyHits int
	needs     []WallpaperNeed
}

func newWallpaperTestMenu(t *testing.T, cards []WallpaperCard, emptyText string, scanning bool) *wallpaperTestState {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, theme.WallpaperMenuWidth, 100)
	state := &wallpaperTestState{menu: m, now: time.Unix(1000, 0)}
	m.clock = func() time.Time { return state.now }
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

type wallpaperTestSlotLayout struct {
	preview      carousel.Rect
	caption      carousel.Rect
	hit          rect
	visible      bool
	fullyVisible bool
}

func wallpaperTestSlot(layout wallpaperLayout, slot int) wallpaperTestSlotLayout {
	card := carousel.CardAt(layout.metrics, layout.centerX, layout.centerY, float64(slot))
	p := card.Rect
	clipLeft := float64(layout.clip.x)
	clipRight := float64(layout.clip.x + layout.clip.w)
	minVisible := float64(theme.WallpaperSideMinVisible * layout.scale)
	left := math.Max(p.X, clipLeft)
	right := math.Min(p.X+p.W, clipRight)
	visibleW := right - left
	visible := visibleW > 0 && (slot == 0 || visibleW >= minVisible)
	if layout.focalOnly && slot != 0 {
		visible = false
	}
	full := visible && p.X >= clipLeft-1e-9 && p.X+p.W <= clipRight+1e-9 &&
		p.Y >= 0 && p.Y+p.H <= float64(layout.height)
	capH := theme.WallpaperSideCaptionHeight
	if slot == 0 {
		capH = theme.WallpaperFocalCaptionHeight
	}
	caption := carousel.Rect{
		X: p.X, Y: p.Y + p.H + float64(theme.WallpaperCaptionGap)*float64(layout.scale),
		W: p.W, H: float64(capH) * float64(layout.scale),
	}
	hit := rect{}
	if visible {
		hitTop, hitBottom := p.Y, p.Y+p.H
		if full {
			hitBottom = caption.Y + caption.H
		}
		pixel := carousel.RoundPhysical(0, 0, carousel.Rect{X: left, Y: hitTop, W: right - left, H: hitBottom - hitTop}, 1)
		hit = rect{pixel.X, pixel.Y, pixel.W, pixel.H}
	}
	return wallpaperTestSlotLayout{
		preview: p, caption: caption, hit: hit,
		visible: visible, fullyVisible: full,
	}
}

func wallpaperPreviewPoint(m *Menu, slot int32) (x, y int32) {
	card := m.cardRectLocked()
	layout := wallpaperLayoutFor(m.cardWidth, m.height, m.scale)
	p := wallpaperTestSlot(layout, int(slot)).preview
	return card.x + int32(math.Round((p.X+p.W/2)/float64(m.scale))), card.y + int32(math.Round((p.Y+p.H/2)/float64(m.scale)))
}

func TestWallpaperDesktopGeometryIs920x199(t *testing.T) {
	layout := wallpaperLayoutFor(theme.WallpaperMenuWidth, 560, 1)
	if theme.WallpaperMenuWidth != 920 || layout.width != 920 || layout.height != 199 ||
		layout.search != (rect{16, 8, 888, 32}) || layout.clear != (rect{876, 10, 28, 28}) ||
		layout.clip != (rect{1, 0, 918, 199}) || !layout.showIcon || layout.focalOnly || layout.tooSmall {
		t.Fatalf("layout header = %dx%d search %+v clear %+v clip %+v", layout.width, layout.height, layout.search, layout.clear, layout.clip)
	}
	if theme.WallpaperPreviewWidth*10 != theme.WallpaperSidePreviewWidth*13 {
		t.Fatalf("focal %d vs side %d is not 1.30x", theme.WallpaperPreviewWidth, theme.WallpaperSidePreviewWidth)
	}
	want := []struct {
		slot int
		x, y float64
		w, h float64
		r    float64
	}{
		{-2, -44, 61.5, 160, 90, 8},
		{-1, 156, 61.5, 160, 90, 8},
		{0, 356, 48, 208, 117, 10},
		{1, 604, 61.5, 160, 90, 8},
		{2, 804, 61.5, 160, 90, 8},
	}
	for _, test := range want {
		got := wallpaperTestSlot(layout, test.slot).preview
		if got.X != test.x || got.Y != test.y || got.W != test.w || got.H != test.h {
			t.Fatalf("slot %d rect = %+v, want %.1f,%.1f %.1fx%.1f", test.slot, got, test.x, test.y, test.w, test.h)
		}
		radius := carousel.CardAt(layout.metrics, layout.centerX, layout.centerY, float64(test.slot)).Radius
		if radius != test.r {
			t.Fatalf("slot %d radius = %v, want %v", test.slot, radius, test.r)
		}
	}
	card := carousel.CardAt(layout.metrics, layout.centerX, layout.centerY, 0)
	if card.Radius != 10 || card.Rect != (carousel.Rect{X: 356, Y: 48, W: 208, H: 117}) {
		t.Fatalf("focal card = %+v", card)
	}
	side := carousel.CardAt(layout.metrics, layout.centerX, layout.centerY, 1)
	if side.Radius != 8 || side.Rect != (carousel.Rect{X: 604, Y: 61.5, W: 160, H: 90}) {
		t.Fatalf("side card = %+v", side)
	}
	focalSlot := wallpaperTestSlot(layout, 0)
	if focalSlot.caption.Y != 171 || focalSlot.caption.H != 18 {
		t.Fatalf("focal caption = %+v, want y171 h18", focalSlot.caption)
	}
	sideSlot := wallpaperTestSlot(layout, 1)
	if sideSlot.caption.Y != 157.5 || sideSlot.caption.H != 16 || !sideSlot.fullyVisible {
		t.Fatalf("side caption = %+v fully=%v, want y157.5 h16 fully", sideSlot.caption, sideSlot.fullyVisible)
	}
	// Outer peeks expose exactly 115 px inside the 1 px carousel inset and
	// have no clipped caption fragment.
	outerLeft := wallpaperTestSlot(layout, -2)
	if outerLeft.visible != true || outerLeft.fullyVisible != false || outerLeft.hit.w != 115 || outerLeft.hit.x != 1 {
		t.Fatalf("outer left slot = %+v", outerLeft)
	}
	if outerLeft.caption.Y <= outerLeft.preview.Y+outerLeft.preview.H {
		t.Fatalf("outer left caption did not follow the preview: %+v", outerLeft.caption)
	}
	outerRight := wallpaperTestSlot(layout, 2)
	if outerRight.visible != true || outerRight.fullyVisible != false || outerRight.hit.w != 115 || outerRight.hit.x != 804 {
		t.Fatalf("outer right slot = %+v", outerRight)
	}
	// 1 + 115 + 40 + 160 + 40 + 208 + 40 + 160 + 40 + 115 + 1 = 920.
	leftSide := wallpaperTestSlot(layout, -1)
	rightSide := wallpaperTestSlot(layout, 1)
	for _, gap := range []struct {
		name        string
		left, right float64
	}{
		{"left peek to left side", float64(layout.clip.x + outerLeft.hit.w), leftSide.preview.X},
		{"left side to focal", leftSide.preview.X + leftSide.preview.W, focalSlot.preview.X},
		{"focal to right side", focalSlot.preview.X + focalSlot.preview.W, rightSide.preview.X},
		{"right side to right peek", rightSide.preview.X + rightSide.preview.W, outerRight.preview.X},
	} {
		if diff := gap.right - gap.left; diff != float64(theme.WallpaperPreviewGap) {
			t.Fatalf("%s gap = %v, want %d", gap.name, diff, theme.WallpaperPreviewGap)
		}
	}
	if theme.WallpaperBottomInset != 10 || 171+18+10 != 199 {
		t.Fatal("bottom inset budget mismatch")
	}
	if 1+115+40+160+40+208+40+160+40+115+1 != 920 {
		t.Fatal("carousel symmetry budget mismatch")
	}
}

func TestWallpaperNarrowFocalOnlyFallback(t *testing.T) {
	for _, tc := range []struct {
		width         int32
		wantFocalOnly bool
	}{
		{353, true},  // clipW 351 < 352
		{354, false}, // clipW 352 keeps the multi-card strip
		{296, true},
	} {
		layout := wallpaperLayoutFor(tc.width, theme.WallpaperMenuHeight, 1)
		if layout.tooSmall || layout.k != 13 {
			t.Fatalf("width %d layout = k%d tooSmall=%v, want k13", tc.width, layout.k, layout.tooSmall)
		}
		if layout.focalOnly != tc.wantFocalOnly {
			t.Fatalf("width %d focalOnly = %v, want %v", tc.width, layout.focalOnly, tc.wantFocalOnly)
		}
		sw, sh := layout.sideTarget()
		if tc.wantFocalOnly && (sw != 0 || sh != 0) {
			t.Fatalf("width %d focalOnly side target = %dx%d, want 0x0", tc.width, sw, sh)
		}
		if !tc.wantFocalOnly && (sw != 160 || sh != 90) {
			t.Fatalf("width %d side target = %dx%d, want 160x90", tc.width, sw, sh)
		}
	}
}

func TestWallpaperResponsiveLadderAndFallbacks(t *testing.T) {
	for _, tc := range []struct {
		screenW, screenH int32
		wantW, wantH     int32
		k                int
		focalOnly        bool
		tooSmall         bool
	}{
		{1920, 1080, 920, 199, 13, false, false},
		{400, 1080, 376, 199, 13, false, false},
		{320, 1080, 296, 199, 13, true, false},
		{250, 1080, 226, 199, 13, true, false},
		{150, 1080, 126, 145, 7, true, false},
		{120, 1080, 96, 127, 5, true, true},
	} {
		layout := wallpaperLayoutFor(tc.screenW-24, tc.screenH, 1)
		if layout.width != tc.wantW || layout.height != tc.wantH || layout.k != tc.k ||
			layout.focalOnly != tc.focalOnly || layout.tooSmall != tc.tooSmall {
			t.Fatalf("screen %d: layout=%dx%d k=%d focalOnly=%v tooSmall=%v, want %dx%d k=%d %v/%v",
				tc.screenW, layout.width, layout.height, layout.k, layout.focalOnly, layout.tooSmall,
				tc.wantW, tc.wantH, tc.k, tc.focalOnly, tc.tooSmall)
		}
		if !layout.tooSmall {
			if layout.focalW != int32(16*tc.k) || layout.focalH != int32(9*tc.k) {
				t.Fatalf("screen %d focal = %dx%d, want k=%d", tc.screenW, layout.focalW, layout.focalH, tc.k)
			}
			if layout.clip.w != (layout.width - 2*theme.WallpaperCarouselInset) {
				t.Fatalf("screen %d clipW = %d, want W-2*inset", tc.screenW, layout.clip.w)
			}
		}
	}
	layout := wallpaperLayoutFor(700, 1080, 1)
	if layout.width != 700 || layout.search.w != 700-2*theme.WallpaperSearchPadX || layout.search.x != theme.WallpaperSearchPadX {
		t.Fatalf("narrow width layout = %+v", layout)
	}
	narrowSearch := wallpaperLayoutFor(140, 1080, 1)
	if narrowSearch.tooSmall || narrowSearch.search.w != 140-2*theme.WallpaperSearchPadX {
		t.Fatalf("narrow search = %dx%d", narrowSearch.width, narrowSearch.search.w)
	}
	if layout.showIcon != true {
		t.Fatal("desktop search row dropped its magnifier badge")
	}
	if narrowSearch.showIcon {
		t.Fatal("narrow search row kept decorative magnifier instead of query width")
	}
	// Short outputs cap k by height.
	short := wallpaperLayoutFor(theme.WallpaperMenuWidth, 181, 1)
	if short.k != 11 || short.height != 82+99 || short.focalH != 99 {
		t.Fatalf("short height layout = %+v", short)
	}
	if !wallpaperLayoutFor(920, 100, 1).tooSmall {
		t.Fatal("short height did not reach bounded-message fallback")
	}
	// 920 width is centred on wide outputs and clamped to the 12 px margin.
	if got := wallpaperCardWidthFor(1920); got != 920 {
		t.Fatalf("wide card width = %d, want 920", got)
	}
	if got := wallpaperCardWidthFor(800); got != 776 {
		t.Fatalf("800 card width = %d, want 776", got)
	}
	if got := wallpaperCardWidthFor(500); got != 476 {
		t.Fatalf("500 card width = %d, want 476", got)
	}
	if got := wallpaperCardWidthFor(0); got != 920 {
		t.Fatalf("unknown output card width = %d, want 920", got)
	}
}

func TestWallpaperRadiusTokensRespectExplicitOverride(t *testing.T) {
	prev, had := theme.BorderRadiusOverride()
	t.Cleanup(func() {
		if had {
			theme.SetBorderRadius(prev)
		} else {
			theme.SetBorderRadius(-1)
		}
	})
	theme.SetBorderRadius(-1)
	if theme.WallpaperFocalRadiusValue() != 10 || theme.WallpaperSideRadiusValue() != 8 {
		t.Fatal("default wallpaper radii changed")
	}
	theme.SetBorderRadius(0)
	if theme.WallpaperFocalRadiusValue() != 0 || theme.WallpaperSideRadiusValue() != 0 {
		t.Fatal("explicit border_radius=0 was not respected")
	}
	theme.SetBorderRadius(8)
	if theme.WallpaperFocalRadiusValue() != 8 || theme.WallpaperSideRadiusValue() != 8 {
		t.Fatal("explicit radius did not cap the focal token")
	}
	theme.SetBorderRadius(6)
	if theme.WallpaperFocalRadiusValue() != 6 || theme.WallpaperSideRadiusValue() != 6 {
		t.Fatal("explicit radius did not cap both tokens")
	}
}

func TestWallpaperCardIsCentredAndKeepsBarSideAttachment(t *testing.T) {
	opaqueSurface(t)
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.anchor = AnchorCenter
	for _, screenWidth := range []int32{1920, 800, 400, 320} {
		m.cardWidth = wallpaperCardWidthFor(screenWidth)
		if got := m.settledLeft(screenWidth); got != (screenWidth-m.cardWidth)/2 {
			t.Fatalf("screen %d left = %d, want %d", screenWidth, got, (screenWidth-m.cardWidth)/2)
		}
	}
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := slideTestMenu(t, position, theme.WallpaperMenuWidth, 100)
		m.anchor = AnchorCenter
		m.cardWidth = theme.WallpaperMenuWidth
		m.wallpaper = newWallpaperState(wallpaperTestCards(5), "", false, func(int) int { return 0 }, nil, nil)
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
	}
}

func TestWallpaperMotionRetargetsSmoothlyAndSettlesSingleLeg(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(10), "", false)
	m := state.menu
	base := state.now
	m.wallpaperStepLocked(1)
	if m.wallpaper.index != 1 || math.Abs(math.Float64frombits(m.wallpaperOffset.Load())-1) > 1e-9 {
		t.Fatalf("step 1 = index %d offset %v", m.wallpaper.index, math.Float64frombits(m.wallpaperOffset.Load()))
	}
	state.now = base.Add(45 * time.Millisecond)
	m.frameStep()
	liveOff := math.Float64frombits(m.wallpaperOffset.Load())
	if liveOff <= 0 || liveOff >= 1 {
		t.Fatalf("mid-flight offset = %v, want fractional between 0 and 1", liveOff)
	}
	// A second step mid-flight retargets from the live offset and clamps the
	// single leg to ActiveLimit.
	m.wallpaperStepLocked(1)
	if m.wallpaper.index != 2 {
		t.Fatalf("rapid second step index = %d, want 2", m.wallpaper.index)
	}
	if offset := math.Float64frombits(m.wallpaperOffset.Load()); math.Abs(offset-carousel.ActiveLimit) > 1e-9 {
		t.Fatalf("retargeted offset = %v, want %v", offset, carousel.ActiveLimit)
	}
	// Two more steps stay clamped to the single leg with no trailing queue.
	m.wallpaperStepLocked(1)
	m.wallpaperStepLocked(1)
	if m.wallpaper.index != 4 {
		t.Fatalf("target index = %d, want 4", m.wallpaper.index)
	}
	m.animMu.Lock()
	if m.wallpaperMotion.From != carousel.ActiveLimit || !m.wallpaperMotion.Active {
		t.Fatalf("motion = %+v, want clamped active leg", m.wallpaperMotion)
	}
	m.animMu.Unlock()
	// One snap duration after the last input settles at zero with no further leg.
	stop := state.now
	state.now = stop.Add(theme.WallpaperSnapDuration)
	m.frameStep()
	if m.wallpaper.index != 4 {
		t.Fatalf("final target index = %d, want 4", m.wallpaper.index)
	}
	m.animMu.Lock()
	motion := m.wallpaperMotion
	m.animMu.Unlock()
	if motion.Active || motion.From != 0 || !motion.Started.IsZero() || math.Float64frombits(m.wallpaperOffset.Load()) != 0 {
		t.Fatalf("motion did not settle: %+v offset %v", motion, math.Float64frombits(m.wallpaperOffset.Load()))
	}
	// Additional frames after settlement never move the carousel again.
	for range 10 {
		state.now = state.now.Add(theme.WallpaperSnapDuration)
		m.frameStep()
		if m.wallpaper.index != 4 || m.wallpaperOffsetFloat() != 0 {
			t.Fatalf("trailing frame changed index=%d offset=%v", m.wallpaper.index, m.wallpaperOffsetFloat())
		}
	}
}

func TestWallpaperFastTouchpadBurstSettlesInOneLeg(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(30), "", false)
	m := state.menu
	base := state.now
	for range 15 {
		m.handleAxisScroll(0, 0, wl.ScrollEvent{Notches: 1})
	}
	if m.wallpaper.index != 15 {
		t.Fatalf("burst index = %d, want 15", m.wallpaper.index)
	}
	m.animMu.Lock()
	motion := m.wallpaperMotion
	m.animMu.Unlock()
	if !motion.Active || motion.From != carousel.ActiveLimit || !motion.Started.Equal(base) {
		t.Fatalf("burst motion = %+v, want active at +%v started at burst", motion, carousel.ActiveLimit)
	}
	// Halfway through one snap duration the live offset is still fractional.
	state.now = base.Add(theme.WallpaperSnapDuration / 2)
	m.frameStep()
	if mid := m.wallpaperOffsetFloat(); mid <= 0 || mid >= carousel.ActiveLimit {
		t.Fatalf("mid-burst offset = %v, want (0,%v)", mid, carousel.ActiveLimit)
	}
	// Exactly one snap duration after input stops, the carousel is settled.
	state.now = base.Add(theme.WallpaperSnapDuration)
	m.frameStep()
	if offset := m.wallpaperOffsetFloat(); offset != 0 {
		t.Fatalf("settled offset = %v, want 0", offset)
	}
	m.animMu.Lock()
	motion = m.wallpaperMotion
	m.animMu.Unlock()
	if motion.Active || motion.From != 0 || !motion.Started.IsZero() {
		t.Fatalf("burst motion did not settle: %+v", motion)
	}
	// No later frame advances the selection or restarts motion.
	settledIndex := m.wallpaper.index
	for range 10 {
		state.now = state.now.Add(theme.WallpaperSnapDuration)
		m.frameStep()
		if m.wallpaper.index != settledIndex {
			t.Fatalf("selection changed after scrolling stopped: %d -> %d", settledIndex, m.wallpaper.index)
		}
		if m.wallpaperOffsetFloat() != 0 || m.wallpaperMovingLocked() {
			t.Fatalf("carousel kept moving after settling: offset=%v", m.wallpaperOffsetFloat())
		}
	}
}

func TestWallpaperReversalRetargetsAndPageJumpResets(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(12), "", false)
	m := state.menu
	m.wallpaperStepLocked(4) // target 4, clamped active leg
	m.animMu.Lock()
	before := m.wallpaperMotion
	m.animMu.Unlock()
	if before.From != carousel.ActiveLimit || !before.Active {
		t.Fatalf("initial motion = %+v, want clamped active leg", before)
	}
	state.now = state.now.Add(45 * time.Millisecond)
	m.frameStep()
	live := m.wallpaperOffsetFloat()
	if live <= 0 || live >= carousel.ActiveLimit {
		t.Fatalf("mid-flight offset = %v", live)
	}
	m.wallpaperStepLocked(-1)
	m.animMu.Lock()
	after := m.wallpaperMotion
	m.animMu.Unlock()
	if m.wallpaper.index != 3 {
		t.Fatalf("target after reverse = %d, want 3", m.wallpaper.index)
	}
	if !almostEqualFloat(after.From, live-1) || !after.Active {
		t.Fatalf("reversal motion = %+v, want From %.6f active", after, live-1)
	}
	// Page changes reset immediately with no slide animation.
	m.wallpaperJumpLocked(3)
	if m.wallpaper.index != 6 {
		t.Fatalf("page jump target = %d, want 6", m.wallpaper.index)
	}
	m.animMu.Lock()
	if m.wallpaperMotion.Active || m.wallpaperMotion.From != 0 {
		t.Fatalf("page jump motion = %+v, want reset", m.wallpaperMotion)
	}
	m.animMu.Unlock()
}

func almostEqualFloat(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestWallpaperFocalOnlyDisablesSlideAnimation(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(8), "", false)
	m := state.menu
	m.cardWidth, m.surfaceW = 296, 296
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	if layout := m.wallpaperLayoutLocked(); !layout.focalOnly || layout.k != 13 {
		t.Fatalf("296 px layout = %+v, want focal-only k13", layout)
	}
	m.wallpaperStepLocked(1)
	if m.wallpaper.index != 1 {
		t.Fatalf("focal-only step index = %d", m.wallpaper.index)
	}
	m.animMu.Lock()
	if m.wallpaperMotion.Active {
		t.Fatalf("focal-only slide animation = %+v, want immediate", m.wallpaperMotion)
	}
	m.animMu.Unlock()
}

func TestWallpaperTooSmallCardDrawsBoundedMessageAndDismisses(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.cardWidth, m.surfaceW = 94, 94
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	if !m.wallpaperLayoutLocked().tooSmall {
		t.Fatal("tiny card did not enter bounded-message fallback")
	}
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	if len(canvas.Pix) == 0 {
		t.Fatal("too-small card did not draw")
	}
	// Any press dismisses.
	if _, _, _, closeCard := m.wallpaperPressLocked(m.surfaceW/2, m.surfaceH/2, wl.BtnLeft); !closeCard {
		t.Fatal("too-small card press did not dismiss")
	}
}

func TestWallpaperSevenPathDemandAndTransitionOrder(t *testing.T) {
	cards := wallpaperTestCards(10)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	// The initial request is for the centre.
	state.needs = nil
	req := m.wallpaperRequestLocked()
	if req == nil {
		t.Fatal("no initial preview request")
	}
	req()
	if len(state.needs) != 1 || state.needs[0].Path != cards[0].Path {
		t.Fatalf("initial request = %+v", state.needs)
	}
	// Complete each, then the next request must follow the settled priority
	// order 0, -1, +1, -2, +2, -3, +3.
	wantOrder := []int{0, 9, 1, 8, 2, 7, 3}
	for _, index := range wantOrder {
		if len(state.needs) == 0 {
			t.Fatal("missing request")
		}
		need := state.needs[len(state.needs)-1]
		if need.Path != cards[index].Path {
			t.Fatalf("request %q, want %q", need.Path, cards[index].Path)
		}
		if need.Size != cards[index].Size || need.ModTime != cards[index].ModTime {
			t.Fatalf("need metadata = %d/%d, want %d/%d", need.Size, need.ModTime, cards[index].Size, cards[index].ModTime)
		}
		if need.Width != 208 || need.Height != 117 || need.SideWidth != 160 || need.SideHeight != 90 {
			t.Fatalf("need geometry = %dx%d side %dx%d", need.Width, need.Height, need.SideWidth, need.SideHeight)
		}
		thumb := wallpaperTestThumbnail(need)
		m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
	}
	if len(state.needs) != len(wantOrder) || m.wallpaperRequestLocked() != nil || m.wallpaper.inFlight.Path != "" {
		t.Fatal("settled demand did not stop after seven paths")
	}
	// A two-step jump moves the committed base by two while the single visual
	// leg clamps to one slot; the demand window stays at the seven settled
	// paths and needs the newly exposed card[4].
	update := m.wallpaperStepLocked(2)
	if update == nil {
		t.Fatal("two-step transition produced no update")
	}
	update()
	need := state.needs[len(state.needs)-1]
	if need.Path != cards[4].Path {
		t.Fatalf("transition request = %q, want %q", need.Path, cards[4].Path)
	}
	motion := m.wallpaperMotionCopyLocked()
	demand, count := carousel.PreviewSlots(motion, state.now)
	if count != carousel.WindowSize {
		t.Fatalf("single-leg demand = %v count %d, want %d settled paths", demand, count, carousel.WindowSize)
	}
	thumb := wallpaperTestThumbnail(need)
	m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
}

func TestWallpaperNeedRejectsStaleGeometrySourceAndInFlight(t *testing.T) {
	cards := wallpaperTestCards(9)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	req := m.wallpaperRequestLocked()
	if req == nil {
		t.Fatal("no initial request")
	}
	req()
	need := m.wallpaper.inFlight
	thumb := wallpaperTestThumbnail(need)
	// Wrong source metadata is rejected.
	staleSource := need
	staleSource.ModTime++
	if got := staleSource.SideThumbnail(thumb); got != nil {
		t.Fatal("stale source metadata scaled a side thumbnail")
	}
	m.SetWallpaperThumbnail(staleSource, thumb, thumb)
	if len(m.wallpaper.thumbs) != 0 || m.wallpaper.inFlight != need {
		t.Fatal("stale source completion displaced the in-flight request")
	}
	// Wrong target geometry is rejected.
	staleGeometry := need
	staleGeometry.Width = 256
	if staleGeometry.SideThumbnail(thumb) != nil {
		t.Fatal("stale geometry scaled a side thumbnail")
	}
	m.SetWallpaperThumbnail(staleGeometry, thumb, thumb)
	if len(m.wallpaper.thumbs) != 0 {
		t.Fatal("stale geometry completion was cached")
	}
	// The current completion is accepted with both sizes.
	side := need.SideThumbnail(thumb)
	if side == nil || side.Bounds().Dx() != 160 || side.Bounds().Dy() != 90 {
		t.Fatalf("side thumbnail = %v", side)
	}
	m.SetWallpaperThumbnail(need, thumb, side)
	if len(m.wallpaper.thumbs) != 1 || m.wallpaper.inFlight.Path == "" {
		t.Fatal("current completion was not cached or next request was not scheduled")
	}
	// Changing configured geometry to a different focal-only scale clears
	// stale thumbs and changes later request geometry.
	m.wallpaperConfigured(296, theme.WallpaperMenuHeight)
	if len(m.wallpaper.thumbs) != 0 {
		t.Fatal("configured geometry change kept old geometry thumbnails")
	}
	layout := m.wallpaperLayoutLocked()
	if !layout.focalOnly || layout.focalW != 208 {
		t.Fatalf("configured narrow layout = %+v", layout)
	}
}

func TestWallpaperThumbnailCacheBoundedToEightPairs(t *testing.T) {
	cards := wallpaperTestCards(30)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	for i := 0; i < 20; i++ {
		m.wallpaperStepLocked(1)
		for {
			req := m.wallpaperRequestLocked()
			if req == nil {
				break
			}
			req()
			need := m.wallpaper.inFlight
			thumb := wallpaperTestThumbnail(need)
			m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
			// one completion per step is enough to keep the LRU moving
			break
		}
	}
	if len(m.wallpaper.thumbs) > theme.WallpaperThumbLimit/2 {
		t.Fatalf("thumbnail cache = %d pairs, cap %d", len(m.wallpaper.thumbs), theme.WallpaperThumbLimit/2)
	}
	if theme.WallpaperThumbLimit != 16 {
		t.Fatalf("thumbnail limit = %d, want 16 (8 pairs)", theme.WallpaperThumbLimit)
	}
}

func TestWallpaperDrawSnapshotHasNineFixedSlotsAndAppliedBadge(t *testing.T) {
	cards := wallpaperTestCards(12)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	// Applied path is loaded independently from browse selection.
	m.wallpaper.appliedPath = cards[2].Path
	m.wallpaper.index = 0
	m.publishDrawStateLocked()
	draw := m.drawState.Load().wallpaper
	if draw == nil {
		t.Fatal("missing draw snapshot")
	}
	if len(draw.slots) != 9 {
		t.Fatalf("draw snapshot slots = %d, want 9", len(draw.slots))
	}
	// Slot +2 is cards[2] and must carry the applied flag even though the
	// selection is cards[0].
	if !draw.slots[wallpaperSlotRange+2].present || draw.slots[wallpaperSlotRange+2].path != cards[2].Path || !draw.slots[wallpaperSlotRange+2].applied {
		t.Fatalf("applied slot = %+v", draw.slots[wallpaperSlotRange+2])
	}
	if draw.slots[wallpaperSlotRange].path != cards[0].Path || draw.slots[wallpaperSlotRange].applied {
		t.Fatalf("selected slot = %+v", draw.slots[wallpaperSlotRange])
	}
	// SetWallpaperApplied updates independently.
	m.SetWallpaperApplied(cards[1].Path)
	draw = m.drawState.Load().wallpaper
	if !draw.slots[wallpaperSlotRange+1].applied || draw.slots[wallpaperSlotRange+2].applied {
		t.Fatal("SetWallpaperApplied did not move the badge")
	}
	// The badge paints visibly on the applied card.
	m.wallpaper.index = 0
	m.publishDrawStateLocked()
	with := drawSlideTest(m, m.surfaceW, m.surfaceH)
	m.wallpaper.appliedPath = ""
	m.publishDrawStateLocked()
	without := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	layout := wallpaperLayoutFor(m.cardWidth, m.height, 1)
	p := wallpaperTestSlot(layout, 1).preview
	bx := card.x + int32(p.X+p.W-float64(theme.WallpaperAppliedBadgeInset+theme.WallpaperAppliedBadgeSize/2))
	by := card.y + int32(p.Y+float64(theme.WallpaperAppliedBadgeInset+theme.WallpaperAppliedBadgeSize/2))
	if redAt(with, bx, by) == redAt(without, bx, by) {
		t.Fatal("applied badge did not render at the expected top-right inset")
	}
}

func TestWallpaperRandomStartAndAppliedPathAreIndependent(t *testing.T) {
	cards := wallpaperTestCards(8)
	applied := cards[5].Path
	state := newWallpaperState(cards, "", false, func(count int) int {
		if count != len(cards) {
			t.Fatalf("random count = %d", count)
		}
		return 3
	}, nil, nil)
	state.appliedPath = applied
	if state.index != 3 || state.appliedPath != applied {
		t.Fatalf("selection=%d applied=%q, want 3 and %q", state.index, state.appliedPath, applied)
	}
	m := slideTestMenu(t, theme.BarBottom, theme.WallpaperMenuWidth, 100)
	m.cardWidth = theme.WallpaperMenuWidth
	m.wallpaper = state
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	draw := m.drawState.Load().wallpaper
	if !draw.slots[wallpaperSlotRange+2].applied || draw.slots[wallpaperSlotRange].path != cards[3].Path {
		t.Fatalf("draw slots = selection %q applied slot %+v", draw.slots[wallpaperSlotRange].path, draw.slots[wallpaperSlotRange+2])
	}
}

func TestWallpaperShortListDeduplicatesInDrawAndDemand(t *testing.T) {
	for count := 1; count <= 4; count++ {
		cards := wallpaperTestCards(count)
		state := newWallpaperTestMenu(t, cards, "", false)
		m := state.menu
		draw := m.drawState.Load().wallpaper
		seen := map[string]bool{}
		for _, slot := range draw.slots {
			if !slot.present {
				continue
			}
			if seen[slot.path] {
				t.Fatalf("count %d duplicated draw slot %q", count, slot.path)
			}
			seen[slot.path] = true
		}
		if len(seen) != count {
			t.Fatalf("count %d drew %d distinct cards", count, len(seen))
		}
		state.needs = nil
		req := m.wallpaperRequestLocked()
		if req == nil {
			continue
		}
		req()
		for len(state.needs) < count {
			need := state.needs[len(state.needs)-1]
			thumb := wallpaperTestThumbnail(need)
			m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
			if m.wallpaper.inFlight.Path == "" {
				break
			}
		}
		if len(state.needs) != count {
			t.Fatalf("count %d demand paths = %d (%+v)", count, len(state.needs), state.needs)
		}
		unique := map[string]bool{}
		for _, need := range state.needs {
			unique[need.Path] = true
		}
		if len(unique) != count {
			t.Fatalf("count %d duplicate demand = %+v", count, state.needs)
		}
	}
}

func TestWallpaperSearchBoxFocusClearCaretAndEscape(t *testing.T) {
	opaqueSurface(t)
	cards := wallpaperTestCards(6)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	layout := m.wallpaperLayoutLocked()
	card := m.cardRectLocked()
	clickField := func(x, y int32) {
		_, _, update, _ := m.wallpaperPressLocked((card.x+x)/m.scale, (card.y+y)/m.scale, wl.BtnLeft)
		if update != nil {
			update()
		}
	}
	// Click inside the row focuses search.
	clickField(layout.search.x+10, layout.search.y+10)
	if !m.wallpaper.searching {
		t.Fatal("clicking the search row did not focus search")
	}
	// Focus does not add a box border: the top edge stays card surface.
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	field := layout.search
	if got := redAt(canvas, card.x+field.x+field.w/2, card.y+field.y); got != theme.MenuBackground.R {
		t.Fatalf("focused borderless search top red = %#x, want card surface %#x", got, theme.MenuBackground.R)
	}
	// Typing filters and centres the query within the same search text area.
	for _, r := range "SUN" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if m.wallpaper.query != "SUN" || !m.wallpaper.searching {
		t.Fatalf("typed query = %q searching=%v", m.wallpaper.query, m.wallpaper.searching)
	}
	for range 3 {
		m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	}
	for _, r := range "no such" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	// The clear button is only hit-testable while the query is nonempty.
	_, _, update, _ := m.wallpaperPressLocked(
		(card.x+layout.clear.x+layout.clear.w/2)/m.scale,
		(card.y+layout.clear.y+layout.clear.h/2)/m.scale, wl.BtnLeft)
	if update != nil {
		update()
	}
	if m.wallpaper.query != "" || !m.wallpaper.searching {
		t.Fatalf("clear left query=%q searching=%v", m.wallpaper.query, m.wallpaper.searching)
	}
	// First Escape exits focus; with an empty query it does not close.
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !m.open || m.wallpaper.searching {
		t.Fatalf("first Escape open=%v searching=%v, want open unfocused", m.open, m.wallpaper.searching)
	}
	// With a nonempty query, first Escape clears query and exits focus.
	m.handleKey(wl.KeyEvent{Rune: 'a'})
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !m.open || m.wallpaper.query != "" || m.wallpaper.searching {
		t.Fatalf("Escape on query left open=%v query=%q searching=%v", m.open, m.wallpaper.query, m.wallpaper.searching)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.open {
		t.Fatal("second Escape did not dismiss the picker")
	}
}

func TestWallpaperSearchPlaceholderAndQueryAreCenteredWithCaret(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(4), "", false)
	m := state.menu
	layout := m.wallpaperLayoutLocked()
	areaX, areaW := layout.searchTextArea()
	// Query and placeholder share the same content area in the cache.
	m.wallpaper.searchCache.valid = false
	m.publishDrawStateLocked()
	placeText := m.wallpaper.searchCache.placeholderText
	if placeText != wallpaperSearchPlaceholder {
		t.Fatalf("placeholder = %q", placeText)
	}
	if m.wallpaper.searchCache.textX != areaX || m.wallpaper.searchCache.textWidth != areaW {
		t.Fatalf("placeholder area = %d/%d, want %d/%d", m.wallpaper.searchCache.textX, m.wallpaper.searchCache.textWidth, areaX, areaW)
	}
	m.handleKey(wl.KeyEvent{Rune: 'a'})
	if m.wallpaper.searchCache.textX != areaX || m.wallpaper.searchCache.textWidth != areaW {
		t.Fatalf("query area changed = %d/%d, want %d/%d", m.wallpaper.searchCache.textX, m.wallpaper.searchCache.textWidth, areaX, areaW)
	}
	queryWidth := m.wallpaper.searchCache.queryWidth
	if queryWidth <= 0 {
		t.Fatalf("query width = %d, want positive", queryWidth)
	}
	// Caret is a static 1x15 MenuForeground bar after the centred query.
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	queryX := card.x + areaX + max(int32(0), (areaW-queryWidth)/2)
	caretX := min(queryX+queryWidth+1, card.x+areaX+areaW)
	caretY := card.y + layout.search.y + (layout.search.h-15)/2
	if got := redAt(canvas, caretX, caretY+2); got != theme.MenuForeground.R {
		t.Fatalf("caret red = %#x, want %#x", got, theme.MenuForeground.R)
	}
	// Caret does not blink or run timers: two paints stay identical.
	second := drawSlideTest(m, m.surfaceW, m.surfaceH)
	for i := range canvas.Pix {
		if canvas.Pix[i] != second.Pix[i] {
			t.Fatal("caret/static search repaint changed pixels")
		}
	}
}

func TestWallpaperBorderlessSearchRendering(t *testing.T) {
	opaqueSurface(t)
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.WallpaperSearchIconSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	state := newWallpaperTestMenu(t, wallpaperTestCards(6), "", false)
	m := state.menu
	m.faces.Action = icon
	m.faces.EventIcon = icon
	m.wallpaper.searchCache.valid = false
	m.publishDrawStateLocked()
	layout := m.wallpaperLayoutLocked()
	card := m.cardRectLocked()
	search := layout.search
	search.x += card.x
	search.y += card.y
	clear := layout.clear
	clear.x += card.x
	clear.y += card.y
	areaX, areaW := layout.searchTextArea()
	areaX += card.x
	surfaceRed := theme.MenuBackground.R
	maxRedIn := func(c *render.Canvas, x0, y0, x1, y1 int32) byte {
		var maxRed byte
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if r := redAt(c, x, y); r > maxRed {
					maxRed = r
				}
			}
		}
		return maxRed
	}
	inkBoundsX := func(c *render.Canvas, x0, y0, x1, y1 int32) (int32, int32) {
		minX, maxX := x1, int32(-1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if redAt(c, x, y) > surfaceRed {
					if x < minX {
						minX = x
					}
					if x > maxX {
						maxX = x
					}
				}
			}
		}
		return minX, maxX
	}
	rest := drawSlideTest(m, m.surfaceW, m.surfaceH)
	// No bordered box: the search row edge pixels are plain card surface.
	for _, pt := range [][2]int32{
		{search.x + 60, search.y},
		{search.x + search.w/2, search.y},
		{search.x + search.w - 60, search.y},
		{search.x + search.w/2, search.y + search.h - 1},
		{search.x + 60, search.y + search.h/2},
		{search.x + search.w - 60, search.y + search.h/2},
	} {
		if got := redAt(rest, pt[0], pt[1]); got != surfaceRed {
			t.Fatalf("search edge %v red = %#x, want borderless card surface %#x", pt, got, surfaceRed)
		}
	}
	// A soft circular MenuBoxFill badge sits at the left of the row.
	badgeCX := search.x + theme.WallpaperSearchBadgeSize/2
	badgeCY := search.y + search.h/2
	badgeRadius := theme.WallpaperSearchBadgeSize / 2
	if got := redAt(rest, search.x+2, search.y+2); got != surfaceRed {
		t.Fatalf("badge corner red = %#x, want card surface outside the circle", got)
	}
	if got := redAt(rest, badgeCX+badgeRadius+4, badgeCY); got != surfaceRed {
		t.Fatalf("pixel outside badge circle red = %#x, want card surface", got)
	}
	if got := redAt(rest, badgeCX+9, badgeCY); got <= surfaceRed {
		t.Fatalf("badge fill red = %#x, want brighter soft fill than %#x", got, surfaceRed)
	}
	restIconMax := maxRedIn(rest, badgeCX-badgeRadius, badgeCY-badgeRadius, badgeCX+badgeRadius, badgeCY+badgeRadius)
	if restIconMax <= surfaceRed {
		t.Fatalf("rest magnifier glyph max red = %#x, want visible glyph", restIconMax)
	}
	// Placeholder is centred in the text area and the clear glyph is absent.
	placeMin, placeMax := inkBoundsX(rest, areaX, search.y, areaX+areaW, search.y+search.h)
	if placeMax < placeMin {
		t.Fatal("centered placeholder rendered no ink")
	}
	if got := (placeMin + placeMax) / 2; got < areaX+areaW/2-4 || got > areaX+areaW/2+4 {
		t.Fatalf("placeholder ink center = %d, want centered around %d", got, areaX+areaW/2)
	}
	if got := maxRedIn(rest, clear.x, clear.y, clear.x+clear.w, clear.y+clear.h); got != surfaceRed {
		t.Fatalf("empty query drew clear glyph: max red %#x", got)
	}
	// Typing filters, centres the query, shows the clear button, accents the
	// magnifier and draws a static caret without adding any box border.
	m.handleKey(wl.KeyEvent{Rune: 'a'})
	if m.wallpaper.query != "a" || !m.wallpaper.searching {
		t.Fatalf("query = %q searching=%v", m.wallpaper.query, m.wallpaper.searching)
	}
	query := drawSlideTest(m, m.surfaceW, m.surfaceH)
	if got := redAt(query, search.x+60, search.y); got != surfaceRed {
		t.Fatalf("focused search edge red = %#x, want borderless card surface %#x", got, surfaceRed)
	}
	queryWidth := m.wallpaper.searchCache.queryWidth
	textX := areaX + max(int32(0), (areaW-queryWidth)/2)
	caretX := min(textX+queryWidth+1, areaX+areaW)
	qMin, qMax := inkBoundsX(query, areaX, search.y, caretX, search.y+search.h)
	if qMax < qMin {
		t.Fatal("centered query rendered no ink")
	}
	if got := (qMin + qMax) / 2; got < areaX+areaW/2-4 || got > areaX+areaW/2+4 {
		t.Fatalf("query ink center = %d, want centered around %d", got, areaX+areaW/2)
	}
	queryTextMax := maxRedIn(query, areaX, search.y, caretX, search.y+search.h)
	if queryTextMax <= theme.MenuSecondaryForeground.R+16 {
		t.Fatalf("query text max red = %#x, want brighter than placeholder secondary %#x", queryTextMax, theme.MenuSecondaryForeground.R)
	}
	caretY := search.y + (search.h-15)/2
	if got := redAt(query, caretX, caretY+2); got != theme.MenuForeground.R {
		t.Fatalf("caret red = %#x, want %#x", got, theme.MenuForeground.R)
	}
	if got := maxRedIn(query, clear.x, clear.y, clear.x+clear.w, clear.y+clear.h); got <= surfaceRed {
		t.Fatalf("nonempty query drew no clear glyph: max red %#x", got)
	}
	queryIconMax := maxRedIn(query, badgeCX-badgeRadius, badgeCY-badgeRadius, badgeCX+badgeRadius, badgeCY+badgeRadius)
	if queryIconMax <= restIconMax || queryIconMax < theme.AccentForeground.R-16 {
		t.Fatalf("focused icon max red = %#x, want accent above rest %#x", queryIconMax, restIconMax)
	}
}

func TestWallpaperSearchSuffixUnicodeLimitAndClear(t *testing.T) {
	measure := func(r rune) int32 { return 10 }
	if got := fitTextTail(measure, "abcdef", 35); got != "…ef" {
		t.Fatalf("tail fit = %q, want …ef", got)
	}
	if got := fitTextTail(measure, "ab", 35); got != "ab" {
		t.Fatalf("short tail fit = %q", got)
	}
	if got := fitTextTail(measure, "aé中", 25); !strings.HasPrefix(got, "…") || got == "" {
		t.Fatalf("unicode suffix = %q", got)
	}
	state := newWallpaperTestMenu(t, wallpaperTestCards(4), "", false)
	m := state.menu
	for _, r := range "aé中" {
		m.handleKey(wl.KeyEvent{Rune: r})
	}
	if m.wallpaper.query != "aé中" {
		t.Fatalf("unicode query = %q", m.wallpaper.query)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyBackspace})
	if m.wallpaper.query != "aé" {
		t.Fatalf("unicode backspace = %q", m.wallpaper.query)
	}
	// 64-rune limit.
	m.wallpaper.query = ""
	m.wallpaper.index = 0
	m.wallpaper.rebuildMatches()
	for i := 0; i < 80; i++ {
		m.handleKey(wl.KeyEvent{Rune: 'x'})
	}
	if got := len([]rune(m.wallpaper.query)); got != wallpaperSearchLimit {
		t.Fatalf("query rune length = %d, want %d", got, wallpaperSearchLimit)
	}
}

func TestWallpaperClicksHoverAndMotionSuppression(t *testing.T) {
	cards := wallpaperTestCards(6)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	// Focal click applies.
	cx, cy := wallpaperPreviewPoint(m, 0)
	m.handleClick(cx, cy, wl.BtnLeft, 0)
	if state.applyHits != 1 || state.applied != cards[0].Path || !m.open {
		t.Fatalf("focal click applied %q hits=%d open=%v", state.applied, state.applyHits, m.open)
	}
	// Side click recentres, outer peek clickable over visible pixels only.
	sx, sy := wallpaperPreviewPoint(m, 1)
	_, _, update, _ := m.wallpaperPressLocked(sx, sy, wl.BtnLeft)
	if update != nil {
		update()
	}
	if m.wallpaper.index != 1 {
		t.Fatalf("side click index = %d, want 1", m.wallpaper.index)
	}
	// Finish the motion.
	state.now = state.now.Add(theme.WallpaperSnapDuration)
	m.frameStep()
	// Outer left peek is x=-88..56, clip starts at 12; click inside 12..56.
	card := m.cardRectLocked()
	layout := m.wallpaperLayoutLocked()
	outerLeft := wallpaperTestSlot(layout, -2)
	hitX := outerLeft.hit.x + outerLeft.hit.w/2
	hitY := int32(outerLeft.preview.Y + outerLeft.preview.H/2)
	_, _, update, _ = m.wallpaperPressLocked((card.x+hitX)/m.scale, (card.y+hitY)/m.scale, wl.BtnLeft)
	if update == nil {
		t.Fatal("outer peek visible image was not clickable")
	}
	update()
	if m.wallpaper.index != carousel.WrapIndex(1-2, 0, len(cards)) {
		t.Fatalf("outer left click index = %d", m.wallpaper.index)
	}
	// Reset to settled and test hover suppression during motion.
	state.now = state.now.Add(theme.WallpaperSnapDuration)
	m.frameStep()
	m.wallpaper.index = 1
	m.publishDrawStateLocked()
	hoverX, hoverY := wallpaperPreviewPoint(m, 1)
	m.handleHover(hoverX, hoverY, true)
	if m.hover != int32(wallpaperSlotRange+1) {
		t.Fatalf("settled hover = %d, want %d", m.hover, wallpaperSlotRange+1)
	}
	m.wallpaperStepLocked(1)
	if m.hover != -1 {
		t.Fatalf("hover during motion = %d, want -1", m.hover)
	}
	// Thumbnail clicks are suppressed during motion.
	beforeIndex := m.wallpaper.index
	cx, cy = wallpaperPreviewPoint(m, 1)
	_, _, update, _ = m.wallpaperPressLocked(cx, cy, wl.BtnLeft)
	if update != nil {
		update()
	}
	if m.wallpaper.index != beforeIndex {
		t.Fatalf("click during motion changed index %d -> %d", beforeIndex, m.wallpaper.index)
	}
	// Wheel/keyboard navigation still work during motion.
	m.handleScroll(0, 0, 1)
	if m.wallpaper.index != beforeIndex+1 {
		t.Fatalf("wheel during motion index = %d, want %d", m.wallpaper.index, beforeIndex+1)
	}
}

func TestWallpaperHoverOnlyOnSettledSides(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(2), "", false)
	m := state.menu
	if _, ok := m.wallpaperSlotAtLocked(m.cardWidth/2, 8); ok {
		t.Fatal("search area was clickable as a card")
	}
	// Two-card short list has no left side slot.
	leftX, leftY := wallpaperPreviewPoint(m, -1)
	if _, ok := m.wallpaperSlotAtLocked(leftX, leftY); ok {
		t.Fatal("absent left slot accepted a click")
	}
	// Hovered side gets a 1 px silver hairline; leave removes it.
	rightX, rightY := wallpaperPreviewPoint(m, 1)
	edgeX := rightX - theme.WallpaperSidePreviewWidth/2 - 1
	sample := func() byte { return redAt(drawSlideTest(m, m.surfaceW, m.surfaceH), edgeX, rightY) }
	before := sample()
	m.handleHover(rightX, rightY, true)
	if sample() <= before {
		t.Fatal("side hover did not brighten the hairline")
	}
	m.handleHover(rightX, rightY, false)
	if sample() != before {
		t.Fatal("side hover remained after leaving")
	}
}

func TestWallpaperCaptionsHiddenOnClippedOuterPeeks(t *testing.T) {
	opaqueSurface(t)
	state := newWallpaperTestMenu(t, wallpaperTestCards(8), "", false)
	m := state.menu
	layout := m.wallpaperLayoutLocked()
	outerLeft := wallpaperTestSlot(layout, -2)
	if outerLeft.fullyVisible {
		t.Fatal("outer peek marked fully visible")
	}
	// Pixel region under the left outer peek at caption row should be card
	// surface, never a truncated caption fragment.
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	y := card.y + int32(outerLeft.caption.Y+2)
	for x := int32(layout.clip.x + 2); x < int32(layout.clip.x+outerLeft.hit.w); x++ {
		if redAt(canvas, card.x+x, y) != theme.MenuBackground.R {
			t.Fatalf("truncated outer caption ink at x=%d", x)
		}
	}
	// The immediate side caption is fully visible and centered under its card.
	side := wallpaperTestSlot(layout, 1)
	if !side.fullyVisible || side.caption.Y != 157.5 {
		t.Fatalf("side caption = %+v", side)
	}
}

func TestWallpaperAppliedBadgeIndependentAndInteractiveUpdate(t *testing.T) {
	cards := wallpaperTestCards(6)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	m.wallpaper.appliedPath = cards[4].Path
	m.wallpaper.index = 1
	m.wallpaper.shortPrevValid = false
	m.publishDrawStateLocked()
	draw := m.drawState.Load().wallpaper
	if !draw.slots[wallpaperSlotRange+3].applied || draw.slots[wallpaperSlotRange].applied {
		t.Fatal("applied badge did not stay on the remembered path while browsing")
	}
	// Applying the centre updates the remembered path only when the caller
	// calls SetWallpaperApplied (simulating the main loop on success).
	m.wallpaperStepLocked(0)
	cx, cy := wallpaperPreviewPoint(m, 0)
	m.handleClick(cx, cy, wl.BtnLeft, 0)
	if state.applied != cards[1].Path {
		t.Fatalf("focal click applied %q", state.applied)
	}
	m.SetWallpaperApplied(state.applied)
	draw = m.drawState.Load().wallpaper
	if !draw.slots[wallpaperSlotRange].applied {
		t.Fatal("successful apply did not move the applied badge")
	}
}

func TestWallpaperScanAddCardsKeepsSelectionAndRandomises(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.WallpaperMenuWidth, 100)
	m.hover = -1
	m.items = nil
	m.header = Header{}
	m.cardWidth = theme.WallpaperMenuWidth
	m.wallpaper = newWallpaperState(nil, "no wallpapers found", true,
		func(count int) int {
			if count != 6 {
				t.Fatalf("random count = %d, want 6", count)
			}
			return 3
		}, nil, nil)
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	cards := wallpaperTestCards(6)
	m.AddWallpaperCards(cards)
	if len(m.wallpaper.cards) != 6 || m.wallpaper.index != 3 || m.wallpaper.randomPending {
		t.Fatalf("published scan = %d cards index %d pending %v", len(m.wallpaper.cards), m.wallpaper.index, m.wallpaper.randomPending)
	}
	draw := m.drawState.Load().wallpaper
	if draw == nil || !draw.slots[wallpaperSlotRange].present || draw.slots[wallpaperSlotRange].path != cards[3].Path {
		t.Fatalf("published scan draw = %+v", draw)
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
			drawSlideTest(state.menu, state.menu.surfaceW, state.menu.surfaceH)
		})
	}
}

func TestWallpaperApplyFailureShowsErrorRowAndKeepsCard(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.SetWallpaperError("could not apply wallpaper")
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil || draw.wallpaper.errorText != "could not apply wallpaper" {
		t.Fatalf("error row = %+v", draw.wallpaper)
	}
	if !m.open {
		t.Fatal("failure closed the card")
	}
	m.wallpaperStepLocked(1)
	draw = m.drawState.Load()
	if draw == nil || draw.wallpaper == nil || draw.wallpaper.errorText != "" {
		t.Fatalf("error row survived a step: %+v", draw.wallpaper)
	}
}

func TestWallpaperEscapeAndCloseDropState(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(3), "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.open || state.applyHits != 0 {
		t.Fatal("Escape closed/apply mismatch")
	}
	m.Close()
	if m.wallpaper != nil {
		t.Fatal("closed picker kept state")
	}
	m.Destroy()
	if m.drawState.Load() != nil {
		t.Fatal("destroyed picker kept draw snapshot")
	}
}

func TestWallpaperCatcherRespectsConfiguredBoundsAcrossScales(t *testing.T) {
	cases := []struct {
		name               string
		position           theme.BarPosition
		screenW, screenH   int32
		scale              int32
		configuredW, confH int32
	}{
		{"bottom_reduced_height_1x", theme.BarBottom, 420, 300, 1, 396, 170},
		{"top_reduced_height_2x", theme.BarTop, 420, 300, 2, 396, 170},
		{"bottom_expansion_3x", theme.BarBottom, 420, 480, 3, 397, 280},
		{"top_odd_width_expansion_2x", theme.BarTop, 420, 480, 2, 397, 250},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cards := wallpaperTestCards(5)
			state := newWallpaperTestMenu(t, cards, "", false)
			m := state.menu
			m.anchor = AnchorCenter
			m.placement.Position = tc.position
			m.scale = tc.scale
			m.cardWidth = wallpaperCardWidthFor(tc.screenW)
			m.popupX = m.settledLeft(tc.screenW)
			if m.popupX != theme.WallpaperScreenMargin {
				t.Fatalf("popupX = %d, want 12", m.popupX)
			}
			m.maxHeight = cardHeightLimit(theme.MenuMaxCardHeight, tc.screenH, m.placement)
			m.height = m.clampedCardHeightLocked(Header{}, nil)
			m.surfaceW, m.surfaceH = m.cardWidth, m.height
			m.publishDrawStateLocked()
			m.wallpaperConfigured(tc.configuredW, tc.confH)
			layout := m.wallpaperLayoutLocked()
			if layout.tooSmall {
				t.Fatalf("test configured geometry is unexpectedly too small: %+v", layout)
			}
			frame := m.drawState.Load()
			card, plate, ok := m.cardRects(frame, m.surfaceW*tc.scale, m.surfaceH*tc.scale, tc.scale, m.progressValue())
			if !ok {
				t.Fatal("no plate rect")
			}
			surfaceTop := m.cardTopLocked(tc.screenH, m.surfaceH)
			s := float64(tc.scale)
			plateLeft := float64(m.popupX) + float64(plate.x)/s
			plateTop := float64(surfaceTop) + float64(plate.y)/s
			plateRight := plateLeft + float64(plate.w)/s
			plateBottom := plateTop + float64(plate.h)/s
			midX := int32(math.Round((plateLeft + plateRight) / 2))
			midY := int32(math.Round((plateTop + plateBottom) / 2))
			var outside [][2]int32
			addOutside := func(x, y int32) {
				if x >= 0 && x < tc.screenW && y >= 0 && y < tc.screenH {
					outside = append(outside, [2]int32{x, y})
				}
			}
			addOutside(int32(math.Floor(plateLeft))-1, midY)
			addOutside(int32(math.Ceil(plateRight)), midY)
			addOutside(midX, int32(math.Floor(plateTop))-1)
			addOutside(midX, int32(math.Ceil(plateBottom)))
			for _, pt := range outside {
				if m.catcherPressOn(pt[0], pt[1], tc.screenH, wl.BtnLeft) {
					t.Fatalf("outside click %v was consumed (plate %.1f,%.1f..%.1f,%.1f)", pt, plateLeft, plateTop, plateRight, plateBottom)
				}
				if state.applied != "" {
					t.Fatalf("outside click %v applied %q", pt, state.applied)
				}
			}
			// A click inside the plate but outside any preview/search applies nothing
			// and is consumed.
			insideX := int32(math.Round(plateLeft + 2*float64(tc.scale)))
			insideY := int32(math.Round(plateTop + 2*float64(tc.scale)))
			if !m.catcherPressOn(insideX, insideY, tc.screenH, wl.BtnLeft) {
				t.Fatalf("inside plate click %v was rejected (plate %.1f,%.1f..%.1f,%.1f)", [2]int32{insideX, insideY}, plateLeft, plateTop, plateRight, plateBottom)
			}
			if state.applied != "" || m.wallpaper.index != 0 {
				t.Fatalf("inside non-slot click changed state: applied=%q index=%d", state.applied, m.wallpaper.index)
			}
			// The focal preview centre in screen logical coordinates applies.
			focalX := int32(math.Round(float64(m.popupX) + (float64(card.x)+layout.centerX)/s))
			focalY := int32(math.Round(float64(surfaceTop) + (float64(card.y)+layout.centerY)/s))
			if !m.catcherPressOn(focalX, focalY, tc.screenH, wl.BtnLeft) {
				t.Fatalf("focal click %v was rejected (plate %.1f,%.1f..%.1f,%.1f)", [2]int32{focalX, focalY}, plateLeft, plateTop, plateRight, plateBottom)
			}
			if state.applied != cards[0].Path {
				t.Fatalf("focal click applied %q, want %q", state.applied, cards[0].Path)
			}
		})
	}
}

func TestWallpaperConfiguredGeometryRequestsCurrentSize(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.cardWidth, m.surfaceW = 400, 400
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	state.needs = nil
	req := m.wallpaperRequestLocked()
	if req == nil {
		t.Fatal("no request")
	}
	req()
	if len(state.needs) != 1 {
		t.Fatalf("needs = %+v", state.needs)
	}
	need := state.needs[0]
	layout := m.wallpaperLayoutLocked()
	if need.Width != layout.focalW || need.Height != layout.focalH || need.SideWidth != layout.sideW || need.SideHeight != layout.sideH {
		t.Fatalf("need geometry = %+v layout focal %dx%d side %dx%d", need, layout.focalW, layout.focalH, layout.sideW, layout.sideH)
	}
}

func TestWallpaperPageKeysWrapAndResetMotion(t *testing.T) {
	cards := wallpaperTestCards(3)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
	if !func() bool { m.animMu.Lock(); defer m.animMu.Unlock(); return m.wallpaperMotion.Active }() {
		t.Fatal("arrow did not start motion")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyPageDown})
	if m.wallpaper.index != 1 {
		t.Fatalf("page down wrap index = %d, want 1", m.wallpaper.index)
	}
	m.animMu.Lock()
	active := m.wallpaperMotion.Active
	m.animMu.Unlock()
	if active || math.Float64frombits(m.wallpaperOffset.Load()) != 0 {
		t.Fatal("page jump left motion active")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyPageUp})
	if m.wallpaper.index != 1 {
		t.Fatalf("page up wrap = %d", m.wallpaper.index)
	}
}

func TestWallpaperEnterAppliesTarget(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(4), "", false)
	m := state.menu
	m.wallpaperStepLocked(1)
	m.wallpaperStepLocked(1)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if state.applied != wallpaperTestCards(4)[2].Path || state.applyHits != 1 {
		t.Fatalf("Enter applied %q (%d), want index 2", state.applied, state.applyHits)
	}
}

func TestWallpaperFilterChangesResetMotionAndKeepQuery(t *testing.T) {
	cards := []WallpaperCard{
		{Path: "/w/sunset.jpg", Name: "sunset.jpg"},
		{Path: "/w/forest.jpg", Name: "forest.jpg"},
		{Path: "/w/sunrise.jpg", Name: "sunrise.jpg"},
	}
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	m.handleKey(wl.KeyEvent{Rune: 's'})
	m.handleKey(wl.KeyEvent{Rune: 'u'})
	if m.wallpaper.query != "su" || len(m.wallpaper.matches) != 2 || m.wallpaper.index != 0 {
		t.Fatalf("filter = %q matches %d index %d", m.wallpaper.query, len(m.wallpaper.matches), m.wallpaper.index)
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyRight})
	m.handleKey(wl.KeyEvent{Rune: 'n'})
	if m.wallpaper.query != "sun" || m.wallpaper.index != 0 {
		t.Fatalf("query edit index = %d query %q", m.wallpaper.index, m.wallpaper.query)
	}
	m.animMu.Lock()
	active := m.wallpaperMotion.Active
	m.animMu.Unlock()
	if active {
		t.Fatal("filter change did not reset motion")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEnter})
	if !strings.HasSuffix(state.applied, "sunset.jpg") {
		t.Fatalf("filtered Enter applied %q", state.applied)
	}
}

func TestWallpaperDrawZoomedAndLayers(t *testing.T) {
	opaqueSurface(t)
	for _, scale := range []int32{1, 2, 3} {
		state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
		m := state.menu
		m.scale = scale
		m.cardWidth = theme.WallpaperMenuWidth
		m.height = m.wallpaperCardHeightLocked()
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		m.publishDrawStateLocked()
		req := m.wallpaperRequestLocked()
		if req == nil {
			t.Fatalf("scale %d no request", scale)
		}
		req()
		need := m.wallpaper.inFlight
		thumb := wallpaperTestThumbnail(need)
		m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
		width, height := m.surfaceW*scale, m.surfaceH*scale
		pix := make([]byte, width*height*4)
		m.draw(pix, width, height, width*4, scale)
		canvas := &render.Canvas{Pix: pix, W: width, H: height, Stride: width * 4}
		card := m.cardRectLocked()
		layout := wallpaperLayoutFor(m.cardWidth, m.height, scale)
		// Focal image is opaque at its centre.
		fx := card.x*scale + int32(math.Round(layout.centerX))
		fy := card.y*scale + int32(math.Round(layout.centerY))
		if got := alphaAt(canvas, fx, fy); got != 0xff {
			t.Fatalf("scale %d focal alpha = %d", scale, got)
		}
		// The bordered search box is gone: the search row top edge is the
		// card surface, and the soft circular badge sits at the left.
		search := layout.search
		topX := card.x*scale + search.x + search.w/2
		topY := card.y*scale + search.y
		if got := redAt(canvas, topX, topY); got != theme.MenuBackground.R {
			t.Fatalf("scale %d search top red = %#x, want borderless card surface %#x", scale, got, theme.MenuBackground.R)
		}
		badgeX := card.x*scale + search.x + theme.WallpaperSearchBadgeSize*scale/2 + 8*scale
		badgeY := card.y*scale + search.y + search.h/2
		if got := redAt(canvas, badgeX, badgeY); got <= theme.MenuBackground.R {
			t.Fatalf("scale %d badge fill red = %#x, want brighter than card surface %#x", scale, got, theme.MenuBackground.R)
		}
	}
}

func TestWallpaperTouchpadAndWheelScrollingAndDecodeRecheck(t *testing.T) {
	cards := wallpaperTestCards(8)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	m.handleScroll(0, 0, 1)
	if m.wallpaper.index != 1 {
		t.Fatalf("vertical wheel index = %d", m.wallpaper.index)
	}
	m.handleHorizontalScroll(0, 0, 1, true)
	if m.wallpaper.index != 2 {
		t.Fatalf("horizontal swipe index = %d", m.wallpaper.index)
	}
	m.handleHorizontalScroll(0, 0, -2, false)
	if m.wallpaper.index != 0 {
		t.Fatalf("horizontal reverse index = %d", m.wallpaper.index)
	}
	// One in-flight decode: scrolling many times retains only the latest
	// outstanding request and never queues stale work.
	state2 := newWallpaperTestMenu(t, cards, "", false)
	m2 := state2.menu
	req := m2.wallpaperRequestLocked()
	if req == nil {
		t.Fatal("no initial request")
	}
	req()
	if len(state2.needs) != 1 || m2.wallpaper.inFlight.Path != cards[0].Path {
		t.Fatalf("initial in-flight = %+v", state2.needs)
	}
	for range 30 {
		m2.handleScroll(0, 0, 1)
	}
	if len(state2.needs) != 1 {
		t.Fatalf("scrolling queued requests: %d", len(state2.needs))
	}
	need := m2.wallpaper.inFlight
	thumb := wallpaperTestThumbnail(need)
	m2.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
	if len(state2.needs) != 2 {
		t.Fatalf("stale completion did not advance exactly one request: %d", len(state2.needs))
	}
}

func wallpaperTestThumbnail(need WallpaperNeed) *image.NRGBA {
	width, height := int(need.Width), int(need.Height)
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 0xc0
	}
	return img
}

func BenchmarkWallpaperSettled(b *testing.B) {
	state := newWallpaperBenchState(b)
	m := state.menu
	width, height := m.surfaceW, m.surfaceH
	pix := make([]byte, width*height*4)
	// Warm glyph caches and the first paint before reporting allocations.
	m.draw(pix, width, height, width*4, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.draw(pix, width, height, width*4, 1)
	}
}

func BenchmarkWallpaperScrolling(b *testing.B) {
	state := newWallpaperBenchState(b)
	m := state.menu
	width, height := m.surfaceW, m.surfaceH
	pix := make([]byte, width*height*4)
	m.wallpaperStepLocked(1)
	m.frameStep()
	m.draw(pix, width, height, width*4, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		offset := 0.5
		m.wallpaperOffset.Store(math.Float64bits(offset))
		m.draw(pix, width, height, width*4, 1)
	}
}

func newWallpaperBenchState(b *testing.B) *wallpaperTestState {
	b.Helper()
	regular, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		b.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern+":weight=semibold", float64(theme.FontSize))
	if err != nil {
		b.Skipf("font unavailable: %v", err)
	}
	small, _ := render.LoadFace(theme.WorkspaceFontPattern, 11)
	action, _ := render.LoadFace(theme.NerdFontPattern, 14)
	event, _ := render.LoadFace(theme.NerdFontPattern, 12)
	fallback, _ := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	faces := &render.FaceSet{Primary: regular, Bold: bold, Small: small, Action: action, EventIcon: event, Fallback: fallback}
	m := &Menu{
		cardWidth: theme.WallpaperMenuWidth, height: theme.WallpaperMenuHeight, surfaceW: theme.WallpaperMenuWidth, surfaceH: theme.WallpaperMenuHeight,
		iconColumn: theme.MenuIconColumn, maxHeight: theme.MenuMaxCardHeight, scale: 1,
		faces: faces, placement: theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight},
		open: true, background: theme.MenuBackground, hover: -1,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	state := &wallpaperTestState{menu: m, now: time.Unix(1000, 0)}
	m.clock = func() time.Time { return state.now }
	cards := wallpaperTestCards(12)
	m.wallpaper = newWallpaperState(cards, "", false, func(int) int { return 0 }, nil,
		func(need WallpaperNeed) {
			thumb := wallpaperTestThumbnail(need)
			var side *image.NRGBA
			if need.SideWidth > 0 {
				side = image.NewNRGBA(image.Rect(0, 0, int(need.SideWidth), int(need.SideHeight)))
				for i := range side.Pix {
					side.Pix[i] = 0x80
				}
			}
			m.SetWallpaperThumbnail(need, thumb, side)
		})
	// Preload the 7-path settled window and the side pairs.
	for i := 0; i < 9; i++ {
		req := m.wallpaperRequestLocked()
		if req == nil {
			break
		}
		req()
	}
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	// Ensure images are readable color variety so paths run.
	for i := range m.wallpaper.thumbs {
		thumb := &m.wallpaper.thumbs[i]
		if thumb.large != nil {
			for p := 0; p < len(thumb.large.Pix); p += 4 {
				thumb.large.Pix[p] = byte(20 + i*17)
			}
		}
	}
	m.publishDrawStateLocked()
	return state
}

func wallpaperPositions(draw *wallpaperDraw, offset float64) map[string]float64 {
	positions := make(map[string]float64)
	if draw == nil {
		return positions
	}
	for _, slot := range draw.slots {
		if slot.present {
			positions[slot.path] = float64(slot.slot) + offset
		}
	}
	return positions
}

func wallpaperSlotByPath(draw *wallpaperDraw) map[string]int32 {
	slots := make(map[string]int32)
	if draw == nil {
		return slots
	}
	for _, slot := range draw.slots {
		if slot.present {
			slots[slot.path] = int32(slot.slot)
		}
	}
	return slots
}

func TestWallpaperShortListContinuityAndSettlement(t *testing.T) {
	// Two items stepping right keep item 0 at visual 0 (slot -1) on the first
	// frame and slide it smoothly to -1 without wrapping to +2.
	state := newWallpaperTestMenu(t, wallpaperTestCards(2), "", false)
	m := state.menu
	update := m.wallpaperStepLocked(1)
	if update != nil {
		update()
	}
	draw := m.drawState.Load().wallpaper
	if draw.slots[wallpaperSlotRange].path != wallpaperTestCards(2)[1].Path {
		t.Fatalf("first frame centre = %q", draw.slots[wallpaperSlotRange].path)
	}
	offset := m.wallpaperOffsetFloat()
	if math.Abs(offset-1) > 1e-9 {
		t.Fatalf("first frame offset = %v, want 1", offset)
	}
	first := wallpaperPositions(draw, offset)
	if math.Abs(first[wallpaperTestCards(2)[0].Path]) > 1e-9 {
		t.Fatalf("item 0 first frame position = %v, want 0", first[wallpaperTestCards(2)[0].Path])
	}
	foundSlot := int32(-99)
	for _, slot := range draw.slots {
		if slot.present && slot.path == wallpaperTestCards(2)[0].Path {
			foundSlot = int32(slot.slot)
		}
	}
	if foundSlot != -1 {
		t.Fatalf("item 0 first frame slot = %d, want -1", foundSlot)
	}
	base := state.now
	for ms := 10; ms <= 180; ms += 10 {
		state.now = base.Add(time.Duration(ms) * time.Millisecond)
		m.frameStep()
		draw = m.drawState.Load().wallpaper
		offset = m.wallpaperOffsetFloat()
		pos := wallpaperPositions(draw, offset)
		if got := pos[wallpaperTestCards(2)[0].Path]; got > 0.001 || got < -1.001 {
			t.Fatalf("%dms item 0 position = %v, out of range", ms, got)
		}
		if got := pos[wallpaperTestCards(2)[1].Path]; got < -0.001 || got > 1.001 {
			t.Fatalf("%dms item 1 position = %v, out of range", ms, got)
		}
	}
	draw = m.drawState.Load().wallpaper
	final := wallpaperPositions(draw, m.wallpaperOffsetFloat())
	if math.Abs(final[wallpaperTestCards(2)[0].Path]+1) > 1e-9 {
		t.Fatalf("settled item 0 position = %v, want -1", final[wallpaperTestCards(2)[0].Path])
	}
	if math.Abs(final[wallpaperTestCards(2)[1].Path]) > 1e-9 || draw.slots[wallpaperSlotRange].path != wallpaperTestCards(2)[1].Path {
		t.Fatalf("settled item 1 position = %v centre=%q", final[wallpaperTestCards(2)[1].Path], draw.slots[wallpaperSlotRange].path)
	}

	// Step, retarget/reverse mid-flight, and settle for list lengths 2, 3, 4:
	// first-frame identity stays fixed, active frames move uniformly, and the
	// final selection settles at the centre with every item present once.
	for _, count := range []int{2, 3, 4} {
		t.Run(fmt.Sprintf("count%d", count), func(t *testing.T) {
			cards := wallpaperTestCards(count)
			state := newWallpaperTestMenu(t, cards, "", false)
			m := state.menu
			initialDraw := m.drawState.Load().wallpaper
			initial := wallpaperPositions(initialDraw, 0)
			if len(initial) != count {
				t.Fatalf("initial items = %d, want %d", len(initial), count)
			}
			update := m.wallpaperStepLocked(1)
			if update != nil {
				update()
			}
			firstOffset := m.wallpaperOffsetFloat()
			firstDraw := m.drawState.Load().wallpaper
			first := wallpaperPositions(firstDraw, firstOffset)
			for _, card := range cards {
				if got, ok := first[card.Path]; !ok || math.Abs(got-initial[card.Path]) > 1e-9 {
					t.Fatalf("first frame %q = %v ok=%v, want %v", card.Path, got, ok, initial[card.Path])
				}
			}
			state.now = state.now.Add(45 * time.Millisecond)
			m.frameStep()
			midOffset := m.wallpaperOffsetFloat()
			midDraw := m.drawState.Load().wallpaper
			mid := wallpaperPositions(midDraw, midOffset)
			delta := midOffset - firstOffset
			firstSlots := wallpaperSlotByPath(firstDraw)
			midSlots := wallpaperSlotByPath(midDraw)
			for _, card := range cards {
				got, ok := mid[card.Path]
				if !ok {
					t.Fatalf("mid-flight %q missing", card.Path)
				}
				// A short list may only recycle at its nearest-occurrence seam,
				// where the slot changes by a full list count; otherwise the
				// live delta must match slot motion exactly.
				slotDelta := float64(midSlots[card.Path] - firstSlots[card.Path])
				if math.Abs((got-first[card.Path])-(slotDelta+delta)) > 1e-6 {
					t.Fatalf("mid-flight %q moved %v, want %v", card.Path, got-first[card.Path], slotDelta+delta)
				}
				if int(slotDelta)%count != 0 {
					t.Fatalf("mid-flight %q jumped slots %d -> %d", card.Path, firstSlots[card.Path], midSlots[card.Path])
				}
			}
			// Reverse back to the original selection; the two active cards stay
			// continuous through the retarget and settlement.
			update = m.wallpaperStepLocked(-1)
			if update != nil {
				update()
			}
			reverseDraw := m.drawState.Load().wallpaper
			reverseOffset := m.wallpaperOffsetFloat()
			reversed := wallpaperPositions(reverseDraw, reverseOffset)
			for i := 0; i < min(count, 2); i++ {
				card := cards[i]
				if got := reversed[card.Path]; math.Abs(got-mid[card.Path]) > 1e-9 {
					t.Fatalf("reversal %q jumped %v -> %v", card.Path, mid[card.Path], got)
				}
			}
			state.now = state.now.Add(240 * time.Millisecond)
			m.frameStep()
			settledDraw := m.drawState.Load().wallpaper
			settled := wallpaperPositions(settledDraw, m.wallpaperOffsetFloat())
			if len(settled) != count {
				t.Fatalf("settled items = %d, want %d", len(settled), count)
			}
			if settledDraw.slots[wallpaperSlotRange].path != cards[0].Path {
				t.Fatalf("settled centre = %q, want %q", settledDraw.slots[wallpaperSlotRange].path, cards[0].Path)
			}
			for _, card := range cards {
				if got := settled[card.Path]; math.Abs(got-initial[card.Path]) > 1e-9 {
					t.Fatalf("settled %q position = %v, want %v", card.Path, got, initial[card.Path])
				}
			}
		})
	}
}

func TestWallpaperShortListSameDirectionRetargetBothDirections(t *testing.T) {
	for _, count := range []int{2, 3, 4} {
		for _, direction := range []int{1, -1} {
			t.Run(fmt.Sprintf("count%d_dir%+d", count, direction), func(t *testing.T) {
				cards := wallpaperTestCards(count)
				state := newWallpaperTestMenu(t, cards, "", false)
				m := state.menu
				step := func() {
					if update := m.wallpaperStepLocked(direction); update != nil {
						update()
					}
				}
				checkFrame := func(label string) (map[string]float64, map[string]int32) {
					draw := m.drawState.Load().wallpaper
					if draw == nil {
						t.Fatalf("%s: missing draw state", label)
					}
					seen := map[string]bool{}
					slots := map[string]int32{}
					for _, entry := range draw.slots {
						if !entry.present {
							continue
						}
						if seen[entry.path] {
							t.Fatalf("%s: duplicate slot for %q", label, entry.path)
						}
						seen[entry.path] = true
						slots[entry.path] = int32(entry.slot)
					}
					if len(seen) != count {
						t.Fatalf("%s: %d items present, want %d", label, len(seen), count)
					}
					return wallpaperPositions(draw, m.wallpaperOffsetFloat()), slots
				}
				// Leg 1 at t=0, then retarget in the same direction at t=45 ms.
				step()
				checkFrame("leg1 start")
				state.now = state.now.Add(45 * time.Millisecond)
				m.frameStep()
				checkFrame("leg1 45ms")
				step()
				wantStart := carousel.ActiveLimit * float64(direction)
				if offset := m.wallpaperOffsetFloat(); math.Abs(offset-wantStart) > 1e-3 {
					t.Fatalf("leg2 start offset = %v, want %v", offset, wantStart)
				}
				target := cards[carousel.WrapIndex(0, 2*direction, count)]
				prevPos, prevSlots := checkFrame("leg2 start")
				prevOffset := m.wallpaperOffsetFloat()
				inFocal := false
				for ms := 10; ms <= 190; ms += 10 {
					state.now = state.now.Add(10 * time.Millisecond)
					m.frameStep()
					label := fmt.Sprintf("leg2 %dms", ms)
					offset := m.wallpaperOffsetFloat()
					draw := m.drawState.Load().wallpaper
					pos, slots := checkFrame(label)
					if math.Abs(offset) < 1-1e-9 {
						if draw.slots[wallpaperSlotRange].path != target.Path {
							t.Fatalf("%s offset %v focal slot = %q, want %q",
								label, offset, draw.slots[wallpaperSlotRange].path, target.Path)
						}
						if inFocal {
							if got := math.Abs(pos[target.Path]); got > math.Abs(prevPos[target.Path])+1e-9 {
								t.Fatalf("%s target moved away from centre: %v -> %v",
									label, prevPos[target.Path], pos[target.Path])
							}
						}
						inFocal = true
					} else {
						inFocal = false
					}
					if ms == 90 || ms == 135 {
						if draw.slots[wallpaperSlotRange].path != target.Path {
							t.Fatalf("%s focal slot missing target %q", label, target.Path)
						}
					}
					if offset == 0 {
						for _, card := range cards {
							if slots[card.Path] != prevSlots[card.Path] {
								t.Fatalf("%s settlement jumped %q slot %d -> %d",
									label, card.Path, prevSlots[card.Path], slots[card.Path])
							}
							if math.Abs((pos[card.Path]-prevPos[card.Path])+prevOffset) > 1e-6 {
								t.Fatalf("%s settlement moved %q by %v, want %v",
									label, card.Path, pos[card.Path]-prevPos[card.Path], -prevOffset)
							}
						}
					}
					prevPos, prevSlots, prevOffset = pos, slots, offset
				}
				if math.Abs(m.wallpaperOffsetFloat()) > 1e-9 {
					t.Fatalf("leg2 did not settle: offset %v", m.wallpaperOffsetFloat())
				}
			})
		}
	}
}

func TestWallpaperAnimationSweepAllScalesStaysValid(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		state := newWallpaperTestMenu(t, wallpaperTestCards(10), "", false)
		m := state.menu
		m.scale = scale
		m.cardWidth = theme.WallpaperMenuWidth
		m.height = m.wallpaperCardHeightLocked()
		m.surfaceW, m.surfaceH = m.cardWidth, m.height
		m.publishDrawStateLocked()
		if m.wallpaper.inFlight.Path == "" {
			if req := m.wallpaperRequestLocked(); req != nil {
				req()
			}
		}
		for i := 0; i < 16 && m.wallpaper.inFlight.Path != ""; i++ {
			need := m.wallpaper.inFlight
			thumb := wallpaperTestThumbnail(need)
			m.SetWallpaperThumbnail(need, thumb, need.SideThumbnail(thumb))
		}
		draw := m.drawState.Load().wallpaper
		loadedVisible := 0
		if draw != nil {
			for slot := -2; slot <= 2; slot++ {
				entry := draw.slots[slot+wallpaperSlotRange]
				if entry.present && entry.large != nil && entry.small != nil {
					loadedVisible++
				}
			}
		}
		if loadedVisible < 5 {
			t.Fatalf("scale %d sweep loaded %d/5 visible thumbnails", scale, loadedVisible)
		}
		base := state.now
		update := m.wallpaperStepLocked(1)
		if update != nil {
			update()
		}
		width, height := m.surfaceW*scale, m.surfaceH*scale
		pix := make([]byte, width*height*4)
		for ms := 0; ms <= 180; ms += 2 {
			state.now = base.Add(time.Duration(ms) * time.Millisecond)
			m.frameStep()
			clear(pix)
			m.draw(pix, width, height, width*4, scale)
			opaque := 0
			for off := 3; off < len(pix); off += 4 {
				if pix[off] != 0 {
					opaque++
					if opaque > 64 {
						break
					}
				}
			}
			if opaque <= 64 {
				t.Fatalf("scale %d ms %d draw produced no visible pixels", scale, ms)
			}
		}
	}
}

func TestWallpaperSearchBoxClearAtCardOriginOnExpandedAndSlidingSurface(t *testing.T) {
	opaqueSurface(t)
	icon, err := render.LoadFace(theme.NerdFontPattern, 14)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	for _, progress := range []int32{1000, 550} {
		t.Run(fmt.Sprintf("progress%d", progress), func(t *testing.T) {
			state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
			m := state.menu
			m.faces.Action = icon
			m.faces.EventIcon = icon
			m.anchor = AnchorCenter
			m.cardWidth = theme.WallpaperMenuWidth
			m.height = m.wallpaperCardHeightLocked()
			m.surfaceW, m.surfaceH = theme.WallpaperMenuWidth, 280
			m.progress.Store(int64(progress))
			m.publishDrawStateLocked()
			m.handleKey(wl.KeyEvent{Rune: 'x'})
			if m.wallpaper.query != "x" || !m.wallpaper.searching {
				t.Fatalf("search input = %q searching=%v", m.wallpaper.query, m.wallpaper.searching)
			}
			before := drawSlideTest(m, m.surfaceW, m.surfaceH)
			card, plate, ok := m.cardRects(m.drawState.Load(), m.surfaceW, m.surfaceH, 1, m.progressValue())
			if !ok {
				t.Fatal("no card rects")
			}
			layout := wallpaperLayoutFor(m.cardWidth, m.height, 1)
			searchX := card.x + layout.search.x + layout.search.w/2
			searchY := card.y + layout.search.y
			if searchX < plate.x || searchX >= plate.x+plate.w || searchY < plate.y || searchY >= plate.y+plate.h {
				t.Fatalf("search point %d,%d outside plate %+v", searchX, searchY, plate)
			}
			if got := redAt(before, searchX, searchY); got != theme.MenuBackground.R {
				t.Fatalf("search borderless top at card origin = %#x, want card surface %#x", got, theme.MenuBackground.R)
			}
			clearX := card.x + layout.clear.x + layout.clear.w/2
			clearY := card.y + layout.clear.y + layout.clear.h/2
			_, _, update, _ := m.wallpaperPressLocked(clearX, clearY, wl.BtnLeft)
			if update != nil {
				update()
			}
			if m.wallpaper.query != "" {
				t.Fatalf("clear hit at card origin left query %q", m.wallpaper.query)
			}
			after := drawSlideTest(m, m.surfaceW, m.surfaceH)
			diff := 0
			for y := card.y + layout.clear.y; y < card.y+layout.clear.y+layout.clear.h; y++ {
				for x := card.x + layout.clear.x; x < card.x+layout.clear.x+layout.clear.w; x++ {
					off := int(y)*int(before.Stride) + int(x)*4
					if before.Pix[off] != after.Pix[off] || before.Pix[off+1] != after.Pix[off+1] ||
						before.Pix[off+2] != after.Pix[off+2] || before.Pix[off+3] != after.Pix[off+3] {
						diff++
					}
				}
			}
			if diff == 0 {
				t.Fatal("clear glyph did not render inside its card-origin rect")
			}
		})
	}
}

func TestWallpaperCardBordersIntactAfterCarouselClip(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	m := state.menu
	m.anchor = AnchorCenter
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	midY := card.y + card.h/2
	if got := redAt(canvas, card.x, midY); got != theme.MenuDivider.R {
		t.Fatalf("left vertical border = %#x, want %#x", got, theme.MenuDivider.R)
	}
	if got := redAt(canvas, card.x+card.w-1, midY); got != theme.MenuDivider.R {
		t.Fatalf("right vertical border = %#x, want %#x", got, theme.MenuDivider.R)
	}
	if got := redAt(canvas, card.x+card.w/2, card.y); got != theme.MenuDivider.R {
		t.Fatalf("top border = %#x, want %#x", got, theme.MenuDivider.R)
	}
}

func TestWallpaperNeedDemandWindowAndStaleDelivery(t *testing.T) {
	cards := wallpaperTestCards(12)
	state := newWallpaperTestMenu(t, cards, "", false)
	m := state.menu
	layout := m.wallpaperLayoutLocked()
	fw, fh := layout.focalTarget()
	sw, sh := layout.sideTarget()
	needFor := func(card WallpaperCard) WallpaperNeed {
		return WallpaperNeed{
			Path: card.Path, Size: card.Size, ModTime: card.ModTime,
			Width: fw, Height: fh, SideWidth: sw, SideHeight: sh, picker: m,
		}
	}
	if m.wallpaperNeedCurrentLocked(needFor(cards[4])) {
		t.Fatal("settled 7-slot window accepted the +4 outer slot")
	}
	if !m.wallpaperNeedCurrentLocked(needFor(cards[3])) {
		t.Fatal("settled window rejected the +3 settled slot")
	}
	// Delivery outside the settled demand window is not cached.
	outer := needFor(cards[4])
	m.mu.Lock()
	m.wallpaper.inFlight = outer
	m.mu.Unlock()
	thumb := wallpaperTestThumbnail(outer)
	m.SetWallpaperThumbnail(outer, thumb, outer.SideThumbnail(thumb))
	if len(m.wallpaper.thumbs) != 0 {
		t.Fatalf("out-of-window delivery cached %d thumbnails", len(m.wallpaper.thumbs))
	}
	// A two-step jump clamps its single leg to one slot, so the demand window
	// stays at the seven settled paths around the new base (2) and excludes
	// both outer 4-slot paths.
	update := m.wallpaperStepLocked(2)
	if update != nil {
		update()
	}
	if m.wallpaperNeedCurrentLocked(needFor(cards[6])) {
		t.Fatal("single-leg window accepted an unlisted +4 slot")
	}
	if m.wallpaperNeedCurrentLocked(needFor(cards[10])) {
		t.Fatal("single-leg window accepted an unlisted -4 slot")
	}
	if !m.wallpaperNeedCurrentLocked(needFor(cards[5])) {
		t.Fatal("single-leg window rejected the exposed +3 settled slot")
	}
}

func TestWallpaperOpenMissingDirectoryCachesInitialPlaceholder(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 100, 100)
	m.output = &wl.Output{}
	m.cardWidth = 0
	m.surfaceW, m.surfaceH = 0, 0
	m.open = true
	_ = m.OpenWallpaperPicker(nil, "wallpaper directory missing", false, func(int) int { return 0 }, nil, nil)
	draw := m.drawState.Load()
	if draw == nil || draw.wallpaper == nil {
		t.Fatal("missing-directory picker published no draw state")
	}
	if draw.wallpaper.emptyText != "wallpaper directory missing" {
		t.Fatalf("empty text = %q", draw.wallpaper.emptyText)
	}
	if draw.wallpaper.placeText != wallpaperSearchPlaceholder || draw.wallpaper.placeWidth <= 0 {
		t.Fatalf("initial placeholder = %q width %d, want cached placeholder", draw.wallpaper.placeText, draw.wallpaper.placeWidth)
	}
	if m.surfaceW != theme.WallpaperMenuWidth || m.surfaceH != m.wallpaperCardHeightLocked() {
		t.Fatalf("surface = %dx%d, want wallpaper card %dx%d", m.surfaceW, m.surfaceH, m.cardWidth, m.height)
	}
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	layout := wallpaperLayoutFor(m.cardWidth, m.height, 1)
	textX, textW := layout.searchTextArea()
	ink := 0
	for y := layout.search.y + 4; y < layout.search.y+layout.search.h-4; y++ {
		for x := textX; x < textX+textW; x++ {
			if redAt(canvas, x, y) != theme.MenuBackground.R {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Fatal("initial search placeholder rendered no pixels")
	}
}

func TestWallpaperFallbackDrawsZeroAllocations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cards    []WallpaperCard
		empty    string
		scanning bool
		tooSmall bool
		errorRow bool
	}{
		{name: "empty", cards: nil, empty: "wallpaper directory missing"},
		{name: "error", cards: wallpaperTestCards(4), errorRow: true},
		{name: "too_small", cards: wallpaperTestCards(4), tooSmall: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := newWallpaperTestMenu(t, tc.cards, tc.empty, tc.scanning)
			m := state.menu
			if tc.tooSmall {
				m.cardWidth, m.surfaceW = 94, 94
				m.height = m.wallpaperCardHeightLocked()
				m.surfaceH = m.height
				m.publishDrawStateLocked()
			}
			if tc.errorRow {
				m.SetWallpaperError("could not apply wallpaper")
			}
			width, height := m.surfaceW, m.surfaceH
			pix := make([]byte, width*height*4)
			m.draw(pix, width, height, width*4, 1)
			allocs := testing.AllocsPerRun(10, func() {
				m.draw(pix, width, height, width*4, 1)
			})
			if allocs != 0 {
				t.Fatalf("fallback draw allocations = %v, want 0", allocs)
			}
		})
	}
}

func TestWallpaperConfiguredGeometryResequencesAndResetsMotion(t *testing.T) {
	state := newWallpaperTestMenu(t, wallpaperTestCards(8), "", false)
	m := state.menu
	m.cardWidth, m.surfaceW = theme.WallpaperMenuWidth, theme.WallpaperMenuWidth
	m.height = m.wallpaperCardHeightLocked()
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	update := m.wallpaperStepLocked(1)
	if update != nil {
		update()
	}
	m.animMu.Lock()
	active := m.wallpaperMotion.Active
	m.animMu.Unlock()
	if !active {
		t.Fatal("wide step did not start motion")
	}
	first := m.wallpaper.inFlight
	if first.Path == "" {
		t.Fatal("no in-flight request before resize")
	}
	m.wallpaperConfigured(296, theme.WallpaperMenuHeight)
	layout := m.wallpaperLayoutLocked()
	if !layout.focalOnly || layout.k != 13 {
		t.Fatalf("resized layout = k%d focalOnly=%v, want focal-only k13", layout.k, layout.focalOnly)
	}
	m.animMu.Lock()
	motion := m.wallpaperMotion
	m.animMu.Unlock()
	if motion.Active || motion.From != 0 || math.Float64frombits(m.wallpaperOffset.Load()) != 0 {
		t.Fatalf("resize into focal-only kept motion %+v offset %v", motion, m.wallpaperOffsetFloat())
	}
	second := m.wallpaper.inFlight
	if second.Path == "" {
		t.Fatal("resize did not schedule a replacement request")
	}
	if second.Seq <= first.Seq {
		t.Fatalf("resize request seq = %d, want newer than %d", second.Seq, first.Seq)
	}
	// An out-of-order older completion cannot clear or displace the newer request.
	before := m.wallpaper.inFlight
	oldThumb := wallpaperTestThumbnail(first)
	m.SetWallpaperThumbnail(first, oldThumb, first.SideThumbnail(oldThumb))
	if m.wallpaper.inFlight != before {
		t.Fatalf("stale completion changed in-flight %+v -> %+v", before, m.wallpaper.inFlight)
	}
}
