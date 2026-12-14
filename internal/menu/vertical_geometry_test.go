package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// TestCardGeometryHorizontalRegression pins the horizontal placement and
// margins byte-for-byte against the pre-side-bar behaviour: the card still
// attaches to the bar's inner edge and keeps its layout-section x.
func TestCardGeometryHorizontalRegression(t *testing.T) {
	const (
		screenW = 1920
		screenH = 1080
		surface = 460
		cardH   = 200
		offset  = 36
	)
	tests := []struct {
		name        string
		position    theme.BarPosition
		anchor      Anchor
		anchorLeft  int32
		wantAnchor  uint32
		wantTop     int32
		wantBottom  int32
		wantLeft    int32
		wantCard    rect
		wantScreen  rect
		wantBorders cardBorders
	}{
		{
			name: "top left", position: theme.BarTop, anchor: AnchorLeft,
			wantAnchor: wl.AnchorTop | wl.AnchorLeft, wantTop: offset,
			wantCard:    rect{x: 0, y: 0, w: surface, h: cardH},
			wantScreen:  rect{x: 0, y: offset, w: surface, h: cardH},
			wantBorders: cardBorders{top: false, right: true, bottom: true, left: false},
		},
		{
			name: "top centered", position: theme.BarTop, anchor: AnchorCenter,
			wantAnchor: wl.AnchorTop | wl.AnchorLeft, wantTop: offset, wantLeft: 730,
			wantCard:    rect{x: 0, y: 0, w: surface, h: cardH},
			wantScreen:  rect{x: 730, y: offset, w: surface, h: cardH},
			wantBorders: cardBorders{top: false, right: true, bottom: true, left: true},
		},
		{
			name: "top right", position: theme.BarTop, anchor: AnchorRight,
			wantAnchor: wl.AnchorTop | wl.AnchorLeft, wantTop: offset, wantLeft: 1460,
			wantCard:    rect{x: 0, y: 0, w: surface, h: cardH},
			wantScreen:  rect{x: 1460, y: offset, w: surface, h: cardH},
			wantBorders: cardBorders{top: false, right: false, bottom: true, left: true},
		},
		{
			name: "top anchored at a module", position: theme.BarTop, anchor: AnchorAt, anchorLeft: 700,
			wantAnchor: wl.AnchorTop | wl.AnchorLeft, wantTop: offset, wantLeft: 700,
			wantCard:    rect{x: 0, y: 0, w: surface, h: cardH},
			wantScreen:  rect{x: 700, y: offset, w: surface, h: cardH},
			wantBorders: cardBorders{top: false, right: true, bottom: true, left: true},
		},
		{
			name: "bottom left", position: theme.BarBottom, anchor: AnchorLeft,
			wantAnchor: wl.AnchorBottom | wl.AnchorLeft, wantBottom: offset,
			wantCard:    rect{x: 0, y: 0, w: surface, h: cardH},
			wantScreen:  rect{x: 0, y: screenH - offset - cardH, w: surface, h: cardH},
			wantBorders: cardBorders{top: true, right: true, bottom: false, left: false},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			surfaceH := test.wantCard.y + cardH
			geo := cardGeometryFor(cardGeometryInput{
				Position: test.position, Offset: offset,
				Anchor: test.anchor, AnchorLeft: test.anchorLeft,
				ScreenW: screenW, ScreenH: screenH,
				SurfaceW: surface, SurfaceH: surfaceH,
				CardW: surface, CardH: cardH,
			})
			if geo.LayerAnchor != test.wantAnchor {
				t.Fatalf("layer anchor = %#x, want %#x", geo.LayerAnchor, test.wantAnchor)
			}
			if geo.Edge != test.position {
				t.Fatalf("attached edge = %v, want %v", geo.Edge, test.position)
			}
			if geo.MarginTop != test.wantTop || geo.MarginBottom != test.wantBottom || geo.MarginLeft != test.wantLeft {
				t.Fatalf("margins = (%d, %d, %d), want top %d bottom %d left %d",
					geo.MarginTop, geo.MarginBottom, geo.MarginLeft, test.wantTop, test.wantBottom, test.wantLeft)
			}
			if geo.Card != test.wantCard {
				t.Fatalf("card = %+v, want %+v", geo.Card, test.wantCard)
			}
			if geo.Screen != test.wantScreen {
				t.Fatalf("screen = %+v, want %+v", geo.Screen, test.wantScreen)
			}
			if geo.Borders != test.wantBorders {
				t.Fatalf("borders = %+v, want %+v", geo.Borders, test.wantBorders)
			}
		})
	}
}

