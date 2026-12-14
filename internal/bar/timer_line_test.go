package bar

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func timerTestFaces(t *testing.T, scale int32) *render.FaceSet {
	t.Helper()
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("bold font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.ModuleIconSize*scale))
	if err != nil {
		t.Skipf("module icon font unavailable: %v", err)
	}
	return &render.FaceSet{Primary: primary, Bold: bold, Fallback: fallback, Icon: icon}
}

func timerPixel(canvas *render.Canvas, x, y int32) color.RGBA {
	off := int(y)*int(canvas.Stride) + int(x)*4
	return color.RGBA{R: canvas.Pix[off+2], G: canvas.Pix[off+1], B: canvas.Pix[off+0], A: canvas.Pix[off+3]}
}

func newTimerCanvas(width, height int32) *render.Canvas {
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	canvas.Fill(theme.BarBackground)
	return canvas
}

func TestTimerLineWidth(t *testing.T) {
	tests := []struct {
		name  string
		line  TimerLine
		width int32
		want  int32
	}{
		{"zero value hidden", TimerLine{}, 1000, 0},
		{"zero width hidden", TimerLine{Remaining: time.Minute, Total: time.Minute}, 0, 0},
		{"negative width hidden", TimerLine{Remaining: time.Minute, Total: time.Minute}, -1, 0},
		{"zero total hidden", TimerLine{Remaining: time.Second, Total: 0}, 1000, 0},
		{"negative total hidden", TimerLine{Remaining: time.Second, Total: -time.Second}, 1000, 0},
		{"zero remaining hidden", TimerLine{Remaining: 0, Total: time.Minute}, 1000, 0},
		{"negative remaining hidden", TimerLine{Remaining: -time.Second, Total: time.Minute}, 1000, 0},
		{"full remaining", TimerLine{Remaining: time.Minute, Total: time.Minute}, 1000, 1000},
		{"overfull clamps", TimerLine{Remaining: 2 * time.Minute, Total: time.Minute}, 1000, 1000},
		{"half odd width ceils", TimerLine{Remaining: 5 * time.Second, Total: 10 * time.Second}, 1001, 501},
		{"half even width", TimerLine{Remaining: 5 * time.Second, Total: 10 * time.Second}, 1000, 500},
		{"tiny fraction keeps a pixel", TimerLine{Remaining: time.Nanosecond, Total: 3 * time.Second}, 10, 1},
		{"third ceils", TimerLine{Remaining: time.Second, Total: 3 * time.Second}, 10, 4},
		{"large duration full-minus-one", TimerLine{Remaining: 24*time.Hour - time.Nanosecond, Total: 24 * time.Hour}, 3840, 3840},
		{"large width no overflow", TimerLine{Remaining: time.Duration(math.MaxInt64) / 2, Total: time.Duration(math.MaxInt64)}, math.MaxInt32, math.MaxInt32/2 + 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.line.Width(test.width); got != test.want {
				t.Fatalf("Width(%d) = %d, want %d", test.width, got, test.want)
			}
		})
	}
}

func TestTimerLineColor(t *testing.T) {
	running := TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
	if got := running.Color(); got != (color.RGBA{R: 0x6f, G: 0x97, B: 0xb8, A: 0xff}) {
		t.Fatalf("running color = %+v", got)
	}
	paused := running
	paused.Paused = true
	if got := paused.Color(); got != theme.MenuSecondaryForeground {
		t.Fatalf("paused color = %+v, want MenuSecondaryForeground", got)
	}
	brk := running
	brk.Break = true
	if got := brk.Color(); got != theme.ActiveGreen {
		t.Fatalf("break color = %+v, want ActiveGreen", got)
	}
	pausedBreak := brk
	pausedBreak.Paused = true
	if got := pausedBreak.Color(); got != theme.MenuSecondaryForeground {
		t.Fatalf("paused break color = %+v, want frozen gray", got)
	}
}

func timerLineY(height, scale int32, position theme.BarPosition) int32 {
	if position == theme.BarTop {
		return height - theme.TimerLineHeight*scale
	}
	return 0
}

