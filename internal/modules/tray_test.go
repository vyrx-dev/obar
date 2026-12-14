package modules

import (
	"image"
	"image/color"
	"math"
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
	collapsedWidth := TrayWidth(faces, nil, 1, true, false)
	left, hits := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, collapsedWidth)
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

func TestDrawTrayDrawerMovesChevronLeftAndPutsIconsRight(t *testing.T) {
	faces := iconFaces(t)
	if !faces.HasChevronIcon(trayChevronIcon) {
		t.Skipf("18 px chevron face has no %U", trayChevronIcon)
	}
	const rightLimit = int32(1900)
	for _, scale := range []int32{1, 2} {
		entries, colors := coloredTrayEntries(scale, 2)
		padding := theme.TrayPadding * scale
		gap := theme.TrayIconGap * scale
		iconSize := theme.TrayIconSize * scale
		inkWidth := trayChevronInkWidth(faces, scale)
		collapsed := TrayWidth(faces, entries, scale, true, false)
		full := TrayWidth(faces, entries, scale, true, true)
		if want := padding*2 + iconSize; collapsed != want {
			t.Fatalf("scale %d collapsed width = %d, want %d", scale, collapsed, want)
		}
		iconsWidth := int32(len(entries))*iconSize + int32(len(entries)-1)*gap

		collapsedCanvas := newIconCanvas()
		collapsedLeft, collapsedHits := DrawTrayDrawer(collapsedCanvas, faces, entries, scale, rightLimit, collapsed)
		if collapsedLeft != rightLimit-collapsed || collapsedHits != nil {
			t.Fatalf("scale %d collapsed = (%d, %v), want left %d and no hits", scale, collapsedLeft, collapsedHits, rightLimit-collapsed)
		}
		collapsedMin, _, collapsedMax, _, ok := inkBounds(collapsedCanvas, collapsedLeft, rightLimit)
		if wantLeft, wantRight := rightLimit-padding-inkWidth, rightLimit-padding; !ok ||
			collapsedMin != wantLeft || collapsedMax+1 != wantRight {
			t.Fatalf("scale %d collapsed chevron ink = %d..%d, want %d..%d", scale, collapsedMin, collapsedMax+1, wantLeft, wantRight)
		}
		for _, c := range colors {
			if hasInkColor(collapsedCanvas, collapsedLeft, rightLimit, c) {
				t.Fatalf("scale %d collapsed drawer drew an icon", scale)
			}
		}

		fullCanvas := newIconCanvas()
		fullLeft, hits := DrawTrayDrawer(fullCanvas, faces, entries, scale, rightLimit, full)
		if fullLeft != rightLimit-full || len(hits) != 2 {
			t.Fatalf("scale %d full = left %d, hits %+v", scale, fullLeft, hits)
		}
		if hits[0].Target.Service != "one" || hits[1].Target.Service != "two" {
			t.Fatalf("scale %d full hits lost identity: %+v", scale, hits)
		}
		wantIconsLeft := rightLimit - padding - iconsWidth
		if hits[0].Left != wantIconsLeft || hits[1].Left != wantIconsLeft+iconSize+gap || hits[1].Right != rightLimit-padding {
			t.Fatalf("scale %d hits = %+v, want right-anchored %d..%d", scale, hits, wantIconsLeft, rightLimit-padding)
		}
		// At full width the chevron ink left is groupLeft+padding, then a 4 px
		// gap, then the right-anchored icon row.
		chevronInkLeft := fullLeft + padding
		chevronInkRight := chevronInkLeft + inkWidth
		if chevronInkRight+gap != hits[0].Left {
			t.Fatalf("scale %d chevron ink right = %d, first icon left = %d, want %d px gap",
				scale, chevronInkRight, hits[0].Left, gap)
		}
		chevronMin, _, chevronMax, _, ok := inkBounds(fullCanvas, fullLeft, hits[0].Left)
		if !ok || chevronMin != chevronInkLeft || chevronMax+1 != chevronInkRight {
			t.Fatalf("scale %d full chevron ink = %d..%d, want %d..%d", scale, chevronMin, chevronMax+1, chevronInkLeft, chevronInkRight)
		}
		if _, _, _, _, ok := inkBounds(fullCanvas, chevronInkRight, hits[0].Left); ok {
			t.Fatalf("scale %d ink leaked into the chevron-to-icon gap", scale)
		}
		if _, _, _, _, ok := inkBounds(fullCanvas, hits[1].Right, rightLimit); ok {
			t.Fatalf("scale %d ink leaked into the right group padding", scale)
		}
		for i, hit := range hits {
			if !hasInkColor(fullCanvas, hit.Left, hit.Right, colors[i]) {
				t.Fatalf("scale %d icon %d missing from its hit box %+v", scale, i, hit)
			}
		}
		if fullLeft >= collapsedLeft {
			t.Fatalf("scale %d full left = %d did not grow past collapsed %d", scale, fullLeft, collapsedLeft)
		}
	}
}

