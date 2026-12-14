package menu

import (
	"image/color"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestLabelDotReservesSpaceAndFollowsTheLabel pins the shared inline status dot:
// the label is fitted 12 px short of the row's text column, and the 6 px dot is
// painted 6 px after the measured, ellipsized text.
func TestLabelDotReservesSpaceAndFollowsTheLabel(t *testing.T) {
	dot := color.RGBA{R: 0xff, G: 0x00, B: 0x00, A: 0xff}
	label := strings.Repeat("very long network name ", 8)
	rowTop := int32(0)
	m := meterTestMenu(t, []Item{{
		Label:    label,
		Height:   42,
		LabelDot: dot,
	}}, 300)
	canvas := drawSlideTest(m, 300, m.height)

	card := m.cardRectLocked()
	contentX := card.x + m.textIndentValue()
	contentW := card.w - 2*m.textIndentValue()
	rowTop = card.y + m.contentTopLocked()

	fitted := fitText(m.faces, label, contentW-12)
	fittedWidth := int32(m.faces.MeasureStringBold(fitted))
	if fittedWidth > contentW-12 {
		t.Fatalf("fitted label width = %d, want at most the reserved %d", fittedWidth, contentW-12)
	}
	textEnd := contentX + fittedWidth
	wantX := textEnd + 9
	wantY := rowTop + 21

	minX, maxX, minY, maxY := int32(-1), int32(-1), int32(-1), int32(-1)
	for y := rowTop; y < rowTop+42; y++ {
		for x := contentX; x < contentX+contentW; x++ {
			if got := pixelAt(canvas, x, y); got != dot {
				continue
			}
			if minX == -1 || x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if minY == -1 || y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if minX == -1 {
		t.Fatal("the label dot drew no ink")
	}
	if minX < textEnd+4 {
		t.Fatalf("dot starts at x=%d, too close to the text end %d", minX, textEnd)
	}
	if maxX-minX > 7 || maxY-minY > 7 {
		t.Fatalf("dot bounds = %dx%d, want a 6 px circle", maxX-minX+1, maxY-minY+1)
	}
	centreX := float64(minX+maxX+1) / 2
	centreY := float64(minY+maxY+1) / 2
	if diff := centreX - float64(float64(wantX)); diff < -1.5 || diff > 1.5 {
		t.Fatalf("dot centre x = %.1f, want %.1f after the label plus a 6 px gap", centreX, float64(wantX))
	}
	if diff := centreY - float64(float64(wantY)); diff < -1.5 || diff > 1.5 {
		t.Fatalf("dot centre y = %.1f, want the row centre %.1f", centreY, float64(wantY))
	}
}

// TestNoLabelDotKeepsTheFullTextColumn proves the reservation is conditional: a
// row without LabelDot fits more of the same long name.
func TestNoLabelDotKeepsTheFullTextColumn(t *testing.T) {
	label := strings.Repeat("very long network name ", 8)
	withDot := meterTestMenu(t, []Item{{
		Label:    label,
		Height:   theme.MenuRowHeight,
		LabelDot: color.RGBA{R: 0xff, G: 0x00, B: 0x00, A: 0xff},
	}}, 300)
	without := meterTestMenu(t, []Item{{Label: label, Height: theme.MenuRowHeight}}, 300)

	contentW := withDot.cardRectLocked().w - 2*withDot.textIndentValue()
	withWidth := withDot.faces.MeasureStringBold(fitText(withDot.faces, label, contentW-12))
	withoutWidth := without.faces.MeasureStringBold(fitText(without.faces, label, contentW))
	if withoutWidth <= withWidth {
		t.Fatalf("full label width %v is not wider than the dot-reserved %v", withoutWidth, withWidth)
	}
}
