package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func layoutTestEntries() []LayoutEntry {
	return []LayoutEntry{
		{ID: "workspaces", Label: "workspaces", Enabled: true, Section: LayoutLeft},
		{ID: "media", Label: "media", Enabled: true, Section: LayoutCenter},
		{ID: "recording", Label: "recording", Enabled: true, Section: LayoutRight},
		{ID: "tray", Label: "tray", Enabled: true, Section: LayoutRight},
		{ID: "nix", Label: "nix", Enabled: true, Section: LayoutRight},
		{ID: "cpu", Label: "cpu", Enabled: true, Section: LayoutRight},
		{ID: "memory", Label: "memory", Enabled: true, Section: LayoutRight},
		{ID: "disk", Label: "disk", Enabled: true, Section: LayoutRight},
		{ID: "ai", Label: "ai", Enabled: true, Section: LayoutRight},
		{ID: "github", Label: "github", Enabled: true, Section: LayoutRight},
		{ID: "bluetooth", Label: "bluetooth", Enabled: true, Section: LayoutRight},
		{ID: "wifi", Label: "wifi", Enabled: true, Section: LayoutRight},
		{ID: "volume", Label: "volume", Enabled: true, Section: LayoutRight},
		{ID: "battery", Label: "battery", Enabled: true, Section: LayoutRight},
		{ID: "clock", Label: "clock", Enabled: true, Section: LayoutRight},
	}
}

func layoutTestMenu(t *testing.T, position theme.BarPosition) *Menu {
	t.Helper()
	m := slideTestMenu(t, position, theme.LayoutMenuWidth, 320)
	m.SetBarInset(theme.MenuBarSideInset)
	m.layout = &layoutState{}
	m.layout.setEntries(layoutTestEntries())
	m.items = nil
	m.header = Header{}
	m.cardWidth = theme.LayoutMenuWidth
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()
	return m
}

func TestOpenLayoutPanelAlwaysCentres(t *testing.T) {
	m := &Menu{output: &wl.Output{}, scale: 1, maxHeight: theme.MenuMaxCardHeight, anchor: AnchorLeft}
	_ = m.OpenLayoutPanel(layoutTestEntries(), nil)
	if m.anchor != AnchorCenter {
		t.Fatalf("panel anchor = %v, want center regardless of the click", m.anchor)
	}
}

func TestLayoutLanePanelsAreInsetAndEqual(t *testing.T) {
	card := rect{x: 730, y: 60, w: 460, h: 400}
	const panelTop, panelBottom = int32(72), int32(450)
	for _, test := range []struct {
		section int
		want    rect
	}{
		{0, rect{x: 742, y: panelTop, w: 140, h: panelBottom - panelTop}},
		{1, rect{x: 890, y: panelTop, w: 140, h: panelBottom - panelTop}},
		{2, rect{x: 1038, y: panelTop, w: 140, h: panelBottom - panelTop}},
	} {
		if got := layoutLaneRect(card, 1, panelTop, panelBottom, test.section); got != test.want {
			t.Fatalf("section %d panel = %+v, want %+v", test.section, got, test.want)
		}
	}
	first := layoutLaneRect(card, 1, panelTop, panelBottom, 0)
	last := layoutLaneRect(card, 1, panelTop, panelBottom, 2)
	if first.x-card.x != theme.LayoutCardInset {
		t.Fatalf("first panel inset = %d, want %d", first.x-card.x, theme.LayoutCardInset)
	}
	if card.x+card.w-(last.x+last.w) != theme.LayoutCardInset {
		t.Fatalf("last panel right inset = %d, want %d",
			card.x+card.w-(last.x+last.w), theme.LayoutCardInset)
	}
	scaled := rect{x: -20, y: 0, w: 920, h: 800}
	if got := layoutLaneRect(scaled, 2, panelTop, panelBottom, 1); got.w != 280 || got.x != scaled.x+layoutColumnLeft(460, 1)*2 {
		t.Fatalf("2x centre panel = %+v, want a 280 px lane at twice the logical offset", got)
	}
}

func layoutRowsTop(m *Menu) int32 {
	return m.cardRectLocked().y + m.layoutContentTopLocked() + layoutRowsOffset()
}

func layoutRowCenterY(m *Menu, index int) int32 {
	return layoutRowsTop(m) + (int32(index)-m.layout.scroll)*theme.LayoutRowHeight + theme.LayoutRowHeight/2
}

