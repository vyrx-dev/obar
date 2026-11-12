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
	if faces == nil {
		return 0
	}
	cellWidth := theme.WorkspaceCellWidth * scale
	x := theme.WorkspaceLeftPadding * scale
	right := int32(0)
	baseline := textBaseline(canvas, faces, "0", scale)

	for _, workspace := range workspaces {
		active := workspace.IsActive || workspace.IsFocused
		if active {
			// The active block belongs to the plate, so it carries the same
			// surface alpha instead of reading as an opaque patch.
			canvas.FillSurfaceRect(x, 0, cellWidth, canvas.H, theme.WorkspaceActiveBackground)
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
