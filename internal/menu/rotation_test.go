package menu

import "testing"

// TestCardsFitTheRotatedLogicalWidth pins the card anchors against the
// 1080x1920 logical size a 1920x1080 panel reports at transform 90. A right
// card ends exactly on the output edge and a centre card is centred there.
func TestCardsFitTheRotatedLogicalWidth(t *testing.T) {
	const (
		screenWidth = 1080
		cardWidth   = 460
	)
	tests := []struct {
		name   string
		anchor Anchor
		want   int32
	}{
		{"left", AnchorLeft, 0},
		{"centre", AnchorCenter, 310},
		{"right", AnchorRight, 620},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			left := anchoredLeft(test.anchor, screenWidth, cardWidth)
			if left != test.want {
				t.Fatalf("anchoredLeft(%v) = %d, want %d", test.anchor, left, test.want)
			}
			if left < 0 || left+cardWidth > screenWidth {
				t.Fatalf("card at %d..%d does not fit %d", left, left+cardWidth, screenWidth)
			}
		})
	}

	if left, right := sideBorders(AnchorRight, 620, cardWidth, screenWidth); left != true || right != false {
		t.Fatalf("rotated right card borders = (%v, %v), want (true, false)", left, right)
	}
}
