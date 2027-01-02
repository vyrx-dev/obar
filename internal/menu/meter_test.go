package menu

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// meterTestMenu settles a card of the given items at the bottom edge so the
// card sits at y 0 and every row starts at the 1 px border.
func meterTestMenu(t *testing.T, items []Item, width int32) *Menu {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, width, 100)
	m.items = items
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	return m
}

// paintedIn reports whether any pixel in the rect differs from the card
// background, which is how a text line is detected without pinning glyph
// positions.
func paintedIn(canvas *render.Canvas, fromX, toX, fromY, toY int32) bool {
	for y := fromY; y < toY; y++ {
		for x := fromX; x < toX; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset] != theme.MenuBackground.B ||
				canvas.Pix[offset+1] != theme.MenuBackground.G ||
				canvas.Pix[offset+2] != theme.MenuBackground.R {
				return true
			}
		}
	}
	return false
}

// closestInkIn picks the candidate text tone whose blend over the card
// background best explains the pixels in the rect. Glyph edges are
// anti-aliased, so this compares the implied coverage across all three channels
// instead of requiring a fully covered pixel. The canvas is BGRA in memory, so
// this reads the blue channel for coverage and checks green/red against it.
func closestInkIn(canvas *render.Canvas, fromX, toX, fromY, toY int32, candidates []color.RGBA) color.RGBA {
	background := theme.MenuBackground
	bestScore := math.MaxFloat64
	best := candidates[0]
	for _, ink := range candidates {
		score := 0.0
		blueSpan := float64(ink.B) - float64(background.B)
		if blueSpan <= 0 {
			continue
		}
		for y := fromY; y < toY; y++ {
			for x := fromX; x < toX; x++ {
				offset := y*canvas.Stride + x*4
				coverage := (float64(canvas.Pix[offset]) - float64(background.B)) / blueSpan
				if coverage <= 0.02 {
					continue
				}
				wantG := float64(background.G) + coverage*(float64(ink.G)-float64(background.G))
				wantR := float64(background.R) + coverage*(float64(ink.R)-float64(background.R))
				dg := float64(canvas.Pix[offset+1]) - wantG
				dr := float64(canvas.Pix[offset+2]) - wantR
				score += dg*dg + dr*dr
			}
		}
		if score < bestScore {
			best, bestScore = ink, score
		}
	}
	return best
}

func TestMeterHeights(t *testing.T) {
	if got := itemHeight(Item{Meter: true}); got != theme.MenuMeterCompactRowHeight {
		t.Fatalf("compact meter height = %d, want %d", got, theme.MenuMeterCompactRowHeight)
	}
	if got := itemHeight(Item{Meter: true}); got != 34 {
		t.Fatalf("compact meter height = %d, want 34", got)
	}
	if got := itemHeight(Item{Meter: true, Detail: "detail text"}); got != theme.MenuMeterRowHeight {
		t.Fatalf("meter with detail = %d, want %d", got, theme.MenuMeterRowHeight)
	}
	if got := itemHeight(Item{Meter: true, Height: 70}); got != 70 {
		t.Fatalf("an explicit height must win, got %d", got)
	}
}

// TestMeterGeometry: one text line carries the label, the countdown and the
// right-edge percent; the 6 px #333333 track starts 8 px below it.
func TestMeterGeometry(t *testing.T) {
	opaqueSurface(t)
	item := Item{
		ID:             "usage",
		Label:          "Rolling (5h)",
		Meter:          true,
		Level:          25,
		Trailing:       "25%",
		TrailingDetail: "3h 15m",
		Height:         34,
	}
	m := meterTestMenu(t, []Item{item}, 460)
	m.SetTextIndent(26)
	m.faces.Small, _ = render.LoadFace(theme.WorkspaceFontPattern, 11)
	m.faces.Title, _ = render.LoadFace(theme.ModuleFontPattern, 13)
	canvas := drawSlideTest(m, 460, m.height)

	const contentX, contentW, rightEdge = int32(26), int32(408), int32(434)
	const rowTop, trackY = int32(1), int32(25)
	layout := m.meterInlineLayout(item, m.cardFace(m.faces.Small), m.cardFace(m.faces.Title), contentX, contentW, rightEdge, 1)

	if got := alphaAt(canvas, contentX+5, trackY+2); got != 0xff {
		t.Fatalf("track alpha = %d, want opaque", got)
	}
	// 25 % of 408 px fills 102 px, so x 100 is filled and x 120 is not.
	if got := redAt(canvas, contentX+100, trackY+2); got != theme.MenuForeground.R {
		t.Fatalf("the fill is %#x, want the foreground %#x", got, theme.MenuForeground.R)
	}
	if got := redAt(canvas, contentX+120, trackY+2); got != theme.MenuSelectedBackground.R {
		t.Fatalf("past the fill is %#x, want the #333333 track", got)
	}
	if got := redAt(canvas, rightEdge-10, trackY+2); got != theme.MenuSelectedBackground.R {
		t.Fatalf("the track right end = %#x, want the track colour", got)
	}
	if got := redAt(canvas, rightEdge-10, trackY+theme.MeterTrackHeight+1); got != theme.MenuBackground.R {
		t.Fatalf("below the track = %#x, want the card background", got)
	}

	if !paintedIn(canvas, rightEdge-40, rightEdge, rowTop, rowTop+16) {
		t.Fatal("the percent was not drawn at the right edge")
	}
	if !paintedIn(canvas, contentX, contentX+100, rowTop, rowTop+16) {
		t.Fatal("the label was not drawn at the left")
	}
	if !paintedIn(canvas, layout.detailX, layout.percentX, rowTop, rowTop+16) {
		t.Fatal("the countdown was not drawn before the percent")
	}
	secondary := false
	for y := rowTop; y < rowTop+16; y++ {
		for x := layout.detailX; x < layout.percentX; x++ {
			if redAt(canvas, x, y) == theme.MenuSecondaryForeground.R {
				secondary = true
			}
		}
	}
	if !secondary {
		t.Fatal("the countdown did not use the secondary tone")
	}
}

