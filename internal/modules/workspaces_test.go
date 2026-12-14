package modules

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestWorkspaceCellAt(t *testing.T) {
	tests := []struct {
		name    string
		rowLeft int32
		count   int
		x       int32
		scale   int32
		want    int
	}{
		{"before the row", 100, 3, 99, 1, -1},
		{"the one-pixel lead", 100, 3, 100, 1, -1},
		{"first cell", 100, 3, 101, 1, 0},
		{"first cell last pixel", 100, 3, 116, 1, 0},
		{"second cell", 100, 3, 117, 1, 1},
		{"last cell", 100, 3, 148, 1, 2},
		{"right edge", 100, 3, 149, 1, -1},
		{"empty row", 100, 0, 101, 1, -1},
		{"zero scale", 100, 3, 101, 0, -1},
		{"scaled lead", 100, 2, 101, 2, -1},
		{"scaled first cell", 100, 2, 102, 2, 0},
		{"scaled first cell last pixel", 100, 2, 133, 2, 0},
		{"scaled second cell", 100, 2, 134, 2, 1},
		{"scaled right edge", 100, 2, 166, 2, -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := WorkspaceCellAt(test.rowLeft, test.count, test.x, test.scale); got != test.want {
				t.Fatalf("WorkspaceCellAt(%d, %d, %d, %d) = %d, want %d",
					test.rowLeft, test.count, test.x, test.scale, got, test.want)
			}
		})
	}
}

func newWorkspaceCanvas() *render.Canvas {
	const w, h = 120, theme.BarHeight
	c := &render.Canvas{Pix: make([]byte, w*h*4), W: w, H: h, Stride: w * 4}
	c.Fill(theme.BarBackground)
	return c
}

func workspacePixel(c *render.Canvas, x, y int32) color.RGBA {
	off := int(y)*int(c.Stride) + int(x)*4
	return color.RGBA{R: c.Pix[off+2], G: c.Pix[off+1], B: c.Pix[off+0], A: c.Pix[off+3]}
}

func TestDrawWorkspacesFocusedAndUnfocusedBlocks(t *testing.T) {
	faces := iconFaces(t)
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2, IsActive: true, IsFocused: false},
		{ID: 3, Idx: 3},
	}
	canvas := newWorkspaceCanvas()
	right := DrawWorkspacesAt(canvas, faces, workspaces, 1, 0)
	wantRight := WorkspacesWidth(faces, workspaces, 1)
	if right != wantRight {
		t.Fatalf("DrawWorkspacesAt right = %d, want %d", right, wantRight)
	}

	cell0X := theme.WorkspaceLeftPadding
	cell1X := cell0X + theme.WorkspaceCellWidth
	cell2X := cell1X + theme.WorkspaceCellWidth

	// Focused cell fills the full bar height flush from y=0 to y=BarHeight-1.
	for _, pt := range [][2]int32{
		{cell0X, 0},
		{cell0X + theme.WorkspaceCellWidth - 1, 0},
		{cell0X, theme.BarHeight - 1},
		{cell0X + theme.WorkspaceCellWidth - 1, theme.BarHeight - 1},
	} {
		if got := workspacePixel(canvas, pt[0], pt[1]); got != theme.WorkspaceActiveBackground {
			t.Fatalf("focused pixel (%d,%d) = %+v, want WorkspaceActiveBackground %+v",
				pt[0], pt[1], got, theme.WorkspaceActiveBackground)
		}
	}

	// Unfocused-active cell fills the full bar height with the quieter recessed tone.
	if got := workspacePixel(canvas, cell1X, 0); got != theme.WorkspaceUnfocusedBackground {
		t.Fatalf("unfocused-active top = %+v, want WorkspaceUnfocusedBackground %+v",
			got, theme.WorkspaceUnfocusedBackground)
	}
	if got := workspacePixel(canvas, cell1X, theme.BarHeight-1); got != theme.WorkspaceUnfocusedBackground {
		t.Fatalf("unfocused-active bottom = %+v, want WorkspaceUnfocusedBackground %+v",
			got, theme.WorkspaceUnfocusedBackground)
	}

	// Inactive cell leaves the bar background untouched.
	if got := workspacePixel(canvas, cell2X, 0); got != theme.BarBackground {
		t.Fatalf("inactive cell top = %+v, want BarBackground %+v", got, theme.BarBackground)
	}
}

