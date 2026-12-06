package modules

import (
	"image/color"
	"testing"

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
