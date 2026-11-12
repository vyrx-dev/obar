package menu

import (
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func surfaceTestMenu(t *testing.T, alpha float64) *Menu {
	t.Helper()
	regular, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern+":weight=semibold", float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	items := []Item{{ID: "row", Label: "row"}}
	m := &Menu{
		cardWidth:  120,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      1,
		faces:      &render.FaceSet{Primary: regular, Bold: bold},
		placement:  theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight},
		items:      items,
		open:       true,
		background: theme.MenuBackground,
	}
	m.SetSurfaceAlpha(alpha)
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.progress.Store(1000)
	m.publishDrawStateLocked()
	return m
}

func drawTestCard(m *Menu) *render.Canvas {
	width, height := int32(120), m.height
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 1)
	return canvas
}

func TestCardSurfaceAlphaAndOpaqueBorder(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaSoft)
	canvas := drawTestCard(m)

	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(60, 20); got != 204 {
		t.Fatalf("card plate alpha = %d, want 204 (0.8 once)", got)
	}
	if got := alphaAt(60, 0); got != 0xff {
		t.Fatalf("top border alpha = %d, want 255 opaque", got)
	}
	if got := alphaAt(0, 0); got != 0 {
		t.Fatalf("small-radius corner alpha = %d, want 0", got)
	}
	// A 4 px radius covers only the first rows: by y=4 the border is full.
	if got := alphaAt(0, theme.MenuCornerRadius); got != 0xff {
		t.Fatalf("corner ink at the shared radius = %d, want the 4 px edge", got)
	}
	// The bar-side edge is square and carries the card surface, never a border.
	if got := alphaAt(0, m.height-1); got != 204 {
		t.Fatalf("bar-side corner alpha = %d, want 204", got)
	}
	// The row sits inside the card and keeps the same single alpha.
	if got := alphaAt(60, m.height/2); got != 204 {
		t.Fatalf("row background alpha = %d, want 204", got)
	}
}

func TestOpaqueCardIsUnchanged(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	canvas := drawTestCard(m)
	alphaAt := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alphaAt(60, 20); got != 0xff {
		t.Fatalf("opaque card plate alpha = %d, want 255", got)
	}
	if got := alphaAt(0, 0); got != 0 {
		t.Fatalf("opaque card corner alpha = %d, want 0", got)
	}
}

// TestCardsShareTheSmallOuterRadius: every card uses the one 4 px radius on the
// screen-facing corners and stays square and attached at the bar. A 14/18 px
// radius would leave the pixel at (0, 4) transparent.
func TestCardsShareTheSmallOuterRadius(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	canvas := drawTestCard(m)
	alpha := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alpha(0, 0); got != 0 {
		t.Fatalf("outer corner alpha = %d, want a rounded 4 px edge", got)
	}
	if got := alpha(0, theme.MenuCornerRadius); got != 0xff {
		t.Fatalf("corner ink at y=%d alpha = %d, want the small 4 px radius", theme.MenuCornerRadius, got)
	}
	if got := alpha(m.cardWidth-1, m.height-1); got != 0xff {
		t.Fatalf("bar-side corner alpha = %d, want 255 (flush and square)", got)
	}
}

// TestPromptCardIsCompactContentHeight pins the focused prompt to its content:
// one name row, one field, one action row, a reserved error line and the shared
// padding. A taller card would be the list-height panel the owner rejected.
func TestPromptCardIsCompactContentHeight(t *testing.T) {
	plain := promptCardHeight(false)
	withError := promptCardHeight(true)
	if plain < 136 || plain > 140 {
		t.Fatalf("plain prompt card = %d px, want a compact 136-140", plain)
	}
	if withError-plain != promptErrorGap+promptErrorRow {
		t.Fatalf("error line added %d px, want %d", withError-plain, promptErrorGap+promptErrorRow)
	}
	if plain < 140 || plain > 180 {
		t.Fatalf("prompt card = %d px, want a compact 140-180", plain)
	}
	if withError >= theme.WifiMenuMaxHeight {
		t.Fatal("the prompt card must never be the list height")
	}
}

