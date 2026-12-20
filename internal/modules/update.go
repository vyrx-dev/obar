package modules

import (
	"fmt"
	"image/color"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// updateFallbackGlyph is the generic sync mark used when neither the exact
// distro logo nor its family logo is present in the icon font.
const updateFallbackGlyph rune = '\uf021'

// DistroGlyph returns the distribution's preferred logo without consulting a
// face. The card uses it; the bar uses UpdateIcon so a missing glyph falls
// back cleanly.
func DistroGlyph(distro lastupdate.Distro) rune {
	icons := distro.Icons()
	if len(icons) == 0 {
		return updateFallbackGlyph
	}
	return icons[0]
}

// UpdateIcon returns the first glyph in the distro's fallback chain that the
// icon face can draw. A zero result means every candidate is unavailable and
// the caller should use the text label.
func UpdateIcon(faces *render.FaceSet, distro lastupdate.Distro) rune {
	if faces == nil {
		return DistroGlyph(distro)
	}
	for _, glyph := range distro.Icons() {
		if hasModuleIcon(faces, glyph) {
			return glyph
		}
	}
	return 0
}

// DrawUpdate draws the distro glyph or the short text label and day count to
// the left of the next module, and returns the text's left and right edges.
func DrawUpdate(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, status lastupdate.Status, mode Mode) (int32, int32) {
	label := updateLabel(faces, status, mode)
	return drawRightAlignedModule(canvas, faces, scale, nextLeft, label, updateForeground(status))
}

func updateLabel(faces *render.FaceSet, status lastupdate.Status, mode Mode) string {
	if mode == ModeText {
		if status.Missing {
			return "update --"
		}
		return fmt.Sprintf("update %dd", status.Days)
	}
	glyph := UpdateIcon(faces, status.Distro)
	if glyph == 0 {
		// No icon in any fallback step: the text label is the safe placeholder.
		if status.Missing {
			return "update --"
		}
		return fmt.Sprintf("update %dd", status.Days)
	}
	if status.Missing {
		return string(glyph) + "  --"
	}
	return fmt.Sprintf("%s  %dd", string(glyph), status.Days)
}

// updateForeground maps the status class to the bar colours: default
// #e4e4e4, warning #cca86e, critical #d88484, and a missing source is critical.
func updateForeground(status lastupdate.Status) color.RGBA {
	switch status.Class() {
	case lastupdate.ClassOK:
		return theme.NixUpdateForeground
	case lastupdate.ClassWarning:
		return theme.NixUpdateWarningForeground
	default:
		return theme.NixUpdateCriticalForeground
	}
}
