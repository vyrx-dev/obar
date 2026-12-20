package menu

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func splitTestItem() Item {
	return Item{
		ID:    "audio:devices",
		Split: true,
		Left: PanelContent{
			Label:    "output",
			Name:     "ALC294 Analog",
			PickerID: "page:output",
			LevelID:  "level:output",
			Level:    50,
			Percent:  "50%",
			MuteID:   "mute:output",
			MuteIcon: '\U000F057E',
		},
		Right: PanelContent{
			Label:    "input",
			Name:     "Audiocular Spark Mono",
			PickerID: "page:input",
			LevelID:  "level:input",
			Level:    40,
			Percent:  "40%",
			MuteID:   "mute:input",
			MuteIcon: '\U000F036C',
		},
	}
}

func TestSplitRowHeightIncludesTheDeviceBoxPadding(t *testing.T) {
	want := 2*theme.MenuPanelPadY + theme.MenuSplitLabelHeight +
		theme.MenuSplitNameHeight + theme.MenuSplitLevelHeight
	if got := itemHeight(splitTestItem()); got != want {
		t.Fatalf("split row height = %d, want %d", got, want)
	}
}

// splitLabelY, splitNameY and splitLevelY are the first pixel of each zone in
// the device box, measured from the card's top edge.
func splitLabelY() int32 {
	return theme.MenuBorderWidth + theme.MenuPanelPadY + 1
}

func splitNameY() int32 {
	return theme.MenuBorderWidth + theme.MenuPanelPadY + theme.MenuSplitLabelHeight + 4
}

func splitLevelY() int32 {
	return theme.MenuBorderWidth + theme.MenuPanelPadY + theme.MenuSplitLabelHeight + theme.MenuSplitNameHeight + 4
}

func TestBoxInsetAndGapsFollowTheBarSideRule(t *testing.T) {
	// The boxes sit 8 px from the other three sides, are 8 px apart and pad
	// their content 8 px; only the bar-attached side takes a slightly larger
	// 10 px.
	if theme.MenuPanelInset != theme.MenuScreenSideInset {
		t.Fatalf("box outer inset = %d, screen inset = %d, want the same",
			theme.MenuPanelInset, theme.MenuScreenSideInset)
	}
	if theme.MenuScreenSideInset != 8 || theme.MenuBarSideInset != 10 {
		t.Fatalf("insets = %d elsewhere / %d bar side, want 8/10",
			theme.MenuScreenSideInset, theme.MenuBarSideInset)
	}
	if theme.MenuPanelGap != 8 {
		t.Fatalf("box gap = %d, want 8", theme.MenuPanelGap)
	}
	if theme.MenuPanelPadY != 8 || theme.MenuPanelPadX != 8 {
		t.Fatalf("box padding = %d/%d, want 8/8", theme.MenuPanelPadY, theme.MenuPanelPadX)
	}
	cardWidth := theme.VolumeMenuWidth
	left := int32(theme.MenuPanelInset)
	right := cardWidth - (theme.MenuPanelInset + 2*splitPanelWidth(cardWidth) + theme.MenuPanelGap)
	if right != left {
		t.Fatalf("box insets = %d/%d, want %d on both sides", left, right, theme.MenuPanelInset)
	}
	// The box's own 8 px padding lands its text on the card's shared text line.
	if content := splitColumnX(cardWidth, 0); content != theme.MenuTextIndent {
		t.Fatalf("boxed content x = %d, card text indent = %d, want the same",
			content, theme.MenuTextIndent)
	}
	if width := splitColumnWidth(cardWidth); width != splitPanelWidth(cardWidth)-2*8 {
		t.Fatalf("boxed content width = %d, want the panel less 8 px each side", width)
	}
}

