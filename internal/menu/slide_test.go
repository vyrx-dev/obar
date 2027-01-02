package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// opaqueSurface pins the global surface alpha to opaque for tests that assert
// full-opacity card chrome, restoring the previous value after the test.
func opaqueSurface(t *testing.T) {
	t.Helper()
	previous := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })
}

func slideTestMenu(t *testing.T, position theme.BarPosition, width, height int32) *Menu {
	t.Helper()
	regular, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern+":weight=semibold", float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	items := []Item{{ID: "one", Label: "one"}, {ID: "two", Label: "two"}}
	m := &Menu{
		cardWidth:  width,
		height:     height,
		surfaceW:   width,
		surfaceH:   height,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      1,
		faces:      &render.FaceSet{Primary: regular, Bold: bold},
		placement:  theme.BarPlacement{Position: position, Height: theme.BarHeight},
		items:      items,
		open:       true,
		background: theme.MenuBackground,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	m.publishDrawStateLocked()
	return m
}

func drawSlideTest(m *Menu, width, height int32) *render.Canvas {
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 1)
	return canvas
}

// redAt reads the red channel of one pixel in the canvas's BGRA memory. The
// card palette separates R from B, so tests must compare the channel they mean.
func redAt(canvas *render.Canvas, x, y int32) byte {
	return canvas.Pix[y*canvas.Stride+x*4+2]
}

func alphaAt(canvas *render.Canvas, x, y int32) byte {
	return canvas.Pix[y*canvas.Stride+x*4+3]
}

// TestCrispCornersAndBarSideStaysSquare pins the junction rule: a bar-attached
// menu is a crisp architectural rectangle (MenuCardRadius == 0), so the free
// screen-facing corner is a square hairline right angle, the screen-facing
// edges keep the 1 px hairline, and the bar-side edge carries no divider.
func TestCrispCornersAndBarSideStaysSquare(t *testing.T) {
	opaqueSurface(t)
	if theme.MenuCardRadius != 0 {
		t.Fatalf("menu card radius = %d, want crisp sharp architectural corners", theme.MenuCardRadius)
	}
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom"
		if position == theme.BarTop {
			name = "top"
		}
		t.Run(name, func(t *testing.T) {
			m := slideTestMenu(t, position, 200, 120)
			canvas := drawSlideTest(m, 200, 120)

			screenEdge := int32(0)
			barSide := int32(119)
			freeCornerX, freeCornerY := int32(0), int32(0)
			barCornerX, barCornerY := int32(0), int32(119)
			if position == theme.BarTop {
				screenEdge, barSide = 119, 0
				freeCornerY, barCornerY = 119, 0
			}
			// The free screen-facing corner is a sharp right angle: the hairline
			// fills it and the pixel stays fully opaque. No curve is cut away.
			if got := alphaAt(canvas, freeCornerX, freeCornerY); got != 0xff {
				t.Fatalf("free corner alpha = %d, want a crisp opaque right angle", got)
			}
			if got := redAt(canvas, freeCornerX, freeCornerY); got != theme.MenuDivider.R {
				t.Fatalf("free corner = %#x, want the hairline divider", got)
			}
			if got := redAt(canvas, 100, screenEdge); got != theme.MenuDivider.R {
				t.Fatalf("screen-facing edge = %#x, want the divider", got)
			}
			if redAt(canvas, 0, 60) != theme.MenuDivider.R {
				t.Fatalf("side border = %#x, want the divider", redAt(canvas, 0, 60))
			}
			if got := redAt(canvas, 100, barSide); got != theme.MenuBackground.R {
				t.Fatalf("bar-side edge = %#x, want the card surface with no line", got)
			}
			if got := redAt(canvas, barCornerX, barCornerY); got != theme.MenuBackground.R {
				t.Fatalf("bar-side corner = %#x, want the square card surface", got)
			}
			if got := alphaAt(canvas, barCornerX, barCornerY); got != 0xff {
				t.Fatalf("bar-side corner alpha = %d, want square and opaque", got)
			}
		})
	}
}

