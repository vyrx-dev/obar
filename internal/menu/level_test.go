package menu

import (
	"strconv"
	"strings"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func sliderTestMenu(items []Item) *Menu {
	m := &Menu{
		cardWidth:  theme.VolumeMenuWidth,
		iconColumn: theme.VolumeIconColumn,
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

func sliderTestRows() []Item {
	return []Item{
		{ID: "level:output", Slider: true, SliderPercent: true, Level: 85, ActionID: "mute:output", ActionIcon: '\U000F057E', Trailing: "85%", Height: theme.VolumeLevelRowHeight},
		{ID: "level:input", Slider: true, SliderPercent: true, Level: 40, ActionID: "mute:input", ActionIcon: '\U000F036C', Trailing: "40%", Height: theme.VolumeLevelRowHeight},
	}
}

func TestSliderTrackGeometry(t *testing.T) {
	muteX, trackX, trackWidth := sliderTrackX(340, 0, 20)
	if muteX != 16 || trackX != 46 || trackWidth != 278 {
		t.Fatalf("geometry = %d/%d/%d, want 16/46/278", muteX, trackX, trackWidth)
	}
	_, _, narrow := sliderTrackX(340, 26, 20)
	if narrow != 242 {
		t.Fatalf("track with a 26 px percent = %d, want 242", narrow)
	}
}

func TestSliderRowsMapTheirZones(t *testing.T) {
	m := sliderTestMenu(sliderTestRows())
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, 0, m.iconColumn)

	item, ok := m.itemAtLocked(trackX+trackWidth/2, 10)
	if !ok || !item.Slider || item.ID != "level:output" || item.Level != 50 {
		t.Fatalf("track middle = %+v (ok=%v), want level:output at 50", item, ok)
	}
	item, ok = m.itemAtLocked(17+10, 10)
	if !ok || item.ID != "mute:output" || !item.KeepOpen {
		t.Fatalf("mute glyph = %+v (ok=%v)", item, ok)
	}
	if _, ok := m.itemAtLocked(m.cardWidth-5, 10); ok {
		t.Fatal("the percent area must not act as a slider")
	}
	item, ok = m.itemAtLocked(trackX+trackWidth/2, 40)
	if !ok || item.ID != "level:input" {
		t.Fatalf("second slider = %+v (ok=%v), want level:input", item, ok)
	}
}

func TestSliderClickDragAndReleaseSendClampedLevels(t *testing.T) {
	var events []string
	m := sliderTestMenu(sliderTestRows())
	m.SetLevelHandler(func(id string, percent int) {
		events = append(events, id+":"+strconv.Itoa(percent))
	})
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, 0, m.iconColumn)

	m.handleClick(trackX+trackWidth/2, 10, wl.BtnLeft, 1)
	if !m.levelDrag || len(events) != 1 || events[0] != "level:output:50" {
		t.Fatalf("click = %v drag=%v", events, m.levelDrag)
	}
	m.handleLevelDrag(-500, 10, 1)
	if m.items[0].Trailing != "0%" {
		t.Fatalf("dragged trailing = %q, want 0%%", m.items[0].Trailing)
	}
	m.handleLevelDrag(5000, 10, 1)
	if m.items[0].Trailing != "100%" {
		t.Fatalf("dragged trailing = %q, want 100%%", m.items[0].Trailing)
	}
	want := []string{"level:output:0", "level:output:100"}
	for index := range want {
		if events[len(events)-len(want)+index] != want[index] {
			t.Fatalf("drag events = %v", events)
		}
	}
	m.handleLevelRelease(trackX+trackWidth/2, 10, wl.BtnLeft, 1)
	if m.levelDrag || events[len(events)-1] != "level:output:50" {
		t.Fatalf("release = %v drag=%v", events, m.levelDrag)
	}
}

func TestSliderCancelStopsWithoutAnotherCommand(t *testing.T) {
	var events []string
	m := sliderTestMenu(sliderTestRows())
	m.SetLevelHandler(func(id string, percent int) { events = append(events, id) })
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, 0, m.iconColumn)

	m.handleClick(trackX+trackWidth/2, 10, wl.BtnLeft, 1)
	m.handleLevelCancel(1)
	sent := len(events)
	m.handleLevelDrag(5000, 10, 1)
	if len(events) != sent {
		t.Fatalf("a cancelled drag still sent %v", events[sent:])
	}
}

func TestSliderOverrideTargetsTheDraggedRow(t *testing.T) {
	m := sliderTestMenu(sliderTestRows())
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, 0, m.iconColumn)

	m.handleClick(trackX+trackWidth-1, 10, wl.BtnLeft, 1)
	m.handleLevelRelease(trackX+trackWidth-1, 10, wl.BtnLeft, 1)

	stale := sliderTestRows()
	stale[0].Level = 10
	stale[1].Level = 40
	m.SetItems(Header{}, stale)
	if m.items[0].Level != 100 || m.items[1].Level != 40 {
		t.Fatalf("stale update = %d/%d, want the local 100 and 40", m.items[0].Level, m.items[1].Level)
	}
	confirmed := sliderTestRows()
	confirmed[0].Level = 100
	m.SetItems(Header{}, confirmed)
	if m.levelSet || m.items[0].Level != 100 {
		t.Fatalf("confirmation = level %d override %v", m.items[0].Level, m.levelSet)
	}
}

