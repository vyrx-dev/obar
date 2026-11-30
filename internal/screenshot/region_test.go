package screenshot

import (
	"image"
	"image/color"
	"testing"
)

func TestNormalizeSelectionHandlesEveryDragDirection(t *testing.T) {
	want := Rect{X: 3, Y: 4, Width: 5, Height: 6}
	drags := [][4]int32{
		{3, 4, 8, 10},
		{8, 4, 3, 10},
		{3, 10, 8, 4},
		{8, 10, 3, 4},
	}
	for _, drag := range drags {
		got := NormalizeSelection(drag[0], drag[1], drag[2], drag[3], 20, 20)
		if got != want {
			t.Errorf("drag %v = %+v, want %+v", drag, got, want)
		}
	}
}

func TestNormalizeSelectionClampsToTheOutput(t *testing.T) {
	got := NormalizeSelection(-10, -10, 30, 30, 20, 15)
	if got != (Rect{0, 0, 20, 15}) {
		t.Errorf("clamped = %+v", got)
	}
	got = NormalizeSelection(25, 25, 30, 30, 20, 20)
	if got != (Rect{20, 20, 0, 0}) {
		t.Errorf("outside = %+v, want an empty rect at the edge", got)
	}
}

func TestTooSmallUsesTheTwoPixelFloor(t *testing.T) {
	if !(Rect{Width: 1, Height: 5}).TooSmall() {
		t.Error("1x5 should be too small")
	}
	if !(Rect{Width: 5, Height: 1}).TooSmall() {
		t.Error("5x1 should be too small")
	}
	if (Rect{Width: 2, Height: 2}).TooSmall() {
		t.Error("2x2 should confirm")
	}
}

func TestCropBoundsMapsLogicalToPhysical(t *testing.T) {
	// A 2x output: logical 960x540, captured 1920x1080.
	bounds, ok := CropBounds(Rect{X: 10, Y: 20, Width: 100, Height: 50}, 960, 540, 1920, 1080)
	if !ok {
		t.Fatal("crop was rejected")
	}
	if bounds != image.Rect(20, 40, 220, 140) {
		t.Errorf("bounds = %v", bounds)
	}
}

func TestCropBoundsClampsAndRejectsEmpty(t *testing.T) {
	bounds, ok := CropBounds(Rect{X: 95, Y: 25, Width: 20, Height: 20}, 100, 50, 100, 50)
	if !ok || bounds != image.Rect(95, 25, 100, 45) {
		t.Errorf("clamped bounds = %v, %v", bounds, ok)
	}
	if _, ok := CropBounds(Rect{Width: 0, Height: 5}, 100, 50, 100, 50); ok {
		t.Error("zero-width selection was accepted")
	}
	if _, ok := CropBounds(Rect{X: 100, Width: 5, Height: 5}, 100, 50, 100, 50); ok {
		t.Error("selection outside the image was accepted")
	}
}

func TestRegionGestureReleaseKeepsTheSelection(t *testing.T) {
	gesture := NewRegionGesture(100, 100)
	gesture.Press(10, 20)
	gesture.Motion(30, 50)
	if !gesture.Dragging() {
		t.Fatal("not dragging after press and motion")
	}
	gesture.Release(40, 60)
	if gesture.State() != RegionSelecting {
		t.Fatalf("state = %v, want selecting after release", gesture.State())
	}
	if gesture.Dragging() {
		t.Fatal("still dragging after release")
	}
	if got := gesture.Selection(); got != (Rect{10, 20, 30, 40}) {
		t.Errorf("selection = %+v", got)
	}
	if !gesture.Activate(RegionActionSave) {
		t.Fatal("save was not accepted after release")
	}
	if gesture.State() != RegionConfirmed || gesture.Action() != RegionActionSave {
		t.Errorf("state/action = %v/%v", gesture.State(), gesture.Action())
	}
}

func TestRegionGestureTooSmallDragCancels(t *testing.T) {
	gesture := NewRegionGesture(100, 100)
	gesture.Press(10, 10)
	gesture.Release(11, 11)
	if gesture.State() != RegionCanceled {
		t.Errorf("state = %v, want canceled for a 1x1 drag", gesture.State())
	}
}

