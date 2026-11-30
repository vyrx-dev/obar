package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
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
		Source:       "KDE Connect",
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
	if !paintedIn(canvas, theme.MenuTextIndent, theme.NotifyHistoryWidth-theme.MenuTextIndent, 2, 40) {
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
