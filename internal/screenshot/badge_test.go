package screenshot

import "testing"

func TestRegionBadgeText(t *testing.T) {
	size, hint := RegionBadgeText(Rect{})
	if size != "" {
		t.Errorf("empty size = %q, want empty", size)
	}
	if hint != RegionBadgeDragHint {
		t.Errorf("empty hint = %q", hint)
	}
	size, hint = RegionBadgeText(Rect{X: 10, Y: 20, Width: 640, Height: 360})
	if size != "640 × 360" {
		t.Errorf("size = %q", size)
	}
	if hint != RegionBadgeHint {
		t.Errorf("hint = %q", hint)
	}
}

func TestPlaceRegionBadgePrefersTheSelectionCorner(t *testing.T) {
	rect := PlaceRegionBadge(Rect{X: 100, Y: 80, Width: 400, Height: 300}, 1920, 1080, 360, 40)
	if rect != (Rect{X: 108, Y: 88, Width: 360, Height: 40}) {
		t.Errorf("rect = %+v", rect)
	}
}

func TestPlaceRegionBadgeFallsBackOutsideAndClamps(t *testing.T) {
	// A selection at the bottom-right is too small to hold the badge inside and
	// the badge would hang below the output, so it moves above.
	rect := PlaceRegionBadge(Rect{X: 1600, Y: 900, Width: 300, Height: 160}, 1920, 1080, 360, 40)
	if rect.Width != 360 || rect.Height != 40 {
		t.Fatalf("size = %+v", rect)
	}
	if rect.X < 0 || rect.Y < 0 || rect.X+rect.Width > 1920 || rect.Y+rect.Height > 1080 {
		t.Errorf("rect outside output: %+v", rect)
	}
	if rect.X != 1920-360 || rect.Y != 900-40-RegionBadgeOffset {
		t.Errorf("rect did not fall back above the selection: %+v", rect)
	}

	// A small selection with room below keeps the badge below it rather than
	// covering the pixels it just selected.
	rect = PlaceRegionBadge(Rect{X: 100, Y: 100, Width: 50, Height: 20}, 1920, 1080, 360, 40)
	if rect.X != 100 || rect.Y != 100+20+RegionBadgeOffset {
		t.Errorf("small selection badge = %+v", rect)
	}

	// A full-output selection clamps to the top-left rather than going negative.
	rect = PlaceRegionBadge(Rect{X: 0, Y: 0, Width: 1920, Height: 1080}, 1920, 1080, 400, 50)
	if rect.X < 0 || rect.Y < 0 || rect.X+rect.Width > 1920 || rect.Y+rect.Height > 1080 {
		t.Errorf("full-output badge outside output: %+v", rect)
	}
}

func TestPlaceRegionBadgeRejectsEmptyGeometry(t *testing.T) {
	if got := PlaceRegionBadge(Rect{}, 0, 1080, 360, 40); got != (Rect{}) {
		t.Errorf("zero output = %+v", got)
	}
	if got := PlaceRegionBadge(Rect{}, 1920, 1080, 0, 40); got != (Rect{}) {
		t.Errorf("zero badge width = %+v", got)
	}
}
