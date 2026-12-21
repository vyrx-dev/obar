package menu

import (
	"math"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func markedSliderItem() Item {
	return Item{
		ID: "threshold", Slider: true,
		SliderMin: 60, SliderMax: 100, SliderStep: 5,
		SliderMarks: []int{60, 80, 100}, SliderCommitOnRelease: true,
		SliderPercent: true, Level: 80, Trailing: "80%", Height: 56,
	}
}

func markedSliderTestMenu(t *testing.T, item Item) *Menu {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, 260, 200)
	m.items = []Item{item}
	m.hover = -1
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	return m
}

func markedSliderX(m *Menu, value int) int32 {
	item := m.items[0]
	card := m.cardRectLocked()
	left, width := markedSliderTrackX(m.cardWidth, m.boxInsetValue(), 1)
	min, max := sliderBounds(item)
	return card.x + left + int32(float64(width)*float64(value-min)/float64(max-min))
}

func TestMarkedSliderSnapsRangeAndAllowedStops(t *testing.T) {
	item := markedSliderItem()
	if got := sliderFromX(-100, 0, 100, item); got != 60 {
		t.Fatalf("left clamp = %d, want 60", got)
	}
	if got := sliderFromX(200, 0, 100, item); got != 100 {
		t.Fatalf("right clamp = %d, want 100", got)
	}
	if got := sliderFromX(50, 0, 100, item); got != 80 {
		t.Fatalf("midpoint = %d, want 80", got)
	}
	if got := sliderFromX(63, 0, 100, item); got != 85 {
		t.Fatalf("step snap = %d, want 85", got)
	}

	item.SliderAllowed = []int{80, 100}
	if got := sliderFromX(0, 0, 100, item); got != 80 {
		t.Fatalf("allowed left = %d, want 80", got)
	}
	if got := sliderFromX(100, 0, 100, item); got != 100 {
		t.Fatalf("allowed right = %d, want 100", got)
	}
	if got := sliderStepValue(item, -1); got != 80 {
		t.Fatalf("allowed wheel down = %d, want 80", got)
	}
	if got := sliderStepValue(item, 1); got != 100 {
		t.Fatalf("allowed wheel up = %d, want 100", got)
	}
}

func TestMarkedSliderCommitOnReleaseAndPreview(t *testing.T) {
	m := markedSliderTestMenu(t, markedSliderItem())
	var levels, previews []int
	m.SetLevelHandler(func(id string, value int) { levels = append(levels, value) })
	m.SetLevelPreviewHandler(func(id string, value int) { previews = append(previews, value) })
	y := int32(10)

	start := markedSliderX(m, 60)
	m.handleClick(start, y, wl.BtnLeft, 0)
	if len(levels) != 0 {
		t.Fatalf("commit slider fired on press: %v", levels)
	}
	if len(previews) != 1 || previews[0] != 60 {
		t.Fatalf("press preview = %v, want [60]", previews)
	}
	end := markedSliderX(m, 100)
	m.handleLevelDrag(end, y, 0)
	if len(levels) != 0 {
		t.Fatalf("commit slider fired during drag: %v", levels)
	}
	if len(previews) != 2 || previews[1] != 100 {
		t.Fatalf("drag preview = %v, want [60 100]", previews)
	}
	m.handleLevelRelease(end, y, wl.BtnLeft, 0)
	if len(levels) != 1 || levels[0] != 100 {
		t.Fatalf("release levels = %v, want [100]", levels)
	}
}

func TestMarkedSliderWheelCommitsImmediately(t *testing.T) {
	item := markedSliderItem()
	item.SliderAllowed = []int{80, 100}
	m := markedSliderTestMenu(t, item)
	var levels []int
	m.SetLevelHandler(func(id string, value int) { levels = append(levels, value) })

	m.handleScroll(10, 10, -1)
	if len(levels) != 1 || levels[0] != 100 {
		t.Fatalf("wheel levels = %v, want [100]", levels)
	}
	if m.items[0].Level != 100 {
		t.Fatalf("wheel level = %d, want 100", m.items[0].Level)
	}
}

