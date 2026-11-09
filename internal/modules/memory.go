package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawMemory draws the memory label to the left of the disk module and returns
// the text's left and right edges. usedGiB is Waybar's rounded GiB value; the
// label prints one decimal with Waybar's literal "gb" unit.
func DrawMemory(canvas *render.Canvas, faces *render.FaceSet, scale, diskLeft int32, usedGiB float64, ok bool) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, diskLeft, memoryLabel(usedGiB, ok), theme.ModuleForeground)
}

func memoryLabel(usedGiB float64, ok bool) string {
	if !ok {
		return "mem --"
	}
	return fmt.Sprintf("mem %.1fgb", usedGiB)
}
