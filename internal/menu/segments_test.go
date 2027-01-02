package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func segmentTestMenu(t *testing.T, segments []Segment, height int32) *Menu {
	t.Helper()
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 260, 200)
	m.items = []Item{{Segments: segments, Height: height}}
	m.hover = -1
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	return m
}

type segmentGeometry struct {
	card                   rect
	boxX, boxY, boxW, boxH int32
	innerX, innerY         int32
	innerW, innerH         int32
	lefts, rights          []int32
}

func segmentTestGeometry(m *Menu, count int, height int32) segmentGeometry {
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	boxX := card.x + m.boxInsetValue()
	boxW := card.w - 2*m.boxInsetValue()
	innerX, innerY, innerW, innerH := segmentInnerRect(card, top, height,
		m.boxInsetValue(), theme.MenuBorderWidth, count)
	geometry := segmentGeometry{
		card: card, boxX: boxX, boxY: top, boxW: boxW, boxH: height,
		innerX: innerX, innerY: innerY, innerW: innerW, innerH: innerH,
	}
	for index := 0; index < count; index++ {
		left, right := segmentCellSpan(innerX, innerW, index, count)
		geometry.lefts = append(geometry.lefts, left)
		geometry.rights = append(geometry.rights, right)
	}
	return geometry
}

func TestSegmentsDrawActiveInactiveAndHover(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	// The active lift is a quiet monochrome silver wash anchored to
	// AccentSurface, not an opaque selection fill.
	if got, want := theme.MenuSegmentActiveFill, (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x1a}); got != want {
		t.Fatalf("MenuSegmentActiveFill = %v, want %v", got, want)
	}
	if theme.MenuSegmentActiveFill != theme.AccentSurface {
		t.Fatalf("MenuSegmentActiveFill = %v, want AccentSurface %v", theme.MenuSegmentActiveFill, theme.AccentSurface)
	}

	segments := []Segment{
		{ID: "active", Label: "active", Active: true},
		{ID: "idle", Label: "idle"},
	}
	m := segmentTestMenu(t, segments, 36)
	geometry := segmentTestGeometry(m, len(segments), 36)
	canvas := drawSlideTest(m, 260, 200)

	// Every cell starts as the frosted container wash over the card surface.
	idle := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	active := glassOver(theme.MenuSegmentActiveFill, idle)
	if active.R != active.G || active.G != active.B || active.R <= idle.R {
		t.Fatalf("active segment fill %v is not a neutral lift above idle %v", active, idle)
	}

	pixelY := geometry.innerY + 3
	activeX := geometry.lefts[0] + 6
	idleX := geometry.lefts[1] + 6
	activeCentre := (geometry.lefts[0] + geometry.rights[0]) / 2
	idleCentre := (geometry.lefts[1] + geometry.rights[1]) / 2
	if got := canvasPixel(canvas, activeX, pixelY); got != active {
		t.Fatalf("active segment pixel = %v, want the AccentSurface lift %v", got, active)
	}
	if active == theme.MenuSelectedBackground {
		t.Fatal("active segment must not reuse the opaque dark selection fill")
	}
	if got := canvasPixel(canvas, idleX, pixelY); got != idle {
		t.Fatalf("idle segment pixel = %v, want the frosted box fill %v", got, idle)
	}
	if got := redAt(canvas, geometry.rights[0], pixelY); got != theme.MenuDivider.R {
		t.Fatalf("segment divider red = %#x, want the 1 px divider", got)
	}

	// The active cell keeps the same clean fill down to the bottom edge with no
	// 2 px rail; the inactive cell stays free of it too.
	bottomY := geometry.innerY + geometry.innerH - 1
	for _, y := range []int32{pixelY, geometry.innerY + geometry.innerH/2, bottomY} {
		if got := canvasPixel(canvas, activeX, y); got != active {
			t.Fatalf("active segment row %d = %v, want the clean sage fill %v", y, got, active)
		}
		if got := redAt(canvas, activeCentre, y); got == theme.MenuForeground.R && y == bottomY {
			t.Fatalf("active segment bottom row %d drew a neutral rail", y)
		}
	}
	for row := bottomY - 1; row <= bottomY; row++ {
		if got := canvasPixel(canvas, activeX, row); got != active {
			t.Fatalf("active segment bottom row %d = %v, want no separate rail", row, got)
		}
	}
	if got := canvasPixel(canvas, idleX, bottomY); got != idle {
		t.Fatalf("inactive segment bottom = %v, want no accent or rail", got)
	}

	// The row is not a normal hover/selection row; only the segment cell reacts.
	if got := m.hoverIndexAtLocked(idleCentre, geometry.innerY+3); got != -1 {
		t.Fatalf("segment row hover index = %d, want -1", got)
	}
	m.handleHover(idleCentre, geometry.innerY+3, true)
	if m.segmentHoverRow != 1 || m.segmentHover != 2 {
		t.Fatalf("segment hover = row %d cell %d, want row 1 cell 2", m.segmentHoverRow, m.segmentHover)
	}
	canvas = drawSlideTest(m, 260, 200)
	// Hover is foreground-only: the cell keeps the same frosted fill and the
	// label steps up to the brightest neutral.
	if got := canvasPixel(canvas, idleX, pixelY); got != idle {
		t.Fatalf("hovered segment fill = %v, want the resting %v", got, idle)
	}
	hoverLabel := false
	for y := geometry.innerY; y < geometry.innerY+geometry.innerH; y++ {
		for x := geometry.lefts[1]; x < geometry.rights[1]; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset+2] == theme.MenuHoverForeground.R &&
				canvas.Pix[offset+1] == theme.MenuHoverForeground.G &&
				canvas.Pix[offset] == theme.MenuHoverForeground.B {
				hoverLabel = true
			}
		}
	}
	if !hoverLabel {
		t.Fatal("the hovered segment did not brighten its label")
	}

	m.handleHover(idleCentre, 199, false)
	if m.segmentHoverRow != 0 || m.segmentHover != 0 {
		t.Fatalf("segment hover after leaving = %d/%d, want 0/0", m.segmentHoverRow, m.segmentHover)
	}
}

