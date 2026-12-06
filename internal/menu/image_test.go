package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestTightImageLabelGap(t *testing.T) {
	m := &Menu{iconColumn: theme.MenuIconColumn}
	if got := m.plainImageLabelOffset(Item{TightIcon: true}, 13, 1); got != 19 {
		t.Fatalf("1x tight image label offset = %d, want 19", got)
	}
	if got := m.plainImageLabelOffset(Item{TightIcon: true}, 26, 2); got != 38 {
		t.Fatalf("2x tight image label offset = %d, want 38", got)
	}
	if got := m.plainImageLabelOffset(Item{}, 13, 1); got != theme.MenuIconColumn+theme.MenuIconGap {
		t.Fatalf("non-tight image label offset = %d", got)
	}
}
