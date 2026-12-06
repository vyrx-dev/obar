package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// translucentSurface makes the card base see-through and restores the opaque
// default after the test, so the blur tests do not leak global opacity.
func translucentSurface(t *testing.T) {
	t.Helper()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque)) })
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
			if len(rects) != 1 {
				t.Fatalf("rects = %v, want one card rectangle", rects)
			}
			want := struct{ x, y, w, h int32 }{0, test.wantY, 200, 120}
			got := rects[0]
			if got.X != want.x || got.Y != want.y || got.Width != want.w || got.Height != want.h {
				t.Fatalf("rect = %+v, want %+v", got, want)
			}
		})
	}
}

// TestBlurRegionIsTheCardAtRest: a settled card matches the opaque plate
// exactly, so no transparent part of the surface is blurred.
func TestBlurRegionIsTheCardAtRest(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	rects := m.blurRegion(460, 200, 1)
	if len(rects) != 1 {
		t.Fatalf("rects = %v, want one card rectangle", rects)
	}
	if got := rects[0]; got.X != 0 || got.Y != 0 || got.Width != 460 || got.Height != 200 {
		t.Fatalf("rect = %+v, want the settled 460x200 card", got)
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
	if len(rects) != 1 {
		t.Fatalf("rects = %v, want one prompt card rectangle", rects)
	}
	got := rects[0]
	if got.Height != wantHeight || got.Width != 460 || got.X != 0 {
		t.Fatalf("rect = %+v, want a 460x%d prompt card", got, wantHeight)
	}
	if got.Y != 200-wantHeight {
		t.Fatalf("prompt y = %d, want %d at the bottom seam", got.Y, 200-wantHeight)
	}
}

// TestBlurRegionScales: the region arrives at scale 2 and is converted back to
// logical pixels by the surface helper, so a 2x output blurs the same card.
func TestBlurRegionScales(t *testing.T) {
	translucentSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 460, 200)
	rects := m.blurRegion(920, 400, 2)
	if len(rects) != 1 {
		t.Fatalf("rects = %v, want one card rectangle", rects)
	}
	if got := rects[0]; got.X != 0 || got.Y != 0 || got.Width != 920 || got.Height != 400 {
		t.Fatalf("rect = %+v, want the physical 920x400 card", got)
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
