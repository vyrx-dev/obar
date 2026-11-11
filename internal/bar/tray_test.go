package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/tray"
)

func TestTrayHitBoxesNeverStartADrag(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{
		{Left: 1900, Right: 1912, Target: tray.Target{Service: "item", Path: "/StatusNotifierItem"}},
	}
	b.trayHits.Store(&hits)
	// The right chain is a no-drag area even without the explicit tray box.
	b.moduleBox.Store(packBox(1800, 1920))

	target, ok := b.TrayItemAt(1905, 14)
	if !ok || target.Service != "item" {
		t.Fatalf("TrayItemAt = (%+v, %v)", target, ok)
	}
	if !b.TrayContains(1905, 14) {
		t.Fatal("TrayContains missed the icon")
	}
	if b.DragAllowed(1905, 14) {
		t.Fatal("a tray icon starts a bar drag")
	}
	if _, ok := b.TrayItemAt(1890, 14); ok {
		t.Fatal("TrayItemAt hit the gap between icons")
	}
}

func TestTrayPopupAnchorFollowsTheIcon(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{
		{Left: 1868, Right: 1880, Target: tray.Target{Service: "first", Path: "/StatusNotifierItem"}},
		{Left: 1884, Right: 1896, Target: tray.Target{Service: "second", Path: "/StatusNotifierItem"}},
	}
	b.trayHits.Store(&hits)

	left, width := b.TrayPopupAnchor(tray.Target{Service: "second", Path: "/StatusNotifierItem"})
	if left != 1884 || width != 12 {
		t.Fatalf("anchor = (%d, %d)", left, width)
	}
	if left, width := b.TrayPopupAnchor(tray.Target{Service: "gone", Path: "/StatusNotifierItem"}); left != 0 || width != 0 {
		t.Fatalf("missing icon anchor = (%d, %d)", left, width)
	}

	b.scale = 2
	left, width = b.TrayPopupAnchor(tray.Target{Service: "first", Path: "/StatusNotifierItem"})
	if left != 934 || width != 6 {
		t.Fatalf("scaled anchor = (%d, %d)", left, width)
	}
}

func TestTrayHitBoxesClearWhenNoEntryIsDrawn(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{{
		Left: 1888, Right: 1900,
		Target: tray.Target{Service: ":1.2266", Path: "/org/ayatana/NotificationItem/spotify_client"},
	}}
	b.trayHits.Store(&hits)
	if !b.TrayContains(1894, 14) {
		t.Fatal("visible item has no hit box")
	}

	// A hidden Passive item is filtered out of Entries, and DrawTray then
	// returns no hits for it; the next draw replaces the whole list.
	empty := []tray.Hit{}
	b.trayHits.Store(&empty)
	if b.TrayContains(1894, 14) {
		t.Fatal("stale hit box after the item was hidden")
	}
	if _, ok := b.TrayItemAt(1894, 14); ok {
		t.Fatal("stale tray target after the item was hidden")
	}
}