// TestMeterInlineLayout pins the 8 px countdown-to-percent gap and confirms a
// missing reset reserves no space.
func TestMeterInlineLayout(t *testing.T) {
	m := meterTestMenu(t, nil, 460)
	m.faces.Small, _ = render.LoadFace(theme.WorkspaceFontPattern, 11)
	m.faces.Title, _ = render.LoadFace(theme.ModuleFontPattern, 13)
	smallFace := m.cardFace(m.faces.Small)
	titleFace := m.cardFace(m.faces.Title)
	const contentX, contentW, rightEdge, scale = int32(26), int32(408), int32(434), int32(1)

	item := Item{Trailing: "25%", TrailingDetail: "3h 15m"}
	layout := m.meterInlineLayout(item, smallFace, titleFace, contentX, contentW, rightEdge, scale)
	percentW := int32(titleFace.MeasureString("25%"))
	detailW := int32(smallFace.MeasureString("3h 15m"))
	if layout.percentX != rightEdge-percentW || layout.percentWidth != percentW {
		t.Fatalf("percent layout = %+v", layout)
	}
	if layout.detailX != layout.percentX-8-detailW || layout.detailWidth != detailW {
		t.Fatalf("countdown layout = %+v", layout)
	}
	if layout.labelWidth != layout.detailX-8-contentX {
		t.Fatalf("label width = %d, want the space before the countdown", layout.labelWidth)
	}

	plain := m.meterInlineLayout(Item{Trailing: "25%"}, smallFace, titleFace, contentX, contentW, rightEdge, scale)
	if plain.detailWidth != 0 || plain.detailX != 0 {
		t.Fatalf("empty reset reserved space: %+v", plain)
	}
	if plain.labelWidth != plain.percentX-8-contentX {
		t.Fatalf("plain label width = %d", plain.labelWidth)
	}
}

// TestPlainIconLabelOffset: a tight icon starts the label after the glyph's ink,
// so an overhanging mark cannot touch it; every other row keeps the shared
// icon column.
func TestPlainIconLabelOffset(t *testing.T) {
	m := meterTestMenu(t, nil, 460)
	m.iconColumn = theme.MenuIconColumn
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Fallback: fallback}
	const glyph = 'A'
	width := int32(faces.MeasureString(string(glyph)))
	if ink, ok := faces.InkRight(glyph); ok && int32(ink) > width {
		width = int32(ink)
	}

	if got := m.plainIconLabelOffset(Item{}, faces, glyph, 1); got != 32 {
		t.Fatalf("default icon label offset = %d, want the 22 px column + 10 px gap", got)
	}
	if got := m.plainIconLabelOffset(Item{TightIcon: true}, faces, glyph, 1); got != width+6 {
		t.Fatalf("tight icon label offset = %d, want the ink right + 6 px", got)
	}
	if got := m.plainIconLabelOffset(Item{TightIcon: true}, faces, glyph, 2); got != width+12 {
		t.Fatalf("scaled tight icon label offset = %d, want %d", got, width+12)
	}
	if got := m.plainIconLabelOffset(Item{TightIcon: true, LargeIcon: true}, faces, glyph, 1); got != 32 {
		t.Fatalf("large icon label offset = %d, want the shared column", got)
	}
}

