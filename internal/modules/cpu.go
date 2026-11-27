package modules

import (
	"fmt"
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawCPU draws the CPU glyph and percentage, or its text label in text mode,
// to the left of the memory module and returns the text's left and right edges.
func DrawCPU(canvas *render.Canvas, faces *render.FaceSet, scale, memoryLeft int32, usage int, ok bool, mode Mode) (int32, int32) {
	foreground := cpuForeground(usage, ok)
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, memoryLeft, cpuLabel(usage, ok), foreground)
	}
	if hasModuleIcon(faces, cpuIcon) {
		return drawRightAlignedIconModule(canvas, faces, scale, memoryLeft, cpuIcon, cpuValue(usage, ok), foreground)
	}
	return drawRightAlignedModule(canvas, faces, scale, memoryLeft, cpuLabel(usage, ok), foreground)
}

func cpuValue(usage int, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%d%%", usage)
}

func cpuLabel(usage int, ok bool) string {
	if !ok {
		return "cpu --"
	}
	return "cpu " + cpuValue(usage, ok)
}

// cpuForeground keeps the text unchanged at the critical threshold, matching
// the owner's Waybar, which has states.critical but no format-critical.
func cpuForeground(usage int, ok bool) color.RGBA {
	if ok && usage >= theme.CPUCriticalUsage {
		return theme.CPUCriticalForeground
	}
	return theme.ModuleForeground
}