func layoutColumnX(m *Menu, column int) int32 {
	return m.cardRectLocked().x + layoutColumnLeft(m.cardWidth, column)
}

func layoutCheckboxX(m *Menu, column int) int32 {
	return layoutColumnX(m, column) + theme.LayoutCheckboxHit/2
}

func layoutLabelX(m *Menu, column int) int32 {
	return layoutColumnX(m, column) + theme.LayoutCheckboxHit + 16
}

func layoutGripX(m *Menu, column int) int32 {
	return layoutColumnX(m, column) + layoutColumnWidth(m.cardWidth) - theme.LayoutGripSize/2
}

func layoutChangeCount(t *testing.T, m *Menu) (func([]LayoutEntry), *int) {
	t.Helper()
	count := 0
	handler := func([]LayoutEntry) { count++ }
	return handler, &count
}

func TestLayoutPanelGeometryThreeEqualColumns(t *testing.T) {
	if theme.LayoutMenuWidth != 460 {
		t.Fatalf("layout panel width = %d, want 460", theme.LayoutMenuWidth)
	}
	width := layoutColumnWidth(theme.LayoutMenuWidth)
	if width != 140 {
		t.Fatalf("column width = %d, want 140", width)
	}
	if got := 2*theme.LayoutCardInset + 3*width + 2*theme.LayoutColumnGap; got != theme.LayoutMenuWidth {
		t.Fatalf("columns and gaps = %d, want the full 460 px card", got)
	}
	for column := 0; column < layoutColumnCount; column++ {
		left := layoutColumnLeft(theme.LayoutMenuWidth, column)
		want := theme.LayoutCardInset + int32(column)*(width+theme.LayoutColumnGap)
		if left != want {
			t.Fatalf("column %d left = %d, want %d", column, left, want)
		}
	}
	m := layoutTestMenu(t, theme.BarBottom)
	if m.cardWidth != theme.LayoutMenuWidth {
		t.Fatalf("card width = %d, want %d", m.cardWidth, theme.LayoutMenuWidth)
	}
	rows := m.layoutVisibleRows(m.height)
	if rows != 13 {
		t.Fatalf("visible rows = %d, want the 13-row right lane", rows)
	}
	wantHeight := theme.LayoutScreenEdgeInset + theme.MenuBarSideInset + layoutRowsOffset() +
		rows*theme.LayoutRowHeight
	if m.height != wantHeight {
		t.Fatalf("card height = %d, want %d", m.height, wantHeight)
	}
	if theme.LayoutHeaderHeight != 20 || theme.LayoutLabelGap != 6 || theme.LayoutDividerHeight != 1 {
		t.Fatalf("label geometry = columns %d, gap %d, divider %d, want 20/6/1",
			theme.LayoutHeaderHeight, theme.LayoutLabelGap, theme.LayoutDividerHeight)
	}
	if wantHeight != theme.LayoutScreenEdgeInset+theme.MenuBarSideInset+
		theme.LayoutHeaderHeight+theme.LayoutLabelGap+theme.LayoutDividerHeight+
		rows*theme.LayoutRowHeight {
		t.Fatalf("panel is not labels+gap+divider+rows only: height %d", wantHeight)
	}
	// Removing the old 28 px title header and action row leaves labels+rows.
	withHeader := wantHeight + 28
	if withHeader-m.height != 28 {
		t.Fatalf("panel height = %d, want 28 px less than the header variant %d", m.height, withHeader)
	}
	belowRows := m.cardRectLocked().y + m.height - theme.MenuBorderWidth - 4
	if _, ok := m.layoutHitAtLocked(layoutColumnX(m, 0)+20, belowRows); ok {
		t.Fatal("an action row survived below the rows")
	}
}

