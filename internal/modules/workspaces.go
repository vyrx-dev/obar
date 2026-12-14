// Package modules draws the bar's modules: workspaces and the clock.
package modules

import (
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// WorkspaceStyle selects the drawn workspace form. The numbered style is the
// shipped flush-block row; the pill style draws a compact dot and capsule row
// inside the same 16 px cells.
type WorkspaceStyle uint8

const (
	WorkspaceNumbers WorkspaceStyle = iota
	WorkspacePills
)

// WorkspaceCellAnim is one cell's interpolated pill shape and tone. Width and
// height are logical pixels. Every state is a solid capsule, so a state change
// cross-fades shape and colour instead of popping between a fill and an outline.
type WorkspaceCellAnim struct {
	Width  float64
	Height float64
	Color  color.RGBA
}

// WorkspacesWidth is the ink width of the whole cell row: the one-pixel lead
// plus one 16 px cell per workspace. Both styles share it, so toggling the
// style never moves the modules beside the row.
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

// workspaceCellState is one workspace cell's in-flight morph. start is where
// the current segment began, target is the settled shape for the workspace's
// current state and current is the last published frame. Each cell tracks its
// own start timestamp so retargeting one workspace never restarts unrelated
// in-flight cells.
type workspaceCellState struct {
	id      uint64
	start   WorkspaceCellAnim
	target  WorkspaceCellAnim
	current WorkspaceCellAnim
	started time.Time
	running bool
}

// WorkspaceTransition owns one bar's pill animation. The zero value is ready to
// use and snaps on its first Advance. It is not safe for concurrent use; the bar
// drives it from its paint path, which already serializes on the Wayland lock,
// and only publishes plain values to callers.
type WorkspaceTransition struct {
	cells    []workspaceCellState
	values   []WorkspaceCellAnim
	style    WorkspaceStyle
	vertical bool
	duration time.Duration
	ready    bool
}

// Reset clears the transition so the next visible draw snaps without animating.
func (t *WorkspaceTransition) Reset() {
	t.ready = false
}

// Advance moves the transition to now and returns the interpolated cells plus
// whether they have settled. A settled result needs no further compositor
// frame, so the bar stops arming frame callbacks at that point. The first
// population, a style change and a workspace count or ID change all snap
// without animating; a focus move retargets only the changed cell(s) from their
// current interpolated shapes, so an interrupted morph never jumps and
// unrelated cells keep their original deadlines.
func (t *WorkspaceTransition) Advance(workspaces []niri.Workspace, style WorkspaceStyle, now time.Time) ([]WorkspaceCellAnim, bool) {
	return t.AdvanceOriented(workspaces, style, false, now)
}

// AdvanceOriented is Advance for either bar axis. A vertical bar draws the same
// pill states rotated into upright capsules, so the transition retargets the
// vertical dimensions and snaps once when the orientation changes instead of
// stretching a horizontal shape down the column.
func (t *WorkspaceTransition) AdvanceOriented(workspaces []niri.Workspace, style WorkspaceStyle, vertical bool, now time.Time) ([]WorkspaceCellAnim, bool) {
	// The numbered style never animates; snapping also covers the toggle back
	// to pills later.
	if style != WorkspacePills || !t.ready || t.style != style || t.vertical != vertical ||
		len(t.cells) != len(workspaces) || !t.sameIDs(workspaces) {
		t.snapOriented(workspaces, style, vertical)
		return t.publish(), true
	}

	anyRunning := false
	for index, workspace := range workspaces {
		cell := &t.cells[index]
		target := workspacePillTargetOriented(workspace, vertical)
		if cell.target != target {
			cell.start = t.sample(index, now)
			cell.target = target
			cell.started = now
			cell.running = true
		}
		if !cell.running {
			cell.current = cell.target
			continue
		}
		if !now.Before(cell.started.Add(t.duration)) {
			cell.current = cell.target
			cell.running = false
			continue
		}
		progress := render.EaseOutCubic(float64(now.Sub(cell.started)) / float64(t.duration))
		cell.current = blendWorkspaceCell(cell.start, cell.target, progress)
		anyRunning = true
	}
	return t.publish(), !anyRunning
}

// snap replaces every cell with its settled shape and clears any running morph.
func (t *WorkspaceTransition) snap(workspaces []niri.Workspace, style WorkspaceStyle) {
	t.snapOriented(workspaces, style, false)
}

func (t *WorkspaceTransition) snapOriented(workspaces []niri.Workspace, style WorkspaceStyle, vertical bool) {
	if t.duration <= 0 {
		t.duration = theme.WorkspaceTransitionDuration
	}
	t.cells = t.cells[:0]
	for _, workspace := range workspaces {
		target := workspacePillTargetOriented(workspace, vertical)
		t.cells = append(t.cells, workspaceCellState{
			id:      workspace.ID,
			start:   target,
			target:  target,
			current: target,
		})
	}
	t.style = style
	t.vertical = vertical
	t.ready = true
}

// sameIDs reports whether the drawn list still holds the same workspace IDs in
// the same order. IDs can be reused across outputs, so the ID is the stable
// animation key; a count or ID change snaps instead of sliding a cell to a
// different workspace's state.
func (t *WorkspaceTransition) sameIDs(workspaces []niri.Workspace) bool {
	for index, workspace := range workspaces {
		if t.cells[index].id != workspace.ID {
			return false
		}
	}
	return true
}

// sample returns the cell's shape at now from the segment currently running, so
// a retarget starts from exactly what is on screen.
func (t *WorkspaceTransition) sample(index int, now time.Time) WorkspaceCellAnim {
	cell := &t.cells[index]
	if !cell.running || t.duration <= 0 {
		return cell.target
	}
	progress := render.EaseOutCubic(float64(now.Sub(cell.started)) / float64(t.duration))
	return blendWorkspaceCell(cell.start, cell.target, progress)
}

// publish copies the current shapes into the reusable values slice.
func (t *WorkspaceTransition) publish() []WorkspaceCellAnim {
	t.values = t.values[:0]
	for index := range t.cells {
		t.values = append(t.values, t.cells[index].current)
	}
	return t.values
}

// workspacePillTarget is the settled shape for one workspace state: a bright
// focused capsule, a quieter solid capsule for an active workspace on an
// unfocused monitor, a danger dot for urgent and a muted dot at rest.
func workspacePillTarget(workspace niri.Workspace) WorkspaceCellAnim {
	return workspacePillTargetOriented(workspace, false)
}

// workspacePillTargetOriented is the settled shape for one workspace state on
// either axis. The vertical bar keeps the same solid-state language but lays
// each capsule down the column: a 6 x 14 focused capsule, a 6 x 10 active
// capsule, a 5 x 5 inactive dot and a 6 x 6 urgent dot. Width and height are
// logical pixels, so the shared transition morphs both axes smoothly.
func workspacePillTargetOriented(workspace niri.Workspace, vertical bool) WorkspaceCellAnim {
	if !vertical {
		return workspacePillTargetHorizontal(workspace)
	}
	switch {
	case workspace.IsFocused:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspacePillHeight),
			Height: float64(theme.WorkspacePillFocusedWidth),
			Color:  theme.WorkspaceActiveForeground,
		}
	case workspace.IsUrgent:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspaceUrgentDotSize),
			Height: float64(theme.WorkspaceUrgentDotSize),
			Color:  theme.WorkspaceUrgentForeground,
		}
	case workspace.IsActive:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspacePillHeight),
			Height: float64(theme.WorkspacePillUnfocusedWidth),
			Color:  theme.WorkspaceUnfocusedForeground,
		}
	default:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspaceDotSize),
			Height: float64(theme.WorkspaceDotSize),
			Color:  theme.WorkspaceInactiveForeground,
		}
	}
}

