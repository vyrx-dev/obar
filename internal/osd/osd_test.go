package osd

import (
	"errors"
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

type fakeTimer struct {
	duration time.Duration
	callback func()
	stopped  bool
}

func (t *fakeTimer) Stop() bool {
	t.stopped = true
	return true
}

func (t *fakeTimer) fire() { t.callback() }

type fakeClock struct {
	timers []*fakeTimer
}

func (c *fakeClock) afterFunc(duration time.Duration, callback func()) stoppableTimer {
	timer := &fakeTimer{duration: duration, callback: callback}
	c.timers = append(c.timers, timer)
	return timer
}

func (c *fakeClock) last() *fakeTimer { return c.timers[len(c.timers)-1] }

// overlayPlacement builds the automatic overlay placement opposite a bar on
// the given edge, which is what every lifecycle test used before independent
// placement existed.
func overlayPlacement(position theme.BarPosition, margin int32) theme.OverlayPlacement {
	return theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: position, Height: theme.BarHeight, Margin: margin},
		Position: theme.OverlayAuto,
	}
}

// volumeLevel is the common test snapshot: volume source, given percent/mute.
func volumeLevel(percent int, muted bool) Level {
	return Level{Percent: percent, Muted: muted, Source: SourceVolume}
}

type fakeSurface struct {
	shown    int
	hides    int
	destroys int
	repaints int
	level    Level
}

func (s *fakeSurface) Show(level Level) {
	s.shown++
	s.level = level
}

func (s *fakeSurface) Hide() { s.hides++ }

func (s *fakeSurface) Destroy() { s.destroys++ }

func (s *fakeSurface) Repaint() { s.repaints++ }

type fakeFactory struct {
	surfaces   []*fakeSurface
	placements []theme.OverlayPlacement
	levels     []Level
	targets    []Target
	err        error
}

func (f *fakeFactory) make(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, level Level) (Surface, error) {
	if f.err != nil {
		return nil, f.err
	}
	surface := &fakeSurface{}
	f.surfaces = append(f.surfaces, surface)
	f.placements = append(f.placements, placement)
	f.levels = append(f.levels, level)
	f.targets = append(f.targets, Target{Output: output, Info: info})
	return surface, nil
}

func TestTrackFillWidth(t *testing.T) {
	cases := []struct {
		level int
		want  int32
	}{
		{-10, 0},
		{0, 0},
		{1, 1},
		{7, 9},
		{33, 43},
		{50, 65},
		{99, 129},
		{100, 130},
		{150, 130},
	}
	for _, tc := range cases {
		if got := TrackFillWidth(tc.level); got != tc.want {
			t.Errorf("TrackFillWidth(%d) = %d, want %d", tc.level, got, tc.want)
		}
	}
}

func TestCapsuleGeometry(t *testing.T) {
	if theme.OSDWidth != 240 || theme.OSDHeight != 54 {
		t.Fatalf("capsule = %dx%d, want 240x54", theme.OSDWidth, theme.OSDHeight)
	}
	if theme.OSDTrackWidth != 130 || theme.OSDTrackHeight != 6 || theme.OSDTrackInset != 18 || theme.OSDTrackLeftInset != 44 {
		t.Fatalf("track = %dx%d insets %d/%d, want 130x6 with left 44 and right 18",
			theme.OSDTrackWidth, theme.OSDTrackHeight, theme.OSDTrackLeftInset, theme.OSDTrackInset)
	}
	if theme.OSDTrackLeftInset != theme.OSDTrackInset+26 {
		t.Fatalf("track left inset = %d, want 26 px more than the outer padding %d",
			theme.OSDTrackLeftInset, theme.OSDTrackInset)
	}
	if theme.OSDTrackLeftInset+theme.OSDTrackWidth+theme.OSDTrackTextGap+theme.OSDTrackInset >= theme.OSDWidth {
		t.Fatalf("capsule %d px leaves no room for a label after the track", theme.OSDWidth)
	}
	if theme.OSDCapsuleRadius != 0 {
		t.Fatalf("capsule radius = %d, want the sharp 0 px default", theme.OSDCapsuleRadius)
	}
}

func TestCoalesceDelayIsOneFrame(t *testing.T) {
	if theme.OSDCoalesceDelay != 16*time.Millisecond {
		t.Fatalf("coalesce delay = %s, want 16 ms", theme.OSDCoalesceDelay)
	}
}