func TestWheelOverSliderStepsInsteadOfScrolling(t *testing.T) {
	items := sliderTestRows()
	for index := 0; index < 12; index++ {
		items = append(items, Item{ID: "row", Label: "row"})
	}
	m := sliderTestMenu(items)
	m.maxHeight = 120
	m.height = m.clampedCardHeightLocked(Header{}, items)
	var steps []string
	m.SetLevelStepHandler(func(id string, notches int) {
		steps = append(steps, id+":"+strconv.Itoa(notches))
	})
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, 0, m.iconColumn)

	m.handleScroll(trackX+trackWidth/2, 10, -1)
	if len(steps) != 1 || steps[0] != "level:output:-1" {
		t.Fatalf("wheel on the slider = %v", steps)
	}
	if m.scroll != 0 {
		t.Fatalf("wheel on the slider scrolled the list to %d", m.scroll)
	}
	m.handleScroll(10, 100, 1)
	if len(steps) != 1 {
		t.Fatalf("wheel over a normal row stepped: %v", steps)
	}
	if m.scroll == 0 {
		t.Fatal("wheel over a normal row did not scroll")
	}
}

func TestSetPageSwapsContentAndStartsAFade(t *testing.T) {
	m := sliderTestMenu(sliderTestRows())
	m.content.Store(1000)
	m.SetPage(Header{Title: "output"}, []Item{{ID: "page:back", Label: "‹ Back", Height: theme.VolumeNameRowHeight}}, 0)
	defer m.stopAnimationLocked()

	if m.header.Title != "output" || len(m.items) != 1 || m.items[0].ID != "page:back" {
		t.Fatalf("page = %+v / %+v", m.header, m.items)
	}
	if want := cardHeight(Header{Title: "output"}, m.items); m.height != want {
		t.Fatalf("page height = %d, want %d", m.height, want)
	}
	if m.content.Load() != 0 {
		t.Fatalf("page fade starts at content %d, want 0", m.content.Load())
	}
	if !m.open {
		t.Fatal("a page swap must keep the card open")
	}

	m.SetPage(Header{}, []Item{{ID: "page:back", Label: "‹ back", Height: theme.VolumeNameRowHeight}}, theme.VolumePickerWidth)
	if m.cardWidth != theme.VolumePickerWidth {
		t.Fatalf("page width = %d, want %d", m.cardWidth, theme.VolumePickerWidth)
	}
	// Reopening resets the page and must restore the main width.
	m.SetWidth(theme.VolumeMenuWidth)
	if m.cardWidth != theme.VolumeMenuWidth {
		t.Fatalf("reopened width = %d, want %d", m.cardWidth, theme.VolumeMenuWidth)
	}
}

func TestClearHoverAndInteraction(t *testing.T) {
	m := sliderTestMenu(sliderTestRows())
	m.hover = 1
	m.actionHover = true
	m.levelDrag = true
	m.levelRow = 0
	m.ClearHover()
	if m.hover != -1 || m.actionHover {
		t.Fatalf("hover after ClearHover = %d/%v", m.hover, m.actionHover)
	}
	if !m.levelDrag {
		t.Fatal("ClearHover must not end an active drag")
	}

	m.hover = 1
	m.actionHover = true
	m.levelDrag = true
	m.ClearInteraction()
	if m.hover != -1 || m.actionHover || m.levelDrag {
		t.Fatalf("after ClearInteraction = %d/%v/%v", m.hover, m.actionHover, m.levelDrag)
	}
}

func TestMiddleEllipsisKeepsBothEnds(t *testing.T) {
	measure := func(text string) int { return len([]rune(text)) }
	short := "USB Mic"
	if got := fitTextMiddleBy(measure, short, 12); got != short {
		t.Fatalf("short label = %q", got)
	}
	long := "Ryzen HD Audio Controller Analog Stereo"
	got := fitTextMiddleBy(measure, long, 18)
	if len([]rune(got)) > 18 || !strings.Contains(got, "…") ||
		!strings.HasPrefix(got, "Ryzen") || !strings.HasSuffix(got, "Stereo") {
		t.Fatalf("middle ellipsis = %q", got)
	}
}

// TestSliderFillUsesSageAccentAndDisabledStaysNeutral pins the interactive app
// volume slider: the filled bar uses the sage accent, the track and trailing
// value stay neutral, and a disabled slider keeps muted neutral colors.
func TestSliderFillUsesSageAccentAndDisabledStaysNeutral(t *testing.T) {
	m := slideTestMenu(t, theme.BarTop, theme.VolumeMenuWidth, 200)
	m.iconColumn = theme.VolumeIconColumn
	item := sliderTestRows()[0]
	m.items = []Item{item}
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, m.trailingWidth(item), m.iconColumn)
	trackY := top + (theme.VolumeLevelRowHeight-theme.MenuSliderTrackHeight)/2 + theme.MenuSliderTrackHeight/2
	fillX := card.x + trackX + 4
	endX := card.x + trackX + trackWidth - 4
	if got := canvasPixel(canvas, fillX, trackY); got != theme.AccentForeground {
		t.Fatalf("slider fill = %+v, want AccentForeground %+v", got, theme.AccentForeground)
	}
	if got := canvasPixel(canvas, endX, trackY); got != theme.MenuSelectedBackground {
		t.Fatalf("slider track = %+v, want neutral track %+v", got, theme.MenuSelectedBackground)
	}

	m.items[0].Disabled = true
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, m.surfaceW, m.surfaceH)
	if got := canvasPixel(canvas, fillX, trackY); got != theme.MenuSecondaryForeground {
		t.Fatalf("disabled slider fill = %+v, want muted neutral %+v", got, theme.MenuSecondaryForeground)
	}
}
