package bar

import (
	"image/color"
	"math/bits"
	"time"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// TimerLine is one immutable countdown snapshot for the bar's thin progress
// line. Main publishes a fresh value only when the timer state or tick changes;
// the draw path only reads the atomic pointer.
type TimerLine struct {
	Remaining time.Duration
	Total     time.Duration
	Paused    bool
	Break     bool
}

// Width returns the physical pixel width of the progress line for a bar of
// physicalWidth pixels. It rounds the remaining fraction up so any positive
// remaining time keeps a visible pixel, clamps to the bar, and hides zero or
// invalid totals.
func (l TimerLine) Width(physicalWidth int32) int32 {
	if physicalWidth <= 0 || l.Total <= 0 || l.Remaining <= 0 {
		return 0
	}
	if l.Remaining >= l.Total {
		return physicalWidth
	}
	hi, lo := bits.Mul64(uint64(l.Remaining), uint64(physicalWidth))
	width, remainder := bits.Div64(hi, lo, uint64(l.Total))
	if remainder != 0 {
		width++
	}
	if width > uint64(physicalWidth) {
		return physicalWidth
	}
	return int32(width)
}

// Color is the theme token for the current line state: muted blue running,
// secondary gray paused, and active green during a Pomodoro break.
func (l TimerLine) Color() color.RGBA {
	switch {
	case l.Paused:
		return theme.TimerLinePausedForeground
	case l.Break:
		return theme.TimerLineBreakForeground
	default:
		return theme.TimerLineRunningForeground
	}
}

// drawTimerLine paints the progress line last on the actual bar canvas, after
// all sections, so it overlays the desktop-facing (inner) edge without
// affecting layout or hit boxes. A bottom bar puts it at y=0; a top bar puts
// it at the bottom of the bar, where it restores a numbered urgent workspace
// underline directly above the line whenever the line covers that cell.
func (b *Bar) drawTimerLine(canvas *render.Canvas, line TimerLine, scale int32, style modules.WorkspaceStyle) {
	width := line.Width(canvas.W)
	if width <= 0 {
		return
	}
	if scale < 1 {
		scale = 1
	}
	height := theme.TimerLineHeight * scale
	if height > canvas.H {
		height = canvas.H
	}
	if height <= 0 {
		return
	}
	atTop := b.barAtTop.Load()
	y := int32(0)
	if atTop {
		y = canvas.H - height
	}
	canvas.FillRect(0, y, width, height, line.Color())
	if atTop {
		b.drawUrgentAboveTimer(canvas, width, y, style)
	}
}

func (b *Bar) drawUrgentAboveTimer(canvas *render.Canvas, timerWidth, timerY int32, style modules.WorkspaceStyle) {
	if style != modules.WorkspaceNumbers {
		return
	}
	row := b.workspaceRow.Load()
	if row == nil || row.scale <= 0 || len(row.workspaces) == 0 {
		return
	}
	cellWidth := theme.WorkspaceCellWidth * row.scale
	urgentHeight := theme.WorkspaceUrgentBarHeight * row.scale
	if cellWidth <= 0 || urgentHeight <= 0 {
		return
	}
	if urgentHeight > timerY {
		urgentHeight = timerY
	}
	if urgentHeight <= 0 {
		return
	}
	urgentY := timerY - urgentHeight
	x := row.left + theme.WorkspaceLeftPadding*row.scale
	for _, workspace := range row.workspaces {
		if workspace.IsUrgent && !workspace.IsFocused && x < timerWidth && x+cellWidth > 0 {
			canvas.FillRect(x, urgentY, cellWidth, urgentHeight, theme.WorkspaceUrgentForeground)
		}
		x += cellWidth
	}
}