func TestLayerGeometryCoversEveryOverlayChoice(t *testing.T) {
	const width, height = 1920, 1080
	const centred = (width - theme.OSDWidth) / 2
	sameTopInset := theme.BarHeight + theme.OSDBarGap
	sameBottomY := int32(height - sameTopInset - theme.OSDHeight)
	oppositeBottomY := int32(height - theme.OSDEdgeInset - theme.OSDHeight)

	tests := []struct {
		name                    string
		bar                     theme.BarPosition
		position                theme.OverlayPosition
		anchor                  uint32
		marginTop, marginBottom int32
		y                       int32
	}{
		{"top bar auto", theme.BarTop, theme.OverlayAuto, uint32(wl.AnchorLeft | wl.AnchorBottom), 0, theme.OSDEdgeInset, oppositeBottomY},
		{"top bar top", theme.BarTop, theme.OverlayTop, uint32(wl.AnchorLeft | wl.AnchorTop), sameTopInset, 0, sameTopInset},
		{"top bar bottom", theme.BarTop, theme.OverlayBottom, uint32(wl.AnchorLeft | wl.AnchorBottom), 0, theme.OSDEdgeInset, oppositeBottomY},
		{"bottom bar auto", theme.BarBottom, theme.OverlayAuto, uint32(wl.AnchorLeft | wl.AnchorTop), theme.OSDEdgeInset, 0, theme.OSDEdgeInset},
		{"bottom bar top", theme.BarBottom, theme.OverlayTop, uint32(wl.AnchorLeft | wl.AnchorTop), theme.OSDEdgeInset, 0, theme.OSDEdgeInset},
		{"bottom bar bottom", theme.BarBottom, theme.OverlayBottom, uint32(wl.AnchorLeft | wl.AnchorBottom), 0, sameTopInset, sameBottomY},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			placement := theme.OverlayPlacement{
				Bar:      theme.BarPlacement{Position: test.bar, Height: theme.BarHeight},
				Position: test.position,
			}
			anchor, marginLeft, marginTop, marginBottom := layerGeometry(width, height, placement)
			if anchor != test.anchor || marginLeft != centred {
				t.Fatalf("geometry = anchor %d left %d, want anchor %d left %d", anchor, marginLeft, test.anchor, centred)
			}
			if marginTop != test.marginTop || marginBottom != test.marginBottom {
				t.Fatalf("margins = top %d bottom %d, want top %d bottom %d",
					marginTop, marginBottom, test.marginTop, test.marginBottom)
			}
			x, y := Origin(width, height, placement)
			if x != centred || y != test.y {
				t.Fatalf("Origin() = (%d, %d), want (%d, %d)", x, y, centred, test.y)
			}
		})
	}
}

// TestSameEdgeOverlayClearsTheBarMargin pins the clearance arithmetic: an
// overlay sharing the bar's edge starts at the bar's height plus its margin,
// with the OSD bar gap on top, so a 30 px margin is counted once.
func TestSameEdgeOverlayClearsTheBarMargin(t *testing.T) {
	for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		placement := theme.OverlayPlacement{
			Bar:      theme.BarPlacement{Position: edge, Height: theme.BarHeight, Margin: 30},
			Position: theme.OverlayAuto,
		}
		placement.Position = theme.OverlayTop
		if edge == theme.BarBottom {
			placement.Position = theme.OverlayBottom
		}
		want := theme.BarHeight + 30 + theme.OSDBarGap
		anchor, _, marginTop, marginBottom := layerGeometry(1920, 1080, placement)
		if edge == theme.BarTop {
			if anchor != uint32(wl.AnchorLeft|wl.AnchorTop) || marginTop != want {
				t.Fatalf("top same-edge anchor/margin = %d/%d, want top/%d", anchor, marginTop, want)
			}
		} else if anchor != uint32(wl.AnchorLeft|wl.AnchorBottom) || marginBottom != want {
			t.Fatalf("bottom same-edge anchor/margin = %d/%d, want bottom/%d", anchor, marginBottom, want)
		}
	}
}

func TestOriginClampsNarrowOutput(t *testing.T) {
	top := overlayPlacement(theme.BarTop, 0)
	if x, _ := Origin(200, 600, top); x != theme.OSDEdgeInset {
		t.Fatalf("narrow x = %d, want %d", x, theme.OSDEdgeInset)
	}
	if x, _ := Origin(190, 600, top); x != theme.OSDEdgeInset {
		t.Fatalf("exact-width x = %d, want %d", x, theme.OSDEdgeInset)
	}
	if x, _ := Origin(3840, 2160, top); x != 1800 {
		t.Fatalf("wide x = %d, want 1800", x)
	}
}

func pixel(pixels []byte, width, x, y int32) (b, g, r, a byte) {
	offset := int(y*width+x) * 4
	return pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3]
}

