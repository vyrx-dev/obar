//go:build websitecapture

package island

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/websitecapture"
)

func TestRenderWebsitePillCompactAndExpanded(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(prevOpacity) })
	faces, err := websitecapture.LoadFaces(1)
	if err != nil {
		t.Fatalf("LoadFaces: %v", err)
	}
	now := websitecapture.SessionTime()
	media := MediaInfo{Title: "Night Drive", Artist: "Violet Arc", Playing: true, Visible: true}

	compact := RenderWebsitePill(1, faces, Frame{
		Mode:       ModeMedia,
		Now:        now,
		Media:      media,
		PillW:      220,
		PillH:      28,
		PillRadius: 14,
	})
	if compact.Width != CompactWidth || compact.Height != CompactHeight {
		t.Fatalf("compact tier = %dx%d, want %dx%d", compact.Width, compact.Height, CompactWidth, CompactHeight)
	}
	if compact.Pill.Width != 220 || compact.Pill.Height != 28 || compact.Pill.Y != TopMargin {
		t.Fatalf("compact pill rect = %+v", compact.Pill)
	}

	expanded := RenderWebsitePill(1, faces, Frame{
		Mode:       ModeExpanded,
		Panel:      PanelMedia,
		Now:        now,
		Media:      media,
		PillW:      float64(theme.IslandMediaWidth),
		PillH:      float64(theme.IslandMediaHeight),
		PillRadius: float64(theme.IslandPanelRadius),
	})
	if expanded.Width != ExpandedWidth || expanded.Height != ExpandedHeight {
		t.Fatalf("expanded tier = %dx%d, want %dx%d", expanded.Width, expanded.Height, ExpandedWidth, ExpandedHeight)
	}
	if expanded.Pill.Width != theme.IslandMediaWidth || expanded.Pill.Height != theme.IslandMediaHeight || expanded.Pill.Y != TopMargin {
		t.Fatalf("expanded pill rect = %+v", expanded.Pill)
	}
	opaque := 0
	for i := 3; i < len(expanded.Surface.Pix); i += 4 {
		if expanded.Surface.Pix[i] != 0 {
			opaque++
		}
	}
	if opaque == 0 {
		t.Fatal("expanded pill rendered no pixels")
	}
}

func TestRenderWebsitePillWallpaperWideTierAndPill(t *testing.T) {
	prevOpacity := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(prevOpacity) })
	faces, err := websitecapture.LoadFaces(1)
	if err != nil {
		t.Fatalf("LoadFaces: %v", err)
	}
	now := websitecapture.SessionTime()
	items := wallpaperTestItems()
	snap := wallpaperSnapshotForTest(faces, 1, items, items[1].Path)
	target := targetPillForPanel(ModeExpanded, PanelWallpaper, 4, false, 0)
	pill := RenderWebsitePill(1, faces, Frame{
		Mode:       ModeExpanded,
		Panel:      PanelWallpaper,
		Now:        now,
		PillW:      target.w,
		PillH:      target.h,
		PillRadius: target.r,
		Wallpaper:  snap,
	})
	if pill.Width != WideWidth || pill.Height != WideHeight {
		t.Fatalf("wallpaper tier = %dx%d, want %dx%d", pill.Width, pill.Height, WideWidth, WideHeight)
	}
	if pill.Pill.Width != 584 || pill.Pill.Height != 216 || pill.Pill.Y != TopMargin {
		t.Fatalf("wallpaper pill rect = %+v, want 584x216 at y=%d", pill.Pill, TopMargin)
	}
	opaque := 0
	for i := 3; i < len(pill.Surface.Pix); i += 4 {
		if pill.Surface.Pix[i] != 0 {
			opaque++
		}
	}
	if opaque == 0 {
		t.Fatal("wallpaper website capture rendered no pixels")
	}
}
