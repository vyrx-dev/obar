//go:build websitecapture

package notify

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

func TestRenderWebsiteStripSettledTwoToasts(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	prevRadius, hadRadius := theme.BorderRadiusOverride()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	theme.SetBorderRadius(14)
	t.Cleanup(func() {
		theme.SurfaceOpacity.Store(prevOpacity)
		if hadRadius {
			theme.SetBorderRadius(prevRadius)
		} else {
			theme.SetBorderRadius(-1)
		}
	})
	faces, err := websitecapture.LoadFaces(1)
	if err != nil {
		t.Fatalf("LoadFaces: %v", err)
	}
	now := websitecapture.SessionTime()
	toasts := []Toast{
		{ID: 2, AppName: "Field Notes", Summary: "Ready", Body: []string{"First body line."}, Urgency: UrgencyNormal, Created: now},
		{ID: 1, AppName: "Aster", Summary: "Queued", Body: []string{"Second body line."}, Urgency: UrgencyNormal, Created: now},
	}
	strip := RenderWebsiteStrip(1, faces, theme.BarTop, toasts, 0, now)
	if len(strip.State.Toasts) != 2 {
		t.Fatalf("strip toasts = %d, want 2", len(strip.State.Toasts))
	}
	if strip.State.Toasts[0].Y != 0 {
		t.Fatalf("top toast y = %d, want 0", strip.State.Toasts[0].Y)
	}
	if strip.State.Toasts[1].Y != strip.State.Toasts[0].H+theme.NotifyGap {
		t.Fatalf("second toast y = %d, want %d", strip.State.Toasts[1].Y, strip.State.Toasts[0].H+theme.NotifyGap)
	}
	if strip.Width != strip.State.Width || strip.Height != strip.State.Height {
		t.Fatalf("strip surface = %dx%d, want %dx%d", strip.Width, strip.Height, strip.State.Width, strip.State.Height)
	}
	opaque := 0
	for i := 3; i < len(strip.Surface.Pix); i += 4 {
		if strip.Surface.Pix[i] != 0 {
			opaque++
		}
	}
	if opaque == 0 {
		t.Fatal("notification strip rendered no pixels")
	}
}