// TestCardGeometrySideBarPlacement covers both side bars: flush attachment at
// the bar's inner edge, midpoint centring, lane fallbacks, clamping at the
// first and last modules, and a retained larger surface after a page swap.
func TestCardGeometrySideBarPlacement(t *testing.T) {
	const (
		screenW = 1920
		screenH = 1080
		surface = 460
		cardW   = 460
		cardH   = 200
		offset  = 36
	)
	tests := []struct {
		name        string
		position    theme.BarPosition
		anchor      Anchor
		hasY        bool
		y           int32
		cardW       int32
		surfaceW    int32
		cardH       int32
		offset      int32
		wantTop     int32
		wantLeft    int32
		wantRight   int32
		wantCardX   int32
		wantScreenX int32
		wantFlushT  bool
		wantFlushB  bool
	}{
		{"left top lane", theme.BarLeft, AnchorLeft, false, 0, cardW, surface, cardH, offset, 0, offset, 0, 0, offset, true, false},
		{"left middle lane", theme.BarLeft, AnchorCenter, false, 0, cardW, surface, cardH, offset, 440, offset, 0, 0, offset, false, false},
		{"left bottom lane", theme.BarLeft, AnchorRight, false, 0, cardW, surface, cardH, offset, 880, offset, 0, 0, offset, false, true},
		{"left first module clamps", theme.BarLeft, AnchorCenter, true, 100, cardW, surface, cardH, offset, 0, offset, 0, 0, offset, true, false},
		{"left middle module centres", theme.BarLeft, AnchorCenter, true, 540, cardW, surface, cardH, offset, 440, offset, 0, 0, offset, false, false},
		{"left last module clamps", theme.BarLeft, AnchorCenter, true, 1000, cardW, surface, cardH, offset, 880, offset, 0, 0, offset, false, true},
		{"left margin 30", theme.BarLeft, AnchorCenter, false, 0, cardW, surface, cardH, offset + 30, 440, offset + 30, 0, 0, offset + 30, false, false},
		{"right middle lane", theme.BarRight, AnchorCenter, false, 0, cardW, surface, cardH, offset, 440, 0, offset, 0, screenW - offset - cardW, false, false},
		{"right first module clamps", theme.BarRight, AnchorCenter, true, 100, cardW, surface, cardH, offset, 0, 0, offset, 0, screenW - offset - cardW, true, false},
		{"right retained surface", theme.BarRight, AnchorCenter, false, 0, 400, surface, cardH, offset, 440, 0, offset, 60, screenW - offset - 400, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			surfaceH := test.cardH + 200
			geo := cardGeometryFor(cardGeometryInput{
				Position: test.position, Offset: test.offset,
				Anchor: test.anchor, AnchorY: test.y, HasAnchorY: test.hasY,
				ScreenW: screenW, ScreenH: screenH,
				SurfaceW: test.surfaceW, SurfaceH: surfaceH,
				CardW: test.cardW, CardH: test.cardH,
			})
			if geo.MarginTop != test.wantTop {
				t.Fatalf("top margin = %d, want %d", geo.MarginTop, test.wantTop)
			}
			if geo.Edge != test.position {
				t.Fatalf("attached edge = %v, want %v", geo.Edge, test.position)
			}
			if geo.MarginLeft != test.wantLeft || geo.MarginRight != test.wantRight {
				t.Fatalf("side margins = left %d right %d, want left %d right %d",
					geo.MarginLeft, geo.MarginRight, test.wantLeft, test.wantRight)
			}
			if geo.Card.x != test.wantCardX || geo.Card.y != 0 {
				t.Fatalf("card = %+v, want x=%d y=0", geo.Card, test.wantCardX)
			}
			if geo.Screen.x != test.wantScreenX || geo.Screen.y != test.wantTop {
				t.Fatalf("screen = (%d, %d), want (%d, %d)",
					geo.Screen.x, geo.Screen.y, test.wantScreenX, test.wantTop)
			}
			if geo.FlushTop != test.wantFlushT || geo.FlushBottom != test.wantFlushB {
				t.Fatalf("flush top/bottom = %v/%v, want %v/%v",
					geo.FlushTop, geo.FlushBottom, test.wantFlushT, test.wantFlushB)
			}
			attached := geo.Borders.left
			free := geo.Borders.right
			if test.position == theme.BarRight {
				attached, free = geo.Borders.right, geo.Borders.left
			}
			if attached {
				t.Fatalf("attached side kept a border: %+v", geo.Borders)
			}
			if !free {
				t.Fatalf("free side lost its border: %+v", geo.Borders)
			}
			if geo.Borders.top != !test.wantFlushT || geo.Borders.bottom != !test.wantFlushB {
				t.Fatalf("vertical borders = %+v, want top %v bottom %v",
					geo.Borders, !test.wantFlushT, !test.wantFlushB)
			}
		})
	}
}

