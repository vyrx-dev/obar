// Package modules draws the bar's modules: workspaces and the clock.
package modules

import (
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// WorkspaceTickX is the accent tick's left edge under slot index, in physical
// pixels. A negative index means there is no active slot and no tick.
func WorkspaceTickX(index int, scale int32) int32 {
	if index < 0 {
		return -1
	}
	return (theme.WorkspaceLeftPadding + int32(index)*theme.WorkspaceCellWidth + theme.WorkspaceTickSideAir) * scale
}

// DrawWorkspaces draws one 16 px slot per workspace, starting at the eight pixel
// inset and with no gaps. The active number is 12 px semibold #d0d0d0 and the
// inactive numbers are 11 px regular #505050, both on one optical line. tickX is
// the accent tick's left edge in physical pixels; negative draws no tick. It
// returns the right edge of the last slot so the bar can keep drags off the
// labels.
func DrawWorkspaces(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32, tickX int32) int32 {
	if faces == nil {
		return 0
	}
	cellWidth := theme.WorkspaceCellWidth * scale
	x := theme.WorkspaceLeftPadding * scale
	right := int32(0)
	opticalCentre := canvas.H/2 + scale
	activeFace := faces.Bold
	if activeFace == nil {
		activeFace = faces.Primary
	}
	inactiveFace := faces.Small
	if inactiveFace == nil {
		inactiveFace = faces.Primary
	}
	inactiveSet := &render.FaceSet{Primary: inactiveFace, Fallback: faces.Fallback}
	activeBaseline := workspaceBaseline(activeFace, opticalCentre)
	inactiveBaseline := workspaceBaseline(inactiveFace, opticalCentre)

	for _, workspace := range workspaces {
		label := workspace.Label()
		centre := x + cellWidth/2
		if workspace.IsActive || workspace.IsFocused {
			canvas.DrawStringBold(faces, inkCentredPenX(activeFace, label, centre), activeBaseline,
				label, theme.WorkspaceActiveForeground)
		} else {
			canvas.DrawString(inactiveSet, inkCentredPenX(inactiveFace, label, centre), inactiveBaseline,
				label, theme.WorkspaceInactiveForeground)
		}
		x += cellWidth
		right = x
	}

	if tickX >= 0 {
		canvas.FillRect(tickX, theme.WorkspaceTickY*scale,
			theme.WorkspaceTickWidth*scale, theme.WorkspaceTickHeight*scale,
			theme.WorkspaceTickForeground)
	}
	return right
}

// inkCentredPenX places a label so the centre of its ink sits at centre. An
// empty label falls back to its advance width.
func inkCentredPenX(face *render.Face, label string, centre int32) int32 {
	if bounds, ok := face.InkBounds(label); ok {
		return centre - int32(bounds.Min.X+bounds.Max.X)/2
	}
	return centre - int32(face.MeasureString(label))/2
}

// workspaceBaseline puts the face's "0" ink centre on the shared optical line,
// so every digit and every face sits on one fixed baseline.
func workspaceBaseline(face *render.Face, opticalCentre int32) int32 {
	if minY, maxY, ok := face.InkExtent("0"); ok {
		return opticalCentre - int32(minY+maxY)/2
	}
	ascent, descent := 0, 0
	if face != nil {
		ascent, descent, _ = face.Metrics()
	}
	return opticalCentre + int32(ascent-descent)/2
}
