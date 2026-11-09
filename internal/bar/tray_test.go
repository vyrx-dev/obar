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
