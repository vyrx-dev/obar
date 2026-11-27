package modules

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestDrawClockReturnsTheTextEdges(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()

	const rightLimit int32 = 1900
	left, right := DrawClock(canvas, faces, 1, rightLimit)
	wantRight := rightLimit - theme.ClockRightInset
	if right != wantRight {
		t.Fatalf("clock right = %d, want %d", right, wantRight)
	}
	if left >= right || left < 0 {
		t.Fatalf("clock edges = (%d, %d), want a positive span", left, right)
	}

	if left, right := DrawClock(canvas, nil, 1, rightLimit); left != 0 || right != 0 {
		t.Fatalf("nil faces returned (%d, %d), want (0, 0)", left, right)
	}
}
