package modules

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

// Vertical cell geometry. The bar is a 36 px column with 3 px side insets, so
// every module gets 30 px of usable width. A single-line cell is 20 px tall and
// a two-line cell 32 px: two 14 px text lines plus a 2 px breath at the top and
// bottom. Text stays upright; nothing is rotated.
const (
	verticalCellSingle int32 = 20
	verticalCellDouble int32 = 32
	// recordingIconRune is the same record glyph DrawRecording prints.
	recordingIconRune rune = '\U000f0ec2'
)

func verticalScale(scale int32) int32 {
	if scale < 1 {
		return 1
	}
	return scale
}

func verticalLine(scale int32) int32 {
	return theme.VerticalLineHeight * verticalScale(scale)
}

// verticalBaseline centres one text line of lineHeight at lineTop.
func verticalBaseline(faces *render.FaceSet, lineTop, lineHeight int32) int32 {
	if faces == nil {
		return lineTop
	}
	if minY, maxY, ok := faces.InkExtent("0"); ok {
		return lineTop + (lineHeight-int32(maxY-minY))/2 - int32(minY)
	}
	ascent, descent, _ := faces.Metrics()
	return lineTop + (lineHeight+int32(ascent)-int32(descent))/2
}

// drawVerticalTextLine draws bold text horizontally centred in the column.
func drawVerticalTextLine(canvas *render.Canvas, faces *render.FaceSet, lineTop, lineHeight int32, text string, fg color.RGBA) {
	if faces == nil || text == "" {
		return
	}
	width := int32(faces.MeasureStringBold(text))
	x := (canvas.W - width) / 2
	canvas.DrawStringBold(faces, x, verticalBaseline(faces, lineTop, lineHeight), text, fg)
}

// drawVerticalIconLine centres one 13 px glyph horizontally in its line box
// and returns false when the icon face cannot draw it.
func drawVerticalIconLine(canvas *render.Canvas, faces *render.FaceSet, lineTop, lineHeight int32, icon rune, fg color.RGBA) bool {
	if faces == nil {
		return false
	}
	bounds, ok := faces.IconBounds(icon)
	if !ok {
		return false
	}
	x := canvas.W/2 - int32(bounds.Min.X+bounds.Max.X)/2
	y := lineTop + lineHeight/2 - int32(bounds.Min.Y+bounds.Max.Y)/2
	canvas.DrawStringIcon(faces, x, y, string(icon), fg)
	return true
}

// drawVerticalSingleIcon draws a one-line 20 px glyph cell, falling back to a
// short upright text label when the icon face has no glyph.
func drawVerticalSingleIcon(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, icon rune, fallback string, fg color.RGBA) int32 {
	scale = verticalScale(scale)
	height := verticalCellSingle * scale
	line := verticalLine(scale)
	lineTop := top + (height-line)/2
	if !drawVerticalIconLine(canvas, faces, lineTop, line, icon, fg) {
		drawVerticalTextLine(canvas, faces, lineTop, line, fallback, fg)
	}
	return height
}

// drawVerticalTwoLine draws the standard icon-over-value pair, or the short
// uppercase label over the value in text mode or when the glyph is missing.
func drawVerticalTwoLine(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, icon rune, label, value string, iconFg, valueFg color.RGBA) int32 {
	scale = verticalScale(scale)
	height := verticalCellDouble * scale
	line := verticalLine(scale)
	topLine := top + (height-2*line)/2
	if !drawVerticalIconLine(canvas, faces, topLine, line, icon, iconFg) {
		drawVerticalTextLine(canvas, faces, topLine, line, label, iconFg)
	}
	drawVerticalTextLine(canvas, faces, topLine+line, line, value, valueFg)
	return height
}

// VerticalWorkspacesHeight is the column height of the workspace cells: one
// 16 px square per workspace, matching the horizontal cell pitch.
func VerticalWorkspacesHeight(count int, scale int32) int32 {
	if count <= 0 {
		return 0
	}
	return int32(count) * theme.VerticalWorkspacePitch * verticalScale(scale)
}