// TestLayoutPanelBandsKeepTheBottomBand pins the editor's vertical bands: 12 px
// above the column labels and the shared 10 px band below the last row in both
// placements, so a top bar does not mirror them.
func TestLayoutPanelBandsKeepTheBottomBand(t *testing.T) {
	const rows = 13
	cases := []struct {
		name       string
		position   theme.BarPosition
		wantTop    int32
		wantBottom int32
	}{
		{"bottom bar", theme.BarBottom, theme.LayoutScreenEdgeInset, theme.MenuBarSideInset},
		{"top bar", theme.BarTop, theme.LayoutScreenEdgeInset, theme.MenuBarSideInset},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := layoutTestMenu(t, tc.position)
			card := m.cardRectLocked()
			if got := m.layoutVisibleRows(m.height); got != rows {
				t.Fatalf("visible rows = %d, want %d", got, rows)
			}
			labelTop := card.y + m.layoutContentTopLocked()
			if got := labelTop - card.y; got != tc.wantTop {
				t.Fatalf("label-band top offset = %d, want %d", got, tc.wantTop)
			}
			lastRowBottom := labelTop + layoutRowsOffset() + rows*theme.LayoutRowHeight
			if got := card.y + card.h - lastRowBottom; got != tc.wantBottom {
				t.Fatalf("last-row bottom offset = %d, want %d", got, tc.wantBottom)
			}
			wantHeight := tc.wantTop + layoutRowsOffset() + rows*theme.LayoutRowHeight + tc.wantBottom
			if card.h != wantHeight {
				t.Fatalf("card height = %d, want %d", card.h, wantHeight)
			}
		})
	}
}

func TestLayoutCheckboxTogglesOnReleaseOnly(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutCheckboxX(m, 2), layoutRowCenterY(m, 0)

	m.handleClick(x, y, wl.BtnLeft, 1)
	if *count != 0 {
		t.Fatal("a checkbox press wrote before release")
	}
	m.handleLevelRelease(x, y, wl.BtnLeft, 1)
	if *count != 1 {
		t.Fatalf("checkbox release callbacks = %d, want 1", *count)
	}
	if m.layout.columns[2][0].Enabled {
		t.Fatal("the checkbox did not turn recording off")
	}
	if got := m.LayoutEntries()[2]; got.Enabled {
		t.Fatal("the published entry kept its old enabled state")
	}

	// A press on the checkbox and a release outside it is not a toggle.
	m.handleClick(x, y, wl.BtnLeft, 2)
	m.handleLevelRelease(layoutColumnX(m, 0)+20, layoutRowCenterY(m, 0), wl.BtnLeft, 2)
	if *count != 1 || m.layout.columns[2][0].Enabled {
		t.Fatal("a release outside the checkbox changed it")
	}
	if m.watchdog != nil {
		t.Fatal("a checkbox interaction left a timer")
	}
}

func TestLayoutLabelClickDoesNothing(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)

	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelRelease(x, y, wl.BtnLeft, 1)
	if *count != 0 {
		t.Fatal("a plain label click changed the layout")
	}
	if m.layout.drag != nil {
		t.Fatal("a plain label click started a drag")
	}
	if m.watchdog != nil {
		t.Fatal("a plain label click left a timer")
	}
}

func TestLayoutDragStartsAfterHoldOrFourPixels(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)

	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+2, y+1, 1)
	if m.layout.drag != nil {
		t.Fatal("a 3 px move started the drag")
	}
	m.handleLevelDrag(x+4, y, 1)
	if m.layout.drag == nil || !m.layout.drag.active {
		t.Fatal("a 4 px move did not start the drag")
	}
	m.handleLevelRelease(x+4, y, wl.BtnLeft, 1)

	// A held press starts the drag without movement.
	m.handleClick(x, y, wl.BtnLeft, 2)
	seq := m.layout.holdSeq
	m.layoutHoldElapsed(seq)
	if m.layout.drag == nil || !m.layout.drag.active {
		t.Fatal("a 200 ms hold did not start the drag")
	}
	m.handleLevelRelease(x, y, wl.BtnLeft, 2)
	if m.watchdog != nil {
		t.Fatal("a drag left a timer")
	}
}

