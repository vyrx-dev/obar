package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// glassOver composites a translucent wash over an opaque base with the same
// integer blend the software canvas uses, so pixel assertions match the
// rendered frosted glass instead of the wash's raw RGB.
func glassOver(wash, base color.RGBA) color.RGBA {
	inv := uint32(255 - wash.A)
	return color.RGBA{
		R: byte((uint32(wash.R)*uint32(wash.A) + uint32(base.R)*inv) / 255),
		G: byte((uint32(wash.G)*uint32(wash.A) + uint32(base.G)*inv) / 255),
		B: byte((uint32(wash.B)*uint32(wash.A) + uint32(base.B)*inv) / 255),
		A: byte(uint32(wash.A) + uint32(base.A)*inv/255),
	}
}

func TestNotificationHistoryRowHeightAndAccent(t *testing.T) {
	if got := itemHeight(Item{Notification: true}); got != theme.NotifyHistoryRowHeight {
		t.Fatalf("notification row height = %d", got)
	}
	if got := itemHeight(Item{Notification: true, Height: 28}); got != 28 {
		t.Fatalf("more row height = %d, want the explicit override", got)
	}

	m := slideTestMenu(t, theme.BarBottom, theme.NotifyHistoryWidth, 200)
	m.items = []Item{{
		ID:           "history:1",
		Notification: true,
		Critical:     true,
		Label:        "Pairing request",
		Detail:       "Accept or reject",
		Trailing:     "2m",
	}}
	m.height = m.clampedCardHeightLocked(Header{}, m.items)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, theme.NotifyHistoryWidth, m.height)

	red := 0
	for y := int32(0); y < m.height; y++ {
		for x := int32(theme.MenuBoxInset); x < theme.MenuBoxInset+8; x++ {
			offset := y*canvas.Stride + x*4
			r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
			if r > 0x90 && r > g+0x20 && r > b+0x20 {
				red++
			}
		}
	}
	if red == 0 {
		t.Fatal("critical history row has no left accent")
	}
	if !paintedIn(canvas, 14, theme.NotifyHistoryWidth-14, 2, 50) {
		t.Fatal("history row drew no text")
	}
}

func TestNotificationInsetCardAndStaticCentre(t *testing.T) {
	m := notificationTestMenu(t, []Item{{
		ID: "history:1", Notification: true, Label: "title", Detail: "body", Trailing: "2m",
	}})
	canvas := drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	rowMid := top + theme.NotifyHistoryRowHeight/2
	if got := redAt(canvas, card.x+2, rowMid); got != theme.MenuBackground.R {
		t.Fatalf("outside the inset card red = %#x, want the card background %#x",
			got, theme.MenuBackground.R)
	}
	boxX := card.x + theme.MenuBoxInset
	boxY := top + 3
	boxFill := glassOver(theme.MenuBoxFill, theme.MenuBackground)
	if got := redAt(canvas, boxX+4, boxY+4); got != boxFill.R {
		t.Fatalf("inset card red = %#x, want the composited glass fill %#x", got, boxFill.R)
	}

	m.SetItems(Header{}, []Item{{Notification: true, Static: true, Label: "no notifications"}})
	m.height = m.clampedCardHeightLocked(Header{}, m.items)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
	top = m.cardRectLocked().y + m.contentTopLocked()
	if got := redAt(canvas, boxX+4, top+3+4); got == boxFill.R {
		t.Fatal("the static empty state drew an inset card")
	}
	set := m.cardFace(m.faces.Small)
	labelWidth := int32(set.MeasureString("no notifications"))
	labelX := card.x + (card.w-labelWidth)/2
	ink := 0
	for y := top + 8; y < top+theme.NotifyHistoryRowHeight-8; y++ {
		for x := labelX; x < labelX+labelWidth; x++ {
			if redAt(canvas, x, y) != theme.MenuBackground.R {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Fatal("the static empty state drew no centred text")
	}
}

func TestClosedNotificationMenuOwnsNoSurface(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, theme.NotifyHistoryWidth, 200)
	m.items = []Item{{Notification: true, Static: true, Label: "no notifications"}}
	m.Close()
	if m.popup != nil || m.catcher != nil {
		t.Fatalf("closed menu left surfaces: popup=%v catcher=%v", m.popup != nil, m.catcher != nil)
	}
	if m.IsOpen() {
		t.Fatal("closed menu still reports open")
	}
}

func notificationTestMenu(t *testing.T, items []Item) *Menu {
	t.Helper()
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, theme.NotifyHistoryWidth, 300)
	icon, err := render.LoadFace(theme.NerdFontPattern, 13)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m.faces.Icon = icon
	m.items = items
	m.hover = -1
	m.height = m.clampedCardHeightLocked(Header{}, items)
	m.surfaceH = m.height
	m.publishDrawStateLocked()
	return m
}