// DrawVerticalWorkspaces draws the workspace cells down the column and returns
// their height. Number mode centres upright workspace numbers in full-width
// 36 x 16 cells. Pill mode turns the shared transition's capsules upright: a
// bright 6 x 14 focused capsule, a quiet 6 x 10 active capsule, a 5 x 5
// inactive dot and a 6 x 6 urgent dot. The shared WorkspaceTransition morphs
// both axes, so a focus move never pops.
func DrawVerticalWorkspaces(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale, top int32, style WorkspaceStyle, anim []WorkspaceCellAnim) int32 {
	if faces == nil || len(workspaces) == 0 || canvas == nil {
		return 0
	}
	scale = verticalScale(scale)
	cellHeight := theme.VerticalWorkspacePitch * scale
	if style == WorkspacePills {
		drawVerticalWorkspacePills(canvas, workspaces, anim, scale, top, cellHeight)
	} else {
		drawVerticalWorkspaceNumbers(canvas, faces, workspaces, scale, top, cellHeight)
	}
	return int32(len(workspaces)) * cellHeight
}

// VerticalWorkspaceCellAt maps a physical bar y coordinate to a workspace cell
// index in a vertical column drawn starting at columnTop. Every cell is
// VerticalWorkspacePitch scaled pixels tall with no leading padding, matching
// DrawVerticalWorkspaces. Returns -1 outside the column.
func VerticalWorkspaceCellAt(columnTop int32, count int, y int32, scale int32) int {
	if count <= 0 || scale <= 0 || y < columnTop {
		return -1
	}
	index := (y - columnTop) / (theme.VerticalWorkspacePitch * scale)
	if index >= int32(count) {
		return -1
	}
	return int(index)
}

func drawVerticalWorkspaceNumbers(canvas *render.Canvas, faces *render.FaceSet, workspaces []niri.Workspace, scale, top, cellHeight int32) {
	urgentBar := theme.WorkspaceUrgentBarHeight * scale
	if urgentBar > cellHeight {
		urgentBar = cellHeight
	}
	minY, maxY, ok := faces.InkExtent("0")
	for index, workspace := range workspaces {
		y := top + int32(index)*cellHeight
		if workspace.IsFocused {
			canvas.FillRect(0, y, canvas.W, cellHeight, theme.WorkspaceActiveBackground)
		} else if workspace.IsActive {
			canvas.FillRect(0, y, canvas.W, cellHeight, theme.WorkspaceUnfocusedBackground)
		}
		baseline := y + cellHeight/2
		if ok {
			baseline = y + (cellHeight-int32(maxY-minY))/2 - int32(minY)
		}
		label := workspace.Label()
		canvas.SetClip(0, y, canvas.W, cellHeight)
		switch {
		case workspace.IsFocused:
			drawWorkspaceLabel(canvas, faces, 0, baseline, canvas.W, label, true, theme.WorkspaceActiveForeground)
		case workspace.IsUrgent:
			drawWorkspaceLabel(canvas, faces, 0, baseline, canvas.W, label, true, theme.WorkspaceUrgentForeground)
			canvas.FillRect(0, y+cellHeight-urgentBar, canvas.W, urgentBar, theme.WorkspaceUrgentForeground)
		case workspace.IsActive:
			drawWorkspaceLabel(canvas, faces, 0, baseline, canvas.W, label, false, theme.WorkspaceUnfocusedForeground)
		default:
			drawWorkspaceLabel(canvas, faces, 0, baseline, canvas.W, label, false, theme.WorkspaceInactiveForeground)
		}
		canvas.ClearClip()
	}
}

func drawVerticalWorkspacePills(canvas *render.Canvas, workspaces []niri.Workspace, anim []WorkspaceCellAnim, scale, top, cellHeight int32) {
	interpolated := len(anim) == len(workspaces)
	centerX := canvas.W / 2
	for index, workspace := range workspaces {
		cell := workspacePillTargetOriented(workspace, true)
		if interpolated {
			cell = anim[index]
		}
		y := top + int32(index)*cellHeight
		width := int32(math.Round(cell.Width * float64(scale)))
		height := int32(math.Round(cell.Height * float64(scale)))
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
		if width > canvas.W {
			width = canvas.W
		}
		if height > cellHeight {
			height = cellHeight
		}
		radius := width / 2
		if radius < 1 {
			radius = 1
		}
		canvas.FillRoundRect(centerX-width/2, y+(cellHeight-height)/2, width, height, radius, cell.Color)
	}
}