func TestDrawTrayDrawerMidWidthsRevealAnchoredIcons(t *testing.T) {
	faces := iconFaces(t)
	if !faces.HasChevronIcon(trayChevronIcon) {
		t.Skipf("18 px chevron face has no %U", trayChevronIcon)
	}
	const rightLimit = int32(1900)
	for _, scale := range []int32{1, 2} {
		entries, colors := coloredTrayEntries(scale, 2)
		padding := theme.TrayPadding * scale
		gap := theme.TrayIconGap * scale
		inkWidth := trayChevronInkWidth(faces, scale)
		collapsed := TrayWidth(faces, entries, scale, true, false)
		full := TrayWidth(faces, entries, scale, true, true)
		fullCanvas := newIconCanvas()
		fullLeft, fullHits := DrawTrayDrawer(fullCanvas, faces, entries, scale, rightLimit, full)
		if fullLeft != rightLimit-full || len(fullHits) != len(entries) {
			t.Fatalf("scale %d full baseline = left %d, hits %+v", scale, fullLeft, fullHits)
		}

		from := rightLimit - padding
		to := rightLimit - full + padding + inkWidth
		span := full - collapsed
		samples := []int32{
			collapsed + 1,
			collapsed + span/4,
			collapsed + span/2,
			collapsed + 3*span/4,
			full - 1,
		}
		prevChevronRight := from
		for _, width := range samples {
			canvas := newIconCanvas()
			left, hits := DrawTrayDrawer(canvas, faces, entries, scale, rightLimit, width)
			if left != rightLimit-width || hits != nil {
				t.Fatalf("scale %d width %d = left %d, hits %+v, want left %d and no hits",
					scale, width, left, hits, rightLimit-width)
			}
			wantChevronRight := int32(math.Round(float64(from) + float64(to-from)*float64(width-collapsed)/float64(span)))
			if wantChevronRight >= prevChevronRight {
				t.Fatalf("scale %d width %d chevron right = %d did not travel left from %d",
					scale, width, wantChevronRight, prevChevronRight)
			}
			prevChevronRight = wantChevronRight
			wantChevronLeft := wantChevronRight - inkWidth
			clipLeft := left + padding
			if handleRight := wantChevronRight + gap; handleRight > clipLeft {
				clipLeft = handleRight
			}
			clipRight := rightLimit - padding
			if _, _, _, _, ok := inkBounds(canvas, wantChevronRight, wantChevronRight+gap); ok {
				t.Fatalf("scale %d width %d bled ink into the chevron gap", scale, width)
			}
			chevronMin, _, chevronMax, _, ok := inkBounds(canvas, left, clipLeft)
			if !ok || chevronMin != wantChevronLeft || chevronMax+1 != wantChevronRight {
				t.Fatalf("scale %d width %d chevron ink = %d..%d, want %d..%d",
					scale, width, chevronMin, chevronMax+1, wantChevronLeft, wantChevronRight)
			}
			for _, c := range colors {
				if hasInkColor(canvas, 0, clipLeft, c) || hasInkColor(canvas, clipRight, canvas.W, c) {
					t.Fatalf("scale %d width %d drew an icon outside the clip %d..%d",
						scale, width, clipLeft, clipRight)
				}
			}
			if clipLeft < clipRight {
				if !canvasRegionEqual(canvas, fullCanvas, clipLeft, clipRight) {
					t.Fatalf("scale %d width %d changed anchored icon pixels in %d..%d",
						scale, width, clipLeft, clipRight)
				}
				if !hasInkColor(canvas, clipLeft, clipRight, colors[len(colors)-1]) {
					t.Fatalf("scale %d width %d revealed no icon ink", scale, width)
				}
			} else {
				for _, c := range colors {
					if hasInkColor(canvas, 0, canvas.W, c) {
						t.Fatalf("scale %d width %d drew an icon before the chevron revealed it", scale, width)
					}
				}
			}
		}
	}
}

