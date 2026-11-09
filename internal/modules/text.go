package modules

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func textBaseline(canvas *render.Canvas, faces *render.FaceSet, sample string, scale int32) int32 {
	minY, maxY, ok := faces.InkExtent(sample)
	if ok {
		// The reference bar sits one logical pixel lower than ink centring.
		return (canvas.H-int32(maxY-minY))/2 - int32(minY) + scale
	}
	ascent, descent, _ := faces.Metrics()
	return (canvas.H+int32(ascent)-int32(descent))/2 + scale
}

// drawRightAlignedModule draws a right-side module label so its right edge sits
// one module gap left of nextLeft, and returns the text's left and right edges.
// The bar adds the module padding for hit testing.
func drawRightAlignedModule(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, label string, foreground color.RGBA) (int32, int32) {
	if faces == nil {
		return 0, 0
	}
	width := int32(faces.MeasureStringBold(label))
	right := nextLeft - theme.ModuleTextGap*scale
	x := right - width
	if x < 0 {
		x = 0
	}
	canvas.DrawStringBold(faces, x, textBaseline(canvas, faces, "0", scale), label, foreground)
	return x, x + width
}
