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

func TestDrawWorkspacesFocusedAndUnfocusedKeycaps(t *testing.T) {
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

	pillY := (theme.BarHeight - theme.WorkspacePillHeight) / 2
	cell0X := theme.WorkspaceLeftPadding
	cell1X := cell0X + theme.WorkspaceCellWidth
	cell2X := cell1X + theme.WorkspaceCellWidth

	// Focused cell: outer corner stays bar background (rounded), top straight
	// edge has the hairline border, interior just inside the border has the
	// raised fill, and rows outside the pill stay bar background.
	if got := workspacePixel(canvas, cell0X, pillY); got != theme.BarBackground {
		t.Fatalf("focused corner = %+v, want BarBackground %+v", got, theme.BarBackground)
	}
	if got := workspacePixel(canvas, cell0X+theme.WorkspaceCellWidth/2, pillY-1); got != theme.BarBackground {
		t.Fatalf("above focused keycap = %+v, want BarBackground %+v", got, theme.BarBackground)
	}
	if got := workspacePixel(canvas, cell0X+theme.WorkspaceCellWidth/2, pillY); got != theme.WorkspaceActiveBorder {
		t.Fatalf("focused top border = %+v, want WorkspaceActiveBorder %+v", got, theme.WorkspaceActiveBorder)
	}
	if got := workspacePixel(canvas, cell0X+theme.WorkspaceCellWidth/2, pillY+1); got != theme.WorkspaceActiveBackground {
		t.Fatalf("focused interior = %+v, want WorkspaceActiveBackground %+v", got, theme.WorkspaceActiveBackground)
	}

	// Unfocused-active cell: quieter recessed keycap distinct from focused.
	if got := workspacePixel(canvas, cell1X+theme.WorkspaceCellWidth/2, pillY); got != theme.WorkspaceUnfocusedBorder {
		t.Fatalf("unfocused-active border = %+v, want WorkspaceUnfocusedBorder %+v", got, theme.WorkspaceUnfocusedBorder)
	}
	if got := workspacePixel(canvas, cell1X+theme.WorkspaceCellWidth/2, pillY+1); got != theme.WorkspaceUnfocusedBackground {
		t.Fatalf("unfocused-active interior = %+v, want WorkspaceUnfocusedBackground %+v", got, theme.WorkspaceUnfocusedBackground)
	}

	// Inactive cell: no chip background.
	if got := workspacePixel(canvas, cell2X+theme.WorkspaceCellWidth/2, pillY); got != theme.BarBackground {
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

	pillY := (theme.BarHeight - theme.WorkspacePillHeight) / 2
	barY := pillY + theme.WorkspacePillHeight - theme.WorkspaceUrgentBarHeight - 1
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
