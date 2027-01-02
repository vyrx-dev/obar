package menu

import (
	"image/color"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// activeMarkTestMenu builds a settled bottom-anchored card with faces loaded at
// the same physical scale the renderer uses on HiDPI outputs.
func activeMarkTestMenu(t *testing.T, scale int32, items []Item, width int32) *Menu {
	t.Helper()
	opaqueSurface(t)
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("bold font unavailable: %v", err)
	}
	faces := &render.FaceSet{Primary: primary, Bold: bold}
	if fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize*scale)); err == nil {
		faces.Fallback = fallback
	}
	if large, err := render.LoadFace(theme.NerdFontPattern, float64(16*scale)); err == nil {
		faces.Large = large
	}
	m := &Menu{
		cardWidth:  width,
		height:     100,
		surfaceW:   width,
		surfaceH:   100,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      scale,
		faces:      faces,
		placement:  theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight},
		items:      items,
		hover:      -1,
		open:       true,
		background: theme.MenuBackground,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	return m
}

func drawActiveMarkTest(m *Menu) *render.Canvas {
	width, height := m.cardWidth*m.scale, m.surfaceH*m.scale
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, m.scale)
	return canvas
}

func activeMarkCardRect(m *Menu) rect {
	state := m.drawState.Load()
	width, height := m.cardWidth*m.scale, m.surfaceH*m.scale
	card, _, ok := m.cardRects(state, width, height, m.scale, 1)
	if !ok {
		panic("card rect unavailable")
	}
	return card
}

func markInkBounds(canvas *render.Canvas, x0, y0, x1, y1 int32) (minX, minY, maxX, maxY int32, ok bool) {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	if y1 > canvas.H {
		y1 = canvas.H
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset] == theme.MenuBackground.B &&
				canvas.Pix[offset+1] == theme.MenuBackground.G &&
				canvas.Pix[offset+2] == theme.MenuBackground.R {
				continue
			}
			if !ok {
				minX, maxX, minY, maxY, ok = x, x, y, y, true
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minX, minY, maxX, maxY, ok
}

func markInkColorIn(canvas *render.Canvas, x0, y0, x1, y1 int32, want color.RGBA) bool {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	if y1 > canvas.H {
		y1 = canvas.H
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := y*canvas.Stride + x*4
			if canvas.Pix[offset] == want.B && canvas.Pix[offset+1] == want.G &&
				canvas.Pix[offset+2] == want.R && canvas.Pix[offset+3] == want.A {
				return true
			}
		}
	}
	return false
}