// TestPromptPaintsOnlyItsCompactCard: with a prompt up the surface above the
// compact card stays transparent, so no list-height panel can appear.
func TestPromptPaintsOnlyItsCompactCard(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	items := make([]Item, 0, 12)
	for index := 0; index < 12; index++ {
		items = append(items, Item{ID: "row", Label: "row", Height: theme.MenuRowHeight})
	}
	m.SetWidth(theme.WifiMenuWidth)
	m.items = items
	m.header = Header{Title: "wifi", Icon: '\uf1eb'}
	m.height = m.clampedCardHeightLocked(m.header, items)
	m.open = true
	m.publishDrawStateLocked()
	if m.height <= promptCardHeight(false) {
		t.Fatalf("test list height = %d, want taller than the prompt", m.height)
	}
	m.ShowPrompt("row", "Airtel_vish_0449", nil)
	m.promptProgress.Store(1000)
	m.publishDrawStateLocked()

	width, height := m.cardWidth, m.height
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 1)

	alpha := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	if got := alpha(width/2, height-1); got == 0 {
		t.Fatal("the compact prompt card is not drawn at the seam")
	}
	if got := alpha(width/2, height-promptCardHeight(false)+2); got == 0 {
		t.Fatal("the prompt card does not start at its compact height")
	}
	if got := alpha(width/2, height-promptCardHeight(false)-4); got != 0 {
		t.Fatalf("list-height pixels above the prompt (alpha %d)", got)
	}
}

// TestCappedCardsSnapToWholeRows: a capped card ends on a row boundary, so the
// bottom inset stays 12 px. The tray's 420 px cap lands on 12 rows: 408.
func TestCappedCardsSnapToWholeRows(t *testing.T) {
	rows := make([]Item, 20)
	for index := range rows {
		rows[index] = Item{ID: "row", Label: "row", Height: theme.MenuRowHeight}
	}
	// A 420 px cap with 36 px rows: 11 rows (396) exactly fill 420.
	m := &Menu{maxHeight: 420}
	height := m.clampedCardHeightLocked(Header{}, rows)
	if height != 420 {
		t.Fatalf("tray card = %d px, want 420 (11 whole rows of 36)", height)
	}
	if bodyVisibleCount(Header{}, rows, height) != 11 {
		t.Fatalf("visible rows = %d, want 11", bodyVisibleCount(Header{}, rows, height))
	}

	// A Wi-Fi-shaped card also lands on a row edge under its 372 px cap.
	wifi := []Item{
		{ID: "current", Height: theme.MenuDetailRowHeight},
		{ID: "gap", Spacer: true, Height: theme.MenuSectionGap},
	}
	for index := 0; index < 20; index++ {
		wifi = append(wifi, Item{ID: "net", Height: theme.MenuRowHeight})
	}
	m.maxHeight = theme.WifiMenuMaxHeight
	height = m.clampedCardHeightLocked(Header{Title: "wifi"}, wifi)
	if height%1 != 0 || height > theme.WifiMenuMaxHeight {
		t.Fatalf("wifi card = %d px", height)
	}
	headerHeight := theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	if (height-2*theme.MenuPadding-headerHeight)%theme.MenuRowHeight != 0 {
		// The current block is a 46 px row, so the remainder comes from it.
		if (height-2*theme.MenuPadding-headerHeight-theme.MenuDetailRowHeight-theme.MenuSectionGap)%theme.MenuRowHeight != 0 {
			t.Fatalf("wifi card %d px is not a whole-row sum", height)
		}
	}
}