// TestFlushCardsDropTheScreenEdgeBorder: a left card at x=0 has no left
// hairline and keeps the right one, a right card is the mirror, and a centred
// card keeps both.
func TestFlushCardsDropTheScreenEdgeBorder(t *testing.T) {
	opaqueSurface(t)
	for _, test := range []struct {
		name              string
		anchor            Anchor
		wantLeft, wantRgt bool
	}{
		{"left flush", AnchorLeft, false, true},
		{"right flush", AnchorRight, true, false},
		{"centred", AnchorCenter, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, theme.BarBottom, 200, 120)
			m.anchor = test.anchor
			m.publishDrawStateLocked()
			canvas := drawSlideTest(m, 200, 120)

			left := redAt(canvas, 0, 60) == theme.MenuDivider.R
			right := redAt(canvas, 199, 60) == theme.MenuDivider.R
			if left != test.wantLeft || right != test.wantRgt {
				t.Fatalf("side borders left=%v right=%v, want left=%v right=%v",
					left, right, test.wantLeft, test.wantRgt)
			}
			if got := redAt(canvas, 100, 0); got != theme.MenuDivider.R {
				t.Fatalf("screen-facing top border = %#x, want the divider", got)
			}
			if got := redAt(canvas, 100, 119); got != theme.MenuBackground.R {
				t.Fatalf("bar-side edge = %#x, want no line", got)
			}
			// Bar-attached menus keep crisp sharp corners on every anchor, so
			// both free corners stay square and opaque whether flush or centred.
			for _, corner := range [][2]int32{{0, 0}, {199, 0}} {
				if alpha := alphaAt(canvas, corner[0], corner[1]); alpha != 0xff {
					t.Fatalf("%s corner (%d,%d) alpha = %d, want a square opaque corner",
						test.name, corner[0], corner[1], alpha)
				}
			}
			x, y, width, height := m.inputRectLocked()
			if x != 0 || y != 0 || width != 200 || height != 120 {
				t.Fatalf("input rect = (%d, %d, %d, %d), want the card unchanged", x, y, width, height)
			}
		})
	}
}

// TestSlideKeepsTheCardOpaqueAndFullSize: mid-slide the card is its final size
// and fully opaque, and only its offset moves; nothing fades or squeezes.
func TestSlideKeepsTheCardOpaqueAndFullSize(t *testing.T) {
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 200, 100)
	m.progress.Store(500)
	canvas := drawSlideTest(m, 200, 100)

	if got := alphaAt(canvas, 100, 10); got != 0 {
		t.Fatalf("pixel above the sliding card alpha = %d, want 0", got)
	}
	if got := alphaAt(canvas, 100, 50); got != 0xff {
		t.Fatalf("sliding card top border alpha = %d, want opaque", got)
	}
	if got := redAt(canvas, 100, 50); got != theme.MenuDivider.R {
		t.Fatalf("sliding card top border = %#x, want the divider", redAt(canvas, 100, 50))
	}
	if got := alphaAt(canvas, 199, 99); got != 0xff {
		t.Fatalf("sliding card corner alpha = %d, want opaque", got)
	}
}

// TestPromptCardIsOpaqueAndAttached: the focused prompt is a real card with
// its own opaque surface, compact height, rounded free corners and a square,
// borderless bar-side edge; its text never sits on the wallpaper.
func TestPromptCardIsOpaqueAndAttached(t *testing.T) {
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 200, 300)
	m.open = true
	m.ShowPrompt("one", "JioFiber-906-5G", nil)
	m.promptProgress.Store(1000)
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 200, 300)

	promptTop := int32(300 - theme.MenuPromptCompactHeight)
	if got := alphaAt(canvas, 100, promptTop); got != 0xff {
		t.Fatalf("prompt card top alpha = %d, want opaque", got)
	}
	if got := redAt(canvas, 5, promptTop+80); got != theme.MenuPromptBackground.R {
		t.Fatalf("prompt surface = %#x, want the prompt background", got)
	}
	if got := alphaAt(canvas, 100, promptTop-4); got != 0 {
		t.Fatalf("pixel above the prompt alpha = %d, want 0", got)
	}
	if got := redAt(canvas, 100, promptTop); got != theme.MenuDivider.R {
		t.Fatalf("screen-facing prompt border = %#x, want the divider", got)
	}
	if got := alphaAt(canvas, 0, promptTop); got != 0xff {
		t.Fatalf("screen-facing prompt corner alpha = %d, want a crisp opaque right angle", got)
	}
	if got := alphaAt(canvas, 0, 299); got != 0xff {
		t.Fatalf("bar-side prompt corner alpha = %d, want square and opaque", got)
	}
}

