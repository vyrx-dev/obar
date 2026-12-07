package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// coreBarTestX is the centre of the i-th of count evenly spread columns in a
// 460 px card with the shared 16 px text indent.
func coreBarTestX(i, count int32) int32 {
	const contentX, contentW = int32(16), int32(428)
	return contentX + (i*contentW/count+(i+1)*contentW/count)/2
}

// TestCoreBarsRenderLevelsAndColours checks one column per core, the bottom-up
// fill and the normal, warning and critical tones.
func TestCoreBarsRenderLevelsAndColours(t *testing.T) {
	cores := []int{0, 50, 80, 100}
	m := meterTestMenu(t, []Item{{
		ID:       "cores",
		Static:   true,
		Height:   24,
		CoreBars: cores,
	}}, 460)
	canvas := drawSlideTest(m, 460, m.height)

	// The card is 24 rows plus the 1 px border, the strip is 16 px tall and
	// centred, so it spans y 5..20 at scale 1.
	const top, bottom = int32(5), int32(20)

	if got := redAt(canvas, coreBarTestX(0, 4), top); got != theme.MenuMeterTrack.R {
		t.Fatalf("idle core top = %#x, want the track %#x", got, theme.MenuMeterTrack.R)
	}
	if got := redAt(canvas, coreBarTestX(0, 4), bottom); got != theme.MenuMeterTrack.R {
		t.Fatalf("idle core bottom = %#x, want the track %#x", got, theme.MenuMeterTrack.R)
	}

	if got := redAt(canvas, coreBarTestX(1, 4), top); got != theme.MenuMeterTrack.R {
		t.Fatalf("half core top = %#x, want the empty half", got)
	}
	if got := redAt(canvas, coreBarTestX(1, 4), bottom); got != theme.MenuForeground.R {
		t.Fatalf("half core bottom = %#x, want the foreground fill %#x", got, theme.MenuForeground.R)
	}

	if got := redAt(canvas, coreBarTestX(2, 4), bottom); got != theme.MenuMeterWarningFill.R {
		t.Fatalf("80%% core = %#x, want the warning fill %#x", got, theme.MenuMeterWarningFill.R)
	}

	if got := redAt(canvas, coreBarTestX(3, 4), top); got != theme.MenuMeterCriticalFill.R {
		t.Fatalf("100%% core top = %#x, want the critical fill %#x", got, theme.MenuMeterCriticalFill.R)
	}
}

// TestCoreBarsBucketHighCoreCount checks a 64-core strip shrinks to 32 columns
// and keeps each bucket's busiest core, so one pegged thread still reads as a
// full-height bar.
func TestCoreBarsBucketHighCoreCount(t *testing.T) {
	cores := make([]int, 64)
	cores[0] = 80
	cores[63] = 100
	columns := coreBarColumns(cores)
	if len(columns) != 32 {
		t.Fatalf("bucketed columns = %d, want 32", len(columns))
	}
	if columns[0] != 80 || columns[31] != 100 {
		t.Fatalf("bucket maxima = %v, want 80 in the first and 100 in the last", columns)
	}
	for i := 1; i < 31; i++ {
		if columns[i] != 0 {
			t.Fatalf("bucket %d = %d, want empty", i, columns[i])
		}
	}

	m := meterTestMenu(t, []Item{{
		ID:       "cores",
		Static:   true,
		Height:   24,
		CoreBars: cores,
	}}, 460)
	canvas := drawSlideTest(m, 460, m.height)

	if got := redAt(canvas, coreBarTestX(0, 32), 20); got != theme.MenuMeterWarningFill.R {
		t.Fatalf("first bucket = %#x, want the 80%% warning fill %#x", got, theme.MenuMeterWarningFill.R)
	}
	if got := redAt(canvas, coreBarTestX(31, 32), 5); got != theme.MenuMeterCriticalFill.R {
		t.Fatalf("last bucket = %#x, want the pegged critical fill %#x", got, theme.MenuMeterCriticalFill.R)
	}
}

// TestCoreBarsCompositeOnceWhileFading guards the disjoint track/fill split: a
// half-faded card must blend the fill over the card background exactly once,
// not over the track rectangle as well.
func TestCoreBarsCompositeOnceWhileFading(t *testing.T) {
	previousOpacity := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previousOpacity) })

	m := meterTestMenu(t, []Item{{
		ID:       "cores",
		Static:   true,
		Height:   24,
		CoreBars: []int{100},
	}}, 460)
	m.content.Store(500)
	canvas := drawSlideTest(m, 460, m.height)

	const alpha = uint32(128)
	fill := theme.MenuMeterCriticalFill
	want := byte((uint32(fill.R)*alpha +
		uint32(theme.MenuBackground.R)*(255-alpha)) / 255)
	// A half-faded row rises 3 px, so the 100 % bar starts at y 8.
	if got := redAt(canvas, coreBarTestX(0, 1), 8); got != want {
		t.Fatalf("half-faded core fill = %#x, want a single composite %#x", got, want)
	}
}
