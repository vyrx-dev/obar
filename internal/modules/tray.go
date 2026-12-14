package modules

import (
	"math"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

// The drawer chevron is MDI chevron-left U+F0141 on the dedicated 18 px face
// in both states. If that face lacks it, fall back to U+F104 on the 13 px icon
// face, then text.
const (
	trayChevronIcon         rune = '\U000F0141'
	trayChevronFallbackIcon rune = '\uf104'
)

// DrawTray draws the normal-mode icon row right-aligned to rightLimit and
// returns the group's left edge plus one click box per icon. The caller places
// the group immediately before nix, aligned to nix's left edge.
func DrawTray(canvas *render.Canvas, entries []tray.Entry, scale, rightLimit int32) (int32, []tray.Hit) {
	if canvas == nil || len(entries) == 0 {
		return canvas.W, nil
	}
	iconSize := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	total := padding*2 + int32(len(entries))*iconSize + int32(len(entries)-1)*gap
	left := rightLimit - total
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

// TrayWidth is the group's drawn width in the same modes DrawTray and
// DrawTrayDrawer use, so a section can measure the tray before placing it.
func TrayWidth(faces *render.FaceSet, entries []tray.Entry, scale int32, drawer, expanded bool) int32 {
	iconSize := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	if drawer {
		width := padding*2 + iconSize
		if expanded && len(entries) > 0 {
			iconsWidth := int32(len(entries))*iconSize + int32(len(entries)-1)*gap
			width = padding*2 + trayChevronInkWidth(faces, scale) + gap + iconsWidth
		}
		return width
	}
	if len(entries) == 0 {
		return 0
	}
	return padding*2 + int32(len(entries))*iconSize + int32(len(entries)-1)*gap
}

// DrawTrayDrawer moves the chevron left to reveal a stationary row of icons.
// Clip at the moving gap and publish icon hits only once the drawer is open.
func DrawTrayDrawer(canvas *render.Canvas, faces *render.FaceSet, entries []tray.Entry, scale, rightLimit, width int32) (int32, []tray.Hit) {
	if canvas == nil {
		return 0, nil
	}
	if rightLimit < 0 || rightLimit > canvas.W {
		rightLimit = canvas.W
	}
	iconSize := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	left := rightLimit - width
	collapsedWidth := TrayWidth(faces, entries, scale, true, false)
	clipRight := rightLimit - padding
	if len(entries) == 0 || width <= collapsedWidth {
		drawTrayChevron(canvas, faces, scale, clipRight)
		return left, nil
	}
	fullWidth := TrayWidth(faces, entries, scale, true, true)
	iconsLeft := clipRight - int32(len(entries))*(iconSize+gap) + gap
	chevronInkRight := iconsLeft - gap
	if width < fullWidth {
		progress := float64(width-collapsedWidth) / float64(fullWidth-collapsedWidth)
		chevronInkRight = int32(math.Round(float64(clipRight) + float64(chevronInkRight-clipRight)*progress))
	}

	var hits []tray.Hit
	clipLeft := max(left+padding, chevronInkRight+gap)
	if clipRight > clipLeft {
		y := (canvas.H - iconSize) / 2
		clipped := *canvas
		clipped.SetClip(clipLeft, 0, clipRight-clipLeft, canvas.H)
		if width >= fullWidth {
			hits = make([]tray.Hit, 0, len(entries))
		}
		x := iconsLeft
		for _, entry := range entries {
			if x+iconSize > clipLeft {
				drawTrayEntry(&clipped, entry, x, y, iconSize, scale)
			}
			if hits != nil {
				hits = append(hits, tray.Hit{Left: x, Right: x + iconSize, Target: entry.Target})
			}
			x += iconSize + gap
		}
	}
	drawTrayChevron(canvas, faces, scale, chevronInkRight)
	return left, hits
}

func drawTrayEntry(canvas *render.Canvas, entry tray.Entry, x, y, iconSize, scale int32) {
	if entry.Icon != nil {
		canvas.DrawImage(entry.Icon, x, y)
		return
	}
	if entry.Placeholder {
		placeholder := 8 * scale
		if placeholder < 1 {
			placeholder = 1
		}
		canvas.FillRect(x+(iconSize-placeholder)/2, (canvas.H-placeholder)/2,
			placeholder, placeholder, theme.TrayPlaceholderForeground)
	}
}

// trayChevronInkWidth reports the drawn chevron ink width for layout: the 18 px
// face, then the 13 px fallback, then the fitted text label.
func trayChevronInkWidth(faces *render.FaceSet, scale int32) int32 {
	iconSize := theme.TrayIconSize * scale
	if faces == nil {
		return iconSize
	}
	if faces.HasChevronIcon(trayChevronIcon) {
		if bounds, ok := faces.ChevronBounds(trayChevronIcon); ok {
			return int32(bounds.Dx())
		}
	}
	if hasModuleIcon(faces, trayChevronFallbackIcon) {
		if bounds, ok := faces.IconBounds(trayChevronFallbackIcon); ok {
			return int32(bounds.Dx())
		}
	}
	return int32(faces.MeasureStringBold(trayFallbackLabel(faces, iconSize)))
}

func drawTrayChevron(canvas *render.Canvas, faces *render.FaceSet, scale, inkRight int32) {
	if faces == nil {
		return
	}
	if faces.HasChevronIcon(trayChevronIcon) {
		if bounds, ok := faces.ChevronBounds(trayChevronIcon); ok {
			x := inkRight - int32(bounds.Max.X)
			baseline := canvas.H/2 - int32(bounds.Min.Y+bounds.Max.Y)/2
			canvas.DrawStringChevron(faces, x, baseline, string(trayChevronIcon), theme.ModuleForeground)
			return
		}
	}
	// The 13 px icon face keeps the old MDI chevron as the first fallback; its
	// ink is right-aligned too, so the module gap stays standard.
	if hasModuleIcon(faces, trayChevronFallbackIcon) {
		if bounds, ok := faces.IconBounds(trayChevronFallbackIcon); ok {
			x := inkRight - int32(bounds.Max.X)
			baseline := canvas.H/2 - int32(bounds.Min.Y+bounds.Max.Y)/2
			canvas.DrawStringIcon(faces, x, baseline, string(trayChevronFallbackIcon), theme.ModuleForeground)
			return
		}
	}
	// Text fallback: fit it to the 12 px icon area and clip, so it never enters
	// the right padding or the nix gap.
	iconSize := theme.TrayIconSize * scale
	label := trayFallbackLabel(faces, iconSize)
	width := int32(faces.MeasureStringBold(label))
	if width <= 0 {
		return
	}
	canvas.SetClip(inkRight-iconSize, 0, iconSize, canvas.H)
	canvas.DrawStringBold(faces, inkRight-width, textBaseline(canvas, faces, "0", scale),
		label, theme.ModuleForeground)
	canvas.ClearClip()
}

// trayFallbackLabel truncates the text fallback with an ellipsis so it cannot
// overrun the 12 px icon area into the right padding and the nix gap.
func trayFallbackLabel(faces *render.FaceSet, width int32) string {
	const label = "tray"
	const ellipsis = "…"
	ellipsisWidth := int32(faces.MeasureStringBold(ellipsis))
	if ellipsisWidth > width {
		return ""
	}
	kept := ""
	for _, r := range label {
		next := kept + string(r)
		if int32(faces.MeasureStringBold(next))+ellipsisWidth > width {
			break
		}
		kept = next
	}
	if kept == "" {
		return ellipsis
	}
	return kept + ellipsis
}