func workspacePillTargetHorizontal(workspace niri.Workspace) WorkspaceCellAnim {
	switch {
	case workspace.IsFocused:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspacePillFocusedWidth),
			Height: float64(theme.WorkspacePillHeight),
			Color:  theme.WorkspaceActiveForeground,
		}
	case workspace.IsUrgent:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspaceUrgentDotSize),
			Height: float64(theme.WorkspaceUrgentDotSize),
			Color:  theme.WorkspaceUrgentForeground,
		}
	case workspace.IsActive:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspacePillUnfocusedWidth),
			Height: float64(theme.WorkspacePillHeight),
			Color:  theme.WorkspaceUnfocusedForeground,
		}
	default:
		return WorkspaceCellAnim{
			Width:  float64(theme.WorkspaceDotSize),
			Height: float64(theme.WorkspaceDotSize),
			Color:  theme.WorkspaceInactiveForeground,
		}
	}
}

func blendWorkspaceCell(from, to WorkspaceCellAnim, progress float64) WorkspaceCellAnim {
	return WorkspaceCellAnim{
		Width:  from.Width + (to.Width-from.Width)*progress,
		Height: from.Height + (to.Height-from.Height)*progress,
		Color:  blendWorkspaceColor(from.Color, to.Color, progress),
	}
}