func TestLayoutCrossColumnDropRenumbers(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	var got []LayoutEntry
	m.layout.onChange = func(entries []LayoutEntry) { got = entries }

	startX, startY := layoutLabelX(m, 0), layoutRowCenterY(m, 0)
	m.handleClick(startX, startY, wl.BtnLeft, 1)
	m.handleLevelDrag(startX+6, startY, 1)

	// Hover the center lane at its insertion boundary below media.
	destX := layoutColumnX(m, 1) + 30
	destY := layoutRowsTop(m) + theme.LayoutRowHeight
	m.handleLevelDrag(destX, destY, 1)
	state := m.drawState.Load().layout
	if state == nil || !state.dragging || !state.targetValid {
		t.Fatalf("drag target = %+v, want a valid lane", state)
	}
	if state.targetSection != 1 || state.targetIndex != 1 {
		t.Fatalf("target = section %d slot %d, want center slot 1", state.targetSection, state.targetIndex)
	}
	m.handleLevelRelease(destX, destY, wl.BtnLeft, 1)

	if got == nil {
		t.Fatal("the cross-column drop reported no change")
	}
	if len(m.layout.columns[0]) != 0 {
		t.Fatalf("left lane = %v, want empty", m.layout.columns[0])
	}
	if len(m.layout.columns[1]) != 2 ||
		m.layout.columns[1][0].ID != "media" || m.layout.columns[1][1].ID != "workspaces" {
		t.Fatalf("center lane = %v, want media then workspaces", m.layout.columns[1])
	}
	if m.layout.columns[1][1].Section != LayoutCenter {
		t.Fatal("the moved entry kept its old section")
	}
	if m.watchdog != nil {
		t.Fatal("a drop left a timer")
	}
}

func TestLayoutSameSlotDropWritesNothing(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	m.handleLevelRelease(x+6, y, wl.BtnLeft, 1)
	if *count != 0 {
		t.Fatal("a same-slot drop reported a change")
	}
	if m.layout.columns[2][0].ID != "recording" {
		t.Fatal("a same-slot drop moved the row")
	}
}

func TestLayoutDropOutsideLanesCancels(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	// The 8 px column gap is outside every lane.
	gapX := layoutColumnX(m, 0) + layoutColumnWidth(m.cardWidth) + theme.LayoutColumnGap/2
	m.handleLevelRelease(gapX, y, wl.BtnLeft, 1)
	if *count != 0 {
		t.Fatal("a drop outside the lanes reported a change")
	}
	if m.layout.drag != nil || m.layout.columns[2][0].ID != "recording" {
		t.Fatal("a cancelled drop moved the row")
	}
}

func TestLayoutEmptyLaneAcceptsADrop(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	m.layout.setEntries([]LayoutEntry{{ID: "clock", Label: "clock", Enabled: true, Section: LayoutRight}})
	got := 0
	m.layout.onChange = func([]LayoutEntry) { got++ }

	// The left lane is empty and shows its drop-here row.
	hit, ok := m.layoutHitAtLocked(layoutColumnX(m, 0)+40, layoutRowCenterY(m, 0))
	if !ok || hit.zone != layoutZoneLane {
		t.Fatalf("empty lane hit = %+v, want a lane", hit)
	}

	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	destX, destY := layoutColumnX(m, 0)+40, layoutRowCenterY(m, 0)
	m.handleLevelRelease(destX, destY, wl.BtnLeft, 1)
	if got != 1 || len(m.layout.columns[0]) != 1 || m.layout.columns[0][0].ID != "clock" {
		t.Fatalf("empty lane drop = count %d, left %v", got, m.layout.columns[0])
	}
	if len(m.layout.columns[2]) != 0 {
		t.Fatal("the right lane kept the moved row")
	}
}

func TestLayoutDisabledRowKeepsItsSlotAndStillDrags(t *testing.T) {
	entries := layoutTestEntries()
	entries[3].Enabled = false // tray
	m := layoutTestMenu(t, theme.BarBottom)
	m.layout.setEntries(entries)
	if len(m.layout.columns[2]) != 13 || m.layout.columns[2][1].ID != "tray" {
		t.Fatalf("disabled row slot = %v, want tray still second", m.layout.columns[2])
	}
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 1)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	destX, destY := layoutColumnX(m, 0)+20, layoutRowCenterY(m, 0)
	m.handleLevelRelease(destX, destY, wl.BtnLeft, 1)
	if len(m.layout.columns[0]) != 2 || m.layout.columns[0][1].ID != "tray" {
		t.Fatalf("disabled row drag = %v, want tray moved after workspaces", m.layout.columns[0])
	}
	if m.layout.columns[0][1].Enabled {
		t.Fatal("dragging re-enabled the row")
	}
}

func TestLayoutOutsideEscapeAndRightClickCloseThePanel(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.IsOpen() {
		t.Fatal("Escape did not close the panel")
	}
	if m.watchdog != nil {
		t.Fatal("a closed panel owns a timer")
	}

	m = layoutTestMenu(t, theme.BarBottom)
	m.handleClick(layoutLabelX(m, 2), layoutRowCenterY(m, 0), wl.BtnRight, 1)
	if m.IsOpen() {
		t.Fatal("a right click did not close the panel")
	}

	m = layoutTestMenu(t, theme.BarBottom)
	m.output = &wl.Output{}
	if m.catcherPress(0, 0, wl.BtnLeft) {
		t.Fatal("a click outside the card was consumed")
	}
	m.Close()
	if m.IsOpen() {
		t.Fatal("the outside click did not close the panel")
	}
}