// DrawVerticalMedia draws the headphones glyph alone while a player is
// present, or the upright "MED" fallback when the icon face has no glyph.
func DrawVerticalMedia(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, visible, paused bool) int32 {
	if faces == nil || !visible {
		return 0
	}
	fg := mediaForeground(paused)
	if !faces.HasIcon(mediaIcon) {
		scale = verticalScale(scale)
		height := verticalCellSingle * scale
		line := verticalLine(scale)
		drawVerticalTextLine(canvas, faces, top+(height-line)/2, line, "MED", fg)
		return height
	}
	return drawVerticalSingleIcon(canvas, faces, scale, top, mediaIcon, "MED", fg)
}

// DrawVerticalRecording draws the danger record glyph while recording and
// hides the whole cell when idle. Text mode and a missing glyph use "REC".
func DrawVerticalRecording(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, recording bool, mode Mode) int32 {
	if !recording {
		return 0
	}
	if mode == ModeText || faces == nil || !faces.HasIcon(recordingIconRune) {
		scale = verticalScale(scale)
		height := verticalCellSingle * scale
		line := verticalLine(scale)
		drawVerticalTextLine(canvas, faces, top+(height-line)/2, line, "REC", theme.RecordingForeground)
		return height
	}
	return drawVerticalSingleIcon(canvas, faces, scale, top, recordingIconRune, "REC", theme.RecordingForeground)
}

// DrawVerticalUpdates draws the distro glyph over the update age, or "UPD"
// over the age in text mode.
func DrawVerticalUpdates(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, status lastupdate.Status, mode Mode) int32 {
	age := "--"
	if !status.Missing {
		age = fmt.Sprintf("%dd", status.Days)
	}
	icon := rune(0)
	if mode == ModeIcon {
		icon = UpdateIcon(faces, status.Distro)
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "UPD", age,
		updateForeground(status), updateForeground(status))
}

// DrawVerticalCPU draws the CPU glyph over integer usage without a percent
// sign, or "CPU" over the value in text mode.
func DrawVerticalCPU(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, usage int, ok bool, mode Mode) int32 {
	value := "--"
	if ok {
		value = strconv.Itoa(usage)
	}
	fg := cpuForeground(usage, ok)
	icon := rune(0)
	if mode == ModeIcon {
		icon = cpuIcon
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "CPU", value, fg, fg)
}

// verticalMemoryValue is the compact column value: whole GiB with a G suffix,
// so 6.2 GiB reads "6G" and 12.8 GiB reads "13G".
func verticalMemoryValue(usedGiB float64, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%.0fG", usedGiB)
}

// DrawVerticalMemory draws the memory glyph over the compact GiB value, or
// "MEM" over the value in text mode.
func DrawVerticalMemory(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, usedGiB float64, ok bool, mode Mode) int32 {
	icon := rune(0)
	if mode == ModeIcon {
		icon = memoryIcon
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "MEM", verticalMemoryValue(usedGiB, ok),
		theme.ModuleForeground, theme.ModuleForeground)
}

// DrawVerticalDisk draws the disk glyph over integer usage without a percent
// sign, or "DSK" over the value in text mode.
func DrawVerticalDisk(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, percentage int, ok bool, mode Mode) int32 {
	value := "--"
	if ok {
		value = strconv.Itoa(percentage)
	}
	icon := rune(0)
	if mode == ModeIcon {
		icon = diskIcon
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "DSK", value,
		theme.ModuleForeground, theme.ModuleForeground)
}

// DrawVerticalAIUsage draws the tinted robot glyph over the shortest-window
// percentage without a percent sign, or "AI" over the value in text mode. The
// glyph keeps the long-window zone tint; the number stays the normal tone.
func DrawVerticalAIUsage(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, percent, longPercent int, ok bool, mode Mode) int32 {
	value := "--"
	if ok {
		value = strconv.Itoa(percent)
	}
	zone := aiUsageZoneForeground(longPercent)
	icon := rune(0)
	if mode == ModeIcon {
		icon = aiUsageIcon
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "AI", value, zone, theme.ModuleForeground)
}