func TestDrawCapsuleTrackAndFill(t *testing.T) {
	buffer := make([]byte, theme.OSDWidth*theme.OSDHeight*4)
	width, height, stride := theme.OSDWidth, theme.OSDHeight, theme.OSDWidth*4

	Draw(buffer, width, height, stride, 1, volumeLevel(0, false), nil)
	// The default capsule is a sharp 0 px block: its corner is the opaque
	// hairline, not a cut-away curve.
	if b, g, r, a := pixel(buffer, width, 0, 0); a != 0xff || b != theme.MenuDivider.B || g != theme.MenuDivider.G || r != theme.MenuDivider.R {
		t.Fatalf("capsule corner = %02x%02x%02x%02x, want the sharp hairline corner", b, g, r, a)
	}
	if _, _, _, a := pixel(buffer, width, 15, 1); a != 0xff {
		t.Fatalf("capsule top edge alpha at 15,1 = %d, want 0xff", a)
	}
	if b, g, r, a := pixel(buffer, width, 2, 27); b != theme.OSDCapsuleBackground.B || g != theme.OSDCapsuleBackground.G || r != theme.OSDCapsuleBackground.R || a != 0xff {
		t.Fatalf("capsule body = %02x%02x%02x%02x, want the capsule background %02x%02x%02x%02x", b, g, r, a, theme.OSDCapsuleBackground.B, theme.OSDCapsuleBackground.G, theme.OSDCapsuleBackground.R, theme.OSDCapsuleBackground.A)
	}
	if b, g, r, a := pixel(buffer, width, 150, 27); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R || a != 0xff {
		t.Fatalf("track = %02x%02x%02x%02x, want the track background", b, g, r, a)
	}
	// The track keeps the original right end at 174 px and starts at 44 px,
	// leaving the 18..44 px icon slot clear.
	if b, g, r, _ := pixel(buffer, width, 43, 27); b != theme.OSDCapsuleBackground.B || g != theme.OSDCapsuleBackground.G || r != theme.OSDCapsuleBackground.R {
		t.Fatalf("pixel left of the shortened track = %02x%02x%02x, want the capsule background", b, g, r)
	}
	if b, g, r, _ := pixel(buffer, width, 45, 27); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R {
		t.Fatalf("shortened track left edge = %02x%02x%02x, want the track background", b, g, r)
	}
	// The 6 px track is vertically centred in the 54 px capsule: y=24..29.
	if b, g, r, _ := pixel(buffer, width, 150, 24); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R {
		t.Fatalf("track top row = %02x%02x%02x, want the track background", b, g, r)
	}
	if b, g, r, _ := pixel(buffer, width, 150, 29); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R {
		t.Fatalf("track bottom row = %02x%02x%02x, want the track background", b, g, r)
	}
	if _, _, _, a := pixel(buffer, width, 150, 23); a != 0xff {
		t.Fatalf("pixel above track alpha = %d, want capsule 0xff", a)
	}

	// 50 % of the 130 px track is 65 px: x=44..108, and x=109 is still track.
	Draw(buffer, width, height, stride, 1, volumeLevel(50, false), nil)
	if b, g, r, a := pixel(buffer, width, 108, 27); b != theme.AccentForeground.B || g != theme.AccentForeground.G || r != theme.AccentForeground.R || a != 0xff {
		t.Fatalf("fill right edge = %02x%02x%02x%02x, want the sage accent", b, g, r, a)
	}
	if b, g, r, _ := pixel(buffer, width, 109, 27); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R {
		t.Fatalf("pixel past 50%% fill = %02x%02x%02x, want the track background", b, g, r)
	}

	// A redraw at level 0 must clear the previous wider fill.
	Draw(buffer, width, height, stride, 1, volumeLevel(0, false), nil)
	if b, g, r, _ := pixel(buffer, width, 108, 27); b != theme.OSDTrackBackground.B || g != theme.OSDTrackBackground.G || r != theme.OSDTrackBackground.R {
		t.Fatalf("stale fill at level 0 = %02x%02x%02x", b, g, r)
	}
}

func TestCapsuleHairlineMatchesTheCardBorderLanguage(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	buffer := make([]byte, theme.OSDWidth*theme.OSDHeight*4)
	Draw(buffer, theme.OSDWidth, theme.OSDHeight, theme.OSDWidth*4, 1, volumeLevel(50, false), nil)

	if b, g, r, a := pixel(buffer, theme.OSDWidth, theme.OSDWidth/2, 0); b != theme.MenuDivider.B || g != theme.MenuDivider.G || r != theme.MenuDivider.R || a != 0xff {
		t.Fatalf("capsule top hairline = %02x%02x%02x%02x, want the card divider", b, g, r, a)
	}
	// Default: sharp corners, so the corner is the hairline and the blur is the
	// full rectangle.
	if _, _, _, a := pixel(buffer, theme.OSDWidth, 0, 0); a != 0xff {
		t.Fatalf("capsule corner alpha = %d, want the sharp opaque corner", a)
	}
	withSurfaceOpacity(t, theme.SurfaceOpacityDimmed)
	rects := BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	if !coversRect(rects, 0, 0) {
		t.Fatalf("rects = %+v, want the sharp corner covered", rects)
	}

	// An explicit borderRadius still rounds draw and blur together.
	theme.SetBorderRadius(8)
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	Draw(buffer, theme.OSDWidth, theme.OSDHeight, theme.OSDWidth*4, 1, volumeLevel(50, false), nil)
	if _, _, _, a := pixel(buffer, theme.OSDWidth, 0, 0); a != 0 {
		t.Fatalf("rounded capsule corner alpha = %d, want the corner cut away", a)
	}
	if _, _, _, a := pixel(buffer, theme.OSDWidth, 8, 8); a != 0xff {
		t.Fatalf("inside the rounded capsule alpha = %d, want opaque", a)
	}
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	rects = BlurRectsForSize(theme.OSDWidth, theme.OSDHeight, 1)
	if coversRect(rects, 0, 0) {
		t.Fatalf("rects = %+v, want the rounded corner excluded", rects)
	}
	if !coversRect(rects, 8, 0) {
		t.Fatalf("rects = %+v, want the straight top edge covered", rects)
	}
}

