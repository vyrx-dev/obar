package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// batteryAlertPercent is the owner's red threshold.
const batteryAlertPercent = 10

// The battery is drawn from the canvas because the MDI family reads badly at
// this size. The body is 8x12 logical pixels with a 3x2 cap, a 1 px outline and
// a bottom-up fill; the charging bolt is a 4x7 vector inside the body. It sits
// in the same 14 px optical box as the glyph modules.
const (
	batteryBodyWidth  int32 = 8
	batteryBodyHeight int32 = 12
	batteryCapWidth   int32 = 3
	batteryCapHeight  int32 = 2
)

// DrawBattery draws the compact vertical battery to the left of the clock and
// returns the text's left and right edges. The fill is proportional to UPower's
// percentage, charging adds the bolt, and the danger colour takes over at or
// below 10 %. No number is drawn.
func DrawBattery(canvas *render.Canvas, faces *render.FaceSet, scale, clockX int32, percentage int, ok, charging bool) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	foreground := theme.BatteryForeground
	if charging {
		foreground = theme.BatteryChargingForeground
	}
	if ok && percentage <= batteryAlertPercent {
		foreground = theme.BatteryCriticalForeground
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, clockX, "bat --", foreground)
	}

	box := theme.ModuleIconBox * scale
	return drawRightAlignedIconValue(canvas, faces, scale, clockX, box, func(x, _ int32) {
		bodyWidth := batteryBodyWidth * scale
		bodyX := x + (box-bodyWidth)/2
		bodyY := (canvas.H-(batteryBodyHeight+batteryCapHeight)*scale)/2 + batteryCapHeight*scale
		capX := bodyX + (batteryBodyWidth-batteryCapWidth)*scale/2
		canvas.FillRect(capX, bodyY-batteryCapHeight*scale, batteryCapWidth*scale, batteryCapHeight*scale, foreground)
		drawVerticalBattery(canvas, bodyX, bodyY, scale, percentage, foreground)
		if charging {
			drawChargingBolt(canvas, bodyX, bodyY, scale)
		}
	}, "", foreground)
}

// drawVerticalBattery paints the outline and the proportional fill. The
// interior stays the bar background; only the outline, cap and fill are drawn.
func drawVerticalBattery(canvas *render.Canvas, x, y, scale int32, percentage int, foreground color.RGBA) {
	width := batteryBodyWidth * scale
	height := batteryBodyHeight * scale
	border := scale
	canvas.FillRect(x, y, width, border, foreground)
	canvas.FillRect(x, y+height-border, width, border, foreground)
	canvas.FillRect(x, y+border, border, height-2*border, foreground)
	canvas.FillRect(x+width-border, y+border, border, height-2*border, foreground)
	if percentage < 0 {
		percentage = 0
	}
	interiorHeight := height - 2*border
	fillHeight := (int32(percentage)*interiorHeight + 50) / 100
	if fillHeight < border {
		fillHeight = border
	}
	if fillHeight > interiorHeight {
		fillHeight = interiorHeight
	}
	canvas.FillRect(x+border, y+height-border-fillHeight, width-2*border, fillHeight, foreground)
}

// drawChargingBolt paints a 4x7 vector bolt inside the battery body. It uses the
// normal module colour so it stays visible over the charging fill at any level.
func drawChargingBolt(canvas *render.Canvas, bodyX, bodyY, scale int32) {
	boltX := bodyX + 2*scale
	boltY := bodyY + 2*scale
	rows := []struct {
		offset int32
		width  int32
	}{
		{2, 2},
		{1, 2},
		{1, 2},
		{0, 4},
		{1, 2},
		{1, 2},
		{0, 2},
	}
	for i, row := range rows {
		canvas.FillRect(boltX+row.offset*scale, boltY+int32(i)*scale, row.width*scale, scale, theme.ModuleForeground)
	}
}
