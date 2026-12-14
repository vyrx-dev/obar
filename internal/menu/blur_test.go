package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// blurBounds is the bounding box of a blur region: a rounded region is a list
// of rows, so its outer bounds must still match the card.
func blurBounds(rects []wl.InputRect) (x0, y0, x1, y1 int32, ok bool) {
	for _, rect := range rects {
		if !ok {
			x0, y0, x1, y1, ok = rect.X, rect.Y, rect.X+rect.Width, rect.Y+rect.Height, true
			continue
		}
		if rect.X < x0 {
			x0 = rect.X
		}
		if rect.Y < y0 {
			y0 = rect.Y
		}
		if rect.X+rect.Width > x1 {
			x1 = rect.X + rect.Width
		}
		if rect.Y+rect.Height > y1 {
			y1 = rect.Y + rect.Height
		}
	}
	return
}

// blurCovers reports whether the union of rects contains the pixel.
func blurCovers(rects []wl.InputRect, px, py int32) bool {
	for _, rect := range rects {
		if px >= rect.X && px < rect.X+rect.Width && py >= rect.Y && py < rect.Y+rect.Height {
			return true
		}
	}
	return false
}

// assertBlurCorners checks each card corner against its radius: a rounded
// corner is left out of the region and a square corner is covered.
func assertBlurCorners(t *testing.T, rects []wl.InputRect, x0, y0, x1, y1 int32, tl, tr, br, bl int32) {
	t.Helper()
	corners := []struct {
		name    string
		x, y    int32
		radius  int32
		inwardX int32
		inwardY int32
	}{
		{"top-left", x0, y0, tl, 1, 1},
		{"top-right", x1 - 1, y0, tr, -1, 1},
		{"bottom-right", x1 - 1, y1 - 1, br, -1, -1},
		{"bottom-left", x0, y1 - 1, bl, 1, -1},
	}
	for _, corner := range corners {
		covered := blurCovers(rects, corner.x, corner.y)
		if corner.radius > 0 && covered {
			t.Fatalf("%s corner is covered by %v, want it rounded away", corner.name, rects)
		}
		if corner.radius == 0 && !covered {
			t.Fatalf("%s square corner is not covered by %v", corner.name, rects)
		}
		if corner.radius > 0 {
			insideX := corner.x + corner.radius*corner.inwardX
			insideY := corner.y + corner.radius*corner.inwardY
			if !blurCovers(rects, insideX, insideY) {
				t.Fatalf("%s corner inner point (%d,%d) is not covered by %v",
					corner.name, insideX, insideY, rects)
			}
		}
	}
}

// translucentSurface makes the card base see-through and restores the opaque
// default after the test, so the blur tests do not leak global opacity.
func translucentSurface(t *testing.T) {
	t.Helper()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque)) })
}

// TestBlurRegionSideBars pins the exact region for a left and a right card at
// rest and mid-slide, so the frost always matches the painted rectangle.
func TestBlurRegionSideBars(t *testing.T) {
	translucentSurface(t)
	theme.SetBorderRadius(0)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	for _, test := range []struct {
		name     string
		position theme.BarPosition
		progress int64
		want     wl.InputRect
	}{
		{"left settled", theme.BarLeft, 1000, wl.InputRect{X: 0, Y: 0, Width: 200, Height: 120}},
		{"right settled", theme.BarRight, 1000, wl.InputRect{X: 0, Y: 0, Width: 200, Height: 120}},
		{"left halfway", theme.BarLeft, 500, wl.InputRect{X: -100, Y: 0, Width: 200, Height: 120}},
		{"right halfway", theme.BarRight, 500, wl.InputRect{X: 100, Y: 0, Width: 200, Height: 120}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, test.position, 200, 120)
			m.progress.Store(test.progress)
			rects := m.blurRegion(200, 120, 1)
			if len(rects) != 1 || rects[0] != test.want {
				t.Fatalf("rects = %+v, want exactly %+v", rects, test.want)
			}
		})
	}
}

// TestBlurRegionSideBarRoundedCorners uses the same four-edge radii as draw:
// the attached side stays square and the two right corners of a left card
// round.
func TestBlurRegionSideBarRoundedCorners(t *testing.T) {
	translucentSurface(t)
	theme.SetBorderRadius(16)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	for _, test := range []struct {
		name     string
		position theme.BarPosition
		wantTL   int32
		wantTR   int32
		wantBR   int32
		wantBL   int32
	}{
		{"left", theme.BarLeft, 0, 16, 16, 0},
		{"right", theme.BarRight, 16, 0, 0, 16},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, test.position, 200, 120)
			m.progress.Store(500)
			rects := m.blurRegion(200, 120, 1)
			x0, y0, x1, y1, ok := blurBounds(rects)
			if !ok {
				t.Fatalf("rects = %v, want a card region", rects)
			}
			wantX := int32(0)
			if test.position == theme.BarRight {
				wantX = 100
			} else {
				wantX = -100
			}
			if x0 != wantX || y0 != 0 || x1-x0 != 200 || y1-y0 != 120 {
				t.Fatalf("bounds = %d,%d %dx%d, want %d,0 200x120", x0, y0, x1-x0, y1-y0, wantX)
			}
			assertBlurCorners(t, rects, x0, y0, x1, y1,
				test.wantTL, test.wantTR, test.wantBR, test.wantBL)
		})
	}
}