func TestDrawTimerLinePixelsScaleWidthAndState(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		for _, scale := range []int32{1, 2} {
			for _, width := range []int32{101, 200} {
				t.Run("edge/scale/width", func(t *testing.T) {
					b := &Bar{scale: scale}
					b.SetLayout(Layout{Right: []ModuleID{ModuleClock}})
					b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
					height := theme.BarHeight * scale
					line := TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
					b.timerLine = func() TimerLine { return line }
					draw := func() *render.Canvas {
						canvas := newTimerCanvas(width, height)
						b.draw(canvas.Pix, width, height, canvas.Stride, scale)
						return canvas
					}

					canvas := draw()
					if got := b.PhysicalWidth(); got != width {
						t.Fatalf("PhysicalWidth = %d, want %d", got, width)
					}
					wantWidth := line.Width(width)
					if wantWidth != (width+1)/2 {
						t.Fatalf("width = %d, want half rounded up of %d", wantWidth, width)
					}
					bgY := height - 1
					if position == theme.BarTop {
						bgY = 0
					}
					bg := timerPixel(canvas, width-1, bgY)
					lineY := timerLineY(height, scale, position)
					lineH := theme.TimerLineHeight * scale
					for y := int32(0); y < height; y++ {
						for x := int32(0); x < width; x++ {
							got := timerPixel(canvas, x, y)
							want := bg
							if y >= lineY && y < lineY+lineH && x < wantWidth {
								want = line.Color()
							}
							if got != want {
								t.Fatalf("position %v scale %d width %d pixel (%d,%d) = %+v, want %+v",
									position, scale, width, x, y, got, want)
							}
						}
					}

					line.Paused = true
					canvas = draw()
					if got := timerPixel(canvas, 0, lineY); got != theme.MenuSecondaryForeground {
						t.Fatalf("paused line pixel = %+v, want gray", got)
					}

					line.Paused = false
					line.Break = true
					canvas = draw()
					if got := timerPixel(canvas, 0, lineY); got != theme.ActiveGreen {
						t.Fatalf("break line pixel = %+v, want active green", got)
					}

					line.Break = false
					line.Remaining = 0
					canvas = draw()
					if got := timerPixel(canvas, 0, lineY); got != bg {
						t.Fatalf("ended timer left pixel %+v, want background %+v", got, bg)
					}
				})
			}
		}
	}
}