// TestSegmentsFillAndNoRailPreserveDividerAtBothScales checks the sage fill is
// clean edge to edge at 1x and 2x with no 2 px bottom rail, and the 1 px
// divider column between cells is never overwritten.
func TestSegmentsFillAndNoRailPreserveDividerAtBothScales(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	for _, test := range []struct {
		name  string
		scale int32
	}{
		{"scale1", 1},
		{"scale2", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			opaqueSurface(t)
			m := slideTestMenu(t, theme.BarBottom, 260, 200)
			m.scale = test.scale
			m.items = []Item{{
				Segments: []Segment{
					{ID: "active", Label: "active", Active: true},
					{ID: "idle", Label: "idle"},
				},
				Height: 36,
			}}
			m.hover = -1
			m.height = 200
			m.surfaceH = 200
			m.publishDrawStateLocked()
			width, height := int32(260)*test.scale, int32(200)*test.scale
			canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
			m.draw(canvas.Pix, width, height, canvas.Stride, test.scale)

			card := m.cardRectLocked()
			top := card.y + m.contentTopLocked()
			physical := rect{x: card.x * test.scale, y: card.y * test.scale, w: card.w * test.scale, h: card.h * test.scale}
			innerX, innerY, innerW, innerH := segmentInnerRect(physical, top*test.scale, 36*test.scale,
				m.boxInsetValue()*test.scale, theme.MenuBorderWidth*test.scale, 2)
			left, right := segmentCellSpan(innerX, innerW, 0, 2)
			fillX := left + 6*test.scale
			idle := glassOver(theme.MenuBoxFill, theme.MenuBackground)
			active := glassOver(theme.MenuSegmentActiveFill, idle)

			lastY := innerY + innerH - 1
			for _, y := range []int32{innerY + 2*test.scale, innerY + innerH/2, lastY} {
				if got := canvasPixel(canvas, fillX, y); got != active {
					t.Fatalf("active fill at row %d = %v, want %v", y, got, active)
				}
				for column := int32(0); column < theme.MenuBorderWidth*test.scale; column++ {
					if got := canvasPixel(canvas, right+column, y); got != theme.MenuDivider {
						t.Fatalf("divider column %d at row %d = %v, want %v", column, y, got, theme.MenuDivider)
					}
				}
			}
			for row := int32(0); row < 2*test.scale; row++ {
				y := lastY - row
				if got := canvasPixel(canvas, fillX, y); got != active {
					t.Fatalf("bottom row %d = %v, want the same clean fill %v", row, got, active)
				}
				if got := redAt(canvas, fillX, y); got == theme.MenuForeground.R {
					t.Fatalf("bottom row %d drew a neutral rail", row)
				}
			}
		})
	}
}