func TestDrawTrayDrawerHandlesTinyWidthsCountChangesAndNoEntries(t *testing.T) {
	faces := iconFaces(t)
	if !faces.HasChevronIcon(trayChevronIcon) {
		t.Skipf("18 px chevron face has no %U", trayChevronIcon)
	}
	const rightLimit = int32(1900)
	entries, colors := coloredTrayEntries(1, 2)
	padding := theme.TrayPadding
	gap := theme.TrayIconGap
	iconSize := theme.TrayIconSize
	collapsed := TrayWidth(faces, entries, 1, true, false)

	for _, width := range []int32{0, 1, collapsed - 1} {
		canvas := newIconCanvas()
		left, hits := DrawTrayDrawer(canvas, faces, entries, 1, rightLimit, width)
		if left != rightLimit-width || hits != nil {
			t.Fatalf("tiny width %d = left %d, hits %+v", width, left, hits)
		}
		if _, _, maxX, _, ok := inkBounds(canvas, 0, canvas.W); !ok || maxX+1 != rightLimit-padding {
			t.Fatalf("tiny width %d chevron right = %d, want %d", width, maxX+1, rightLimit-padding)
		}
		for _, c := range colors {
			if hasInkColor(canvas, 0, canvas.W, c) {
				t.Fatalf("tiny width %d drew an icon", width)
			}
		}
	}

	// No entries: even a width wider than the collapsed slot keeps only the
	// collapsed chevron and publishes no hits.
	canvas := newIconCanvas()
	left, hits := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, 80)
	if left != rightLimit-80 || hits != nil {
		t.Fatalf("empty entries = left %d, hits %+v", left, hits)
	}
	if _, _, maxX, _, ok := inkBounds(canvas, 0, canvas.W); !ok || maxX+1 != rightLimit-padding {
		t.Fatalf("empty entries chevron right = %d, want %d", maxX+1, rightLimit-padding)
	}

	// Shrinking the entry count below an already-expanded width re-anchors the
	// remaining icon to the right padding and publishes only its hit box.
	entries2, _ := coloredTrayEntries(1, 2)
	entries1, colors1 := coloredTrayEntries(1, 1)
	width2 := TrayWidth(faces, entries2, 1, true, true)
	full1 := TrayWidth(faces, entries1, 1, true, true)
	canvas = newIconCanvas()
	left, hits = DrawTrayDrawer(canvas, faces, entries1, 1, rightLimit, width2)
	if left != rightLimit-width2 || len(hits) != 1 {
		t.Fatalf("shrunk entries = left %d, hits %+v", left, hits)
	}
	if wantLeft := rightLimit - padding - iconSize; hits[0].Left != wantLeft || hits[0].Right != rightLimit-padding {
		t.Fatalf("shrunk hit = %+v, want anchored %d..%d", hits[0], wantLeft, rightLimit-padding)
	}
	if !hasInkColor(canvas, hits[0].Left, hits[0].Right, colors1[0]) {
		t.Fatal("shrunk entries did not draw the remaining icon at its anchored position")
	}
	wantChevronRight := rightLimit - full1 + padding + trayChevronInkWidth(faces, 1)
	_, _, chevronMax, _, ok := inkBounds(canvas, 0, hits[0].Left)
	if !ok || chevronMax+1 != wantChevronRight {
		t.Fatalf("shrunk chevron right = %d, want %d", chevronMax+1, wantChevronRight)
	}

	// Growing the entry count at an old expanded width is an in-between width
	// for the new row: no hits yet, and icons stay clipped right of the handle.
	entries3, colors3 := coloredTrayEntries(1, 3)
	full3 := TrayWidth(faces, entries3, 1, true, true)
	if width2 >= full3 || width2 <= collapsed {
		t.Fatalf("test setup widths: collapsed %d, width2 %d, full3 %d", collapsed, width2, full3)
	}
	canvas = newIconCanvas()
	left, hits = DrawTrayDrawer(canvas, faces, entries3, 1, rightLimit, width2)
	if left != rightLimit-width2 || hits != nil {
		t.Fatalf("grown entries = left %d, hits %+v", left, hits)
	}
	from := rightLimit - padding
	to := rightLimit - full3 + padding + trayChevronInkWidth(faces, 1)
	wantChevronRight = int32(math.Round(float64(from) + float64(to-from)*float64(width2-collapsed)/float64(full3-collapsed)))
	clipLeft := left + padding
	if handleRight := wantChevronRight + gap; handleRight > clipLeft {
		clipLeft = handleRight
	}
	clipRight := rightLimit - padding
	for _, c := range colors3 {
		if hasInkColor(canvas, 0, clipLeft, c) || hasInkColor(canvas, clipRight, canvas.W, c) {
			t.Fatalf("grown entries drew an icon outside the clip %d..%d", clipLeft, clipRight)
		}
	}
	if clipLeft >= clipRight || !hasInkColor(canvas, clipLeft, clipRight, colors3[len(colors3)-1]) {
		t.Fatalf("grown entries clip %d..%d revealed no anchored icon ink", clipLeft, clipRight)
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
	DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, TrayWidth(faces, nil, 1, true, false))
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
	left, _ := DrawTrayDrawer(canvas, faces, nil, 1, rightLimit, TrayWidth(faces, nil, 1, true, false))
	if _, _, _, _, ok := inkBounds(canvas, left, rightLimit); !ok {
		t.Fatal("a missing chevron glyph drew neither the glyph nor the text label")
	}
	if inkInColourRegion(canvas, rightLimit-theme.TrayPadding, rightLimit) {
		t.Fatal("text fallback overran the right padding into the nix gap")
	}
}

