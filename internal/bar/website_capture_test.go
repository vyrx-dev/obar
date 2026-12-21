//go:build websitecapture

package bar

import (
	"bytes"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

func TestRenderWebsiteBarDeterministicAndAnchored(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(prevOpacity) })
	faces, err := websitecapture.LoadFaces(1)
	if err != nil {
		t.Fatalf("LoadFaces: %v", err)
	}
	now := websitecapture.SessionTime()
	a := RenderWebsiteBar(712, 1, faces, now)
	b := RenderWebsiteBar(712, 1, faces, now)
	if a.Width != 712 || a.Height != theme.BarHeight {
		t.Fatalf("bar capture = %dx%d, want 712x%d", a.Width, a.Height, theme.BarHeight)
	}
	if !bytes.Equal(a.Surface.Pix, b.Surface.Pix) {
		t.Fatal("bar render is not deterministic")
	}
	if a.WorkspacesSpan[1] <= a.WorkspacesSpan[0] {
		t.Fatalf("workspaces span = %v", a.WorkspacesSpan)
	}
	if a.MediaSpan[1] <= a.MediaSpan[0] {
		t.Fatalf("media span = %v", a.MediaSpan)
	}
	if a.RightSpan[1] <= a.RightSpan[0] {
		t.Fatalf("system span = %v", a.RightSpan)
	}
	for _, id := range []string{"bluetooth", "wifi", "volume", "battery", "clock"} {
		span := a.Boxes[id]
		if span[1] <= span[0] {
			t.Fatalf("module %s missing from measured boxes: %v", id, a.Boxes)
		}
	}
	// The dimmed bar surface must have translucent base alpha, not an opaque
	// slab pasted on paper.
	if got := a.Surface.Pix[3]; got >= uint8(theme.SurfaceOpacityOpaque) || got == 0 {
		t.Fatalf("bar base alpha = %d, want translucent (%d)", got, theme.SurfaceOpacityDimmed)
	}
}

func TestRenderWebsiteBarOmitCenter(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(prevOpacity) })
	faces, err := websitecapture.LoadFaces(1)
	if err != nil {
		t.Fatalf("LoadFaces: %v", err)
	}
	now := websitecapture.SessionTime()
	capture := RenderWebsiteBarWithOptions(372, 1, faces, now, WebsiteBarOptions{OmitCenter: true})
	if capture.MediaSpan != [2]int32{} {
		t.Fatalf("media span = %v, want omitted", capture.MediaSpan)
	}
	if capture.RightSpan[1] <= capture.RightSpan[0] {
		t.Fatalf("right span = %v, want visible modules", capture.RightSpan)
	}
	if capture.WorkspacesSpan[1] <= capture.WorkspacesSpan[0] {
		t.Fatalf("workspaces span = %v, want visible modules", capture.WorkspacesSpan)
	}
}
