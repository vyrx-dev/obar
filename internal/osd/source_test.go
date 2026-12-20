package osd

import (
	"bytes"

	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestTriggerNoticesSourceChangesAtTheSamePercent(t *testing.T) {
	var trigger Trigger
	if _, show := trigger.Apply(Level{Percent: 50, Source: SourceVolume}, true); show {
		t.Fatal("startup baseline was shown")
	}
	if _, show := trigger.Apply(Level{Percent: 50, Source: SourceVolume}, true); show {
		t.Fatal("same volume value was shown twice")
	}
	brightness := Level{Percent: 50, Source: SourceBrightness}
	level, show := trigger.Apply(brightness, true)
	if !show || level != brightness {
		t.Fatalf("same percent brightness = %+v, show %v; want %+v", level, show, brightness)
	}
	if _, show := trigger.Apply(brightness, true); show {
		t.Fatal("same brightness value was shown twice")
	}
	mutedVolume := Level{Percent: 50, Muted: true, Source: SourceVolume}
	level, show = trigger.Apply(mutedVolume, true)
	if !show || level != mutedVolume {
		t.Fatalf("same percent muted volume = %+v, show %v; want %+v", level, show, mutedVolume)
	}
	plainVolume := Level{Percent: 50, Source: SourceVolume}
	if level, show = trigger.Apply(plainVolume, true); !show || level != plainVolume {
		t.Fatalf("source/mute switch = %+v, show %v; want %+v", level, show, plainVolume)
	}
}

func TestDrawSourceIconsAtBothScales(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	for _, scale := range []int32{1, 2} {
		faces := osdTestFacesAt(t, scale)
		w, h := theme.OSDWidth*scale, theme.OSDHeight*scale
		render := func(level Level) []byte {
			pixels := make([]byte, w*h*4)
			Draw(pixels, w, h, w*4, scale, level, faces)
			return pixels
		}
		left, right := theme.OSDTrackInset*scale, theme.OSDTrackLeftInset*scale
		for _, tc := range []struct {
			level Level
			ink   color.RGBA
		}{
			{Level{Percent: 50, Source: SourceBrightness}, theme.OSDForeground},
			{volumeLevel(50, false), theme.OSDForeground},
			{volumeLevel(150, false), theme.DangerForeground},
			{volumeLevel(150, true), blendOver(theme.OSDCapsuleBackground, theme.OSDForegroundMuted)},
		} {
			pixels := render(tc.level)
			if !hasColour(pixels, w, h, left, right, tc.ink) {
				t.Fatalf("%dx: missing icon in %v for %+v", scale, tc.ink, tc.level)
			}
			plain := tc.level
			plain.Source = SourceUnknown
			start, end, ok := labelDiffBounds(pixels, render(plain), w, h, 0)
			if !ok || start < left || end >= right {
				t.Fatalf("%dx: icon for %+v outside slot (%d..%d)", scale, tc.level, start, end)
			}
		}
		if bytes.Equal(render(Level{Percent: 50, Source: SourceBrightness}), render(volumeLevel(50, false))) {
			t.Fatalf("%dx: volume and brightness look identical", scale)
		}
	}
	if sourceGlyph(volumeLevel(0, false)) == sourceGlyph(volumeLevel(0, true)) {
		t.Fatal("zero volume and mute use the same icon")
	}
}

func TestGroupKeepsSourceAcrossInPlaceChangeAndPlacement(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	bottom := overlayPlacement(theme.BarBottom, 0)
	group := NewGroup(factory.make, bottom)
	group.afterFunc = clock.afterFunc

	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	brightness := Level{Percent: 60, Source: SourceBrightness}
	volume := Level{Percent: 60, Muted: true, Source: SourceVolume}
	group.Show(target, brightness)
	group.Show(target, volume)
	if len(factory.surfaces) != 1 {
		t.Fatalf("surfaces = %d, want the same capsule updated in place", len(factory.surfaces))
	}
	if got := factory.surfaces[0].level; got != volume {
		t.Fatalf("in-place surface level = %+v, want %+v", got, volume)
	}

	top := overlayPlacement(theme.BarTop, 0)
	group.SetPlacement(top)
	if len(factory.surfaces) != 2 || factory.placements[1] != top {
		t.Fatalf("placement recreate = %+v / %+v, want top", factory.surfaces, factory.placements)
	}
	if got := factory.levels[1]; got != volume {
		t.Fatalf("factory seed after placement = %+v, want %+v", got, volume)
	}
	if got := factory.surfaces[1].level; got != volume {
		t.Fatalf("recreated surface level = %+v, want %+v", got, volume)
	}
}
