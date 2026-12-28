package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestAnchorAtClampsInsideTheOutput pins the tray formula: the card's right
// edge lands on the icon's right edge, and both sides clamp when the card would
// leave the output.
func TestAnchorAtClampsInsideTheOutput(t *testing.T) {
	const (
		outputWidth = 1920
		cardWidth   = theme.TrayMenuWidth
	)
	tests := []struct {
		name      string
		iconRight int32
		wantLeft  int32
	}{
		{"mid bar rides the icon", 1200, 1200 - cardWidth},
		{"left icon clamps to the edge", 100, 0},
		{"left edge exactly", cardWidth, 0},
		{"right edge exactly", outputWidth, outputWidth - cardWidth},
		{"past the right edge clamps", 2100, outputWidth - cardWidth},
		{"wider than the output clamps to zero", outputWidth, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			width := cardWidth
			if test.name == "wider than the output clamps to zero" {
				width = outputWidth + 40
			}
			m := &Menu{cardWidth: width, anchor: AnchorAt, anchorLeft: test.iconRight - width}
			if got := m.settledLeft(outputWidth); got != test.wantLeft {
				t.Fatalf("settledLeft() = %d, want %d", got, test.wantLeft)
			}
		})
	}
}

// TestAnchorAtKeepsBothSideBordersOnlyAtTheEdges: an icon-anchored card keeps
// both vertical dividers at a mid-bar x and drops only the divider that lands
// on a monitor edge.
func TestAnchorAtKeepsBothSideBordersOnlyAtTheEdges(t *testing.T) {
	const outputWidth = 1920
	tests := []struct {
		name              string
		cardLeft, width   int32
		wantLeft, wantRgt bool
	}{
		{"mid bar", 900, 260, true, true},
		{"left edge", 0, 260, false, true},
		{"right edge", outputWidth - 260, 260, true, false},
		{"wider than the output", 0, outputWidth + 40, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			left, right := sideBorders(AnchorAt, test.cardLeft, test.width, outputWidth)
			if left != test.wantLeft || right != test.wantRgt {
				t.Fatalf("sideBorders = left %v right %v, want left %v right %v",
					left, right, test.wantLeft, test.wantRgt)
			}
		})
	}
}

// TestTrayCardDrawKeepsBothBorders checks the draw path, not only the helper.
func TestTrayCardDrawKeepsBothBorders(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.TrayMenuWidth, 180)
	m.anchor = AnchorAt
	m.anchorLeft = 700
	m.popupX = 700
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, theme.TrayMenuWidth, 180)

	if got := redAt(canvas, 0, 60); got != theme.MenuDivider.R {
		t.Fatalf("left border = %#x, want the divider", got)
	}
	if got := redAt(canvas, theme.TrayMenuWidth-1, 60); got != theme.MenuDivider.R {
		t.Fatalf("right border = %#x, want the divider", got)
	}
}

// TestSetPageReanchorsTheTrayCard: a nested tray page keeps the same icon x and
// the AnchorAt mode, so the Back row and a submenu never slide to a section
// edge.
func TestSetPageReanchorsTheTrayCard(t *testing.T) {
	items := []Item{{ID: "one", Label: "one"}}
	m := &Menu{
		cardWidth: theme.TrayMenuWidth,
		maxHeight: theme.TrayMenuMaxHeight,
		scale:     1,
		open:      true,
		placement: theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight},
	}
	m.anchor = AnchorAt
	m.anchorLeft = 700
	m.height = m.clampedCardHeightLocked(Header{}, items)

	m.SetPage(Header{Title: "submenu"}, []Item{{ID: "back", Label: "‹ Back"}}, theme.TrayMenuWidth)
	defer m.stopAnimationLocked()

	if m.anchor != AnchorAt {
		t.Fatalf("page swap changed the anchor to %v", m.anchor)
	}
	if m.popupX != 700 {
		t.Fatalf("page swap moved the card to x=%d, want the icon's 700", m.popupX)
	}
	if m.anchorLeft != 700 {
		t.Fatalf("page swap changed the stored anchor x to %d", m.anchorLeft)
	}
}

func TestTrayPageWidthsClampAndRestoreIconPosition(t *testing.T) {
	const screenW = 1706
	m := &Menu{open: true, scale: 2, anchor: AnchorAt, anchorLeft: 1400, cardWidth: 260, maxHeight: 600}
	defer m.stopAnimationLocked()
	for _, tc := range []struct {
		width, left             int32
		leftBorder, rightBorder bool
	}{
		{260, 1400, true, true}, {460, 1246, true, false}, {1800, 0, false, false}, {260, 1400, true, true},
	} {
		m.SetPage(Header{}, []Item{{ID: "back", Label: "Back"}}, tc.width)
		left := m.settledLeft(screenW)
		l, r := sideBorders(m.anchor, left, m.cardWidth, screenW)
		if left != tc.left || l != tc.leftBorder || r != tc.rightBorder || m.anchorLeft != 1400 {
			t.Fatalf("width %d: left %d, borders %t/%t, icon %d", tc.width, left, l, r, m.anchorLeft)
		}
	}
}