// TestMeterCriticalColours: a critical metric uses the soft critical text and
// fill without changing the label.
func TestMeterCriticalColours(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		ID:             "usage",
		Label:          "Monthly",
		Meter:          true,
		Level:          95,
		Trailing:       "95%",
		TrailingDetail: "1d 2h",
		DetailCritical: true,
		Height:         34,
	}}, 460)
	m.SetTextIndent(26)
	canvas := drawSlideTest(m, 460, m.height)
	if got := redAt(canvas, 31, 27); got != theme.MenuMeterCriticalFill.R {
		t.Fatalf("critical track fill = %#x, want %#x", got, theme.MenuMeterCriticalFill.R)
	}
	if !paintedIn(canvas, 350, 434, 1, 18) {
		t.Fatal("the critical percent was not drawn")
	}
	criticalInk := closestInkIn(canvas, 405, 434, 1, 18, []color.RGBA{
		theme.MenuMeterCriticalText, theme.MenuForeground, theme.MenuMeterCriticalFill,
	})
	if criticalInk != theme.MenuMeterCriticalText {
		t.Fatalf("the critical percent ink = %#v, want the critical text tone %#v", criticalInk, theme.MenuMeterCriticalText)
	}
}

// TestMeterWarningColours: the middle zone paints the number and fill in the
// muted warning tone, leaving the reset line quiet.
func TestMeterWarningColours(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		ID:             "usage",
		Label:          "Weekly (7d)",
		Meter:          true,
		Level:          80,
		Trailing:       "80%",
		TrailingDetail: "1d 2h",
		DetailWarning:  true,
		Height:         34,
	}}, 460)
	m.SetTextIndent(26)
	canvas := drawSlideTest(m, 460, m.height)
	if got := redAt(canvas, 31, 27); got != theme.MenuMeterWarningFill.R {
		t.Fatalf("warning track fill = %#x, want %#x", got, theme.MenuMeterWarningFill.R)
	}
	if got := redAt(canvas, 31, 27); got == theme.MenuMeterCriticalFill.R {
		t.Fatal("the warning zone used the critical fill")
	}
	warningInk := closestInkIn(canvas, 405, 434, 1, 18, []color.RGBA{
		theme.MenuMeterWarningText, theme.MenuForeground, theme.MenuSecondaryForeground,
	})
	if warningInk != theme.MenuMeterWarningText {
		t.Fatalf("the warning percent ink = %#v, want the warning text tone %#v", warningInk, theme.MenuMeterWarningText)
	}
}

// TestMeterIsPointerInert: the whole block is static, so it maps to no action,
// takes no hover and a click neither selects nor closes the card.
func TestMeterIsPointerInert(t *testing.T) {
	m := meterTestMenu(t, []Item{{ID: "usage", Label: "Monthly", Meter: true, Level: 25}}, 440)
	var selected []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID) }

	if item, ok := m.itemAtLocked(100, 20); ok {
		t.Fatalf("the meter row reported %+v", item)
	}
	m.handleHover(100, 20, true)
	if m.hover != -1 {
		t.Fatalf("hover over the meter row = %d, want none", m.hover)
	}
	m.handleClick(100, 20, wl.BtnLeft, 1)
	if len(selected) != 0 {
		t.Fatalf("a meter click selected %v", selected)
	}
	if !m.open {
		t.Fatal("a meter click closed the card")
	}
}

// TestFooterRefreshHitBox checks the footer's right action box reports its ID
// and takes the action hover brightening without making the whole row clickable.
func TestFooterRefreshHitBox(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		ID:         "ai:footer",
		Footer:     true,
		Label:      "updated just now",
		ActionID:   "ai:refresh",
		ActionIcon: '\U000F0450',
		Height:     28,
	}}, 460)
	m.SetTextIndent(26)
	canvas := drawSlideTest(m, 460, m.height)
	footerInk := false
	for y := int32(1); y < 27; y++ {
		for x := int32(26); x < 400; x++ {
			if redAt(canvas, x, y) == theme.MenuPressForeground.R {
				footerInk = true
			}
		}
	}
	if !footerInk {
		t.Fatal("the footer label is not the 12 px #a0a0a0 tone")
	}

	item, ok := m.itemAtLocked(420, 10)
	if !ok || item.ID != "ai:refresh" || !item.KeepOpen || !item.Footer {
		t.Fatalf("refresh box = %+v (ok=%v)", item, ok)
	}
	if left, size := m.footerActionBox(); left != 406 || size != 28 {
		t.Fatalf("footer action box = (%d, %d), want (406, 28)", left, size)
	}
	if _, ok := m.itemAtLocked(100, 10); ok {
		t.Fatal("the footer label became clickable")
	}
	m.handleHover(420, 10, true)
	if !m.actionHover {
		t.Fatal("the refresh glyph did not take the action hover")
	}

	var selected []Item
	m.onSelect = func(item Item) { selected = append(selected, item) }
	m.handleClick(420, 10, wl.BtnLeft, 1)
	if len(selected) != 1 || selected[0].ID != "ai:refresh" || !selected[0].KeepOpen {
		t.Fatalf("refresh click = %+v", selected)
	}
	if !m.open {
		t.Fatal("the refresh click closed the card")
	}
}

