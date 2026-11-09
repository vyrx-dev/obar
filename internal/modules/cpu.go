package modules

import (
	"fmt"
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawCPU draws the CPU label to the left of the memory module and returns the
// text's left and right edges.
func DrawCPU(canvas *render.Canvas, faces *render.FaceSet, scale, memoryLeft int32, usage int, ok bool) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, memoryLeft, cpuLabel(usage, ok), cpuForeground(usage, ok))
}

func cpuLabel(usage int, ok bool) string {
	if !ok {
		return "cpu --"
	}
	return fmt.Sprintf("cpu %d%%", usage)
}

// cpuForeground keeps the text unchanged at the critical threshold, matching
// the owner's Waybar, which has states.critical but no format-critical.
func cpuForeground(usage int, ok bool) color.RGBA {
	if ok && usage >= theme.CPUCriticalUsage {
		return theme.CPUCriticalForeground
	}
	return theme.ModuleForeground
}
