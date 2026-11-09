package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

// DrawTray draws the tray icons from the screen's right edge inward and returns
// the container's left edge plus one click box per icon. The rightmost icon
// ends 4 px from the screen edge; the clock uses the returned left edge as its
// own right limit so the two never overlap.
func DrawTray(canvas *render.Canvas, entries []tray.Entry, scale int32) (int32, []tray.Hit) {
	if canvas == nil || len(entries) == 0 {
		return canvas.W, nil
	}
	iconSize := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	total := padding*2 + int32(len(entries))*iconSize + int32(len(entries)-1)*gap
	left := canvas.W - total
	if left < 0 {
		left = 0
	}
	x := left + padding
	y := (canvas.H - iconSize) / 2

	hits := make([]tray.Hit, 0, len(entries))
	for _, entry := range entries {
		if entry.Icon != nil {
			canvas.DrawImage(entry.Icon, x, y)
		} else if entry.Placeholder {
			placeholder := 8 * scale
			if placeholder < 1 {
				placeholder = 1
			}
			canvas.FillRect(x+(iconSize-placeholder)/2, (canvas.H-placeholder)/2,
				placeholder, placeholder, theme.TrayPlaceholderForeground)
		}
		hits = append(hits, tray.Hit{Left: x, Right: x + iconSize, Target: entry.Target})
		x += iconSize + gap
	}
	return left, hits
}