func TestDrawTimerLineUrgentWorkspaceAboveTimer(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		for _, scale := range []int32{1, 2} {
			t.Run("edge/scale", func(t *testing.T) {
				faces := timerTestFaces(t, scale)
				width := int32(80 * scale)
				canvas := newTimerCanvas(width, theme.BarHeight*scale)
				canvas.Fill(theme.BarBackground)
				workspaces := []niri.Workspace{
					{ID: 1, Idx: 1, IsUrgent: true},
					{ID: 2, Idx: 2, IsFocused: true, IsUrgent: true},
					{ID: 3, Idx: 3, IsUrgent: true},
					{ID: 4, Idx: 4, IsUrgent: true},
				}
				modules.DrawWorkspacesStyledAt(canvas, faces, workspaces, scale, 0, modules.WorkspaceNumbers, nil)
				b := &Bar{scale: scale}
				b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
				b.storeWorkspaceRow(0, workspaces, scale)
				line := TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
				b.drawTimerLine(canvas, line, scale, modules.WorkspaceNumbers)

				cellWidth := theme.WorkspaceCellWidth * scale
				lead := theme.WorkspaceLeftPadding * scale
				height := theme.BarHeight * scale
				timerY := timerLineY(height, scale, position)
				timerH := theme.TimerLineHeight * scale
				urgentH := theme.WorkspaceUrgentBarHeight * scale
				urgentY := timerY - urgentH
				originalUrgentY := height - urgentH
				cellCenter := func(cell int32) int32 {
					return lead + cell*cellWidth + cellWidth/2
				}
				if got := timerPixel(canvas, cellCenter(0), timerY); got != line.Color() {
					t.Fatalf("timer missed desktop-facing edge = %+v, want line color", got)
				}
				if position == theme.BarTop {
					if got := timerPixel(canvas, cellCenter(0), urgentY); got != theme.WorkspaceUrgentForeground {
						t.Fatalf("restored urgent underline = %+v, want urgent red", got)
					}
					if got := timerPixel(canvas, cellCenter(1), urgentY); got == theme.WorkspaceUrgentForeground {
						t.Fatal("focused urgent cell received a second urgent underline")
					}
					nonOverlap := cellCenter(3)
					if got := timerPixel(canvas, nonOverlap, timerY); got != theme.WorkspaceUrgentForeground {
						t.Fatalf("non-overlapping urgent cell bottom = %+v, want its original underline", got)
					}
					if got := timerPixel(canvas, nonOverlap, urgentY); got == theme.WorkspaceUrgentForeground {
						t.Fatal("non-overlapping urgent cell was redrawn above the timer")
					}
				} else {
					if got := timerPixel(canvas, cellCenter(0), originalUrgentY); got != theme.WorkspaceUrgentForeground {
						t.Fatalf("bottom bar changed the original urgent underline = %+v, want urgent red", got)
					}
					if got := timerPixel(canvas, cellCenter(1), originalUrgentY); got == theme.WorkspaceUrgentForeground {
						t.Fatal("focused urgent cell received an urgent underline")
					}
					if got := timerPixel(canvas, cellCenter(0), timerH); got == theme.WorkspaceUrgentForeground {
						t.Fatal("bottom bar redrew an urgent underline inside the bar")
					}
				}
				labelRed := false
				startY := int32(0)
				if position == theme.BarBottom {
					startY = timerH
				}
				endY := originalUrgentY
				if position == theme.BarTop {
					endY = urgentY
				}
				for y := startY; y < endY && !labelRed; y++ {
					for x := lead; x < lead+cellWidth; x++ {
						if timerPixel(canvas, x, y) == theme.WorkspaceUrgentForeground {
							labelRed = true
							break
						}
					}
				}
				if !labelRed {
					t.Fatal("urgent workspace label lost its red indication")
				}
			})
		}
	}
}

func TestDrawTimerLineNotInPills(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		faces := timerTestFaces(t, 1)
		canvas := newTimerCanvas(120, theme.BarHeight)
		workspaces := []niri.Workspace{{ID: 1, Idx: 1, IsUrgent: true}}
		modules.DrawWorkspacesStyledAt(canvas, faces, workspaces, 1, 0, modules.WorkspacePills, nil)
		b := &Bar{scale: 1}
		b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
		b.storeWorkspaceRow(0, workspaces, 1)
		line := TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
		b.drawTimerLine(canvas, line, 1, modules.WorkspacePills)
		sampleY := theme.BarHeight - theme.TimerLineHeight - theme.WorkspaceUrgentBarHeight
		if position == theme.BarTop {
			sampleY = theme.TimerLineHeight
		}
		if got := timerPixel(canvas, 9, sampleY); got == theme.WorkspaceUrgentForeground {
			t.Fatalf("position %v: pill style received a numbered urgent underline above the timer", position)
		}
	}
}

