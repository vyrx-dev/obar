//go:build websitecapture

package menu

import (
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

// WebsiteRow records one item's card-local logical vertical band so annotation
// anchors can be derived from the same geometry the production draw path uses.
type WebsiteRow struct {
	Index  int
	ID     string
	Label  string
	Top    int32
	Height int32
	Item   Item
}

// WebsiteCard is one settled offscreen menu card rendered by the production
// draw path. Width and Height are logical pixels.
type WebsiteCard struct {
	Surface *websitecapture.Surface
	Width   int32
	Height  int32
	Rows    []WebsiteRow
	// ColumnCenters holds the three lane centres for the layout editor.
	ColumnCenters [3]int32
	// LayoutHeaderY is the lane label centre relative to the card top.
	LayoutHeaderY int32
}

// RenderWebsiteCard renders a settled standalone card with no surface padding
// outside the card. anchor is the production layout section anchor, kept so
// the card settles under the same section; standalone rounds all four corners
// and keeps all four borders because no bar or screen edge is attached.
// configure runs before layout so production card options are applied exactly
// as the live caller applies them.
func RenderWebsiteCard(width, maxHeight, scale int32, faces *render.FaceSet, anchor Anchor, header Header, items []Item, configure func(*Menu)) *WebsiteCard {
	if scale < 1 {
		scale = 1
	}
	m := &Menu{
		cardWidth:       width,
		iconColumn:      theme.MenuIconColumn,
		maxHeight:       maxHeight,
		scale:           scale,
		faces:           faces,
		placement:       theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight},
		background:      theme.MenuBackground,
		anchor:          anchor,
		standalone:      true,
		hover:           -1,
		actionHoverSlot: 0,
		open:            true,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	if configure != nil {
		configure(m)
	}

	m.mu.Lock()
	m.header = header
	m.items = append([]Item(nil), items...)
	m.scroll = 0
	m.hover = -1
	m.actionHover = false
	m.actionHoverID = ""
	m.actionHoverSlot = 0
	m.transportPress = -1
	m.transportHover = -1
	m.calendarHover = -1
	m.splitHover = -1
	m.height = m.clampedCardHeightLocked(header, m.displayItemsLocked())
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.padX.Store(0)
	m.padY.Store(0)
	m.clampScrollLocked()
	m.publishDrawStateLocked()

	surface := websitecapture.NewSurface(m.cardWidth, m.height, scale)
	m.draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale)
	rows := make([]WebsiteRow, 0, len(m.items))
	top := int32(theme.MenuBorderWidth) + func() int32 {
		pTop, _ := m.barInsetPads()
		return pTop
	}()
	for index, item := range m.items {
		height := itemHeight(item)
		rows = append(rows, WebsiteRow{
			Index:  index,
			ID:     item.ID,
			Label:  item.Label,
			Top:    top,
			Height: height,
			Item:   item,
		})
		top += height
	}
	card := &WebsiteCard{
		Surface: surface,
		Width:   m.cardWidth,
		Height:  m.height,
		Rows:    rows,
	}
	m.mu.Unlock()
	return card
}

// RenderWebsiteCalendar renders a settled month page for the fixed capture
// clock through the production calendar draw path. The production clock menu
// keeps theme.MenuMaxCardHeight and the shared bar inset; configure runs before
// layout so the caller applies the same options as cmd/obar.
func RenderWebsiteCalendar(now time.Time, scale int32, faces *render.FaceSet, anchor Anchor, configure func(*Menu)) *WebsiteCard {
	if scale < 1 {
		scale = 1
	}
	m := &Menu{
		cardWidth:       theme.CalendarMenuWidth,
		iconColumn:      theme.MenuIconColumn,
		maxHeight:       theme.MenuMaxCardHeight,
		scale:           scale,
		faces:           faces,
		placement:       theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight},
		background:      theme.MenuBackground,
		anchor:          anchor,
		standalone:      true,
		hover:           -1,
		calendarHover:   -1,
		actionHoverSlot: 0,
		calendar:        &calendarState{month: calendarMonthStart(now)},
		open:            true,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	if configure != nil {
		configure(m)
	}

	m.mu.Lock()
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.padX.Store(0)
	m.padY.Store(0)
	m.clampScrollLocked()
	m.publishDrawStateLocked()

	surface := websitecapture.NewSurface(m.cardWidth, m.height, scale)
	func() {
		previous := calendarNow
		calendarNow = func() time.Time { return now }
		defer func() { calendarNow = previous }()
		m.draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale)
	}()
	card := &WebsiteCard{
		Surface: surface,
		Width:   m.cardWidth,
		Height:  m.height,
	}
	m.mu.Unlock()
	return card
}

// RenderWebsiteLayout renders the three-lane layout editor card. The panel is
// always centred in production, so the production layout draw path is used with
// the same width, max height and bar inset as cmd/obar.
func RenderWebsiteLayout(scale int32, faces *render.FaceSet, entries []LayoutEntry) *WebsiteCard {
	if scale < 1 {
		scale = 1
	}
	m := &Menu{
		cardWidth:       theme.LayoutMenuWidth,
		iconColumn:      theme.MenuIconColumn,
		maxHeight:       theme.LayoutMenuMaxHeight,
		scale:           scale,
		faces:           faces,
		placement:       theme.BarPlacement{Position: theme.BarTop, Height: theme.BarHeight},
		background:      theme.MenuBackground,
		anchor:          AnchorCenter,
		standalone:      true,
		hover:           -1,
		actionHoverSlot: 0,
		open:            true,
		barInset:        theme.MenuBarSideInset,
	}
	m.progress.Store(1000)
	m.content.Store(1000)
	m.layout = &layoutState{}
	m.layout.setEntries(entries)

	m.mu.Lock()
	m.height = m.clampedCardHeightLocked(Header{}, nil)
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.padX.Store(0)
	m.padY.Store(0)
	m.clampScrollLocked()
	m.publishDrawStateLocked()

	surface := websitecapture.NewSurface(m.cardWidth, m.height, scale)
	m.draw(surface.Pix, surface.Width, surface.Height, surface.Stride(), scale)
	card := &WebsiteCard{
		Surface: surface,
		Width:   m.cardWidth,
		Height:  m.height,
	}
	for column := 0; column < layoutColumnCount; column++ {
		card.ColumnCenters[column] = layoutColumnLeft(m.cardWidth, column) + layoutColumnWidth(m.cardWidth)/2
	}
	card.LayoutHeaderY = m.layoutContentTopLocked() + theme.LayoutHeaderHeight/2
	m.mu.Unlock()
	return card
}

// Left returns the card's native settled left edge inside an output of
// screenWidth logical pixels using the production section anchoring rules.
func (c *WebsiteCard) Left(anchor Anchor, screenWidth int32) int32 {
	return anchoredLeft(anchor, screenWidth, c.Width)
}

// WebsiteRowByLabel finds the first row whose label matches.
func (c *WebsiteCard) WebsiteRowByLabel(label string) (WebsiteRow, bool) {
	for _, row := range c.Rows {
		if row.Label == label {
			return row, true
		}
	}
	return WebsiteRow{}, false
}