func TestLayoutEscapeCancelsADragWithoutClosing(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	if m.layout.drag == nil {
		t.Fatal("the drag did not start")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if !m.IsOpen() {
		t.Fatal("Escape closed the panel instead of cancelling the drag")
	}
	if m.layout.drag != nil || *count != 0 {
		t.Fatal("Escape did not cancel the drag cleanly")
	}
	m.handleKey(wl.KeyEvent{Key: wl.KeyEscape})
	if m.IsOpen() {
		t.Fatal("a second Escape did not close the panel")
	}
}

func TestLayoutToggleWritesOncePerSettle(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler
	x, y := layoutCheckboxX(m, 0), layoutRowCenterY(m, 0)

	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+30, y, 1)
	m.handleLevelRelease(x, y, wl.BtnLeft, 1)
	if *count != 1 {
		t.Fatalf("toggle callbacks = %d, want one per settled press", *count)
	}
}

func TestLayoutPanelDrawsHeaderRowsAndDivider(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	m.faces = calendarChevronFaces(t, true)
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)

	countInk := func(left, top, width, height int32) int {
		ink := 0
		for y := top; y < top+height; y++ {
			for x := left; x < left+width; x++ {
				if redAt(canvas, x, y) != theme.MenuBackground.R {
					ink++
				}
			}
		}
		return ink
	}
	contentTop := m.cardRectLocked().y + m.layoutContentTopLocked()
	for column := 0; column < layoutColumnCount; column++ {
		if ink := countInk(layoutColumnX(m, column), contentTop, layoutColumnWidth(m.cardWidth), theme.LayoutHeaderHeight); ink == 0 {
			t.Fatalf("column %d header drew no ink", column)
		}
	}
	dividerY := contentTop + theme.LayoutHeaderHeight + theme.LayoutLabelGap
	if got := redAt(canvas, m.cardRectLocked().x+m.cardWidth/2, dividerY); got != theme.MenuDivider.R {
		t.Fatalf("column header divider red = %#x, want %#x", got, theme.MenuDivider.R)
	}
	if dividerY-(contentTop+theme.LayoutHeaderHeight) != 6 {
		t.Fatalf("label-to-divider gap = %d, want 6", dividerY-(contentTop+theme.LayoutHeaderHeight))
	}
	rightX := layoutColumnX(m, 2)
	if ink := countInk(rightX, layoutRowsTop(m), layoutColumnWidth(m.cardWidth), theme.LayoutRowHeight); ink == 0 {
		t.Fatal("the first right row drew no ink")
	}

	// An empty lane shows its dim drop-here row.
	m.layout.setEntries([]LayoutEntry{{ID: "clock", Label: "clock", Enabled: true, Section: LayoutRight}})
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, m.surfaceW, m.surfaceH)
	if ink := countInk(layoutColumnX(m, 0), layoutRowsTop(m), layoutColumnWidth(m.cardWidth), theme.LayoutRowHeight); ink == 0 {
		t.Fatal("an empty lane drew no drop-here row")
	}
	for _, glyph := range []rune{layoutCheckGlyph, layoutGripGlyph} {
		if !m.faces.HasRune(glyph) {
			t.Skipf("the installed font has no %U glyph", glyph)
		}
	}
}