func TestDrawMutedFill(t *testing.T) {
	want := blendOver(theme.OSDTrackBackground, theme.OSDForegroundMuted)
	for _, percent := range []int{60, 150} {
		buffer := make([]byte, theme.OSDWidth*theme.OSDHeight*4)
		Draw(buffer, theme.OSDWidth, theme.OSDHeight, theme.OSDWidth*4, 1, volumeLevel(percent, true), nil)
		b, g, r, a := pixel(buffer, theme.OSDWidth, theme.OSDTrackLeftInset+20, theme.OSDHeight/2)
		if got := (color.RGBA{R: r, G: g, B: b, A: a}); got != want {
			t.Fatalf("muted fill at %d%% = %v, want muted gray %v", percent, got, want)
		}
	}
}

// osdTestFaces loads the real semibold module face at 1x for label tests. A
// missing font skips instead of failing, matching the bar's text tests.
func osdTestFaces(t *testing.T) *render.FaceSet {
	t.Helper()
	return osdTestFacesAt(t, 1)
}

func osdTestFacesAt(t *testing.T, scale int32) *render.FaceSet {
	t.Helper()
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize*scale))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	icon, err := render.LoadFace(theme.NerdFontPattern, float64(theme.ModuleIconSize*scale))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	return &render.FaceSet{Primary: primary, Bold: bold, Icon: icon}
}

// labelDiffBounds returns the full-buffer horizontal ink span introduced by
// drawing the percentage label at or after startX (comparing against a
// track-only render so any clipping past the right inset or overlap into the
// track is caught while the left source icon is ignored).
func labelDiffBounds(withLabel, trackOnly []byte, width, height, startX int32) (minX, maxX int32, found bool) {
	for y := int32(0); y < height; y++ {
		for x := startX; x < width; x++ {
			offset := (y*width + x) * 4
			if withLabel[offset] == trackOnly[offset] &&
				withLabel[offset+1] == trackOnly[offset+1] &&
				withLabel[offset+2] == trackOnly[offset+2] &&
				withLabel[offset+3] == trackOnly[offset+3] {
				continue
			}
			if !found || x < minX {
				minX = x
			}
			if !found || x > maxX {
				maxX = x
			}
			found = true
		}
	}
	return minX, maxX, found
}

func hasColour(pixels []byte, width, height, x0, x1 int32, want color.RGBA) bool {
	for y := int32(0); y < height; y++ {
		for x := x0; x < x1; x++ {
			b, g, r, a := pixel(pixels, width, x, y)
			if r == want.R && g == want.G && b == want.B && a == want.A {
				return true
			}
		}
	}
	return false
}

// blendOver is the source-over result of fg at its alpha on an opaque bg.
func blendOver(bg, fg color.RGBA) color.RGBA {
	sa := uint32(fg.A)
	inv := 255 - sa
	return color.RGBA{
		R: byte((uint32(fg.R)*sa + uint32(bg.R)*inv) / 255),
		G: byte((uint32(fg.G)*sa + uint32(bg.G)*inv) / 255),
		B: byte((uint32(fg.B)*sa + uint32(bg.B)*inv) / 255),
		A: 0xff,
	}
}

func TestDrawShowsThePercentageLabelClearOfTheTrack(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		faces := osdTestFacesAt(t, scale)
		for _, level := range []int{5, 50, 100, 150, 200} {
			width, height := theme.OSDWidth*scale, theme.OSDHeight*scale
			buffer := make([]byte, width*height*4)
			trackOnly := make([]byte, width*height*4)
			Draw(buffer, width, height, width*4, scale, volumeLevel(level, false), faces)
			Draw(trackOnly, width, height, width*4, scale, volumeLevel(level, false), nil)

			trackRight := (theme.OSDTrackLeftInset + theme.OSDTrackWidth) * scale
			want := theme.OSDForeground
			barWant := theme.AccentForeground
			if level > 100 {
				want = theme.OSDAmplifiedForeground
				barWant = theme.OSDAmplifiedForeground
			}
			if !hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset*scale, want) {
				t.Fatalf("level %d scale %d: the right column has no label pixels", level, scale)
			}
			fillX := (theme.OSDTrackLeftInset + 2) * scale
			if b, g, r, a := pixel(buffer, width, fillX, height/2); b != barWant.B || g != barWant.G || r != barWant.R || a != 0xff {
				t.Fatalf("level %d scale %d: bar fill = %02x%02x%02x%02x, want %02x%02x%02x%02x",
					level, scale, b, g, r, a, barWant.B, barWant.G, barWant.R, barWant.A)
			}
			minX, maxX, found := labelDiffBounds(buffer, trackOnly, width, height, theme.OSDTrackLeftInset*scale)
			if !found {
				t.Fatalf("level %d scale %d: the label drew no ink", level, scale)
			}
			if minimum := trackRight + theme.OSDTrackTextGap*scale; minX < minimum {
				t.Fatalf("level %d scale %d: label left = %d, want at least %d clear of the track", level, scale, minX, minimum)
			}
			if limit := width - theme.OSDTrackInset*scale; maxX >= limit {
				t.Fatalf("level %d scale %d: label right = %d, want it inside %d", level, scale, maxX, limit)
			}
		}
	}
}

