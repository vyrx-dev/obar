package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBoxAccentDrawsNeutralSurfaceWithoutRailOrOutline(t *testing.T) {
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
	fill := glassOver(theme.MenuBoxActiveFill, theme.MenuBackground)

	// One calm neutral wash across the whole block, with no green rail on the
	// left edge: the strip that used to be ActiveGreen now carries the surface.
	for _, x := range []int32{boxX + 1, boxX + 2, boxX + 20, boxX + boxW - 2} {
		got := redAt(canvas, x, boxY+10)
		if got == theme.ActiveGreen.R {
			t.Fatalf("accent block x=%d still paints the ActiveGreen rail", x)
		}
		if got != fill.R {
			t.Fatalf("accent block x=%d red = %#x, want the neutral active fill %#x", x, got, fill.R)
		}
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

func TestBoxAccentRoundedCornersStayNeutralAt1xAnd2x(t *testing.T) {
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
		// The cut corner keeps the card surface; the straight edge below it is
		// the neutral wash, never the old green rail.
		if got := redAt(canvas, boxX, boxY); got == theme.ActiveGreen.R {
			t.Fatalf("scale %d accent bled into the rounded top-left corner", scale)
		}
		fill := glassOver(theme.MenuBoxActiveFill, theme.MenuBackground)
		if got := redAt(canvas, boxX, boxY+radius+2); got != fill.R {
			t.Fatalf("scale %d straight edge red = %#x, want the neutral active fill %#x", scale, got, fill.R)
		}
		if got := redAt(canvas, boxX+2*scale, boxY+radius+2); got != fill.R {
			t.Fatalf("scale %d edge x=+%d red = %#x, want no rail", scale, 2*scale, got)
		}
	}
}
