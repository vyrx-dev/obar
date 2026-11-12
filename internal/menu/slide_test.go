package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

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

func redAt(canvas *render.Canvas, x, y int32) byte {
	return canvas.Pix[y*canvas.Stride+x*4]
}

func alphaAt(canvas *render.Canvas, x, y int32) byte {
	return canvas.Pix[y*canvas.Stride+x*4+3]
}

// TestEveryCardIsSquareAndHasNoBarSideBorder pins the one junction rule: the
// card is square on every corner and the edge that meets the bar carries no
// divider line, while the screen-facing edges keep the 1 px border.
func TestEveryCardIsSquareAndHasNoBarSideBorder(t *testing.T) {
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
			screenCornerX, screenCornerY := int32(0), int32(0)
			barCornerX, barCornerY := int32(0), int32(119)
			if position == theme.BarTop {
				screenEdge, barSide = 119, 0
				screenCornerY, barCornerY = 119, 0
			}
			if got := alphaAt(canvas, screenCornerX, screenCornerY); got != 0 {
				t.Fatalf("screen-facing corner alpha = %d, want the 18 px rounding", got)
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
		})
	}
}

// TestSlideKeepsTheCardOpaqueAndFullSize: mid-slide the card is its final size
// and fully opaque, and only its offset moves; nothing fades or squeezes.
func TestSlideKeepsTheCardOpaqueAndFullSize(t *testing.T) {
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
// its own opaque surface, compact height, screen-facing rounding and a square,
// borderless bar-side edge; its text never sits on the wallpaper.
func TestPromptCardIsOpaqueAndAttached(t *testing.T) {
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
		t.Fatalf("prompt surface = %#x, want #181818", got)
	}
	if got := alphaAt(canvas, 100, promptTop-4); got != 0 {
		t.Fatalf("pixel above the prompt alpha = %d, want 0", got)
	}
	if got := alphaAt(canvas, 0, promptTop); got != 0 {
		t.Fatalf("screen-facing prompt corner alpha = %d, want rounding", got)
	}
	if got := alphaAt(canvas, 0, 299); got != 0xff {
		t.Fatalf("bar-side prompt corner alpha = %d, want square and opaque", got)
	}
}

func TestPagePlateTweensWithoutMovingTheContent(t *testing.T) {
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