func TestDrawWorkspacesUrgentIndicator(t *testing.T) {
	faces := iconFaces(t)
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, IsActive: true, IsFocused: true, IsUrgent: true},
		{ID: 2, Idx: 2, IsUrgent: true},
	}
	canvas := newWorkspaceCanvas()
	DrawWorkspacesAt(canvas, faces, workspaces, 1, 0)

	barY := theme.BarHeight - theme.WorkspaceUrgentBarHeight
	cell0Center := theme.WorkspaceLeftPadding + theme.WorkspaceCellWidth/2
	cell1Center := theme.WorkspaceLeftPadding + theme.WorkspaceCellWidth + theme.WorkspaceCellWidth/2

	// Background urgent cell draws the bottom danger bar.
	if got := workspacePixel(canvas, cell1Center, barY); got != theme.WorkspaceUrgentForeground {
		t.Fatalf("urgent bar pixel = %+v, want WorkspaceUrgentForeground %+v", got, theme.WorkspaceUrgentForeground)
	}
	// Already-focused cell skips the extra urgent bar.
	if got := workspacePixel(canvas, cell0Center, barY); got == theme.WorkspaceUrgentForeground {
		t.Fatalf("focused cell drew redundant urgent bar: %+v", got)
	}
}

func TestDrawWorkspacePillsStatesAndCells(t *testing.T) {
	faces := iconFaces(t)
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2, IsActive: true},
		{ID: 3, Idx: 3},
		{ID: 4, Idx: 4, IsUrgent: true},
	}
	canvas := newWorkspaceCanvas()
	right := DrawWorkspacesStyledAt(canvas, faces, workspaces, 1, 0, WorkspacePills, nil)
	if want := WorkspacesWidth(faces, workspaces, 1); right != want {
		t.Fatalf("pill row right = %d, want the numbered row width %d", right, want)
	}

	// Focused cell: a solid 14x6 capsule centred at y=14.
	if got := workspacePixel(canvas, 8, 14); got != theme.WorkspaceActiveForeground {
		t.Fatalf("focused pill middle = %+v, want WorkspaceActiveForeground", got)
	}
	if got := workspacePixel(canvas, 8, 11); got != theme.WorkspaceActiveForeground {
		t.Fatalf("focused pill top edge = %+v, want WorkspaceActiveForeground", got)
	}
	if got := workspacePixel(canvas, 1, 14); got != theme.BarBackground {
		t.Fatalf("focused cell lead pixel = %+v, want BarBackground", got)
	}

	// Unfocused monitor: a solid 10x6 capsule at a quieter tone, never a hollow
	// outline and never the focused tone.
	if got := workspacePixel(canvas, 25, 14); got != theme.WorkspaceUnfocusedForeground {
		t.Fatalf("unfocused capsule centre = %+v, want the solid WorkspaceUnfocusedForeground", got)
	}
	if got := workspacePixel(canvas, 21, 14); got != theme.WorkspaceUnfocusedForeground {
		t.Fatalf("unfocused capsule inner edge = %+v, want the same solid fill", got)
	}
	if got := workspacePixel(canvas, 17, 14); got != theme.BarBackground {
		t.Fatalf("unfocused cell lead pixel = %+v, want BarBackground", got)
	}

	// Inactive: a muted 5x5 dot.
	if got := workspacePixel(canvas, 38, 14); got != theme.WorkspaceInactiveForeground {
		t.Fatalf("inactive dot = %+v, want WorkspaceInactiveForeground", got)
	}
	if got := workspacePixel(canvas, 34, 14); got != theme.BarBackground {
		t.Fatalf("inactive cell lead pixel = %+v, want BarBackground", got)
	}

	// Urgent: a 6x6 danger dot.
	if got := workspacePixel(canvas, 56, 14); got != theme.WorkspaceUrgentForeground {
		t.Fatalf("urgent dot = %+v, want WorkspaceUrgentForeground", got)
	}
}

func TestWorkspacePillTargets(t *testing.T) {
	focused := workspacePillTarget(niri.Workspace{IsFocused: true, IsUrgent: true, IsActive: true})
	if focused.Width != float64(theme.WorkspacePillFocusedWidth) ||
		focused.Height != float64(theme.WorkspacePillHeight) ||
		focused.Color != theme.WorkspaceActiveForeground {
		t.Fatalf("focused+urgent target = %+v, want the focused capsule", focused)
	}
	urgent := workspacePillTarget(niri.Workspace{IsUrgent: true, IsActive: true})
	if urgent.Width != float64(theme.WorkspaceUrgentDotSize) ||
		urgent.Height != float64(theme.WorkspaceUrgentDotSize) ||
		urgent.Color != theme.WorkspaceUrgentForeground {
		t.Fatalf("urgent target = %+v, want the danger dot", urgent)
	}
	active := workspacePillTarget(niri.Workspace{IsActive: true})
	if active.Width != float64(theme.WorkspacePillUnfocusedWidth) ||
		active.Height != float64(theme.WorkspacePillHeight) ||
		active.Color != theme.WorkspaceUnfocusedForeground {
		t.Fatalf("active target = %+v, want the solid unfocused capsule", active)
	}
	if active.Color.A != 0xff {
		t.Fatalf("active target alpha = %d, want a fully opaque solid capsule", active.Color.A)
	}
	inactive := workspacePillTarget(niri.Workspace{})
	if inactive.Width != float64(theme.WorkspaceDotSize) ||
		inactive.Height != float64(theme.WorkspaceDotSize) ||
		inactive.Color != theme.WorkspaceInactiveForeground {
		t.Fatalf("inactive target = %+v, want the muted dot", inactive)
	}
}

