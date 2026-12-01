package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestBlurRectsIsTheCapsule pins the OSD region: the surface is exactly the
// 240x48 capsule, so the whole surface is blurred and nothing else is.
func TestBlurRectsIsTheCapsule(t *testing.T) {
	rects := BlurRects()
	if len(rects) != 1 {
		t.Fatalf("rects = %v, want one capsule rectangle", rects)
	}
	got := rects[0]
	if got.X != 0 || got.Y != 0 || got.Width != theme.OSDWidth || got.Height != theme.OSDHeight {
		t.Fatalf("rect = %+v, want 0,0 %dx%d", got, theme.OSDWidth, theme.OSDHeight)
	}
}
