package bar

import "testing"

func TestAIBoxAndPopupAnchor(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleAI).Store(packBox(1420, 1470))

	if !b.AIContains(1420, 10) || !b.AIContains(1469, 27) {
		t.Fatal("AI usage hit box does not contain its own edges")
	}
	if b.AIContains(1419, 10) || b.AIContains(1470, 10) || b.AIContains(1420, 28) {
		t.Fatal("AI usage hit box contains a point outside it")
	}
	if b.DragAllowed(1440, 10) {
		t.Fatal("the AI usage module starts a bar drag")
	}
	if !b.DragAllowed(1419, 10) {
		t.Fatal("the gap left of the AI usage module is no longer draggable")
	}

	left, width := b.AIPopupAnchor()
	if left != 1420 || width != 50 {
		t.Fatalf("AIPopupAnchor() = (%d, %d), want (1420, 50)", left, width)
	}

	b.box(ModuleAI).Store(0)
	if left, width := b.AIPopupAnchor(); left != 0 || width != 0 {
		t.Fatalf("empty AIPopupAnchor() = (%d, %d), want (0, 0)", left, width)
	}
}
