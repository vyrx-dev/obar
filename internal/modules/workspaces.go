// Package modules draws the bar's modules: workspaces and the clock.
package modules

import (
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWorkspaces draws one 16 px cell per workspace, starting one pixel from
// the left edge. The active workspace gets a full-height block. It returns the
// right edge of the last cell so the bar can keep drags off the labels.
func DrawWorkspaces(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32) int32 {
	return DrawWorkspacesAt(canvas, faces, workspaces, scale, 0)
}

// WorkspacesWidth is the ink width of the whole cell row: the one-pixel lead
// plus one 16 px cell per workspace.
func WorkspacesWidth(faces *render.FaceSet, workspaces []niri.Workspace, scale int32) int32 {
	if faces == nil || len(workspaces) == 0 {
		return 0
	}
	return (theme.WorkspaceLeftPadding + int32(len(workspaces))*theme.WorkspaceCellWidth) * scale
}

// WorkspaceCellAt maps a physical bar x coordinate to a workspace cell index
// in a row drawn at rowLeft. The row starts one scaled pixel in and every cell
// is 16 scaled pixels wide. It returns -1 for the lead pixel, the right edge
// and anything outside the row.
func WorkspaceCellAt(rowLeft int32, count int, x int32, scale int32) int {
	if count <= 0 || scale <= 0 {
		return -1
	}
	left := rowLeft + theme.WorkspaceLeftPadding*scale
	if x < left {
		return -1
	}
	index := (x - left) / (theme.WorkspaceCellWidth * scale)
	if index >= int32(count) {
		return -1
	}
	return int(index)
}

// DrawWorkspacesAt draws the cell row starting at left, so the Phase 13 layout
// editor can place workspaces in the centre or the right section too. left is
// the row's own left edge; the usual one-pixel lead is added inside it.
func DrawWorkspacesAt(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32, left int32) int32 {
	if faces == nil {
		return left
	}
	cellWidth := theme.WorkspaceCellWidth * scale
	x := left + theme.WorkspaceLeftPadding*scale
	right := left
	baseline := textBaseline(canvas, faces, "0", scale)

	for _, workspace := range workspaces {
		active := workspace.IsActive || workspace.IsFocused
		if active {
			canvas.FillRect(x, 0, cellWidth, canvas.H, theme.WorkspaceActiveBackground)
		}

		label := workspace.Label()
		textWidth := int32(faces.MeasureString(label))
		textX := x + (cellWidth-textWidth)/2
		foreground := theme.WorkspaceInactiveForeground
		if active {
			foreground = theme.WorkspaceActiveForeground
		}
		canvas.DrawString(faces, textX, baseline, label, foreground)

		x += cellWidth
		right = x
	}
	return right
}
