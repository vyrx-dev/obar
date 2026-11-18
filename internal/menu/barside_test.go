package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestBarSideInsetKeepsTheContentOffTheBar pins the shared seam rule: every
// card keeps a clear 10 px band between its bar-attached edge and its content,
// a top bar loses the one pixel the attached edge redraws as card background,
// and the card grows by exactly that band.
func TestBarSideInsetKeepsTheContentOffTheBar(t *testing.T) {
	for _, test := range []struct {
		name     string
		position theme.BarPosition
		top      int32
		bottom   int32
	}{
		{"bottom bar", theme.BarBottom, 0, theme.MenuBarSideInset},
		{"top bar", theme.BarTop, theme.MenuBarSideInset - theme.MenuBorderWidth, 0},
	} {
		m := slideTestMenu(t, test.position, 200, 160)
		m.SetBarInset(theme.MenuBarSideInset)
		m.height = m.clampedCardHeightLocked(m.header, m.items)
		m.publishDrawStateLocked()

		want := cardHeight(m.header, m.items) + test.top + test.bottom
		if m.height != want {
			t.Fatalf("%s card height = %d, want %d", test.name, m.height, want)
		}
		if got := m.contentPadsLocked(); got != test.top+test.bottom {
			t.Fatalf("%s content pads = %d, want %d", test.name, got, test.top+test.bottom)
		}

		card := m.cardRectLocked()
		content := card.y + m.contentTopLocked()
		last := card.y + card.h - test.bottom - 1
		if _, ok := m.itemAtLocked(10, content); !ok {
			t.Fatalf("%s first content pixel = %d did not hit a row", test.name, content)
		}
		if _, ok := m.itemAtLocked(10, content-1); ok && test.top > 0 {
			t.Fatalf("%s bar-side band at %d hit a row", test.name, content-1)
		}
		if _, ok := m.itemAtLocked(10, last); !ok {
			t.Fatalf("%s last content pixel = %d did not hit a row", test.name, last)
		}
		if _, ok := m.itemAtLocked(10, last+1); ok && test.bottom > 0 {
			t.Fatalf("%s bar-side band at %d hit a row", test.name, last+1)
		}

		// The band is card surface, never a row background.
		m.hover = 0
		canvas := drawSlideTest(m, 200, 160)
		bandY := last + 1
		if test.top > 0 {
			bandY = content - 1
		}
		if got := redAt(canvas, 20, bandY); got == theme.MenuHoverBackground.R {
			t.Fatalf("%s bar-side band painted a hover background", test.name)
		}
		if got := alphaAt(canvas, 20, bandY); got != 0xff {
			t.Fatalf("%s bar-side band alpha = %d, want the opaque card surface", test.name, got)
		}
	}
}

// TestCardsWithoutBarInsetKeepTheirOwnSpacing proves the band is opt-in: the
// audio and media cards carry their own spacers and must not gain a second one.
func TestCardsWithoutBarInsetKeepTheirOwnSpacing(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		m := slideTestMenu(t, position, 200, 160)
		m.height = m.clampedCardHeightLocked(m.header, m.items)
		if want := cardHeight(m.header, m.items); m.height != want {
			t.Fatalf("card height = %d, want the unpadded %d", m.height, want)
		}
		if got := m.contentTopLocked(); got != theme.MenuBorderWidth {
			t.Fatalf("content top = %d, want the plain %d px border", got, theme.MenuBorderWidth)
		}
	}
}

// TestCompactCardsKeepTheBarSideBand covers the password prompt and the
// confirmation: both end flush on the bar-attached edge and the shared band
// follows, so their heights grow with the card.
func TestCompactCardsKeepTheBarSideBand(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom bar"
		pad := theme.MenuBarSideInset
		if position == theme.BarTop {
			name = "top bar"
			pad = theme.MenuBarSideInset - theme.MenuBorderWidth
		}
		m := slideTestMenu(t, position, 200, 160)
		m.SetBarInset(theme.MenuBarSideInset)
		if got, want := m.promptCardHeight(false), promptCardBaseHeight(false)+pad; got != want {
			t.Fatalf("%s prompt height = %d, want %d", name, got, want)
		}
		if got, want := m.confirmCardHeight(), confirmCardBaseHeight(false)+pad; got != want {
			t.Fatalf("%s confirmation height = %d, want %d", name, got, want)
		}
	}
}

// TestHeaderSwitchFollowsTheBarSideBand proves the header's hit box moves with
// the content when the card hangs below a top bar.
func TestHeaderSwitchFollowsTheBarSideBand(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom bar"
		if position == theme.BarTop {
			name = "top bar"
		}
		m := slideTestMenu(t, position, theme.WifiMenuWidth, 160)
		m.header = Header{Title: "wifi", Switch: true, SwitchOn: true, ActionID: "wifi:toggle"}
		m.SetBarInset(theme.MenuBarSideInset)
		m.height = m.clampedCardHeightLocked(m.header, m.items)
		m.publishDrawStateLocked()
		card := m.cardRectLocked()
		switchX := m.cardWidth - theme.MenuTextIndent - 36
		top := card.y + m.contentTopLocked()
		switchY := top + (theme.MenuTitleHeight-20)/2
		item, ok := m.itemAtLocked(card.x+switchX+18, switchY+10)
		if !ok || item.ID != "wifi:toggle" {
			t.Fatalf("%s switch hit = %+v (ok=%v)", name, item, ok)
		}
		if _, ok := m.itemAtLocked(card.x+switchX+18, switchY-6); ok {
			t.Fatalf("%s switch hit above the header", name)
		}
	}
}