// TestFooterSpinFollowsTheInFlightState checks the footer uses the shared ring
// only while a read is in flight and the card is open, then resets upright.
func TestFooterSpinFollowsTheInFlightState(t *testing.T) {
	footer := []Item{{
		ID:         "ai:footer",
		Footer:     true,
		FooterSpin: true,
		Label:      "updated now",
		ActionID:   "ai:refresh",
		ActionIcon: '\U000F0450',
		Height:     28,
	}}
	m := meterTestMenu(t, nil, 460)
	m.SetTextIndent(26)
	m.SetItems(Header{}, footer)
	if !m.spinActive || !m.spinOn.Load() {
		t.Fatal("the footer did not start spinning while a read was in flight")
	}
	spinCanvas := drawSlideTest(m, 460, m.height)

	idle := append([]Item(nil), footer...)
	idle[0].FooterSpin = false
	m.SetItems(Header{}, idle)
	if m.spinActive || m.spinOn.Load() {
		t.Fatal("the footer kept spinning after the read finished")
	}
	if math.Float64frombits(m.spinAngle.Load()) != 0 {
		t.Fatal("the footer ring did not reset upright")
	}
	staticCanvas := drawSlideTest(m, 460, m.height)
	if bytes.Equal(spinCanvas.Pix, staticCanvas.Pix) {
		t.Fatal("the spinning and static footer drew the same pixels")
	}

	again := append([]Item(nil), footer...)
	again[0].FooterSpin = true
	m.SetItems(Header{}, again)
	m.Close()
	if m.spinActive || m.spinOn.Load() {
		t.Fatal("the footer kept spinning after the card closed")
	}
}

// TestCardPresentationDefaultsAndOverrides pins the per-card geometry knobs.
func TestCardPresentationDefaultsAndOverrides(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	if m.textIndentValue() != theme.MenuTextIndent || m.boxInsetValue() != theme.MenuBoxInset ||
		m.boxFill.A != 0 {
		t.Fatalf("menu defaults = indent %d inset %d fill %v",
			m.textIndentValue(), m.boxInsetValue(), m.boxFill)
	}
	m.SetTextIndent(26)
	m.SetBoxInset(12)
	m.SetBoxFill(theme.MenuBoxFill)
	if m.textIndentValue() != 26 || m.boxInsetValue() != 12 ||
		m.boxFill != theme.MenuBoxFill {
		t.Fatalf("menu overrides = indent %d inset %d fill %v",
			m.textIndentValue(), m.boxInsetValue(), m.boxFill)
	}
}

// TestAIBoxFillAndInset checks the AI card's 12 px inset, #202020 fill and
// 26 px text indent.
func TestAIBoxFillAndInset(t *testing.T) {
	opaqueSurface(t)
	m := meterTestMenu(t, []Item{
		{ID: "top", Spacer: true, Height: 14, Box: true, BoxStart: true},
		{ID: "header", Label: "Acme", Height: 24, Static: true, Box: true},
		{ID: "bottom", Spacer: true, Height: 12, Box: true, BoxEnd: true},
	}, 460)
	m.SetTextIndent(26)
	m.SetBoxInset(12)
	m.SetBoxFill(theme.MenuBoxFill)
	canvas := drawSlideTest(m, 460, m.height)

	if got := redAt(canvas, 12, 10); got != theme.MenuDivider.R {
		t.Fatalf("box left border = %#x, want %#x", got, theme.MenuDivider.R)
	}
	boxFill := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	if got := redAt(canvas, 30, 5); got != boxFill.R {
		t.Fatalf("box fill = %#x, want the composited glass %#x", got, boxFill.R)
	}
	textBefore := false
	for y := int32(16); y < 38; y++ {
		for x := int32(14); x < 26; x++ {
			if redAt(canvas, x, y) != boxFill.R {
				textBefore = true
			}
		}
	}
	if textBefore {
		t.Fatal("text started before the 26 px indent")
	}
}

// TestInnerGlassStaysTranslucentWhenDimmed: at 0.85 the card base fades and
// the inner frosted-glass wash must stay translucent (< 230), never snap to an
// opaque slab that would hide the compositor's wallpaper blur.
func TestInnerGlassStaysTranslucentWhenDimmed(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	m := meterTestMenu(t, []Item{
		{ID: "top", Spacer: true, Height: 14, Box: true, BoxStart: true},
		{ID: "header", Label: "Acme", Height: 24, Static: true, Box: true},
		{ID: "bottom", Spacer: true, Height: 12, Box: true, BoxEnd: true},
	}, 460)
	m.SetBoxInset(12)
	m.SetBoxFill(theme.MenuBoxFill)
	canvas := drawSlideTest(m, 460, m.height)
	got := alphaAt(canvas, 30, 5)
	if got >= 230 || got == 0xff {
		t.Fatalf("dimmed inner glass alpha = %d, want a translucent wash below 230", got)
	}
	if got <= theme.SurfaceOpacityDimmed {
		t.Fatalf("dimmed inner glass alpha = %d, want the wash above the %d base",
			got, theme.SurfaceOpacityDimmed)
	}
}

