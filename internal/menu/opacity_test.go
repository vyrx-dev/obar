package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestCardBaseTakesTheGlobalOpacityAndKeepsContentOpaque pins the menu's
// one-alpha rule: the card base fades, but the border, a selected row band and
// the bar-side edge do not stack a second translucent fill.
func TestCardBaseTakesTheGlobalOpacityAndKeepsContentOpaque(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	m := slideTestMenu(t, theme.BarBottom, 200, 120)
	m.hover = -1
	m.items[0].Current = true
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 200, 120)

	if got := alphaAt(canvas, 5, 60); got != theme.SurfaceOpacityDimmed {
		t.Fatalf("card base alpha = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
	if got := alphaAt(canvas, 0, 60); got != 0xff {
		t.Fatalf("screen-facing border alpha = %d, want opaque", got)
	}
	if got := alphaAt(canvas, 5, 10); got != 0xff {
		t.Fatalf("selected row band alpha = %d, want opaque", got)
	}
	if got := alphaAt(canvas, 100, 119); got != theme.SurfaceOpacityDimmed {
		t.Fatalf("bar-side edge alpha = %d, want %d (no stacked border)", got, theme.SurfaceOpacityDimmed)
	}
}

// TestCardOpenedAfterTheToggleInheritsIt: the draw reads the atomic at paint
// time, so a card created after the toggle is already dimmed.
func TestCardOpenedAfterTheToggleInheritsIt(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	m := slideTestMenu(t, theme.BarBottom, 200, 120)
	m.hover = -1
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 200, 120)
	if got := alphaAt(canvas, 5, 5); got != theme.SurfaceOpacityDimmed {
		t.Fatalf("card base alpha = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
}

// TestWallpaperPickerBaseTakesTheGlobalOpacity: the picker is a card page, so
// it inherits the same base alpha with no extra wiring.
func TestWallpaperPickerBaseTakesTheGlobalOpacity(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	state := newWallpaperTestMenu(t, wallpaperTestCards(5), "", false)
	canvas := drawSlideTest(state.menu, state.menu.surfaceW, state.menu.surfaceH)
	if got := alphaAt(canvas, 5, 5); got != theme.SurfaceOpacityDimmed {
		t.Fatalf("picker base alpha = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
}
