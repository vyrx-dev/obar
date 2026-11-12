package modules

import (
	"image/color"
	"log"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Module glyphs come from the CaskaydiaCove Nerd Font icon face at 13 px in a
// 14 px box, so all six modules share one optical size. CPU, memory and disk
// keep their 12 px value; Wi-Fi, volume and battery change the glyph with their
// state and show no number.
const (
	cpuIcon          rune = '\U000F061A'
	memoryIcon       rune = '\U000F035B'
	diskIcon         rune = '\U0000F1C0'
	wifiStrength0    rune = '\U000F092F'
	wifiStrength1    rune = '\U000F091F'
	wifiStrength2    rune = '\U000F0922'
	wifiStrength3    rune = '\U000F0925'
	wifiStrength4    rune = '\U000F0928'
	wifiRestricted   rune = '\U000F0929'
	wifiOffIcon      rune = '\U000F092E'
	volumeLowIcon    rune = '\U0000F026'
	volumeMediumIcon rune = '\U0000F027'
	volumeHighIcon   rune = '\U0000F028'
	volumeMuteIcon   rune = '\U000F075F'

	// iconFieldWidth is the 14 px icon box, followed by a 4 px gap and the
	// value. Modules with no value stop after the box.
	iconFieldWidth int32 = theme.ModuleIconBox
	iconValueGap   int32 = 4
)

// missingIconOnce keeps a missing glyph to one log line per codepoint.
var missingIconOnce sync.Map

// hasModuleIcon reports whether the icon face can draw icon. A missing glyph
// logs once and sends the module back to its text placeholder.
func hasModuleIcon(faces *render.FaceSet, icon rune) bool {
	if faces == nil {
		return false
	}
	if faces.HasIcon(icon) {
		return true
	}
	once, _ := missingIconOnce.LoadOrStore(icon, &sync.Once{})
	once.(*sync.Once).Do(func() {
		log.Printf("obar: glyph %U is missing from the icon font; using the text label", icon)
	})
	return false
}

func textBaseline(canvas *render.Canvas, faces *render.FaceSet, sample string, scale int32) int32 {
	minY, maxY, ok := faces.InkExtent(sample)
	if ok {
		// The reference bar sits one logical pixel lower than ink centring.
		return (canvas.H-int32(maxY-minY))/2 - int32(minY) + scale
	}
	ascent, descent, _ := faces.Metrics()
	return (canvas.H+int32(ascent)-int32(descent))/2 + scale
}

// drawRightAlignedModule draws a right-side module label so its right edge sits
// one module gap left of nextLeft, and returns the text's left and right edges.
// The bar adds the module padding for hit testing.
func drawRightAlignedModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, label string, foreground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	width := int32(faces.MeasureStringBold(label))
	right := nextLeft - theme.ModuleTextGap*scale
	x := right - width
	if x < 0 {
		x = 0
	}
	canvas.DrawStringBold(faces, x, textBaseline(canvas, faces, "0", scale), label, foreground)
	return x, x + width
}

// drawRightAlignedIconModule draws a module's glyph in the 14 px icon box and,
// when value is not empty, its 4 px gap and the 12 px value. Icon and value
// share the text baseline; the icon ink is centred in its box so every state
// glyph has the same optical column.
func drawRightAlignedIconModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, icon rune, value string, foreground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	box := iconFieldWidth * scale
	return drawRightAlignedIconValue(canvas, faces, scale, nextLeft, box, func(x, baseline int32) {
		penX := x
		if bounds, ok := faces.IconBounds(icon); ok {
			penX = x + (box-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
		}
		canvas.DrawStringIcon(faces, penX, baseline, string(icon), foreground)
	}, value, foreground)
}

// drawRightAlignedIconValue right-aligns a custom icon box and its optional
// value, with the 4 px value gap and the module gap.
func drawRightAlignedIconValue(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft, fieldWidth int32, drawIcon func(x, baseline int32), value string, foreground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	width := fieldWidth
	if value != "" {
		width += iconValueGap*scale + int32(faces.MeasureStringBold(value))
	}
	right := nextLeft - theme.ModuleTextGap*scale
	x := right - width
	if x < 0 {
		x = 0
	}
	baseline := textBaseline(canvas, faces, "0", scale)
	drawIcon(x, baseline)
	if value != "" {
		canvas.DrawStringBold(faces, x+fieldWidth+iconValueGap*scale, baseline, value, foreground)
	}
	return x, x + width
}