func trayTestIcon(size int32, c color.RGBA) *image.NRGBA {
	icon := image.NewNRGBA(image.Rect(0, 0, int(size), int(size)))
	for i := 0; i < len(icon.Pix); i += 4 {
		icon.Pix[i] = c.R
		icon.Pix[i+1] = c.G
		icon.Pix[i+2] = c.B
		icon.Pix[i+3] = c.A
	}
	return icon
}

func coloredTrayEntries(scale int32, count int) ([]tray.Entry, []color.RGBA) {
	iconSize := theme.TrayIconSize * scale
	palette := []color.RGBA{
		{R: 214, G: 52, B: 44, A: 255},
		{R: 52, G: 190, B: 84, A: 255},
		{R: 62, G: 96, B: 212, A: 255},
	}
	names := []string{"one", "two", "three"}
	entries := make([]tray.Entry, 0, count)
	colors := make([]color.RGBA, 0, count)
	for i := 0; i < count; i++ {
		c := palette[i%len(palette)]
		entries = append(entries, tray.Entry{
			Icon:   trayTestIcon(iconSize, c),
			Target: tray.Target{Service: names[i%len(names)], Path: "/StatusNotifierItem"},
		})
		colors = append(colors, c)
	}
	return entries, colors
}

func canvasRegionEqual(a, b *render.Canvas, x0, x1 int32) bool {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > a.W {
		x1 = a.W
	}
	for y := int32(0); y < a.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(a.Stride) + int(x)*4
			other := int(y)*int(b.Stride) + int(x)*4
			if a.Pix[offset] != b.Pix[other] ||
				a.Pix[offset+1] != b.Pix[other+1] ||
				a.Pix[offset+2] != b.Pix[other+2] ||
				a.Pix[offset+3] != b.Pix[other+3] {
				return false
			}
		}
	}
	return true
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
