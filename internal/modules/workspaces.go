// Package modules draws the bar's modules: workspaces and the clock.
package modules

import (
	"image/color"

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
// Active workspaces fill the full bar height flush to the screen edge and snap
// immediately on compositor events (zero frame-chasing), distinguishing four
// practical states:
//   - focused: raised cool-charcoal block with semibold bright label
//   - active on an unfocused monitor: quieter recessed block with secondary label
//   - urgent (when not focused): danger-tinted semibold label and 2 px bottom bar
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
	urgentBarH := theme.WorkspaceUrgentBarHeight * scale
	if urgentBarH > canvas.H {
		urgentBarH = canvas.H
	}

	for _, workspace := range workspaces {
		if workspace.IsFocused {
			canvas.FillRect(x, 0, cellWidth, canvas.H, theme.WorkspaceActiveBackground)
		} else if workspace.IsActive {
			canvas.FillRect(x, 0, cellWidth, canvas.H, theme.WorkspaceUnfocusedBackground)
		}

		label := workspace.Label()
		canvas.SetClip(x, 0, cellWidth, canvas.H)
		switch {
		case workspace.IsFocused:
			drawWorkspaceLabel(canvas, faces, x, baseline, cellWidth, label, true, theme.WorkspaceActiveForeground)
		case workspace.IsUrgent:
			drawWorkspaceLabel(canvas, faces, x, baseline, cellWidth, label, true, theme.WorkspaceUrgentForeground)
			canvas.FillRect(x, canvas.H-urgentBarH, cellWidth, urgentBarH, theme.WorkspaceUrgentForeground)
		case workspace.IsActive:
			drawWorkspaceLabel(canvas, faces, x, baseline, cellWidth, label, false, theme.WorkspaceUnfocusedForeground)
		default:
			drawWorkspaceLabel(canvas, faces, x, baseline, cellWidth, label, false, theme.WorkspaceInactiveForeground)
		}
		canvas.ClearClip()

		x += cellWidth
		right = x
	}
	return right
}

func drawWorkspaceLabel(canvas *render.Canvas, faces *render.FaceSet, cellX, baseline, cellWidth int32, label string, bold bool, col color.RGBA) {
	measure := faces.MeasureString
	if bold {
		measure = faces.MeasureStringBold
	}
	textWidth := int32(measure(label))
	if textWidth > cellWidth {
		fitted := render.Ellipsize(func(r rune) int32 { return int32(measure(string(r))) }, label, cellWidth)
		if fitted != "" && fitted != "…" {
			label = fitted
			textWidth = int32(measure(label))
		}
	}
	textX := cellX + (cellWidth-textWidth)/2
	if textWidth > cellWidth {
		textX = cellX
	}
	if bold {
		canvas.DrawStringBold(faces, textX, baseline, label, col)
	} else {
		canvas.DrawString(faces, textX, baseline, label, col)
	}
}