func TestDrawMutedPercentageUsesTheMutedTone(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	faces := osdTestFaces(t)
	width, height := theme.OSDWidth, theme.OSDHeight
	buffer := make([]byte, width*height*4)
	Draw(buffer, width, height, width*4, 1, volumeLevel(50, true), faces)

	trackRight := theme.OSDTrackLeftInset + theme.OSDTrackWidth
	if hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset, theme.OSDForeground) {
		t.Fatal("muted label used the full foreground tone")
	}
	if hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset, theme.AccentForeground) {
		t.Fatal("muted label used the sage accent tone")
	}
	want := blendOver(theme.OSDCapsuleBackground, theme.OSDForegroundMuted)
	if !hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset, want) {
		t.Fatal("muted label is missing its 0.4 alpha muted gray text pixels")
	}
}

func TestDrawAmplifiedLevelWarnsOnBarAndText(t *testing.T) {
	withSurfaceOpacity(t, theme.SurfaceOpacityOpaque)
	faces := osdTestFaces(t)
	width, height := theme.OSDWidth, theme.OSDHeight
	buffer := make([]byte, width*height*4)
	Draw(buffer, width, height, width*4, 1, volumeLevel(120, false), faces)

	// The bar fills the whole track above 100 %, in the red danger tone.
	if theme.OSDAmplifiedForeground != theme.DangerForeground {
		t.Fatalf("OSDAmplifiedForeground = %v, want DangerForeground %v", theme.OSDAmplifiedForeground, theme.DangerForeground)
	}
	fillX := theme.OSDTrackLeftInset + 30
	if b, g, r, a := pixel(buffer, width, fillX, height/2); b != theme.DangerForeground.B ||
		g != theme.DangerForeground.G || r != theme.DangerForeground.R || a != 0xff {
		t.Fatalf("amplified fill = %02x%02x%02x%02x, want %02x%02x%02x%02x",
			b, g, r, a, theme.DangerForeground.B, theme.DangerForeground.G, theme.DangerForeground.R, theme.DangerForeground.A)
	}
	trackRight := theme.OSDTrackLeftInset + theme.OSDTrackWidth
	if !hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset, theme.DangerForeground) {
		t.Fatal("amplified label is not in the red danger tone")
	}
	if hasColour(buffer, width, height, trackRight+1, width-theme.OSDTrackInset, theme.OSDForeground) {
		t.Fatal("amplified label kept the normal foreground tone")
	}
}

func TestDrawAmplifiedTrackNeverOverflows(t *testing.T) {
	width, height := theme.OSDWidth, theme.OSDHeight
	buffer := make([]byte, width*height*4)
	Draw(buffer, width, height, width*4, 1, volumeLevel(200, false), nil)
	trackRight := theme.OSDTrackLeftInset + theme.OSDTrackWidth
	if b, g, r, _ := pixel(buffer, width, trackRight-1, height/2); b != theme.OSDAmplifiedForeground.B ||
		g != theme.OSDAmplifiedForeground.G || r != theme.OSDAmplifiedForeground.R {
		t.Fatalf("track end = %02x%02x%02x, want the fill", b, g, r)
	}
	if b, g, r, _ := pixel(buffer, width, trackRight, height/2); b != theme.OSDCapsuleBackground.B ||
		g != theme.OSDCapsuleBackground.G || r != theme.OSDCapsuleBackground.R {
		t.Fatalf("pixel past the track = %02x%02x%02x, want the capsule background", b, g, r)
	}
}

func TestTriggerKeepsAmplifiedLevelsAndClampsTheEnds(t *testing.T) {
	var trigger Trigger
	if _, show := trigger.Apply(volumeLevel(0, false), true); show {
		t.Fatal("startup baseline was shown")
	}
	for _, want := range []int{105, 120, 115} {
		level, show := trigger.Apply(volumeLevel(want, false), true)
		if !show || level.Percent != want || level.Source != SourceVolume {
			t.Fatalf("Apply(%d) = %+v, show %v; want the real amplified percent", want, level, show)
		}
	}
	if level, show := trigger.Apply(volumeLevel(-8, false), true); !show || level.Percent != 0 {
		t.Fatalf("negative level = %+v, show %v; want 0", level, show)
	}
	if level, show := trigger.Apply(volumeLevel(240, false), true); !show || level.Percent != 200 {
		t.Fatalf("over-amplified level = %+v, show %v; want 200", level, show)
	}
}

