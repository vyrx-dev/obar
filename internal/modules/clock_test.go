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

func TestDrawClockWithTimerKeepsTheClockEdgeStable(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	const rightLimit int32 = 1900

	firstLeft, firstRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "25:00", "00:00", false)
	secondLeft, secondRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "24:59", "00:00", false)
	if firstLeft != secondLeft || firstRight != secondRight {
		t.Fatalf("countdown digits moved the clock: %d..%d vs %d..%d",
			firstLeft, firstRight, secondLeft, secondRight)
	}
	if firstRight != rightLimit-theme.ClockRightInset*2 {
		t.Fatalf("clock right = %d, want %d", firstRight, rightLimit-theme.ClockRightInset*2)
	}
	if firstLeft >= firstRight {
		t.Fatalf("clock edges = (%d, %d), want a positive span", firstLeft, firstRight)
	}

	hourLeft, hourRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "1:00:00", "0:00:00", false)
	subHourLeft, subHourRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "59:59", "0:00:00", false)
	if hourLeft != subHourLeft || hourRight != subHourRight {
		t.Fatalf("1:00:00 -> 59:59 shifted the clock: %d..%d vs %d..%d",
			hourLeft, hourRight, subHourLeft, subHourRight)
	}
	if hourLeft >= firstLeft {
		t.Fatalf("hour countdown left = %d, want left of the minute clock %d", hourLeft, firstLeft)
	}

	tenHourLeft, tenHourRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "10:00:00", "00:00:00", false)
	nineHourLeft, nineHourRight := DrawClockWithTimer(canvas, faces, 2, rightLimit, "9:59:59", "00:00:00", false)
	if tenHourLeft != nineHourLeft || tenHourRight != nineHourRight {
		t.Fatalf("10:00:00 -> 9:59:59 shifted the clock: %d..%d vs %d..%d",
			tenHourLeft, tenHourRight, nineHourLeft, nineHourRight)
	}
}

func TestDrawClockWithEmptyTimerMatchesThePlainClock(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	const rightLimit int32 = 1900

	plainLeft, plainRight := DrawClock(canvas, faces, 1, rightLimit)
	timerLeft, timerRight := DrawClockWithTimer(canvas, faces, 1, rightLimit, "", "", true)
	if plainLeft != timerLeft || plainRight != timerRight {
		t.Fatalf("empty timer changed the clock: %d..%d vs %d..%d",
			plainLeft, plainRight, timerLeft, timerRight)
	}
}