func TestNotificationDeleteHitZones(t *testing.T) {
	m := notificationTestMenu(t, []Item{{
		ID: "history:1", Notification: true, Label: "title", Detail: "body", Trailing: "2m",
	}})
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	rowY := card.y + top + theme.NotifyHistoryRowHeight/2
	deleteLeft, _, deleteSize := notificationDeleteBox(m.cardWidth, theme.NotifyHistoryRowHeight)
	deleteX := card.x + deleteLeft + deleteSize/2
	item, ok := m.itemAtLocked(deleteX, rowY)
	if !ok || !item.Delete || item.ID != "history:1" {
		t.Fatalf("delete hit = %+v, %v", item, ok)
	}
	body, ok := m.itemAtLocked(card.x+100, rowY)
	if !ok || body.Delete || body.ID != "history:1" {
		t.Fatalf("body hit = %+v, %v", body, ok)
	}
}

func TestNotificationCloseGlyphUsesMDI(t *testing.T) {
	faces := &render.FaceSet{}
	icon, err := render.LoadFace(theme.NerdFontPattern, 13)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces.Icon = icon
	if got := notificationCloseRune(faces); got != theme.NotifyHistoryCloseGlyph {
		t.Fatalf("close rune = %U, want %U", got, theme.NotifyHistoryCloseGlyph)
	}
}

func TestNotificationDeleteGlyphColours(t *testing.T) {
	m := notificationTestMenu(t, []Item{{
		ID: "history:1", Notification: true, Label: "title", Detail: "body", Trailing: "2m",
	}})
	deleteLeft, deleteTop, deleteSize := notificationDeleteBox(m.cardWidth, theme.NotifyHistoryRowHeight)
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	x0 := card.x + deleteLeft
	y0 := card.y + top + deleteTop

	scan := func(colour color.RGBA) bool {
		canvas := drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
		for y := y0; y < y0+deleteSize; y++ {
			for x := x0; x < x0+deleteSize; x++ {
				offset := y*canvas.Stride + x*4
				r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
				if r == colour.R && g == colour.G && b == colour.B {
					return true
				}
			}
		}
		return false
	}
	if !scan(theme.MenuDimForeground) {
		t.Fatal("close glyph did not draw at rest")
	}
	m.hover = 0
	m.publishDrawStateLocked()
	if !scan(theme.MenuSecondaryForeground) {
		t.Fatal("close glyph did not brighten with its card")
	}
	m.actionHover = true
	m.actionHoverID = "history:1"
	m.publishDrawStateLocked()
	if !scan(theme.NotifyUrgencyCritical) {
		t.Fatal("close glyph is not red when its button is hovered")
	}
}

func TestCenteredHistoryCard(t *testing.T) {
	if got := centeredLeft(1920, theme.NotifyHistoryWidth); got != 770 {
		t.Fatalf("1920 centred x = %d", got)
	}
	narrow := theme.NotifyHistoryWidth - 80
	if got := centeredLeft(narrow, theme.NotifyHistoryWidth); got != 0 {
		t.Fatalf("narrow centred x = %d", got)
	}
}

