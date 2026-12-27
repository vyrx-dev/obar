package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func mediaTestMenu(items []Item) *Menu {
	m := &Menu{
		cardWidth:  theme.MediaMenuWidth,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      1,
		placement: theme.BarPlacement{
			Position: theme.BarTop,
			Height:   theme.BarHeight,
		},
		items: items,
		open:  true,
	}
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.progress.Store(1000)
	m.publishDrawStateLocked()
	return m
}

func mediaTransportItem() Item {
	return Item{
		ID:          mediaTransportIDTest,
		Transport:   true,
		PreviousID:  "media:previous",
		PlayPauseID: "media:playpause",
		NextID:      "media:next",
		Height:      theme.MediaMenuTransportRow,
	}
}

func mediaProgressItem() Item {
	return Item{
		ID:            "media:progress",
		Progress:      true,
		Seekable:      true,
		Level:         20,
		Trailing:      "0:30",
		ProgressTotal: "2:30",
		Height:        theme.MediaMenuProgressRow,
	}
}

const mediaTransportIDTest = "media:transport"

func TestMediaCardFiveRowHeightAndWidth(t *testing.T) {
	items := []Item{
		{ID: "media:gap:top", Spacer: true, Height: theme.MediaMenuTopPadding},
		{ID: "media:title", Track: true, Height: theme.MediaTrackRow},
		{ID: "media:progress", Progress: true, Height: theme.MediaMenuProgressRow},
		{ID: "media:transport", Transport: true, Height: theme.MediaMenuTransportRow},
		{ID: "media:gap:bottom", Spacer: true, Height: theme.MediaMenuBottomPadding},
	}
	m := mediaTestMenu(items)
	if m.height != 149 {
		t.Fatalf("media card height = %d, want 149 (1 + 12 + 64 + 28 + 36 + 8)", m.height)
	}
	if m.cardWidth != 360 {
		t.Fatalf("media card width = %d, want 360", m.cardWidth)
	}
}

func TestTransportClusterBoxesAreTheOnlyHits(t *testing.T) {
	m := mediaTestMenu([]Item{mediaTransportItem()})
	left, box, gap := transportCluster(theme.MediaMenuWidth)
	boxTop := int32(1 + mediaTransportTopOffset)

	tests := []struct {
		name string
		x    int32
		want string
	}{
		{"previous box", left + 6, "media:previous"},
		{"play/pause box", left + box + gap + 6, "media:playpause"},
		{"next box", left + 2*(box+gap) + 6, "media:next"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item, ok := m.itemAtLocked(test.x, boxTop+6)
			if !ok || item.ID != test.want || !item.KeepOpen || !item.Transport {
				t.Fatalf("itemAtLocked(%d) = %+v (ok=%v), want %s", test.x, item, ok, test.want)
			}
		})
	}

	for _, x := range []int32{left - 1, left + box + gap/2, left + 3*box + 2*gap + 1} {
		if _, ok := m.itemAtLocked(x, boxTop+6); ok {
			t.Fatalf("gap at x=%d accepted a click", x)
		}
	}
	if _, ok := m.itemAtLocked(left+6, 1); ok {
		t.Fatal("the space above the transport cluster accepted a click")
	}
}

func TestTransportRowHasNoHoverFill(t *testing.T) {
	m := mediaTestMenu([]Item{mediaTransportItem()})
	if index := m.hoverIndexAtLocked(theme.MediaMenuWidth/2, 20); index != -1 {
		t.Fatalf("transport hover index = %d, want no row fill", index)
	}
	// The box itself still reports its own hover.
	left, box, _ := transportCluster(theme.MediaMenuWidth)
	if got := m.transportHoverAtLocked(left+box/2, 20); got != 0 {
		t.Fatalf("transport hover box = %d, want 0", got)
	}
}

func TestProgressRowSeeksOnReleaseOnly(t *testing.T) {
	m := mediaTestMenu([]Item{mediaProgressItem()})
	var seeks []int
	m.SetSeekHandler(func(id string, percent int) {
		if id != "media:progress" {
			t.Fatalf("seek handler id = %q", id)
		}
		seeks = append(seeks, percent)
	})

	left, width := progressTrack(theme.MediaMenuWidth)
	trackY := int32(1 + mediaProgressCaptionTop + 13 + 3 + 2)
	m.handleClick(left+width/5, trackY, wl.BtnLeft, 1)
	if !m.seekDrag || len(seeks) != 0 {
		t.Fatalf("press: drag=%v seeks=%v, want a drag and no call", m.seekDrag, seeks)
	}
	if preview := m.seekDraw.Load(); preview == nil || preview.percent != 20 {
		t.Fatalf("press preview = %+v, want 20", preview)
	}

	m.handleLevelDrag(left+width/2, trackY, 1)
	if preview := m.seekDraw.Load(); preview == nil || preview.percent != 50 {
		t.Fatalf("drag preview = %+v, want 50", preview)
	}
	if len(seeks) != 0 {
		t.Fatalf("drag already sought: %v", seeks)
	}

	m.handleLevelRelease(left+width*4/5, trackY, wl.BtnLeft, 1)
	if len(seeks) != 1 || seeks[0] != 80 {
		t.Fatalf("release seeks = %v, want [80]", seeks)
	}
	if m.seekDrag || !m.seekHold {
		t.Fatalf("release: drag=%v hold=%v, want hold only", m.seekDrag, m.seekHold)
	}
	if preview := m.seekDraw.Load(); preview == nil || preview.percent != 80 {
		t.Fatalf("release preview = %+v, want 80 held", preview)
	}

	m.SetItems(Header{}, []Item{mediaProgressItem()})
	if m.seekHold || m.seekDraw.Load() != nil {
		t.Fatal("a refresh did not release the held seek preview")
	}
}