// TestSegmentsActiveFillClipsRoundedCorners: the active sage fill follows the
// cell's rounded shape, so it never fills a clipped corner, and it still
// extends cleanly to the bottom edge with no rail.
func TestSegmentsActiveFillClipsRoundedCorners(t *testing.T) {
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	m := segmentTestMenu(t, []Segment{{ID: "only", Label: "only", Active: true}}, 36)
	geometry := segmentTestGeometry(m, 1, 36)
	canvas := drawSlideTest(m, 260, 200)

	idle := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	active := glassOver(theme.MenuSegmentActiveFill, idle)
	bottom := geometry.innerY + geometry.innerH - 1
	midX := (geometry.lefts[0] + geometry.rights[0]) / 2
	if got := canvasPixel(canvas, midX, bottom); got != active {
		t.Fatalf("centre bottom fill = %v, want the sage wash %v", got, active)
	}
	for _, x := range []int32{geometry.innerX, geometry.innerX + geometry.innerW - 1} {
		if got := canvasPixel(canvas, x, bottom); got == active {
			t.Fatalf("active fill bled into the rounded bottom corner at x=%d", x)
		}
	}
}

func TestSegmentsActiveFillHonoursContentFade(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	m := segmentTestMenu(t, []Segment{
		{ID: "active", Label: "active", Active: true},
		{ID: "idle", Label: "idle"},
	}, 36)
	m.content.Store(500)
	geometry := segmentTestGeometry(m, 2, 36)
	canvas := drawSlideTest(m, 260, 200)

	fade := func(c color.RGBA) color.RGBA {
		c.A = uint8(float64(c.A)*0.5 + 0.5)
		return c
	}
	base := glassOver(fade(theme.MenuBoxFill), theme.MenuBackground)
	want := glassOver(fade(theme.MenuSegmentActiveFill), base)
	fillX := geometry.lefts[0] + 6
	for _, y := range []int32{geometry.innerY + 3, geometry.innerY + geometry.innerH - 1} {
		if got := canvasPixel(canvas, fillX, y); got != want {
			t.Fatalf("half-faded active fill row %d = %v, want %v", y, got, want)
		}
	}
}

func TestSegmentsDefaultSharpAndRoundedOverride(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	m := segmentTestMenu(t, []Segment{{ID: "only", Label: "only", Active: true}}, 36)
	geometry := segmentTestGeometry(m, 1, 36)
	canvas := drawSlideTest(m, 260, 200)

	if got := alphaAt(canvas, geometry.boxX, geometry.boxY); got != 0xff {
		t.Fatalf("sharp segment corner alpha = %d, want the opaque hairline", got)
	}
	if got := redAt(canvas, geometry.boxX, geometry.boxY); got != theme.MenuDivider.R {
		t.Fatalf("sharp segment corner red = %#x, want the divider", got)
	}

	theme.SetBorderRadius(8)
	m = segmentTestMenu(t, []Segment{{ID: "only", Label: "only", Active: true}}, 36)
	geometry = segmentTestGeometry(m, 1, 36)
	canvas = drawSlideTest(m, 260, 200)
	if got := redAt(canvas, geometry.boxX, geometry.boxY); got != theme.MenuBackground.R {
		t.Fatalf("rounded segment corner red = %#x, want the card background %#x", got, theme.MenuBackground.R)
	}
}