// TestBoxPaneKeepsTheCardBackground: the TUI box draws only its 1 px border,
// so the shared #121212 card shows through the interior.
func TestBoxPaneKeepsTheCardBackground(t *testing.T) {
	opaqueSurface(t)
	m := meterTestMenu(t, []Item{
		{ID: "header", Label: "Acme", Height: 28, Static: true, Box: true, BoxStart: true},
		{ID: "metric", Label: "Monthly", Meter: true, Level: 50, Height: 36, Box: true, BoxEnd: true},
	}, 440)
	canvas := drawSlideTest(m, 440, m.height)

	if got := redAt(canvas, 8, 10); got != theme.MenuDivider.R {
		t.Fatalf("box left border = %#x, want %#x", got, theme.MenuDivider.R)
	}
	if got := redAt(canvas, 100, 5); got != theme.MenuBackground.R {
		t.Fatalf("box interior = %#x, want the card background %#x", got, theme.MenuBackground.R)
	}
	if got := redAt(canvas, 100, 64); got != theme.MenuDivider.R {
		t.Fatalf("box bottom border = %#x, want %#x", got, theme.MenuDivider.R)
	}
}

// TestEndDot: the active-account dot is a 6 px green circle at the right text
// edge, with no text or glyph beside it.
func TestEndDot(t *testing.T) {
	m := meterTestMenu(t, []Item{
		{ID: "header", Label: "Acme", Height: 24, Static: true, EndDot: true},
	}, 460)
	m.SetTextIndent(26)
	canvas := drawSlideTest(m, 460, m.height)

	if got := redAt(canvas, 431, 13); got != theme.StatusActiveGreen.R {
		t.Fatalf("dot centre = %#x, want %#x", got, theme.StatusActiveGreen.R)
	}
	if got := redAt(canvas, 427, 13); got == theme.StatusActiveGreen.R {
		t.Fatal("the active dot is wider than 6 px")
	}
	if got := redAt(canvas, 435, 13); got == theme.StatusActiveGreen.R {
		t.Fatal("the active dot crossed the right text edge")
	}
}

// drawMeterAtScale paints a meter card at an integer output scale. The canvas
// is the physical pixel size, exactly like a scaled output commit.
func drawMeterAtScale(m *Menu, scale int32) *render.Canvas {
	width := m.cardWidth * scale
	height := m.height * scale
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, scale)
	return canvas
}

// firstInkColumn returns the leftmost x with a pixel differing from the card
// background inside a row band, or -1 when nothing was painted.
func firstInkColumn(canvas *render.Canvas, fromX, toX, fromY, toY int32) int32 {
	for x := fromX; x < toX; x++ {
		for y := fromY; y < toY; y++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset] != theme.MenuBackground.B ||
				canvas.Pix[offset+1] != theme.MenuBackground.G ||
				canvas.Pix[offset+2] != theme.MenuBackground.R {
				return x
			}
		}
	}
	return -1
}

func segmentMeterItem() Item {
	return Item{
		ID:       "storage",
		Label:    "279G / 459G",
		Detail:   "175G free",
		Trailing: "60%",
		Level:    60,
		Meter:    true,
		Static:   true,
		Height:   52,
		MeterSegments: []MeterSegment{
			{Percent: 40, Color: theme.DiskSegmentColors[0]},
			{Percent: 30, Color: theme.DiskSegmentColors[1]},
			{Percent: 10, Color: theme.DiskSegmentColors[2]},
		},
	}
}

