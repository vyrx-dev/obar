package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

func TestDrawTrayLayout(t *testing.T) {
	canvas := &render.Canvas{
		Pix:    make([]byte, 1920*28*4),
		W:      1920,
		H:      28,
		Stride: 1920 * 4,
	}
	entries := []tray.Entry{
		{Placeholder: true, Target: tray.Target{Service: "one", Path: "/StatusNotifierItem"}},
		{Placeholder: true, Target: tray.Target{Service: "two", Path: "/StatusNotifierItem"}},
	}
	const rightLimit = int32(1900)
	left, hits := DrawTray(canvas, entries, 1, rightLimit)
	if len(hits) != 2 {
		t.Fatalf("got %d hits", len(hits))
	}
	// 4 px group padding, two 12 px icons and one 4 px gap.
	wantLeft := rightLimit - (4*2 + 12*2 + 4)
	if left != wantLeft {
		t.Fatalf("tray left = %d, want %d", left, wantLeft)
	}
	if last := hits[1].Right; last != rightLimit-4 {
		t.Fatalf("last icon right = %d, want %d (4 px padding)", last, rightLimit-4)
	}
	if hits[0].Left != left+4 || hits[1].Left != hits[0].Right+4 {
		t.Fatalf("hit boxes = %+v", hits)
	}
	if hits[0].Left < 0 || hits[1].Right > canvas.W {
		t.Fatalf("hit boxes leave the canvas: %+v", hits)
	}
}

func TestDrawTrayEmptyUsesTheRightLimit(t *testing.T) {
	canvas := &render.Canvas{Pix: make([]byte, 100*theme.BarHeight*4), W: 100, H: theme.BarHeight, Stride: 100 * 4}
	if left, hits := DrawTray(canvas, nil, 1, 80); left != canvas.W || hits != nil {
		t.Fatalf("empty tray = (%d, %v), want (%d, nil)", left, hits, canvas.W)
	}
}

func TestDrawTrayDrawerChevronOnly(t *testing.T) {
	canvas := newIconCanvas()
	faces := iconFaces(t)
	if !faces.HasChevronIcon(trayChevronIcon) {
		t.Skipf("18 px chevron face has no %U", trayChevronIcon)
	}
	const rightLimit = int32(1900)
	left, hits := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, false)
	if want := rightLimit - 20; left != want {
		t.Fatalf("drawer left = %d, want %d", left, want)
	}
	if hits != nil {
		t.Fatalf("collapsed drawer has icon hits: %+v", hits)
	}
	minX, _, maxX, maxY, ok := inkBounds(canvas, left, rightLimit)
	if !ok {
		t.Fatal("drawer drew no chevron")
	}
	// The measured 18 px ink is right-aligned to the slot's icon edge, so the
	// last ink pixel sits one short of rightLimit - TrayPadding.
	if got := maxX + 1; got != rightLimit-theme.TrayPadding {
		t.Fatalf("chevron ink right = %d, want %d", got, rightLimit-theme.TrayPadding)
	}
	// The normal row's last icon ends at the same ink edge, so both modes keep
	// the identical module gap to nix.
	normal := newIconCanvas()
	_, normalHits := DrawTray(normal, []tray.Entry{{Placeholder: true}}, 1, rightLimit)
	if len(normalHits) != 1 || normalHits[0].Right != maxX+1 {
		t.Fatalf("icon-row ink right = %d, chevron ink right = %d", normalHits[0].Right, maxX+1)
	}
	if minX < left+theme.TrayPadding {
		t.Fatalf("chevron ink starts at %d, outside the 12 px slot", minX)
	}
	if width := maxX - minX + 1; width < 3 || width > 8 {
		t.Fatalf("chevron ink width = %d, want the MDI 5 px shape", width)
	}
	if centre := canvas.H / 2; maxY < centre-1 || maxY > centre+7 {
		t.Fatalf("chevron ink ends at y=%d, not centred on %d", maxY, centre)
	}
	if !hasExactInk(canvas, theme.ModuleForeground) {
		t.Fatal("chevron is not drawn in the exact module foreground")
	}
}

