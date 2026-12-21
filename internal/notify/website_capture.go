//go:build websitecapture

package notify

import (
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

// WebsiteStrip is one settled native notification strip rendered offscreen.
type WebsiteStrip struct {
	Surface *websitecapture.Surface
	Width   int32
	Height  int32
	State   *StripState
}

// RenderWebsiteStrip lays out and paints the settled toast stack for one edge
// using the production BuildStripState and Draw paths. A zero time (or one at
// least NotifyEnterDuration later) settles every toast at its resting position.
func RenderWebsiteStrip(scale int32, faces *render.FaceSet, edge theme.BarPosition, visible []Toast, hidden int, now time.Time) *WebsiteStrip {
	if scale < 1 {
		scale = 1
	}
	for index := range visible {
		visible[index].Closing = false
	}
	state := buildStripState(faces, scale, edge, visible, hidden, nil)
	surface := websitecapture.NewSurface(state.Width, state.Height, scale)
	Draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale, state, now)
	return &WebsiteStrip{
		Surface: surface,
		Width:   state.Width,
		Height:  state.Height,
		State:   state,
	}
}