func TestDrawScalesBuffer(t *testing.T) {
	// An explicit borderRadius exercises the scaled corner path; the default
	// capsule is sharp.
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	width, height := theme.OSDWidth*2, theme.OSDHeight*2
	buffer := make([]byte, width*height*4)
	Draw(buffer, width, height, width*4, 2, volumeLevel(100, false), nil)
	if _, _, _, a := pixel(buffer, width, 0, 0); a != 0 {
		t.Fatalf("2x capsule corner alpha = %d, want 0", a)
	}
	// The radius scales with the output: 16 physical px at 2x, so the top edge
	// is straight by x=30.
	if _, _, _, a := pixel(buffer, width, 30, 2); a != 0xff {
		t.Fatalf("2x capsule top edge alpha at 30,2 = %d, want 0xff", a)
	}
	if b, g, r, a := pixel(buffer, width, 300, 54); b != theme.AccentForeground.B || g != theme.AccentForeground.G || r != theme.AccentForeground.R || a != 0xff {
		t.Fatalf("2x fill = %02x%02x%02x%02x, want the sage accent", b, g, r, a)
	}
}

func TestTriggerSuppressesFirstSameAndUnavailable(t *testing.T) {
	var trigger Trigger
	if _, show := trigger.Apply(volumeLevel(50, false), true); show {
		t.Fatal("first valid snapshot was shown")
	}
	if _, show := trigger.Apply(volumeLevel(50, false), true); show {
		t.Fatal("same value was shown")
	}
	if _, show := trigger.Apply(volumeLevel(50, false), false); show {
		t.Fatal("an unavailable snapshot was shown")
	}
	level, show := trigger.Apply(volumeLevel(60, false), true)
	if !show || level.Percent != 60 || level.Muted {
		t.Fatalf("percent change = %+v, show %v; want 60, true", level, show)
	}
	level, show = trigger.Apply(volumeLevel(60, true), true)
	if !show || !level.Muted {
		t.Fatalf("mute change = %+v, show %v; want muted, true", level, show)
	}
	level, show = trigger.Apply(volumeLevel(150, true), true)
	if !show || level.Percent != 150 {
		t.Fatalf("amplified level = %+v, show %v; want 150, true", level, show)
	}
}

// The main loop applies the snapshot on the Updates event before scheduling the
// coalesced follow-up, so a real change returns the level to show on that same
// call with no timer in between.
func TestTriggerReturnsFirstRealChangeImmediately(t *testing.T) {
	var trigger Trigger
	if _, show := trigger.Apply(volumeLevel(40, false), true); show {
		t.Fatal("startup baseline was shown")
	}
	level, show := trigger.Apply(volumeLevel(45, false), true)
	if !show || level.Percent != 45 || level.Muted || level.Source != SourceVolume {
		t.Fatalf("first real change = %+v, show %v; want 45 unmuted volume, true", level, show)
	}
}

func TestBurstCoalescesToLatestSchedule(t *testing.T) {
	clock := &fakeClock{}
	burst := NewBurst(theme.OSDCoalesceDelay)
	burst.afterFunc = clock.afterFunc
	if burst.delay != 16*time.Millisecond {
		t.Fatalf("coalesce delay = %s, want one frame (16 ms)", burst.delay)
	}

	calls := 0
	burst.Schedule(func() { calls++ })
	burst.Schedule(func() { calls++ })
	if len(clock.timers) != 2 {
		t.Fatalf("timers = %d, want 2", len(clock.timers))
	}
	if !clock.timers[0].stopped {
		t.Fatal("first burst timer was not stopped")
	}
	clock.timers[0].fire()
	if calls != 0 {
		t.Fatalf("a superseded burst ran: %d calls", calls)
	}
	clock.timers[1].fire()
	if calls != 1 {
		t.Fatalf("latest burst calls = %d, want 1", calls)
	}

	burst.Schedule(func() { calls++ })
	burst.Stop()
	clock.last().fire()
	if calls != 1 {
		t.Fatalf("a stopped burst ran: %d calls", calls)
	}
}

func TestGroupShowsTwoTargetsTogether(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })

	first := &wl.Output{}
	second := &wl.Output{}
	targets := []Target{
		{Output: first, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}},
		{Output: second, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}},
	}
	group.Show(targets, volumeLevel(40, false))
	if len(factory.surfaces) != 2 {
		t.Fatalf("surfaces = %d, want both targets", len(factory.surfaces))
	}
	for i, surface := range factory.surfaces {
		if surface.shown != 1 || surface.level != volumeLevel(40, false) {
			t.Fatalf("surface %d = %+v, want one show at 40", i, surface)
		}
	}
	group.Show(targets, volumeLevel(70, true))
	for i, surface := range factory.surfaces {
		if surface.shown != 2 || surface.level != volumeLevel(70, true) {
			t.Fatalf("surface %d = %+v, want two shows ending muted at 70", i, surface)
		}
		if surface.hides != 0 {
			t.Fatalf("surface %d was hidden by an in-place update", i)
		}
	}
	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("auto-hide posts = %d, want 1", hidden)
	}
}