func blendWorkspaceColor(from, to color.RGBA, progress float64) color.RGBA {
	return color.RGBA{
		R: blendWorkspaceChannel(from.R, to.R, progress),
		G: blendWorkspaceChannel(from.G, to.G, progress),
		B: blendWorkspaceChannel(from.B, to.B, progress),
		A: blendWorkspaceChannel(from.A, to.A, progress),
	}
}

func blendWorkspaceChannel(from, to uint8, progress float64) uint8 {
	value := float64(from) + (float64(to)-float64(from))*progress
	if value < 0 {
		value = 0
	}
	if value > 255 {
		value = 255
	}
	return uint8(math.Round(value))
}

// DrawWorkspacesAt draws the numbered cell row starting at left. It is the
// backward-compatible entry point for callers that do not choose a style.
func DrawWorkspacesAt(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32, left int32) int32 {
	return DrawWorkspacesStyledAt(canvas, faces, workspaces, scale, left, WorkspaceNumbers, nil)
}

// DrawWorkspacesStyledAt draws the cell row in style starting at left, so the
// Phase 13 layout editor can place workspaces in the centre or the right
// section too. left is the row's own left edge; the usual one-pixel lead is
// added inside it.
//
// The numbered style fills active cells to the full bar height flush to the
// screen edge and snaps immediately on compositor events (zero frame-chasing),
// distinguishing four practical states:
//   - focused: raised cool-charcoal block with semibold bright label
//   - active on an unfocused monitor: quieter recessed block with secondary label
//   - urgent (when not focused): danger-tinted semibold label and 2 px bottom bar
//   - inactive: uncluttered muted label on the bar surface
//
// The pill style keeps every workspace in its exact 16 px cell and draws a
// vertically centred solid shape instead: a bright focused capsule, a quieter
// solid capsule for an active workspace on an unfocused monitor, a danger dot
// for urgent and a muted dot at rest. anim carries the interpolated cells from a
// WorkspaceTransition; nil or a length mismatch falls back to each workspace's
// settled shape. The numbered style ignores anim.
func DrawWorkspacesStyledAt(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale int32, left int32, style WorkspaceStyle, anim []WorkspaceCellAnim) int32 {
	if faces == nil {
		return left
	}
	if scale < 1 {
		scale = 1
	}
	if style == WorkspacePills {
		return drawWorkspacePills(canvas, workspaces, anim, scale, left)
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

// drawWorkspacePills paints one centred shape per cell inside the unchanged
// 16 px cell pitch, so the row consumes exactly the numbered row's width.
func drawWorkspacePills(canvas *render.Canvas, workspaces []niri.Workspace, anim []WorkspaceCellAnim, scale, left int32) int32 {
	cellWidth := theme.WorkspaceCellWidth * scale
	x := left + theme.WorkspaceLeftPadding*scale
	right := left
	centerY := canvas.H / 2
	interpolated := len(anim) == len(workspaces)
	for index, workspace := range workspaces {
		cell := workspacePillTarget(workspace)
		if interpolated {
			cell = anim[index]
		}
		drawWorkspacePill(canvas, x, cellWidth, centerY, cell, scale)
		x += cellWidth
		right = x
	}
	return right
}

func drawWorkspacePill(canvas *render.Canvas, cellX, cellWidth, centerY int32, cell WorkspaceCellAnim, scale int32) {
	width := int32(math.Round(cell.Width * float64(scale)))
	height := int32(math.Round(cell.Height * float64(scale)))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if width > cellWidth {
		width = cellWidth
	}
	if height > canvas.H {
		height = canvas.H
	}
	x := cellX + (cellWidth-width)/2
	y := centerY - height/2
	radius := height / 2
	if radius < 1 {
		radius = 1
	}
	canvas.FillRoundRect(x, y, width, height, radius, cell.Color)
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