func TestDrawTrayDrawerKeepsTheChevronAndPutsIconsLeft(t *testing.T) {
	canvas := newIconCanvas()
	faces := iconFaces(t)
	entries := []tray.Entry{
		{Placeholder: true, Target: tray.Target{Service: "one", Path: "/StatusNotifierItem"}},
		{Placeholder: true, Target: tray.Target{Service: "two", Path: "/StatusNotifierItem"}},
	}
	const rightLimit = int32(1900)
	collapsedLeft, _ := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, false)
	fullLeft, hits := DrawTrayDrawer(canvas, faces, entries, 1, rightLimit, true)
	if len(hits) != 2 {
		t.Fatalf("expanded hits = %d, want 2", len(hits))
	}
	// The chevron keeps its right-edge slot; icons sit to its left, the last
	// icon one 4 px gap after the chevron ink.
	chevronRight := rightLimit - theme.TrayPadding
	chevronLeft := chevronRight - trayChevronInkWidth(faces, 1)
	if want := chevronLeft - theme.TrayIconGap; hits[1].Right != want {
		t.Fatalf("last icon ink right = %d, want %d", hits[1].Right, want)
	}
	if want := hits[0].Left - theme.TrayPadding; fullLeft != want {
		t.Fatalf("expanded left = %d, want %d", fullLeft, want)
	}
	if fullLeft >= collapsedLeft {
		t.Fatalf("expanded left = %d did not grow from %d", fullLeft, collapsedLeft)
	}
	for _, hit := range hits {
		if hit.Right > chevronLeft {
			t.Fatalf("an icon crosses into the chevron ink: %+v", hit)
		}
	}
}

func TestDrawTrayDrawerFallsBackToTheIconFaceThenText(t *testing.T) {
	const rightLimit = int32(1900)

	// A face with no F0141 falls through to U+F104 on the 13 px Icon face.
	canvas := newIconCanvas()
	faces := iconFaces(t)
	textFace, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.TrayChevronSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	faces.Chevron = textFace
	if faces.HasChevronIcon(trayChevronIcon) {
		t.Skip("the 18 px face unexpectedly has the chevron glyph")
	}
	if !hasModuleIcon(faces, trayChevronFallbackIcon) {
		t.Skipf("13 px icon face has no %U", trayChevronFallbackIcon)
	}
	DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, false)
	if _, _, maxX, _, ok := inkBounds(canvas, rightLimit-20, rightLimit); !ok || maxX+1 != rightLimit-theme.TrayPadding {
		t.Fatalf("13 px fallback chevron ink right = %d, want %d", maxX+1, rightLimit-theme.TrayPadding)
	}

	// Neither face has a chevron: the text label is still drawn.
	canvas = newIconCanvas()
	faces = iconFaces(t)
	faces.Chevron = nil
	faces.Icon, err = render.LoadFace(theme.WorkspaceFontPattern, float64(theme.ModuleIconSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	left, _ := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, false)
	if _, _, _, _, ok := inkBounds(canvas, left, rightLimit); !ok {
		t.Fatal("a missing chevron glyph drew neither the glyph nor the text label")
	}
	if inkInColourRegion(canvas, rightLimit-theme.TrayPadding, rightLimit) {
		t.Fatal("text fallback overran the right padding into the nix gap")
	}
}

func inkInColourRegion(canvas *render.Canvas, x0, x1 int32) bool {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	for y := int32(0); y < canvas.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if !(r == theme.BarBackground.R && g == theme.BarBackground.G && b == theme.BarBackground.B) {
				return true
			}
		}
	}
	return false
}

// hasExactInk reports an opaque, fully covered pixel of want. The 18 px
// chevron's 2 px stroke reaches full coverage.
func hasExactInk(canvas *render.Canvas, want color.RGBA) bool {
	for y := int32(0); y < canvas.H; y++ {
		for x := int32(0); x < canvas.W; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			if canvas.Pix[offset] == want.B && canvas.Pix[offset+1] == want.G &&
				canvas.Pix[offset+2] == want.R && canvas.Pix[offset+3] == want.A {
				return true
			}
		}
	}
	return false
}
