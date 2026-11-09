package modules

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

func TestDrawTrayLayout(t *testing.T) {
	canvas := &render.Canvas{
		Pix:    make([]byte, 1920*28*4),
		W:      1920,
		H:      28,
		Stride: 1920 * 4,
	}
	entries := []tray.Entry{
		{Placeholder: true, Target: tray.Target{Service: "one", Path: "/StatusNotifierItem"}},
		{Placeholder: true, Target: tray.Target{Service: "two", Path: "/StatusNotifierItem"}},
	}
	left, hits := DrawTray(canvas, entries, 1)
	if len(hits) != 2 {
		t.Fatalf("got %d hits", len(hits))
	}
	// 4 px container padding, two 12 px icons and one 4 px gap.
	wantLeft := int32(1920 - (4*2 + 12*2 + 4))
	if left != wantLeft {
		t.Fatalf("tray left = %d, want %d", left, wantLeft)
	}
	if last := hits[1].Right; last != 1916 {
		t.Fatalf("last icon right = %d, want 1916 (4 px from the edge)", last)
	}
	if hits[0].Left != left+4 || hits[1].Left != hits[0].Right+4 {
		t.Fatalf("hit boxes = %+v", hits)
	}
	if hits[0].Left < 0 || hits[1].Right > canvas.W {
		t.Fatalf("hit boxes leave the canvas: %+v", hits)
	}
}

func TestDrawTrayEmptyUsesFullWidth(t *testing.T) {
	canvas := &render.Canvas{Pix: make([]byte, 100*theme.BarHeight*4), W: 100, H: theme.BarHeight, Stride: 100 * 4}
	left, hits := DrawTray(canvas, nil, 1)
	if left != canvas.W || hits != nil {
		t.Fatalf("empty tray = (%d, %v), want (%d, nil)", left, hits, canvas.W)
	}
}