func TestMarkedSliderDisabledIgnoresPointerAndWheel(t *testing.T) {
	item := markedSliderItem()
	item.Disabled = true
	m := markedSliderTestMenu(t, item)
	called := 0
	m.SetLevelHandler(func(string, int) { called++ })

	m.handleClick(markedSliderX(m, 60), 10, wl.BtnLeft, 0)
	m.handleLevelRelease(markedSliderX(m, 100), 10, wl.BtnLeft, 0)
	m.handleScroll(10, 10, 1)
	if called != 0 {
		t.Fatalf("disabled slider fired %d times", called)
	}
	if m.items[0].Level != 80 {
		t.Fatalf("disabled slider level = %d, want 80", m.items[0].Level)
	}
}

func TestMarkedSliderHitTestingAtHiDPI(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		m := markedSliderTestMenu(t, markedSliderItem())
		m.scale = scale
		card := m.cardRectLocked()
		physical := rect{w: card.w * scale, h: card.h * scale}
		left, width := markedSliderTrackX(physical.w, m.boxInsetValue()*scale, scale)
		leftX := card.x*scale + left
		for _, want := range []int{60, 80, 100} {
			physicalX := leftX + int32(math.Round(float64(width)*float64(want-60)/40))
			x := (physicalX + scale - 1) / scale
			item, ok := m.itemAtLocked(x, 10)
			if !ok || !item.Slider || item.Level != want {
				t.Fatalf("scale %d value %d hit = %+v (%v), want level %d", scale, want, item, ok, want)
			}
		}
	}
}

func TestMarkedSliderDrawsFillThumbAndDimsDisallowedMark(t *testing.T) {
	item := markedSliderItem()
	item.SliderAllowed = []int{80, 100}
	m := markedSliderTestMenu(t, item)
	canvas := drawSlideTest(m, 260, 200)

	card := m.cardRectLocked()
	frameTop := card.y + m.contentTopLocked()
	left, width := markedSliderTrackX(card.w, m.boxInsetValue(), 1)
	trackX := card.x + left
	trackY := frameTop + 56 - 9 - 11 - theme.MenuSliderTrackHeight
	trackMid := trackY + theme.MenuSliderTrackHeight/2

	if got := redAt(canvas, trackX+4, trackMid); got != theme.AccentForeground.R {
		t.Fatalf("filled track red = %#x, want AccentForeground", got)
	}
	if got := redAt(canvas, trackX+width-4, trackMid); got != theme.MenuSelectedBackground.R {
		t.Fatalf("unfilled track red = %#x, want the track background", got)
	}
	if got := redAt(canvas, trackX, trackMid+1); got != theme.MenuDimForeground.R {
		t.Fatalf("disallowed 60%% tick red = %#x, want dim", got)
	}
	if got := redAt(canvas, trackX+width, trackMid+1); got != theme.MenuSecondaryForeground.R {
		t.Fatalf("allowed 100%% tick red = %#x, want secondary", got)
	}
	if got := redAt(canvas, markedSliderX(m, 80), trackMid); got != theme.AccentForeground.R {
		t.Fatalf("thumb red = %#x, want AccentForeground", got)
	}
}

func TestMarkedSliderDrawsAtTwoX(t *testing.T) {
	m := markedSliderTestMenu(t, markedSliderItem())
	m.scale = 2
	width, height := int32(260*2), int32(200*2)
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	m.draw(canvas.Pix, width, height, canvas.Stride, 2)
	// The track and thumb paint in physical pixels without panicking or
	// shrinking back into the 1x coordinates.
	left, trackWidth := markedSliderTrackX(width-int32(2*m.boxInsetValue()*2), m.boxInsetValue()*2, 2)
	trackX := left
	trackY := int32(m.contentTopLocked()*2 + 56*2 - 9*2 - 11*2 - theme.MenuSliderTrackHeight*2)
	if alphaAt(canvas, trackX+trackWidth/2, trackY+3) == 0 {
		t.Fatal("2x marked slider drew no track")
	}
}

