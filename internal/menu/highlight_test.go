package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func canvasColour(canvas *render.Canvas, x, y int32) (byte, byte, byte) {
	off := y*canvas.Stride + x*4
	return canvas.Pix[off+2], canvas.Pix[off+1], canvas.Pix[off+0]
}

// TestCurrentRowUsesHoverNotAPersistentBand: the current row is not a special
// block. At rest it is the card surface and only the shared check marks it; the
// normal row hover is the only fill, for every menu.
func TestCurrentRowUsesHoverNotAPersistentBand(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	m.hover = -1
	m.items = []Item{{
		ID:      "current",
		Label:   "current",
		Suffix:  "\uf00c",
		Current: true,
		Inset:   true,
		Height:  theme.MenuDetailRowHeight,
	}}
	m.height = m.clampedCardHeightLocked(Header{}, m.items)
	m.publishDrawStateLocked()

	canvas := drawTestCard(m)
	// The row starts after the 1 px border and 12 px card padding; x=5 is
	// inside the row but left of the 12 px text indent.
	sampleX := int32(5)
	sampleY := theme.MenuBorderWidth + theme.MenuPadding + theme.MenuDetailRowHeight/2
	if sampleY >= canvas.H {
		t.Fatalf("sample y=%d outside the %d px card", sampleY, canvas.H)
	}
	r, g, b := canvasColour(canvas, sampleX, sampleY)
	if r != theme.MenuBackground.R || g != theme.MenuBackground.G || b != theme.MenuBackground.B {
		t.Fatalf("current row at rest = #%02x%02x%02x, want the card surface #%02x%02x%02x",
			r, g, b, theme.MenuBackground.R, theme.MenuBackground.G, theme.MenuBackground.B)
	}

	m.hover = 0
	m.publishDrawStateLocked()
	hovered := drawTestCard(m)
	r, g, b = canvasColour(hovered, sampleX, sampleY)
	if r != theme.MenuHoverBackground.R || g != theme.MenuHoverBackground.G || b != theme.MenuHoverBackground.B {
		t.Fatalf("current row hover = #%02x%02x%02x, want #%02x%02x%02x",
			r, g, b, theme.MenuHoverBackground.R, theme.MenuHoverBackground.G, theme.MenuHoverBackground.B)
	}
}

// TestSliderIsASixPixelTrackWithoutAThumb: the audio level control is the
// simple bar the owner asked for: a 6 px track and fill, no circular knob.
func TestSliderIsASixPixelTrackWithoutAThumb(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	m.hover = -1
	item := Item{ID: "level", Slider: true, Level: 50, Height: theme.VolumeLevelRowHeight}
	m.items = []Item{item}
	m.height = m.clampedCardHeightLocked(Header{}, m.items)
	m.publishDrawStateLocked()

	canvas := drawTestCard(m)
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, m.trailingWidth(item), m.iconColumn, sliderIndent(item))
	rowTop := theme.MenuBorderWidth + theme.MenuPadding
	trackHeight := theme.MenuSliderTrackHeight
	trackY := rowTop + (theme.VolumeLevelRowHeight-trackHeight)/2
	fillEnd := trackX + trackWidth*50/100

	surface := func(x, y int32) bool {
		r, g, b := canvasColour(canvas, x, y)
		return r == theme.MenuBackground.R && g == theme.MenuBackground.G && b == theme.MenuBackground.B
	}
	// Above the track, a thumb would paint the fill colour; without one the
	// pixel is the card surface.
	if !surface(fillEnd, trackY-4) {
		t.Fatalf("pixel above the fill is not the card surface: the slider has a thumb")
	}
	// The track is exactly 6 px tall: the next row is the card surface.
	if !surface(trackX+trackWidth-4, trackY+trackHeight) {
		t.Fatalf("pixel below the track is not the card surface: the track is taller than %d px", trackHeight)
	}
}
