package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBarOffsetsFollowBarEdge(t *testing.T) {
	tests := []struct {
		name      string
		placement theme.BarPlacement
		top       int32
		bottom    int32
	}{
		{"bottom bar", theme.BarPlacement{Position: theme.BarBottom, Height: 28}, 0, 28},
		{"top bar", theme.BarPlacement{Position: theme.BarTop, Height: 28}, 28, 0},
		{"bottom bar with margin", theme.BarPlacement{Position: theme.BarBottom, Height: 28, Margin: 4}, 0, 32},
		{"top bar with margin", theme.BarPlacement{Position: theme.BarTop, Height: 28, Margin: 4}, 32, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := &Menu{placement: test.placement}
			top, bottom := m.barOffsets()
			if top != test.top || bottom != test.bottom {
				t.Fatalf("barOffsets() = (%d, %d), want (%d, %d)", top, bottom, test.top, test.bottom)
			}
		})
	}
}
