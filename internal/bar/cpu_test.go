package bar

import "testing"

func TestCPUBoxAndPopupAnchor(t *testing.T) {
	b := &Bar{scale: 1}
	b.cpuBox.Store(packBox(1200, 1264))
	for _, x := range []int32{1200, 1230, 1263} {
		if !b.CPUContains(x, 10) {
			t.Fatalf("cpu box does not contain x=%d", x)
		}
	}
	if b.CPUContains(1199, 10) || b.CPUContains(1264, 10) || b.CPUContains(1200, 28) {
		t.Fatal("the cpu box contains a point outside it")
	}
	left, width := b.CPUPopupAnchor()
	if left != 1200 || width != 64 {
		t.Fatalf("CPUPopupAnchor() = (%d, %d), want (1200, 64)", left, width)
	}

	b.cpuBox.Store(0)
	if left, width := b.CPUPopupAnchor(); left != 0 || width != 0 {
		t.Fatalf("empty CPUPopupAnchor() = (%d, %d), want (0, 0)", left, width)
	}
}

// TestCPUBoxNeverStartsADrag: the cpu label opens its card, so a press on it
// must not arm the top/bottom bar gesture.
func TestCPUBoxNeverStartsADrag(t *testing.T) {
	b := &Bar{scale: 1}
	b.cpuBox.Store(packBox(1200, 1264))

	for _, x := range []int32{1210, 1230, 1260} {
		if b.DragAllowed(x, 10) {
			t.Fatalf("a press at x=%d would start a bar drag", x)
		}
	}
	if !b.DragAllowed(1194, 10) {
		t.Fatal("the empty background just before the cpu label lost the drag")
	}
}
