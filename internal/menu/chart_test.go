package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func cpuTestMenu(items []Item) *Menu {
	m := &Menu{
		cardWidth:  theme.CPUMenuWidth,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      1,
		placement: theme.BarPlacement{
			Position: theme.BarTop,
			Height:   theme.BarHeight,
		},
		items: items,
		open:  true,
	}
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.progress.Store(1000)
	m.publishDrawStateLocked()
	return m
}

func cpuTestItems() []Item {
	return []Item{
		{ID: "cpu:chart", Chart: true, Label: "cpu", Trailing: "24%",
			Samples: []int{10, 20, 24}, SampleAxis: 30, GraphHeight: theme.MenuChartGraphHeight},
		{ID: "cpu:gap", Spacer: true, Height: theme.MenuSectionGap},
		{ID: "cpu:load", Note: true, Label: "load", Trailing: "0.42/0.51/0.60",
			Caption: "12 threads", CaptionValue: "48°C", Height: theme.MenuNoteCaptionRowHeight},
	}
}

// TestCPUCardHeights pins the hero and detail arithmetic, so CardHeight stays
// two 12 px insets plus the rows.
func TestCPUCardHeights(t *testing.T) {
	wantHero := theme.MenuChartLineHeight + theme.MenuChartGraphGap + theme.MenuChartGraphHeight
	if got := itemHeight(Item{Chart: true, GraphHeight: theme.MenuChartGraphHeight}); got != wantHero {
		t.Fatalf("hero height = %d, want %d", got, wantHero)
	}
	if got := itemHeight(Item{Note: true, Height: theme.MenuNoteCaptionRowHeight}); got != theme.MenuNoteCaptionRowHeight {
		t.Fatalf("detail row height = %d, want %d", got, theme.MenuNoteCaptionRowHeight)
	}

	items := cpuTestItems()
	rows := int32(0)
	for _, item := range items {
		rows += itemHeight(item)
	}
	if got, want := CardHeight(Header{}, items), 2*theme.MenuPadding+rows; got != want {
		t.Fatalf("card height = %d, want %d", got, want)
	}
}

// TestChartAndNoteTakeNoClickAndNoHover: the hero and the detail row are display
// only.
func TestChartAndNoteTakeNoClickAndNoHover(t *testing.T) {
	items := cpuTestItems()
	m := cpuTestMenu(items)
	top := int32(theme.MenuBorderWidth + theme.MenuPadding)
	detailTop := top + itemHeight(items[0]) + itemHeight(items[1])
	probe := []struct {
		name string
		y    int32
	}{
		{"hero header", top + 6},
		{"hero graph", top + theme.MenuChartLineHeight + 20},
		{"detail value line", detailTop + 6},
		{"detail caption", detailTop + theme.MenuNoteRowHeight + 6},
	}
	for _, test := range probe {
		if _, ok := m.itemAtLocked(theme.CPUMenuWidth/2, test.y); ok {
			t.Fatalf("%s accepted a click", test.name)
		}
		if index := m.hoverIndexAtLocked(theme.CPUMenuWidth/2, test.y); index != -1 {
			t.Fatalf("%s reported hover row %d", test.name, index)
		}
	}
}

// TestGraphPercentClamps: a sample never paints past its graph, and a sample
// below zero paints nothing.
func TestGraphPercentClamps(t *testing.T) {
	for _, test := range []struct{ in, want int }{
		{-10, 0}, {0, 0}, {55, 55}, {100, 100}, {140, 100},
	} {
		if got := graphPercent(test.in); got != test.want {
			t.Fatalf("graphPercent(%d) = %d, want %d", test.in, got, test.want)
		}
	}
}

