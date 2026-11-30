// Package screenshot implements the one-shot capture path behind
// `obar --screenshot`: wlr-screencopy frames, region geometry, PNG encoding and
// the optional wl-copy hand-off. It never starts a bar surface.
package screenshot

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
)

// wl_shm formats the capture path accepts. Both are 32-bit little-endian BGRA
// words; ARGB carries alpha the compositor may set and XRGB leaves it unused.
const (
	ShmFormatArgb8888 uint32 = 0
	ShmFormatXrgb8888 uint32 = 1
)

// ImageFromShm turns a wlr-screencopy shm buffer into an opaque RGBA image.
// width, height and stride are the compositor's buffer values in physical
// pixels, so a 2x output arrives at twice its logical size. yInvert flips the
// rows when the frame flags ask for it.
func ImageFromShm(data []byte, width, height, stride int32, format uint32, yInvert bool) (*image.RGBA, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("screencopy: invalid buffer size %dx%d", width, height)
	}
	if stride < width*4 {
		return nil, fmt.Errorf("screencopy: stride %d is smaller than %d pixels", stride, width)
	}
	if format != ShmFormatArgb8888 && format != ShmFormatXrgb8888 {
		return nil, fmt.Errorf("screencopy: unsupported shm format %d", format)
	}
	if len(data) < int(stride)*int(height) {
		return nil, fmt.Errorf("screencopy: buffer holds %d bytes, want %d", len(data), int(stride)*int(height))
	}

	out := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	for row := 0; row < int(height); row++ {
		sourceRow := row
		if yInvert {
			sourceRow = int(height) - 1 - row
		}
		source := data[sourceRow*int(stride):]
		target := out.Pix[row*out.Stride:]
		for x := 0; x < int(width); x++ {
			i := x * 4
			// Little-endian words are B, G, R, A in memory.
			target[i] = source[i+2]
			target[i+1] = source[i+1]
			target[i+2] = source[i]
			target[i+3] = 0xff
		}
	}
	return out, nil
}

// EncodePNG writes an image as PNG. BestSpeed keeps the one-shot CLI snappy;
// the file is a lossless screenshot, so only compression time changes.
func EncodePNG(img image.Image) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buffer, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buffer.Bytes(), nil
}

// CropImage copies the pixel rectangle out of source. Cropping into a new image
// keeps the PNG free of a parent image's stride and offset.
func CropImage(source *image.RGBA, bounds image.Rectangle) *image.RGBA {
	bounds = bounds.Intersect(source.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := 0; y < bounds.Dy(); y++ {
		sourceOffset := source.PixOffset(bounds.Min.X, bounds.Min.Y+y)
		targetOffset := out.PixOffset(0, y)
		copy(out.Pix[targetOffset:targetOffset+bounds.Dx()*4], source.Pix[sourceOffset:sourceOffset+bounds.Dx()*4])
	}
	return out
}
