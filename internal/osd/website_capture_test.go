//go:build websitecapture

package osd

import (
	"bytes"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

func TestRenderWebsiteCapsuleStates(t *testing.T) {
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
	levels := []Level{
		{Percent: 60, Source: SourceVolume},
		{Percent: 60, Source: SourceBrightness},
		{Percent: 60, Muted: true, Source: SourceVolume},
		{Percent: 0, Source: SourceVolume},
		{Percent: 200, Source: SourceVolume},
	}
	var first []byte
	for i, level := range levels {
		capsule := RenderWebsiteCapsule(1, faces, level)
		if capsule.Width != theme.OSDWidth || capsule.Height != theme.OSDHeight {
			t.Fatalf("capsule %d = %dx%d, want %dx%d", i, capsule.Width, capsule.Height, theme.OSDWidth, theme.OSDHeight)
		}
		if capsule.Surface.Pix[3] != 0 {
			t.Fatalf("capsule %d corner alpha = %d, want transparent outside rounded radius", i, capsule.Surface.Pix[3])
		}
		center := (int(capsule.Height/2)*int(capsule.Surface.Stride()) + int(capsule.Width/2)*4)
		if capsule.Surface.Pix[center+3] == 0 {
			t.Fatalf("capsule %d centre is fully transparent", i)
		}
		if i == 0 {
			first = append([]byte(nil), capsule.Surface.Pix...)
			continue
		}
		if bytes.Equal(first, capsule.Surface.Pix) {
			t.Fatalf("capsule %d matches volume 60%% exactly", i)
		}
	}
}
