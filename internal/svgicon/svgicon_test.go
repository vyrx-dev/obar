package svgicon

import (
	"image"
	"image/color"
	"testing"
)

const redSquareSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">
<rect x="0" y="0" width="10" height="10" fill="#ff0000"/></svg>`

func TestRasterizeReturnsASquareSpriteAtBothScales(t *testing.T) {
	// 12 and 24 are the 1x and 2x bar sprite sizes.
	for _, size := range []int{1, 12, 24} {
		sprite := Rasterize([]byte(redSquareSVG), size)
		if sprite == nil {
			t.Fatalf("Rasterize(%d) = nil", size)
		}
		if bounds := sprite.Bounds(); bounds.Dx() != size || bounds.Dy() != size {
			t.Fatalf("Rasterize(%d) bounds = %v, want a %dx%d square", size, bounds, size, size)
		}
		red, green, blue, alpha := sprite.At(size/2, size/2).RGBA()
		if alpha == 0 {
			t.Fatalf("Rasterize(%d) centre is transparent", size)
		}
		if red <= green || red <= blue {
			t.Fatalf("Rasterize(%d) centre = %d,%d,%d, want the red fill", size, red, green, blue)
		}
	}
}

func TestRasterizeHandlesInvalidInputSafely(t *testing.T) {
	for name, data := range map[string][]byte{
		"garbage": []byte("this is not an svg"),
		"empty":   {},
		"nil":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			sprite := Rasterize(data, 12)
			if sprite == nil {
				return
			}
			// oksvg's tolerant mode can accept junk and draw nothing; the
			// important contract is a blank sprite instead of a panic.
			if bounds := sprite.Bounds(); bounds.Dx() != 12 || bounds.Dy() != 12 {
				t.Fatalf("Rasterize(%s) bounds = %v", name, bounds)
			}
			if !fullyTransparent(sprite) {
				t.Fatalf("Rasterize(%s) drew pixels from invalid input", name)
			}
		})
	}
	if sprite := Rasterize([]byte(redSquareSVG), 0); sprite != nil {
		t.Fatal("Rasterize(size 0) returned a sprite")
	}
	if sprite := Rasterize([]byte(redSquareSVG), -4); sprite != nil {
		t.Fatal("Rasterize(negative size) returned a sprite")
	}
}

func fullyTransparent(sprite *image.NRGBA) bool {
	bounds := sprite.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := sprite.At(x, y).RGBA(); alpha != 0 {
				return false
			}
		}
	}
	return true
}

func TestFitCentresAPreservingAspectRatio(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{B: 0xff, A: 0xff})
		}
	}

	fitted := Fit(source, 10)
	if fitted == nil {
		t.Fatal("Fit returned nil")
	}
	if bounds := fitted.Bounds(); bounds.Dx() != 10 || bounds.Dy() != 10 {
		t.Fatalf("bounds = %v, want 10x10", bounds)
	}
	// A 4x2 source becomes 10x5, centred with a 2 px transparent band above
	// and below.
	if _, _, _, alpha := fitted.At(5, 5).RGBA(); alpha == 0 {
		t.Fatal("the fitted centre is transparent")
	}
	if _, _, _, alpha := fitted.At(5, 0).RGBA(); alpha != 0 {
		t.Fatal("the fitted top band is not transparent")
	}
	if _, _, _, alpha := fitted.At(5, 9).RGBA(); alpha != 0 {
		t.Fatal("the fitted bottom band is not transparent")
	}
	// Fit must not mutate the source.
	if red, green, blue, alpha := source.At(0, 0).RGBA(); red != 0 || green != 0 || blue != 0xffff || alpha != 0xffff {
		t.Fatalf("Fit mutated the source: %d,%d,%d,%d", red, green, blue, alpha)
	}
}

func TestFitRejectsEmptyInput(t *testing.T) {
	if sprite := Fit(nil, 12); sprite != nil {
		t.Fatal("Fit(nil) returned a sprite")
	}
	if sprite := Fit(image.NewNRGBA(image.Rect(0, 0, 0, 0)), 12); sprite != nil {
		t.Fatal("Fit(empty image) returned a sprite")
	}
	source := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	if sprite := Fit(source, 0); sprite != nil {
		t.Fatal("Fit(size 0) returned a sprite")
	}
	if sprite := Fit(source, -1); sprite != nil {
		t.Fatal("Fit(negative size) returned a sprite")
	}
}
