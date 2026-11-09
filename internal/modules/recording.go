package modules

import (
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// recordingGlyph is U+F0EC2, the record symbol the owner's Waybar
// custom/screenrecording-indicator prints while recording.
const recordingGlyph = "\U000f0ec2"

// DrawRecording draws the red dot to the left of the nix update module and
// returns its text bounds. While idle nothing is drawn, so the nix label stays
// leftmost with no gap.
func DrawRecording(canvas *render.Canvas, faces *render.FaceSet, scale, nixLeft int32, recording bool) (int32, int32) {
	if !recording {
		return 0, 0
	}
	return drawRightAlignedModule(canvas, faces, scale, nixLeft, recordingGlyph, theme.RecordingForeground)
}