func TestNotificationDeleteConsumesClick(t *testing.T) {
	item := Item{ID: "history:1", Notification: true, Label: "title", Detail: "body", Trailing: "2m"}
	m := notificationTestMenu(t, []Item{item})
	deleted, restored := 0, 0
	m.onDelete = func(string) { deleted++ }
	m.onSelect = func(Item) { restored++ }
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	rowY := card.y + top + theme.NotifyHistoryRowHeight/2
	deleteLeft, _, deleteSize := notificationDeleteBox(m.cardWidth, theme.NotifyHistoryRowHeight)
	deleteX := card.x + deleteLeft + deleteSize/2
	m.handleClick(deleteX, rowY, wl.BtnLeft, 1)
	if deleted != 1 || restored != 0 {
		t.Fatalf("delete click deleted=%d restored=%d", deleted, restored)
	}
	if !m.IsOpen() {
		t.Fatal("delete closed the history card")
	}
	m.handleClick(card.x+100, rowY, wl.BtnLeft, 2)
	if restored != 1 || deleted != 1 {
		t.Fatalf("row click deleted=%d restored=%d", deleted, restored)
	}
}

func TestNotificationDeleteReflowsAndEmpties(t *testing.T) {
	entries := []Item{
		{ID: "history:2", Notification: true, Label: "second", Detail: "body", Trailing: "now"},
		{ID: "history:1", Notification: true, Label: "first", Detail: "body", Trailing: "2m"},
	}
	m := notificationTestMenu(t, entries)
	m.onDelete = func(id string) {
		kept := entries[:0]
		for _, entry := range entries {
			if entry.ID != id {
				kept = append(kept, entry)
			}
		}
		entries = kept
		if len(entries) == 0 {
			entries = []Item{{Notification: true, Static: true, Label: "no notifications"}}
		}
		m.SetItems(Header{}, entries)
	}
	deleteFirst := func() {
		card := m.cardRectLocked()
		top := m.contentTopLocked()
		y := card.y + top + theme.NotifyHistoryRowHeight/2
		left, _, size := notificationDeleteBox(m.cardWidth, theme.NotifyHistoryRowHeight)
		x := card.x + left + size/2
		m.handleClick(x, y, wl.BtnLeft, 1)
	}
	deleteFirst()
	if len(m.items) != 1 || m.items[0].ID != "history:1" {
		t.Fatalf("after first delete = %+v", m.items)
	}
	deleteFirst()
	if len(m.items) != 1 || !m.items[0].Static || m.items[0].Label != "no notifications" {
		t.Fatalf("empty state = %+v", m.items)
	}
	if !m.IsOpen() {
		t.Fatal("history card closed after deleting the last row")
	}
}

func TestNotificationScrollableListDoesNotBleedIntoBottomPad(t *testing.T) {
	items := make([]Item, 7)
	for i := range items {
		items[i] = Item{
			ID:           "history:" + string(rune('1'+i)),
			Notification: true,
			Label:        "entry",
			Detail:       "body",
			Trailing:     "now",
			Critical:     i >= 5, // off-screen rows are critical so any bleed stands out
		}
	}
	m := notificationTestMenu(t, items)
	m.SetBarInset(theme.MenuBarSideInset)
	m.maxHeight = theme.NotifyHistoryMaxHeight
	m.header = Header{Title: "notifications"}
	m.height = m.clampedCardHeightLocked(m.header, items)
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.publishDrawStateLocked()

	card := m.cardRectLocked()
	bandTop := card.y + card.h - theme.MenuBarSideInset
	if _, _, ok := m.rowPositionLocked(bandTop + 2); ok {
		t.Fatal("rowPositionLocked hit an off-screen row inside the bottom clear band")
	}

	canvas := drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
	bg := theme.WithSurfaceOpacity(m.background)
	for y := bandTop + 1; y < card.y+card.h-theme.MenuBorderWidth-1; y++ {
		for x := card.x + theme.MenuBoxInset; x < card.x+card.w-theme.MenuBoxInset; x++ {
			offset := y*canvas.Stride + x*4
			r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
			if r != bg.R || g != bg.G || b != bg.B {
				t.Fatalf("off-screen row bled into bottom pad at (%d,%d): got rgb(%d,%d,%d), want card bg rgb(%d,%d,%d)",
					x, y, r, g, b, bg.R, bg.G, bg.B)
			}
		}
	}
}