// TestActiveMarkReservesMeasuredGlyphAndGapAt1xAnd2x pins the inline sage
// check: it follows the ellipsized label after the themed gap, stays on the
// primary label baseline on two-line rows, and keeps the same foreground tone.
func TestActiveMarkReservesMeasuredGlyphAndGapAt1xAnd2x(t *testing.T) {
	label := strings.Repeat("very long network name ", 8)
	for _, scale := range []int32{1, 2} {
		item := Item{
			ID:          "connected",
			Label:       label,
			Detail:      "5 GHz · 192.168.1.8 · 75%",
			DetailQuiet: true,
			ActiveMark:  true,
			Height:      46,
		}
		m := activeMarkTestMenu(t, scale, []Item{item}, 300)
		canvas := drawActiveMarkTest(m)

		card := activeMarkCardRect(m)
		contentX := card.x + m.textIndentValue()*scale
		contentW := card.w - 2*m.textIndentValue()*scale
		rowTop := card.y + m.contentTopLocked()*scale
		rowHeight := int32(46) * scale
		gap := theme.MenuActiveMarkGap * scale
		markWidth := activeMarkWidth(m.faces, scale)
		if theme.MenuActiveMarkGap != 6 {
			t.Fatalf("MenuActiveMarkGap = %d, want 6 logical px", theme.MenuActiveMarkGap)
		}

		fitted := fitText(m.faces, label, contentW-markWidth-gap)
		fittedWidth := int32(m.faces.MeasureStringBold(fitted))
		if fittedWidth > contentW-markWidth-gap {
			t.Fatalf("scale %d fitted label width = %d, want at most %d",
				scale, fittedWidth, contentW-markWidth-gap)
		}
		ascent, descent, _ := m.faces.Metrics()
		labelArea := int32(26) * scale
		labelBaseline := rowTop + (labelArea+int32(ascent)-int32(descent))/2
		markX := contentX + fittedWidth + gap

		minX, _, maxX, maxY, ok := markInkBounds(canvas,
			markX-2*scale, labelBaseline-int32(ascent)-2*scale,
			markX+markWidth+2*scale, labelBaseline+int32(descent)+2*scale)
		if !ok {
			t.Fatalf("scale %d active mark drew no ink at x=%d", scale, markX)
		}
		if minX < contentX+fittedWidth+gap-2*scale {
			t.Fatalf("scale %d mark starts at x=%d, too close to label end %d",
				scale, minX, contentX+fittedWidth)
		}
		if maxX > markX+markWidth+2*scale {
			t.Fatalf("scale %d mark ends at x=%d, past measured advance end %d",
				scale, maxX, markX+markWidth)
		}
		if maxY >= rowTop+rowHeight/2 {
			t.Fatalf("scale %d mark bottom y=%d sits on the row centre %d instead of the label baseline %d",
				scale, maxY, rowTop+rowHeight/2, labelBaseline)
		}
		if maxY > labelBaseline+scale || maxY < labelBaseline-6*scale {
			t.Fatalf("scale %d mark bottom y=%d does not align with label baseline %d", scale, maxY, labelBaseline)
		}
		if !markInkColorIn(canvas, markX-2*scale, labelBaseline-int32(ascent)-2*scale,
			markX+markWidth+2*scale, labelBaseline+int32(descent)+2*scale, theme.AccentForeground) {
			t.Fatalf("scale %d active mark did not use theme.AccentForeground", scale)
		}
		// No row fill appears behind the mark row.
		pixel := canvasPixel(canvas, card.x+4*scale, rowTop+rowHeight/2)
		if pixel.R != theme.MenuBackground.R || pixel.G != theme.MenuBackground.G || pixel.B != theme.MenuBackground.B {
			t.Fatalf("scale %d marked row painted a fill behind the row: %+v", scale, pixel)
		}
	}
}

// TestActiveMarkVsUnmarkedAt1xAnd2x proves the reservation is conditional and
// that the unmarked row keeps the full label column.
func TestActiveMarkVsUnmarkedAt1xAnd2x(t *testing.T) {
	label := strings.Repeat("very long network name ", 8)
	for _, scale := range []int32{1, 2} {
		marked := activeMarkTestMenu(t, scale, []Item{{
			Label: label, Height: theme.MenuRowHeight, ActiveMark: true,
		}}, 300)
		unmarked := activeMarkTestMenu(t, scale, []Item{{
			Label: label, Height: theme.MenuRowHeight,
		}}, 300)
		contentW := marked.cardWidth*scale - 2*marked.textIndentValue()*scale
		gap := theme.MenuActiveMarkGap * scale
		markWidth := activeMarkWidth(marked.faces, scale)
		markedText := fitText(marked.faces, label, contentW-markWidth-gap)
		unmarkedText := fitText(unmarked.faces, label, contentW)
		markedWidth := marked.faces.MeasureStringBold(markedText)
		unmarkedWidth := unmarked.faces.MeasureStringBold(unmarkedText)
		if unmarkedWidth <= markedWidth {
			t.Fatalf("scale %d unmarked width %d is not wider than marked %d",
				scale, unmarkedWidth, markedWidth)
		}

		// The unmarked row has no mark ink after its full label.
		canvas := drawActiveMarkTest(unmarked)
		card := activeMarkCardRect(unmarked)
		contentX := card.x + unmarked.textIndentValue()*scale
		rowTop := card.y + unmarked.contentTopLocked()*scale
		rowHeight := int32(theme.MenuRowHeight) * scale
		ascent, descent, _ := unmarked.faces.Metrics()
		labelBaseline := rowTop + (rowHeight+int32(ascent)-int32(descent))/2
		startX := contentX + int32(unmarkedWidth) + gap
		if _, _, _, _, ok := markInkBounds(canvas, startX, labelBaseline-int32(ascent),
			contentX+contentW, labelBaseline+int32(descent)); ok {
			t.Fatalf("scale %d unmarked row drew ink after its label", scale)
		}

		// The marked row shows the mark at the reserved position.
		canvas = drawActiveMarkTest(marked)
		card = activeMarkCardRect(marked)
		contentX = card.x + marked.textIndentValue()*scale
		rowTop = card.y + marked.contentTopLocked()*scale
		labelBaseline = rowTop + (rowHeight+int32(ascent)-int32(descent))/2
		markX := contentX + int32(markedWidth) + gap
		if _, _, _, _, ok := markInkBounds(canvas, markX-2*scale, labelBaseline-int32(ascent)-2*scale,
			markX+markWidth+2*scale, labelBaseline+int32(descent)+2*scale); !ok {
			t.Fatalf("scale %d marked row drew no active mark", scale)
		}
	}
}