// TestMeterSegmentsPaintInOrder pins the slice colours, their left-to-right
// order, the 1 px hairline gap and the dark free-space track at 1x and 2x.
func TestMeterSegmentsPaintInOrder(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		t.Run(fmt.Sprintf("scale%d", scale), func(t *testing.T) {
			m := meterTestMenu(t, []Item{segmentMeterItem()}, 460)
			canvas := drawMeterAtScale(m, scale)

			contentX := int32(theme.MenuTextIndent) * scale
			contentW := int32(460)*scale - 2*contentX
			trackY := (theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight) * scale
			midY := trackY + theme.MeterTrackHeight*scale/2

			at := func(percent float64) int32 {
				return contentX + int32(math.Round(float64(contentW)*percent/100))
			}
			for index, percent := range []float64{10, 50, 78} {
				if got := redAt(canvas, at(percent), midY); got != theme.DiskSegmentColors[index].R {
					t.Fatalf("slice %d at %d%% = %#x, want %#x", index, int(percent), got, theme.DiskSegmentColors[index].R)
				}
			}
			if got := redAt(canvas, at(90), midY); got != theme.MenuMeterTrack.R {
				t.Fatalf("free space = %#x, want the dark track %#x", got, theme.MenuMeterTrack.R)
			}

			// Scan the first boundary: the last sage pixel and the first slate
			// pixel must be separated by exactly one scaled hairline.
			lastFirst, firstSecond := int32(-1), int32(-1)
			for x := contentX; x < contentX+contentW; x++ {
				switch redAt(canvas, x, midY) {
				case theme.DiskSegmentColors[0].R:
					lastFirst = x
				case theme.DiskSegmentColors[1].R:
					if firstSecond < 0 {
						firstSecond = x
					}
				}
			}
			if lastFirst < 0 || firstSecond < 0 {
				t.Fatal("the first two segments were not both painted")
			}
			if gap := firstSecond - lastFirst - 1; gap != scale {
				t.Fatalf("segment gap = %d px, want the %d px hairline", gap, scale)
			}
		})
	}
}

// TestMeterSegmentsClampOverFull pins that slices summing above 100% fill the
// track exactly once and never overflow it.
func TestMeterSegmentsClampOverFull(t *testing.T) {
	opaqueSurface(t)
	item := Item{
		ID:       "storage",
		Detail:   "175G free",
		Trailing: "60%",
		Level:    60,
		Meter:    true,
		Static:   true,
		Height:   52,
		MeterSegments: []MeterSegment{
			{Percent: 70, Color: theme.DiskSegmentColors[0]},
			{Percent: 70, Color: theme.DiskSegmentColors[1]},
		},
	}
	m := meterTestMenu(t, []Item{item}, 460)
	canvas := drawMeterAtScale(m, 1)
	contentX := int32(theme.MenuTextIndent)
	contentW := int32(460) - 2*contentX
	trackY := theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight
	midY := trackY + theme.MeterTrackHeight/2

	if got := redAt(canvas, contentX+10, midY); got != theme.DiskSegmentColors[0].R {
		t.Fatalf("first clamped slice = %#x, want %#x", got, theme.DiskSegmentColors[0].R)
	}
	if got := redAt(canvas, contentX+contentW/2, midY); got != theme.DiskSegmentColors[1].R {
		t.Fatalf("second clamped slice = %#x, want %#x", got, theme.DiskSegmentColors[1].R)
	}
	if got := redAt(canvas, contentX+contentW-2, midY); got != theme.DiskSegmentColors[1].R {
		t.Fatalf("track end = %#x, want the last slice", got)
	}
	if got := redAt(canvas, contentX+contentW+4, midY); got != theme.MenuBackground.R {
		t.Fatalf("beyond the track = %#x, want the card background", got)
	}
}

// TestMeterSegmentsFallBackToWarningFill: warning and critical rows keep the
// single solid urgency fill even when the item carries slices.
func TestMeterSegmentsFallBackToWarningFill(t *testing.T) {
	for _, test := range []struct {
		name     string
		warning  bool
		critical bool
		fill     color.RGBA
	}{
		{"warning", true, false, theme.MenuMeterWarningFill},
		{"critical", false, true, theme.MenuMeterCriticalFill},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := segmentMeterItem()
			item.DetailWarning = test.warning
			item.DetailCritical = test.critical
			m := meterTestMenu(t, []Item{item}, 460)
			canvas := drawMeterAtScale(m, 1)
			contentX := int32(theme.MenuTextIndent)
			trackY := theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight
			midY := trackY + theme.MeterTrackHeight/2

			if got := redAt(canvas, contentX+20, midY); got != test.fill.R {
				t.Fatalf("%s fill = %#x, want %#x", test.name, got, test.fill.R)
			}
			for _, segment := range item.MeterSegments {
				if got := redAt(canvas, contentX+20, midY); got == segment.Color.R {
					t.Fatalf("%s row used a folder slice colour %#x", test.name, got)
				}
			}
		})
	}
}

