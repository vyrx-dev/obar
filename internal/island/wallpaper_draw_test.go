package island

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func makeWallpaperTestPreview(scale int32) *WallpaperPreview {
	if scale < 1 {
		scale = 1
	}
	makeView := func(w, h int, col color.NRGBA) *image.NRGBA {
		view := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				off := y*view.Stride + x*4
				view.Pix[off] = col.R
				view.Pix[off+1] = col.G
				view.Pix[off+2] = col.B
				view.Pix[off+3] = 0xff
			}
		}
		return view
	}
	return &WallpaperPreview{
		Large: makeView(int(theme.IslandWallpaperFocalWidth*scale), int(theme.IslandWallpaperFocalHeight*scale), color.NRGBA{R: 0x90, G: 0x50, B: 0x30, A: 0xff}),
		Small: makeView(int(theme.IslandWallpaperSideWidth*scale), int(theme.IslandWallpaperSideHeight*scale), color.NRGBA{R: 0x40, G: 0x80, B: 0x60, A: 0xff}),
	}
}

func wallpaperTestItems() []WallpaperItem {
	names := []string{"alpha.png", "bravo.jpg", "charlie.png", "delta.jpg", "echo.png"}
	items := make([]WallpaperItem, len(names))
	for i, name := range names {
		items[i] = WallpaperItem{Path: "/pictures/" + name, Name: name, Size: int64(100 + i), ModTime: int64(1000 + i)}
	}
	return items
}

func wallpaperSnapshotForTest(faces *render.FaceSet, scale int32, items []WallpaperItem, activePath string) wallpaperFrame {
	state := newWallpaperState(9)
	state.scanning = false
	state.setItems(items, activePath)
	state.updateCaptions(faces, scale, int32(theme.IslandWallpaperFocalWidth), int32(theme.IslandWallpaperSideWidth))
	preview := makeWallpaperTestPreview(scale)
	for i := range items {
		state.previews[wallPaperKeyFor(items[i], scale)] = preview
	}
	snap := state.snapshot(testBase, scale, false, "")
	snap.Visible = true
	return snap
}

func wallpaperTestFrame(scale int32, snap wallpaperFrame) Frame {
	target := targetPillForPanel(ModeExpanded, PanelWallpaper, 4, false, 0)
	return Frame{
		Mode:       ModeExpanded,
		Panel:      PanelWallpaper,
		Now:        testBase,
		Recording:  true,
		Media:      MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true},
		PillW:      target.w,
		PillH:      target.h,
		PillRadius: target.r,
		Wallpaper:  snap,
	}
}

func TestWallpaperLayoutExactGeometry(t *testing.T) {
	layout := layoutWallpaperPill(584)
	if layout.searchToggle != (floatRect{x: 16, y: 12, w: 32, h: 32}) {
		t.Fatalf("search toggle = %+v", layout.searchToggle)
	}
	if layout.searchField != (floatRect{x: 144, y: 12, w: 296, h: 32}) {
		t.Fatalf("search field = %+v", layout.searchField)
	}
	if layout.clearHit != (floatRect{x: 408, y: 14, w: 28, h: 28}) {
		t.Fatalf("clear hit = %+v", layout.clearHit)
	}
	if layout.carouselClip != (floatRect{x: 12, y: 54, w: 560, h: 150}) {
		t.Fatalf("carousel clip = %+v", layout.carouselClip)
	}
	wantCards := []struct {
		slot       int
		x, y, w, h float64
		r          float64
	}{
		{-2, -84, 82, 128, 72, 8},
		{-1, 56, 82, 128, 72, 8},
		{0, 196, 64, 192, 108, 12},
		{1, 400, 82, 128, 72, 8},
		{2, 540, 82, 128, 72, 8},
	}
	for _, want := range wantCards {
		got := wallpaperSettledCard(layout, want.slot)
		if math.Abs(got.rect.x-want.x) > 1e-9 || math.Abs(got.rect.y-want.y) > 1e-9 ||
			math.Abs(got.rect.w-want.w) > 1e-9 || math.Abs(got.rect.h-want.h) > 1e-9 ||
			math.Abs(got.radius-want.r) > 1e-9 {
			t.Fatalf("slot %d card = %+v r%.1f, want x%.0f y%.0f %.0fx%.0f r%.0f",
				want.slot, got.rect, got.radius, want.x, want.y, want.w, want.h, want.r)
		}
	}
	// Narrow output keeps the 484 px pill centred and clamps the field width.
	narrow := layoutWallpaperPill(484)
	if narrow.searchField.w != 296 || narrow.searchField.x != 94 {
		t.Fatalf("narrow search field = %+v", narrow.searchField)
	}
	tiny := layoutWallpaperPill(300)
	if tiny.searchField.w > 180 || tiny.searchField.w <= 0 {
		t.Fatalf("tiny search field width = %v, want <= 180", tiny.searchField.w)
	}
	if !layoutWallpaperPill(220).hideSides {
		t.Fatal("exceptionally narrow layout did not hide side cards")
	}
}