// TestActiveMarkLongAudioDetailWithActionsKeepsTrailingLayout covers a long
// audio device name with a detail continuation, a trailing status and action
// buttons. The mark and gap reserve before ellipsizing, the secondary line
// accounts for the mark width, and statuses and actions stay visible.
func TestActiveMarkLongAudioDetailWithActionsKeepsTrailingLayout(t *testing.T) {
	label := strings.Repeat("Broadcast Studio Monitor ", 5)
	secondary := "· " + strings.Repeat("Analog Stereo Active Port Detail ", 4)
	for _, scale := range []int32{1, 2} {
		item := Item{
			ID:          "device",
			Label:       label,
			Secondary:   secondary,
			Icon:        '\U000F04C3',
			LargeIcon:   true,
			ActiveMark:  true,
			Trailing:    "playing",
			ActionID:    "select",
			ActionIcon:  '\uf011',
			ActionID2:   "forget",
			ActionIcon2: '\uf1f8',
			Height:      theme.VolumePickerRowHeight,
		}
		m := activeMarkTestMenu(t, scale, []Item{item}, theme.VolumePickerWidth)
		canvas := drawActiveMarkTest(m)

		card := activeMarkCardRect(m)
		contentX := card.x + m.textIndentValue()*scale
		contentW := card.w - 2*m.textIndentValue()*scale
		rightEdge := card.x + card.w - m.textIndentValue()*scale
		rowTop := card.y + m.contentTopLocked()*scale
		rowHeight := int32(theme.VolumePickerRowHeight) * scale
		labelX := contentX + m.plainIconLabelOffset(item, m.faces, item.Icon, scale)

		actions := plainRowActions(item)
		actionColumn := rowActionColumn(len(actions)) * scale
		trailingColumn := actionColumn + theme.MenuIconGap*scale +
			int32(m.faces.MeasureStringBold(item.Trailing))
		textWidth := contentW - trailingColumn - (labelX - contentX)
		gap := theme.MenuActiveMarkGap * scale
		markWidth := activeMarkWidth(m.faces, scale)
		markReserve := markWidth + gap

		reserve := int32(m.faces.MeasureStringBold(item.Secondary))
		if reserve > textWidth/2 {
			reserve = textWidth / 2
		}
		labelWidth := textWidth - reserve - 8*scale - markReserve
		fittedLabel := fitText(m.faces, item.Label, labelWidth)
		labelMeasure := int32(m.faces.MeasureStringBold(fittedLabel))
		remaining := textWidth - labelMeasure - markReserve - 8*scale
		if remaining <= 0 {
			t.Fatalf("scale %d secondary has no room left: %d", scale, remaining)
		}
		fittedSecondary := fitText(m.faces, item.Secondary, remaining)
		secondaryEnd := labelX + labelMeasure + markReserve + 8*scale +
			int32(m.faces.MeasureStringBold(fittedSecondary))
		limit := labelX + textWidth
		if secondaryEnd > limit {
			t.Fatalf("scale %d secondary ends at %d past text limit %d", scale, secondaryEnd, limit)
		}

		ascent, descent, _ := m.faces.Metrics()
		labelBaseline := rowTop + (rowHeight+int32(ascent)-int32(descent))/2
		markX := labelX + labelMeasure + gap
		if _, _, _, _, ok := markInkBounds(canvas, markX-2*scale, labelBaseline-int32(ascent)-2*scale,
			markX+markWidth+2*scale, labelBaseline+int32(descent)+2*scale); !ok {
			t.Fatalf("scale %d long-label row lost its active mark", scale)
		}

		// Trailing status stays right-aligned left of the action buttons.
		trailingRight := rowTrailingRight(rightEdge, actionColumn, scale)
		trailingWidth := int32(m.faces.MeasureStringBold(item.Trailing))
		if !paintedIn(canvas, trailingRight-trailingWidth-2*scale, trailingRight,
			labelBaseline-int32(ascent)-2*scale, labelBaseline+int32(descent)+2*scale) {
			t.Fatalf("scale %d long-label row lost its trailing status", scale)
		}

		// Both action buttons keep their own painted glyphs.
		buttonSize := int32(28) * scale
		buttonY := rowTop + (rowHeight-buttonSize)/2
		for index := range actions {
			buttonX := card.x + rowActionLeft(m.cardWidth, int32(index))*scale
			if !paintedIn(canvas, buttonX+4*scale, buttonX+buttonSize-4*scale,
				buttonY+4*scale, buttonY+buttonSize-4*scale) {
				t.Fatalf("scale %d action button %d lost its glyph", scale, index)
			}
		}
	}
}