// TestCardGeometryOversizedSideCardClampsTop keeps a card taller than the
// output anchored at its top instead of pushing it off screen.
func TestCardGeometryOversizedSideCardClampsTop(t *testing.T) {
	geo := cardGeometryFor(cardGeometryInput{
		Position: theme.BarLeft, Offset: 36, Anchor: AnchorCenter,
		AnchorY: 540, HasAnchorY: true,
		ScreenW: 1920, ScreenH: 1080,
		SurfaceW: 460, SurfaceH: 1400, CardW: 460, CardH: 1400,
	})
	if geo.MarginTop != 0 || geo.Screen.y != 0 {
		t.Fatalf("oversized card top = %d (screen %d), want 0", geo.MarginTop, geo.Screen.y)
	}
	if !geo.FlushTop || !geo.FlushBottom {
		t.Fatalf("oversized card flush flags = %v/%v, want both", geo.FlushTop, geo.FlushBottom)
	}
}

// TestVerticalCardTopAndLanes pins the clamp formula used by the catcher and
// the geometry helper.
func TestVerticalCardTopAndLanes(t *testing.T) {
	tests := []struct {
		name   string
		anchor Anchor
		hasY   bool
		y      int32
		want   int32
	}{
		{"top lane", AnchorLeft, false, 0, 0},
		{"middle lane", AnchorCenter, false, 0, 440},
		{"bottom lane", AnchorRight, false, 0, 880},
		{"first module", AnchorCenter, true, 0, 0},
		{"middle module", AnchorCenter, true, 540, 440},
		{"last module", AnchorCenter, true, 1080, 880},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := verticalCardTop(1080, 200, test.anchor, test.y, test.hasY); got != test.want {
				t.Fatalf("verticalCardTop = %d, want %d", got, test.want)
			}
		})
	}
}

// TestSlideDeltaTwoAxes pins the displacement table for all four edges at the
// first, middle and settled frame.
func TestSlideDeltaTwoAxes(t *testing.T) {
	tests := []struct {
		position theme.BarPosition
		progress float64
		wantDX   int32
		wantDY   int32
	}{
		{theme.BarTop, 0, 0, -299},
		{theme.BarTop, 0.5, 0, -150},
		{theme.BarTop, 1, 0, 0},
		{theme.BarBottom, 0, 0, 299},
		{theme.BarBottom, 0.5, 0, 150},
		{theme.BarBottom, 1, 0, 0},
		{theme.BarLeft, 0, -399, 0},
		{theme.BarLeft, 0.5, -200, 0},
		{theme.BarLeft, 1, 0, 0},
		{theme.BarRight, 0, 399, 0},
		{theme.BarRight, 0.5, 200, 0},
		{theme.BarRight, 1, 0, 0},
	}
	for _, test := range tests {
		dx, dy := slideDelta(test.progress, test.position, 400, 300)
		if dx != test.wantDX || dy != test.wantDY {
			t.Fatalf("%v progress %v = (%d, %d), want (%d, %d)",
				test.position, test.progress, dx, dy, test.wantDX, test.wantDY)
		}
	}
}

// TestCardRectsSlideOnBothAxes covers the painted card rectangle itself, which
// the blur path reuses.
func TestCardRectsSlideOnBothAxes(t *testing.T) {
	m := &Menu{}
	for _, test := range []struct {
		position theme.BarPosition
		anchor   Anchor
		progress float64
		want     rect
	}{
		{theme.BarLeft, AnchorCenter, 0.5, rect{x: -100, y: 0, w: 200, h: 120}},
		{theme.BarRight, AnchorCenter, 0.5, rect{x: 100, y: 0, w: 200, h: 120}},
		{theme.BarLeft, AnchorCenter, 1, rect{x: 0, y: 0, w: 200, h: 120}},
		{theme.BarRight, AnchorCenter, 1, rect{x: 0, y: 0, w: 200, h: 120}},
	} {
		state := &drawState{cardWidth: 200, cardHeight: 120, position: test.position, anchor: test.anchor}
		got, _, ok := m.cardRects(state, 200, 120, 1, test.progress)
		if !ok || got != test.want {
			t.Fatalf("%v progress %v card = %+v ok=%v, want %+v",
				test.position, test.progress, got, ok, test.want)
		}
	}
}

