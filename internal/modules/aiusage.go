package modules

import (
	"fmt"
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// aiUsageIcon is the md-robot_excited glyph, verified in CaskaydiaCove 3.5.0.
// The bar shows only the glyph and the automatic account's shortest-window
// percentage; the card carries the detail.
const aiUsageIcon rune = '\U000F16A3'

// DrawAIUsage draws the AI usage module to the left of the disk module and
// returns its left and right edges. percent is the value the bar shows (the
// shortest positive window); longPercent is the same account's long-horizon
// metric, which tints the glyph so the bar can carry the monthly state without
// recolouring the number it displays. longPercent < 0 means there is no such
// metric and the glyph stays normal. Text mode and a missing report draw the
// text label with no icon.
func DrawAIUsage(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, percent, longPercent int, ok bool, mode Mode) (int32, int32) {
	if !ok {
		return drawModule(canvas, faces, scale, nextLeft, mode, aiUsageIcon, "--", "ai --", theme.ModuleForeground)
	}
	value := fmt.Sprintf("%d%%", percent)
	zone := aiUsageZoneForeground(longPercent)
	if mode == ModeText || !hasModuleIcon(faces, aiUsageIcon) {
		return drawAIUsageText(canvas, faces, scale, nextLeft, value, zone)
	}
	if mode == ModeIcon {
		value = ""
	}
	return drawRightAlignedIconModuleColours(canvas, faces, scale, nextLeft, aiUsageIcon, value, zone, theme.ModuleForeground)
}

// aiUsageZoneForeground maps the long-horizon percent to the module's zones.
// The warning tone is the shared muted amber WarningForeground
// (AIUsageWarningForeground); critical uses the shared readable
// DangerForeground (AIUsageCriticalForeground). CPU, battery and recording
// share that same readable red.
func aiUsageZoneForeground(percent int) color.RGBA {
	switch {
	case percent >= theme.AIUsageCriticalUsage:
		return theme.AIUsageCriticalForeground
	case percent >= theme.AIUsageWarningUsage:
		return theme.AIUsageWarningForeground
	default:
		return theme.ModuleForeground
	}
}

// drawAIUsageText keeps the exact `ai N%` line while tinting only the label
// token. In icon mode that token stands in for the glyph, so the number never
// takes a zone colour that could be read as its own state.
func drawAIUsageText(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, value string, labelForeground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	const label = "ai "
	labelWidth := int32(faces.MeasureStringBold(label))
	valueWidth := int32(faces.MeasureStringBold(value))
	right := nextLeft - theme.ModuleTextGap*scale
	x := right - labelWidth - valueWidth
	if x < 0 {
		x = 0
	}
	baseline := textBaseline(canvas, faces, "0", scale)
	canvas.DrawStringBold(faces, x, baseline, label, labelForeground)
	canvas.DrawStringBold(faces, x+labelWidth, baseline, value, theme.ModuleForeground)
	return x, x + labelWidth + valueWidth
}