func TestLayoutEdgeAutoscrollMovesOneRowPerFrame(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	entries := make([]LayoutEntry, 20)
	for index := range entries {
		entries[index] = LayoutEntry{ID: "module", Label: "module", Enabled: true, Section: LayoutRight}
	}
	m.maxHeight = theme.LayoutScreenEdgeInset + theme.MenuBarSideInset + layoutRowsOffset() +
		6*theme.LayoutRowHeight
	m.layout.setEntries(entries)
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceH = m.height
	m.publishDrawStateLocked()

	x, y := layoutLabelX(m, 2), layoutRowCenterY(m, 0)
	m.handleClick(x, y, wl.BtnLeft, 1)
	m.handleLevelDrag(x+6, y, 1)
	rows := m.layoutVisibleRows(m.height)
	bottomY := layoutRowsTop(m) + rows*theme.LayoutRowHeight - 2
	m.handleLevelDrag(x, bottomY, 1)
	if !m.layoutScrollOn.Load() {
		t.Fatal("the bottom edge did not arm the autoscroll")
	}

	before := m.layout.scroll
	m.layoutScrollStep()
	if m.layout.scroll != before+1 {
		t.Fatalf("one frame scrolled %d rows, want one", m.layout.scroll-before)
	}
	max := m.layoutMaxScrollLocked()
	for step := 0; step < 40; step++ {
		m.layoutScrollStep()
	}
	if m.layout.scroll != max {
		t.Fatalf("autoscroll stopped at %d, want the %d row limit", m.layout.scroll, max)
	}
	if m.layoutScrollOn.Load() {
		t.Fatal("autoscroll kept the frame loop alive at the list end")
	}
	m.handleLevelRelease(x, bottomY, wl.BtnLeft, 1)
	if m.watchdog != nil {
		t.Fatal("autoscroll left a timer")
	}
}

// layoutPositionCellX is the centre of one selector cell.
func layoutPositionCellX(m *Menu, index int) int32 {
	card := m.cardRectLocked()
	top := card.y + m.layoutContentTopLocked()
	innerX, _, innerW, _ := segmentInnerRect(card, top, layoutPositionBarHeight,
		theme.LayoutCardInset, theme.MenuBorderWidth, layoutPositionCount)
	left, right := segmentCellSpan(innerX, innerW, index, layoutPositionCount)
	return (left + right) / 2
}

// layoutPositionCellY is the vertical middle of the selector.
func layoutPositionCellY(m *Menu) int32 {
	return m.cardRectLocked().y + m.layoutContentTopLocked() + layoutPositionBarHeight/2
}

// TestLayoutPositionSelectorAddsTheControl pins the optional control: enabling
// it grows the card by exactly the selector and its gap, and a press on a new
// edge reports that edge once.
func TestLayoutPositionSelectorAddsTheControl(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	before := m.height
	var got []theme.BarPosition
	m.SetLayoutPosition(theme.BarBottom, func(position theme.BarPosition) {
		got = append(got, position)
	})
	if want := before + layoutPositionBarHeight + layoutPositionBarGap; m.height != want {
		t.Fatalf("card height = %d, want %d after the selector", m.height, want)
	}
	if m.layoutPositionOffset() != layoutPositionBarHeight+layoutPositionBarGap {
		t.Fatalf("selector offset = %d", m.layoutPositionOffset())
	}

	// Selecting the left edge is a change from the bottom default.
	x, y := layoutPositionCellX(m, 2), layoutPositionCellY(m)
	m.handleClick(x, y, wl.BtnLeft, 11)
	m.handleLevelRelease(x, y, wl.BtnLeft, 11)
	if len(got) != 1 || got[0] != theme.BarLeft {
		t.Fatalf("position callback = %v, want one left edge", got)
	}
	if m.layout.position != theme.BarLeft || m.layoutPosition != theme.BarLeft {
		t.Fatalf("selected edge = %v (menu %v), want left", m.layout.position, m.layoutPosition)
	}

	// Clicking the active edge again writes nothing.
	m.handleClick(x, y, wl.BtnLeft, 12)
	m.handleLevelRelease(x, y, wl.BtnLeft, 12)
	if len(got) != 1 {
		t.Fatalf("same-edge press reported %v again", got)
	}

	// A release outside the control cancels.
	rightX := layoutPositionCellX(m, 3)
	m.handleClick(rightX, y, wl.BtnLeft, 13)
	m.handleLevelRelease(rightX, y+theme.LayoutRowHeight*3, wl.BtnLeft, 13)
	if len(got) != 1 || m.layout.position != theme.BarLeft {
		t.Fatalf("release outside the control changed the edge: %v %v", got, m.layout.position)
	}
}

