package screenshot

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// shmWord writes one little-endian B,G,R,A word.
func shmWord(buffer []byte, offset int, blue, green, red byte) {
	buffer[offset] = blue
	buffer[offset+1] = green
	buffer[offset+2] = red
	buffer[offset+3] = 0xff
}

func TestImageFromShmReadsArgbAndXrgb(t *testing.T) {
	for _, format := range []uint32{ShmFormatArgb8888, ShmFormatXrgb8888} {
		// 2x2 with a stride wider than the row, so padding must be skipped.
		stride := int32(12)
		data := make([]byte, stride*2)
		shmWord(data, 0, 10, 20, 30)
		shmWord(data, 4, 40, 50, 60)
		shmWord(data, 12, 70, 80, 90)
		shmWord(data, 16, 100, 110, 120)

		img, err := ImageFromShm(data, 2, 2, stride, format, false)
		if err != nil {
			t.Fatalf("format %d: %v", format, err)
		}
		want := []color.RGBA{
			{30, 20, 10, 255}, {60, 50, 40, 255},
			{90, 80, 70, 255}, {120, 110, 100, 255},
		}
		for i, expected := range want {
			got := img.RGBAAt(i%2, i/2)
			if got != expected {
				t.Errorf("format %d pixel %d = %+v, want %+v", format, i, got, expected)
			}
		}
	}
}

func TestImageFromShmYInvertFlipsRows(t *testing.T) {
	data := make([]byte, 8)
	shmWord(data, 0, 1, 2, 3)
	shmWord(data, 4, 4, 5, 6)

	img, err := ImageFromShm(data, 1, 2, 4, ShmFormatArgb8888, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{6, 5, 4, 255}) {
		t.Errorf("top row after invert = %+v, want the second buffer row", got)
	}
	if got := img.RGBAAt(0, 1); got != (color.RGBA{3, 2, 1, 255}) {
		t.Errorf("bottom row after invert = %+v, want the first buffer row", got)
	}
}

func TestImageFromShmRejectsBadBuffers(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		width   int32
		height  int32
		stride  int32
		format  uint32
		wantErr bool
	}{
		{"zero width", make([]byte, 8), 0, 2, 4, ShmFormatArgb8888, true},
		{"short stride", make([]byte, 8), 2, 1, 4, ShmFormatArgb8888, true},
		{"unsupported format", make([]byte, 8), 1, 2, 4, 99, true},
		{"short data", make([]byte, 4), 1, 2, 4, ShmFormatArgb8888, true},
		{"valid", make([]byte, 8), 1, 2, 4, ShmFormatArgb8888, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ImageFromShm(tt.data, tt.width, tt.height, tt.stride, tt.format, false)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestEncodePNGRoundTrips(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.SetRGBA(1, 1, color.RGBA{10, 20, 30, 255})
	encoded, err := EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Fatalf("decoded bounds = %v", decoded.Bounds())
	}
	if got := color.RGBAModel.Convert(decoded.At(1, 1)).(color.RGBA); got != (color.RGBA{10, 20, 30, 255}) {
		t.Errorf("decoded pixel = %+v", got)
	}
}

func TestCropImageCopiesOnlyTheRectangle(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			source.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 0, 255})
		}
	}
	cropped := CropImage(source, image.Rect(1, 1, 3, 3))
	if cropped.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds = %v", cropped.Bounds())
	}
	if got := cropped.RGBAAt(0, 0); got != (color.RGBA{1, 1, 0, 255}) {
		t.Errorf("top-left = %+v", got)
	}
	if got := cropped.RGBAAt(1, 1); got != (color.RGBA{2, 2, 0, 255}) {
		t.Errorf("bottom-right = %+v", got)
	}
}

func TestCropImageClampsToTheSource(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	cropped := CropImage(source, image.Rect(-5, -5, 10, 10))
	if cropped.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds = %v, want the whole source", cropped.Bounds())
	}
}