func TestProgressRowWithoutLengthIsNotClickable(t *testing.T) {
	item := mediaProgressItem()
	item.Seekable = false
	item.ProgressTotal = ""
	m := mediaTestMenu([]Item{item})
	if _, ok := m.itemAtLocked(theme.MediaMenuWidth/2, 20); ok {
		t.Fatal("a lengthless progress row accepted a click")
	}
}

func TestProgressClickIsSilentUntilRelease(t *testing.T) {
	m := mediaTestMenu([]Item{mediaProgressItem()})
	m.SetSeekHandler(func(string, int) { t.Fatal("a press must not seek") })
	m.handleClick(theme.MediaMenuWidth/2, 28, wl.BtnLeft, 1)
	m.handleLevelCancel(1)
	if m.seekDrag || m.seekHold || m.seekDraw.Load() != nil {
		t.Fatalf("cancel left drag=%v hold=%v preview=%+v", m.seekDrag, m.seekHold, m.seekDraw.Load())
	}
}

func TestProgressFromXClamps(t *testing.T) {
	left, width := progressTrack(theme.MediaMenuWidth)
	if got := progressFromX(left-20, theme.MediaMenuWidth); got != 0 {
		t.Fatalf("left of the track = %d, want 0", got)
	}
	if got := progressFromX(left+width+20, theme.MediaMenuWidth); got != 100 {
		t.Fatalf("right of the track = %d, want 100", got)
	}
	if got := progressFromX(left+width/2, theme.MediaMenuWidth); got != 50 {
		t.Fatalf("middle = %d, want 50", got)
	}
}

func TestTrackCornerButtonIsTheOnlyExtraHit(t *testing.T) {
	item := Item{
		ID:         "media:title",
		Track:      true,
		Label:      "track",
		CornerID:   "media:players",
		CornerIcon: '\U000F02CB',
		Height:     theme.MediaTrackRow,
	}
	m := mediaTestMenu([]Item{item})
	left, size := cornerButton(theme.MediaMenuWidth)

	got, ok := m.itemAtLocked(left+size/2, size/2)
	if !ok || got.ID != "media:players" || !got.Corner || !got.KeepOpen {
		t.Fatalf("corner hit = %+v (ok=%v)", got, ok)
	}
	if !m.cornerHoverAtLocked(left+size/2, size/2) {
		t.Fatal("corner hover was not reported")
	}
	if m.cornerHoverAtLocked(left-1, size/2) {
		t.Fatal("the corner hover leaked outside the button")
	}
	if _, ok := m.itemAtLocked(left+size/2, size+2); ok {
		t.Fatal("the corner button accepted a click below its box")
	}
	if _, ok := m.itemAtLocked(theme.MediaMenuWidth/2, 20); ok {
		t.Fatal("the track text accepted a click")
	}
}

func TestCenteredLeftSettlesInTheMiddle(t *testing.T) {
	if got := centeredLeft(1920, theme.MediaMenuWidth); got != 780 {
		t.Fatalf("centeredLeft(1920, %d) = %d, want 780", theme.MediaMenuWidth, got)
	}
	if got := centeredLeft(300, theme.MediaMenuWidth); got != 0 {
		t.Fatalf("narrow output = %d, want a 0 clamp", got)
	}
	m := &Menu{cardWidth: theme.MediaMenuWidth, anchor: AnchorCenter}
	if got := m.settledLeft(1920); got != 780 {
		t.Fatalf("settledLeft() = %d, want the centred 780", got)
	}
}

func TestTransportFiresOnlyWhenReleasedInTheSameBox(t *testing.T) {
	m := mediaTestMenu([]Item{mediaTransportItem()})
	var chosen []string
	m.onSelect = func(item Item) { chosen = append(chosen, item.ID) }

	left, box, gap := transportCluster(theme.MediaMenuWidth)
	boxY := int32(1 + mediaTransportTopOffset + 6)
	playX := left + box + gap + box/2

	m.handleClick(playX, boxY, wl.BtnLeft, 1)
	if m.transportPress != 1 {
		t.Fatalf("press box = %d, want the play/pause box", m.transportPress)
	}
	// Release in the gap between boxes: the action must not fire.
	m.handleLevelRelease(left+box+gap/2, boxY, wl.BtnLeft, 1)
	if len(chosen) != 0 {
		t.Fatalf("release outside the box fired %v", chosen)
	}

	m.handleClick(playX, boxY, wl.BtnLeft, 2)
	m.handleLevelRelease(playX, boxY, wl.BtnLeft, 2)
	if len(chosen) != 1 || chosen[0] != "media:playpause" {
		t.Fatalf("release inside the box fired %v", chosen)
	}
}

