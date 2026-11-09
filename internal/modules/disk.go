package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawDisk draws the disk label to the left of the volume module and returns
// the text's left and right edges.
func DrawDisk(canvas *render.Canvas, faces *render.FaceSet, scale, volumeLeft int32, percentage int, ok bool) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, volumeLeft, diskLabel(percentage, ok), theme.ModuleForeground)
}

func diskLabel(percentage int, ok bool) string {
	if !ok {
		return "disk --"
	}
	return fmt.Sprintf("disk %d%%", percentage)
}
