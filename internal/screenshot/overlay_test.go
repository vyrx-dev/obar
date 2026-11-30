package screenshot

import (
	"image"
	"image/color"
	"testing"
)

// The overlay writes straight into the layer surface's shm buffer, which is
// ARGB8888: on little-endian machines the bytes are B,G,R,A. The captured
// source is image.RGBA, so a red wallpaper must stay red rather than turn blue.
func TestRenderRegionWritesArgb8888ByteOrder(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}

	// Dimmed outside the selection: 42% gives R=84, G=42, B=21.
	pixels := make([]byte, 3*3*4)
	RenderRegion(pixels, 3, 3, 12, 1, source, Rect{}, 3, 3)
	center := pixels[(1*3+1)*4:]
	wantDimmed := []byte{21, 42, 84, 255}
	for i := range wantDimmed {
		if center[i] != wantDimmed[i] {
			t.Errorf("dimmed byte %d = %d, want %d (buffer must be BGRA)", i, center[i], wantDimmed[i])
		}
	}

	// Inside the selection the colour is untouched; the centre is not border.
	full := make([]byte, 3*3*4)
	RenderRegion(full, 3, 3, 12, 1, source, Rect{Width: 3, Height: 3}, 3, 3)
	center = full[(1*3+1)*4:]
	wantFull := []byte{50, 100, 200, 255}
	for i := range wantFull {
		if center[i] != wantFull[i] {
			t.Errorf("inside byte %d = %d, want %d (buffer must be BGRA)", i, center[i], wantFull[i])
		}
	}
}