func TestGroupRemoveUnknownOutputKeepsTheCapsule(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })

	output := &wl.Output{}
	group.Show([]Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(30, false))
	group.Remove(&wl.Output{})
	if len(factory.surfaces) != 1 || factory.surfaces[0].destroys != 0 {
		t.Fatalf("removing an unknown output touched the capsule: %+v", factory.surfaces)
	}
	if !group.visible {
		t.Fatal("removing an unknown output hid the capsule")
	}
	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("auto-hide posts = %d, want the live timer to survive", hidden)
	}
}

func TestGroupSetOnHideAfterShow(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc

	group.Show([]Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(30, false))
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })
	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("a callback set after Show saw %d hides, want 1", hidden)
	}
}

func TestGroupClearsTheFailureAfterASuccessfulShow(t *testing.T) {
	factory := &fakeFactory{err: errors.New("no buffer")}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	target := []Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	group.Show(target, volumeLevel(20, false))
	if group.lastFailure == "" {
		t.Fatal("a failed show did not record the failure")
	}
	factory.err = nil
	group.Show(target, volumeLevel(20, false))
	if group.lastFailure != "" {
		t.Fatalf("a successful show left lastFailure = %q", group.lastFailure)
	}
}

func TestGroupShowDrawsAndHideReleases(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc

	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })
	output := &wl.Output{}
	group.Show([]Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(42, true))

	if len(factory.surfaces) != 1 {
		t.Fatalf("surfaces = %d, want 1", len(factory.surfaces))
	}
	surface := factory.surfaces[0]
	if surface.shown != 1 || surface.level != volumeLevel(42, true) {
		t.Fatalf("surface = %+v, want one muted show at 42", surface)
	}
	if factory.levels[0] != volumeLevel(42, true) {
		t.Fatalf("factory seed = %+v, want volume 42 muted", factory.levels[0])
	}
	if !group.visible {
		t.Fatal("group is not visible after Show")
	}
	if len(clock.timers) != 1 || clock.timers[0].duration != theme.OSDHideDelay {
		t.Fatalf("timer = %+v, want one %s timer", clock.timers, theme.OSDHideDelay)
	}

	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("auto-hide posts = %d, want 1", hidden)
	}

	group.Hide()
	if surface.hides != 1 {
		t.Fatalf("hide calls = %d, want 1", surface.hides)
	}
	if !clock.last().stopped {
		t.Fatal("hide did not stop the timer")
	}
	if group.visible {
		t.Fatal("group is still visible after Hide")
	}
}

func TestGroupTimerResetsAndIgnoresTheOldCallback(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })

	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	group.Show(target, volumeLevel(10, false))
	first := clock.last()
	group.Show(target, volumeLevel(20, false))
	if !first.stopped {
		t.Fatal("the first timer was not stopped on a second change")
	}
	if len(factory.surfaces) != 1 || factory.surfaces[0].shown != 2 || factory.surfaces[0].level != volumeLevel(20, false) {
		t.Fatalf("surface = %+v, want one surface shown twice at 20", factory.surfaces)
	}

	first.fire()
	if hidden != 0 {
		t.Fatalf("the superseded timer posted %d hides", hidden)
	}
	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("the latest timer posted %d hides, want 1", hidden)
	}
}

func TestGroupUpdatesVisibleCapsuleInPlace(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })

	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	group.Show(target, volumeLevel(30, false))
	firstTimer := clock.last()

	// A second volume step inside the window must redraw the same surface
	// and restart the timer, not hide and recreate it.
	group.Show(target, volumeLevel(60, false))
	if !firstTimer.stopped {
		t.Fatal("the first timer was not stopped by a later volume change")
	}
	if len(factory.surfaces) != 1 {
		t.Fatalf("surfaces = %d, want the one capsule updated in place", len(factory.surfaces))
	}
	surface := factory.surfaces[0]
	if surface.shown != 2 || surface.level != volumeLevel(60, false) {
		t.Fatalf("surface = %+v, want two shows ending at 60 unmuted", surface)
	}
	if surface.hides != 0 || surface.destroys != 0 {
		t.Fatalf("visible update hid or recreated the capsule: %+v", surface)
	}

	// A mute toggle at the same percent is a new value and must redraw too.
	secondTimer := clock.last()
	group.Show(target, volumeLevel(60, true))
	if !secondTimer.stopped {
		t.Fatal("the second timer was not stopped by the mute change")
	}
	if surface.shown != 3 || surface.level != volumeLevel(60, true) {
		t.Fatalf("surface = %+v, want three shows ending muted at 60", surface)
	}
	if surface.hides != 0 || len(factory.surfaces) != 1 {
		t.Fatalf("mute toggle hid or recreated the capsule: %+v", surface)
	}

	clock.last().fire()
	if hidden != 1 {
		t.Fatalf("auto-hide posts = %d, want 1 after the last change", hidden)
	}
}

