package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawVolume draws the volume label to the left of the battery and returns the
// text's left and right edges.
func DrawVolume(canvas *render.Canvas, faces *render.FaceSet, scale, batteryLeft int32, label string) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, batteryLeft, label, theme.VolumeForeground)
}
