package bar

import "testing"

func TestMediaBoxAndPopupAnchor(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleMedia).Store(packBox(700, 1000))
	if !b.MediaContains(700, 10) || !b.MediaContains(999, 27) {
		t.Fatal("media hit box does not contain its own edges")
	}
	if b.MediaContains(699, 10) || b.MediaContains(1000, 10) || b.MediaContains(700, 28) {
		t.Fatal("media hit box contains a point outside it")
	}
	left, width := b.MediaPopupAnchor()
	if left != 700 || width != 300 {
		t.Fatalf("MediaPopupAnchor() = (%d, %d), want (700, 300)", left, width)
	}

	b.box(ModuleMedia).Store(0)
	if left, width := b.MediaPopupAnchor(); left != 0 || width != 0 {
		t.Fatalf("empty MediaPopupAnchor() = (%d, %d), want (0, 0)", left, width)
	}
}

func TestMediaLabelNeverStartsADrag(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleMedia).Store(packBox(700, 1000))

	if b.DragAllowed(800, 10) {
		t.Fatal("a press on the media label would start a bar drag")
	}
	if !b.DragAllowed(690, 10) {
		t.Fatal("the empty background just before the label lost the drag")
	}
}
