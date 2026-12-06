// Package modules draws the bar's modules: workspaces and the clock.
package modules

import (
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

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
//
// Transitions snap immediately on compositor events (zero frame-chasing) while
// distinguishing four practical states:
//   - focused: raised rounded keycap with crisp hairline and semibold label
//   - active on an unfocused monitor: quieter recessed hairline keycap
//   - urgent (when not focused): danger-tinted label and 2 px bottom accent bar
//   - inactive: uncluttered muted label on the bar surface
func DrawWorkspacesAt(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32, left int32) int32 {
	if faces == nil {
		return left
	}
	if scale < 1 {
		scale = 1
	}
	cellWidth := theme.WorkspaceCellWidth * scale
	x := left + theme.WorkspaceLeftPadding*scale
	right := left
	baseline := textBaseline(canvas, faces, "0", scale)

	pillHeight := theme.WorkspacePillHeight * scale
	if pillHeight > canvas.H {
		pillHeight = canvas.H
	}
	pillY := (canvas.H - pillHeight) / 2
	radius := theme.WorkspacePillRadius * scale
	border := theme.MenuBorderWidth * scale

	for _, workspace := range workspaces {
		if workspace.IsFocused {
			canvas.FillRoundRect(x, pillY, cellWidth, pillHeight, radius, theme.WorkspaceActiveBackground)
			canvas.StrokeRoundRectCorners(x, pillY, cellWidth, pillHeight, radius, radius, radius, radius, border, theme.WorkspaceActiveBorder)
		} else if workspace.IsActive {
			canvas.FillRoundRect(x, pillY, cellWidth, pillHeight, radius, theme.WorkspaceUnfocusedBackground)
			canvas.StrokeRoundRectCorners(x, pillY, cellWidth, pillHeight, radius, radius, radius, radius, border, theme.WorkspaceUnfocusedBorder)
		}

		label := workspace.Label()
		switch {
		case workspace.IsFocused:
			textWidth := int32(faces.MeasureStringBold(label))
			textX := x + (cellWidth-textWidth)/2
			canvas.DrawStringBold(faces, textX, baseline, label, theme.WorkspaceActiveForeground)
		case workspace.IsUrgent:
			textWidth := int32(faces.MeasureStringBold(label))
			textX := x + (cellWidth-textWidth)/2
			canvas.DrawStringBold(faces, textX, baseline, label, theme.WorkspaceUrgentForeground)
			barW := theme.WorkspaceUrgentBarWidth * scale
			barH := theme.WorkspaceUrgentBarHeight * scale
			barX := x + (cellWidth-barW)/2
			barY := pillY + pillHeight - barH - scale
			if barY < 0 {
				barY = 0
			}
			canvas.FillRoundRect(barX, barY, barW, barH, scale, theme.WorkspaceUrgentForeground)
		case workspace.IsActive:
			textWidth := int32(faces.MeasureString(label))
			textX := x + (cellWidth-textWidth)/2
			canvas.DrawString(faces, textX, baseline, label, theme.WorkspaceUnfocusedForeground)
		default:
			textWidth := int32(faces.MeasureString(label))
			textX := x + (cellWidth-textWidth)/2
			canvas.DrawString(faces, textX, baseline, label, theme.WorkspaceInactiveForeground)
		}

		x += cellWidth
		right = x
	}
	return right
}