// TestBlurRegionSideBarScales keeps the side-card frost correct at 2x.
func TestBlurRegionSideBarScales(t *testing.T) {
	translucentSurface(t)
	theme.SetBorderRadius(0)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	for _, test := range []struct {
		name     string
		position theme.BarPosition
		wantX    int32
	}{
		{"left", theme.BarLeft, 0},
		{"right", theme.BarRight, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := slideTestMenu(t, test.position, 200, 120)
			rects := m.blurRegion(400, 240, 2)
			if len(rects) != 1 || rects[0] != (wl.InputRect{X: test.wantX, Y: 0, Width: 400, Height: 240}) {
				t.Fatalf("rects = %+v, want one physical 400x240 card", rects)
			}
		})
	}
}

// TestBlurRegionSideBarEmptyWhenHidden mirrors the horizontal hidden-card rule.
func TestBlurRegionSideBarEmptyWhenHidden(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarLeft, 200, 120)
	m.progress.Store(0)
	if rects := m.blurRegion(200, 120, 1); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for a hidden side card", rects)
	}
	m.progress.Store(1000)
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	if rects := m.blurRegion(200, 120, 1); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for an opaque side card", rects)
	}
}

// TestBlurRegionFollowsTheSlide pins the frost to the card, not the surface: at
// half progress the region is the same card rectangle draw() paints, offset by
// slideDelta, so the blur travels with the card.
func TestBlurRegionFollowsTheSlide(t *testing.T) {
	for _, test := range []struct {
		name     string
		position theme.BarPosition
		wantY    int32
	}{
		{"bottom", theme.BarBottom, 180},
		{"top", theme.BarTop, -100},
	} {
		t.Run(test.name, func(t *testing.T) {
			translucentSurface(t)
			m := slideTestMenu(t, test.position, 200, 120)
			m.surfaceH = 200
			m.progress.Store(500)

			rects := m.blurRegion(200, 200, 1)
			x0, y0, x1, y1, ok := blurBounds(rects)
			if !ok {
				t.Fatalf("rects = %v, want a card region", rects)
			}
			want := struct{ x, y, w, h int32 }{0, test.wantY, 200, 120}
			if x0 != want.x || y0 != want.y || x1-x0 != want.w || y1-y0 != want.h {
				t.Fatalf("bounds = %d,%d %dx%d, want %+v", x0, y0, x1-x0, y1-y0, want)
			}
			// Each corner follows its radius: free corners are rounded away,
			// square bar-side and flush-edge corners stay inside the region.
			state := m.drawState.Load()
			tl, tr, br, bl := cardCornerRadii(state.borders, 1)
			assertBlurCorners(t, rects, want.x, want.y, want.x+want.w, want.y+want.h, tl, tr, br, bl)
		})
	}
}

// TestBlurRegionIsTheCardAtRest: a settled card matches the opaque plate
// exactly, so no transparent part of the surface is blurred.
func TestBlurRegionIsTheCardAtRest(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	rects := m.blurRegion(460, 200, 1)
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("rects = %v, want a card region", rects)
	}
	if x0 != 0 || y0 != 0 || x1 != 460 || y1 != 200 {
		t.Fatalf("bounds = %d,%d %dx%d, want the settled 460x200 card", x0, y0, x1-x0, y1-y0)
	}
	state := m.drawState.Load()
	tl, tr, br, bl := cardCornerRadii(state.borders, 1)
	assertBlurCorners(t, rects, x0, y0, x1, y1, tl, tr, br, bl)
	if !blurCovers(rects, 230, 100) {
		t.Fatalf("rects = %v, want the card covered", rects)
	}
}