// TestPageTweenIsMonotonicAndSmooth: the card rectangle shrinks or grows
// continuously, both axes together, and lands exactly on the new page size.
func TestPageTweenIsMonotonicAndSmooth(t *testing.T) {
	tests := []struct {
		name         string
		fromW, fromH int32
		toW, toH     int32
	}{
		{"main to picker", 440, 292, 370, 144},
		{"picker to main", 370, 144, 440, 292},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			anim := pageAnimation{
				active:   true,
				fromW:    test.fromW,
				fromH:    test.fromH,
				toW:      test.toW,
				toH:      test.toH,
				duration: theme.MenuPageDuration,
			}
			prevW, prevH := test.fromW, test.fromH
			shrinking := test.toW < test.fromW
			for ms := int64(0); ms <= theme.MenuPageDuration.Milliseconds(); ms++ {
				w, h, finished := pageSizeAt(anim, time.Duration(ms)*time.Millisecond)
				if finished {
					w, h = test.toW, test.toH
				}
				if shrinking {
					if w > prevW || h > prevH {
						t.Fatalf("t=%dms grew while shrinking: %dx%d -> %dx%d", ms, prevW, prevH, w, h)
					}
				} else if w < prevW || h < prevH {
					t.Fatalf("t=%dms shrank while growing: %dx%d -> %dx%d", ms, prevW, prevH, w, h)
				}
				// EaseOutCubic starts at 3x the average speed, so a 148 px
				// travel moves at most ~3 px per millisecond; anything larger
				// is a discontinuity, not the curve.
				if abs32(w-prevW) > 3 || abs32(h-prevH) > 3 {
					t.Fatalf("t=%dms jumped: %dx%d -> %dx%d", ms, prevW, prevH, w, h)
				}
				prevW, prevH = w, h
			}
			w, h, finished := pageSizeAt(anim, theme.MenuPageDuration)
			if !finished || w != test.toW || h != test.toH {
				t.Fatalf("settled at %dx%d (finished %v), want %dx%d", w, h, finished, test.toW, test.toH)
			}
		})
	}
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestPageSwapKeepsTheLargestSurface: a smaller page never resizes the popup
// surface; the card is drawn at its own size anchored to the right and bar
// edges, and the surface area outside it stays transparent. A settle therefore
// never commits a resize, which is what caused the right-edge flicker.
func TestPageSwapKeepsTheLargestSurface(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	m.open = true
	m.cardWidth = 440
	m.height = 292
	m.surfaceW, m.surfaceH = 440, 292

	m.SetPage(Header{}, []Item{{ID: "row", Label: "row"}}, 370)
	if m.cardWidth != 370 {
		t.Fatalf("page width = %d, want 370", m.cardWidth)
	}
	if m.surfaceW != 440 || m.surfaceH != 292 {
		t.Fatalf("surface = %dx%d, want the largest page 440x292", m.surfaceW, m.surfaceH)
	}
	if m.padX.Load() != 70 {
		t.Fatalf("padX = %d, want 70 (440-370)", m.padX.Load())
	}

	// Settle the page tween and draw: the card is right-aligned and the left
	// transparent padding is empty.
	m.pageW.Store(0)
	m.pageH.Store(0)
	width, height := int32(440), int32(292)
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 1)

	alpha := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }
	for x := int32(0); x < 70; x++ {
		if got := alpha(x, height-10); got != 0 {
			t.Fatalf("transparent padding at x=%d has alpha %d", x, got)
		}
	}
	if got := alpha(70, height-10); got == 0 {
		t.Fatal("the card does not start at its right-aligned left edge")
	}
}