// TestSparklineDrawsToItsHeight checks the scale and the axis-free chart: a
// 100 % sample reaches the top, a 50 % sample about half, and a 0 % sample keeps
// only a 1 px line on the baseline so it reads as data, not as a gap.
func TestSparklineDrawsToItsHeight(t *testing.T) {
	const width, height = 30, 12
	pixels := make([]byte, width*height*4)
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: width * 4}
	m := &Menu{}
	withContent := func(col color.RGBA) color.RGBA { return col }
	m.drawSparkline(canvas, []int{0, 50, 100}, 3, 0, 0, width, height, 1, false, withContent)

	topInk := func(column int32) int32 {
		for y := int32(0); y < height; y++ {
			if pixels[(y*width+column)*4+3] > 0 {
				return y
			}
		}
		return height
	}
	// Columns are 10 px wide: sample 0 at x 0, 50 % at x 10, 100 % at x 20.
	if got := topInk(5); got != height-1 {
		t.Fatalf("0 %% column starts at row %d, want the baseline at %d", got, height-1)
	}
	if pixels[(height-2)*width*4+3] != 0 {
		t.Fatal("0 %% column has ink above the baseline")
	}
	if got := topInk(15); got < height/2-2 || got > height/2+1 {
		t.Fatalf("50 %% column starts at row %d, want about %d", got, height/2)
	}
	if got := topInk(25); got != 0 {
		t.Fatalf("100 %% column starts at row %d, want the top row", got)
	}
}

// TestSparklineFillFadesDown: the area under the line is translucent at the line
// and reaches full transparency at the baseline, so it reads as a subtle fill
// rather than a block.
func TestSparklineFillFadesDown(t *testing.T) {
	const width, height = 1, 10
	pixels := make([]byte, width*height*4)
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: width * 4}
	m := &Menu{}
	withContent := func(col color.RGBA) color.RGBA { return col }
	m.drawSparkline(canvas, []int{100}, 1, 0, 0, width, height, 1, false, withContent)

	// Row 0 is the solid line; below it the fill's alpha falls to zero at the
	// baseline row.
	lineAlpha := pixels[3]
	fillAlpha := pixels[1*4+3]
	if lineAlpha != 0xff {
		t.Fatalf("line alpha = %d, want opaque", lineAlpha)
	}
	if fillAlpha == 0 || fillAlpha >= lineAlpha {
		t.Fatalf("fill alpha = %d, want translucent under the line", fillAlpha)
	}
	if baselineAlpha := pixels[(height-1)*4+3]; baselineAlpha != 0 {
		t.Fatalf("baseline alpha = %d, want the fill to fade to nothing", baselineAlpha)
	}
}

// TestSameItemsComparesGraphSamples: a redrawn card with the same numbers is the
// same card, and a changed sample or caption is a real change.
func TestSameItemsComparesGraphSamples(t *testing.T) {
	a := cpuTestItems()
	if !sameItems(a, cpuTestItems()) {
		t.Fatal("an identical card compared unequal")
	}
	b := cpuTestItems()
	b[0].Samples = append([]int(nil), b[0].Samples...)
	b[0].Samples[2] = 99
	if sameItems(a, b) {
		t.Fatal("a changed hero sample compared equal")
	}
	c := cpuTestItems()
	c[2].CaptionValue = "90°C"
	if sameItems(a, c) {
		t.Fatal("a changed detail caption compared equal")
	}
}

// TestSparklineSpansTheWholeWidth: the columns are spread from the left edge to
// the right one, so an uneven column width leaves no dead strip.
func TestSparklineSpansTheWholeWidth(t *testing.T) {
	const width, height = 436, 20
	samples := make([]int, 30)
	for index := range samples {
		samples[index] = 100
	}
	pixels := make([]byte, width*height*4)
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: width * 4}
	m := &Menu{}
	withContent := func(col color.RGBA) color.RGBA { return col }
	m.drawSparkline(canvas, samples, 30, 0, 0, width, height, 1, false, withContent)

	inkColumn := func(x int32) bool {
		for y := int32(0); y < height; y++ {
			if pixels[(y*width+x)*4+3] != 0 {
				return true
			}
		}
		return false
	}
	if !inkColumn(0) {
		t.Fatal("the graph leaves a dead strip at the left edge")
	}
	if !inkColumn(width - 1) {
		t.Fatal("the graph does not reach the right edge")
	}
}