// TestLeadingDotAndSlotAlignFolderRows: a coloured row draws a 6 px dot and an
// uncoloured row reserves the same column, so every folder name shares one
// left edge.
func TestLeadingDotAndSlotAlignFolderRows(t *testing.T) {
	opaqueSurface(t)
	m := meterTestMenu(t, []Item{
		{ID: "downloads", Static: true, Height: 24, Label: "Files", LeadingDot: theme.DiskSegmentColors[0]},
		{ID: "music", Static: true, Height: 24, Label: "Files", LeadingDotSlot: true},
	}, 460)
	canvas := drawMeterAtScale(m, 1)
	contentX := int32(theme.MenuTextIndent)
	dotX := contentX + 3

	if got := redAt(canvas, dotX, 13); got != theme.DiskSegmentColors[0].R {
		t.Fatalf("leading dot centre = %#x, want %#x", got, theme.DiskSegmentColors[0].R)
	}
	if got := redAt(canvas, dotX-4, 13); got != theme.MenuBackground.R {
		t.Fatalf("left of the dot = %#x, want the card background", got)
	}
	if got := redAt(canvas, dotX, 37); got != theme.MenuBackground.R {
		t.Fatalf("the slot-only row drew a dot (%#x)", got)
	}

	dottedInk := firstInkColumn(canvas, contentX+10, 460, 1, 25)
	slotInk := firstInkColumn(canvas, contentX+10, 460, 25, 49)
	if dottedInk < 0 || slotInk < 0 {
		t.Fatalf("labels were not painted: dotted %d slot %d", dottedInk, slotInk)
	}
	if dottedInk != slotInk {
		t.Fatalf("label edge = %d with a dot and %d with a slot, want the same column", dottedInk, slotInk)
	}
}

// TestMeterSegmentsNormalizeHugeAndInvalidShares: two enormous finite shares
// split the track 50/50 without a float64 overflow, while negative, NaN and
// infinite shares are ignored.
func TestMeterSegmentsNormalizeHugeAndInvalidShares(t *testing.T) {
	item := segmentMeterItem()
	item.MeterSegments = []MeterSegment{
		{Percent: 1e307, Color: theme.DiskSegmentColors[0]},
		{Percent: 1e307, Color: theme.DiskSegmentColors[1]},
		{Percent: -1, Color: theme.DiskSegmentColors[2]},
		{Percent: math.NaN(), Color: theme.DiskSegmentColors[3]},
		{Percent: math.Inf(1), Color: theme.DiskOtherFill},
	}
	m := meterTestMenu(t, []Item{item}, 460)
	canvas := drawMeterAtScale(m, 1)
	contentX := int32(theme.MenuTextIndent)
	contentW := int32(460) - 2*contentX
	trackY := theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight
	midY := trackY + theme.MeterTrackHeight/2

	if got := redAt(canvas, contentX+contentW/4, midY); got != theme.DiskSegmentColors[0].R {
		t.Fatalf("first huge slice = %#x, want %#x", got, theme.DiskSegmentColors[0].R)
	}
	if got := redAt(canvas, contentX+contentW*3/4, midY); got != theme.DiskSegmentColors[1].R {
		t.Fatalf("second huge slice = %#x, want %#x", got, theme.DiskSegmentColors[1].R)
	}
	if got := redAt(canvas, contentX+contentW-2, midY); got != theme.DiskSegmentColors[1].R {
		t.Fatalf("track end = %#x, want the second huge slice", got)
	}
}

// TestMeterSegmentsDoNotDoubleFadeAtPartialOpacity: a filled slice must blend
// only once at a partial content fade. Painting the track under it first would
// make the pixel noticeably lighter.
func TestMeterSegmentsDoNotDoubleFadeAtPartialOpacity(t *testing.T) {
	opaqueSurface(t)
	m := meterTestMenu(t, []Item{segmentMeterItem()}, 460)
	m.content.Store(500)
	canvas := drawMeterAtScale(m, 1)
	contentX := int32(theme.MenuTextIndent)
	contentW := int32(460) - 2*contentX
	trackY := theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight
	midY := trackY + theme.MeterTrackHeight/2

	fadedSlice := theme.DiskSegmentColors[0]
	fadedSlice.A = uint8(float64(fadedSlice.A)*0.5 + 0.5)
	wantSlice := glassOver(fadedSlice, theme.MenuBackground)
	gotSlice := pixelAt(canvas, contentX+20, midY)
	if gotSlice.R != wantSlice.R || gotSlice.G != wantSlice.G || gotSlice.B != wantSlice.B {
		t.Fatalf("faded slice = %#v, want a single %#v blend", gotSlice, wantSlice)
	}

	fadedTrack := theme.MenuMeterTrack
	fadedTrack.A = uint8(float64(fadedTrack.A)*0.5 + 0.5)
	wantTrack := glassOver(fadedTrack, theme.MenuBackground)
	gotTrack := pixelAt(canvas, contentX+contentW-10, midY)
	if gotTrack.R != wantTrack.R || gotTrack.G != wantTrack.G || gotTrack.B != wantTrack.B {
		t.Fatalf("faded free track = %#v, want a single %#v blend", gotTrack, wantTrack)
	}
}