func TestSplitColumnsAreEqualAndMapTheirZones(t *testing.T) {
	m := sliderTestMenu([]Item{splitTestItem()})

	width := splitColumnWidth(m.cardWidth)
	if width != 192 {
		t.Fatalf("column width = %d, want 192", width)
	}
	left := splitColumnX(m.cardWidth, 0)
	right := splitColumnX(m.cardWidth, 1)
	if left != theme.MenuTextIndent {
		t.Fatalf("left content x = %d, want the card text indent", left)
	}
	if right != left+splitPanelWidth(m.cardWidth)+theme.MenuPanelGap {
		t.Fatalf("right content x = %d, want one box plus the gap past the left", right)
	}

	hit, ok := m.splitAtLocked(left+4, splitNameY())
	if !ok || hit.side != 0 || hit.zone != splitZoneName || hit.column.Label != "output" {
		t.Fatalf("left name hit = %+v (ok=%v)", hit, ok)
	}
	hit, ok = m.splitAtLocked(right+4, splitNameY())
	if !ok || hit.side != 1 || hit.zone != splitZoneName || hit.column.Label != "input" {
		t.Fatalf("right name hit = %+v (ok=%v)", hit, ok)
	}

	levelY := splitLevelY()
	hit, ok = m.splitAtLocked(left+4, levelY)
	if !ok || hit.side != 0 || hit.zone != splitZoneMute {
		t.Fatalf("left mute hit = %+v (ok=%v)", hit, ok)
	}
	trackX, trackWidth := m.splitTrackX(m.cardWidth, 0, "50%")
	hit, ok = m.splitAtLocked(trackX+trackWidth/2, levelY)
	if !ok || hit.side != 0 || hit.zone != splitZoneTrack || hit.percent != 50 {
		t.Fatalf("left track hit = %+v (ok=%v)", hit, ok)
	}
	hit, ok = m.splitAtLocked(left+4, splitLabelY())
	if !ok || hit.zone != splitZoneLabel {
		t.Fatalf("label hit = %+v (ok=%v)", hit, ok)
	}
}

func TestSplitClicksRoutePickersMutesAndLevels(t *testing.T) {
	m := sliderTestMenu([]Item{splitTestItem()})
	var selected []string
	var levels []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID+":"+strconv.FormatBool(item.KeepOpen)) }
	m.onLevel = func(id string, percent int) {
		levels = append(levels, id+":"+strconv.Itoa(percent))
	}

	nameY := splitNameY()
	levelY := splitLevelY()
	left := splitColumnX(m.cardWidth, 0)
	right := splitColumnX(m.cardWidth, 1)

	m.handleClick(left+4, nameY, wl.BtnLeft, 1)
	m.handleClick(right+4, nameY, wl.BtnLeft, 1)
	m.handleClick(left+4, levelY, wl.BtnLeft, 1)
	wantSelected := []string{"page:output:true", "page:input:true", "mute:output:true"}
	for index := range wantSelected {
		if selected[index] != wantSelected[index] {
			t.Fatalf("selected = %v, want %v", selected, wantSelected)
		}
	}

	trackX, trackWidth := m.splitTrackX(m.cardWidth, 0, "50%")
	m.handleClick(trackX+trackWidth/2, levelY, wl.BtnLeft, 1)
	if !m.levelDrag || !m.splitDrag || len(levels) != 1 || levels[0] != "level:output:50" {
		t.Fatalf("track click = %v drag=%v/%v", levels, m.levelDrag, m.splitDrag)
	}
	m.handleLevelDrag(trackX+trackWidth+50, levelY, 1)
	if m.items[0].Left.Percent != "100%" || levels[len(levels)-1] != "level:output:100" {
		t.Fatalf("dragged level = %+v events=%v", m.items[0].Left, levels)
	}
	m.handleLevelRelease(trackX+trackWidth/2, levelY, wl.BtnLeft, 1)
	if m.levelDrag || m.splitDrag || levels[len(levels)-1] != "level:output:100" {
		t.Fatalf("release = %v drag=%v/%v", levels, m.levelDrag, m.splitDrag)
	}
}

func TestSplitGapDoesNotActOrClose(t *testing.T) {
	m := sliderTestMenu([]Item{splitTestItem()})
	var selected []string
	m.onSelect = func(item Item) { selected = append(selected, item.ID) }

	gapX := int32(theme.MenuPanelInset) + splitPanelWidth(m.cardWidth) + theme.MenuPanelGap/2
	m.handleClick(gapX, splitNameY(), wl.BtnLeft, 1)
	if len(selected) != 0 || !m.open {
		t.Fatalf("gap click acted: %v open=%v", selected, m.open)
	}
}

func TestSplitWheelStepsInsteadOfScrolling(t *testing.T) {
	items := []Item{splitTestItem()}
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

	levelY := splitLevelY()
	m.handleScroll(int32(theme.MenuTextIndent)+4, levelY, -1)
	if len(steps) != 1 || steps[0] != "level:output:-1" || m.scroll != 0 {
		t.Fatalf("wheel on the split level = %v scroll=%d", steps, m.scroll)
	}
	m.handleScroll(10, 100, 1)
	if len(steps) != 1 || m.scroll == 0 {
		t.Fatalf("wheel below the split = %v scroll=%d", steps, m.scroll)
	}
}

