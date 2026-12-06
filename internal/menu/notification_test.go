package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func TestNotificationHistoryRowHeightAndAccent(t *testing.T) {
	if got := itemHeight(Item{Notification: true}); got != theme.NotifyHistoryRowHeight {
		t.Fatalf("notification row height = %d", got)
	}
	if got := itemHeight(Item{Notification: true, Height: theme.NotifyHistoryMoreHeight}); got != theme.NotifyHistoryMoreHeight {
		t.Fatalf("more row height = %d", got)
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
		for x := int32(0); x < 8; x++ {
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
	deleteX := card.x + m.cardWidth - 14 - theme.NotifyHistoryDeleteSize + theme.NotifyHistoryDeleteSize/2
	item, ok := m.itemAtLocked(deleteX, rowY)
	if !ok || !item.Delete || item.ID != "history:1" {
		t.Fatalf("delete hit = %+v, %v", item, ok)
	}
	body, ok := m.itemAtLocked(card.x+100, rowY)
	if !ok || body.Delete || body.ID != "history:1" {
		t.Fatalf("body hit = %+v, %v", body, ok)
	}
}

func TestNotificationTrashGlyphUsesMDITrash(t *testing.T) {
	faces := &render.FaceSet{}
	icon, err := render.LoadFace(theme.NerdFontPattern, 13)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	faces.Icon = icon
	if got := notificationTrashRune(faces); got != theme.NotifyHistoryTrashGlyph {
		t.Fatalf("trash rune = %U, want %U", got, theme.NotifyHistoryTrashGlyph)
	}
}

func TestNotificationDeleteGlyphColours(t *testing.T) {
	m := notificationTestMenu(t, []Item{{
		ID: "history:1", Notification: true, Label: "title", Detail: "body", Trailing: "2m",
	}})
	canvas := drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
	card := m.cardRectLocked()
	top := m.contentTopLocked()
	right := card.x + card.w - 14
	x0 := right - theme.NotifyHistoryDeleteSize
	y0 := top + (theme.NotifyHistoryRowHeight-theme.NotifyHistoryDeleteSize)/2
	found := false
	red := false
	rest := theme.MenuArtGlyph
	for y := y0; y < y0+theme.NotifyHistoryDeleteSize; y++ {
		for x := x0; x < right; x++ {
			offset := y*canvas.Stride + x*4
			r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
			if r == rest.R && g == rest.G && b == rest.B {
				found = true
			}
			if r > 0x90 && r > g+0x20 {
				red = true
			}
		}
	}
	if !found {
		t.Fatal("trash glyph did not draw at rest")
	}
	if red {
		t.Fatal("trash glyph is red without hover")
	}
	m.hover = 0
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, theme.NotifyHistoryWidth, m.height)
	red = false
	for y := y0; y < y0+theme.NotifyHistoryDeleteSize; y++ {
		for x := x0; x < right; x++ {
			offset := y*canvas.Stride + x*4
			r, g, b := canvas.Pix[offset+2], canvas.Pix[offset+1], canvas.Pix[offset]
			if r > 0x90 && r > g+0x20 && r > b+0x20 {
				red = true
			}
		}
	}
	if !red {
		t.Fatal("trash glyph is not red on hover")
	}
}

func TestCenteredHistoryCard(t *testing.T) {
	if got := centeredLeft(1920, theme.NotifyHistoryWidth); got != 730 {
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
	deleteX := card.x + m.cardWidth - 14 - theme.NotifyHistoryDeleteSize/2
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
		x := card.x + m.cardWidth - 14 - theme.NotifyHistoryDeleteSize/2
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