func TestSegmentsCentersIconInk(t *testing.T) {
	large, err := render.LoadFace(theme.NerdFontPattern, 16)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	for _, icon := range []rune{'\uf06c', '\uf24e', '\uf0e4'} {
		m := segmentTestMenu(t, []Segment{{ID: "icon", Icon: icon, Active: true}}, 36)
		m.faces.Large = large
		m.publishDrawStateLocked()
		geometry := segmentTestGeometry(m, 1, 36)
		canvas := drawSlideTest(m, 260, 200)

		minX, maxX := int32(-1), int32(-1)
		minY, maxY := int32(-1), int32(-1)
		for y := geometry.innerY + borderGuard; y < geometry.innerY+geometry.innerH-borderGuard; y++ {
			for x := geometry.lefts[0] + borderGuard; x < geometry.rights[0]-borderGuard; x++ {
				offset := y*canvas.Stride + x*4
				r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
				if r != theme.MenuHoverForeground.R || g != theme.MenuHoverForeground.G || b != theme.MenuHoverForeground.B {
					continue
				}
				if minX == -1 || x < minX {
					minX = x
				}
				if maxX == -1 || x > maxX {
					maxX = x
				}
				if minY == -1 || y < minY {
					minY = y
				}
				if maxY == -1 || y > maxY {
					maxY = y
				}
			}
		}
		if minX == -1 {
			t.Fatalf("icon %U drew no ink", icon)
		}
		wantX := float64(geometry.lefts[0]+geometry.rights[0]) / 2
		wantY := float64(geometry.innerY) + float64(geometry.innerH)/2
		gotX := float64(minX+maxX+1) / 2
		gotY := float64(minY+maxY+1) / 2
		if diff := gotX - wantX; diff < -1 || diff > 1 {
			t.Fatalf("icon %U ink centre x = %.1f, want %.1f", icon, gotX, wantX)
		}
		if diff := gotY - wantY; diff < -1.5 || diff > 1.5 {
			t.Fatalf("icon %U ink centre y = %.1f, want %.1f", icon, gotY, wantY)
		}
	}
}

const borderGuard int32 = 2

func TestSegmentsClickAndDragOff(t *testing.T) {
	m := segmentTestMenu(t, []Segment{
		{ID: "one", Label: "one"},
		{ID: "two", Label: "two"},
	}, 36)
	geometry := segmentTestGeometry(m, 2, 36)
	var selected []Item
	m.onSelect = func(item Item) { selected = append(selected, item) }

	firstX := (geometry.lefts[0] + geometry.rights[0]) / 2
	secondX := (geometry.lefts[1] + geometry.rights[1]) / 2
	y := geometry.innerY + geometry.innerH/2

	if item, ok := m.itemAtLocked(secondX, y); !ok || item.ID != "two" || !item.KeepOpen {
		t.Fatalf("segment hit = %+v (%v), want two/KeepOpen", item, ok)
	}

	m.handleClick(secondX, y, wl.BtnLeft, 0)
	if len(selected) != 0 {
		t.Fatal("a segment fired on press instead of release")
	}
	m.handleLevelRelease(secondX, y, wl.BtnLeft, 0)
	if len(selected) != 1 || selected[0].ID != "two" || !selected[0].KeepOpen {
		t.Fatalf("segment release = %+v, want two/KeepOpen", selected)
	}

	// Drag from the first cell onto the second: the fingerprint changes, so the
	// release cancels and nothing fires.
	selected = nil
	m.handleClick(firstX, y, wl.BtnLeft, 0)
	m.handleLevelDrag(secondX, y, 0)
	if m.segmentHoverRow != 1 || m.segmentHover != 2 {
		t.Fatalf("drag hover = %d/%d, want the second cell", m.segmentHoverRow, m.segmentHover)
	}
	m.handleLevelRelease(secondX, y, wl.BtnLeft, 0)
	if len(selected) != 0 {
		t.Fatalf("a drag off the pressed segment fired: %+v", selected)
	}
}

