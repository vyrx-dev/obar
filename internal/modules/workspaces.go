// Package modules draws the bar's modules. Phase 1 has only the workspace
// indicators.
package modules

import (
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawWorkspaces draws one 16 px cell per workspace, starting one pixel from
// the left edge. The active workspace gets a full-height block.
func DrawWorkspaces(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32) {
	if faces == nil {
		return
	}
	cellWidth := theme.WorkspaceCellWidth * scale
	x := theme.WorkspaceLeftPadding * scale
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
	}
}

func textBaseline(canvas *render.Canvas, faces *render.FaceSet, label string, scale int32) int32 {
	minY, maxY, ok := faces.InkExtent(label)
	if ok {
		// The reference bar sits one logical pixel lower than ink centring.
		return (canvas.H-int32(maxY-minY))/2 - int32(minY) + scale
	}
	ascent, descent, _ := faces.Metrics()
	return (canvas.H+int32(ascent)-int32(descent))/2 + scale
}