// TestLastRowReachesTheScreenFacingEdge: the card is sized to its rows, so a
// selected last row touches the top or bottom edge. On a top bar the 1 px
// screen-facing border sits at that edge; on a bottom bar the row is flush.
func TestLastRowReachesTheScreenFacingEdge(t *testing.T) {
	items := []Item{{ID: "one", Label: "one", Height: 34, Current: true}}
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom"
		if position == theme.BarTop {
			name = "top"
		}
		t.Run(name, func(t *testing.T) {
			height := cardHeight(Header{}, items)
			m := slideTestMenu(t, position, 200, height)
			m.items = items
			m.hover = -1
			m.height = height
			m.publishDrawStateLocked()
			canvas := drawSlideTest(m, 200, height)

			lastRowEdge := height - 1
			if position == theme.BarTop {
				if got := redAt(canvas, 100, lastRowEdge); got != theme.MenuDivider.R {
					t.Fatalf("screen-facing border = %#x, want the divider", got)
				}
				lastRowEdge--
			}
			if got := redAt(canvas, 100, lastRowEdge); got != theme.MenuSelectedBackground.R {
				t.Fatalf("last row edge = %#x, want the selected background", got)
			}
			if position == theme.BarBottom {
				if got := redAt(canvas, 100, 0); got != theme.MenuDivider.R {
					t.Fatalf("screen-facing top border = %#x, want the divider", got)
				}
			}
		})
	}
}

func TestPagePlateTweensWithoutMovingTheContent(t *testing.T) {
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 200, 120)
	m.pageW.Store(100)
	m.pageH.Store(60)
	canvas := drawSlideTest(m, 200, 120)

	if got := alphaAt(canvas, 20, 90); got != 0 {
		t.Fatalf("pixel left of the page plate alpha = %d, want 0", got)
	}
	if got := alphaAt(canvas, 150, 90); got != 0xff {
		t.Fatalf("pixel inside the page plate alpha = %d, want opaque", got)
	}
}

// TestPageInputRectStaysOnTheCard: on both edges the input rect follows the
// card after a page swap, so a visible picker row is clickable and the empty
// padding falls through to the catcher.
func TestPageInputRectStaysOnTheCard(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := slideTestMenu(t, position, 200, 120)
		m.surfaceW, m.surfaceH = 200, 300
		m.height = 100
		x, y, width, height := m.inputRectLocked()
		if width != 200 || height != 100 {
			t.Fatalf("%v card input = %dx%d", position, width, height)
		}
		if position == theme.BarBottom && y != 200 {
			t.Fatalf("bottom input y = %d, want 200", y)
		}
		if position == theme.BarTop && y != 0 {
			t.Fatalf("top input y = %d, want 0", y)
		}
		if x != 0 {
			t.Fatalf("%v input x = %d, want 0", position, x)
		}
	}
}

// TestCurrentBlockHasTwoIconActions: the forget button sits left of the power
// button and reports its own ID.
func TestCurrentBlockHasTwoIconActions(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 440, 120)
	m.header = Header{}
	m.items = []Item{{
		ID: "current", Label: "Home", Height: 54, Inset: true, Current: true,
		ActionID: "disconnect", ActionIcon: '\uf011',
		ActionID2: "forget", ActionIcon2: '\uf1f8',
	}}
	m.height = 120
	m.progress.Store(1000)
	m.publishDrawStateLocked()

	item, ok := m.itemAtLocked(370, 25)
	if !ok || item.ID != "forget" {
		t.Fatalf("second button = %+v ok=%v, want forget", item, ok)
	}
	item, ok = m.itemAtLocked(410, 25)
	if !ok || item.ID != "disconnect" {
		t.Fatalf("power button = %+v ok=%v, want disconnect", item, ok)
	}
}

// TestConfirmIsOpaqueAndReportsItsActions: the confirmation is a real sub-card
// with an opaque surface and hit-testable cancel/forget actions.
func TestConfirmIsOpaqueAndReportsItsActions(t *testing.T) {
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 200, 300)
	m.open = true
	called := false
	m.ShowConfirm("forget this network?", "forget", func() { called = true })
	m.promptProgress.Store(1000)
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 200, 300)

	top := int32(300 - m.confirmCardHeight())
	if got := alphaAt(canvas, 5, top+40); got != 0xff {
		t.Fatalf("confirmation surface alpha = %d, want opaque", got)
	}
	if got := redAt(canvas, 5, top+40); got != theme.MenuPromptBackground.R {
		t.Fatalf("confirmation surface = %#x, want #181818", got)
	}
	if got := alphaAt(canvas, 100, top-4); got != 0 {
		t.Fatalf("pixel above the confirmation alpha = %d, want 0", got)
	}
	actionY := top + 1 + 14 + 32 + 12 + 10
	if got := m.confirmActionAtLocked(190, actionY); got != "confirm:yes" {
		t.Fatalf("confirm action = %q", got)
	}
	if got := m.confirmActionAtLocked(130, actionY); got != "confirm:cancel" {
		t.Fatalf("cancel action = %q", got)
	}
	if !m.ConfirmActive() {
		t.Fatal("confirmation was not active")
	}
	m.CancelConfirm()
	if m.confirm.onYes != nil || called {
		t.Fatal("cancel must not run the action")
	}
}