// TestInputRectFollowsSideBar keeps the interactive rectangle on the card after
// a page swap leaves a larger surface on the screen-facing side.
func TestInputRectFollowsSideBar(t *testing.T) {
	for _, test := range []struct {
		name  string
		pos   theme.BarPosition
		wantX int32
		wantY int32
	}{
		{"left bar", theme.BarLeft, 0, 0},
		{"right bar", theme.BarRight, 100, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, test.pos, 200, 120)
			m.surfaceW, m.surfaceH = 300, 220
			m.cardWidth, m.height = 200, 100
			x, y, width, height := m.inputRectLocked()
			if x != test.wantX || y != test.wantY || width != 200 || height != 100 {
				t.Fatalf("input rect = (%d, %d, %d, %d), want (%d, %d, 200, 100)",
					x, y, width, height, test.wantX, test.wantY)
			}
		})
	}
}

// TestCardTopFollowsSideBar covers the catcher's screen-Y fallback.
func TestCardTopFollowsSideBar(t *testing.T) {
	m := &Menu{placement: theme.BarPlacement{Position: theme.BarLeft}, anchor: AnchorCenter}
	if got := m.cardTopLocked(1080, 200); got != 440 {
		t.Fatalf("middle lane top = %d, want 440", got)
	}
	m.SetAnchorPoint(100)
	if got := m.cardTopLocked(1080, 200); got != 0 {
		t.Fatalf("first module top = %d, want the clamped 0", got)
	}
	m.SetAnchorPoint(1000)
	if got := m.cardTopLocked(1080, 200); got != 880 {
		t.Fatalf("last module top = %d, want 880", got)
	}
	m.SetAnchor(AnchorRight)
	if m.hasAnchorY {
		t.Fatal("SetAnchor did not clear the module midpoint")
	}
}

// TestCardCornerRadiiFourEdges pins the TL/TR/BR/BL order for every attached
// edge and for a card additionally clamped flush to a monitor edge.
func TestCardCornerRadiiFourEdges(t *testing.T) {
	theme.SetBorderRadius(16)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	free := cardBorders{top: true, right: true, bottom: true, left: true}
	tests := []struct {
		name    string
		borders cardBorders
		want    [4]int32
	}{
		{"top bar", cardBorders{top: false, right: true, bottom: true, left: true}, [4]int32{0, 0, 16, 16}},
		{"bottom bar", cardBorders{top: true, right: true, bottom: false, left: true}, [4]int32{16, 16, 0, 0}},
		{"left bar", cardBorders{top: true, right: true, bottom: true, left: false}, [4]int32{0, 16, 16, 0}},
		{"right bar", cardBorders{top: true, right: false, bottom: true, left: true}, [4]int32{16, 0, 0, 16}},
		{"left bar clamped top", cardBorders{top: false, right: true, bottom: true, left: false}, [4]int32{0, 0, 16, 0}},
		{"left bar clamped bottom", cardBorders{top: true, right: true, bottom: false, left: false}, [4]int32{0, 16, 0, 0}},
		{"free card", free, [4]int32{16, 16, 16, 16}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tl, tr, br, bl := cardCornerRadii(test.borders, 1)
			got := [4]int32{tl, tr, br, bl}
			if got != test.want {
				t.Fatalf("radii = %v, want %v", got, test.want)
			}
		})
	}
}

// TestSideBarDrawDropsTheAttachedBorder covers the paint path, not only the
// helper: the bar-side edge stays a clean card surface and the other side keeps
// its hairline.
func TestSideBarDrawDropsTheAttachedBorder(t *testing.T) {
	for _, test := range []struct {
		name      string
		position  theme.BarPosition
		attachedX int32
		freeX     int32
	}{
		{"left bar", theme.BarLeft, 0, 199},
		{"right bar", theme.BarRight, 199, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, test.position, 200, 120)
			canvas := drawSlideTest(m, 200, 120)
			if got := redAt(canvas, test.attachedX, 60); got != theme.MenuBackground.R {
				t.Fatalf("attached edge = %#x, want the card surface", got)
			}
			if got := redAt(canvas, test.freeX, 60); got != theme.MenuDivider.R {
				t.Fatalf("free edge = %#x, want the hairline", got)
			}
			if got := alphaAt(canvas, test.attachedX, 60); got != 0xff {
				t.Fatalf("attached edge alpha = %d, want opaque", got)
			}
		})
	}
}