func TestMarkedSliderCancelRestoresLatestBackendRow(t *testing.T) {
	item := markedSliderItem()
	item.Level = 60
	item.Trailing = "54%"
	m := markedSliderTestMenu(t, item)
	m.SetLevelHandler(func(string, int) {})
	m.SetLevelPreviewHandler(func(string, int) {})

	m.handleClick(markedSliderX(m, 60), 10, wl.BtnLeft, 0)
	m.handleLevelDrag(markedSliderX(m, 80), 10, 0)

	backend := item
	backend.Trailing = "55%"
	m.SetItems(Header{}, []Item{backend})
	m.handleLevelCancel(0)

	if got := m.items[0]; got.Level != 60 || got.Trailing != "55%" {
		t.Fatalf("cancel restored %+v, want the latest backend row 60/55%%", got)
	}
}

func TestMarkedSliderCancelWithoutBackendRestoresExactPreDragRow(t *testing.T) {
	item := markedSliderItem()
	item.Level = 60
	item.Trailing = "55%"
	m := markedSliderTestMenu(t, item)

	m.handleClick(markedSliderX(m, 60), 10, wl.BtnLeft, 0)
	m.handleLevelDrag(markedSliderX(m, 100), 10, 0)
	m.handleLevelCancel(0)

	if got := m.items[0]; got.Level != 60 || got.Trailing != "55%" {
		t.Fatalf("cancel restored %+v, want pre-drag 60/55%%", got)
	}
}

func TestMarkedSliderPublishedFrameStaysImmutableDuringDrag(t *testing.T) {
	m := markedSliderTestMenu(t, markedSliderItem())
	m.SetLevelHandler(func(string, int) {})
	m.SetLevelPreviewHandler(func(string, int) {})
	m.handleClick(markedSliderX(m, 80), 10, wl.BtnLeft, 0)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 40; i++ {
			canvas := &render.Canvas{Pix: make([]byte, 260*200*4), W: 260, H: 200, Stride: 260 * 4}
			m.draw(canvas.Pix, 260, 200, canvas.Stride, 1)
		}
	}()
	for i := 0; i < 40; i++ {
		x := markedSliderX(m, 60)
		if i%2 == 0 {
			x = markedSliderX(m, 100)
		}
		m.handleLevelDrag(x, 10, 0)
	}
	m.handleLevelCancel(0)
	<-done
}

// TestMarkedSliderDisabledStaysNeutral keeps the charge-limit marked slider in
// muted neutral colors when disabled instead of applying the sage accent.
func TestMarkedSliderDisabledStaysNeutral(t *testing.T) {
	item := markedSliderItem()
	item.Disabled = true
	m := markedSliderTestMenu(t, item)
	canvas := drawSlideTest(m, 260, 200)

	card := m.cardRectLocked()
	frameTop := card.y + m.contentTopLocked()
	left, width := markedSliderTrackX(card.w, m.boxInsetValue(), 1)
	trackX := card.x + left
	trackY := frameTop + 56 - 9 - 11 - theme.MenuSliderTrackHeight
	trackMid := trackY + theme.MenuSliderTrackHeight/2
	if got := redAt(canvas, trackX+4, trackMid); got != theme.MenuSecondaryForeground.R {
		t.Fatalf("disabled fill red = %#x, want muted secondary %#x", got, theme.MenuSecondaryForeground.R)
	}
	if got := redAt(canvas, trackX+width-4, trackMid); got != theme.MenuSelectedBackground.R {
		t.Fatalf("disabled unfilled track red = %#x, want track background %#x", got, theme.MenuSelectedBackground.R)
	}
	if got := redAt(canvas, markedSliderX(m, 80), trackMid); got != theme.MenuDimForeground.R {
		t.Fatalf("disabled thumb red = %#x, want dim neutral %#x", got, theme.MenuDimForeground.R)
	}
	if canvasHasColour(canvas, theme.AccentForeground) {
		t.Fatal("disabled marked slider painted the sage accent")
	}
}