// TestActiveMarkLongAudioDetailStaysInTextColumn catches a secondary line that
// forgets the mark reservation: with no trailing action, the ellipsized detail
// must still end inside the row's text column.
func TestActiveMarkLongAudioDetailStaysInTextColumn(t *testing.T) {
	label := strings.Repeat("Broadcast Studio Monitor ", 5)
	secondary := "· " + strings.Repeat("Analog Stereo Active Port Detail ", 4)
	for _, scale := range []int32{1, 2} {
		item := Item{
			ID:         "device",
			Label:      label,
			Secondary:  secondary,
			Icon:       '\U000F04C3',
			LargeIcon:  true,
			ActiveMark: true,
			Height:     theme.VolumePickerRowHeight,
		}
		m := activeMarkTestMenu(t, scale, []Item{item}, theme.VolumePickerWidth)
		canvas := drawActiveMarkTest(m)
		card := activeMarkCardRect(m)
		contentX := card.x + m.textIndentValue()*scale
		contentW := card.w - 2*m.textIndentValue()*scale
		rowTop := card.y + m.contentTopLocked()*scale
		rowHeight := int32(theme.VolumePickerRowHeight) * scale
		_, _, maxX, _, ok := markInkBounds(canvas, contentX, rowTop, contentX+contentW+20*scale, rowTop+rowHeight)
		if !ok {
			t.Fatalf("scale %d long audio detail row drew no ink", scale)
		}
		if maxX > contentX+contentW {
			t.Fatalf("scale %d audio detail ink ends at x=%d past text column end %d",
				scale, maxX, contentX+contentW)
		}
	}
}

