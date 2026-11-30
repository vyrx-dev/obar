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
	Draw(pixels, width, height, width*4, 1, 50, false)
	if got := pixels[(24*width+10)*4+3]; got != 0xff {
		t.Fatalf("opaque capsule alpha = %d, want 255", got)
	}

	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	Draw(pixels, width, height, width*4, 1, 50, false)
	if got := pixels[(24*width+10)*4+3]; got != theme.SurfaceOpacityDimmed {
		t.Fatalf("dimmed capsule alpha = %d, want %d", got, theme.SurfaceOpacityDimmed)
	}
	// The track and fill are content, not base: they stay opaque so a dimmed
	// capsule never stacks a second translucent layer.
	if got := pixels[(24*width+30)*4+3]; got != 0xff {
		t.Fatalf("track fill alpha = %d, want opaque", got)
	}
	if got := pixels[(24*width+200)*4+3]; got != 0xff {
		t.Fatalf("track alpha = %d, want opaque", got)
	}
}

func TestGroupRepaintSkipsHiddenSurfaces(t *testing.T) {
	factory := &fakeFactory{}
	group := NewGroup(factory.make, theme.BarPlacement{Position: theme.BarBottom, Height: theme.BarHeight})
	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}

	group.Repaint()
	if len(factory.surfaces) != 0 {
		t.Fatal("a hidden group created a surface")
	}

	group.Show(target, 40, false)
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