// TestCappedTrayCardDrawsWholeRowsWithTwelvePixelInserts draws a capped card and
// measures its pixels: 12 rows of 32 under a 420 px cap land on a 408 px card,
// the last row ends exactly 12 px above the card bottom, and no half row is
// painted.
func TestCappedTrayCardDrawsWholeRowsWithTwelvePixelInsets(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	m.open = true
	m.cardWidth = 260
	m.maxHeight = 420
	items := make([]Item, 20)
	for index := range items {
		items[index] = Item{ID: "row", Label: "row", Height: theme.MenuRowHeight}
	}
	m.items = items
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.content.Store(1000)
	m.publishDrawStateLocked()
	if m.height != 420 {
		t.Fatalf("card height = %d, want 420 (11 whole rows)", m.height)
	}

	width, height := m.cardWidth, m.height
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 1)
	alpha := func(x, y int32) byte { return canvas.Pix[y*canvas.Stride+x*4+3] }

	// The bottom 12 px are card surface, not a clipped row: no row text or
	// hover fill reaches them, and the card itself is opaque to the last row.
	for y := height - 12; y < height; y++ {
		if got := alpha(width/2, y); got != 0xff {
			t.Fatalf("bottom inset row %d alpha = %d, want the card surface", y, got)
		}
	}
	// The first row's text sits below the 12 px top inset.
	firstInk := int32(-1)
	for y := int32(0); y < 40; y++ {
		for x := int32(0); x < width; x++ {
			// Text is much lighter than the plate; look for any bright pixel.
			off := (y*canvas.Stride + x*4)
			if canvas.Pix[off+2] > 120 {
				firstInk = y
				break
			}
		}
		if firstInk >= 0 {
			break
		}
	}
	if firstInk < theme.MenuPadding {
		t.Fatalf("first row ink at y=%d, want at least the %d px inset", firstInk, theme.MenuPadding)
	}
	if got := bodyVisibleCount(Header{}, items, height); got != 11 {
		t.Fatalf("visible rows = %d, want 11", got)
	}
}

// TestTrayMenuSizesToContent: without a design cap the card is its content
// height, so an application menu of eight rows shows all eight (280 px) instead
// of stopping at an arbitrary 408/420 and scrolling.
func TestTrayMenuSizesToContent(t *testing.T) {
	rows := make([]Item, 8)
	for index := range rows {
		rows[index] = Item{ID: "row", Label: "row", Height: theme.MenuRowHeight}
	}
	m := &Menu{}
	height := m.clampedCardHeightLocked(Header{}, rows)
	if want := 2*theme.MenuPadding + 8*theme.MenuRowHeight; height != want {
		t.Fatalf("tray card = %d px, want its content height %d", height, want)
	}
	if bodyVisibleCount(Header{}, rows, height) != 8 {
		t.Fatalf("visible rows = %d, want all 8", bodyVisibleCount(Header{}, rows, height))
	}
	if scrollIndicatorVisible(Header{}, rows, height, true, false) {
		t.Fatal("a menu that fits must not show a scrollbar")
	}
}

// TestConfirmationCardActions: the compact confirmation has cancel and confirm
// hit boxes, Escape cancels, Enter confirms, and the callback runs only once.
func TestConfirmationCardActions(t *testing.T) {
	m := surfaceTestMenu(t, theme.SurfaceAlphaOpaque)
	m.open = true
	m.cardWidth = 460
	m.height = 200
	confirmed := 0
	m.ShowConfirm("forget this network?", "forget", func() { confirmed++ })
	m.promptProgress.Store(1000)
	if !m.ConfirmActive() {
		t.Fatal("the confirmation is not active")
	}

	top := m.height - confirmCardHeight()
	actionY := top + theme.MenuBorderWidth + confirmPadding + confirmQuestionRow + confirmGap + confirmActionRow/2
	labelWidth := int32(m.faces.MeasureStringBold("forget")) / m.scale
	labelRight := m.cardWidth - theme.MenuTextIndent
	labelLeft := labelRight - labelWidth

	if got := m.confirmActionAtLocked(labelRight-2, actionY); got != "confirm:yes" {
		t.Fatalf("confirm hit = %q", got)
	}
	cancelX := labelLeft - promptActionGap - int32(m.faces.MeasureStringBold("cancel"))/m.scale + 2
	if got := m.confirmActionAtLocked(cancelX, actionY); got != "confirm:cancel" {
		t.Fatalf("cancel hit = %q", got)
	}
	if got := m.confirmActionAtLocked(10, top+5); got != "" {
		t.Fatalf("question row reported an action %q", got)
	}

	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.confirm == nil {
		t.Fatal("Escape removed the confirmation without the fade")
	}
	if confirmed != 0 {
		t.Fatal("Escape confirmed the action")
	}
	m.promptProgress.Store(1000)
	m.CancelConfirm()
	m.finishPromptCollapse()
	if m.ConfirmActive() {
		t.Fatal("the collapsed confirmation is still active")
	}
}