func TestGroupHideIfCurrentRejectsAStaleWindow(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc

	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	group.Show(target, volumeLevel(10, false))
	stale := group.sequence.Load()
	group.Show(target, volumeLevel(20, false))
	group.HideIfCurrent(stale)
	if !group.visible {
		t.Fatal("a stale auto-hide hid the newer capsule")
	}
	group.HideIfCurrent(group.sequence.Load())
	if group.visible {
		t.Fatal("the current auto-hide did not hide the capsule")
	}
}

func TestGroupFocusMoveHidesTheOldOutput(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarTop, 0))
	group.afterFunc = clock.afterFunc

	first := &wl.Output{}
	second := &wl.Output{}
	group.Show([]Target{{Output: first, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(20, false))
	group.Show([]Target{{Output: second, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(30, false))
	if factory.surfaces[0].hides != 1 {
		t.Fatalf("old output hides = %d, want 1", factory.surfaces[0].hides)
	}
	if factory.surfaces[1].shown != 1 || factory.surfaces[1].level != volumeLevel(30, false) {
		t.Fatalf("new surface = %+v, want one show at 30", factory.surfaces[1])
	}
}

func TestGroupRemoveDestroysAndStops(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	hidden := 0
	group.SetOnHide(func(uint64) { hidden++ })

	output := &wl.Output{}
	group.Show([]Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(50, false))
	group.Remove(output)
	if factory.surfaces[0].destroys != 1 {
		t.Fatalf("destroy calls = %d, want 1", factory.surfaces[0].destroys)
	}
	if group.visible {
		t.Fatal("group is visible after its only output was removed")
	}
	clock.last().fire()
	if hidden != 0 {
		t.Fatalf("removal left a live timer: %d hides", hidden)
	}
	group.Remove(output)
	if factory.surfaces[0].destroys != 1 {
		t.Fatalf("a second Remove destroyed twice: %d", factory.surfaces[0].destroys)
	}
}

func TestGroupPlacementRecreatesAVisibleCapsule(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{}
	bottom := overlayPlacement(theme.BarBottom, 0)
	group := NewGroup(factory.make, bottom)
	group.afterFunc = clock.afterFunc

	output := &wl.Output{}
	brightness := Level{Percent: 60, Source: SourceBrightness}
	group.Show([]Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, brightness)
	old := factory.surfaces[0]

	top := overlayPlacement(theme.BarTop, 0)
	group.SetPlacement(top)
	if old.destroys != 1 {
		t.Fatalf("old surface destroys = %d, want 1", old.destroys)
	}
	if len(factory.surfaces) != 2 || len(factory.placements) != 2 || factory.placements[1] != top {
		t.Fatalf("factory placements = %+v, want bottom then top", factory.placements)
	}
	if factory.surfaces[1].shown != 1 || factory.surfaces[1].level != brightness || factory.levels[1] != brightness {
		t.Fatalf("recreated surface = %+v factory seed = %+v, want one brightness show at 60", factory.surfaces[1], factory.levels[1])
	}
	if !group.visible {
		t.Fatal("group is not visible after reanchoring a visible OSD")
	}
}

func TestGroupPlacementKeepsAHiddenCapsuleHidden(t *testing.T) {
	factory := &fakeFactory{}
	bottom := overlayPlacement(theme.BarBottom, 0)
	group := NewGroup(factory.make, bottom)
	group.Show([]Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(60, false))
	group.Hide()
	group.SetPlacement(overlayPlacement(theme.BarTop, 0))
	if group.visible {
		t.Fatal("an edge change showed a hidden OSD")
	}
	if len(factory.surfaces) != 1 {
		t.Fatalf("factory created %d surfaces, want 1", len(factory.surfaces))
	}
}

func TestGroupFactoryFailureLeavesTheGroupHidden(t *testing.T) {
	clock := &fakeClock{}
	factory := &fakeFactory{err: errors.New("no buffer")}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.afterFunc = clock.afterFunc
	group.Show([]Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(20, false))
	if group.visible {
		t.Fatal("a failed surface left the group visible")
	}
	if len(clock.timers) != 0 {
		t.Fatalf("a failed surface started %d timers", len(clock.timers))
	}
}

func TestGroupCloseDestroysEverySurface(t *testing.T) {
	factory := &fakeFactory{}
	group := NewGroup(factory.make, overlayPlacement(theme.BarBottom, 0))
	group.Show([]Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(20, false))
	group.Close()
	if factory.surfaces[0].destroys != 1 {
		t.Fatalf("destroy calls = %d, want 1", factory.surfaces[0].destroys)
	}
	group.Show([]Target{{Output: &wl.Output{}, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}, volumeLevel(30, false))
	if len(factory.surfaces) != 1 {
		t.Fatal("a closed group created another surface")
	}
}