func TestSegmentsDragOffClearsHoverVisual(t *testing.T) {
	m := segmentTestMenu(t, []Segment{
		{ID: "one", Label: "one"},
		{ID: "two", Label: "two"},
	}, 36)
	geometry := segmentTestGeometry(m, 2, 36)
	firstX := (geometry.lefts[0] + geometry.rights[0]) / 2
	y := geometry.innerY + geometry.innerH/2

	m.handleClick(firstX, y, wl.BtnLeft, 0)
	if m.segmentPressRow != 1 || m.segmentPress != 1 {
		t.Fatalf("segment press = %d/%d", m.segmentPressRow, m.segmentPress)
	}
	m.handleLevelDrag(firstX, 199, 0)
	if m.segmentHoverRow != 0 || m.segmentHover != 0 {
		t.Fatalf("drag off kept hover %d/%d", m.segmentHoverRow, m.segmentHover)
	}
	m.handleLevelCancel(0)
	if m.segmentPressRow != 0 || m.segmentPress != 0 {
		t.Fatalf("cancel kept press %d/%d", m.segmentPressRow, m.segmentPress)
	}
}

func TestHeadingTrailingDrawsRightAligned(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 260, 200)
	m.items = []Item{{Heading: true, Label: "power profile", Trailing: "balanced", Height: 20, Static: true}}
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 260, 200)

	card := m.cardRectLocked()
	face := m.cardFace(m.faces.Small)
	width := int32(face.MeasureString("balanced"))
	right := card.x + card.w - theme.MenuTextIndent
	top := card.y + m.contentTopLocked()
	found := false
	for y := top; y < top+20; y++ {
		for x := right - width; x < right; x++ {
			if redAt(canvas, x, y) == theme.MenuForeground.R {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("heading trailing value did not draw in MenuForeground at the right edge")
	}
}

func TestSegmentsIconLabelCluster(t *testing.T) {
	large, err := render.LoadFace(theme.NerdFontPattern, 16)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m := segmentTestMenu(t, []Segment{{ID: "mix", Icon: '\uf132', Label: "80%", Active: true}}, 34)
	m.faces.Large = large
	m.publishDrawStateLocked()
	geometry := segmentTestGeometry(m, 1, 34)
	canvas := drawSlideTest(m, 260, 200)

	// The icon and label both paint, with the icon left of the label.
	foundIcon, foundLabel := false, false
	for y := geometry.innerY; y < geometry.innerY+geometry.innerH; y++ {
		for x := geometry.lefts[0]; x < geometry.rights[0]; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset+2] == theme.MenuHoverForeground.R &&
				canvas.Pix[offset+1] == theme.MenuHoverForeground.G &&
				canvas.Pix[offset] == theme.MenuHoverForeground.B {
				if x < (geometry.lefts[0]+geometry.rights[0])/2 {
					foundIcon = true
				} else {
					foundLabel = true
				}
			}
		}
	}
	if !foundIcon || !foundLabel {
		t.Fatalf("icon+label cluster icon=%v label=%v", foundIcon, foundLabel)
	}
}