// TestLayoutPositionSelectorDrawsTheActiveAccent checks the shared segmented
// treatment: the active cell carries the 2 px accent at its bottom edge.
func TestLayoutPositionSelectorDrawsTheActiveAccent(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	m.SetLayoutPosition(theme.BarBottom, nil)
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	card := m.cardRectLocked()
	top := card.y + m.layoutContentTopLocked()
	_, innerY, _, innerH := segmentInnerRect(card, top, layoutPositionBarHeight,
		theme.LayoutCardInset, theme.MenuBorderWidth, layoutPositionCount)
	accentY := innerY + innerH - 1
	for index := 0; index < layoutPositionCount; index++ {
		got := redAt(canvas, layoutPositionCellX(m, index), accentY)
		wantAccent := theme.BarBottom == layoutPositions[index]
		if wantAccent && got != theme.MenuSegmentActiveAccent.R {
			t.Fatalf("active cell %d accent = %#x, want %#x", index, got, theme.MenuSegmentActiveAccent.R)
		}
		if !wantAccent && got == theme.MenuSegmentActiveAccent.R {
			t.Fatalf("inactive cell %d painted the active accent", index)
		}
	}
}

// TestLayoutPositionHeadingsFollowTheEdge pins the top/middle/bottom rename.
func TestLayoutPositionHeadingsFollowTheEdge(t *testing.T) {
	if got := [3]string{
		layoutColumnTitle(false, 0), layoutColumnTitle(false, 1), layoutColumnTitle(false, 2),
	}; got != [3]string{"Left", "Center", "Right"} {
		t.Fatalf("horizontal headings = %v", got)
	}
	if got := [3]string{
		layoutColumnTitle(true, 0), layoutColumnTitle(true, 1), layoutColumnTitle(true, 2),
	}; got != [3]string{"Top", "Middle", "Bottom"} {
		t.Fatalf("vertical headings = %v", got)
	}
}

// TestLayoutPositionControlIsOptOut keeps every existing caller unchanged:
// without SetLayoutPosition there is no control and no extra height.
func TestLayoutPositionControlIsOptOut(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	before := m.height
	if m.layoutPositionOffset() != 0 {
		t.Fatalf("plain editor grew by %d", m.layoutPositionOffset())
	}
	if got := m.layoutPositionAtLocked(layoutPositionCellX(m, 0), layoutPositionCellY(m)); got != -1 {
		t.Fatalf("plain editor hit selector cell %d", got)
	}
	m.handleClick(layoutPositionCellX(m, 2), layoutPositionCellY(m), wl.BtnLeft, 21)
	m.handleLevelRelease(layoutPositionCellX(m, 2), layoutPositionCellY(m), wl.BtnLeft, 21)
	if m.height != before {
		t.Fatalf("plain editor height = %d, want %d", m.height, before)
	}
}

// TestSetLayoutPositionBeforeOpen seeds the selector and keeps the editor
// centred and off any stale module midpoint.
func TestSetLayoutPositionBeforeOpen(t *testing.T) {
	m := &Menu{output: &wl.Output{}, scale: 1, maxHeight: theme.MenuMaxCardHeight, anchor: AnchorLeft}
	m.SetAnchorPoint(300)
	var got theme.BarPosition
	m.SetLayoutPosition(theme.BarLeft, func(position theme.BarPosition) { got = position })
	// A bare test Menu has no Wayland client, so the first surface cannot be
	// created. The editor state and height are resolved before that step.
	_ = m.OpenLayoutPanel(layoutTestEntries(), nil)
	if m.anchor != AnchorCenter || m.hasAnchorY {
		t.Fatalf("editor anchor = %v midpoint %v, want centred without a midpoint", m.anchor, m.hasAnchorY)
	}
	if !m.layout.hasPosition || m.layout.position != theme.BarLeft {
		t.Fatalf("editor selector = %v/%v, want the seeded left edge", m.layout.hasPosition, m.layout.position)
	}
	if want := m.layoutCardHeightLocked(); m.height != want {
		t.Fatalf("editor height = %d, want %d", m.height, want)
	}
	if got != theme.BarBottom {
		t.Fatalf("callback ran during open: %v", got)
	}
}