// TestCatcherInputExcludesVerticalBarStrip keeps the bar clickable while a side
// card is open. Horizontal bars keep their existing top/bottom exclusion.
func TestCatcherInputExcludesVerticalBarStrip(t *testing.T) {
	const (
		screenW = 1920
		screenH = 1080
	)
	for _, test := range []struct {
		name                     string
		top, right, bottom, left int32
		want                     []wl.InputRect
	}{
		{"left bar", 0, 0, 0, 36, []wl.InputRect{{X: 36, Y: 0, Width: screenW - 36, Height: screenH}}},
		{"left bar with margin", 0, 0, 0, 66, []wl.InputRect{{X: 66, Y: 0, Width: screenW - 66, Height: screenH}}},
		{"right bar", 0, 36, 0, 0, []wl.InputRect{{X: 0, Y: 0, Width: screenW - 36, Height: screenH}}},
		{"right bar with margin", 0, 66, 0, 0, []wl.InputRect{{X: 0, Y: 0, Width: screenW - 66, Height: screenH}}},
		{"top bar keeps its exclusion", 28, 0, 0, 0, nil},
		{"bottom bar keeps its exclusion", 0, 0, 28, 0, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := catcherInputRects(screenW, screenH, test.top, test.right, test.bottom, test.left)
			if len(got) != len(test.want) {
				t.Fatalf("catcher rects = %+v, want %+v", got, test.want)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Fatalf("catcher rect %d = %+v, want %+v", i, got[i], test.want[i])
				}
			}
		})
	}
}

// TestBarOffsetsFourEdges checks the menu wrapper feeding the catcher.
func TestBarOffsetsFourEdges(t *testing.T) {
	for _, test := range []struct {
		name                     string
		placement                theme.BarPlacement
		top, right, bottom, left int32
	}{
		{"left bar", theme.BarPlacement{Position: theme.BarLeft}, 0, 0, 0, theme.BarVerticalWidth},
		{"right bar margin", theme.BarPlacement{Position: theme.BarRight, Margin: 30}, 0, theme.BarVerticalWidth + 30, 0, 0},
		{"top bar", theme.BarPlacement{Position: theme.BarTop, Height: 28}, 28, 0, 0, 0},
		{"bottom bar", theme.BarPlacement{Position: theme.BarBottom, Height: 28}, 0, 0, 28, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := &Menu{placement: test.placement}
			gotTop, gotRight, gotBottom, gotLeft := m.barOffsets()
			if gotTop != test.top || gotRight != test.right || gotBottom != test.bottom || gotLeft != test.left {
				t.Fatalf("barOffsets = (%d, %d, %d, %d), want (%d, %d, %d, %d)",
					gotTop, gotRight, gotBottom, gotLeft, test.top, test.right, test.bottom, test.left)
			}
		})
	}
}

// TestHorizontalSlideClickOutsideCardIgnored verifies that during a side-bar
// X-axis slide, clicks in the transparent unrevealed half of the surface do not
// hit menu items while clicks inside the revealed portion still hit.
func TestHorizontalSlideClickOutsideCardIgnored(t *testing.T) {
	m := slideTestMenu(t, theme.BarLeft, 200, 120)
	m.items = []Item{{Label: "first"}, {Label: "second"}}
	m.height = m.clampedCardHeightLocked(Header{}, m.items)
	m.surfaceH = m.height
	// Simulate mid-slide where only the left half of the 200 px card is revealed:
	// card.x = -100, card.w = 200 -> revealed x in [0, 100), unrevealed [100, 200).
	m.progress.Store(500)

	rowY := m.cardRectLocked().y + m.contentTopLocked() + theme.MenuRowHeight/2
	if _, ok := m.itemAtLocked(150, rowY); ok {
		t.Fatal("click in unrevealed X area during horizontal slide hit an item")
	}
	item, ok := m.itemAtLocked(50, rowY)
	if !ok || item.Label != "first" {
		t.Fatalf("click inside revealed X area = (%+v, %v), want first item", item, ok)
	}
}
