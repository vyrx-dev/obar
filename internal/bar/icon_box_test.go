package bar

import "testing"

// Icon-mode modules are much narrower than their text labels. Their hit boxes
// and popup anchors must still work, and the right chain must stay no-drag.
func TestIconSizedModuleBoxesStillHit(t *testing.T) {
	b := &Bar{scale: 1}
	b.moduleBox.Store(packBox(1700, 1920))
	b.box(ModuleWiFi).Store(packBox(1830, 1844))
	b.box(ModuleVolume).Store(packBox(1858, 1872))
	b.box(ModuleBattery).Store(packBox(1886, 1900))

	if !b.WiFiContains(1830, 10) || !b.WiFiContains(1843, 27) || b.WiFiContains(1844, 10) {
		t.Fatal("Wi-Fi icon box does not cover exactly its 14 px span")
	}
	if !b.VolumeContains(1858, 10) || !b.VolumeContains(1871, 27) || b.VolumeContains(1872, 10) {
		t.Fatal("volume icon box does not cover exactly its 14 px span")
	}
	if !b.BatteryContains(1886, 10) || !b.BatteryContains(1899, 27) || b.BatteryContains(1900, 10) {
		t.Fatal("battery icon box does not cover exactly its 14 px span")
	}
	for _, x := range []int32{1700, 1830, 1858, 1886, 1899} {
		if b.DragAllowed(x, 10) {
			t.Fatalf("right chain x=%d starts a bar drag", x)
		}
	}

	if left, width := b.WiFiPopupAnchor(); left != 1830 || width != 14 {
		t.Fatalf("WiFiPopupAnchor() = (%d, %d), want (1830, 14)", left, width)
	}
	if left, width := b.VolumePopupAnchor(); left != 1858 || width != 14 {
		t.Fatalf("VolumePopupAnchor() = (%d, %d), want (1858, 14)", left, width)
	}
	if left, width := b.BatteryPopupAnchor(); left != 1886 || width != 14 {
		t.Fatalf("BatteryPopupAnchor() = (%d, %d), want (1886, 14)", left, width)
	}
}