func TestTimerLineLeavesClockBoxAndClockPixelsStable(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		for _, scale := range []int32{1, 2} {
			t.Run("edge/scale", func(t *testing.T) {
				b := &Bar{scale: scale, faces: timerTestFaces(t, scale)}
				b.SetLayout(Layout{Right: []ModuleID{ModuleClock}})
				b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
				width, height := int32(400*scale), theme.BarHeight*scale
				var line TimerLine
				b.timerLine = func() TimerLine { return line }
				draw := func() *render.Canvas {
					canvas := newTimerCanvas(width, height)
					b.draw(canvas.Pix, width, height, canvas.Stride, scale)
					return canvas
				}

				plain := draw()
				clockBox := b.box(ModuleClock).Load()
				clockLeft, clockRight := unpackBox(clockBox)
				if clockRight <= clockLeft {
					t.Fatal("clock box is empty")
				}
				if !b.ClockContains(clockLeft/scale+1, theme.BarHeight/2) {
					t.Fatal("clock hit box does not contain the clock")
				}
				line = TimerLine{Remaining: 3 * time.Minute, Total: 4 * time.Minute}
				withLine := draw()
				if got := b.box(ModuleClock).Load(); got != clockBox {
					t.Fatalf("timer line moved the clock hit box: %d -> %d", clockBox, got)
				}
				if !b.ClockContains(clockLeft/scale+1, theme.BarHeight/2) {
					t.Fatal("timer line moved clock hit testing")
				}
				lineY := timerLineY(height, scale, position)
				lineEnd := lineY + theme.TimerLineHeight*scale
				for y := int32(0); y < height; y++ {
					if y >= lineY && y < lineEnd {
						continue
					}
					for x := int32(0); x < width; x++ {
						if got, want := timerPixel(withLine, x, y), timerPixel(plain, x, y); got != want {
							t.Fatalf("timer line changed clock pixel (%d,%d): %+v -> %+v", x, y, want, got)
						}
					}
				}
				if !b.DragAllowed(10*scale, theme.BarHeight-1) {
					t.Fatal("empty bar under the timer line stopped accepting drags")
				}
			})
		}
	}
}

func TestTimerLineSwitchesEdgesOnSameBar(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		t.Run("scale", func(t *testing.T) {
			b := &Bar{scale: scale}
			b.SetLayout(Layout{Right: []ModuleID{ModuleClock}})
			line := TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
			b.timerLine = func() TimerLine { return line }
			width, height := int32(200*scale), theme.BarHeight*scale
			drawAt := func(position theme.BarPosition) *render.Canvas {
				b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
				canvas := newTimerCanvas(width, height)
				b.draw(canvas.Pix, width, height, canvas.Stride, scale)
				return canvas
			}

			bottom := drawAt(theme.BarBottom)
			top := drawAt(theme.BarTop)
			if got := timerPixel(bottom, 0, 0); got != line.Color() {
				t.Fatalf("bottom bar line at y=0 = %+v, want line color", got)
			}
			if got := timerPixel(bottom, 0, height-1); got == line.Color() {
				t.Fatal("bottom bar left the line at the screen-facing edge")
			}
			if got := timerPixel(top, 0, height-theme.TimerLineHeight*scale); got != line.Color() {
				t.Fatalf("top bar line at y=height-line = %+v, want line color", got)
			}
			if got := timerPixel(top, 0, 0); got == line.Color() {
				t.Fatal("top bar left the line at the screen-facing edge")
			}
		})
	}
}

func TestTimerLineHiddenWhenClockDisabled(t *testing.T) {
	for _, position := range []theme.BarPosition{theme.BarBottom, theme.BarTop} {
		b := &Bar{scale: 1, faces: timerTestFaces(t, 1)}
		b.SetLayout(Layout{})
		b.SetPlacement(theme.BarPlacement{Position: position, Height: theme.BarHeight})
		calls := 0
		b.timerLine = func() TimerLine {
			calls++
			return TimerLine{Remaining: time.Minute, Total: 2 * time.Minute}
		}
		canvas := newTimerCanvas(200, theme.BarHeight)
		b.draw(canvas.Pix, 200, theme.BarHeight, canvas.Stride, 1)
		if calls != 0 {
			t.Fatalf("hidden clock queried the timer line %d times", calls)
		}
		if got := b.PhysicalWidth(); got != 200 {
			t.Fatalf("PhysicalWidth = %d, want 200", got)
		}
		bg := timerPixel(canvas, 0, 0)
		if got := timerPixel(canvas, 0, theme.BarHeight-1); got != bg {
			t.Fatalf("position %v: disabled clock drew a timer pixel %+v", position, got)
		}
	}
}