// DrawVerticalGitHub draws the GitHub glyph over the unread count capped at
// "99+", or "GH" over the count in text mode. Zero keeps the dim tone.
func DrawVerticalGitHub(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, count int, ok, visible bool, mode Mode) int32 {
	if !visible {
		return 0
	}
	value := "--"
	fg := theme.ModuleForeground
	if ok {
		value = verticalGitHubValue(count)
		if count == 0 {
			fg = theme.GitHubZeroForeground
		}
	}
	icon := rune(0)
	if mode == ModeIcon {
		icon = githubIcon
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "GH", value, fg, fg)
}

func verticalGitHubValue(count int) string {
	if count > 99 {
		return "99+"
	}
	return strconv.Itoa(count)
}

// DrawVerticalBluetooth draws the existing state glyph alone in a 20 px cell,
// or "BT" over off/on/count in a 32 px cell. A missing adapter hides the cell.
func DrawVerticalBluetooth(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, present, powered bool, connectedCount int, mode Mode) int32 {
	if !present {
		return 0
	}
	icon, fg := bluetoothIconFor(powered, connectedCount > 0)
	if mode == ModeText {
		return drawVerticalTwoLine(canvas, faces, scale, top, 0, "BT", verticalBluetoothValue(powered, connectedCount), fg, fg)
	}
	return drawVerticalSingleIcon(canvas, faces, scale, top, icon, "BT", fg)
}

func verticalBluetoothValue(powered bool, connectedCount int) string {
	switch {
	case !powered:
		return "off"
	case connectedCount > 1:
		return strconv.Itoa(connectedCount)
	default:
		return "on"
	}
}

// DrawVerticalWiFi draws the signal-strength or disconnected glyph alone, uses
// "ETH" for Ethernet, or "WF" over the signal/off in text mode.
func DrawVerticalWiFi(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, strength uint8, hasStrength, disconnected, wireless bool, connectivity uint32, mode Mode) int32 {
	fg := wifiForeground(disconnected)
	if mode != ModeText && wireless {
		icon := wifiIconFor(strength, hasStrength, disconnected, connectivity)
		return drawVerticalSingleIcon(canvas, faces, scale, top, icon, "WF", fg)
	}
	if mode != ModeText && !wireless {
		return drawVerticalSingleIcon(canvas, faces, scale, top, 0, "ETH", fg)
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, 0, "WF",
		verticalWiFiValue(strength, hasStrength, disconnected, wireless), fg, fg)
}

func verticalWiFiValue(strength uint8, hasStrength, disconnected, wireless bool) string {
	switch {
	case !wireless:
		return "eth"
	case disconnected:
		return "off"
	case hasStrength:
		return strconv.Itoa(int(strength))
	default:
		return "--"
	}
}

// DrawVerticalVolume draws the volume or mute glyph over the level, including
// levels above 100 without a percent sign, or "VOL" over the level or "mut" in
// text mode.
func DrawVerticalVolume(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, percentage int, muted, ok bool, mode Mode) int32 {
	icon := rune(0)
	label := "VOL"
	value := "--"
	if ok {
		value = strconv.Itoa(percentage)
	}
	if mode == ModeText {
		if ok && muted {
			value = "mut"
		}
	} else if ok {
		icon = volumeIconFor(percentage, muted)
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, label, value,
		theme.VolumeForeground, theme.VolumeForeground)
}

// DrawVerticalBattery draws the battery or charging glyph over the integer
// percentage without a percent sign, or "BAT" over the value in text mode.
func DrawVerticalBattery(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, percentage int, state uint32, ok bool, mode Mode) int32 {
	fg := theme.BatteryForeground
	if state == upowerCharging {
		fg = theme.BatteryChargingForeground
	}
	if ok && percentage <= batteryAlertPercent {
		fg = theme.BatteryCriticalForeground
	}
	value := "--"
	icon := rune(0)
	if ok {
		value = strconv.Itoa(percentage)
		if mode == ModeIcon {
			icon = batteryIconFor(percentage, state)
		}
	}
	return drawVerticalTwoLine(canvas, faces, scale, top, icon, "BAT", value, fg, fg)
}

