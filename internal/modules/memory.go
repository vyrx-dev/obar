package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawMemory draws the memory glyph and value, or its text label in text mode,
// to the left of the disk module and returns the text's left and right edges.
// usedGiB is Waybar's rounded GiB value; the value prints one decimal with
// Waybar's literal "gb" unit.
func DrawMemory(canvas *render.Canvas, faces *render.FaceSet, scale, diskLeft int32, usedGiB float64, ok bool, mode Mode) (int32, int32) {
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, diskLeft, memoryLabel(usedGiB, ok), theme.ModuleForeground)
	}
	if hasModuleIcon(faces, memoryIcon) {
		return drawRightAlignedIconModule(canvas, faces, scale, diskLeft, memoryIcon, memoryValue(usedGiB, ok), theme.ModuleForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, diskLeft, memoryLabel(usedGiB, ok), theme.ModuleForeground)
}

func memoryValue(usedGiB float64, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%.1fgb", usedGiB)
}

func memoryLabel(usedGiB float64, ok bool) string {
	if !ok {
		return "mem --"
	}
	return "mem " + memoryValue(usedGiB, ok)
}
