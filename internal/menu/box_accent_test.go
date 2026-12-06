package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBoxAccentDrawsSidebarRailWithoutOutline(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 260, 200)
	m.items = []Item{
		{Spacer: true, Height: 6, Box: true, BoxStart: true, BoxAccent: true},
		{Box: true, Height: 36, Label: "connected"},
		{Spacer: true, Height: 6, Box: true, BoxEnd: true},
	}
	m.hover = -1
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 260, 200)

	card := m.cardRectLocked()
	boxX := card.x + m.boxInsetValue()
	boxY := card.y + m.contentTopLocked()
	boxW := card.w - 2*m.boxInsetValue()
	fill := glassOver(theme.MenuBoxFill, theme.MenuBackground)

	if got := redAt(canvas, boxX+1, boxY+10); got != theme.ActiveGreen.R {
		t.Fatalf("left accent red = %#x, want ActiveGreen %#x", got, theme.ActiveGreen.R)
	}
	if got := redAt(canvas, boxX+2, boxY+10); got == theme.ActiveGreen.R {
		t.Fatalf("accent rail is wider than 2 px at boxX+2")
	}
	if got := redAt(canvas, boxX+20, boxY+10); got != fill.R {
		t.Fatalf("accent block fill red = %#x, want frosted fill %#x", got, fill.R)
	}
	// No four-sided outline: the top, right and bottom edges are the fill, not
	// the divider hairline.
	for _, point := range [][2]int32{
		{boxX + 20, boxY},
		{boxX + boxW - 1, boxY + 10},
		{boxX + 20, boxY + 47},
	} {
		if got := redAt(canvas, point[0], point[1]); got == theme.MenuDivider.R {
			t.Fatalf("accent block edge at %v still draws the divider outline", point)
		}
	}
}

func TestBoxAccentRailClipsRoundedCornersAt1xAnd2x(t *testing.T) {
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	for _, scale := range []int32{1, 2} {
		m := slideTestMenu(t, theme.BarBottom, 260, 200)
		m.scale = scale
		m.items = []Item{
			{Spacer: true, Height: 6, Box: true, BoxStart: true, BoxAccent: true},
			{Box: true, Height: 36, Label: "connected"},
			{Spacer: true, Height: 6, Box: true, BoxEnd: true},
		}
		m.hover = -1
		m.height = 200
		m.surfaceH = 200
		m.publishDrawStateLocked()
		width, height := int32(260)*scale, int32(200)*scale
		canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
		m.draw(canvas.Pix, width, height, canvas.Stride, scale)

		card := m.cardRectLocked()
		boxX := card.x*scale + m.boxInsetValue()*scale
		boxY := (card.y + m.contentTopLocked()) * scale
		radius := theme.MenuPanelRadiusValue() * scale
		if got := redAt(canvas, boxX, boxY); got == theme.ActiveGreen.R {
			t.Fatalf("scale %d accent bled into the rounded top-left corner", scale)
		}
		if got := redAt(canvas, boxX, boxY+radius+2); got != theme.ActiveGreen.R {
			t.Fatalf("scale %d straight rail red = %#x, want ActiveGreen", scale, got)
		}
		if got := redAt(canvas, boxX+2*scale, boxY+radius+2); got == theme.ActiveGreen.R {
			t.Fatalf("scale %d rail is wider than 2 px", scale)
		}
	}
}
