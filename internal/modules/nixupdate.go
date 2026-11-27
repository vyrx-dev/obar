package modules

import (
	"fmt"
	"image/color"

	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// nixGlyph is the Nix logo from the Nerd Font private-use area, the same
// U+F2DC the owner's Waybar format string uses. That format puts two spaces
// after the glyph, which the reference bar shows as a visible gap. Text mode
// drops the glyph for the short `nix 8d` label.
const (
	nixGlyph   = "\uf2dc"
	nixFormat  = nixGlyph + "  %dd"
	nixMissing = nixGlyph + "  ?"
)

// DrawNixUpdate draws the glyph or the short text label and day count to the
// left of the CPU module and returns the text's left and right edges.
func DrawNixUpdate(canvas *render.Canvas, faces *render.FaceSet, scale, cpuLeft int32, status nixupdate.Status, mode Mode) (int32, int32) {
	return drawRightAlignedModule(canvas, faces, scale, cpuLeft, nixLabel(status, mode), nixUpdateForeground(status))
}

func nixLabel(status nixupdate.Status, mode Mode) string {
	if mode == ModeText {
		if status.Missing {
			return "nix ?"
		}
		return fmt.Sprintf("nix %dd", status.Days)
	}
	if status.Missing {
		return nixMissing
	}
	return fmt.Sprintf(nixFormat, status.Days)
}

// nixUpdateForeground maps the script's class to the Waybar colours: default
// #d0d0d0, warning #7a8b6e, critical #6b3a3a, and a missing file is critical.
func nixUpdateForeground(status nixupdate.Status) color.RGBA {
	switch status.Class() {
	case nixupdate.ClassOK:
		return theme.NixUpdateForeground
	case nixupdate.ClassWarning:
		return theme.NixUpdateWarningForeground
	default:
		return theme.NixUpdateCriticalForeground
	}
}
