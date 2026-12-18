package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestCapsuleBaseTakesTheGlobalOpacity(t *testing.T) {
	previous := theme.SurfaceOpacity.Load()
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })

	width, height := int32(theme.OSDWidth), int32(theme.OSDHeight)
	pixels := make([]byte, width*height*4)

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	Draw(pixels, width, height, width*4, 1, volumeLevel(50, false), nil)
	if got := pixels[(27*width+10)*4+3]; got != 0xff {
		t.Fatalf("opaque capsule alpha = %d, want 255", got)
	}

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	Draw(pixels, width, height, width*4, 1, volumeLevel(50, false), nil)
	if got := pixels[(27*width+10)*4+3]; got != theme.SurfaceOpacityDimmed {
		t.Fatalf("dimmed capsule alpha = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
	// The track and fill are content, not base: they stay opaque so a dimmed
	// capsule never stacks a second translucent layer.
	if got := pixels[(27*width+theme.OSDTrackLeftInset+10)*4+3]; got != 0xff {
		t.Fatalf("track fill alpha = %d, want opaque", got)
	}
	if got := pixels[(27*width+150)*4+3]; got != 0xff {
		t.Fatalf("track alpha = %d, want opaque", got)
	}
}

// TestDimmedCapsuleNeverExceedsItsAlpha is the end-to-end regression for the
// rounded-fill double blend: with the capsule base at 0.85, no background pixel
// (the track and fill are content and stay opaque) may composite above 217.
// Before the FillRoundRectSegment fix the corner rows painted their boundary
// pixel twice and reached 249.
func TestDimmedCapsuleNeverExceedsItsAlpha(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)

	width, height := int32(theme.OSDWidth), int32(theme.OSDHeight)
	pixels := make([]byte, width*height*4)
	Draw(pixels, width, height, width*4, 1, volumeLevel(100, false), nil)

	trackTop := (height-theme.OSDTrackHeight)/2 - 1
	trackBottom := trackTop + theme.OSDTrackHeight + 2
	for y := int32(0); y < height; y++ {
		if y >= trackTop && y <= trackBottom {
			continue
		}
		for x := int32(0); x < width; x++ {
			// The 1 px hairline border is content, not base: it stays opaque
			// and is checked separately below. The rounded corner band mixes
			// that hairline over the base, so it is skipped too.
			r := theme.OSDCapsuleRadius
			inCorner := (x < r || x >= width-r) && (y < r || y >= height-r)
			if x == 0 || y == 0 || x == width-1 || y == height-1 || inCorner {
				continue
			}
			if _, _, _, alpha := pixel(pixels, width, x, y); alpha != 0 && alpha > theme.SurfaceOpacityDimmed {
				t.Fatalf("capsule background at (%d, %d) alpha = %d, want at most %d",
					x, y, alpha, theme.SurfaceOpacityDimmed)
			}
		}
	}

	if _, _, _, alpha := pixel(pixels, width, width/2, 0); alpha != 0xff {
		t.Fatalf("capsule top border alpha = %d, want the opaque hairline", alpha)
	}
	if _, _, _, alpha := pixel(pixels, width, 0, height/2); alpha != 0xff {
		t.Fatalf("capsule left border alpha = %d, want the opaque hairline", alpha)
	}
}

func TestGroupRepaintSkipsHiddenSurfaces(t *testing.T) {
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}

	group.Repaint()
	if len(factory.surfaces) != 0 {
		t.Fatal("a hidden group created a surface")
	}

	group.Show(target, volumeLevel(40, false))
	group.Repaint()
	if got := factory.surfaces[0].repaints; got != 1 {
		t.Fatalf("visible repaint count = %d, want 1", got)
	}

	group.Hide()
	group.Repaint()
	if got := factory.surfaces[0].repaints; got != 1 {
		t.Fatalf("hidden repaint count = %d, want 1", got)
	}
}