func mediaTestFacesAtScale(t *testing.T, scale int32) *render.FaceSet {
	t.Helper()
	s := float64(scale)
	load := func(pattern string, size float64) *render.Face {
		face, err := render.LoadFace(pattern, size)
		if err != nil {
			t.Skipf("font %q unavailable: %v", pattern, err)
		}
		return face
	}
	return &render.FaceSet{
		Primary:  load(theme.WorkspaceFontPattern, float64(theme.FontSize)*s),
		Bold:     load(theme.ModuleFontPattern, float64(theme.FontSize)*s),
		Fallback: load(theme.NerdFontPattern, float64(theme.FontSize)*s),
		Title:    load(theme.ModuleFontPattern, 13*s),
		Small:    load(theme.WorkspaceFontPattern, 11*s),
		Tiny:     load(theme.WorkspaceFontPattern, 10*s),
		Large:    load(theme.NerdFontPattern, 18*s),
	}
}

func TestMediaCardHiDPIDrawAndHitTest(t *testing.T) {
	const scale int32 = 2
	faces := mediaTestFacesAtScale(t, scale)
	items := []Item{
		{ID: "media:gap:top", Spacer: true, Height: theme.MediaMenuTopPadding},
		{
			ID:         "media:title",
			Track:      true,
			Label:      "in the pool",
			Detail:     "kensuke ushio",
			Album:      "the pool",
			ArtSize:    theme.MediaArtSize,
			CornerID:   "media:players",
			CornerIcon: '\U000F02CB',
			Height:     theme.MediaTrackRow,
			Static:     true,
		},
		mediaProgressItem(),
		{
			ID:            mediaTransportIDTest,
			Transport:     true,
			PreviousIcon:  '\U000F04AE',
			PlayPauseIcon: '\U000F040A',
			NextIcon:      '\U000F04AD',
			PreviousID:    "media:previous",
			PlayPauseID:   "media:playpause",
			NextID:        "media:next",
			Height:        theme.MediaMenuTransportRow,
		},
		{ID: "media:gap:bottom", Spacer: true, Height: theme.MediaMenuBottomPadding},
	}

	m := &Menu{
		cardWidth:  theme.MediaMenuWidth,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		scale:      scale,
		faces:      faces,
		background: theme.MenuBackground,
		placement:  theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight},
		items:      items,
		open:       true,
	}
	m.height = m.clampedCardHeightLocked(Header{}, items)
	if m.height != 149 {
		t.Fatalf("2x logical media card height = %d, want 149", m.height)
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	m.publishDrawStateLocked()

	w := theme.MediaMenuWidth * scale
	h := m.height * scale
	pix := make([]byte, w*h*4)
	m.draw(pix, w, h, w*4, scale)

	// Verify ink rendered inside track, progress, and transport bands at 2x scale.
	hasInk := func(y0, y1 int32) bool {
		bg := theme.WithSurfaceOpacity(theme.MenuBackground)
		for y := y0 * scale; y < y1*scale; y++ {
			for x := int32(theme.MenuTextIndent) * scale; x < (theme.MediaMenuWidth-theme.MenuTextIndent)*scale; x++ {
				off := (y*w + x) * 4
				if pix[off] != bg.B || pix[off+1] != bg.G || pix[off+2] != bg.R {
					return true
				}
			}
		}
		return false
	}
	trackTop := theme.MenuBorderWidth + theme.MediaMenuTopPadding
	progressTop := trackTop + theme.MediaTrackRow
	transportTop := progressTop + theme.MediaMenuProgressRow
	if !hasInk(trackTop, trackTop+theme.MediaTrackRow) {
		t.Fatal("2x media track row drew no ink")
	}
	if !hasInk(progressTop, progressTop+theme.MediaMenuProgressRow) {
		t.Fatal("2x media progress row drew no ink")
	}
	if !hasInk(transportTop, transportTop+theme.MediaMenuTransportRow) {
		t.Fatal("2x media transport row drew no ink")
	}

	// Verify logical hit targets align at 2x scale.
	cornerX, cornerSize := cornerButton(theme.MediaMenuWidth)
	if got, ok := m.itemAtLocked(cornerX+cornerSize/2, trackTop+cornerSize/2); !ok || got.ID != "media:players" {
		t.Fatalf("2x corner hit = %+v (ok=%v), want media:players", got, ok)
	}
	tLeft, tBox, tGap := transportCluster(theme.MediaMenuWidth)
	playX := tLeft + tBox + tGap + tBox/2
	playY := transportTop + mediaTransportTopOffset + tBox/2
	if got, ok := m.itemAtLocked(playX, playY); !ok || got.ID != "media:playpause" {
		t.Fatalf("2x transport hit = %+v (ok=%v), want media:playpause", got, ok)
	}
}