// TestBlurRegionCoversThePromptSubCard: the compact prompt replaces the card at
// the seam, so the blur region shrinks to the prompt rather than keeping the
// list height behind it.
func TestBlurRegionCoversThePromptSubCard(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	m.prompt = &prompt{ssid: "home", rowID: "wifi"}
	m.promptProgress.Store(1000)
	m.publishDrawStateLocked()

	state := m.drawState.Load()
	wantHeight := promptCardBaseHeight(false) + state.barTopPad + state.barBottomPad
	rects := m.blurRegion(460, 200, 1)
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("rects = %v, want a prompt card region", rects)
	}
	if y1-y0 != wantHeight || x1-x0 != 460 || x0 != 0 {
		t.Fatalf("bounds = %d,%d %dx%d, want a 460x%d prompt card", x0, y0, x1-x0, y1-y0, wantHeight)
	}
	if y0 != 200-wantHeight {
		t.Fatalf("prompt y = %d, want %d at the bottom seam", y0, 200-wantHeight)
	}
	tl, tr, br, bl := cardCornerRadii(state.borders, 1)
	assertBlurCorners(t, rects, x0, y0, x1, y1, tl, tr, br, bl)
}

// TestBlurRegionScales: the region arrives at scale 2 and is converted back to
// logical pixels by the surface helper, so a 2x output blurs the same card.
func TestBlurRegionScales(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	rects := m.blurRegion(920, 400, 2)
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("rects = %v, want a card region", rects)
	}
	if x0 != 0 || y0 != 0 || x1 != 920 || y1 != 400 {
		t.Fatalf("bounds = %d,%d %dx%d, want the physical 920x400 card", x0, y0, x1-x0, y1-y0)
	}
	state := m.drawState.Load()
	tl, tr, br, bl := cardCornerRadii(state.borders, 2)
	assertBlurCorners(t, rects, x0, y0, x1, y1, tl, tr, br, bl)
	for _, r := range rects {
		if r.X%2 != 0 || r.Y%2 != 0 || r.Width%2 != 0 || r.Height%2 != 0 {
			t.Fatalf("scaled rect %+v is not aligned to scale 2", r)
		}
	}
}

// TestBlurRegionIsEmptyWhenHidden: a closed card must send no region at all,
// which the surface turns into an empty effect instead of the layer-rule blur
// over the whole surface.
func TestBlurRegionIsEmptyWhenHidden(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	m.progress.Store(0)
	if rects := m.blurRegion(460, 200, 1); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for a hidden card", rects)
	}
	m.drawState.Store(nil)
	m.progress.Store(1000)
	if rects := m.blurRegion(460, 200, 1); len(rects) != 0 {
		t.Fatalf("rects = %v, want none without a draw state", rects)
	}
}

// TestBlurRegionIsEmptyWhenOpaque: an opaque card has nothing to see through, so
// it sends an empty region instead of paying for a compositor frost.
func TestBlurRegionIsEmptyWhenOpaque(t *testing.T) {
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque)) })

	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	if rects := m.blurRegion(460, 200, 1); len(rects) != 0 {
		t.Fatalf("rects = %v, want none for an opaque card", rects)
	}
}

// TestBlurRegionClipsPaintedCardToPlate verifies both directions of a page-size
// transition: shrinking never spills blur into transparent space outside the
// painted card, and growing keeps the clipped edge square without a false notch.
func TestBlurRegionClipsPaintedCardToPlate(t *testing.T) {
	translucentSurface(t)

	// Shrinking: card is 200x100, plate is still larger (300x160).
	m := slideTestMenu(t, theme.BarBottom, 200, 100)
	m.pageW.Store(300)
	m.pageH.Store(160)
	rects := m.blurRegion(300, 160, 1)
	x0, y0, x1, y1, ok := blurBounds(rects)
	if !ok {
		t.Fatalf("shrinking rects = %v, want non-empty", rects)
	}
	if x0 < 100 || y0 < 60 || x1 > 300 || y1 > 160 {
		t.Fatalf("shrinking blur bounds = (%d,%d)-(%d,%d), leaked outside painted card (100,60)-(300,160)", x0, y0, x1, y1)
	}

	// Growing: card is 300x160, plate is smaller (200x100). The top edge of the
	// plate cuts through the middle of the taller card, so its top row is flat.
	m2 := slideTestMenu(t, theme.BarBottom, 300, 160)
	m2.pageW.Store(200)
	m2.pageH.Store(100)
	rects2 := m2.blurRegion(300, 160, 1)
	x0, y0, x1, y1, ok = blurBounds(rects2)
	if !ok {
		t.Fatalf("growing rects = %v, want non-empty", rects2)
	}
	if x0 < 100 || y0 < 60 || x1 > 300 || y1 > 160 {
		t.Fatalf("growing blur bounds = (%d,%d)-(%d,%d), leaked outside plate (100,60)-(300,160)", x0, y0, x1, y1)
	}
	if rects2[0].Y != 60 || rects2[0].X != 100 || rects2[0].Width != 200 {
		t.Fatalf("growing top row = %+v, want full-width straight clip edge at (100,60,200)", rects2[0])
	}
}
