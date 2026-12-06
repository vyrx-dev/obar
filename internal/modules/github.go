package modules

import (
	"strconv"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// githubIcon is Font Awesome's GitHub mark (U+F09B), verified in the installed
// CaskaydiaCove 3.5.0 font.
const githubIcon rune = '\U0000F09B'

// DrawGitHub draws the GitHub module immediately after AI usage and before
// Bluetooth. It is hidden when the module is disabled, gh is missing or the
// account is not authenticated; ok is false before the first successful read,
// which draws `--` rather than an invented zero.
func DrawGitHub(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32,
	count int, ok, visible bool, mode Mode) (int32, int32) {
	if !visible {
		return nextLeft, nextLeft
	}
	if !ok {
		return drawRightAlignedModule(canvas, faces, scale, nextLeft, "gh --", theme.ModuleForeground)
	}
	value := strconv.Itoa(count)
	foreground := theme.ModuleForeground
	if count == 0 {
		foreground = theme.GitHubZeroForeground
	}
	if mode == ModeText || !hasModuleIcon(faces, githubIcon) {
		return drawRightAlignedModule(canvas, faces, scale, nextLeft, "gh "+value, foreground)
	}
	return drawRightAlignedIconModuleColours(canvas, faces, scale, nextLeft, githubIcon, value, foreground, foreground)
}