func TestSplitDisabledColumnsIgnoreClicks(t *testing.T) {
	item := splitTestItem()
	item.Left.Disabled = true
	item.Left.PickerID = ""
	item.Left.LevelDisabled = true
	m := sliderTestMenu([]Item{item})
	var selected []string
	var levels []string
	m.onSelect = func(selectedItem Item) { selected = append(selected, selectedItem.ID) }
	m.onLevel = func(id string, percent int) { levels = append(levels, id) }

	nameY := splitNameY()
	levelY := splitLevelY()
	m.handleClick(theme.MenuTextIndent+4, nameY, wl.BtnLeft, 1)
	m.handleClick(theme.MenuTextIndent+4, levelY, wl.BtnLeft, 1)
	if len(selected) != 0 || len(levels) != 0 {
		t.Fatalf("disabled column acted: %v / %v", selected, levels)
	}
	if m.levelDrag || m.splitDrag {
		t.Fatal("disabled column started a drag")
	}
}

func TestSplitPressAndDragPreservePublishedSnapshots(t *testing.T) {
	for side, name := range []string{"output", "input"} {
		t.Run(name, func(t *testing.T) {
			items := []Item{splitTestItem()}
			m := sliderTestMenu(items)
			before := m.drawState.Load()
			x, width := m.splitTrackX(m.cardWidth, side, "50%")
			m.handleClick(x+width/4, splitLevelY(), wl.BtnLeft, 1)
			pressed := m.drawState.Load()
			wantPress := append([]Item(nil), pressed.items...)
			if !m.splitDrag || m.splitSide != side || reflect.DeepEqual(wantPress, []Item{splitTestItem()}) {
				t.Fatal("press did not change the selected column")
			}
			m.handleLevelDrag(x+width+50, splitLevelY(), 1)
			dragged := m.drawState.Load()
			if reflect.DeepEqual(dragged.items, wantPress) {
				t.Fatal("drag did not update the level")
			}
			if !reflect.DeepEqual(before.items, []Item{splitTestItem()}) || !reflect.DeepEqual(items, before.items) {
				t.Fatal("press or drag changed the original frame or caller's rows")
			}
			if !reflect.DeepEqual(pressed.items, wantPress) {
				t.Fatal("drag changed the published press frame")
			}
		})
	}
}

// TestSplitFillUsesSageAccentAndDisabledLevelStaysNeutral pins the audio
// output/input level bars: enabled fills are sage accent over a neutral track,
// while a disabled column keeps the neutral track with no accent fill.
func TestSplitFillUsesSageAccentAndDisabledLevelStaysNeutral(t *testing.T) {
	m := slideTestMenu(t, theme.BarTop, theme.VolumeMenuWidth, 200)
	m.iconColumn = theme.VolumeIconColumn
	item := splitTestItem()
	m.items = []Item{item}
	m.height = 200
	m.surfaceH = 200
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	levelTop := top + theme.MenuPanelPadY + theme.MenuSplitLabelHeight + theme.MenuSplitNameHeight
	trackY := levelTop + (theme.MenuSplitLevelHeight-theme.MenuSliderTrackHeight)/2 + theme.MenuSliderTrackHeight/2
	trackX, trackWidth := m.splitTrackX(m.cardWidth, 0, item.Left.Percent)
	fillX := card.x + trackX + 4
	endX := card.x + trackX + trackWidth - 4
	if got := canvasPixel(canvas, fillX, trackY); got != theme.AccentForeground {
		t.Fatalf("split fill = %+v, want AccentForeground %+v", got, theme.AccentForeground)
	}
	if got := canvasPixel(canvas, endX, trackY); got != theme.MenuSelectedBackground {
		t.Fatalf("split track = %+v, want neutral track %+v", got, theme.MenuSelectedBackground)
	}

	item.Left.LevelDisabled = true
	m.items = []Item{item}
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, m.surfaceW, m.surfaceH)
	if got := canvasPixel(canvas, fillX, trackY); got != theme.MenuSelectedBackground {
		t.Fatalf("disabled split level = %+v, want unfilled neutral track %+v", got, theme.MenuSelectedBackground)
	}
}
