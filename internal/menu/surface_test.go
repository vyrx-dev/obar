package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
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
	m.SetCornerRadius(theme.MenuCornerRadius)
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
		t.Fatalf("rounded corner alpha = %d, want 0", got)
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

// TestPromptCardIsCompactContentHeight pins the focused prompt to its content:
// one name row, one field, one action row, a reserved error line and the shared
// padding. A taller card would be the list-height panel the owner rejected.
func TestPromptCardIsCompactContentHeight(t *testing.T) {
	plain := promptCardHeight(false)
	withError := promptCardHeight(true)
	if plain != 2*promptPadding+promptNameRow+promptGap+promptFieldRow+promptActionGap+promptActionRow {
		t.Fatalf("plain prompt card = %d px, want its content height", plain)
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