// VerticalClockHeight is the fixed 32 px clock cell plus one 14 px row per
// countdown part. The row count comes from the timer's stable reference, not
// the live text, so 10:00 -> 9:59 and 1:00:00 -> 59:59 keep the same height.
func VerticalClockHeight(scale int32, timerText, timerReference string) int32 {
	scale = verticalScale(scale)
	height := verticalCellDouble * scale
	rows := verticalTimerRows(timerText, timerReference)
	return height + int32(rows)*verticalLine(scale)
}

// DrawVerticalClock stacks bold HH over bold MM and, while a countdown runs,
// the timer rows immediately below in the same interaction region. A paused
// timer keeps the secondary tone and never changes the row count mid-count.
func DrawVerticalClock(canvas *render.Canvas, faces *render.FaceSet, scale, top int32, timerText, timerReference string, timerPaused bool) int32 {
	if faces == nil {
		return 0
	}
	scale = verticalScale(scale)
	line := verticalLine(scale)
	height := verticalCellDouble * scale
	topLine := top + (height-2*line)/2
	now := time.Now().Format("15:04")
	parts := strings.SplitN(now, ":", 2)
	drawVerticalTextLine(canvas, faces, topLine, line, parts[0], theme.ClockForeground)
	if len(parts) > 1 {
		drawVerticalTextLine(canvas, faces, topLine+line, line, parts[1], theme.ClockForeground)
	}
	if timerText == "" {
		return height
	}
	fg := theme.ClockForeground
	if timerPaused {
		fg = theme.MenuSecondaryForeground
	}
	rows := verticalTimerRows(timerText, timerReference)
	timerParts := verticalTimerParts(timerText, rows)
	y := top + height
	for _, part := range timerParts {
		drawVerticalTextLine(canvas, faces, y, line, part, fg)
		y += line
	}
	return height + int32(rows)*line
}

// verticalTimerRows is the stable stack size: the reference's colon count when
// it is present, otherwise the live text's. A zero count means no countdown.
func verticalTimerRows(timerText, timerReference string) int {
	if timerText == "" {
		return 0
	}
	reference := timerReference
	if reference == "" {
		reference = timerText
	}
	rows := strings.Count(reference, ":") + 1
	if rows < 2 {
		rows = 2
	}
	if rows > 3 {
		rows = 3
	}
	return rows
}

// verticalTimerParts splits MM:SS or HH:MM:SS into upright rows and pads a
// short text to the stable reference row count with empty rows above, so the
// clock never moves when hours roll over.
func verticalTimerParts(timerText string, rows int) []string {
	parts := strings.Split(timerText, ":")
	if len(parts) > rows {
		parts = parts[len(parts)-rows:]
	}
	for len(parts) < rows {
		parts = append([]string{""}, parts...)
	}
	return parts
}

// TrayHeight is the vertical tray's cell height. Normal mode stacks one 12 px
// icon per 16 px pitch inside the 4 px padding; drawer mode keeps the chevron
// at the bottom and grows upward when expanded.
func TrayHeight(faces *render.FaceSet, entries []tray.Entry, scale int32, drawer, expanded bool) int32 {
	scale = verticalScale(scale)
	icon := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	if drawer {
		height := padding*2 + icon
		if expanded && len(entries) > 0 {
			height = padding*2 + int32(len(entries))*icon + int32(len(entries)-1)*gap +
				gap + trayChevronInkHeight(faces, scale)
		}
		return height
	}
	if len(entries) == 0 {
		return 0
	}
	return padding*2 + int32(len(entries))*icon + int32(len(entries)-1)*gap
}