// TestLayoutRowsHitCorrectlyWithPositionSelector verifies that enabling the
// four-edge selector shifts row hit-testing by exactly one selector band so the
// first row and subsequent rows remain clickable without double-offsetting.
func TestLayoutRowsHitCorrectlyWithPositionSelector(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	m.SetLayoutPosition(theme.BarBottom, func(theme.BarPosition) {})
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler

	firstRowY := m.cardRectLocked().y + m.layoutContentTopLocked() +
		m.layoutPositionOffset() + layoutRowsOffset() + theme.LayoutRowHeight/2
	x := layoutCheckboxX(m, 2)

	m.handleClick(x, firstRowY, wl.BtnLeft, 30)
	m.handleLevelRelease(x, firstRowY, wl.BtnLeft, 30)
	if *count != 1 {
		t.Fatalf("first-row toggle callbacks = %d, want 1", *count)
	}
	if m.layout.columns[2][0].Enabled {
		t.Fatal("first row (recording) did not toggle when position selector is enabled")
	}

	secondRowY := firstRowY + theme.LayoutRowHeight
	m.handleClick(x, secondRowY, wl.BtnLeft, 31)
	m.handleLevelRelease(x, secondRowY, wl.BtnLeft, 31)
	if *count != 2 || m.layout.columns[2][1].Enabled {
		t.Fatalf("second row (tray) failed to toggle: count=%d enabled=%v",
			*count, m.layout.columns[2][1].Enabled)
	}
}

// TestLayoutDropOntoPositionSelectorCancels ensures dragging a module onto the
// position selector bar never treats it as lane 0 or fires a position change.
func TestLayoutDropOntoPositionSelectorCancels(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	var posChanged int
	m.SetLayoutPosition(theme.BarBottom, func(theme.BarPosition) { posChanged++ })
	handler, count := layoutChangeCount(t, m)
	m.layout.onChange = handler

	startX := layoutLabelX(m, 2)
	startY := m.cardRectLocked().y + m.layoutContentTopLocked() +
		m.layoutPositionOffset() + layoutRowsOffset() + theme.LayoutRowHeight/2
	m.handleClick(startX, startY, wl.BtnLeft, 40)
	m.handleLevelDrag(startX+6, startY, 40)

	selX, selY := layoutPositionCellX(m, 1), layoutPositionCellY(m)
	m.handleLevelDrag(selX, selY, 40)
	state := m.drawState.Load().layout
	if state == nil || !state.dragging || state.targetValid {
		t.Fatalf("drag over position selector state = %+v, want dragging with targetValid=false", state)
	}

	m.handleLevelRelease(selX, selY, wl.BtnLeft, 40)
	if *count != 0 {
		t.Fatalf("dropping on position selector changed layout (%d callbacks)", *count)
	}
	if posChanged != 0 {
		t.Fatalf("dropping on position selector changed bar position (%d callbacks)", posChanged)
	}
	if m.layout.columns[2][0].ID != "recording" || len(m.layout.columns[0]) != 1 {
		t.Fatalf("cancelled drop mutated columns: col0=%v col2[0]=%v",
			m.layout.columns[0], m.layout.columns[2][0])
	}
}

func TestLayoutShortOutputClampsAndKeepsTheDropHint(t *testing.T) {
	m := layoutTestMenu(t, theme.BarBottom)
	entries := make([]LayoutEntry, 20)
	for index := range entries {
		entries[index] = LayoutEntry{ID: "module", Label: "module", Enabled: true, Section: LayoutRight}
	}
	m.maxHeight = theme.LayoutScreenEdgeInset + theme.MenuBarSideInset + layoutRowsOffset() +
		6*theme.LayoutRowHeight
	m.layout.setEntries(entries)
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceH = m.height
	if m.height > m.maxHeight {
		t.Fatalf("short output card height = %d, want at most %d", m.height, m.maxHeight)
	}
	rows := m.layoutVisibleRows(m.height)
	if rows != 6 {
		t.Fatalf("short output visible rows = %d, want 6", rows)
	}
	max := m.layoutMaxScrollLocked()
	if max != 20-rows {
		t.Fatalf("short output max scroll = %d, want %d", max, 20-rows)
	}
	m.layout.scroll = max + 5
	if got := m.clampLayoutScrollLocked(m.layout.scroll); got != max {
		t.Fatalf("clamped scroll = %d, want %d", got, max)
	}
	m.layout.scroll = max

	// The empty left lane still shows its dim drop-here hint at the top of the
	// scrolled content.
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, m.surfaceW, m.surfaceH)
	ink := 0
	left := layoutColumnX(m, 0)
	top := layoutRowsTop(m)
	for y := top; y < top+theme.LayoutRowHeight; y++ {
		for x := left; x < left+layoutColumnWidth(m.cardWidth); x++ {
			if redAt(canvas, x, y) != theme.MenuBackground.R {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Fatal("a scrolled empty lane lost its drop-here hint")
	}
}