func TestRegionGestureEscapeCancels(t *testing.T) {
	gesture := NewRegionGesture(100, 100)
	gesture.Press(10, 10)
	gesture.Motion(50, 50)
	gesture.Cancel()
	if gesture.State() != RegionCanceled {
		t.Errorf("state = %v, want canceled", gesture.State())
	}
	// A late release after cancel must not resurrect a confirmed selection.
	gesture.Release(60, 60)
	if gesture.State() != RegionCanceled {
		t.Errorf("state after late release = %v", gesture.State())
	}
}

func TestRegionGestureActivateNeedsASelection(t *testing.T) {
	gesture := NewRegionGesture(100, 100)
	for _, action := range []RegionAction{RegionActionSave, RegionActionCopy, RegionActionSaveAndCopy} {
		if gesture.Activate(action) {
			t.Errorf("action %v was accepted with no selection", action)
		}
	}
	if gesture.State() != RegionSelecting {
		t.Errorf("empty action left state = %v", gesture.State())
	}
	gesture.Press(5, 5)
	gesture.Motion(40, 40)
	for _, action := range []RegionAction{RegionActionSave, RegionActionCopy, RegionActionSaveAndCopy} {
		gesture.state = RegionSelecting
		gesture.action = RegionActionNone
		if !gesture.Activate(action) {
			t.Errorf("action %v was rejected after a drag", action)
			continue
		}
		if gesture.State() != RegionConfirmed || gesture.Action() != action {
			t.Errorf("state/action = %v/%v, want confirmed/%v", gesture.State(), gesture.Action(), action)
		}
	}
}

func TestRegionGestureEscapeWorksWithNoSelection(t *testing.T) {
	gesture := NewRegionGesture(100, 100)
	if !gesture.Activate(RegionActionCancel) {
		t.Fatal("cancel was rejected with no selection")
	}
	if gesture.State() != RegionCanceled {
		t.Errorf("state = %v, want canceled", gesture.State())
	}
}

func TestRenderRegionDimsOutsideAndBordersInside(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			source.SetRGBA(x, y, color.RGBA{200, 200, 200, 255})
		}
	}
	pixels := make([]byte, 10*10*4)
	selection := Rect{X: 2, Y: 2, Width: 6, Height: 6}
	RenderRegion(pixels, 10, 10, 40, 1, source, selection, 10, 10)

	// Outside is dimmed to 42%: 200 * 42 / 100 = 84.
	if got := pixels[(0*10+0)*4]; got != 84 {
		t.Errorf("outside pixel = %d, want 84", got)
	}
	// Just inside the edge is the border tone.
	if got := pixels[(2*10+2)*4]; got != selectionBorderTone {
		t.Errorf("border pixel = %d, want %d", got, selectionBorderTone)
	}
	// The middle stays at full brightness.
	if got := pixels[(5*10+5)*4]; got != 200 {
		t.Errorf("inside pixel = %d, want 200", got)
	}
	// No selection leaves the whole frame dimmed.
	empty := make([]byte, 10*10*4)
	RenderRegion(empty, 10, 10, 40, 1, source, Rect{}, 10, 10)
	if got := empty[(5*10+5)*4]; got != 84 {
		t.Errorf("empty selection pixel = %d, want dimmed", got)
	}
}

func TestRenderRegionScalesTheSourceToTheBuffer(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			source.SetRGBA(x, y, color.RGBA{100, 100, 100, 255})
		}
	}
	// Logical 4x4, buffer 8x8, source 2x2: every mapping is a 2x stretch.
	pixels := make([]byte, 8*8*4)
	RenderRegion(pixels, 8, 8, 32, 2, source, Rect{X: 0, Y: 0, Width: 4, Height: 4}, 4, 4)
	if got := pixels[(4*8+4)*4]; got != 100 {
		t.Errorf("scaled selection pixel = %d, want 100", got)
	}

	outside := make([]byte, 8*8*4)
	RenderRegion(outside, 8, 8, 32, 2, source, Rect{X: 0, Y: 0, Width: 2, Height: 2}, 4, 4)
	if got := outside[(6*8+6)*4]; got != 42 {
		t.Errorf("scaled outside pixel = %d, want 42", got)
	}
}
