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

	// The active and hover lifts are neutral frosted white, matching the
	// frosted-glass cards, never a green wash.
	if got, want := theme.MenuSegmentActiveFill, (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x16}); got != want {
		t.Fatalf("MenuSegmentActiveFill = %v, want %v", got, want)
	}
	if got, want := theme.MenuSegmentHoverFill, (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x10}); got != want {
		t.Fatalf("MenuSegmentHoverFill = %v, want %v", got, want)
	}
	if theme.MenuSegmentActiveAccent != theme.MenuForeground {
		t.Fatalf("MenuSegmentActiveAccent = %v, want the neutral MenuForeground", theme.MenuSegmentActiveAccent)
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

	pixelY := geometry.innerY + 3
	activeX := (geometry.lefts[0] + geometry.rights[0]) / 2
	idleX := (geometry.lefts[1] + geometry.rights[1]) / 2
	if got := canvasPixel(canvas, activeX, pixelY); got != active {
		t.Fatalf("active segment pixel = %v, want the neutral frosted lift %v", got, active)
	}
	if want := glassOver(theme.MenuBoxHoverFill, idle); active != want {
		t.Fatalf("active segment fill = %v, want the frosted hover wash %v", active, want)
	}
	if active.R != active.G || active.G != active.B {
		t.Fatalf("active segment fill %v carries a colour wash", active)
	}
	if active == (color.RGBA{R: theme.MenuSelectedBackground.R, G: theme.MenuSelectedBackground.G, B: theme.MenuSelectedBackground.B, A: 0xff}) {
		t.Fatal("active segment must not reuse the opaque dark selection fill")
	}
	if got := redAt(canvas, idleX, pixelY); got != idle.R {
		t.Fatalf("idle segment red = %#x, want the frosted box fill %#x", got, idle.R)
	}
	if got := redAt(canvas, geometry.rights[0], pixelY); got != theme.MenuDivider.R {
		t.Fatalf("segment divider red = %#x, want the 1 px divider", got)
	}

	// The active cell carries a crisp 2 px neutral accent along its bottom
	// edge, and the inactive cell stays free of it.
	accentY := geometry.innerY + geometry.innerH - 1
	if got := canvasPixel(canvas, activeX, accentY); got != theme.MenuSegmentActiveAccent {
		t.Fatalf("active accent pixel = %v, want %v", got, theme.MenuSegmentActiveAccent)
	}
	if got := redAt(canvas, activeX, accentY-theme.MenuSegmentActiveAccentHeight); got == theme.MenuSegmentActiveAccent.R {
		t.Fatal("the active accent bar is taller than 2 px")
	}
	if got := canvasPixel(canvas, idleX, accentY); got != idle {
		t.Fatalf("inactive segment bottom = %v, want no accent bar", got)
	}

	// The row is not a normal hover/selection row; only the segment cell reacts.
	if got := m.hoverIndexAtLocked(idleX, geometry.innerY+3); got != -1 {
		t.Fatalf("segment row hover index = %d, want -1", got)
	}
	m.handleHover(idleX, geometry.innerY+3, true)
	if m.segmentHoverRow != 1 || m.segmentHover != 2 {
		t.Fatalf("segment hover = row %d cell %d, want row 1 cell 2", m.segmentHoverRow, m.segmentHover)
	}
	canvas = drawSlideTest(m, 260, 200)
	hover := glassOver(theme.MenuSegmentHoverFill, idle)
	if got := canvasPixel(canvas, idleX, pixelY); got != hover {
		t.Fatalf("hovered segment pixel = %v, want the frosted lift %v", got, hover)
	}
	if hover.R <= idle.R {
		t.Fatalf("hover lift red = %#x, want it brighter than the base %#x", hover.R, idle.R)
	}
	if hover.R >= active.R {
		t.Fatalf("hover lift red = %#x, want it gentler than the active lift %#x", hover.R, active.R)
	}

	m.handleHover(idleX, 199, false)
	if m.segmentHoverRow != 0 || m.segmentHover != 0 {
		t.Fatalf("segment hover after leaving = %d/%d, want 0/0", m.segmentHoverRow, m.segmentHover)
	}
}

// TestSegmentsAccentCoversTwoRowsAndPreservesDivider checks the neutral accent
// is exactly 2*scale rows tall at both scales and never paints over the 1 px
// divider column between cells.
func TestSegmentsAccentCoversTwoRowsAndPreservesDivider(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	if theme.MenuSegmentActiveAccentHeight != 2 {
		t.Fatalf("accent height = %d, want 2 logical px", theme.MenuSegmentActiveAccentHeight)
	}
	for _, test := range []struct {
		name  string
		scale int32
	}{
		{"scale1", 1},
		{"scale2", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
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
			midX := (left + right) / 2
			accentH := theme.MenuSegmentActiveAccentHeight * test.scale
			lastY := innerY + innerH - 1

			for row := int32(0); row < accentH; row++ {
				if got := redAt(canvas, midX, lastY-row); got != theme.MenuSegmentActiveAccent.R {
					t.Fatalf("accent row %d red = %#x, want %#x", row, got, theme.MenuSegmentActiveAccent.R)
				}
				for column := int32(0); column < theme.MenuBorderWidth*test.scale; column++ {
					if got := redAt(canvas, right+column, lastY-row); got != theme.MenuDivider.R {
						t.Fatalf("divider column %d red at accent row %d = %#x, want %#x", column, row, got, theme.MenuDivider.R)
					}
				}
			}
			if got := redAt(canvas, midX, lastY-accentH); got == theme.MenuSegmentActiveAccent.R {
				t.Fatalf("accent is taller than %d px", accentH)
			}
		})
	}
}

// TestSegmentsAccentClipsRoundedBottomCorners: the active accent follows the
// cell's rounded shape, so it never fills a clipped corner.
func TestSegmentsAccentClipsRoundedBottomCorners(t *testing.T) {
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	m := segmentTestMenu(t, []Segment{{ID: "only", Label: "only", Active: true}}, 36)
	geometry := segmentTestGeometry(m, 1, 36)
	canvas := drawSlideTest(m, 260, 200)

	bottom := geometry.innerY + geometry.innerH - 1
	midX := (geometry.lefts[0] + geometry.rights[0]) / 2
	if got := redAt(canvas, midX, bottom); got != theme.MenuSegmentActiveAccent.R {
		t.Fatalf("centre accent red = %#x, want %#x", got, theme.MenuSegmentActiveAccent.R)
	}
	for _, x := range []int32{geometry.innerX, geometry.innerX + geometry.innerW - 1} {
		if got := redAt(canvas, x, bottom); got == theme.MenuSegmentActiveAccent.R {
			t.Fatalf("accent bled into the rounded bottom corner at x=%d", x)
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
