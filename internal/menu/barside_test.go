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

// TestBarInsetOnlyInsetsTheContentNotTheCardEdge pins the attachment invariant
// that matters live: a bar-side band and a card without one both settle with their
// bar-side card edge exactly on the surface's bar-side edge, and the band is
// opaque card background inside the card, never transparent padding above it.
// Only the content offset (and therefore the card height) may differ.
func TestBarInsetOnlyInsetsTheContentNotTheCardEdge(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		name := "bottom bar"
		if position == theme.BarTop {
			name = "top bar"
		}
		t.Run(name, func(t *testing.T) {
			heights := map[int32]int32{}
			contents := map[int32]int32{}
			for _, inset := range []int32{0, theme.MenuBarSideInset} {
				m := slideTestMenu(t, position, 200, 160)
				m.SetBarInset(inset)
				m.height = m.clampedCardHeightLocked(m.header, m.items)
				m.surfaceW, m.surfaceH = m.cardWidth, m.height
				m.publishDrawStateLocked()
				card := m.cardRectLocked()
				if card.y != 0 && position == theme.BarTop {
					t.Fatalf("inset %d: card top = %d, want the surface's bar-side edge 0", inset, card.y)
				}
				if position == theme.BarBottom && card.y+card.h != m.surfaceH {
					t.Fatalf("inset %d: card bottom = %d, want the surface edge %d", inset, card.y+card.h, m.surfaceH)
				}
				heights[inset] = m.height
				contents[inset] = m.contentTopLocked()
				if inset > 0 {
					band := m.contentTopLocked()
					if position == theme.BarBottom {
						band = card.y + card.h - m.contentPadsLocked()
					}
					canvas := drawSlideTest(m, 200, m.height)
					if got := alphaAt(canvas, 20, band); got != 0xff {
						t.Fatalf("inset %d: band at %d alpha = %d, want the opaque card surface", inset, band, got)
					}
				}
				if inset == 0 && m.contentPadsLocked() != 0 {
					t.Fatalf("inset 0: content pads = %d, want 0", m.contentPadsLocked())
				}
			}
			wantGrowth := theme.MenuBarSideInset
			if position == theme.BarTop {
				wantGrowth = theme.MenuBarSideInset - theme.MenuBorderWidth
			}
			if got := heights[theme.MenuBarSideInset] - heights[0]; got != wantGrowth {
				t.Fatalf("inset grew the surface by %d, want %d", got, wantGrowth)
			}
			if position == theme.BarTop && contents[0] == contents[theme.MenuBarSideInset] {
				t.Fatalf("top content offset = %d for both insets, want the band to move it", contents[0])
			}
			if position == theme.BarBottom && contents[0] != contents[theme.MenuBarSideInset] {
				t.Fatalf("bottom content offset moved with the band: %d vs %d",
					contents[0], contents[theme.MenuBarSideInset])
			}
		})
	}
}

// TestPopupOffsetsIgnoreTheBarMargin pins the other half of the seam rule: the
// popup is placed by the compositor after the bar's exclusive zone, so a
// supplied -margin must never become a static popup offset. A stale margin
// would detach the card from the bar's actual inner edge.
func TestPopupOffsetsIgnoreTheBarMargin(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		for _, margin := range []int32{0, 15, 30} {
			m := &Menu{placement: theme.BarPlacement{
				Position: position,
				Height:   theme.BarHeight,
				Margin:   margin,
			}}
			top, bottom := m.popupOffsets()
			if top != 0 || bottom != 0 {
				t.Fatalf("%v margin %d: popup offsets = (%d, %d), want (0, 0)",
					position, margin, top, bottom)
			}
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