func TestWallpaperDrawHitRectsApplyBadgeAndClip(t *testing.T) {
	faces := testFaces(t, 1)
	items := wallpaperTestItems()
	snap := wallpaperSnapshotForTest(faces, 1, items, items[2].Path)
	frame := wallpaperTestFrame(1, snap)
	width, height := WideWidth, WideHeight
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	hits := Draw(pixels, width, height, stride, 1, frame, faces)
	if !hits.WallpaperMode || !hits.HasWallpaperSearch {
		t.Fatalf("wallpaper hits not published: %+v", hits)
	}
	if hits.HasTransport || hits.HasSeek || hits.HasRecording {
		t.Fatalf("wallpaper mode leaked media/recording hits: %+v", hits)
	}
	if hits.WallpaperSession != 9 || hits.WallpaperRevision != snap.Revision {
		t.Fatalf("hit session/rev = %d/%d, want 9/%d", hits.WallpaperSession, hits.WallpaperRevision, snap.Revision)
	}
	// Surface origin is (8,6) for the 600x228 wide tier.
	if got, want := hits.WallpaperToggle, (wl.InputRect{X: 8 + 16, Y: 6 + 12, Width: 32, Height: 32}); got != want {
		t.Fatalf("toggle hit = %+v, want %+v", got, want)
	}
	if got, want := hits.WallpaperField, (wl.InputRect{X: 8 + 144, Y: 6 + 12, Width: 296, Height: 32}); got != want {
		t.Fatalf("field hit = %+v, want %+v", got, want)
	}
	if got, want := hits.WallpaperClear, (wl.InputRect{X: 8 + 408, Y: 6 + 14, Width: 28, Height: 28}); got != want {
		t.Fatalf("clear hit = %+v, want %+v", got, want)
	}
	// Outer cards clip to the 560 px carousel clip; each retains only 32 px.
	outerLeft := hits.WallpaperCards[0]
	if outerLeft.X != 8+12 || outerLeft.Width != 32 || outerLeft.Y != 6+82 {
		t.Fatalf("outer left clipped hit = %+v", outerLeft)
	}
	outerRight := hits.WallpaperCards[4]
	if outerRight.X+outerRight.Width != 8+12+560 || outerRight.Width != 32 {
		t.Fatalf("outer right clipped hit = %+v", outerRight)
	}
	// Focal and side hits include the caption gap.
	focal := hits.WallpaperCards[2]
	if focal.X != 8+196 || focal.Y != 6+64 || focal.Width != 192 || focal.Height != 108+6+20 {
		t.Fatalf("focal card hit = %+v", focal)
	}
	if hits.WallpaperCardAt(focal.X+10, focal.Y+focal.Height-2) != 2 {
		t.Fatal("focal caption area not hit as focal card")
	}
	if hits.WallpaperCardAt(8+12-1, outerLeft.Y+10) != -1 {
		t.Fatal("clipped outer card exposed an invisible hit area")
	}
	// Hit target resolution.
	cx, cy := focal.X+focal.Width/2, focal.Y+focal.Height/2
	if hits.TargetAt(cx, cy) != HitWallpaperCard {
		t.Fatalf("focal centre target = %v", hits.TargetAt(cx, cy))
	}
	if hits.TargetAt(hits.WallpaperToggle.X+1, hits.WallpaperToggle.Y+1) != HitWallpaperToggle {
		t.Fatal("toggle target missing")
	}
	if hits.TargetAt(hits.WallpaperClear.X+1, hits.WallpaperClear.Y+1) != HitWallpaperClear {
		t.Fatal("clear target missing")
	}
	// Applied badge is drawn on the active path even when selection moves away.
	active := wallpaperSnapshotForTest(faces, 1, items, items[2].Path)
	if !active.Slots[0+wallpaperSlotRange].Active {
		t.Fatal("active path at selected focal slot not marked applied")
	}
	// Moving selection away keeps the badge on the previously applied file.
	state := newWallpaperState(9)
	state.setItems(items, items[2].Path)
	state.moveBy(1, testBase, false)
	away := state.snapshot(testBase, 1, false, "")
	if !away.Slots[-1+wallpaperSlotRange].Active || away.Slots[0+wallpaperSlotRange].Active {
		t.Fatalf("moved selection active flags wrong: slot -1=%v slot 0=%v",
			away.Slots[-1+wallpaperSlotRange].Active, away.Slots[0+wallpaperSlotRange].Active)
	}
	// Render with active badge vs none differs at the badge location.
	plain := wallpaperSnapshotForTest(faces, 1, items, "")
	framePlain := wallpaperTestFrame(1, plain)
	plainPixels := make([]byte, len(pixels))
	Draw(plainPixels, width, height, stride, 1, framePlain, faces)
	badgeX, badgeY := int32(8+196+192-16), int32(6+64+16)
	diff := 0
	for dy := int32(-4); dy <= 4; dy++ {
		for dx := int32(-4); dx <= 4; dx++ {
			off := int(badgeY+dy)*int(stride) + int(badgeX+dx)*4
			if pixels[off] != plainPixels[off] || pixels[off+1] != plainPixels[off+1] || pixels[off+2] != plainPixels[off+2] {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Fatal("applied badge did not render")
	}
}

func TestWallpaperDrawOpaqueDimAndScales(t *testing.T) {
	faces := testFaces(t, 2)
	items := wallpaperTestItems()
	snap := wallpaperSnapshotForTest(faces, 2, items, "")
	frame := wallpaperTestFrame(2, snap)
	width, height := WideWidth*2, WideHeight*2
	stride := width * 4
	prevOpacity := theme.SurfaceOpacity.Swap(uint32(theme.SurfaceOpacityOpaque))
	defer theme.SurfaceOpacity.Store(prevOpacity)
	opaque := make([]byte, int(stride*height))
	hits := Draw(opaque, width, height, stride, 2, frame, faces)
	if hits.Pill.Width != 584 || hits.Pill.Height != 216 {
		t.Fatalf("2x settled pill hit = %+v, want 584x216 logical", hits.Pill)
	}
	// Find an opaque pill background pixel away from controls/cards.
	bgOff := int((int(TopMargin)+2)*2)*int(stride) + int((WideWidth/2)*2)*4
	if opaque[bgOff+3] == 0 {
		t.Fatal("opaque pill background corner was not painted")
	}
	dim := make([]byte, len(opaque))
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	Draw(dim, width, height, stride, 2, frame, faces)
	if dim[bgOff+3] >= opaque[bgOff+3] {
		t.Fatalf("dim pill background alpha = %d, opaque = %d", dim[bgOff+3], opaque[bgOff+3])
	}
	// Thumbnail pixels stay opaque in dim mode.
	cardOff := int((6+64+54)*2)*int(stride) + int((8+196+96)*2)*4
	if dim[cardOff+3] != 0xff {
		t.Fatalf("dim mode faded thumbnail alpha = %d, want 255", dim[cardOff+3])
	}
	// Scale 3 geometry uses the same logical layout.
	faces3 := testFaces(t, 3)
	snap3 := wallpaperSnapshotForTest(faces3, 3, items, "")
	frame3 := wallpaperTestFrame(3, snap3)
	width3, height3 := WideWidth*3, WideHeight*3
	pixels3 := make([]byte, int(width3*4*height3))
	hits3 := Draw(pixels3, width3, height3, width3*4, 3, frame3, faces3)
	if hits3.Pill.Width != 584 || hits3.Pill.Height != 216 || !hits3.HasWallpaperSearch {
		t.Fatalf("3x wallpaper hits = %+v", hits3)
	}
}

func TestWallpaperImmediateRevealMorphAndNoEscapingPixels(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	defer theme.SurfaceOpacity.Store(prevOpacity)
	for _, scale := range []int32{1, 2} {
		for _, col := range []int{int(theme.SurfaceOpacityOpaque), int(theme.SurfaceOpacityDimmed)} {
			theme.SurfaceOpacity.Store(uint32(col))
			faces := testFaces(t, scale)
			items := wallpaperTestItems()
			snap := wallpaperSnapshotForTest(faces, scale, items, "")
			width, height := WideWidth*scale, WideHeight*scale
			stride := width * 4
			for _, ms := range []int{0, 16, 40, 80, 110, 180, 220} {
				now := testBase.Add(time.Duration(ms) * time.Millisecond)
				var geometry Geometry
				geometry.SetMode(ModeClock, testBase)
				geometry.SetTargetPanel(ModeExpanded, PanelWallpaper, 4, false, testBase)
				geometry.StepAt(now)
				frame := Frame{
					Mode:       ModeExpanded,
					Panel:      PanelWallpaper,
					Now:        now,
					Recording:  true,
					Media:      MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true},
					PillW:      geometry.W,
					PillH:      geometry.H,
					PillRadius: geometry.Radius,
					Wallpaper:  snap,
				}
				shell := frame
				shell.Wallpaper = wallpaperFrame{}
				wallPixels := make([]byte, int(stride*height))
				shellPixels := make([]byte, int(stride*height))
				hits := Draw(wallPixels, width, height, stride, scale, frame, faces)
				Draw(shellPixels, width, height, stride, scale, shell, faces)
				m := metricsFor(frame, width, scale)
				interior, ok := wallpaperInteriorClip(frame, m, width, height, scale)
				if !ok {
					// Earliest frames may have no interior only if the pill is tiny.
					t.Fatalf("scale %d ms %d: no interior clip", scale, ms)
				}
				// No content escapes the conservative rounded interior clip.
				outsideDiff := 0
				insideDiff := 0
				for y := int32(0); y < height; y++ {
					for x := int32(0); x < width; x++ {
						off := int(y)*int(stride) + int(x)*4
						diff := wallPixels[off] != shellPixels[off] || wallPixels[off+1] != shellPixels[off+1] ||
							wallPixels[off+2] != shellPixels[off+2] || wallPixels[off+3] != shellPixels[off+3]
						if !diff {
							continue
						}
						inside := x >= interior.X && x < interior.X+interior.Width && y >= interior.Y && y < interior.Y+interior.Height
						if inside {
							insideDiff++
						} else {
							outsideDiff++
						}
					}
				}
				if insideDiff == 0 {
					t.Fatalf("scale %d ms %d opaque=%d: early wallpaper content not painted", scale, ms, col)
				}
				if outsideDiff != 0 {
					t.Fatalf("scale %d ms %d opaque=%d: %d content pixels escaped interior clip", scale, ms, col, outsideDiff)
				}
				if ms < 220 {
					if hits.HasWallpaperSearch || hits.WallpaperCards[2].Width != 0 {
						t.Fatalf("scale %d ms %d: hits published before shell settled: %+v", scale, ms, hits)
					}
				} else {
					if !hits.HasWallpaperSearch || hits.WallpaperCards[2].Width == 0 {
						t.Fatalf("scale %d settled frame missing hits: %+v", scale, hits)
					}
				}
			}
		}
	}
}

func TestWallpaperCircularWrapAroundHits(t *testing.T) {
	faces := testFaces(t, 1)
	items := make([]WallpaperItem, 10)
	for i := range items {
		name := fmt.Sprintf("%02d.png", i)
		items[i] = WallpaperItem{Path: "/pictures/" + name, Name: name, Size: int64(i + 1), ModTime: int64(1000 + i)}
	}
	snap := wallpaperSnapshotForTest(faces, 1, items, items[0].Path)
	frame := wallpaperTestFrame(1, snap)
	width, height := WideWidth, WideHeight
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	hits := Draw(pixels, width, height, stride, 1, frame, faces)
	if !hits.HasWallpaperSearch || hits.WallpaperCards[0].Width == 0 || hits.WallpaperCards[4].Width == 0 {
		t.Fatalf("wrap-around hits missing: %+v", hits.WallpaperCards)
	}
	want := []string{
		items[8].Path, items[9].Path, items[0].Path, items[1].Path, items[2].Path,
	}
	for index, path := range want {
		if hits.WallpaperPaths[index] != path {
			t.Fatalf("card %d path = %q, want %q", index, hits.WallpaperPaths[index], path)
		}
	}
}

func TestWallpaperQuerySuffixAndBoundedErrorPill(t *testing.T) {
	measure := func(r rune) int32 { return 10 }
	if got := fitWallpaperQueryText(measure, "abcdef", 35, true); got != "…ef" {
		t.Fatalf("editing suffix fit = %q, want …ef", got)
	}
	if got := fitWallpaperQueryText(measure, "abcdef", 35, false); got != "ab…" {
		t.Fatalf("inactive prefix fit = %q, want ab…", got)
	}
	multi := "abécd"
	suffix := fitWallpaperQueryText(measure, multi, 35, true)
	if !utf8.ValidString(suffix) || !strings.HasPrefix(suffix, "…") {
		t.Fatalf("utf-8 suffix fit = %q", suffix)
	}
	fitted, width := fitWallpaperErrorMessage(measure, "abécd", 45)
	if fitted != "abé…" || !utf8.ValidString(fitted) || width > 45 {
		t.Fatalf("error fit = %q width %d", fitted, width)
	}
	// The error backdrop is a bounded contrasting pill inside the carousel clip.
	faces := testFaces(t, 1)
	items := wallpaperTestItems()
	snap := wallpaperSnapshotForTest(faces, 1, items, "")
	snap.ErrorText = strings.Repeat("错误信息", 40)
	frame := wallpaperTestFrame(1, snap)
	pwidth, pheight := WideWidth, WideHeight
	stride := pwidth * 4
	pixels := make([]byte, int(stride*pheight))
	hits := Draw(pixels, pwidth, pheight, stride, 1, frame, faces)
	if !hits.HasWallpaperSearch || hits.WallpaperCards[2].Width == 0 {
		t.Fatalf("error over cards hid hits: %+v", hits)
	}
	// At scale 1 the carousel clip starts at physical (20,60); the error pill
	// sits at the bottom inset with an opaque dark backdrop.
	pillX := int32(20 + 10)
	pillY := int32(60 + 150 - 26 - 10 + 13)
	off := int(pillY)*int(stride) + int(pillX+2)*4
	if pixels[off] != theme.MenuBackground.R || pixels[off+1] != theme.MenuBackground.G ||
		pixels[off+2] != theme.MenuBackground.B || pixels[off+3] != theme.MenuBackground.A {
		t.Fatalf("error pill backdrop pixel = %v, want %v", pixels[off:off+4], theme.MenuBackground)
	}
}

func TestWallpaperLoadingPlaceholdersAndErrorStates(t *testing.T) {
	faces := testFaces(t, 1)
	state := newWallpaperState(3)
	state.scanning = true
	loading := state.snapshot(testBase, 1, false, "")
	loading.Visible = true
	frame := wallpaperTestFrame(1, loading)
	width, height := WideWidth, WideHeight
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	hits := Draw(pixels, width, height, stride, 1, frame, faces)
	shell := frame
	shell.Wallpaper = wallpaperFrame{}
	shellPixels := make([]byte, len(pixels))
	Draw(shellPixels, width, height, stride, 1, shell, faces)
	if countDifferentPixels(pixels, shellPixels) == 0 {
		t.Fatal("loading state painted only the shell")
	}
	if !hits.HasWallpaperSearch {
		t.Fatal("loading state should keep the search row usable")
	}
	if hits.WallpaperCards[2].Width != 0 {
		t.Fatal("loading skeleton exposed a card hit")
	}
	// Zero-match result draws text without exposing card hits.
	state.scanning = false
	state.setItems(wallpaperTestItems(), "")
	state.setQuery("does-not-exist")
	empty := state.snapshot(testBase, 1, true, "")
	empty.Visible = true
	frame.Wallpaper = empty
	emptyPixels := make([]byte, len(pixels))
	hits = Draw(emptyPixels, width, height, stride, 1, frame, faces)
	if countDifferentPixels(emptyPixels, shellPixels) == 0 {
		t.Fatal("zero-match state drew nothing")
	}
	if hits.WallpaperCards[2].Width != 0 {
		t.Fatal("zero-match state exposed card hits")
	}
	// Error text draws in danger color without cards.
	failed := wallpaperFrame{Visible: true, ErrorText: "wallpaper directory missing", Session: 4, Revision: 1}
	frame.Wallpaper = failed
	failedPixels := make([]byte, len(pixels))
	Draw(failedPixels, width, height, stride, 1, frame, faces)
	if countDifferentPixels(failedPixels, shellPixels) == 0 {
		t.Fatal("error state drew nothing")
	}
	// An apply error remains visible over loaded cards while keeping card hits.
	items := wallpaperTestItems()
	errorSnap := wallpaperSnapshotForTest(faces, 1, items, "")
	errorSnap.ErrorText = "could not apply wallpaper"
	frame.Wallpaper = errorSnap
	errorPixels := make([]byte, len(pixels))
	errorHits := Draw(errorPixels, width, height, stride, 1, frame, faces)
	normalSnap := wallpaperSnapshotForTest(faces, 1, items, "")
	frame.Wallpaper = normalSnap
	normalPixels := make([]byte, len(pixels))
	Draw(normalPixels, width, height, stride, 1, frame, faces)
	if countDifferentPixels(errorPixels, normalPixels) == 0 {
		t.Fatal("apply error text did not render over loaded cards")
	}
	if !errorHits.HasWallpaperSearch || errorHits.WallpaperCards[2].Width == 0 {
		t.Fatal("apply error hid settled card hits")
	}
}

func countDifferentPixels(a, b []byte) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	diff := 0
	for i := 0; i+3 < n; i += 4 {
		if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] || a[i+3] != b[i+3] {
			diff++
		}
	}
	return diff
}
