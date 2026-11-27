package modules

import (
	"fmt"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// DrawDisk draws the disk glyph and percentage, or its text label in text mode,
// to the left of the Wi-Fi module and returns the text's left and right edges.
func DrawDisk(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, percentage int, ok bool, mode Mode) (int32, int32) {
	if mode == ModeText {
		return drawRightAlignedModule(canvas, faces, scale, nextLeft, diskLabel(percentage, ok), theme.ModuleForeground)
	}
	if hasModuleIcon(faces, diskIcon) {
		return drawRightAlignedIconModule(canvas, faces, scale, nextLeft, diskIcon, diskValue(percentage, ok), theme.ModuleForeground)
	}
	return drawRightAlignedModule(canvas, faces, scale, nextLeft, diskLabel(percentage, ok), theme.ModuleForeground)
}

func diskValue(percentage int, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%d%%", percentage)
}

func diskLabel(percentage int, ok bool) string {
	if !ok {
		return "disk --"
	}
	return "disk " + diskValue(percentage, ok)
}
