package modules

import (
	"image/color"
	"log"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Mode selects how a module draws: only its icon, icon plus a value/name, or
// only its text label. The text label is also the fallback when an icon is
// missing.
type Mode uint8

const (
	ModeIcon Mode = iota
	ModeIconText
	ModeText
)

// Module glyphs come from the CaskaydiaCove Nerd Font icon face at 13 px, so
// all six modules share one optical size. CPU, memory and disk keep their 12 px
// value; Wi-Fi, volume and battery change the glyph with their state and show
// no number.
const (
	cpuIcon          rune = '\U000F061A'
	memoryIcon       rune = '\U000F035B'
	diskIcon         rune = '\U000F01BC'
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

	// iconValueGap is measured from the icon's ink edge, not from a fixed box,
	// so every glyph keeps the same visible gap to its value.
	iconValueGap int32 = 4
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

// HasGlyph reports whether faces can draw the glyph for id without logging.
// Callers use it to decide whether a system module is effectively icon-only
// before the draw path runs.
func HasGlyph(faces *render.FaceSet, id string) bool {
	if faces == nil {
		return false
	}
	var glyph rune
	switch id {
	case "cpu":
		glyph = cpuIcon
	case "memory":
		glyph = memoryIcon
	case "disk":
		glyph = diskIcon
	default:
		return false
	}
	return faces.HasIcon(glyph)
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

// drawModule dispatches one module's three display states: text-only draws the
// label, icon-only draws the glyph with no value, and icon+text draws the glyph
// with the value. A zero or missing glyph falls back to the text label.
func drawModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, mode Mode, icon rune, value, text string, fg color.RGBA) (int32, int32) {
	if mode == ModeText || icon == 0 || !hasModuleIcon(faces, icon) {
		return drawRightAlignedModule(canvas, faces, scale, nextLeft, text, fg)
	}
	if mode == ModeIcon {
		value = ""
	}
	return drawRightAlignedIconModule(canvas, faces, scale, nextLeft, icon, value, fg)
}

// fitModuleName ellipsizes a device or network name with bold face metrics to
// the shared logical cap.
func fitModuleName(faces *render.FaceSet, scale int32, name string) string {
	return ellipsizeBold(faces, name, theme.ModuleNameMaxWidth*scale)
}

// fitModuleNameWithSuffix reserves suffix's measured width inside the cap
// before fitting name. An empty result means the suffix alone leaves no room.
func fitModuleNameWithSuffix(faces *render.FaceSet, scale int32, name, suffix string) string {
	if faces == nil {
		return ""
	}
	budget := theme.ModuleNameMaxWidth*scale - int32(faces.MeasureStringBold(suffix))
	if budget <= 0 {
		return ""
	}
	return ellipsizeBold(faces, name, budget)
}

func ellipsizeBold(faces *render.FaceSet, text string, maxWidth int32) string {
	if faces == nil || text == "" || maxWidth <= 0 {
		return ""
	}
	return render.Ellipsize(func(r rune) int32 {
		return int32(faces.MeasureStringBold(string(r)))
	}, text, maxWidth)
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

// drawRightAlignedIconModule draws a module's 13 px icon and, when value is not
// empty, a 4 px gap and the 12 px value. The value gap and the 14 px module gap
// are measured from the icon's ink, not from a fixed box, so glyphs with
// different advances keep the same visible spacing. The icon ink is centred
// against the value's ink band, or in the bar for an icon-only module.
func drawRightAlignedIconModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, icon rune, value string, foreground color.RGBA) (int32, int32) {
	return drawRightAlignedIconModuleColours(canvas, faces, scale, nextLeft, icon, value, foreground, foreground)
}

// drawRightAlignedIconModuleColours is drawRightAlignedIconModule with a
// separate tone for the glyph, so a module can tint the icon without tinting
// the value beside it.
func drawRightAlignedIconModuleColours(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, icon rune, value string, iconForeground, valueForeground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	bounds, ok := faces.IconBounds(icon)
	if !ok {
		return 0, 0
	}
	inkWidth := int32(bounds.Dx())
	width := inkWidth
	if value != "" {
		width += iconValueGap*scale + int32(faces.MeasureStringBold(value))
	}
	right := nextLeft - theme.ModuleTextGap*scale
	x := right - width
	if x < 0 {
		x = 0
	}
	baseline := textBaseline(canvas, faces, "0", scale)
	center := canvas.H / 2
	if value != "" {
		if minY, maxY, ok := faces.InkExtent("0"); ok {
			center = baseline + int32(minY+maxY)/2
		}
	}
	iconBaseline := center - int32(bounds.Min.Y+bounds.Max.Y)/2
	canvas.DrawStringIcon(faces, x-int32(bounds.Min.X), iconBaseline, string(icon), iconForeground)
	if value != "" {
		canvas.DrawStringBold(faces, x+inkWidth+iconValueGap*scale, baseline, value, valueForeground)
	}
	return x, x + width
}