// DrawTrayVertical paints the tray column from top down and returns the group
// top plus one click box per icon. Each hit stores its vertical [start, end)
// bounds in Hit.Left/Hit.Right; the bar's axis-aware hit test reads the primary
// axis from those fields.
func DrawTrayVertical(canvas *render.Canvas, faces *render.FaceSet, entries []tray.Entry, scale, top, height int32, drawer, expanded bool) (int32, []tray.Hit) {
	if canvas == nil || height <= 0 {
		return top, nil
	}
	scale = verticalScale(scale)
	icon := theme.TrayIconSize * scale
	gap := theme.TrayIconGap * scale
	padding := theme.TrayPadding * scale
	iconX := (canvas.W - icon) / 2

	var hits []tray.Hit
	if drawer {
		inkBottom := top + height - padding
		if expanded && len(entries) > 0 {
			iconsHeight := int32(len(entries))*icon + int32(len(entries)-1)*gap
			y := top + height - padding - trayChevronInkHeight(faces, scale) - gap - iconsHeight
			hits = make([]tray.Hit, 0, len(entries))
			for _, entry := range entries {
				drawTrayEntryVertical(canvas, entry, iconX, y, icon, scale)
				hits = append(hits, tray.Hit{Left: y, Right: y + icon, Target: entry.Target})
				y += icon + gap
			}
		}
		drawTrayChevronVertical(canvas, faces, scale, inkBottom)
		return top, hits
	}

	y := top + padding
	hits = make([]tray.Hit, 0, len(entries))
	for _, entry := range entries {
		drawTrayEntryVertical(canvas, entry, iconX, y, icon, scale)
		hits = append(hits, tray.Hit{Left: y, Right: y + icon, Target: entry.Target})
		y += icon + gap
	}
	return top, hits
}

func drawTrayEntryVertical(canvas *render.Canvas, entry tray.Entry, x, y, iconSize, scale int32) {
	if entry.Icon != nil {
		canvas.DrawImage(entry.Icon, x, y)
		return
	}
	if entry.Placeholder {
		placeholder := 8 * scale
		if placeholder < 1 {
			placeholder = 1
		}
		canvas.FillRect(x+(iconSize-placeholder)/2, y+(iconSize-placeholder)/2,
			placeholder, placeholder, theme.TrayPlaceholderForeground)
	}
}

// trayChevronInkHeight reports the chevron's drawn ink height for the vertical
// drawer layout: the 18 px face, then the 13 px fallback, then the icon slot.
func trayChevronInkHeight(faces *render.FaceSet, scale int32) int32 {
	if faces != nil {
		if faces.HasChevronIcon(trayChevronIcon) {
			if bounds, ok := faces.ChevronBounds(trayChevronIcon); ok {
				return int32(bounds.Dy())
			}
		}
		if faces.HasIcon(trayChevronFallbackIcon) {
			if bounds, ok := faces.IconBounds(trayChevronFallbackIcon); ok {
				return int32(bounds.Dy())
			}
		}
	}
	return theme.TrayIconSize * verticalScale(scale)
}

// drawTrayChevronVertical centres the drawer chevron on the column and aligns
// its ink bottom to inkBottom, the mirror of the horizontal drawer's ink-right
// alignment. The glyph stays upright.
func drawTrayChevronVertical(canvas *render.Canvas, faces *render.FaceSet, scale, inkBottom int32) {
	if faces == nil {
		return
	}
	if faces.HasChevronIcon(trayChevronIcon) {
		if bounds, ok := faces.ChevronBounds(trayChevronIcon); ok {
			x := canvas.W/2 - int32(bounds.Min.X+bounds.Max.X)/2
			y := inkBottom - int32(bounds.Max.Y)
			canvas.DrawStringChevron(faces, x, y, string(trayChevronIcon), theme.ModuleForeground)
			return
		}
	}
	if faces.HasIcon(trayChevronFallbackIcon) {
		if bounds, ok := faces.IconBounds(trayChevronFallbackIcon); ok {
			x := canvas.W/2 - int32(bounds.Min.X+bounds.Max.X)/2
			y := inkBottom - int32(bounds.Max.Y)
			canvas.DrawStringIcon(faces, x, y, string(trayChevronFallbackIcon), theme.ModuleForeground)
			return
		}
	}
	iconSize := theme.TrayIconSize * verticalScale(scale)
	label := trayFallbackLabel(faces, iconSize)
	if label == "" {
		return
	}
	canvas.SetClip(0, inkBottom-iconSize, canvas.W, iconSize)
	drawVerticalTextLine(canvas, faces, inkBottom-iconSize, iconSize, label, theme.ModuleForeground)
	canvas.ClearClip()
}