func TestWorkspacePillsFocusTransitionMorphsBothCells(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	var transition WorkspaceTransition
	first := []niri.Workspace{{ID: 1, IsFocused: true}, {ID: 2}}
	values, settled := transition.Advance(first, WorkspacePills, start)
	if !settled {
		t.Fatal("the first population animated instead of snapping")
	}
	if values[0].Width != float64(theme.WorkspacePillFocusedWidth) ||
		values[1].Width != float64(theme.WorkspaceDotSize) {
		t.Fatalf("initial widths = %v/%v, want 14/5", values[0].Width, values[1].Width)
	}

	second := []niri.Workspace{{ID: 1}, {ID: 2, IsFocused: true}}
	values, settled = transition.Advance(second, WorkspacePills, start.Add(time.Millisecond))
	if settled {
		t.Fatal("a focus move settled immediately instead of morphing")
	}
	if values[0].Width <= float64(theme.WorkspaceDotSize) ||
		values[1].Width >= float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("start of the morph = %v/%v, want the previous shapes", values[0].Width, values[1].Width)
	}

	middle := start.Add(time.Millisecond + theme.WorkspaceTransitionDuration/2)
	values, settled = transition.Advance(second, WorkspacePills, middle)
	if settled {
		t.Fatal("the morph settled at the halfway point")
	}
	if values[0].Width <= float64(theme.WorkspaceDotSize) || values[0].Width >= float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("outgoing width = %v, want between 5 and 14", values[0].Width)
	}
	if values[1].Width <= float64(theme.WorkspaceDotSize) || values[1].Width >= float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("incoming width = %v, want between 5 and 14", values[1].Width)
	}
	if values[1].Width <= values[0].Width {
		t.Fatalf("incoming width %v is not ahead of outgoing %v", values[1].Width, values[0].Width)
	}

	end := start.Add(time.Millisecond + theme.WorkspaceTransitionDuration)
	values, settled = transition.Advance(second, WorkspacePills, end)
	if !settled {
		t.Fatal("the morph did not settle at its end time")
	}
	if values[0].Width != float64(theme.WorkspaceDotSize) ||
		values[1].Width != float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("settled widths = %v/%v, want 5/14", values[0].Width, values[1].Width)
	}
	if values[1].Color != theme.WorkspaceActiveForeground {
		t.Fatalf("settled focused colour = %+v, want WorkspaceActiveForeground", values[1].Color)
	}
}

func TestWorkspacePillsInterruptedMorphRetargetsFromCurrent(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	var transition WorkspaceTransition
	first := []niri.Workspace{{ID: 1, IsFocused: true}, {ID: 2}}
	second := []niri.Workspace{{ID: 1}, {ID: 2, IsFocused: true}}
	transition.Advance(first, WorkspacePills, start)

	middle := start.Add(theme.WorkspaceTransitionDuration / 2)
	values, _ := transition.Advance(second, WorkspacePills, middle)
	before := values[0].Width

	values, settled := transition.Advance(first, WorkspacePills, middle)
	if settled {
		t.Fatal("a mid-flight retarget settled immediately")
	}
	if math.Abs(values[0].Width-before) > 0.001 {
		t.Fatalf("retarget jumped from %v to %v; it must start at the drawn width", before, values[0].Width)
	}

	values, settled = transition.Advance(first, WorkspacePills, middle.Add(theme.WorkspaceTransitionDuration))
	if !settled {
		t.Fatal("the retargeted morph did not settle")
	}
	if values[0].Width != float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("retargeted width = %v, want 14", values[0].Width)
	}
}

func TestWorkspaceTransitionSnapsOnStyleAndListChanges(t *testing.T) {
	clock := time.Unix(1_700_000_000, 0)
	var transition WorkspaceTransition
	list := []niri.Workspace{{ID: 1, IsFocused: true}, {ID: 2}}
	if _, settled := transition.Advance(list, WorkspaceNumbers, clock); !settled {
		t.Fatal("a numbered row requested animation frames")
	}
	values, settled := transition.Advance(list, WorkspacePills, clock)
	if !settled {
		t.Fatal("the style toggle animated instead of snapping")
	}
	if values[0].Width != float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("snapped style width = %v, want 14", values[0].Width)
	}

	values, settled = transition.Advance(list[:1], WorkspacePills, clock)
	if !settled || len(values) != 1 {
		t.Fatalf("a removed workspace animated: settled=%v len=%d", settled, len(values))
	}
	if _, settled := transition.Advance([]niri.Workspace{{ID: 9}}, WorkspacePills, clock); !settled {
		t.Fatal("a replaced workspace ID animated instead of snapping")
	}
}