// TestActiveMarkKeepsCheckToneOnHoverAndNoRowFill: hover brightens the label
// only; the row has no hover band and the mark stays theme.AccentForeground.
func TestActiveMarkKeepsCheckToneOnHoverAndNoRowFill(t *testing.T) {
	item := Item{
		ID:         "selected",
		Label:      "Studio Monitor",
		ActiveMark: true,
		Height:     theme.MenuRowHeight,
	}
	m := activeMarkTestMenu(t, 1, []Item{item}, 300)
	canvas := drawActiveMarkTest(m)
	card := activeMarkCardRect(m)
	contentX := card.x + m.textIndentValue()
	rowTop := card.y + m.contentTopLocked()
	gap := theme.MenuActiveMarkGap
	markWidth := activeMarkWidth(m.faces, 1)
	fittedWidth := m.faces.MeasureStringBold("Studio Monitor")
	markX := contentX + int32(fittedWidth) + gap
	ascent, descent, _ := m.faces.Metrics()
	baseline := rowTop + (int32(theme.MenuRowHeight)+int32(ascent)-int32(descent))/2
	if !markInkColorIn(canvas, markX-2, baseline-int32(ascent)-2, markX+markWidth+2,
		baseline+int32(descent)+2, theme.AccentForeground) {
		t.Fatal("resting active mark does not use theme.AccentForeground")
	}

	m.hover = 0
	m.publishDrawStateLocked()
	canvas = drawActiveMarkTest(m)
	if !markInkColorIn(canvas, markX-2, baseline-int32(ascent)-2, markX+markWidth+2,
		baseline+int32(descent)+2, theme.AccentForeground) {
		t.Fatal("hovered active mark changed away from theme.AccentForeground")
	}
	if got := canvasPixel(canvas, card.x+4, rowTop+int32(theme.MenuRowHeight)/2); got != theme.MenuBackground {
		t.Fatalf("hovered active-mark row painted a fill: %+v", got)
	}
}

// TestActiveMarkVectorFallbackWhenGlyphMissing checks the vector check used
// when no loaded face supports U+2713.
func TestActiveMarkVectorFallbackWhenGlyphMissing(t *testing.T) {
	empty := &render.FaceSet{}
	if got := activeMarkWidth(empty, 1); got != 6 {
		t.Fatalf("fallback mark width = %d, want 6 logical px", got)
	}
	canvas := &render.Canvas{Pix: make([]byte, 20*20*4), W: 20, H: 20, Stride: 20 * 4}
	canvas.Fill(theme.MenuBackground)
	drawActiveMark(canvas, empty, 4, 15, 1, theme.AccentForeground)
	minX, minY, maxX, maxY, ok := markInkBounds(canvas, 0, 0, 20, 20)
	if !ok {
		t.Fatal("vector fallback check drew no ink")
	}
	if minX < 4 || maxX > 9 || minY < 9 || maxY > 15 {
		t.Fatalf("vector fallback bounds = (%d,%d)-(%d,%d), want inside (4,9)-(9,15)",
			minX, minY, maxX, maxY)
	}
}

// TestOrdinaryBoxStillDrawsFillAndOutline preserves the normal Box path after
// the retired accent branch: a boxed group keeps its frosted fill and hairline.
func TestOrdinaryBoxStillDrawsFillAndOutline(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		m := activeMarkTestMenu(t, scale, []Item{
			{Spacer: true, Height: 6, Box: true, BoxStart: true},
			{Box: true, Height: 36, Label: "account"},
			{Spacer: true, Height: 6, Box: true, BoxEnd: true},
		}, 260)
		m.SetBoxFill(theme.MenuBoxFill)
		canvas := drawActiveMarkTest(m)
		card := activeMarkCardRect(m)
		boxX := card.x + m.boxInsetValue()*scale
		boxY := card.y + m.contentTopLocked()*scale
		boxW := card.w - 2*m.boxInsetValue()*scale
		fill := glassOver(theme.MenuBoxFill, theme.MenuBackground)
		if got := canvasPixel(canvas, boxX+6*scale, boxY+12*scale); got != fill {
			t.Fatalf("scale %d ordinary box fill = %+v, want %+v", scale, got, fill)
		}
		if got := redAt(canvas, boxX+boxW/2, boxY); got != theme.MenuDivider.R {
			t.Fatalf("scale %d ordinary box top border red = %#x, want divider %#x",
				scale, got, theme.MenuDivider.R)
		}
	}
}
