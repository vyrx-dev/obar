package theme

import "testing"

func TestAntigravityMarkRasterises(t *testing.T) {
	for _, size := range []int{13, 26} {
		mark := AntigravityMark(size)
		if mark == nil {
			t.Fatalf("%d px mark did not rasterise", size)
		}
		if bounds := mark.Bounds(); bounds.Dx() != size || bounds.Dy() != size {
			t.Fatalf("%d px mark bounds = %v", size, bounds)
		}
		opaque, foreground := 0, 0
		for index := 0; index < len(mark.Pix); index += 4 {
			if mark.Pix[index+3] == 0 {
				continue
			}
			opaque++
			if mark.Pix[index] == MenuForeground.R &&
				mark.Pix[index+1] == MenuForeground.G &&
				mark.Pix[index+2] == MenuForeground.B {
				foreground++
			}
		}
		if opaque == 0 {
			t.Fatalf("%d px mark has no painted pixels", size)
		}
		if foreground == 0 {
			t.Fatalf("%d px mark was not recoloured to %#06x", size, MenuForeground)
		}
		if AntigravityMark(size) != mark {
			t.Fatalf("%d px mark was not cached", size)
		}
	}
	if AntigravityMark(0) != nil {
		t.Fatal("a zero-size mark was rasterised")
	}
}
