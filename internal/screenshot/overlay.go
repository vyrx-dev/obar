package screenshot

import (
	"image"
	"math"
)

// regionDimPercent is the frozen frame's brightness outside the selection. It
// keeps the whole screen readable while the chosen area stays at full
// brightness.
const regionDimPercent = 42

// selectionBorderTone is the one-pixel selection edge: the same #d0d0d0 the bar
// uses for primary content.
const selectionBorderTone = 0xd0

// RenderRegion fills one overlay buffer: the frozen frame dimmed, the live
// selection at full brightness, and a 1-logical-pixel #d0d0d0 edge around it.
// source may differ in size from the buffer (a scaled output), so coordinates
// are mapped from logical output space instead of assumed 1:1.
func RenderRegion(pixels []byte, width, height, stride, scale int32, source *image.RGBA, selection Rect, logicalWidth, logicalHeight int32) {
	if width <= 0 || height <= 0 || source == nil {
		return
	}
	bounds := source.Bounds()
	sourceWidth, sourceHeight := bounds.Dx(), bounds.Dy()
	if sourceWidth <= 0 || sourceHeight <= 0 || logicalWidth <= 0 || logicalHeight <= 0 {
		return
	}

	// Selection edges in buffer pixels.
	edgeX1 := int(math.Round(float64(selection.X) * float64(width) / float64(logicalWidth)))
	edgeY1 := int(math.Round(float64(selection.Y) * float64(height) / float64(logicalHeight)))
	edgeX2 := int(math.Round(float64(selection.X+selection.Width) * float64(width) / float64(logicalWidth)))
	edgeY2 := int(math.Round(float64(selection.Y+selection.Height) * float64(height) / float64(logicalHeight)))
	if edgeX1 < 0 {
		edgeX1 = 0
	}
	if edgeY1 < 0 {
		edgeY1 = 0
	}
	if edgeX2 > int(width) {
		edgeX2 = int(width)
	}
	if edgeY2 > int(height) {
		edgeY2 = int(height)
	}
	hasSelection := edgeX2 > edgeX1 && edgeY2 > edgeY1

	border := int(scale)
	if border < 1 {
		border = 1
	}

	for y := 0; y < int(height); y++ {
		sourceRow := y * sourceHeight / int(height)
		sourcePixels := source.Pix[sourceRow*source.Stride:]
		target := pixels[y*int(stride):]
		inSelectionRow := hasSelection && y >= edgeY1 && y < edgeY2
		for x := 0; x < int(width); x++ {
			sourceX := x * sourceWidth / int(width)
			sourceOffset := sourceX * 4
			targetOffset := x * 4
			red := sourcePixels[sourceOffset]
			green := sourcePixels[sourceOffset+1]
			blue := sourcePixels[sourceOffset+2]

			inSelection := inSelectionRow && x >= edgeX1 && x < edgeX2
			onBorder := inSelection &&
				(x-edgeX1 < border || edgeX2-1-x < border || y-edgeY1 < border || edgeY2-1-y < border)
			switch {
			case onBorder:
				red, green, blue = selectionBorderTone, selectionBorderTone, selectionBorderTone
			case inSelection:
				// Full brightness.
			default:
				red = uint8(int(red) * regionDimPercent / 100)
				green = uint8(int(green) * regionDimPercent / 100)
				blue = uint8(int(blue) * regionDimPercent / 100)
			}

			// The shm buffer is ARGB8888 and the little-endian word is
			// B,G,R,A in memory; source.Pix is image.RGBA order.
			target[targetOffset] = blue
			target[targetOffset+1] = green
			target[targetOffset+2] = red
			target[targetOffset+3] = 0xff
		}
	}
}