// TestSegmentHitUsesDrawingBoundaries pins non-divisible widths at 1x and 2x:
// a click on the pixel where the renderer starts cell 1 must report cell 1,
// not the cell to its left.
func TestSegmentHitUsesDrawingBoundaries(t *testing.T) {
	card := rect{w: 118, h: 36}
	item := Item{Height: 36, Segments: []Segment{{ID: "zero"}, {ID: "one"}, {ID: "two"}}}
	cases := []struct {
		scale int32
		x     int32
		want  string
	}{
		{1, 41, "zero"},
		{1, 42, "one"},
		{1, 74, "one"},
		{1, 75, "two"},
		{2, 41, "zero"},
		{2, 42, "one"},
		{2, 75, "one"},
		{2, 76, "two"},
	}
	for _, test := range cases {
		_, segment, ok := segmentHit(item, card, 0, test.x, 10, 8, theme.MenuBorderWidth, test.scale)
		if !ok || segment.ID != test.want {
			t.Fatalf("scale %d x %d hit = %q (%v), want %q", test.scale, test.x, segment.ID, ok, test.want)
		}
	}

	// The physical cell spans match the two logical boundary pairs above.
	physical := rect{w: card.w * 2, h: card.h * 2}
	innerX, _, innerW, _ := segmentInnerRect(physical, 0, item.Height*2, 8*2, theme.MenuBorderWidth*2, len(item.Segments))
	if left, _ := segmentCellSpan(innerX, innerW, 1, 3); left != 84 {
		t.Fatalf("2x second cell left = %d, want 84", left)
	}
	if left, _ := segmentCellSpan(innerX, innerW, 2, 3); left != 151 {
		t.Fatalf("2x third cell left = %d, want 151", left)
	}
}

// TestSegmentDangerTintsOnlyTheText: a destructive cell keeps the normal
// neutral frosted background and paints its label in the muted danger tone,
// never a red fill.
func TestSegmentDangerTintsOnlyTheText(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	segments := []Segment{
		{ID: "pause", Label: "Pause"},
		{ID: "cancel", Label: "Cancel", Danger: true},
	}
	m := segmentTestMenu(t, segments, 30)
	geometry := segmentTestGeometry(m, len(segments), 30)
	canvas := drawSlideTest(m, 260, 200)

	idle := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	// The danger cell's background is the same frosted wash as its neighbour.
	dangerX := (geometry.lefts[1] + geometry.rights[1]) / 2
	if got := canvasPixel(canvas, dangerX, geometry.innerY+2); got != idle {
		t.Fatalf("danger cell background = %v, want the neutral frosted wash %v", got, idle)
	}

	foundDanger := false
	for y := geometry.innerY; y < geometry.innerY+geometry.innerH; y++ {
		for x := geometry.lefts[1]; x < geometry.rights[1]; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset+2] == theme.DangerForeground.R &&
				canvas.Pix[offset+1] == theme.DangerForeground.G &&
				canvas.Pix[offset] == theme.DangerForeground.B {
				foundDanger = true
			}
			if canvas.Pix[offset+2] == theme.MenuSecondaryForeground.R &&
				canvas.Pix[offset+1] == theme.MenuSecondaryForeground.G &&
				canvas.Pix[offset] == theme.MenuSecondaryForeground.B {
				t.Fatal("the danger cell kept the secondary neutral text tone")
			}
		}
	}
	if !foundDanger {
		t.Fatal("the danger cell drew no danger-toned text")
	}

	// The neutral neighbour is unchanged.
	foundNeutral := false
	for y := geometry.innerY; y < geometry.innerY+geometry.innerH; y++ {
		for x := geometry.lefts[0]; x < geometry.rights[0]; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset+2] == theme.MenuSecondaryForeground.R &&
				canvas.Pix[offset+1] == theme.MenuSecondaryForeground.G &&
				canvas.Pix[offset] == theme.MenuSecondaryForeground.B {
				foundNeutral = true
			}
		}
	}
	if !foundNeutral {
		t.Fatal("the neutral cell lost its secondary text tone")
	}
}