// TestMeterKeepsNeighbouringRowsIntact checks the compact meter does not shift
// the normal and inset hit boxes.
func TestMeterKeepsNeighbouringRowsIntact(t *testing.T) {
	items := []Item{
		{ID: "row", Label: "row"},
		{ID: "usage", Label: "monthly", Meter: true, Level: 40, Height: 34},
		{ID: "current", Label: "current", Inset: true},
	}
	m := meterTestMenu(t, items, 440)

	item, ok := m.itemAtLocked(30, 10)
	if !ok || item.ID != "row" {
		t.Fatalf("normal row = %+v (ok=%v)", item, ok)
	}
	if _, ok := m.itemAtLocked(30, 50); ok {
		t.Fatal("the meter row became clickable")
	}
	item, ok = m.itemAtLocked(30, 70)
	if !ok || item.ID != "current" || !item.Inset {
		t.Fatalf("inset row = %+v (ok=%v)", item, ok)
	}
}

// TestMeterSegmentsKeepTinySliceVisible: a folder share under one device pixel
// still paints one visible slice pixel instead of vanishing from the meter.
func TestMeterSegmentsKeepTinySliceVisible(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		t.Run(fmt.Sprintf("scale%d", scale), func(t *testing.T) {
			item := Item{
				ID:       "storage",
				Label:    "279G / 459G",
				Trailing: "60%",
				Level:    60,
				Meter:    true,
				Static:   true,
				Height:   52,
				MeterSegments: []MeterSegment{
					{Percent: 50, Color: theme.DiskSegmentColors[0]},
					{Percent: 0.1, Color: theme.DiskSegmentColors[1]},
				},
			}
			m := meterTestMenu(t, []Item{item}, 460)
			canvas := drawMeterAtScale(m, scale)

			contentX := int32(theme.MenuTextIndent) * scale
			contentW := int32(460)*scale - 2*contentX
			trackY := (theme.MenuBorderWidth + int32(52) - meterTrackGap - theme.MeterTrackHeight) * scale
			midY := trackY + theme.MeterTrackHeight*scale/2

			tiny, first, last := 0, int32(-1), int32(-1)
			for x := contentX; x < contentX+contentW; x++ {
				switch redAt(canvas, x, midY) {
				case theme.DiskSegmentColors[1].R:
					tiny++
					if first < 0 {
						first = x
					}
					last = x
				case theme.DiskSegmentColors[0].R:
					if first >= 0 {
						t.Fatal("the tiny slice painted after the big slice ended")
					}
				}
			}
			if tiny < 1 || tiny > int(scale) {
				t.Fatalf("tiny slice pixels = %d, want at least 1 and at most %d", tiny, scale)
			}
			if first <= contentX {
				t.Fatalf("tiny slice started at %d, want it after the big slice", first)
			}
			if got := redAt(canvas, last+1, midY); got != theme.MenuMeterTrack.R {
				t.Fatalf("beyond the tiny slice red = %#x, want the track %#x", got, theme.MenuMeterTrack.R)
			}
		})
	}
}

func TestMeterSegmentsKeepConsecutiveTinySlicesBeforeOther(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		t.Run(fmt.Sprintf("scale%d", scale), func(t *testing.T) {
			item := Item{
				ID:       "storage",
				Label:    "308G / 459G",
				Trailing: "146G free",
				Level:    66,
				Meter:    true,
				Static:   true,
				Height:   34,
				MeterSegments: []MeterSegment{
					{Percent: 20, Color: theme.DiskSegmentColors[0]},
					{Percent: 0.05, Color: theme.DiskSegmentColors[4]},
					{Percent: 0.02, Color: theme.DiskSegmentColors[5]},
					{Percent: 45.93, Color: theme.DiskOtherFill},
				},
			}
			m := meterTestMenu(t, []Item{item}, 260)
			canvas := drawMeterAtScale(m, scale)

			contentX := int32(theme.MenuTextIndent) * scale
			contentW := int32(260)*scale - 2*contentX
			trackY := (theme.MenuBorderWidth + int32(34) - meterTrackGap - theme.MeterTrackHeight) * scale
			midY := trackY + theme.MeterTrackHeight*scale/2

			var rose, teal, other int
			for x := contentX; x < contentX+contentW; x++ {
				switch redAt(canvas, x, midY) {
				case theme.DiskSegmentColors[4].R:
					rose++
				case theme.DiskSegmentColors[5].R:
					teal++
				case theme.DiskOtherFill.R:
					other++
				}
			}
			if rose < int(scale) {
				t.Errorf("dusty rose slice pixels = %d, want >= %d", rose, scale)
			}
			if teal < int(scale) {
				t.Errorf("muted teal slice pixels = %d, want >= %d", teal, scale)
			}
			if other < 10*int(scale) {
				t.Errorf("other slice pixels = %d, want >= %d", other, 10*scale)
			}
		})
	}
}
