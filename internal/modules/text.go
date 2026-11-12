package modules

import (
	"image/color"
	"log"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Module glyphs come from the CaskaydiaCove Nerd Font fallback at the bar's
// 12 px size, the same face the Nix logo uses. CPU, memory and disk keep their
// value; Wi-Fi, volume and battery are icon-only.
const (
	cpuIcon             rune = '\U000F061A'
	memoryIcon          rune = '\U000F035B'
	diskIcon            rune = '\U0000F1C0'
	wifiIcon            rune = '\U0000F1EB'
	volumeIcon          rune = '\U000F057E'
	volumeMutedIcon     rune = '\U000F075F'
	batteryIcon         rune = '\U0000F244'
	batteryChargingIcon rune = '\U0000F0E7'

	// iconFieldWidth is the icon's column: the 12 px glyph cell, followed by a
	// 4 px gap and the value.
	iconFieldWidth int32 = 12
	iconValueGap   int32 = 4
)

// missingIconOnce keeps a missing glyph to one log line per codepoint.
var missingIconOnce sync.Map

// hasModuleIcon reports whether faces can draw icon. A missing glyph logs once
// and sends the module back to its text label.
func hasModuleIcon(faces *render.FaceSet, icon rune) bool {
	if faces == nil {
		return false
	}
	if faces.HasRune(icon) {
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

// drawRightAlignedIconModule draws a module's glyph in a 12 px icon field and,
// when value is not empty, its 4 px gap and the value. Icon and value share the
// text baseline so the glyph lines up with the clock and the neighbouring
// digits.
func drawRightAlignedIconModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, icon rune, value string, foreground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	fieldWidth := iconFieldWidth * scale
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
	canvas.DrawStringBold(faces, x, baseline, string(icon), foreground)
	if value != "" {
		canvas.DrawStringBold(faces, x+fieldWidth+iconValueGap*scale, baseline, value, foreground)
	}
	return x, x + width
}
